package all

import (
	"context"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
	gnsunit "github.com/irai/fshub/gns/unit"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/cockpit"
	"github.com/irai/fshub/panels/garmin/gns530"
	"github.com/irai/fshub/panels/garmin/gtn625"
	"github.com/irai/fshub/panels/navbus"
)

func plan(db *navdb.DB, idents ...string) nav.ResolvedPlan {
	var sp nav.SharedPlan
	for _, id := range idents {
		w := db.Find(id, geo.LatLon{Lat: -34, Lon: 151})[0]
		sp.Waypoints = append(sp.Waypoints, nav.SharedWaypoint{Ident: w.Ident, Kind: w.Kind.String(), Lat: w.Pos.Lat, Lon: w.Pos.Lon})
	}
	return nav.Resolve(sp, db, nil)
}

func idents(sp nav.SharedPlan) string {
	var s []string
	for _, w := range sp.Waypoints {
		s = append(s, w.Ident)
	}
	return strings.Join(s, " ")
}

// Phase 5 milestone: GTN#1 and GNS#1 on different hosts edit the same plan
// live; crossfill between GPS systems can be turned off per panel; a
// navigator that joins later adopts the plan instead of wiping it.
func TestCrossfillGTNandGNS(t *testing.T) { synctest.Test(t, testCrossfillGTNandGNS) }

func testCrossfillGTNandGNS(t *testing.T) {
	r := newRig(t, 4)
	cps := withCockpit(r)
	env := &navbus.Env{DB: navdb.Demo()}
	gtn := gtn625.New(env, "screen")
	gns := gns530.New(env, "screen")
	r.ins[1].AddPanel("screen", gtn)
	r.ins[2].AddPanel("screen", gns)
	waitFor(t, "both navigators described", 4*time.Second, func() bool {
		return len(r.ins[1].Directory().ByRole(navbus.RoleCrossfill)) == 2 && len(r.ins[2].Directory().ByRole(navbus.RoleCrossfill)) == 2
	})
	time.Sleep(400 * time.Millisecond) // both have taken their baseline

	gtn.U.LoadSharedPlan(plan(env.DB, "YSBK", "YSCN")) // the pilot edits on the GTN
	waitFor(t, "GNS shows the GTN's plan", 3*time.Second, func() bool { return idents(gns.U.SharedPlan()) == "YSBK YSCN" })

	gns.U.LoadSharedPlan(plan(env.DB, "YSBK", "YSHW", "YWOL")) // then on the GNS
	waitFor(t, "GTN shows the GNS's plan", 3*time.Second, func() bool { return idents(gtn.U.SharedPlan()) == "YSBK YSHW YWOL" })

	// the plan is not bounced back and forth
	time.Sleep(300 * time.Millisecond)
	if idents(gtn.U.SharedPlan()) != "YSBK YSHW YWOL" || idents(gns.U.SharedPlan()) != "YSBK YSHW YWOL" {
		t.Fatal("plans diverged")
	}

	// a GTN joining later adopts the plan
	late := gtn625.New(env, "screen")
	r.ins[3].AddPanel("screen", late)
	waitFor(t, "late GTN adopts the plan", 4*time.Second, func() bool { return idents(late.U.SharedPlan()) == "YSBK YSHW YWOL" })
	if idents(gtn.U.SharedPlan()) != "YSBK YSHW YWOL" {
		t.Fatal("the late GTN wiped the plan")
	}

	// crossfill is between systems: the GNS wired as GPS 2 still shares
	// (crossfill on by default), then crossfill off on it (PANEL_SETUP from
	// another panel)
	_, gnsPort, _ := r.ins[2].Panel("screen")
	_, gtnPort, _ := r.ins[1].Panel("screen")
	gnsName := gnsPort.Descriptor().Name()
	waitFor(t, "GNS wired as GPS 2", 3*time.Second, func() bool {
		return cps[0].Edit(cockpit.Edit{Op: "system", Panel: gnsName, Function: avsys.GPS, System: 2}) == nil
	})
	waitFor(t, "every instance has it", 3*time.Second, func() bool {
		return cockpit.Current(gnsPort).SystemOf(gnsName, avsys.GPS) == 2 && cockpit.Current(gtnPort).SystemOf(gnsName, avsys.GPS) == 2
	})
	gtn.U.LoadSharedPlan(plan(env.DB, "YSBK", "YSCN"))
	waitFor(t, "GNS on GPS 2 crossfills", 3*time.Second, func() bool { return idents(gns.U.SharedPlan()) == "YSBK YSCN" })

	// between systems only the plan crosses: guidance set on GPS 1 (a CDI
	// scale on the GTN) stays on GPS 1, and GPS 2's own (OBS on the GNS)
	// stays on GPS 2
	sp := gtn.U.SharedPlan()
	sp.CDIScale = int(nav.CDI0_3)
	gtn.U.LoadSharedPlan(nav.Resolve(sp, env.DB, nil))
	waitFor(t, "the late GTN on GPS 1 takes the CDI scale", 3*time.Second, func() bool { return late.U.SharedPlan().CDIScale == int(nav.CDI0_3) })
	gns.U.Press(gnsunit.KeyENT) // the power-up pages
	gns.U.Press(gnsunit.KeyENT)
	gns.U.Press(gnsunit.KeyOBS)
	waitFor(t, "OBS on the GNS", 3*time.Second, func() bool { return gns.U.SharedPlan().OBS })
	time.Sleep(500 * time.Millisecond)
	if g := gns.U.SharedPlan(); g.CDIScale != int(nav.CDIAuto) || !g.OBS {
		t.Errorf("GNS on GPS 2: CDI scale %d, OBS %v; want its own Auto, OBS on", g.CDIScale, g.OBS)
	}
	for name, u := range map[string]*gtn625.Panel{"GTN": gtn, "late GTN": late} {
		if g := u.U.SharedPlan(); g.OBS || g.CDIScale != int(nav.CDI0_3) {
			t.Errorf("%s on GPS 1: OBS %v, CDI scale %d; want OBS off, 0.3 NM", name, g.OBS, g.CDIScale)
		}
	}
	gns.U.Press(gnsunit.KeyOBS)

	if _, err := gtnPort.Command(context.Background(), bus.To(gnsPort.Addr()), labels.CmdPanelSetup, labels.PanelSetupCmd{Crossfill: 2}.Append(nil)); err != nil {
		t.Fatal(err)
	}
	gtn.U.LoadSharedPlan(plan(env.DB, "YSSY", "YSCB"))
	waitFor(t, "late GTN follows", 3*time.Second, func() bool { return idents(late.U.SharedPlan()) == "YSSY YSCB" })
	time.Sleep(300 * time.Millisecond)
	if got := idents(gns.U.SharedPlan()); got != "YSBK YSCN" {
		t.Fatalf("GNS on GPS 2 with crossfill off changed to %q", got)
	}
}

