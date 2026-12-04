package bus

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus/labels"
)

// fakeSim is a simulator that can appear, disappear and refuse a second
// connection the way a single sim does.
type fakeSim struct {
	mu      sync.Mutex
	running bool
	conns   int32
}

func (s *fakeSim) set(running bool) {
	s.mu.Lock()
	s.running = running
	s.mu.Unlock()
}

func (s *fakeSim) up() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.running
}

type fakeHooks struct {
	sim     *fakeSim
	connect time.Duration // simulated connect time
}

func (h fakeHooks) Connect(ctx context.Context) (SimPanel, error) {
	time.Sleep(h.connect)
	if !h.sim.up() {
		return nil, errors.New("no sim")
	}
	atomic.AddInt32(&h.sim.conns, 1)
	d := NewDescriptor("fshub.sim", KindSim)
	d.Roles = []string{"sim"}
	d.Accepts = []labels.Cmd{labels.CmdSimSet}
	return &fakeSimPanel{sim: h.sim, desc: d}, nil
}

type fakeSimPanel struct {
	sim    *fakeSim
	desc   Descriptor
	closed atomic.Bool
}

func (p *fakeSimPanel) Descriptor() Descriptor { return p.desc }
func (p *fakeSimPanel) Run(ctx context.Context, port Port) error {
	port.Serve(labels.CmdSimSet, func(Cmd) Result { return OK })
	tk := time.NewTicker(5 * time.Millisecond)
	defer tk.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tk.C:
			port.Publish(labels.GPSPosition, Normal, labels.GPSPositionRec{Fix: true}.Append(nil))
		}
	}
}
func (p *fakeSimPanel) Connected() bool { return !p.closed.Load() && p.sim.up() }
func (p *fakeSimPanel) Close() error {
	if !p.closed.Swap(true) {
		atomic.AddInt32(&p.sim.conns, -1)
	}
	return nil
}

func gateways(c *cockpit) []*Instance {
	var out []*Instance
	for _, in := range c.insts {
		if r, _ := in.Role(); r == RoleGateway {
			out = append(out, in)
		}
	}
	return out
}

func TestElectionSingleGateway(t *testing.T) { synctest.Test(t, testElectionSingleGateway) }

func testElectionSingleGateway(t *testing.T) {
	sim := &fakeSim{running: true}
	// two instances on the FS host (both can connect), one Pi
	c := newCockpit(t, 3, func(i int, cfg *Config) {
		if i < 2 {
			cfg.Sim = fakeHooks{sim: sim}
		}
	})
	eventually(t, "one gateway, seen by everyone", func() bool {
		gws := gateways(c)
		if len(gws) != 1 {
			return false
		}
		for _, in := range c.insts {
			if in.GatewayID() != gws[0].ID() {
				return false
			}
		}
		return true
	})
	eventually(t, "sim panel on the bus", func() bool {
		return len(c.insts[2].Directory().ByRole("sim")) == 1
	})
	time.Sleep(200 * time.Millisecond)
	if n := atomic.LoadInt32(&sim.conns); n != 1 {
		t.Fatalf("%d simulator connections held, want 1", n)
	}
	if len(gateways(c)) != 1 {
		t.Fatal("gateway flapped")
	}
}

// Both FS-host instances connect at the same moment: the claims race and
// exactly one wins.
func TestElectionSimultaneousClaims(t *testing.T) { synctest.Test(t, testElectionSimultaneousClaims) }

func testElectionSimultaneousClaims(t *testing.T) {
	for i := 0; i < 5; i++ {
		sim := &fakeSim{running: true}
		c := newCockpit(t, 3, func(i int, cfg *Config) { cfg.Sim = fakeHooks{sim: sim} })
		eventually(t, "one gateway", func() bool { return len(gateways(c)) == 1 })
		time.Sleep(150 * time.Millisecond)
		if n := len(gateways(c)); n != 1 {
			t.Fatalf("run %d: %d gateways", i, n)
		}
		if n := atomic.LoadInt32(&sim.conns); n != 1 {
			t.Fatalf("run %d: %d connections", i, n)
		}
	}
}

