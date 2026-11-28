package sim

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/msfs"
	"github.com/irai/fshub/msfs/bridge"
	"github.com/irai/fshub/panels/sim/simtest"
	"github.com/irai/fshub/panels/simcalc"
)

// calcFake is a simulator that runs calculator code, as msfs.FS2020 with
// the bridge does.
type calcFake struct {
	*simtest.FakeSim
	noBridge bool

	mu        sync.Mutex
	execs     [][]string
	next      uint32
	watches   map[uint32]string
	fns       map[uint32]func(bridge.CalcValue)
	unwatched []uint32
}

func newCalcFake() *calcFake {
	return &calcFake{FakeSim: simtest.New(), watches: map[uint32]string{}, fns: map[uint32]func(bridge.CalcValue){}}
}

func (f *calcFake) ExecCalc(codes ...string) error {
	if f.noBridge {
		return msfs.ErrNoBridge
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.execs = append(f.execs, codes)
	return nil
}

func (f *calcFake) EvalCalc(ctx context.Context, code string, kind bridge.CalcKind) (bridge.CalcValue, error) {
	if kind == bridge.CalcString {
		return bridge.CalcValue{String: "text:" + code}, nil
	}
	return bridge.CalcValue{Number: 42}, nil
}

func (f *calcFake) WatchCalc(code string, kind bridge.CalcKind, eps float64, fn func(bridge.CalcValue)) (uint32, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.next++
	f.watches[f.next] = code
	f.fns[f.next] = fn
	return f.next, nil
}

func (f *calcFake) UnwatchCalc(id uint32) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.watches, id)
	delete(f.fns, id)
	f.unwatched = append(f.unwatched, id)
	return nil
}

// fire delivers a value for the sim watch of code.
func (f *calcFake) fire(code string, v bridge.CalcValue) bool {
	f.mu.Lock()
	var fn func(bridge.CalcValue)
	for id, c := range f.watches {
		if c == code {
			fn = f.fns[id]
		}
	}
	f.mu.Unlock()
	if fn == nil {
		return false
	}
	fn(v)
	return true
}

func (f *calcFake) watchCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.watches)
}

type sent struct {
	to   bus.Addr
	vals []labels.CalcValue
}

func newTestHub(f *calcFake) (*calcHub, *[]sent, *time.Time) {
	var mu sync.Mutex
	var out []sent
	now := time.Unix(1000, 0)
	h := newCalcHub(f, func(_ context.Context, to bus.Addr, rec []byte) error {
		mu.Lock()
		out = append(out, sent{to, labels.DecodeSimCalcValues(rec).Values})
		mu.Unlock()
		return nil
	})
	h.now = func() time.Time { return now }
	return h, &out, &now
}

// tickAndWait runs a tick and waits for its deliveries.
func tickAndWait(h *calcHub) {
	h.tick(context.Background())
	for {
		h.mu.Lock()
		busy := false
		for _, w := range h.watchers {
			busy = busy || w.sending
		}
		h.mu.Unlock()
		if !busy {
			return
		}
		time.Sleep(time.Millisecond)
	}
}

func watchCmd(from bus.Addr, ws ...labels.CalcWatch) bus.Cmd {
	return bus.Cmd{From: from, Rec: labels.SimCalcWatchCmd{Watches: ws}.Append(nil)}
}

func TestCalcHubSharesAndLeases(t *testing.T) {
	f := newCalcFake()
	h, out, now := newTestHub(f)

	baro := labels.CalcWatch{ID: 1, Kind: labels.CalcNumber, Code: "(L:BARO)"}
	if r := h.setWatches(watchCmd(10, baro)); r.Status != labels.StatusOK {
		t.Fatalf("status %d", r.Status)
	}
	// a second panel watching the same code shares the sim watch
	baro2 := baro
	baro2.ID = 7
	h.setWatches(watchCmd(20, baro2, labels.CalcWatch{ID: 8, Kind: labels.CalcString, Code: "(L:NAME)"}))
	if n := f.watchCount(); n != 2 {
		t.Fatalf("%d sim watches, want 2", n)
	}

	f.fire("(L:BARO)", bridge.CalcValue{Number: 1})
	tickAndWait(h)
	got := map[bus.Addr][]labels.CalcValue{}
	for _, s := range *out {
		got[s.to] = s.vals
	}
	if fmt.Sprint(got[10]) != "[{1 1 }]" || fmt.Sprint(got[20]) != "[{7 1 }]" {
		t.Fatalf("sent %+v", got)
	}

	// nothing changed: nothing sent
	*out = nil
	tickAndWait(h)
	if len(*out) != 0 {
		t.Fatalf("sent %+v without a change", *out)
	}

	// a panel that adds the same watch later gets the current value at once
	h.setWatches(watchCmd(30, labels.CalcWatch{ID: 2, Kind: labels.CalcNumber, Code: "(L:BARO)"}))
	tickAndWait(h)
	if len(*out) != 1 || (*out)[0].to != 30 || (*out)[0].vals[0].Number != 1 {
		t.Fatalf("new watcher got %+v", *out)
	}

	// panel 20 drops (L:NAME) from its set: its sim watch goes
	h.setWatches(watchCmd(20, baro2))
	if n := f.watchCount(); n != 1 {
		t.Fatalf("%d sim watches after removing (L:NAME), want 1", n)
	}

	// panels 10 and 30 stop renewing; panel 20 renews: the watch stays
	*now = now.Add(6 * time.Second)
	h.setWatches(watchCmd(20, baro2))
	*now = now.Add(6 * time.Second)
	tickAndWait(h)
	if n := f.watchCount(); n != 1 {
		t.Fatalf("%d sim watches, want 1", n)
	}
	h.mu.Lock()
	nw := len(h.watchers)
	h.mu.Unlock()
	if nw != 1 {
		t.Fatalf("%d leases, want 1 (panel 20)", nw)
	}
	// panel 20's lease runs out too
	*now = now.Add(11 * time.Second)
	tickAndWait(h)
	if n := f.watchCount(); n != 0 {
		t.Fatalf("%d sim watches after every lease ran out", n)
	}

	// bad watches are refused, good ones in the same set kept
	r := h.setWatches(watchCmd(40, labels.CalcWatch{ID: 1, Kind: labels.CalcNumber}, labels.CalcWatch{ID: 2, Kind: 9, Code: "1"},
		labels.CalcWatch{ID: 3, Kind: labels.CalcNumber, Code: "(L:OK)"}))
	if r.Status != labels.StatusError || f.watchCount() != 1 {
		t.Fatalf("status %d, %d sim watches", r.Status, f.watchCount())
	}
}

