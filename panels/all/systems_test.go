package all

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/cockpit"
	"github.com/irai/fshub/panels/csvpanel"
	"github.com/irai/fshub/panels/garmin/efis"
	"github.com/irai/fshub/panels/garmin/gfc600"
	"github.com/irai/fshub/panels/sim"
	"github.com/irai/fshub/panels/sim/simtest"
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

func comOf(p *unitPanel) avsys.Radio {
	r, _ := p.ctl.Com()
	return r
}

func primary(port bus.Port, fn string, n int) bus.Addr {
	a, _ := avsys.ActiveUnit(port, fn, n)
	return a
}

// Two COM and NAV units on COM 1, on different instances. The first in is the
// primary. Tuning the second shows on the first and reaches the simulator
// once. The simulator here never takes the value, so both go back to what
// it has, and nothing is written again: no loop.
func TestComSystemSharedState(t *testing.T) { synctest.Test(t, testComSystemSharedState) }

func testComSystemSharedState(t *testing.T) {
	r := newRig(t, 3)
	a := addUnits(r.ins[1], "radio", avsys.COM, avsys.NAV)
	waitFor(t, "unit 1 is COM 1's primary", 10*time.Second, func() bool {
		return primary(a.port, avsys.COM, 1) == a.port.Addr() && a.port.Addr() != 0
	})
	b := addUnits(r.ins[2], "radio", avsys.COM, avsys.NAV)
	waitFor(t, "unit 2 has COM 1's frequencies", 5*time.Second, func() bool {
		return comOf(b) == avsys.Radio{Active: 118100, Standby: 121500}
	})
	time.Sleep(time.Second)
	if p := primary(b.port, avsys.COM, 1); p != a.port.Addr() {
		t.Fatalf("COM 1's primary is %d, want the first in, unit 1 (%d)", p, a.port.Addr())
	}

	// tune the second panel: the first shows it, and the primary's label
	// takes it to the simulator
	b.ctl.Inc("COM_RADIO_FREQ_FRACT", 1, 2)
	waitFor(t, "unit 1 shows unit 2's standby", 3*time.Second, func() bool { return comOf(a).Standby == 121550 })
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
	a.ctl.Set("COM_RADIO_STANDBY_SWAP", 1, 1)
	waitFor(t, "unit 2 shows the swap", 3*time.Second, func() bool { return comOf(b).Active == 122800 })
	waitFor(t, "the gateway swaps", 3*time.Second, func() bool { return countSets(r.sim, "set COM_RADIO_STANDBY_SWAP 1 1") == 1 })
	time.Sleep(avsys.SettleTime + 2*time.Second)
	if n := countSets(r.sim, "set COM_RADIO_"); n != 2 {
		t.Fatalf("%d COM writes after one tune and one swap, want 2: %v", n, r.sim.SetsCopy())
	}

	// the primary is switched off: the second panel takes over and still
	// reaches the simulator
	addrB := b.port.Addr()
	r.ins[1].RemovePanel("radio")
	waitFor(t, "COM 1 fails over to unit 2", 8*time.Second, func() bool { return primary(b.port, avsys.COM, 1) == addrB })
	b.ctl.Inc("COM_RADIO_FREQ_WHOLE", 1, 1)
	waitFor(t, "the gateway sets unit 2's standby", 3*time.Second, func() bool {
		return countSets(r.sim, "set COM_RADIO_STANDBY_SET 1 123800") == 1
	})
}

// The demo aircraft takes the changes, so the read-back confirms them: a
// tune and a swap on either panel end with the aircraft and both panels the
// same.
func TestComSystemOnTheDemoAircraft(t *testing.T) { synctest.Test(t, testComSystemOnTheDemoAircraft) }

