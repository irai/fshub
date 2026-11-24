// Package simcalc lets a panel run gauge calculator code (RPN) in the
// simulator through the sim panel: SIM_CALC to run or evaluate code, and
// SIM_CALC_WATCH / SIM_CALC_VALUES to follow values. Complex aircraft keep
// much of their cockpit in local variables (L:), panel events (H:) and input
// events (B:) that SIM_SET can't reach; calculator code reaches all of them.
//
// Only MSFS with the fshub bridge runs calculator code. Elsewhere the sim
// panel answers unsupported (bus.ErrUnsupported) and watches get no values.
package simcalc

import (
	"context"
	"errors"
	"log/slog"
	"sort"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
)

// Kind says which result of calculator code a panel wants.
type Kind = uint8

// Result kinds.
const (
	Number Kind = labels.CalcNumber
	String Kind = labels.CalcString
)

// Value is the result of calculator code.
type Value struct {
	Number float64
	String string
}

// Exec runs codes in the simulator, in order and in one sim frame, without
// a result. Use it for events, for example "(>H:AS530_ENT_Push)" or
// "1 (>L:XMLVAR_Baro1_Mode)". Send a burst (a fast knob) as one call.
func Exec(ctx context.Context, port bus.Port, codes ...string) error {
	if len(codes) == 0 {
		return nil
	}
	res, err := port.Command(ctx, bus.ToRole("sim"), labels.CmdSimCalc, labels.SimCalcCmd{Codes: codes}.Append(nil))
	return resultErr(res, err)
}

// Eval runs code and returns its result of the given kind, for example the
// number of "(L:XMLVAR_Baro1_Mode)".
func Eval(ctx context.Context, port bus.Port, code string, kind Kind) (Value, error) {
	res, err := port.Command(ctx, bus.ToRole("sim"), labels.CmdSimCalc, labels.SimCalcCmd{Kind: kind, Codes: []string{code}}.Append(nil))
	if err := resultErr(res, err); err != nil {
		return Value{}, err
	}
	v := labels.DecodeCalcValue(res.Rec)
	return Value{Number: v.Number, String: v.String}, nil
}

func resultErr(res bus.Result, err error) error {
	if err != nil {
		return err
	}
	if res.Status != labels.StatusOK {
		if len(res.Rec) > 0 {
			return errors.New("simcalc: " + string(res.Rec))
		}
		return errors.New("simcalc: the sim panel could not run the code")
	}
	return nil
}

// Describe adds what a panel using a Client accepts to its descriptor:
// call it from the panel's Descriptor.
func Describe(d *bus.Descriptor) {
	d.Accepts = append(d.Accepts, labels.CmdSimCalcValues)
}

type watch struct {
	w  labels.CalcWatch
	fn func(Value)
}

// Client holds a panel's watches and keeps their lease with the sim panel
// (labels.SimCalcWatchCmd). It is safe for concurrent use.
type Client struct {
	port  bus.Port
	renew time.Duration
	kick  chan struct{}

	mu      sync.Mutex
	next    uint32
	watches map[uint32]*watch
}

// New returns a client for the panel behind port and serves
// SIM_CALC_VALUES on it. Call Run to send the watches, and Describe from the
// panel's Descriptor.
func New(port bus.Port) *Client {
	c := &Client{port: port, renew: labels.CalcRenewSeconds * time.Second, kick: make(chan struct{}, 1),
		watches: map[uint32]*watch{}}
	port.Serve(labels.CmdSimCalcValues, c.values)
	return c
}

// Exec is the package Exec on the client's port.
func (c *Client) Exec(ctx context.Context, codes ...string) error { return Exec(ctx, c.port, codes...) }

// Eval is the package Eval on the client's port.
func (c *Client) Eval(ctx context.Context, code string, kind Kind) (Value, error) {
	return Eval(ctx, c.port, code, kind)
}

// Watch asks for fn to be called with the value of code now and each time
// it changes: for numbers, by more than epsilon. The sim panel evaluates it
// every 50 ms. fn runs on a bus goroutine and must not block. It returns the
// id for Unwatch.
func (c *Client) Watch(code string, kind Kind, epsilon float64, fn func(Value)) uint32 {
	if kind != String {
		kind = Number
	}
	c.mu.Lock()
	c.next++
	id := c.next
	c.watches[id] = &watch{w: labels.CalcWatch{ID: id, Kind: kind, Epsilon: epsilon, Code: code}, fn: fn}
	c.mu.Unlock()
	c.changed()
	return id
}

// Unwatch removes a watch.
func (c *Client) Unwatch(id uint32) {
	c.mu.Lock()
	delete(c.watches, id)
	c.mu.Unlock()
	c.changed()
}

func (c *Client) changed() {
	select {
	case c.kick <- struct{}{}:
	default:
	}
}

func (c *Client) set() labels.SimCalcWatchCmd {
	c.mu.Lock()
	defer c.mu.Unlock()
	var cmd labels.SimCalcWatchCmd
	for _, w := range c.watches {
		cmd.Watches = append(cmd.Watches, w.w)
	}
	sort.Slice(cmd.Watches, func(i, j int) bool { return cmd.Watches[i].ID < cmd.Watches[j].ID })
	return cmd
}

// Run sends the watch set when it changes and renews it every few seconds,
// until ctx ends. It sends nothing while the panel has no watches and never
// had any.
func (c *Client) Run(ctx context.Context) {
	tk := time.NewTicker(c.renew)
	defer tk.Stop()
	sent := false
	for {
		select {
		case <-ctx.Done():
			if sent { // drop the lease now rather than when it runs out
				dctx, cancel := context.WithTimeout(context.Background(), time.Second)
				c.port.Command(dctx, bus.ToRole("sim"), labels.CmdSimCalcWatch, labels.SimCalcWatchCmd{}.Append(nil))
				cancel()
			}
			return
		case <-c.kick:
		case <-tk.C:
		}
		cmd := c.set()
		if len(cmd.Watches) == 0 && !sent {
			continue
		}
		cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		res, err := c.port.Command(cctx, bus.ToRole("sim"), labels.CmdSimCalcWatch, cmd.Append(nil))
		cancel()
		if err := resultErr(res, err); err != nil {
			slog.Debug("simcalc: sending watches", "error", err)
			continue
		}
		sent = len(cmd.Watches) > 0
	}
}

func (c *Client) values(cmd bus.Cmd) bus.Result {
	for _, v := range labels.DecodeSimCalcValues(cmd.Rec).Values {
		c.mu.Lock()
		w := c.watches[v.ID]
		c.mu.Unlock()
		if w != nil && w.fn != nil {
			w.fn(Value{Number: v.Number, String: v.String})
		}
	}
	return bus.OK
}
