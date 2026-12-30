package all

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/garmin/gfc600"
	"github.com/irai/fshub/panels/stec/system50"
)

func addSTEC(in *bus.Instance) *system50.Panel {
	p := system50.NewPanel(system50.DefaultConfig())
	in.AddPanel("stec", p)
	return p
}

func addGFC(in *bus.Instance) *gfc600.Panel {
	p := gfc600.NewPanel(gfc600.DefaultConfig())
	in.AddPanel("gfc", p)
	return p
}

// sameSTEC reports whether both programmers show the same.
func sameSTEC(a, b *system50.Panel) bool {
	x, y := a.Status(), b.Status()
	return x.AP == y.AP && (!x.AP || x.Mode == y.Mode) && x.ALT == y.ALT && (!x.ALT || int(x.AltRef+0.5) == int(y.AltRef+0.5)) &&
		x.GNSS == y.GNSS && x.Turn == y.Turn
}

// Two System 50s on AP 1 are one autopilot. The second, switched on on
// another host while the first flies, shows what the first shows; a key on
// either works both; and the state outlives the unit it was set on.
func TestSTEC50sShareTheirState(t *testing.T) { synctest.Test(t, testSTEC50sShareTheirState) }

func testSTEC50sShareTheirState(t *testing.T) {
	ins, cps, plane := demoRig(t, 3)
	active := func() bus.Addr { a, _ := avsys.ActiveUnit(cps[0].Port(), avsys.AP, 1); return a }
	a := addSTEC(ins[0]) // on the gateway
	waitFor(t, "the first is AP 1's active unit", 10*time.Second, func() bool {
		return a.Status().RDY && active() != 0 && active() == panelAddr(ins[0], "stec")
	})
	a.Key("ON/OFF", false)
	time.Sleep(3 * time.Second)

	// joining in STB, the standby no display shows
	b := addSTEC(ins[1])
	waitFor(t, "the second joins in STB", 5*time.Second, func() bool {
		s := b.Status()
		return s.AP && s.Mode == system50.STB
	})
	a.Key("PUSH", false)
	a.Key("ALT", false)
	a.Key("GNSS", false)
	a.Knob("TURN", 3)
	waitFor(t, "HDG, ALT, GNSS and the knob on both", 3*time.Second, func() bool {
		s := b.Status()
		return s.AP && s.Mode == system50.HDG && s.ALT && s.GNSS && s.Turn == 3 && sameSTEC(a, b)
	})
	time.Sleep(3 * time.Second) // past the servos' grace
	if s := a.Status(); !s.AP || s.Mode != system50.HDG || !s.ALT || !plane().GetAutopilot().Master || active() != panelAddr(ins[0], "stec") {
		t.Fatalf("the second unit disturbed the first: %+v", s)
	}

	// a third, joining in a mode
	c := addSTEC(ins[2])
	waitFor(t, "the third joins in HDG and ALT", 5*time.Second, func() bool { return c.Status().AP && sameSTEC(a, c) })
	ins[2].RemovePanel("stec")

	// a key on the second reaches the one that flies
	b.Key("NAV", false)
	waitFor(t, "NAV on both", 3*time.Second, func() bool { return a.Status().Mode == system50.NAV && sameSTEC(a, b) })
	b.Key("PUSH", false)
	waitFor(t, "HDG on both", 3*time.Second, func() bool { return a.Status().Mode == system50.HDG && sameSTEC(a, b) })

	// the first is switched off: the second flies on
	ins[0].RemovePanel("stec")
	addrB := panelAddr(ins[1], "stec")
	waitFor(t, "AP 1 fails over", 5*time.Second, func() bool { return active() == addrB })
	time.Sleep(3 * time.Second)
	if s := b.Status(); !s.AP || s.Mode != system50.HDG || !s.ALT || b.A.LastInputs().Servo.Engaged != 3 || !plane().GetAutopilot().Master {
		t.Fatalf("after the failover: %+v, servos %+v", s, b.A.LastInputs().Servo)
	}

	// back, it takes the state from the second, on which nothing was
	// pressed since
	a = addSTEC(ins[0])
	waitFor(t, "the first is back in HDG and ALT", 5*time.Second, func() bool { return a.Status().AP && sameSTEC(a, b) })
	time.Sleep(2 * time.Second)
	if active() != addrB || !b.Status().AP {
		t.Fatal("the first took over, or switched the autopilot off")
	}

	// off on the standby is off on both, and stays off
	a.Key("DISC", false)
	waitFor(t, "off on both", 3*time.Second, func() bool { return !a.Status().AP && !b.Status().AP && !plane().GetAutopilot().Master })
	time.Sleep(4 * time.Second)
	if a.Status().AP || b.Status().AP {
		t.Fatal("it came back on by itself")
	}
}

