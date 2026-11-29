package all

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/sim"
	"github.com/irai/fshub/panels/sim/simtest"
	"github.com/irai/fshub/panels/simple"
)

// Systems for every function (docs/network-architecture.md): the units of
// one system show the same state, a change on any of them reaches the
// simulator once, through the primary, and nothing loops.

func countSets(f *simtest.FakeSim, prefix string) int {
	n := 0
	for _, s := range f.SetsCopy() {
		if strings.HasPrefix(s, prefix) {
			n++
		}
	}
	return n
}

func comOf(p *simple.Panel) avsys.Radio {
	r, _ := p.Ctl.Com()
	return r
}

func primary(port bus.Port, fn string, n int) bus.Addr {
	a, _ := avsys.ActiveUnit(port, fn, n)
	return a
}

// Two radio panels on COM 1, on different instances. The first in is the
// primary. Tuning the second shows on the first and reaches the simulator
// once. The simulator here never takes the value, so both go back to what
// it has, and nothing is written again: no loop.
func TestComSystemSharedState(t *testing.T) { synctest.Test(t, testComSystemSharedState) }

func testComSystemSharedState(t *testing.T) {
	r := newRig(t, 3)
	a, b := simple.NewRadio(), simple.NewRadio()
	r.ins[1].AddPanel("radio", a)
	waitFor(t, "RADIO#1 is COM 1's primary", 10*time.Second, func() bool {
		return a.Port() != nil && primary(a.Port(), avsys.COM, 1) == a.Port().Addr() && a.Port().Addr() != 0
	})
	r.ins[2].AddPanel("radio", b)
	waitFor(t, "RADIO#2 has COM 1's frequencies", 5*time.Second, func() bool {
		return b.Port() != nil && comOf(b) == avsys.Radio{Active: 118100, Standby: 121500}
	})
	time.Sleep(time.Second)
	if p := primary(b.Port(), avsys.COM, 1); p != a.Port().Addr() {
		t.Fatalf("COM 1's primary is %d, want the first in, RADIO#1 (%d)", p, a.Port().Addr())
	}

	// tune the second panel: the first shows it, and the primary's label
	// takes it to the simulator
	b.Knob("ComFract", 2)
	waitFor(t, "RADIO#1 shows RADIO#2's standby", 3*time.Second, func() bool { return comOf(a).Standby == 121550 })
	waitFor(t, "the gateway sets the standby", 3*time.Second, func() bool {
		return countSets(r.sim, "set COM_RADIO_STANDBY_SET 1 121550") == 1
	})

	// the fake simulator keeps 121.500: after the settle time both panels
	// show the simulator's value, and the gateway has written once
	time.Sleep(avsys.SettleTime + 2*time.Second)
	if comOf(a).Standby != 121500 || comOf(b).Standby != 121500 {
		t.Fatalf("the panels kept a value the simulator refused: %+v, %+v", comOf(a), comOf(b))
	}
	if n := countSets(r.sim, "set COM_RADIO_"); n != 1 {
		t.Fatalf("%d COM writes to the simulator, want 1: %v", n, r.sim.SetsCopy())
	}

	// a change made in the simulator shows on both, and is not written back
	r.sim.Update(func(f *simtest.FakeSim) { f.Rad.Com1StandbyFreq = "122.800" })
	waitFor(t, "both panels follow the simulator", 5*time.Second, func() bool {
		return comOf(a).Standby == 122800 && comOf(b).Standby == 122800
	})
	time.Sleep(2 * time.Second)
	if n := countSets(r.sim, "set COM_RADIO_"); n != 1 {
		t.Fatalf("a change made in the simulator was written back: %v", r.sim.SetsCopy())
	}

	// a swap on the first panel: one swap in the simulator
	a.Key("COMSWAP", false)
	waitFor(t, "RADIO#2 shows the swap", 3*time.Second, func() bool { return comOf(b).Active == 122800 })
	waitFor(t, "the gateway swaps", 3*time.Second, func() bool { return countSets(r.sim, "set COM_RADIO_STANDBY_SWAP 1 1") == 1 })
	time.Sleep(avsys.SettleTime + 2*time.Second)
	if n := countSets(r.sim, "set COM_RADIO_"); n != 2 {
		t.Fatalf("%d COM writes after one tune and one swap, want 2: %v", n, r.sim.SetsCopy())
	}

	// the primary is switched off: the second panel takes over and still
	// reaches the simulator
	addrB := b.Port().Addr()
	r.ins[1].RemovePanel("radio")
	waitFor(t, "COM 1 fails over to RADIO#2", 8*time.Second, func() bool { return primary(b.Port(), avsys.COM, 1) == addrB })
	b.Knob("ComWhole", 1)
	waitFor(t, "the gateway sets RADIO#2's standby", 3*time.Second, func() bool {
		return countSets(r.sim, "set COM_RADIO_STANDBY_SET 1 123800") == 1
	})
}

// The demo aircraft takes the changes, so the read-back confirms them: a
// tune and a swap on either panel end with the aircraft and both panels the
// same.
func TestComSystemOnTheDemoAircraft(t *testing.T) { synctest.Test(t, testComSystemOnTheDemoAircraft) }