func TestElectionFailover(t *testing.T) {
	sim := &fakeSim{running: true}
	c := newCockpit(t, 3, func(i int, cfg *Config) {
		if i < 2 {
			cfg.Sim = fakeHooks{sim: sim}
		}
	})
	eventually(t, "gateway", func() bool { return len(gateways(c)) == 1 })
	first := gateways(c)[0]
	var idx int
	for i, in := range c.insts {
		if in == first {
			idx = i
		}
	}
	_, ep1 := first.Role()
	c.stop[idx]() // the gateway process dies
	eventually(t, "the other FS-host instance takes over", func() bool {
		gws := gateways(c)
		return len(gws) == 1 && gws[0] != first
	})
	_, ep2 := gateways(c)[0].Role()
	if ep2 <= ep1 {
		t.Fatalf("epoch did not increase: %d -> %d", ep1, ep2)
	}
	eventually(t, "pi follows the new gateway", func() bool {
		return c.insts[2].GatewayID() == gateways(c)[0].ID()
	})
}

func TestElectionSimRestart(t *testing.T) { synctest.Test(t, testElectionSimRestart) }

func testElectionSimRestart(t *testing.T) {
	sim := &fakeSim{running: true}
	c := newCockpit(t, 2, func(i int, cfg *Config) {
		if i == 0 {
			cfg.Sim = fakeHooks{sim: sim}
		}
	})
	eventually(t, "gateway", func() bool { return len(gateways(c)) == 1 })
	sim.set(false) // the simulator is closed
	eventually(t, "gateway steps down", func() bool { return len(gateways(c)) == 0 })
	eventually(t, "sim panel gone", func() bool { return len(c.insts[1].Directory().ByRole("sim")) == 0 })
	sim.set(true)
	eventually(t, "gateway again", func() bool { return len(gateways(c)) == 1 })
	eventually(t, "sim panel back", func() bool { return len(c.insts[1].Directory().ByRole("sim")) == 1 })
}

func TestElectionNoSimNoGateway(t *testing.T) { synctest.Test(t, testElectionNoSimNoGateway) }

func testElectionNoSimNoGateway(t *testing.T) {
	sim := &fakeSim{}
	c := newCockpit(t, 2, func(i int, cfg *Config) { cfg.Sim = fakeHooks{sim: sim} })
	time.Sleep(300 * time.Millisecond)
	if len(gateways(c)) != 0 {
		t.Fatal("gateway without a simulator")
	}
}

// After a network split heals, the lower epoch gateway steps down and its
// sim data is ignored.
func TestElectionSplitBrainHeals(t *testing.T) { synctest.Test(t, testElectionSplitBrainHeals) }

func testElectionSplitBrainHeals(t *testing.T) {
	sim := &fakeSim{running: true}
	c := newCockpit(t, 3, func(i int, cfg *Config) {
		if i < 2 {
			cfg.Sim = fakeHooks{sim: sim}
		}
	})
	eventually(t, "gateway", func() bool { return len(gateways(c)) == 1 })
	// cut host1 off from the others
	c.net.Partition(func(a, b string) bool { return a == "host1" || b == "host1" })
	eventually(t, "two gateways while split", func() bool { return len(gateways(c)) == 2 })
	c.net.Partition(nil)
	eventually(t, "one gateway after healing", func() bool { return len(gateways(c)) == 1 })
	gw := gateways(c)[0]
	eventually(t, "everyone agrees", func() bool {
		for _, in := range c.insts {
			if in.GatewayID() != gw.ID() {
				return false
			}
		}
		return true
	})
	// commands to "sim" go to the winner
	sw := newTestPanel("fshub.switches")
	c.insts[2].AddPanel("sw", sw)
	p := sw.Port(t)
	eventually(t, "sim reachable", func() bool {
		_, err := p.Command(context.Background(), ToRole("sim"), labels.CmdSimSet, labels.SimSetCmd{Var: 6, Value: 1}.Append(nil))
		return err == nil
	})
}

// demoHooks stand in for a simulator (the demo aircraft): they always
// connect, to a panel that reports StandIn.
type demoHooks struct{ conns *atomic.Int32 }

