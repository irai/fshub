package sim

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/panels/sim/simtest"
)

func count(list []string, prefix string) int {
	n := 0
	for _, s := range list {
		if strings.HasPrefix(s, prefix) {
			n++
		}
	}
	return n
}

func TestCoalesceSteps(t *testing.T) {
	fake := simtest.New()
	p := New(fake)
	defer p.Close()
	v := fs.InstrumentHeadingBug
	for _, n := range []int{1, 1, -1, 1} { // net +2, within one window
		if err := p.writes().inc(v, 0, n); err != nil {
			t.Fatal(err)
		}
	}
	if got := fake.SetsCopy(); len(got) != 1 || got[0] != "inc HEADING_BUG 0 1" {
		t.Fatalf("first step not sent at once: %v", got)
	}
	time.Sleep(3 * coalesceWindow)
	got := fake.SetsCopy()
	if count(got, "inc HEADING_BUG 0 1") != 2 || len(got) != 2 {
		t.Fatalf("steps after the window = %v, want two steps up", got)
	}
}

func TestCoalesceLevels(t *testing.T) {
	fake := simtest.New()
	p := New(fake)
	defer p.Close()
	throttle := fs.FindVariable("THROTTLE")
	for i := 1; i <= 10; i++ {
		p.writes().set(throttle, 1, float32(i*10))
	}
	time.Sleep(3 * coalesceWindow)
	got := fake.SetsCopy()
	if fmt.Sprint(got) != "[set THROTTLE 1 10 set THROTTLE 1 100]" {
		t.Fatalf("throttle writes = %v, want the first and the last", got)
	}
	// actions are never merged
	swap := fs.FindVariable("COM_RADIO_STANDBY_SWAP")
	p.writes().set(swap, 1, 1)
	p.writes().set(swap, 1, 1)
	if n := count(fake.SetsCopy(), "set COM_RADIO_STANDBY_SWAP"); n != 2 {
		t.Fatalf("%d swaps sent, want 2", n)
	}
}

func TestSteps(t *testing.T) {
	for v, want := range map[float32]int{1: 1, -1: -1, 0.3: 1, -0.2: -1, 3: 3, 2.6: 3, 1000: maxSteps, -1000: -maxSteps, 0: 0} {
		if got := steps(v); got != want {
			t.Errorf("steps(%v) = %d, want %d", v, got, want)
		}
	}
}

func TestDemand(t *testing.T) {
	want := map[labels.Label]bool{labels.Attitude: true, labels.ComNav: true}
	d := Demand(func(l labels.Label) bool { return want[l] })
	if d[fs.GroupCore] != 50 || d[fs.GroupRadio] != 5 || d[fs.GroupAutopilot] != 1 || d[fs.GroupTraffic] != 0 {
		t.Errorf("Demand = %v", d)
	}
	d = Demand(func(labels.Label) bool { return false })
	for g, hz := range d {
		if g == fs.GroupTraffic && hz != 0 || g != fs.GroupTraffic && hz != 1 {
			t.Errorf("nothing wanted: %s at %v Hz", g, hz)
		}
	}
}

// TestDemandFollowsSubscribers: a panel that shows attitude raises the
// core group to attitude's rate; when it leaves, the group drops to once a
// second.
func TestDemandFollowsSubscribers(t *testing.T) { synctest.Test(t, testDemandFollowsSubscribers) }

func testDemandFollowsSubscribers(t *testing.T) {
	net := bus.NewMemNet()
	fake := simtest.New()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	var ins []*bus.Instance
	for i := 0; i < 2; i++ {
		cfg := bus.Config{InstanceID: uint64(i + 1), Transport: net.Endpoint(fmt.Sprint(i)), Timing: bus.FastTiming(), Logger: quiet}
		if i == 0 {
			cfg.Sim = fakeHooks{fake}
		}
		in, _ := bus.New(cfg)
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		go in.Run(ctx)
		ins = append(ins, in)
	}
	waitCore := func(want float64) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for {
			if hz, ok := fake.DemandOf(fs.GroupCore); ok && hz == want {
				return
			}
			if time.Now().After(deadline) {
				hz, _ := fake.DemandOf(fs.GroupCore)
				t.Fatalf("core group at %v Hz, want %v", hz, want)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	waitCore(1)
	pr := &probe{d: bus.NewDescriptor("garmin.gdu", bus.KindSoftware), ready: make(chan bus.Port, 1)}
	pr.d.Subscribes = []labels.Label{labels.Attitude}
	ins[1].AddPanel("gdu", pr)
	<-pr.ready
	waitCore(50)
	ins[1].RemovePanel("gdu")
	waitCore(1)
}

// quietSim reports no new data: the sim panel should not encode it again
// until the once-a-second floor.
type quietSim struct {
	*simtest.FakeSim
	reads atomic.Int32
}

func (q *quietSim) Changes() uint64 { return 7 }
func (q *quietSim) GetCoreInstruments() fs.CoreInstruments {
	q.reads.Add(1)
	return q.FakeSim.GetCoreInstruments()
}

func TestPublishOnChange(t *testing.T) { synctest.Test(t, testPublishOnChange) }

func testPublishOnChange(t *testing.T) {
	q := &quietSim{FakeSim: simtest.New()}
	p := New(q)
	defer p.Close()
	net := bus.NewMemNet()
	in, _ := bus.New(bus.Config{InstanceID: 1, Transport: net.Endpoint("0"), Timing: bus.FastTiming(),
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil))})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go in.Run(ctx)
	in.AddPanel("sim", p)
	time.Sleep(500 * time.Millisecond)
	// one fast and one slow publish when it starts (each reads the core
	// instruments, the fast one twice through Track), then nothing until
	// the floor
	if n := q.reads.Load(); n > 4 {
		t.Errorf("core instruments read %d times in 0.5 s with no new data", n)
	}
}
