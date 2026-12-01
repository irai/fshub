package all

import (
	"fmt"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/link"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
	gnsunit "github.com/irai/fshub/gns/unit"
	"github.com/irai/fshub/panels/garmin/gns530"
	"github.com/irai/fshub/panels/garmin/gtn625"
	"github.com/irai/fshub/panels/garmin/gtn635"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim/simtest"
)

// Flying the simulator's own flight plan (the navigators follow the sim's
// GPS leg) with the GPS coupled, on a simulator whose GPS behaves as MSFS's:
// once fshub overrides it, the sim's own leg can't be read. The CDI must
// keep showing the leg. User report 2026-12-01: in MSFS a few degrees off
// track, the CDI showed nothing; the navigators had dropped the leg
// because the hidden leg read as "the sim plan was removed".
func TestCoupledSimLegStays(t *testing.T) { synctest.Test(t, testCoupledSimLegStays) }

func testCoupledSimLegStays(t *testing.T) {
	r := newRig(t, 3)
	env := &navbus.Env{DB: navdb.Demo()}
	gtn := gtn625.New(env, "screen")
	gns := gns530.New(env, "screen")
	r.ins[1].AddPanel("screen", gtn)
	r.ins[2].AddPanel("screen", gns)
	r.sim.Update(func(f *simtest.FakeSim) {
		f.MSFSGPS = true
		f.Leg = legTo(env.DB, "YSBK", "YSCN")
	})
	waitFor(t, "both navigators follow the sim leg", 5*time.Second, func() bool {
		return idents(gtn.U.SharedPlan()) == "YSBK YSCN" && idents(gns.U.SharedPlan()) == "YSBK YSCN"
	})

	// the coupler tests the sim GPS (Auto), then overrides it with the leg
	coupled := func() bool {
		var ok bool
		r.sim.Update(func(f *simtest.FakeSim) {
			n := len(f.GPS)
			ok = f.Overridden && n > 0 && f.GPS[n-1].Active && f.GPS[n-1].NextIdent == "YSCN"
		})
		return ok
	}
	waitFor(t, "the sim GPS is coupled to the leg", 15*time.Second, coupled)

	// and it stays coupled: the navigators keep the leg, and the coupler
	// does not let go
	var releases int
	r.sim.Update(func(f *simtest.FakeSim) { releases = f.Releases })
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(200 * time.Millisecond) {
		if a, b := idents(gtn.U.SharedPlan()), idents(gns.U.SharedPlan()); a != "YSBK YSCN" || b != "YSBK YSCN" {
			t.Fatalf("a navigator dropped the leg while coupled: GTN %q, GNS %q", a, b)
		}
	}
	if !coupled() {
		t.Fatal("the sim GPS is no longer coupled to the leg")
	}
	r.sim.Update(func(f *simtest.FakeSim) {
		if f.Releases != releases {
			t.Errorf("the coupler let go of the sim GPS %d times while the leg was flown", f.Releases-releases)
		}
	})

	// a navigator that starts now flies the same leg: while the GPS is
	// overridden the gateway sends no new leg, and the bus keeps sending
	// the last one (SIM_GPS_LEG's keep-alive), which it follows as the
	// others do
	late := gtn625.New(env, "screen")
	r.ins[0].AddPanel("screen", late)
	waitFor(t, "the late navigator has the leg", 5*time.Second, func() bool {
		sp := late.U.SharedPlan()
		return idents(sp) == "YSBK YSCN" && sp.Active == "YSCN" && sp.Comment == navbus.SimLegComment
	})
	if !coupled() {
		t.Fatal("the sim GPS is no longer coupled to the leg")
	}
}

// The navigators on GPS 1 are one system: the last pilot input on any of
// them sets the system, every unit shows it, and the simulator's CDI flies
// it, whichever unit the gateway takes as GPS 1. The plan is entered on
// one, a direct-to on another (user request 2026-12-01).
func TestGPSSystemLastInputWins(t *testing.T) { synctest.Test(t, testGPSSystemLastInputWins) }