// The heading bug and the selected altitude are the aircraft's: every
// autopilot flies the same ones.
func TestAutopilotsShareTheReferences(t *testing.T) {
	synctest.Test(t, testAutopilotsShareTheReferences)
}

func testAutopilotsShareTheReferences(t *testing.T) {
	ins, _, plane := demoRig(t, 3)
	a, b, g := addSTEC(ins[0]), addSTEC(ins[1]), addGFC(ins[2])
	waitFor(t, "ready", 10*time.Second, func() bool { return plane() != nil && a.Status().RDY && b.Status().RDY && g.A.Ready() })
	plane().FSSet(fs.InstrumentHeadingBug, 0, 135)
	plane().FSSet(fs.AutopilotAltitude, 0, 4200)
	waitFor(t, "the bug and the altitude on all", 3*time.Second, func() bool {
		return a.A.LastInputs().HeadingBug == 135 && b.A.LastInputs().HeadingBug == 135 && g.A.LastInputs().HeadingBug == 135 && g.A.LastInputs().SelAlt == 4200
	})
}

// A GFC 600 on standby while a System 50 flies shows its modes, and its
// keys work the System 50, in the modes that has.
func TestGFCFollowsTheSTEC50(t *testing.T) { synctest.Test(t, testGFCFollowsTheSTEC50) }

func testGFCFollowsTheSTEC50(t *testing.T) {
	ins, cps, plane := demoRig(t, 3)
	active := func() bus.Addr { a, _ := avsys.ActiveUnit(cps[0].Port(), avsys.AP, 1); return a }
	s := addSTEC(ins[1])
	waitFor(t, "the S-TEC is AP 1's active unit", 10*time.Second, func() bool {
		return s.Status().RDY && active() != 0 && active() == panelAddr(ins[1], "stec")
	})
	s.Key("ON/OFF", false)
	s.Key("PUSH", false)
	s.Key("ALT", false)
	waitFor(t, "HDG and ALT fly", 3*time.Second, func() bool { return s.A.LastInputs().Servo.Engaged == 3 })
	g := addGFC(ins[2])
	waitFor(t, "the GFC joins in HDG and ALT", 5*time.Second, func() bool {
		x := g.State()
		return x.AP && x.LatActive == "HDG" && x.VertActive == "ALT"
	})
	time.Sleep(3 * time.Second)
	if x := s.Status(); !x.AP || x.Mode != system50.HDG || !x.ALT || !g.State().AP {
		t.Fatalf("the GFC disturbed the S-TEC: %+v, GFC %+v", x, g.State())
	}
	g.Key("ALT", false)
	waitFor(t, "ALT off on both", 3*time.Second, func() bool { return !s.Status().ALT && g.State().VertActive != "ALT" })
	// a mode the S-TEC does not have: the GFC goes back to what flies
	g.Key("VS", false)
	time.Sleep(2 * time.Second)
	if x := g.State(); x.VertActive == "VS" || !x.AP || !s.Status().AP || s.Status().Mode != system50.HDG {
		t.Fatalf("VS: GFC %+v, S-TEC %+v", x, s.Status())
	}
	g.Key("AP", false)
	waitFor(t, "off on both", 3*time.Second, func() bool { return !s.Status().AP && !g.State().AP && !plane().GetAutopilot().Master })
	// AP on the GFC is the S-TEC's ON/OFF: on in STB, which flies nothing.
	// Then HDG engages it.
	g.Key("AP", false)
	waitFor(t, "STB", 3*time.Second, func() bool { x := s.Status(); return x.AP && x.Mode == system50.STB && !g.State().AP })
	g.Key("HDG", false)
	waitFor(t, "HDG on both", 3*time.Second, func() bool {
		return s.Status().Mode == system50.HDG && g.State().AP && g.State().LatActive == "HDG" && plane().GetAutopilot().HeadingHold
	})

	// the S-TEC is switched off: the GFC flies on
	ins[1].RemovePanel("stec")
	waitFor(t, "the GFC takes over", 5*time.Second, func() bool { return active() == panelAddr(ins[2], "gfc") })
	time.Sleep(3 * time.Second)
	if x := g.State(); !x.AP || x.LatActive != "HDG" || !plane().GetAutopilot().HeadingHold {
		t.Fatalf("after the failover: %+v", x)
	}
}

// And the other way round.
func TestSTEC50FollowsTheGFC(t *testing.T) { synctest.Test(t, testSTEC50FollowsTheGFC) }

