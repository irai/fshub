package all

import (
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/garmin/gtn625"
	"github.com/irai/fshub/panels/navbus"
)

// The rules every shared state keeps ("Shared avionics state: the
// invariants", docs/network-architecture.md): it outlives the unit it was
// set on, never all the units, and a standby changes nothing by itself.

// apFlyHDG lists every autopilot type, with the keys that make it fly HDG
// from off. A new type needs only a line here: TestEveryAutopilotShares
// holds it to the same rules as the others.
var apFlyHDG = map[string][]string{
	"garmin.gfc600": {"AP", "HDG"},
	"stec.system50": {"ON/OFF", "PUSH"},
}

func TestEveryAutopilotShares(t *testing.T) {
	n := 0
	for _, i := range panels.List() {
		if i.GroupOf() != panels.GroupAutopilots {
			continue
		}
		n++
		if apFlyHDG[i.Type] == nil {
			t.Errorf("autopilot %q is not in apFlyHDG: add the keys that fly HDG", i.Type)
		}
	}
	if n != len(apFlyHDG) {
		t.Errorf("%d autopilot types registered, %d in apFlyHDG", n, len(apFlyHDG))
	}
	for flying := range apFlyHDG {
		for standby := range apFlyHDG {
			t.Run(flying+" with "+standby, func(t *testing.T) {
				synctest.Test(t, func(t *testing.T) { testAutopilotShares(t, flying, standby) })
			})
		}
	}
}

func testAutopilotShares(t *testing.T, flying, standby string) {
	net := bus.NewMemNet()
	ins, cps, plane := demoRigOn(t, net, 4)
	add := func(in *bus.Instance, typ string) bus.Panel {
		t.Helper()
		for _, i := range panels.List() {
			if i.Type == typ {
				p, err := i.New(panels.Config{})
				if err != nil {
					t.Fatal(err)
				}
				in.AddPanel("ap", p)
				return p
			}
		}
		t.Fatalf("no panel type %q", typ)
		return nil
	}
	waitFor(t, "the gateway's panel runs", 5*time.Second, func() bool { return cps[0].Port() != nil })
	watch := cps[0].Port()
	watch.Subscribe(labels.APShared, labels.ServoStatus)
	// modes is what the unit on an instance shares
	modes := func(in *bus.Instance) uint16 {
		sig, ok := watch.Latest(labels.APShared, panelAddr(in, "ap"))
		if !ok || time.Since(sig.At) > 2*time.Second {
			return 0
		}
		return labels.DecodeAPShared(sig.Rec).Modes
	}
	const hdg = labels.APModeMaster | labels.APModeHDG
	on := func(in *bus.Instance) bool { return modes(in)&hdg == hdg }
	active := func() bus.Addr { a, _ := avsys.ActiveUnit(watch, avsys.AP, 1); return a }
	// flown: by the servos, as the demo's own pilot holds a heading too
	flown := func() bool {
		sig, ok := watch.Latest(labels.ServoStatus, 0)
		return ok && labels.DecodeServoStatus(sig.Rec).Engaged&labels.AxisRoll != 0 && plane().GetAutopilot().HeadingHold
	}

	x := add(ins[1], flying)
	waitFor(t, "the first is in", 10*time.Second, func() bool { return active() != 0 && active() == panelAddr(ins[1], "ap") })
	add(ins[2], standby)
	time.Sleep(2 * time.Second)
	for _, k := range apFlyHDG[flying] {
		x.(bus.Input).Key(k, false)
		time.Sleep(500 * time.Millisecond)
	}
	waitFor(t, "HDG on both", 5*time.Second, func() bool { return on(ins[1]) && on(ins[2]) && flown() })

	// the standby's host loses the network, and with it all its sensors:
	// the one that flies flies on, and the standby shows that when it is back
	net.Partition(func(a, b string) bool { return a == "2" || b == "2" })
	time.Sleep(6 * time.Second)
	if !flown() {
		t.Fatal("the aircraft is not flown while the standby is away")
	}
	net.Partition(nil)
	for i := 0; i < 40; i++ {
		time.Sleep(100 * time.Millisecond)
		if !on(ins[1]) || !flown() {
			t.Fatalf("the standby, back, switched the autopilot off (%d ms)", (i+1)*100)
		}
	}
	if !on(ins[2]) || active() != panelAddr(ins[1], "ap") {
		t.Fatalf("the standby, back: modes %x, active unit %d", modes(ins[2]), active())
	}

	// the one it was set on goes: the standby flies on, and one that joins
	// has the state from it
	ins[1].RemovePanel("ap")
	waitFor(t, "the standby flies on", 5*time.Second, func() bool { return active() == panelAddr(ins[2], "ap") && flown() })
	time.Sleep(3 * time.Second)
	add(ins[3], flying)
	waitFor(t, "the one that joined shows HDG", 5*time.Second, func() bool { return on(ins[3]) })
	time.Sleep(2 * time.Second)
	if !on(ins[2]) || !on(ins[3]) || !flown() {
		t.Fatalf("after joining: %x and %x, flown %v", modes(ins[2]), modes(ins[3]), flown())
	}

	// all go, and come back at the same addresses: off
	ins[2].RemovePanel("ap")
	ins[3].RemovePanel("ap")
	time.Sleep(5 * time.Second)
	add(ins[2], standby)
	add(ins[3], flying)
	for i := 0; i < 50; i++ {
		time.Sleep(100 * time.Millisecond)
		if modes(ins[2]) != 0 || modes(ins[3]) != 0 {
			t.Fatalf("engaged from an old copy: %x and %x", modes(ins[2]), modes(ins[3]))
		}
	}
}