func testComSystemOnTheDemoAircraft(t *testing.T) {
	ins, _, plane := demoRig(t, 3)
	a := addUnits(ins[1], "radio", avsys.COM, avsys.NAV)
	b := addUnits(ins[2], "radio", avsys.COM, avsys.NAV)
	want := avsys.Radio{Active: 118100, Standby: 121500}
	waitFor(t, "both panels have COM 1 and a primary", 10*time.Second, func() bool {
		return plane() != nil && comOf(a) == want && comOf(b) == want && primary(a.port, avsys.COM, 1) != 0
	})
	b.ctl.Inc("COM_RADIO_FREQ_FRACT", 1, -2)
	b.ctl.Inc("COM_RADIO_FREQ_WHOLE", 1, 3)
	// a change made on A before it has B's would be a second change at the
	// same moment, and the newer one would win
	waitFor(t, "unit 1 shows unit 2's standby", 3*time.Second, func() bool { return comOf(a).Standby == 124450 })
	a.ctl.Set("COM_RADIO_STANDBY_SWAP", 1, 1)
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
	// unit 1 first (the lower address), then unit 2; unit 1 is switched
	// off, so unit 2 is the primary; unit 1 comes back behind it
	first := addUnits(ins[2], "r1", avsys.COM, avsys.NAV)
	waitFor(t, "the first radio is the primary", 10*time.Second, func() bool {
		return first.port.Addr() != 0 && primary(first.port, avsys.COM, 1) == first.port.Addr()
	})
	second := addUnits(ins[2], "r2", avsys.COM, avsys.NAV)
	waitFor(t, "the second radio is on the bus", 5*time.Second, func() bool { return second.port.Addr() != 0 })
	addr2 := second.port.Addr()
	ins[2].RemovePanel("r1")
	waitFor(t, "the second radio is the primary", 8*time.Second, func() bool { return primary(second.port, avsys.COM, 1) == addr2 })
	back := addUnits(ins[2], "r1", avsys.COM, avsys.NAV)
	waitFor(t, "the first radio is back", 5*time.Second, func() bool { return back.port.Addr() != 0 })
	time.Sleep(time.Second)
	if back.port.Addr() > addr2 {
		t.Skipf("the restarted radio got address %d, above the primary's %d: the test needs it below", back.port.Addr(), addr2)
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
	waitFor(t, "the new gateway has a COM 1 primary", 10*time.Second, func() bool { return primary(second.port, avsys.COM, 1) != 0 })
	if p := primary(second.port, avsys.COM, 1); p != addr2 {
		t.Fatalf("after the failover COM 1's primary is %d, want the unit that was the primary (%d)", p, addr2)
	}
}

// unitPanel is a panel that is nothing but units of some systems: a bezel
// with a radio head and a transponder, say.
type unitPanel struct {
	short string
	ctl   *avsys.Controls
	ready chan bus.Port
	port  bus.Port
}

func newUnitPanel(fns ...string) *unitPanel {
	return &unitPanel{ctl: avsys.NewControls("test", fns...), ready: make(chan bus.Port, 1)}
}

func (u *unitPanel) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor("fshub.switches", bus.KindSoftware)
	u.ctl.Describe(&d)
	return d
}

func (u *unitPanel) Run(ctx context.Context, port bus.Port) error {
	u.ctl.Start(ctx, port)
	u.ready <- port
	<-ctx.Done()
	return nil
}

// addUnits adds a unit panel and waits until it runs.
func addUnits(in *bus.Instance, key string, fns ...string) *unitPanel {
	u := newUnitPanel(fns...)
	in.AddPanel(key, u)
	u.port = <-u.ready
	return u
}

// NAV and the transponder work as COM does. A panel with several functions
// is a unit of each, with its own primary per function: here the second
// panel is behind the first on COM 1 and is the primary of XPDR 1.
func TestNavAndXpdrSystems(t *testing.T) { synctest.Test(t, testNavAndXpdrSystems) }