// OBS pressed on GPS 2 around the moment a plan is edited on GPS 1: both
// inputs count. Every unit shows the plan, and the units of one system have
// the same OBS mode, whatever the order.
func TestCrossfillEditDuringOBS(t *testing.T) { synctest.Test(t, testCrossfillEditDuringOBS) }

func testCrossfillEditDuringOBS(t *testing.T) {
	r := newRig(t, 5)
	cps := withCockpit(r)
	env := &navbus.Env{DB: navdb.Demo()}
	gtn, gtnB := gtn625.New(env, "screen"), gtn625.New(env, "screen")
	gns, gnsB := gns530.New(env, "screen"), gns530.New(env, "screen")
	r.ins[1].AddPanel("screen", gtn)
	r.ins[2].AddPanel("screen", gns)
	r.ins[3].AddPanel("screen", gnsB)
	r.ins[4].AddPanel("screen", gtnB)
	waitFor(t, "four navigators described", 5*time.Second, func() bool {
		for _, in := range r.ins[1:] {
			if len(in.Directory().ByRole(navbus.RoleCrossfill)) != 4 {
				return false
			}
		}
		return true
	})
	for _, in := range r.ins[2:4] {
		_, p, _ := in.Panel("screen")
		waitFor(t, "GNS wired as GPS 2", 3*time.Second, func() bool {
			return cps[0].Edit(cockpit.Edit{Op: "system", Panel: p.Descriptor().Name(), Function: avsys.GPS, System: 2}) == nil
		})
	}
	time.Sleep(time.Second)     // every instance has the profile
	gns.U.Press(gnsunit.KeyENT) // the power-up pages
	gns.U.Press(gnsunit.KeyENT)

	plans := [][]string{{"YSBK", "YSCN"}, {"YSSY", "YSCB"}}
	for i := range 80 {
		want := strings.Join(plans[i%2], " ")
		// OBS from 200 ms before the edit to 200 ms after it
		gap := time.Duration(i*5-200) * time.Millisecond
		press := func() { gns.U.Press(gnsunit.KeyOBS) }
		if gap < 0 {
			press()
			time.Sleep(-gap)
		}
		gtn.U.LoadSharedPlan(plan(env.DB, plans[i%2]...))
		if gap >= 0 {
			time.Sleep(gap)
			press()
		}
		time.Sleep(2 * time.Second)
		for name, u := range map[string]navbus.Planner{"GTN": gtn.U, "GTN B": gtnB.U, "GNS": gns.U, "GNS B": gnsB.U} {
			if got := idents(u.SharedPlan()); got != want {
				t.Errorf("OBS %v after the edit: %s shows %q, want %q", gap, name, got, want)
			}
		}
		a, b := gns.U.SharedPlan(), gnsB.U.SharedPlan()
		if a.OBS != b.OBS || a.OBSCourse != b.OBSCourse {
			t.Errorf("OBS %v after the edit: GNS OBS %v %v, GNS B %v %v", gap, a.OBS, a.OBSCourse, b.OBS, b.OBSCourse)
		}
		if gtn.U.SharedPlan().OBS || gtnB.U.SharedPlan().OBS {
			t.Errorf("OBS %v after the edit: GPS 2's OBS reached GPS 1", gap)
		}
	}
}

