package sim

import (
	"context"
	"errors"
	"log/slog"
	"sort"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/msfs"
	"github.com/irai/fshub/msfs/bridge"
)

// Calc gives panels gauge calculator code in MSFS through the fshub bridge
// (msfs/bridge/PROTOCOL.md, "Calculator code"): SIM_CALC runs or evaluates
// code, SIM_CALC_WATCH sets a panel's watches and SIM_CALC_VALUES carries
// their changes back. This is how panels reach the L-vars, H-events and
// B-events of complex aircraft, which SIM_SET can't.
//
// Watches are leases (labels.SimCalcWatchCmd): a panel sends its whole set
// every few seconds, so a new gateway rebuilds them and the gateway holds
// nothing that can't be rebuilt. Panels watching the same code share one
// bridge watch.
type Calc struct{}

// calcSim is what Calc needs from the simulator handler (*msfs.FS2020).
type calcSim interface {
	ExecCalc(codes ...string) error
	EvalCalc(ctx context.Context, code string, kind bridge.CalcKind) (bridge.CalcValue, error)
	WatchCalc(code string, kind bridge.CalcKind, epsilon float64, fn func(bridge.CalcValue)) (uint32, error)
	UnwatchCalc(id uint32) error
}

// Describe implements Extension. The commands are accepted with any
// simulator; without MSFS and its bridge they answer unsupported.
func (Calc) Describe(d *bus.Descriptor) {
	d.Accepts = append(d.Accepts, labels.CmdSimCalc, labels.CmdSimCalcWatch)
	d.Caps = append(d.Caps, CapCalc)
}

// DescribeSim implements SimDescriber: the capability only with a
// simulator that runs calculator code.
func (Calc) DescribeSim(p *Panel, d *bus.Descriptor) {
	d.Accepts = append(d.Accepts, labels.CmdSimCalc, labels.CmdSimCalcWatch)
	if _, ok := p.Sim.(calcSim); ok {
		d.Caps = append(d.Caps, CapCalc)
	}
}

// Run implements Extension.
func (Calc) Run(ctx context.Context, p *Panel, port bus.Port) {
	cs, ok := p.Sim.(calcSim)
	if !ok {
		unsupported := func(bus.Cmd) bus.Result { return bus.Result{Status: labels.StatusUnsupported} }
		port.Serve(labels.CmdSimCalc, unsupported)
		port.Serve(labels.CmdSimCalcWatch, unsupported)
		<-ctx.Done()
		return
	}
	h := newCalcHub(cs, func(ctx context.Context, to bus.Addr, rec []byte) error {
		_, err := port.Command(ctx, bus.To(to), labels.CmdSimCalcValues, rec)
		return err
	})
	port.Serve(labels.CmdSimCalc, func(c bus.Cmd) bus.Result { return h.exec(ctx, c) })
	port.Serve(labels.CmdSimCalcWatch, h.setWatches)
	h.run(ctx)
}

// calcFlush is how often changed watch values go out to panels: the
// bridge evaluates watches at the same rate.
const calcFlush = 50 * time.Millisecond

type watchKey struct {
	code string
	kind uint8
	eps  float64
}

type watchSub struct {
	addr bus.Addr
	id   uint32
}

// sharedWatch is one bridge watch and the panel watches it serves.
type sharedWatch struct {
	simID uint32
	have  bool
	val   labels.CalcValueRec
	subs  map[watchSub]bool
}

// calcWatcher is one panel's lease.
type calcWatcher struct {
	expires time.Time
	watches map[uint32]watchKey
	pending map[uint32]labels.CalcValueRec // changed, not yet sent
	sending bool
}

type calcHub struct {
	sim  calcSim
	send func(ctx context.Context, to bus.Addr, rec []byte) error
	now  func() time.Time

	mu       sync.Mutex
	shared   map[watchKey]*sharedWatch
	watchers map[bus.Addr]*calcWatcher
}

func newCalcHub(sim calcSim, send func(ctx context.Context, to bus.Addr, rec []byte) error) *calcHub {
	return &calcHub{sim: sim, send: send, now: time.Now,
		shared: map[watchKey]*sharedWatch{}, watchers: map[bus.Addr]*calcWatcher{}}
}

// calcStatus maps a handler error to a command result: a simulator or
// bridge that can't run calculator code is unsupported, not an error.
func calcStatus(err error) bus.Result {
	if errors.Is(err, msfs.ErrNoBridge) || errors.Is(err, msfs.ErrCalcUnsupported) {
		return bus.Result{Status: labels.StatusUnsupported, Rec: []byte(err.Error())}
	}
	return fail(err)
}