func testNavAndXpdrSystems(t *testing.T) {
	ins, _, plane := demoRig(t, 3)
	a := addUnits(ins[1], "a", avsys.COM, avsys.NAV)
	waitFor(t, "the first panel is the primary of COM 1 and NAV 1", 10*time.Second, func() bool {
		return plane() != nil && primary(a.port, avsys.COM, 1) == a.port.Addr() && primary(a.port, avsys.NAV, 1) == a.port.Addr()
	})
	b := addUnits(ins[2], "b", avsys.COM, avsys.NAV, avsys.XPDR)
	waitFor(t, "the second panel is the primary of XPDR 1 only", 10*time.Second, func() bool {
		return primary(b.port, avsys.XPDR, 1) == b.port.Addr() && primary(b.port, avsys.COM, 1) == a.port.Addr()
	})
	c := addUnits(ins[1], "c", avsys.XPDR)
	waitFor(t, "every unit has its system's state", 5*time.Second, func() bool {
		n, _ := b.ctl.Nav()
		x, _ := c.ctl.Xpdr()
		return n.Standby == 113000 && x.Mode == fs.TransponderStateStby && x.Code == 1200
	})

	// NAV: a swap on one panel and a step on the other
	a.ctl.Set("NAV_RADIO_STANDBY_SWAP", 1, 1)
	waitFor(t, "the other panel shows the NAV swap", 3*time.Second, func() bool { n, _ := b.ctl.Nav(); return n.Active == 113000 })
	b.ctl.Inc("NAV_RADIO_FREQ_FRACT", 1, 1)
	waitFor(t, "the aircraft's NAV 1 follows", 5*time.Second, func() bool {
		r := plane().GetRadio()
		n, _ := a.ctl.Nav()
		return r.Nav1ActiveFreq == "113.000" && r.Nav1StandbyFreq == "110.050" && n == avsys.Radio{Active: 113000, Standby: 110050}
	})

	// transponder: code and mode from the unit that is not the primary,
	// ident from the primary
	c.ctl.Set("TRANSPONDER", 1, 4321)
	c.ctl.SetString("TRANSPONDER_STATE", 1, fs.TransponderStateAlt)
	waitFor(t, "the aircraft's transponder follows", 5*time.Second, func() bool {
		r := plane().GetRadio()
		x, _ := b.ctl.Xpdr()
		return r.Transponder == "4321" && r.TransponderState == fs.TransponderStateAlt && x.Code == 4321 && x.Mode == fs.TransponderStateAlt
	})
	c.ctl.Inc("TRANSPONDER_DIGIT_1", 1, 3) // the ones digit: 4321 -> 4324
	waitFor(t, "the other panel shows the stepped code", 3*time.Second, func() bool { x, _ := b.ctl.Xpdr(); return x.Code == 4324 })
	b.ctl.Set("TRANSPONDER_IDENT", 1, 1)
	waitFor(t, "one ident and the stepped code", 5*time.Second, func() bool {
		return plane().Idents() == 1 && plane().GetRadio().Transponder == "4324"
	})
	time.Sleep(avsys.SettleTime + 2*time.Second)
	if n := plane().Idents(); n != 1 {
		t.Fatalf("%d idents, want 1: every unit carries the count but only the primary's is acted on", n)
	}
	if x, _ := c.ctl.Xpdr(); x.Code != 4324 || x.Mode != fs.TransponderStateAlt {
		t.Fatalf("after settling the transponder shows %+v", x)
	}
}

// Independent systems. A unit moved to COM 2 in the cockpit profile has its
// own primary and tunes the aircraft's COM 2, and COM 1 is untouched. A
// unit on a system the aircraft does not have (COM 2 on an aircraft with
// one COM radio) shares its state with the other units of that system and
// never reaches the simulator.
func TestIndependentComSystems(t *testing.T) { synctest.Test(t, testIndependentComSystems) }

