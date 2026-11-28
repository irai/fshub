package all

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/cockpit"
	"github.com/irai/fshub/panels/garmin/gfc600"
	"github.com/irai/fshub/panels/garmin/gns530"
	"github.com/irai/fshub/panels/garmin/gtn625"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim"
	"github.com/irai/fshub/panels/sim/demo"
)

// demoRig is n instances with the demo aircraft on the first (the
// gateway) and a cockpit panel on each.
func demoRig(t *testing.T, n int) ([]*bus.Instance, []*cockpit.Panel, func() *demo.Sim) {
	var planeP atomic.Pointer[demo.Sim]
	net := bus.NewMemNet()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	var ins []*bus.Instance
	var cps []*cockpit.Panel
	for i := 0; i < n; i++ {
		cfg := bus.Config{InstanceID: uint64(i + 1), Transport: net.Endpoint(fmt.Sprint(i)), Timing: bus.FastTiming(), Logger: quiet}
		if i == 0 {
			cfg.Sim = sim.Hooks{NoReal: true, DemoOn: func() bool { return true }, NewDemo: func() fs.FlightSimulatorInterface {
				p := demo.New(demo.Options{Start: geo.LatLon{Lat: -33.9244, Lon: 150.9883}, HeadingMag: 90, IASKt: 120, AltFt: 3500})
				planeP.Store(p)
				return p
			}}
		}
		in, _ := bus.New(cfg)
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		go in.Run(ctx)
		cp := cockpit.New(nil)
		in.AddPanel("cockpit", cp)
		ins, cps = append(ins, in), append(cps, cp)
	}
	return ins, cps, func() *demo.Sim { return planeP.Load() }
}

func panelAddr(in *bus.Instance, key string) bus.Addr {
	if _, port, ok := in.Panel(key); ok {
		return port.Addr()
	}
	return 0
}

// Two GFCs on AP 1 are one autopilot: they share their settings, and the
// gateway takes the first one's commands. Neither knows which is taken.
// Switch the first off and the second flies on. Back, the first is second
// in line with the same settings. Wired as AP 2 it is a separate
// autopilot.
func TestAvsysAPFailsOver(t *testing.T) { synctest.Test(t, testAvsysAPFailsOver) }