func testComSystemOnTheDemoAircraft(t *testing.T) {
	ins, _, plane := demoRig(t, 3)
	a, b := simple.NewRadio(), simple.NewRadio()
	ins[1].AddPanel("radio", a)
	ins[2].AddPanel("radio", b)
	want := avsys.Radio{Active: 118100, Standby: 121500}
	waitFor(t, "both panels have COM 1 and a primary", 10*time.Second, func() bool {
		return plane() != nil && a.Port() != nil && b.Port() != nil && comOf(a) == want && comOf(b) == want && primary(a.Port(), avsys.COM, 1) != 0
	})
	b.Knob("ComFract", -2)
	b.Knob("ComWhole", 3)
	// a change made on A before it has B's would be a second change at the
	// same moment, and the newer one would win
	waitFor(t, "RADIO#1 shows RADIO#2's standby", 3*time.Second, func() bool { return comOf(a).Standby == 124450 })
	a.Key("COMSWAP", false)
	want = avsys.Radio{Active: 124450, Standby: 118100}
	waitFor(t, "the aircraft and both panels agree", 5*time.Second, func() bool {
		rad := plane().GetRadio()
		return rad.Com1ActiveFreq == "124.450" && rad.Com1StandbyFreq == "118.100" && comOf(a) == want && comOf(b) == want
	})
	time.Sleep(avsys.SettleTime + time.Second)
	if rad := plane().GetRadio(); rad.Com1ActiveFreq != "124.450" || rad.Com1StandbyFreq != "118.100" || comOf(a) != want || comOf(b) != want {
		t.Fatalf("after settling: aircraft %s/%s, panels %+v %+v", rad.Com1ActiveFreq, rad.Com1StandbyFreq, comOf(a), comOf(b))
	}
}

// A new gateway keeps the primary: the unit that was the primary says so in
// its command label. Here the primary has the higher address, so a gateway
// choosing by address alone would take the other unit.
func TestPrimarySurvivesGatewayFailover(t *testing.T) {
	synctest.Test(t, testPrimarySurvivesGatewayFailover)
}

func testPrimarySurvivesGatewayFailover(t *testing.T) {
	net := bus.NewMemNet()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	var ins []*bus.Instance
	var stop []context.CancelFunc
	for i := 0; i < 3; i++ {
		cfg := bus.Config{InstanceID: uint64(i + 1), Transport: net.Endpoint(fmt.Sprint(i)), Timing: bus.FastTiming(), Logger: quiet}
		if i < 2 { // two gateway candidates
			cfg.Sim = freshSim{}
		}
		in, _ := bus.New(cfg)
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		go in.Run(ctx)
		ins, stop = append(ins, in), append(stop, cancel)
	}
	// RADIO#1 first (the lower address), then RADIO#2; RADIO#1 is switched
	// off, so RADIO#2 is the primary; RADIO#1 comes back behind it
	first := simple.NewRadio()
	ins[2].AddPanel("r1", first)
	waitFor(t, "the first radio is the primary", 10*time.Second, func() bool {
		return first.Port() != nil && first.Port().Addr() != 0 && primary(first.Port(), avsys.COM, 1) == first.Port().Addr()
	})
	second := simple.NewRadio()
	ins[2].AddPanel("r2", second)
	waitFor(t, "the second radio is on the bus", 5*time.Second, func() bool { return second.Port() != nil && second.Port().Addr() != 0 })
	addr2 := second.Port().Addr()
	ins[2].RemovePanel("r1")
	waitFor(t, "the second radio is the primary", 8*time.Second, func() bool { return primary(second.Port(), avsys.COM, 1) == addr2 })
	back := simple.NewRadio()
	ins[2].AddPanel("r1", back)
	waitFor(t, "the first radio is back", 5*time.Second, func() bool { return back.Port() != nil && back.Port().Addr() != 0 })
	time.Sleep(time.Second)
	if back.Port().Addr() > addr2 {
		t.Skipf("the restarted radio got address %d, above the primary's %d: the test needs it below", back.Port().Addr(), addr2)
	}
	gateway := func() uint64 {
		for _, p := range ins[2].Directory().ByRole("sim") {
			return p.Instance
		}
		return 0
	}
	old := gateway()
	if old == 0 {
		t.Fatal("no gateway")
	}
	stop[old-1]() // the gateway instance stops
	waitFor(t, "another instance is the gateway", 15*time.Second, func() bool { g := gateway(); return g != 0 && g != old })
	waitFor(t, "the new gateway has a COM 1 primary", 10*time.Second, func() bool { return primary(second.Port(), avsys.COM, 1) != 0 })
	if p := primary(second.Port(), avsys.COM, 1); p != addr2 {
		t.Fatalf("after the failover COM 1's primary is %d, want the unit that was the primary (%d)", p, addr2)
	}
}

// freshSim connects to a new fake simulator each time, as an instance that
// lost a claim and closed its connection does when it tries again.
type freshSim struct{}

func (freshSim) Connect(context.Context) (bus.SimPanel, error) {
	p := sim.New(simtest.New())
	for _, e := range sim.DefaultExtensions() {
		p.AddExtension(e)
	}
	return p, nil
}