func testIndependentComSystems(t *testing.T) {
	r := newRig(t, 3)
	cps := withCockpit(r)
	r.sim.Update(func(f *simtest.FakeSim) { f.Rad.Com2ActiveFreq, f.Rad.Com2StandbyFreq = "127.000", "119.200" })
	a := addUnits(r.ins[1], "a", avsys.COM)
	b := addUnits(r.ins[2], "b", avsys.COM)
	waitFor(t, "both on COM 1, the first the primary", 10*time.Second, func() bool {
		return primary(b.port, avsys.COM, 1) == a.port.Addr() && a.ctl.System(avsys.COM) == 1 && b.ctl.System(avsys.COM) == 1
	})
	nameB := b.port.Descriptor().Name()
	waitFor(t, "edit accepted", 3*time.Second, func() bool {
		return cps[1].Edit(cockpit.Edit{Op: "system", Panel: nameB, Function: avsys.COM, System: 2}) == nil
	})
	waitFor(t, "the second panel is COM 2's primary and shows COM 2", 10*time.Second, func() bool {
		c, _ := b.ctl.Com()
		return primary(a.port, avsys.COM, 2) == b.port.Addr() && primary(a.port, avsys.COM, 1) == a.port.Addr() && c == avsys.Radio{Active: 127000, Standby: 119200}
	})
	b.ctl.Set("COM_RADIO_STANDBY_SET", 2, 122800)
	waitFor(t, "the gateway sets COM 2", 3*time.Second, func() bool { return countSets(r.sim, "set COM_RADIO_STANDBY_SET 2 122800") == 1 })
	time.Sleep(time.Second)
	if c, _ := a.ctl.Com(); c.Standby != 121500 {
		t.Fatalf("COM 1 took COM 2's change: %+v", c)
	}
	if n := countSets(r.sim, "set COM_RADIO_STANDBY_SET 1 "); n != 0 {
		t.Fatalf("COM 2's change was written to COM 1: %v", r.sim.SetsCopy())
	}
}

func TestSystemTheAircraftLacks(t *testing.T) { synctest.Test(t, testSystemTheAircraftLacks) }

func testSystemTheAircraftLacks(t *testing.T) {
	r := newRig(t, 3)
	r.sim.Update(func(f *simtest.FakeSim) { f.Systems = fs.AircraftSystems{COM: 1, NAV: 1, XPDR: 1} })
	cps := withCockpit(r)
	a := addUnits(r.ins[1], "a", avsys.COM)
	b := addUnits(r.ins[2], "b", avsys.COM)
	for _, u := range []*unitPanel{a, b} {
		name := u.port.Descriptor().Name()
		waitFor(t, "edit accepted", 3*time.Second, func() bool {
			return cps[1].Edit(cockpit.Edit{Op: "system", Panel: name, Function: avsys.COM, System: 2}) == nil
		})
	}
	waitFor(t, "both on COM 2", 5*time.Second, func() bool { return a.ctl.System(avsys.COM) == 2 && b.ctl.System(avsys.COM) == 2 })
	if _, ok := avsys.AircraftSystem(a.port.Directory(), avsys.COM, 2); ok {
		t.Fatal("the gateway lists a COM 2 the aircraft does not have")
	}
	a.ctl.Set("COM_RADIO_STANDBY_SET", 2, 122800)
	waitFor(t, "the other unit of COM 2 shows it", 3*time.Second, func() bool { c, _ := b.ctl.Com(); return c.Standby == 122800 })
	time.Sleep(avsys.SettleTime + 2*time.Second)
	if c, _ := b.ctl.Com(); c.Standby != 122800 {
		t.Fatalf("a system inside fshub lost its state: %+v", c)
	}
	if n := countSets(r.sim, "set COM_RADIO_"); n != 0 {
		t.Fatalf("a system the aircraft lacks wrote to the simulator: %v", r.sim.SetsCopy())
	}
	if p := primary(a.port, avsys.COM, 2); p != 0 {
		t.Fatalf("the gateway chose a primary (%d) for a system the aircraft lacks", p)
	}
}

func apcOf(p *unitPanel) avsys.APCtl {
	c, _ := p.ctl.APC()
	return c
}

// apKey presses an autopilot mode key on a unit of AP controls: the mode on
// if it is off, off if it is on, as a control head's key does.
func apKey(p *unitPanel, v string, bit uint16) {
	val := float32(1)
	if apcOf(p).Modes&bit != 0 {
		val = 0
	}
	p.ctl.Set(v, 0, val)
}

// Two units of AP 1's controls, with the demo aircraft's own autopilot. A
// key on either shows on both and reaches the aircraft once; the heading
// bug and selected altitude are shared the same way.
func TestAPControlsOnTheDemoAircraft(t *testing.T) { synctest.Test(t, testAPControlsOnTheDemoAircraft) }