func testGPSSystemLastInputWins(t *testing.T) {
	r := newRig(t, 4)
	env := &navbus.Env{DB: navdb.Demo()}
	gtnA := gtn625.New(env, "screen")
	gtnB := gtn635.New(env, "screen")
	gns := gns530.New(env, "screen")
	r.ins[1].AddPanel("screen", gtnA)
	r.ins[2].AddPanel("screen", gtnB)
	r.ins[3].AddPanel("screen", gns)
	r.sim.Update(func(f *simtest.FakeSim) { f.MSFSGPS = true })
	units := map[string]navbus.Planner{"GTN 625": gtnA.U, "GTN 635": gtnB.U, "GNS 530": gns.U}
	all := func(what string, ok func(nav.SharedPlan) bool) {
		t.Helper()
		end := time.Now().Add(5 * time.Second)
		for {
			missing := ""
			for name, u := range units {
				if sp := u.SharedPlan(); !ok(sp) {
					missing += fmt.Sprintf("\n  %s: active %q direct %v OBS %v %.0f° CDI %d comment %q", name, sp.Active, sp.Direct, sp.OBS, sp.OBSCourse, sp.CDIScale, sp.Comment)
				}
			}
			if missing == "" {
				return
			}
			if time.Now().After(end) {
				t.Fatalf("timed out: %s on every navigator; not on:%s", what, missing)
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	simFlies := func(what, ident string) {
		t.Helper()
		waitFor(t, "the sim's CDI flies "+what, 15*time.Second, func() bool {
			var ok bool
			r.sim.Update(func(f *simtest.FakeSim) {
				n := len(f.GPS)
				ok = f.Overridden && n > 0 && f.GPS[n-1].Active && f.GPS[n-1].NextIdent == ident
			})
			return ok
		})
	}

	// every navigator running (a plan loaded before then is a unit's
	// start-up state, which is never sent)
	waitFor(t, "three navigators on the bus", 5*time.Second, func() bool {
		for _, in := range r.ins[1:] {
			if len(navbus.NavSources(in.Directory())) != 3 {
				return false
			}
		}
		return true
	})
	time.Sleep(time.Second)

	// the plan, entered on the GTN 625
	gtnA.U.LoadSharedPlan(plan(env.DB, "YSBK", "YSHW", "YSSY"))
	all("the plan", func(sp nav.SharedPlan) bool { return idents(sp) == "YSBK YSHW YSSY" && sp.Direct == nil })
	simFlies("the plan's leg to YSHW", "YSHW")

	// a direct-to YSCN, on the GNS 530
	sp := gns.U.SharedPlan()
	w := env.DB.Find("YSCN", geo.LatLon{Lat: -34, Lon: 151})[0]
	sp.Direct = &nav.SharedWaypoint{Ident: w.Ident, Kind: w.Kind.String(), Lat: w.Pos.Lat, Lon: w.Pos.Lon}
	gns.U.LoadSharedPlan(nav.Resolve(sp, env.DB, nil))
	all("the direct-to YSCN", func(sp nav.SharedPlan) bool {
		return idents(sp) == "YSBK YSHW YSSY" && sp.Direct != nil && sp.Direct.Ident == "YSCN"
	})
	simFlies("the direct-to YSCN", "YSCN")

	// and back to the plan, from the GTN 635: activate the leg to YSSY
	sp = gtnB.U.SharedPlan()
	sp.Direct, sp.DirectFrom, sp.Active = nil, nil, "YSSY"
	gtnB.U.LoadSharedPlan(nav.Resolve(sp, env.DB, nil))
	all("the leg to YSSY", func(sp nav.SharedPlan) bool { return sp.Direct == nil && sp.Active == "YSSY" })
	simFlies("the leg to YSSY", "YSSY")

	// guidance travels with the plan: OBS pressed on the GNS 530 puts
	// every unit in OBS mode on the same course (ENT twice first: the
	// pilot acknowledges the power-up pages, which take no other key)
	gns.U.Press(gnsunit.KeyENT)
	gns.U.Press(gnsunit.KeyENT)
	if gns.U.Starting() {
		t.Fatal("the GNS 530 is still on its power-up pages")
	}
	gns.U.Press(gnsunit.KeyOBS)
	var crs float64
	all("OBS mode", func(sp nav.SharedPlan) bool {
		if crs == 0 {
			crs = gns.U.SharedPlan().OBSCourse
		}
		return sp.OBS && crs != 0 && sp.OBSCourse == crs
	})
	// and off again from it
	gns.U.Press(gnsunit.KeyOBS)
	all("OBS off", func(sp nav.SharedPlan) bool { return !sp.OBS })

	// a CDI scale set on the GTN 635
	sp = gtnB.U.SharedPlan()
	sp.CDIScale = int(nav.CDI0_3)
	gtnB.U.LoadSharedPlan(nav.Resolve(sp, env.DB, nil))
	all("the 0.3 NM CDI scale", func(sp nav.SharedPlan) bool { return sp.CDIScale == int(nav.CDI0_3) })

	// a plan edit on another unit keeps the guidance (loading a plan used
	// to reset OBS and the CDI scale on the units that took it)
	gns.U.Press(gnsunit.KeyOBS)
	all("OBS mode again", func(sp nav.SharedPlan) bool { return sp.OBS })
	sp = gtnA.U.SharedPlan()
	sp.Comment = "EDITED"
	gtnA.U.LoadSharedPlan(nav.Resolve(sp, env.DB, nil))
	all("the edit, with OBS and the CDI scale kept", func(sp nav.SharedPlan) bool {
		return sp.Comment == "EDITED" && sp.OBS && sp.CDIScale == int(nav.CDI0_3)
	})

	// the sim output settings, changed on the GNS 530's AUX page
	gns.U.LoadLinkSettings(link.Settings{Mode: link.CourseOnly, HSICourse: false})
	waitFor(t, "every unit takes the sim output settings", 5*time.Second, func() bool {
		for _, u := range []navbus.Linker{gtnA.U, gtnB.U, gns.U} {
			if u.LinkSettings() != (link.Settings{Mode: link.CourseOnly, HSICourse: false}) {
				return false
			}
		}
		return true
	})
}