// The flight plan and the simulator output settings of a GPS system pass
// from navigator to navigator, and end with the last one.
func TestPlanOutlivesItsNavigator(t *testing.T) { synctest.Test(t, testPlanOutlivesItsNavigator) }

func testPlanOutlivesItsNavigator(t *testing.T) {
	r := newRig(t, 4)
	withCockpit(r)
	env := &navbus.Env{DB: navdb.Demo()}
	add := func(i int) *gtn625.Panel {
		p := gtn625.New(env, "screen")
		r.ins[i].AddPanel("screen", p)
		time.Sleep(3 * time.Second)
		return p
	}
	a, b := add(0), add(1)
	start := a.U.LinkSettings()
	set := start
	set.HSICourse = !set.HSICourse
	a.U.LoadLinkSettings(set)
	a.U.LoadSharedPlan(plan(env.DB, "YSBK", "YSHW"))
	has := func(p *gtn625.Panel) bool {
		return idents(p.U.SharedPlan()) == "YSBK YSHW" && p.U.LinkSettings() == set
	}
	waitFor(t, "the second has it", 3*time.Second, func() bool { return has(b) })

	// each hands it on to the next, with the one it came from gone
	_, port, _ := r.ins[3].Panel("cockpit")
	var puts atomic.Int32
	port.Objects().Watch(navbus.ObjFPL, navbus.FPLSchema2, func(bus.Object) { puts.Add(1) })
	r.ins[0].RemovePanel("screen")
	time.Sleep(3 * time.Second)
	c := add(2)
	if !has(c) {
		t.Fatalf("one that joined has %q, %+v", idents(c.U.SharedPlan()), c.U.LinkSettings())
	}
	r.ins[1].RemovePanel("screen")
	time.Sleep(3 * time.Second)
	d := add(3)
	if !has(d) || !has(c) {
		t.Fatalf("the next that joined has %q, %+v", idents(d.U.SharedPlan()), d.U.LinkSettings())
	}

	// handing on comes to rest
	n := puts.Load()
	time.Sleep(3 * time.Second)
	if got := puts.Load(); got != n {
		t.Fatalf("the plan was sent %d times with no input", got-n)
	}

	// a pilot's edit still counts after the state was handed on
	d.U.LoadSharedPlan(plan(env.DB, "YSBK", "YSCN"))
	waitFor(t, "the edit on the other", 3*time.Second, func() bool { return idents(c.U.SharedPlan()) == "YSBK YSCN" })

	// all go, and come back at the same addresses: nothing is left
	r.ins[2].RemovePanel("screen")
	r.ins[3].RemovePanel("screen")
	time.Sleep(3 * time.Second)
	c, d = add(2), add(3)
	time.Sleep(3 * time.Second)
	for _, p := range []*gtn625.Panel{c, d} {
		if x := idents(p.U.SharedPlan()); x != "" || p.U.LinkSettings() != start {
			t.Fatalf("from an old copy: %q, %+v", x, p.U.LinkSettings())
		}
	}
}