func testAvsysAPFailsOver(t *testing.T) {
	ins, cps, plane := demoRig(t, 3)
	gfcA := gfc600.NewPanel(gfc600.DefaultConfig())
	ins[1].AddPanel("gfc", gfcA)
	active := func() bus.Addr { a, _ := avsys.ActiveUnit(cps[0].Port(), avsys.AP, 1); return a }
	waitFor(t, "GFC#1 is AP 1's active unit", 10*time.Second, func() bool {
		return plane() != nil && active() != 0 && active() == panelAddr(ins[1], "gfc")
	})

	// the second GFC is on AP 1 too, as in a GA aircraft: GFC#1 came first
	// and keeps it
	gfcB := gfc600.NewPanel(gfc600.DefaultConfig())
	ins[2].AddPanel("gfc", gfcB)
	waitFor(t, "both GFCs on AP 1", 5*time.Second, func() bool {
		return len(avsys.Units(ins[0].Directory(), cps[0].Profile(), avsys.AP, 1)) == 2
	})
	time.Sleep(500 * time.Millisecond)
	if a := active(); a != panelAddr(ins[1], "gfc") {
		t.Fatalf("AP 1's active unit %d, want the first one, GFC#1 (%d)", a, panelAddr(ins[1], "gfc"))
	}

	// one autopilot: AP pressed on GFC#1 engages GFC#2 too, HDG pressed on
	// GFC#2 shows on GFC#1
	gfcA.Key("AP", false)
	waitFor(t, "both GFCs engaged, the aircraft flown", 3*time.Second, func() bool {
		return gfcA.State().AP && gfcB.State().AP && plane().GetAutopilot().Master && gfcA.A.LastInputs().Servo.Engaged != 0
	})
	gfcB.Key("HDG", false)
	waitFor(t, "HDG on both", 3*time.Second, func() bool {
		return gfcA.State().LatActive == "HDG" && gfcB.State().LatActive == "HDG" && plane().GetAutopilot().HeadingHold
	})

	// GFC#1 is switched off: AP 1 moves to GFC#2, which keeps flying in HDG
	addrB := panelAddr(ins[2], "gfc")
	ins[1].RemovePanel("gfc")
	waitFor(t, "AP 1 fails over to GFC#2", 5*time.Second, func() bool { return active() == addrB })
	time.Sleep(2500 * time.Millisecond) // past the servos' grace
	if s := gfcB.State(); !s.AP || s.LatActive != "HDG" || gfcB.A.LastInputs().Servo.Engaged == 0 || !plane().GetAutopilot().HeadingHold {
		t.Fatalf("after the failover: GFC#2 %+v, servos %+v", s, gfcB.A.LastInputs().Servo)
	}

	// GFC#1 comes back: second in line, with the system's settings
	gfcA2 := gfc600.NewPanel(gfc600.DefaultConfig())
	ins[1].AddPanel("gfc", gfcA2)
	waitFor(t, "the restarted GFC#1 shows AP and HDG", 5*time.Second, func() bool {
		s := gfcA2.State()
		return s.AP && s.LatActive == "HDG"
	})
	time.Sleep(time.Second)
	if a := active(); a != addrB {
		t.Fatalf("AP 1's active unit %d after GFC#1 restarted, want GFC#2 (%d)", a, addrB)
	}
	if !plane().GetAutopilot().Master || gfcB.A.LastInputs().Servo.Engaged == 0 {
		t.Fatal("the restarted GFC#1 disengaged the autopilot")
	}

	// GFC#1 wired as AP 2: a separate autopilot, which the aircraft does
	// not have. GFC#2's changes no longer reach it.
	_, portA, _ := ins[1].Panel("gfc")
	nameA := portA.Descriptor().Name()
	waitFor(t, "edit accepted", 3*time.Second, func() bool {
		return cps[1].Edit(cockpit.Edit{Op: "system", Panel: nameA, Function: avsys.AP, System: 2}) == nil
	})
	waitFor(t, "the profile reaches every instance", 3*time.Second, func() bool {
		return cps[1].Profile().SystemOf(nameA, avsys.AP) == 2 && cps[2].Profile().SystemOf(nameA, avsys.AP) == 2
	})
	gfcB.Key("HDG", false) // HDG off: ROL
	waitFor(t, "GFC#2 in ROL", 3*time.Second, func() bool { return gfcB.State().LatActive == "ROL" })
	time.Sleep(500 * time.Millisecond)
	if s := gfcA2.State(); s.LatActive != "HDG" {
		t.Fatalf("GFC#1 on AP 2 took AP 1's change: %+v", s)
	}
	if a := active(); a != addrB {
		t.Fatalf("AP 1's active unit %d, want GFC#2 (%d)", a, addrB)
	}
}

// Two navigators on GPS 1: the first drives the sim GPS through the
// coupler. Switched off, the second takes over.
func TestAvsysGPSFailsOver(t *testing.T) { synctest.Test(t, testAvsysGPSFailsOver) }

func testAvsysGPSFailsOver(t *testing.T) {
	r := newRig(t, 3)
	withCockpit(r)
	env := &navbus.Env{DB: navdb.Demo()}
	r.ins[1].AddPanel("screen", gtn625.New(env, "screen"))
	gtnAddr := func() bus.Addr { return panelAddr(r.ins[1], "screen") }
	_, watch, _ := r.ins[2].Panel("cockpit")
	src := func() bus.Addr {
		s, ok := watch.Latest(labels.CDISource, 0)
		if !ok {
			return 0
		}
		return bus.Addr(labels.DecodeCDISource(s.Rec).Src)
	}
	watch.Subscribe(labels.CDISource)
	waitFor(t, "GTN#1 couples as GPS 1", 10*time.Second, func() bool { return gtnAddr() != 0 && src() == gtnAddr() })

	r.ins[2].AddPanel("screen", gns530.New(env, "screen"))
	gnsAddr := func() bus.Addr { return panelAddr(r.ins[2], "screen") }
	waitFor(t, "GNS#1 is on GPS 1 too", 5*time.Second, func() bool {
		return len(avsys.Units(watch.Directory(), cockpit.Current(watch), avsys.GPS, 1)) == 2
	})
	time.Sleep(500 * time.Millisecond)
	if src() != gtnAddr() {
		t.Fatalf("coupled to %d, want the first on GPS 1, GTN#1 (%d)", src(), gtnAddr())
	}
	addr := gnsAddr()
	r.ins[1].RemovePanel("screen")
	waitFor(t, "GPS 1 fails over to GNS#1", 5*time.Second, func() bool { return src() == addr })
}
