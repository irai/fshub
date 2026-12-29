package msfs

// Calculator code through the fshub bridge (msfs/bridge/PROTOCOL.md,
// "Calculator code"). SimConnect sets sim variables and sends key events,
// but complex aircraft keep much of their cockpit in local variables (L:),
// panel events (H:) and input events (B:) that only gauge code reaches. The
// bridge runs that code with execute_calculator_code inside the sim.

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/msfs/bridge"
)

var (
	// ErrCalcUnsupported: the bridge is connected but too old to run
	// calculator code.
	ErrCalcUnsupported = fs.NotSupported("msfs: the fshub bridge does not run calculator code")
	// ErrCalcFailed: execute_calculator_code reported a failure.
	ErrCalcFailed = errors.New("msfs: calculator code failed")
	// ErrCalcCode: the code is empty or longer than bridge.MaxCalcCode.
	ErrCalcCode = errors.New("msfs: calculator code empty or too long")
)

// evalTimeout bounds EvalCalc when the caller's context has no earlier
// deadline: the bridge answers within a few frames or not at all.
const evalTimeout = 5 * time.Second

type calcWatch struct {
	w  bridge.Watch
	fn func(bridge.CalcValue)
}

type calcState struct {
	mu        sync.Mutex
	nextReq   int64
	waiting   map[int64]chan bridge.CalcResult
	nextWatch uint32
	watches   map[uint32]*calcWatch
}

// calcReady returns nil when the bridge is connected and advertises capability.
func (s *FS2020) calcReady(capability string) error {
	h, ok := s.BridgeHello()
	if !ok {
		return ErrNoBridge
	}
	if !h.Has(capability) {
		return ErrCalcUnsupported
	}
	return nil
}

func checkCode(code string) error {
	if code == "" || len(code) > bridge.MaxCalcCode {
		return fmt.Errorf("%w: %d bytes", ErrCalcCode, len(code))
	}
	return nil
}

// ExecCalc runs gauge RPN codes in order, in one sim frame, and does not wait
// for a result: use it for events, for example "(>H:AS530_ENT_Push)" or
// "1 (>L:XMLVAR_Baro1_Mode)". Send a burst of events (a fast knob) as one
// call. Failures inside the sim are not reported.
func (s *FS2020) ExecCalc(codes ...string) error {
	if len(codes) == 0 {
		return nil
	}
	for _, c := range codes {
		if err := checkCode(c); err != nil {
			return err
		}
	}
	if err := s.calcReady(bridge.CapCalcExec); err != nil {
		return err
	}
	return s.efb.link.Send(bridge.EncodeCalcExec(0, bridge.CalcNone, codes...))
}

// EvalCalc runs code and returns its result of the given kind, for example
// the number of "(L:XMLVAR_Baro1_Mode)". It waits for the bridge's answer
// until ctx is done, or at most 5 s.
func (s *FS2020) EvalCalc(ctx context.Context, code string, kind bridge.CalcKind) (bridge.CalcValue, error) {
	if err := checkCode(code); err != nil {
		return bridge.CalcValue{}, err
	}
	if err := s.calcReady(bridge.CapCalcExec); err != nil {
		return bridge.CalcValue{}, err
	}
	c := &s.calc
	ch := make(chan bridge.CalcResult, 1)
	c.mu.Lock()
	c.nextReq++
	id := c.nextReq
	if c.waiting == nil {
		c.waiting = make(map[int64]chan bridge.CalcResult)
	}
	c.waiting[id] = ch
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		delete(c.waiting, id)
		c.mu.Unlock()
	}()

	if err := s.efb.link.Send(bridge.EncodeCalcExec(id, kind, code)); err != nil {
		return bridge.CalcValue{}, err
	}
	ctx, cancel := context.WithTimeout(ctx, evalTimeout)
	defer cancel()
	select {
	case res := <-ch:
		if res.Status != bridge.StatusOK {
			return bridge.CalcValue{}, fmt.Errorf("%w: %s", ErrCalcFailed, code)
		}
		return res.Value, nil
	case <-ctx.Done():
		return bridge.CalcValue{}, fmt.Errorf("msfs: calculator code %q: %w", code, ctx.Err())
	}
}

// WatchCalc asks for fn to be called with the value of code now and each
// time it changes: for numbers, by more than epsilon. The bridge evaluates
// it every 50 ms. Watches may be added before the bridge connects, and are
// sent again whenever it (re)connects. fn runs on the SimConnect dispatch
// goroutine and must not block. It returns the id for UnwatchCalc.
func (s *FS2020) WatchCalc(code string, kind bridge.CalcKind, epsilon float64, fn func(bridge.CalcValue)) (uint32, error) {
	if err := checkCode(code); err != nil {
		return 0, err
	}
	if kind != bridge.CalcString {
		kind = bridge.CalcNumber
	}
	c := &s.calc
	c.mu.Lock()
	c.nextWatch++
	w := bridge.Watch{ID: c.nextWatch, Code: code, Kind: kind, Epsilon: epsilon}
	if c.watches == nil {
		c.watches = make(map[uint32]*calcWatch)
	}
	c.watches[w.ID] = &calcWatch{w: w, fn: fn}
	c.mu.Unlock()

	if s.calcReady(bridge.CapCalcWatch) == nil {
		if err := s.efb.link.Send(bridge.EncodeWatchSet(w)); err != nil {
			return w.ID, err
		}
	}
	return w.ID, nil
}

// UnwatchCalc removes a watch added by WatchCalc.
func (s *FS2020) UnwatchCalc(id uint32) error {
	c := &s.calc
	c.mu.Lock()
	_, ok := c.watches[id]
	delete(c.watches, id)
	c.mu.Unlock()
	if !ok || s.calcReady(bridge.CapCalcWatch) != nil {
		return nil
	}
	return s.efb.link.Send(bridge.EncodeWatchSet(bridge.Watch{ID: id}))
}

// calcHello sends every watch to a bridge that has just said HELLO: it
// dropped any it had (PROTOCOL.md).
func (s *FS2020) calcHello(h bridge.Hello) {
	if !h.Has(bridge.CapCalcWatch) {
		return
	}
	c := &s.calc
	c.mu.Lock()
	ws := make([]bridge.Watch, 0, len(c.watches))
	for _, w := range c.watches {
		ws = append(ws, w.w)
	}
	c.mu.Unlock()
	if len(ws) == 0 {
		return
	}
	if err := s.efb.link.Send(bridge.EncodeWatchSet(ws...)); err != nil {
		slog.Error("msfs: sending watches to the bridge", "error", err)
	}
}

// calcMessage handles CALC_RESULT and WATCH_VALUES.
func (s *FS2020) calcMessage(m bridge.Message) {
	c := &s.calc
	switch m.Type {
	case bridge.MsgCalcResult:
		res, err := bridge.DecodeCalcResult(m)
		if err != nil {
			slog.Error("msfs: bridge calc result", "error", err)
			return
		}
		c.mu.Lock()
		ch := c.waiting[res.RequestID]
		delete(c.waiting, res.RequestID)
		c.mu.Unlock()
		if ch != nil {
			ch <- res // buffered; one answer per id
		}
	case bridge.MsgWatchValues:
		vs, err := bridge.DecodeWatchValues(m)
		if err != nil {
			slog.Error("msfs: bridge watch values", "error", err)
		}
		for _, v := range vs {
			c.mu.Lock()
			w := c.watches[v.ID]
			c.mu.Unlock()
			if w != nil && w.fn != nil {
				w.fn(v.Value)
			}
		}
	}
}