func testSTEC50FollowsTheGFC(t *testing.T) {
	ins, cps, plane := demoRig(t, 3)
	active := func() bus.Addr { a, _ := avsys.ActiveUnit(cps[0].Port(), avsys.AP, 1); return a }
	g := addGFC(ins[1])
	waitFor(t, "the GFC is AP 1's active unit", 10*time.Second, func() bool {
		return g.A.Ready() && active() != 0 && active() == panelAddr(ins[1], "gfc")
	})
	g.Key("AP", false)
	g.Key("HDG", false)
	g.Key("ALT", false)
	waitFor(t, "the GFC flies", 3*time.Second, func() bool { return g.A.LastInputs().Servo.Engaged != 0 })
	s := addSTEC(ins[2])
	waitFor(t, "the S-TEC joins in HDG and ALT", 5*time.Second, func() bool {
		x := s.Status()
		return x.AP && x.Mode == system50.HDG && x.ALT
	})
	time.Sleep(3 * time.Second)
	if x := g.State(); !x.AP || x.LatActive != "HDG" || x.VertActive != "ALT" || !s.Status().AP {
		t.Fatalf("the S-TEC disturbed the GFC: %+v, S-TEC %+v", x, s.Status())
	}
	s.Key("DISC", false)
	waitFor(t, "off on both", 3*time.Second, func() bool { return !g.State().AP && !s.Status().AP && !plane().GetAutopilot().Master })
	s.Key("ON/OFF", false)
	time.Sleep(time.Second)
	if x := s.Status(); !x.AP || x.Mode != system50.STB || g.State().AP {
		t.Fatalf("on in STB: S-TEC %+v, GFC %+v", x, g.State())
	}
	s.Key("PUSH", false)
	waitFor(t, "HDG on both", 3*time.Second, func() bool {
		return g.State().AP && g.State().LatActive == "HDG" && s.Status().Mode == system50.HDG
	})
	// a second GFC joins: the three agree
	h := addGFC(ins[0])
	waitFor(t, "the second GFC joins in HDG", 5*time.Second, func() bool { return h.State().AP && h.State().LatActive == "HDG" })
	s.Key("ALT", false)
	waitFor(t, "ALT on the three", 3*time.Second, func() bool {
		return s.Status().ALT && g.State().VertActive == "ALT" && h.State().VertActive == "ALT"
	})
	time.Sleep(3 * time.Second)
	if !g.State().AP || !h.State().AP || !s.Status().AP || s.Status().Mode != system50.HDG {
		t.Fatalf("not steady: %+v, %+v, %+v", g.State(), h.State(), s.Status())
	}

	// a GFC that takes over with no key pressed on it brings a later one in
	ins[1].RemovePanel("gfc")
	ins[2].RemovePanel("stec")
	waitFor(t, "the second GFC takes over", 5*time.Second, func() bool { return active() == panelAddr(ins[0], "gfc") })
	time.Sleep(2 * time.Second)
	g = addGFC(ins[1])
	waitFor(t, "the first GFC is back in HDG and ALT", 5*time.Second, func() bool {
		x := g.State()
		return x.AP && x.LatActive == "HDG" && x.VertActive == "ALT"
	})
	if !h.State().AP {
		t.Fatal("the joining GFC switched the autopilot off")
	}
}

// Three units of two types settle: once a key has gone round, no unit
// raises the version again.
func TestSharedAutopilotSettles(t *testing.T) { synctest.Test(t, testSharedAutopilotSettles) }

func testSharedAutopilotSettles(t *testing.T) {
	ins, cps, _ := demoRig(t, 3)
	s := addSTEC(ins[0])
	waitFor(t, "RDY", 10*time.Second, func() bool { return s.Status().RDY })
	g, h := addGFC(ins[1]), addGFC(ins[2])
	waitFor(t, "ready", 10*time.Second, func() bool { return g.A.Ready() && h.A.Ready() })
	port := cps[0].Port()
	port.Subscribe(labels.APShared)
	ver := func() (v labels.SysVersion) {
		sig, _ := port.Latest(labels.APShared, panelAddr(ins[0], "stec"))
		return labels.DecodeAPShared(sig.Rec).Ver
	}
	for _, press := range []func(){
		func() { s.Key("ON/OFF", false) }, func() { g.Key("HDG", false) }, func() { h.Key("ALT", false) },
		func() { h.Key("VS", false) }, func() { s.Key("REV", false) }, func() { g.Key("ALT", false) }, func() { g.Key("AP", false) },
	} {
		before := ver()
		press()
		time.Sleep(2 * time.Second)
		settled := ver()
		time.Sleep(5 * time.Second)
		if now := ver(); now != settled || now.N > before.N+4 {
			t.Fatalf("versions %v, %v, then %v: the units keep changing each other", before, settled, now)
		}
	}
	if s.Status().AP || g.State().AP || h.State().AP {
		t.Fatal("not off on all")
	}
}