// A display sees a navigator's plan from the start, before any edit: the
// navigator puts its shown plan (fpl.view) at start-up, while its start-up
// fpl stays a baseline that partners don't adopt.
func TestPlanViewAtStartup(t *testing.T) { synctest.Test(t, testPlanViewAtStartup) }

func testPlanViewAtStartup(t *testing.T) {
	r := newRig(t, 3)
	env := &navbus.Env{DB: navdb.Demo()}
	gtn := gtn625.New(env, "screen")
	gtn.U.LoadSharedPlan(plan(env.DB, "YSBK", "YSCN")) // already loaded when it joins
	gns := gns530.New(env, "screen")
	r.ins[2].AddPanel("screen", gns)
	waitFor(t, "GNS on the bus", 4*time.Second, func() bool { _, p, ok := r.ins[2].Panel("screen"); return ok && p != nil })
	_, port, _ := r.ins[2].Panel("screen")
	got := make(chan string, 16)
	navbus.WatchPlans(port, func(owner bus.Addr, sp nav.SharedPlan) { got <- idents(sp) })
	r.ins[1].AddPanel("screen", gtn)
	deadline := time.After(4 * time.Second)
	for {
		select {
		case s := <-got:
			if s == "YSBK YSCN" {
				time.Sleep(300 * time.Millisecond)
				if g := idents(gns.U.SharedPlan()); g != "" {
					t.Fatalf("the GNS adopted the GTN's start-up plan: %q", g)
				}
				return
			}
		case <-deadline:
			t.Fatal("no plan view from the GTN")
		}
	}
}

func TestDowngradeFPL(t *testing.T) { synctest.Test(t, testDowngradeFPL) }

func testDowngradeFPL(t *testing.T) {
	b := []byte(`{"waypoints":[{"ident":"YSBK","kind":"APT","lat":1,"lon":2}],"procs":[{"kind":2,"airport":"YSCN","ident":"R06"}]}`)
	out, lossy, ok := navbus.DowngradeFPL(b, 2, 1)
	if !ok || !lossy || strings.Contains(string(out), "procs") || !strings.Contains(string(out), "YSBK") {
		t.Fatalf("downgrade: %s %v %v", out, lossy, ok)
	}
}