func testAPControlsOnTheDemoAircraft(t *testing.T) {
	ins, _, plane := demoRig(t, 3)
	a := addUnits(ins[1], "ap", avsys.APC)
	b := addUnits(ins[2], "ap", avsys.APC)
	waitFor(t, "both controllers show the aircraft's autopilot", 10*time.Second, func() bool {
		if plane() == nil || primary(a.port, avsys.APC, 1) == 0 {
			return false
		}
		// the demo starts holding its altitude: master, ALT and its
		// flight director
		want := labels.APModeMaster | labels.APModeALT | labels.APModeFD
		return apcOf(a).Modes == want && apcOf(b).Modes == want && apcOf(a).Heading == 90 && apcOf(b).Altitude == 3500
	})
	apKey(b, "AP_HEADING_HOLD", labels.APModeHDG)
	waitFor(t, "HDG on the aircraft and on both controllers", 5*time.Second, func() bool {
		return plane().GetAutopilot().HeadingHold && apcOf(a).Modes&labels.APModeHDG != 0 && apcOf(b).Modes&labels.APModeHDG != 0
	})
	a.ctl.Inc("HEADING_BUG", 0, 25)
	a.ctl.Inc("AP_ALTITUDE", 0, 5)
	waitFor(t, "the bug and the selected altitude on the aircraft and the other controller", 5*time.Second, func() bool {
		ap := plane().GetAutopilot()
		return ap.HeadingLock == 115 && ap.AltitudeTarget == 4000 && apcOf(b).Heading == 115 && apcOf(b).Altitude == 4000
	})
	// the first controller has the second's HDG by now: AP off on it
	apKey(a, "AP_MASTER", labels.APModeMaster)
	waitFor(t, "the autopilot off everywhere", 5*time.Second, func() bool {
		return !plane().GetAutopilot().Master && apcOf(a).Modes == 0 && apcOf(b).Modes == 0
	})
	apKey(b, "AP_MASTER", labels.APModeMaster)
	waitFor(t, "the autopilot back on, holding altitude", 5*time.Second, func() bool {
		ap := plane().GetAutopilot()
		return ap.Master && ap.AltitudeHold && apcOf(a).Modes&labels.APModeMaster != 0
	})
	time.Sleep(avsys.SettleTime + 2*time.Second)
	if ap := plane().GetAutopilot(); !ap.Master || ap.HeadingHold || apcOf(a) != apcOf(b) {
		t.Fatalf("after settling: aircraft %+v, controllers %+v %+v", ap, apcOf(a), apcOf(b))
	}
}

// A control head with a flight control system on its AP system: the GFC is
// the autopilot. A key on the head is a key on the GFC, the head shows the
// GFC's modes, and the aircraft's own autopilot is left alone, so the two
// never fight. The heading bug is the aircraft's whoever flies.
func TestAPControlsWithAFlightControlSystem(t *testing.T) {
	synctest.Test(t, testAPControlsWithAFlightControlSystem)
}

func testAPControlsWithAFlightControlSystem(t *testing.T) {
	r := newRig(t, 3)
	r.sim.Update(func(f *simtest.FakeSim) { f.AP = fs.Autopilot{HeadingLock: 220, AltitudeTarget: 5000} })
	gfc := gfc600.NewPanel(gfc600.DefaultConfig())
	r.ins[1].AddPanel("gfc", gfc)
	head := addUnits(r.ins[2], "ap", avsys.APC)
	waitFor(t, "the GFC flies AP 1 and the head controls it", 10*time.Second, func() bool {
		_, afcs := avsys.ActiveAFCS(head.port, 1)
		return afcs && primary(head.port, avsys.APC, 1) == head.port.Addr() && apcOf(head).Heading == 220
	})
	time.Sleep(time.Second)
	apKey(head, "AP_HEADING_HOLD", labels.APModeHDG)
	waitFor(t, "HDG on the GFC and lit on the head", 5*time.Second, func() bool {
		return gfc.State().LatActive == "HDG" && apcOf(head).Modes&labels.APModeHDG != 0
	})
	head.ctl.Inc("HEADING_BUG", 0, 10)
	waitFor(t, "the gateway sets the aircraft's heading bug", 5*time.Second, func() bool {
		return countSets(r.sim, "set HEADING_BUG 0 230") == 1
	})
	// a key on the GFC shows on the head
	gfc.Key("HDG", false) // HDG off: ROL
	waitFor(t, "HDG off on the head", 5*time.Second, func() bool { return apcOf(head).Modes&labels.APModeHDG == 0 })
	time.Sleep(avsys.SettleTime + 2*time.Second)
	if gfc.State().LatActive == "HDG" {
		t.Fatal("the head turned HDG back on: a loop between the head and the GFC")
	}
	if n := countSets(r.sim, "set AP_"); n != 0 {
		t.Fatalf("the aircraft's own autopilot was written with a flight control system flying: %v", r.sim.SetsCopy())
	}
}