func TestCalcHubExec(t *testing.T) {
	f := newCalcFake()
	h, _, _ := newTestHub(f)
	ctx := context.Background()
	exec := func(cmd labels.SimCalcCmd) bus.Result { return h.exec(ctx, bus.Cmd{Rec: cmd.Append(nil)}) }

	if r := exec(labels.SimCalcCmd{Codes: []string{"(>H:A)", "(>H:B)"}}); r.Status != labels.StatusOK {
		t.Fatalf("exec status %d", r.Status)
	}
	if fmt.Sprint(f.execs) != "[[(>H:A) (>H:B)]]" {
		t.Errorf("execs %v", f.execs)
	}
	r := exec(labels.SimCalcCmd{Kind: labels.CalcNumber, Codes: []string{"(L:Y)"}})
	if r.Status != labels.StatusOK || labels.DecodeCalcValue(r.Rec).Number != 42 {
		t.Errorf("eval %d %+v", r.Status, labels.DecodeCalcValue(r.Rec))
	}
	if r := exec(labels.SimCalcCmd{Kind: labels.CalcNumber, Codes: []string{"1", "2"}}); r.Status != labels.StatusError {
		t.Errorf("eval of two codes: status %d", r.Status)
	}
	if r := exec(labels.SimCalcCmd{}); r.Status != labels.StatusError {
		t.Errorf("no code: status %d", r.Status)
	}
	f.noBridge = true
	if r := exec(labels.SimCalcCmd{Codes: []string{"1"}}); r.Status != labels.StatusUnsupported {
		t.Errorf("no bridge: status %d", r.Status)
	}
}

type calcHooks struct{ sim *calcFake }

func (h calcHooks) Connect(context.Context) (bus.SimPanel, error) {
	p := New(h.sim)
	p.AddExtension(Calc{})
	return p, nil
}

type calcProbe struct {
	ready chan bus.Port
}

func (p *calcProbe) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor("fshub.switches", bus.KindHardwareNative)
	simcalc.Describe(&d)
	return d
}

func (p *calcProbe) Run(ctx context.Context, port bus.Port) error {
	p.ready <- port
	<-ctx.Done()
	return nil
}

// A panel on another instance uses panels/simcalc against the sim panel.
func TestCalcOnTheBus(t *testing.T) { synctest.Test(t, testCalcOnTheBus) }

func testCalcOnTheBus(t *testing.T) {
	net := bus.NewMemNet()
	fake := newCalcFake()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	var ins []*bus.Instance
	for i := 0; i < 2; i++ {
		cfg := bus.Config{InstanceID: uint64(i + 1), Transport: net.Endpoint(fmt.Sprint(i)), Timing: bus.FastTiming(), Logger: quiet}
		if i == 0 {
			cfg.Sim = calcHooks{fake}
		}
		in, _ := bus.New(cfg)
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		go in.Run(ctx)
		ins = append(ins, in)
	}
	pr := &calcProbe{ready: make(chan bus.Port, 1)}
	ins[1].AddPanel("sw", pr)
	port := <-pr.ready
	c := simcalc.New(port)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	// wait for Run to drop its lease: the bubble's clock stops once the
	// test returns, and the drop has a timeout
	t.Cleanup(func() { cancel(); <-done })
	go func() { c.Run(ctx); close(done) }()

	got := make(chan simcalc.Value, 4)
	c.Watch("(L:XMLVAR_Baro1_Mode)", simcalc.Number, 0, func(v simcalc.Value) { got <- v })

	deadline := time.Now().Add(5 * time.Second)
	// the first set may go out before the sim panel is up: the renewal
	// (every 3 s) brings it
	for !fake.fire("(L:XMLVAR_Baro1_Mode)", bridge.CalcValue{Number: 2}) {
		if time.Now().After(deadline) {
			t.Fatal("the watch never reached the simulator")
		}
		time.Sleep(10 * time.Millisecond)
	}
	select {
	case v := <-got:
		if v.Number != 2 {
			t.Errorf("value %+v", v)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no SIM_CALC_VALUES")
	}

	if err := c.Exec(context.Background(), "(>H:AS530_ENT_Push)"); err != nil {
		t.Fatal(err)
	}
	fake.mu.Lock()
	execs := fmt.Sprint(fake.execs)
	fake.mu.Unlock()
	if execs != "[[(>H:AS530_ENT_Push)]]" {
		t.Errorf("execs %s", execs)
	}
	if v, err := c.Eval(context.Background(), "(L:NAME)", simcalc.String); err != nil || v.String != "text:(L:NAME)" {
		t.Errorf("eval %+v %v", v, err)
	}
}
