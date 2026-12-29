package sim

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/panels/sim/simtest"
)

// fakeSimulator is a simulator whose state a test sets.
type fakeSimulator struct {
	state   atomic.Int32
	refuse  atomic.Bool
	connect atomic.Int32 // times connected
}

func (f *fakeSimulator) set(s fs.SimState) { f.state.Store(int32(s)) }

func (f *fakeSimulator) plugin(id, title string) fs.Simulator {
	return fs.Simulator{ID: id, Title: title, Link: "a test",
		State: func(context.Context) fs.SimState { return fs.SimState(f.state.Load()) },
		Connect: func(context.Context) (fs.FlightSimulatorInterface, error) {
			if f.refuse.Load() {
				return nil, errors.New("refused")
			}
			f.connect.Add(1)
			return simtest.New(), nil
		}}
}

// The demo aircraft runs only when it is turned on, and ends when it is
// turned off or a simulator starts on this host, so the gateway steps down
// and the next election finds the real one.
func TestDemoHooks(t *testing.T) {
	old := demoCheck
	demoCheck = 10 * time.Millisecond
	t.Cleanup(func() { demoCheck = old })

	var on atomic.Bool
	var real fakeSimulator
	h := Hooks{NoReal: true, Extensions: []Extension{},
		DemoOn:     on.Load,
		NewDemo:    func() fs.FlightSimulatorInterface { return simtest.New() },
		Simulators: []fs.Simulator{real.plugin("xplane", "X-Plane")},
		RealFound:  func(string) { on.Store(false) }}
	if _, err := h.Connect(context.Background()); err == nil {
		t.Fatal("connected with the demo off")
	}

	on.Store(true)
	sp, err := h.Connect(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !sp.Connected() || sp.Descriptor().Caps[0] != "sim.FAKE" {
		t.Fatalf("demo sim panel %v %v", sp.Connected(), sp.Descriptor().Caps)
	}
	on.Store(false)
	waitDisconnected(t, sp.Connected)

	// NoReal: a real simulator is never looked for, so it can't end the demo
	on.Store(true)
	real.set(fs.SimReady)
	sp, _ = h.Connect(context.Background())
	time.Sleep(50 * time.Millisecond)
	if !sp.Connected() {
		t.Fatal("-nosim demo ended for a real simulator")
	}
	sp.Close()

	// without NoReal, a simulator that runs ends the demo and turns it off,
	// whether or not it can be connected yet
	h.NoReal = false
	for _, st := range []fs.SimState{fs.SimNoFlight, fs.SimNoAnswer, fs.SimReady} {
		real.set(fs.SimNotRunning)
		on.Store(true)
		sp, err := h.Connect(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		time.Sleep(30 * time.Millisecond)
		if !sp.Connected() || !sp.(*Panel).StandIn() {
			t.Fatal("demo ended with no simulator")
		}
		real.set(st)
		waitDisconnected(t, sp.Connected)
		if on.Load() {
			t.Fatalf("state %d: the demo is still turned on", st)
		}
	}
}

// Only one simulator is connected: the first that is ready. While one runs
// but can't be connected, the demo does not start.
func TestConnectOneSimulator(t *testing.T) {
	var a, b fakeSimulator
	var found []string
	why := "not told"
	h := Hooks{Extensions: []Extension{},
		DemoOn:     func() bool { return true }, // also with an app that leaves it on
		NewDemo:    func() fs.FlightSimulatorInterface { t.Error("the demo started"); return simtest.New() },
		Simulators: []fs.Simulator{a.plugin("msfs", "MSFS"), b.plugin("xplane", "X-Plane")},
		RealFound:  func(title string) { found = append(found, title) },
		Waiting:    func(w string) { why = w }}
	for _, c := range []struct {
		name         string
		a, b         fs.SimState
		refuse       bool // a refuses the connection
		wantA, wantB int32
		why          string
	}{
		{"both ready", fs.SimReady, fs.SimReady, false, 1, 0, ""},
		{"second ready", fs.SimNotRunning, fs.SimReady, false, 0, 1, ""},
		{"first at its menu", fs.SimNoFlight, fs.SimReady, false, 0, 1, ""},
		{"at its menu", fs.SimNotRunning, fs.SimNoFlight, false, 0, 0, "xplane.flight"},
		{"no answer", fs.SimNotRunning, fs.SimNoAnswer, false, 0, 0, "xplane.answer"},
		{"refused", fs.SimReady, fs.SimNotRunning, true, 0, 0, "msfs.answer"},
	} {
		a.set(c.a)
		b.set(c.b)
		a.refuse.Store(c.refuse)
		a.connect.Store(0)
		b.connect.Store(0)
		found = nil
		sp, err := h.Connect(context.Background())
		if ok := c.wantA+c.wantB > 0; (err == nil) != ok {
			t.Errorf("%s: error %v", c.name, err)
		}
		if err == nil {
			if sp.(*Panel).StandIn() {
				t.Errorf("%s: a real simulator is a stand-in", c.name)
			}
			sp.Close()
		}
		if a.connect.Load() != c.wantA || b.connect.Load() != c.wantB || why != c.why || len(found) == 0 {
			t.Errorf("%s: connected %d and %d, waiting %q, found %v", c.name, a.connect.Load(), b.connect.Load(), why, found)
		}
	}
}

func waitDisconnected(t *testing.T, connected func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for connected() {
		if time.Now().After(deadline) {
			t.Fatal("the demo did not end")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
