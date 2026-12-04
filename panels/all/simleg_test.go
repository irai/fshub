package all

import (
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/garmin/gns530"
	"github.com/irai/fshub/panels/garmin/gtn625"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim/simtest"
)

// legTo is a sim GPS leg between two demo fixes.
func legTo(db *navdb.DB, from, to string) fs.GPSLeg {
	f := db.Find(from, geo.LatLon{Lat: -34, Lon: 151})[0]
	t := db.Find(to, geo.LatLon{Lat: -34, Lon: 151})[0]
	return fs.GPSLeg{Valid: true, HasPrev: true, PrevLat: f.Pos.Lat, PrevLon: f.Pos.Lon, NextLat: t.Pos.Lat, NextLon: t.Pos.Lon}
}

// A plan entered in the sim's own GPS reaches navigators with no plan as
// its active leg, named from the database, and follows the sim to the next
// leg. A plan the pilot builds stops it; deleting that plan resumes it.
func TestNavigatorsMirrorSimGPSLeg(t *testing.T) { synctest.Test(t, testNavigatorsMirrorSimGPSLeg) }

func testNavigatorsMirrorSimGPSLeg(t *testing.T) {
	r := newRig(t, 3)
	env := &navbus.Env{DB: navdb.Demo()}
	gtn := gtn625.New(env, "screen")
	gns := gns530.New(env, "screen")
	r.ins[1].AddPanel("screen", gtn)
	r.ins[2].AddPanel("screen", gns)
	r.sim.Update(func(f *simtest.FakeSim) { f.Leg = legTo(env.DB, "YSBK", "YSCN") })

	both := func(want string) func() bool {
		return func() bool {
			a, b := gtn.U.SharedPlan(), gns.U.SharedPlan()
			return idents(a) == want && idents(b) == want && a.Comment == navbus.SimLegComment && b.Comment == navbus.SimLegComment
		}
	}
	waitFor(t, "both navigators show the sim leg YSBK-YSCN", 5*time.Second, both("YSBK YSCN"))
	if a := gtn.U.SharedPlan().Active; a != "YSCN" {
		t.Fatalf("active waypoint %q, want YSCN", a)
	}

	// the sim sequences
	r.sim.Update(func(f *simtest.FakeSim) { f.Leg = legTo(env.DB, "YSCN", "YWOL") })
	waitFor(t, "both follow to YSCN-YWOL", 5*time.Second, both("YSCN YWOL"))

	// a position with no database fix becomes a user waypoint
	r.sim.Update(func(f *simtest.FakeSim) {
		f.Leg.PrevLat, f.Leg.PrevLon = f.Leg.NextLat, f.Leg.NextLon
		f.Leg.NextLat, f.Leg.NextLon = -34.9, 150.2
	})
	waitFor(t, "unnamed position becomes SIMTO", 5*time.Second, func() bool { return strings.HasSuffix(idents(gtn.U.SharedPlan()), "SIMTO") })

	// the pilot builds a plan on the GTN: crossfill gives it to the GNS and
	// both stop following the sim
	gtn.U.LoadSharedPlan(plan(env.DB, "YSBK", "YSHW", "YSSY"))
	waitFor(t, "GNS gets the pilot's plan", 5*time.Second, func() bool { return idents(gns.U.SharedPlan()) == "YSBK YSHW YSSY" })
	r.sim.Update(func(f *simtest.FakeSim) { f.Leg = legTo(env.DB, "YSBK", "YSCN") })
	time.Sleep(1500 * time.Millisecond)
	if idents(gtn.U.SharedPlan()) != "YSBK YSHW YSSY" || idents(gns.U.SharedPlan()) != "YSBK YSHW YSSY" {
		t.Fatalf("the sim leg replaced the pilot's plan: GTN %q GNS %q", idents(gtn.U.SharedPlan()), idents(gns.U.SharedPlan()))
	}

	// the sim plan is removed: a mirrored plan is cleared
	gtn.U.LoadSharedPlan(plan(env.DB)) // the pilot deletes the plan
	r.sim.Update(func(f *simtest.FakeSim) { f.Leg = legTo(env.DB, "YSCN", "YWOL") })
	waitFor(t, "mirroring resumes after the plan is deleted", 5*time.Second, func() bool { return idents(gtn.U.SharedPlan()) == "YSCN YWOL" })
	r.sim.Update(func(f *simtest.FakeSim) { f.Leg = fs.GPSLeg{} })
	waitFor(t, "mirrored plan cleared with the sim plan", 5*time.Second, func() bool { return idents(gtn.U.SharedPlan()) == "" })
}

// A Direct-To off the mirrored sim leg removes the leg from every
// navigator's plan: it was the sim's, not the pilot's, and would otherwise
// stay on the maps as a white line (user report, GTN 635 at YBTH).
func TestDirectToOffSimLegClearsTheLeg(t *testing.T) {
	synctest.Test(t, testDirectToOffSimLegClearsTheLeg)
}

func testDirectToOffSimLegClearsTheLeg(t *testing.T) {
	r := newRig(t, 3)
	env := &navbus.Env{DB: navdb.Demo()}
	gtn := gtn625.New(env, "screen")
	gns := gns530.New(env, "screen")
	r.ins[1].AddPanel("screen", gtn)
	r.ins[2].AddPanel("screen", gns)
	r.sim.Update(func(f *simtest.FakeSim) { f.Leg = legTo(env.DB, "YSBK", "YSCN") })
	waitFor(t, "both navigators show the sim leg", 5*time.Second, func() bool {
		return idents(gtn.U.SharedPlan()) == "YSBK YSCN" && idents(gns.U.SharedPlan()) == "YSBK YSCN"
	})

	// the pilot goes direct to YSHW on the GTN, off the leg
	sp := gtn.U.SharedPlan()
	w := env.DB.Find("YSHW", geo.LatLon{Lat: -34, Lon: 151})[0]
	sp.Direct = &nav.SharedWaypoint{Ident: w.Ident, Kind: w.Kind.String(), Lat: w.Pos.Lat, Lon: w.Pos.Lon}
	gtn.U.LoadSharedPlan(nav.Resolve(sp, env.DB, nil))

	cleared := func(sp nav.SharedPlan) bool {
		return len(sp.Waypoints) == 0 && sp.Direct != nil && sp.Direct.Ident == "YSHW"
	}
	waitFor(t, "both navigators drop the sim leg and keep the direct-to", 5*time.Second, func() bool {
		return cleared(gtn.U.SharedPlan()) && cleared(gns.U.SharedPlan())
	})
	// the sim still has its leg: the pilot's direct-to stays
	time.Sleep(1500 * time.Millisecond)
	if a, b := gtn.U.SharedPlan(), gns.U.SharedPlan(); !cleared(a) || !cleared(b) {
		t.Fatalf("plans changed after the direct-to: GTN %+v GNS %+v", a, b)
	}
}