// rivalAFCS is a second flight control system on the bus (an S-TEC with the
// autopilot on), sending its own AFCS_STATE.
type rivalAFCS struct{}

func (rivalAFCS) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor("test.rival", bus.KindSoftware)
	d.Roles = []string{avsys.RoleAFCS}
	d.Publishes = []bus.LabelRate{
		{Label: labels.ServoCmd, MaxHz: labels.Info(labels.ServoCmd).MaxHz},
		{Label: labels.AFCSState, MaxHz: labels.Info(labels.AFCSState).MaxHz},
	}
	return d
}

func (rivalAFCS) Run(ctx context.Context, port bus.Port) error {
	tk := time.NewTicker(40 * time.Millisecond)
	defer tk.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tk.C:
			port.Publish(labels.ServoCmd, bus.Normal, labels.ServoCmdRec{}.Append(nil))
			port.Publish(labels.AFCSState, bus.Normal, labels.AFCSStateRec{AP: true, LatActive: "GPS"}.Append(nil))
		}
	}
}

// Two flight control systems on AP 1: a GFC 600 (first in, so AP 1's
// active unit) with its flight director on, and a second sending AP and GPS.
// A display must show the GFC's modes all the time, not the newest AFCS_STATE
// of the two, which made the mode bar flip between AP and FD.
func TestDisplayFollowsAP1ActiveUnit(t *testing.T) { synctest.Test(t, testDisplayFollowsAP1ActiveUnit) }

func testDisplayFollowsAP1ActiveUnit(t *testing.T) {
	r := newRig(t, 3)
	gfc := gfc600.NewPanel(gfc600.DefaultConfig())
	r.ins[1].AddPanel("gfc", gfc)
	head := addUnits(r.ins[2], "ap", avsys.APC)
	waitFor(t, "the GFC flies AP 1", 10*time.Second, func() bool {
		_, ok := avsys.ActiveAFCS(head.port, 1)
		return ok
	})
	gfc.Key("FD", false)
	waitFor(t, "the GFC's FD on", 5*time.Second, func() bool { return gfc.State().FD })
	r.ins[2].AddPanel("rival", rivalAFCS{})
	time.Sleep(time.Second)
	for i := 0; i < 50; i++ {
		s, ok := efis.AFCS(head.port)
		if !ok || !s.FD || s.AP || s.LatActive == "GPS" {
			t.Fatalf("sample %d: %+v ok %v, want the GFC's state (FD on, AP off)", i, s, ok)
		}
		time.Sleep(30 * time.Millisecond)
	}
}

// A unit reaches its system through its command label. Writing its own
// system's variable straight to the simulator would go round the primary,
// so the sim panel refuses it. A panel that is no unit of the function, and
// a write to another system's radio, are the pilot's hand in the simulator:
// they go through, and the units follow the read-back.
func TestUnitMayNotBypassItsSystem(t *testing.T) { synctest.Test(t, testUnitMayNotBypassItsSystem) }