func (h *calcHub) exec(ctx context.Context, c bus.Cmd) bus.Result {
	cmd := labels.DecodeSimCalc(c.Rec)
	if len(cmd.Codes) == 0 {
		return fail(errors.New("sim: SIM_CALC without code"))
	}
	if cmd.Kind == labels.CalcNone {
		if err := h.sim.ExecCalc(cmd.Codes...); err != nil {
			return calcStatus(err)
		}
		return bus.OK
	}
	if len(cmd.Codes) != 1 {
		return fail(errors.New("sim: SIM_CALC with a result takes one code"))
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	v, err := h.sim.EvalCalc(ctx, cmd.Codes[0], bridge.CalcKind(cmd.Kind))
	if err != nil {
		return calcStatus(err)
	}
	return bus.Result{Status: labels.StatusOK, Rec: labels.CalcValueRec{Number: v.Number, String: v.String}.Append(nil)}
}

// setWatches applies a panel's SIM_CALC_WATCH: its whole set.
func (h *calcHub) setWatches(c bus.Cmd) bus.Result {
	cmd := labels.DecodeSimCalcWatch(c.Rec)
	h.mu.Lock()
	defer h.mu.Unlock()
	w := h.watchers[c.From]
	if w == nil {
		w = &calcWatcher{watches: map[uint32]watchKey{}, pending: map[uint32]labels.CalcValueRec{}}
		h.watchers[c.From] = w
	}
	var bad error
	want := map[uint32]watchKey{}
	for _, x := range cmd.Watches {
		if x.Code == "" || len(x.Code) > bridge.MaxCalcCode || (x.Kind != labels.CalcNumber && x.Kind != labels.CalcString) {
			bad = errors.New("sim: SIM_CALC_WATCH with a bad watch")
			continue
		}
		want[x.ID] = watchKey{code: x.Code, kind: x.Kind, eps: x.Epsilon}
	}
	for id, k := range w.watches {
		if nk, ok := want[id]; !ok || nk != k {
			h.unsubscribeLocked(watchSub{c.From, id}, k)
			delete(w.watches, id)
			delete(w.pending, id)
		}
	}
	for id, k := range want {
		if _, ok := w.watches[id]; ok {
			continue
		}
		sw, err := h.subscribeLocked(watchSub{c.From, id}, k)
		if err != nil {
			bad = err
			continue
		}
		w.watches[id] = k
		if sw.have {
			w.pending[id] = sw.val // a new watch gets the current value
		}
	}
	w.expires = h.now().Add(labels.CalcLeaseSeconds * time.Second)
	if len(w.watches) == 0 {
		delete(h.watchers, c.From)
	}
	if bad != nil {
		return fail(bad)
	}
	return bus.OK
}

func (h *calcHub) subscribeLocked(s watchSub, k watchKey) (*sharedWatch, error) {
	sw := h.shared[k]
	if sw == nil {
		sw = &sharedWatch{subs: map[watchSub]bool{}}
		// msfs keeps the watch while the bridge is away and sends it when
		// the bridge connects
		id, err := h.sim.WatchCalc(k.code, bridge.CalcKind(k.kind), k.eps, func(v bridge.CalcValue) { h.update(k, sw, v) })
		if err != nil {
			return nil, err
		}
		sw.simID = id
		h.shared[k] = sw
	}
	sw.subs[s] = true
	return sw, nil
}

func (h *calcHub) unsubscribeLocked(s watchSub, k watchKey) {
	sw := h.shared[k]
	if sw == nil {
		return
	}
	delete(sw.subs, s)
	if len(sw.subs) == 0 {
		delete(h.shared, k)
		if err := h.sim.UnwatchCalc(sw.simID); err != nil {
			slog.Debug("sim: unwatch calculator code", "error", err)
		}
	}
}

// update is the bridge's new value for a shared watch (on the SimConnect
// dispatch goroutine: it only records it).
func (h *calcHub) update(k watchKey, sw *sharedWatch, v bridge.CalcValue) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.shared[k] != sw {
		return // removed meanwhile
	}
	sw.have = true
	sw.val = labels.CalcValueRec{Number: v.Number, String: v.String}
	for s := range sw.subs {
		if w := h.watchers[s.addr]; w != nil {
			w.pending[s.id] = sw.val
		}
	}
}

// tick drops expired leases and starts a SIM_CALC_VALUES to each panel with
// changes and none in flight.
func (h *calcHub) tick(ctx context.Context) {
	h.mu.Lock()
	defer h.mu.Unlock()
	now := h.now()
	for addr, w := range h.watchers {
		if now.After(w.expires) {
			for id, k := range w.watches {
				h.unsubscribeLocked(watchSub{addr, id}, k)
			}
			delete(h.watchers, addr)
			continue
		}
		if w.sending || len(w.pending) == 0 {
			continue
		}
		var cmd labels.SimCalcValuesCmd
		for id, v := range w.pending {
			cmd.Values = append(cmd.Values, labels.CalcValue{ID: id, Number: v.Number, String: v.String})
		}
		sort.Slice(cmd.Values, func(i, j int) bool { return cmd.Values[i].ID < cmd.Values[j].ID })
		w.pending = map[uint32]labels.CalcValueRec{}
		w.sending = true
		go h.deliver(ctx, addr, w, cmd)
	}
}

func (h *calcHub) deliver(ctx context.Context, addr bus.Addr, w *calcWatcher, cmd labels.SimCalcValuesCmd) {
	cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	err := h.send(cctx, addr, cmd.Append(nil))
	cancel()
	h.mu.Lock()
	defer h.mu.Unlock()
	w.sending = false
	if err == nil {
		return
	}
	slog.Debug("sim: calculator values to panel", "addr", addr, "error", err)
	// try again with the next tick, unless newer values came meanwhile
	for _, v := range cmd.Values {
		if _, newer := w.pending[v.ID]; !newer {
			if _, still := w.watches[v.ID]; still {
				w.pending[v.ID] = labels.CalcValueRec{Number: v.Number, String: v.String}
			}
		}
	}
}

func (h *calcHub) run(ctx context.Context) {
	tk := time.NewTicker(calcFlush)
	defer tk.Stop()
	for {
		select {
		case <-ctx.Done():
			h.mu.Lock()
			for k, sw := range h.shared {
				h.sim.UnwatchCalc(sw.simID)
				delete(h.shared, k)
			}
			h.watchers = map[bus.Addr]*calcWatcher{}
			h.mu.Unlock()
			return
		case <-tk.C:
			h.tick(ctx)
		}
	}
}