func (h demoHooks) Connect(ctx context.Context) (SimPanel, error) {
	h.conns.Add(1)
	d := NewDescriptor("fshub.sim", KindSim)
	d.Roles = []string{"sim"}
	return &demoSimPanel{fakeSimPanel{sim: &fakeSim{running: true}, desc: d}, h.conns}, nil
}

func (h demoHooks) ConnectReal(ctx context.Context) (SimPanel, error) {
	return nil, errors.New("no sim")
}

type demoSimPanel struct {
	fakeSimPanel
	conns *atomic.Int32
}

func (p *demoSimPanel) StandIn() bool { return true }
func (p *demoSimPanel) Close() error {
	if !p.closed.Swap(true) {
		p.conns.Add(-1)
	}
	return nil
}

// realHooks connect to a real simulator only; ConnectReal is the same.
type realHooks struct{ fakeHooks }

func (h realHooks) ConnectReal(ctx context.Context) (SimPanel, error) { return h.Connect(ctx) }

// The demo aircraft is the gateway on one host; a simulator then starts on
// another host. The simulator takes the gateway and the demo ends: the demo
// never runs while a real simulator is connected.
func TestElectionRealSimTakesGatewayFromDemo(t *testing.T) {
	synctest.Test(t, testElectionRealSimTakesGatewayFromDemo)
}

func testElectionRealSimTakesGatewayFromDemo(t *testing.T) {
	sim := &fakeSim{}
	var demoConns atomic.Int32
	c := newCockpit(t, 3, func(i int, cfg *Config) {
		switch i {
		case 0:
			cfg.Sim = demoHooks{&demoConns}
		case 1:
			cfg.Sim = realHooks{fakeHooks{sim: sim}}
		}
	})
	eventually(t, "the demo aircraft is the gateway", func() bool {
		gws := gateways(c)
		return len(gws) == 1 && gws[0] == c.insts[0]
	})
	sim.set(true) // the simulator starts on host1
	eventually(t, "the simulator takes the gateway", func() bool {
		gws := gateways(c)
		return len(gws) == 1 && gws[0] == c.insts[1]
	})
	eventually(t, "everyone follows the simulator", func() bool {
		for _, in := range c.insts {
			if in.GatewayID() != c.insts[1].ID() {
				return false
			}
		}
		return true
	})
	eventually(t, "the demo aircraft ends", func() bool { return demoConns.Load() == 0 })
	time.Sleep(300 * time.Millisecond)
	if gws := gateways(c); len(gws) != 1 || gws[0] != c.insts[1] {
		t.Fatal("the demo aircraft took the gateway back")
	}
	if demoConns.Load() != 0 {
		t.Fatal("the demo aircraft runs beside the simulator")
	}
}

// A demo aircraft never takes the gateway from a real simulator.
func TestElectionDemoNeverPreemptsRealSim(t *testing.T) {
	synctest.Test(t, testElectionDemoNeverPreemptsRealSim)
}

func testElectionDemoNeverPreemptsRealSim(t *testing.T) {
	sim := &fakeSim{running: true}
	var demoConns atomic.Int32
	c := newCockpit(t, 2, func(i int, cfg *Config) {
		if i == 0 {
			cfg.Sim = realHooks{fakeHooks{sim: sim}}
		} else {
			cfg.Sim = demoHooks{&demoConns}
		}
	})
	eventually(t, "the simulator is the gateway", func() bool {
		gws := gateways(c)
		return len(gws) == 1 && gws[0] == c.insts[0]
	})
	time.Sleep(300 * time.Millisecond)
	if gws := gateways(c); len(gws) != 1 || gws[0] != c.insts[0] {
		t.Fatal("the gateway moved")
	}
	if demoConns.Load() != 0 {
		t.Fatal("the demo aircraft runs beside the simulator")
	}
}

func TestElectionNewerMinorWinsTie(t *testing.T) {
	a := claim{epoch: 3, instance: 1, minor: 0}
	b := claim{epoch: 3, instance: 9, minor: 2}
	if !b.better(a) || a.better(b) {
		t.Fatal("higher minor should win a tie")
	}
	c := claim{epoch: 3, instance: 2, minor: 2}
	if !c.better(b) {
		t.Fatal("lower instance id should win an equal minor")
	}
}