func testUnitMayNotBypassItsSystem(t *testing.T) {
	r := newRig(t, 2)
	unit := addUnits(r.ins[1], "unit", avsys.COM)
	other := addUnits(r.ins[1], "other") // no functions: a switch box
	waitFor(t, "the unit is COM 1's primary", 10*time.Second, func() bool { return primary(unit.port, avsys.COM, 1) == unit.port.Addr() })
	num, _ := labels.SimVarByName("COM_RADIO_STANDBY_SET")
	send := func(port bus.Port, index uint8, khz float32) uint8 {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		res, _ := port.Command(ctx, bus.ToRole("sim"), labels.CmdSimSet, labels.SimSetCmd{Var: num, Index: index, Value: khz}.Append(nil))
		return res.Status
	}
	if st := send(unit.port, 1, 122800); st != labels.StatusRefused {
		t.Fatalf("a COM 1 unit writing COM 1 directly: status %d, want refused", st)
	}
	if n := countSets(r.sim, "set COM_RADIO_STANDBY_SET"); n != 0 {
		t.Fatalf("the refused write reached the simulator: %v", r.sim.SetsCopy())
	}
	if st := send(unit.port, 2, 123400); st != labels.StatusOK {
		t.Fatalf("a COM 1 unit writing COM 2: status %d, want ok", st)
	}
	if st := send(other.port, 1, 124500); st != labels.StatusOK {
		t.Fatalf("a panel that is no COM unit writing COM 1: status %d, want ok", st)
	}
	waitFor(t, "both direct writes in the simulator", 3*time.Second, func() bool {
		return countSets(r.sim, "set COM_RADIO_STANDBY_SET 2 123400") == 1 && countSets(r.sim, "set COM_RADIO_STANDBY_SET 1 124500") == 1
	})
}

// A CSV hardware panel is a unit of the systems its variables reach: its
// set and inc lines change the system's state, which another unit shows and
// the primary takes to the simulator. A variable of no system (a light)
// still goes to the simulator as a command.
func TestCSVPanelIsAUnit(t *testing.T) { synctest.Test(t, testCSVPanelIsAUnit) }

func testCSVPanelIsAUnit(t *testing.T) {
	r := newRig(t, 3)
	radio := addUnits(r.ins[1], "radio", avsys.COM, avsys.NAV)
	waitFor(t, "the radio panel is COM 1's primary", 10*time.Second, func() bool {
		return radio.port.Addr() != 0 && primary(radio.port, avsys.COM, 1) == radio.port.Addr()
	})
	conn := &csvConn{in: make(chan []string, 8), closed: make(chan struct{})}
	r.ins[2].AddPanel("csv", csvpanel.NewConn(conn, "RadioPico", "1", "1.0"))
	waitFor(t, "the CSV panel is a COM unit on the bus", 5*time.Second, func() bool {
		return len(avsys.Units(r.ins[0].Directory(), cockpit.Profile{}, avsys.COM, 1)) == 2
	})
	time.Sleep(2 * time.Second) // it has COM 1's frequencies by now
	conn.in <- []string{"inc_n", "COM_RADIO_FREQ_FRACT", "1", "1"}
	conn.in <- []string{"set_n", "LANDING_LIGHTS", "0", "1"}
	waitFor(t, "the radio panel shows the Pico's standby", 3*time.Second, func() bool { return comOf(radio).Standby == 121525 })
	waitFor(t, "the gateway sets the standby and the light", 3*time.Second, func() bool {
		return countSets(r.sim, "set COM_RADIO_STANDBY_SET 1 121525") == 1 && countSets(r.sim, "set LANDING_LIGHTS 0 1") == 1
	})
	if n := countSets(r.sim, "inc COM_RADIO_FREQ_FRACT"); n != 0 {
		t.Fatalf("the CSV panel wrote the COM radio directly: %v", r.sim.SetsCopy())
	}
}

// csvConn is a CSV panel connection fed from the test.
type csvConn struct {
	in     chan []string
	closed chan struct{}
	once   sync.Once
}

func (c *csvConn) ReadMsg() ([]string, error) {
	select {
	case m := <-c.in:
		return m, nil
	case <-c.closed:
		return nil, io.EOF
	}
}
func (c *csvConn) WriteMsg([]string) error { return nil }
func (c *csvConn) Close() error            { c.once.Do(func() { close(c.closed) }); return nil }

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
