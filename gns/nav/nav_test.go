package nav

import (
	"math"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

func wpt(db *navdb.DB, id string) *navdb.Waypoint { return db.Find(id, geo.LatLon{})[0] }

// fly moves the aircraft along the engine's DTK (correcting toward the course)
// for n seconds at gs knots, returning the final state.
func fly(e *Engine, s State, gs float64, n int, each func(Solution)) State {
	for i := 0; i < n; i++ {
		sol := e.Update(s)
		if each != nil {
			each(sol)
		}
		trk := s.TrackTrue
		if sol.Active {
			// simple intercept: steer DTK plus 3x xtk correction, max 30 deg
			corr := math.Max(-30, math.Min(30, -sol.SteerXTKNM*30))
			trk = geo.Norm360(sol.SteerMag + s.MagVar + corr)
		}
		// turn at max standard rate toward trk
		d := geo.Norm180(trk - s.TrackTrue)
		d = math.Max(-3, math.Min(3, d))
		s.TrackTrue = geo.Norm360(s.TrackTrue + d)
		s.Pos = geo.Destination(s.Pos, s.TrackTrue, gs/3600)
		s.Time = s.Time.Add(time.Second)
	}
	return s
}

func TestDirectTo(t *testing.T) {
	db := navdb.Demo()
	e := New()
	s := State{Valid: true, Pos: wpt(db, "YSSY").Pos, GSKt: 120, TrackTrue: 270, MagVar: 12.8, Time: time.Unix(0, 0).UTC()}
	e.Update(s)
	e.DirectTo(wpt(db, "YSCN"))
	sol := e.Update(s)
	if !sol.Active || sol.ToIdent != "YSCN" || !sol.DirectTo || sol.ToFrom != "TO" {
		t.Fatalf("sol = %+v", sol)
	}
	wantBrg := geo.Norm360(geo.Bearing(s.Pos, wpt(db, "YSCN").Pos) - 12.8)
	if math.Abs(sol.DTKMag-wantBrg) > 0.5 || math.Abs(sol.BRGMag-wantBrg) > 0.5 {
		t.Fatalf("dtk %.1f brg %.1f want %.1f", sol.DTKMag, sol.BRGMag, wantBrg)
	}
	if math.Abs(sol.XTKNM) > 0.01 || math.Abs(sol.CDI) > 0.01 {
		t.Fatalf("xtk %.3f cdi %.3f", sol.XTKNM, sol.CDI)
	}
	if sol.ETE <= 0 || sol.ETA.IsZero() {
		t.Fatal("no ETE/ETA")
	}
	// YSSY is the start; no plan, direct to airport > 31NM? YSCN is ~25NM => TERM
	if sol.Mode != ModeTERM {
		t.Fatalf("mode = %s", sol.Mode)
	}

	// fly past it: becomes FROM, no sequencing
	s = fly(e, s, 120, int(sol.DISNM/120*3600)+120, nil)
	sol = e.Update(s)
	if sol.ToFrom != "FROM" || sol.ToIdent != "YSCN" {
		t.Fatalf("after passing: %+v", sol)
	}
}

func TestCDIDeflection(t *testing.T) {
	db := navdb.Demo()
	e := New()
	from, to := wpt(db, "YSBK"), wpt(db, "YSCB")
	e.ActivatePlan(&FlightPlan{Waypoints: []*navdb.Waypoint{from, to}})
	mid := geo.Destination(from.Pos, geo.Bearing(from.Pos, to.Pos), 60)
	right := geo.Destination(mid, geo.Bearing(mid, to.Pos)+90, 1.0) // 1 NM right of course
	sol := e.Update(State{Valid: true, Pos: right, GSKt: 120, MagVar: 12.8})
	if sol.Mode != ModeENR {
		t.Fatalf("mode = %s", sol.Mode)
	}
	if math.Abs(sol.XTKNM-1.0) > 0.02 {
		t.Fatalf("xtk = %.3f", sol.XTKNM)
	}
	// right of course -> needle left (fly left), half scale at 2.0 NM
	if math.Abs(sol.CDI+0.5) > 0.02 {
		t.Fatalf("cdi = %.3f", sol.CDI)
	}
	e.CDIScale = CDI0_3
	sol = e.Update(State{Valid: true, Pos: right, GSKt: 120, MagVar: 12.8})
	if sol.CDIScaleNM != 0.3 || sol.CDI != -1 {
		t.Fatalf("manual scale: %.2f %.2f", sol.CDIScaleNM, sol.CDI)
	}
}

func TestPlanSequencing(t *testing.T) {
	db := navdb.Demo()
	e := New()
	plan := &FlightPlan{Waypoints: []*navdb.Waypoint{wpt(db, "YSBK"), wpt(db, "TWRN"), wpt(db, "YWOL"), wpt(db, "YSCB")}}
	e.ActivatePlan(plan)
	s := State{Valid: true, Pos: plan.Waypoints[0].Pos, GSKt: 150, TrackTrue: 180, MagVar: 12.8, Time: time.Unix(0, 0).UTC()}
	seen := map[string]bool{}
	alerts := 0
	maxXTK := 0.0
	s = fly(e, s, 150, 3*3600, func(sol Solution) {
		seen[sol.ToIdent] = true
		if sol.Alert != "" {
			alerts++
		}
		if sol.ToIdent == "YSCB" && sol.DISNM < 30 {
			maxXTK = math.Max(maxXTK, math.Abs(sol.XTKNM))
		}
	})
	for _, id := range []string{"TWRN", "YWOL", "YSCB"} {
		if !seen[id] {
			t.Errorf("never navigated to %s", id)
		}
	}
	if alerts == 0 {
		t.Error("no waypoint alerts")
	}
	if maxXTK > 0.5 {
		t.Errorf("tracking error near destination %.2f NM", maxXTK)
	}
	sol := e.Update(s)
	if sol.ToIdent != "YSCB" || sol.ToFrom != "FROM" {
		t.Fatalf("end: %+v", sol)
	}
}

func TestDestDistanceAndTERM(t *testing.T) {
	db := navdb.Demo()
	e := New()
	plan := &FlightPlan{Waypoints: []*navdb.Waypoint{wpt(db, "YSBK"), wpt(db, "YWOL"), wpt(db, "YSCB")}}
	e.ActivatePlan(plan)
	s := State{Valid: true, Pos: plan.Waypoints[0].Pos, GSKt: 120, MagVar: 12.8}
	sol := e.Update(s)
	want := plan.LegDistance(1) + plan.LegDistance(2)
	if math.Abs(sol.DestDISNM-want) > 0.1 {
		t.Fatalf("dest dist %.1f want %.1f", sol.DestDISNM, want)
	}
	if sol.Mode != ModeTERM {
		t.Fatalf("at departure airport mode = %s, want TERM", sol.Mode)
	}
}

func TestOBSAndSuspend(t *testing.T) {
	db := navdb.Demo()
	e := New()
	plan := &FlightPlan{Waypoints: []*navdb.Waypoint{wpt(db, "YSBK"), wpt(db, "TWRN"), wpt(db, "YWOL")}}
	e.ActivatePlan(plan)
	s := State{Valid: true, Pos: plan.Waypoints[0].Pos, GSKt: 120, TrackTrue: 180, MagVar: 12.8}
	e.Update(s)
	e.PressOBS()
	e.SetOBSCourse(90)
	sol := e.Update(s)
	if sol.OBSAnnun != "OBS" || sol.DTKMag != 90 {
		t.Fatalf("obs: %+v", sol)
	}
	// stand directly east of TWRN: course 090 through TWRN -> FROM
	east := geo.Destination(wpt(db, "TWRN").Pos, 90+12.8, 5)
	s.Pos = east
	sol = e.Update(s)
	if sol.ToFrom != "FROM" || math.Abs(sol.XTKNM) > 0.05 {
		t.Fatalf("obs from: %s xtk %.2f", sol.ToFrom, sol.XTKNM)
	}
	if sol.ToIdent != "TWRN" {
		t.Fatalf("OBS must not sequence, to=%s", sol.ToIdent)
	}
	e.PressOBS()
	if ok, _ := e.OBS(); ok {
		t.Fatal("OBS still on")
	}
}

func TestDirectToPlanWaypointContinuesPlan(t *testing.T) {
	db := navdb.Demo()
	e := New()
	plan := &FlightPlan{Waypoints: []*navdb.Waypoint{wpt(db, "YSBK"), wpt(db, "TWRN"), wpt(db, "YWOL"), wpt(db, "YSCB")}}
	e.ActivatePlan(plan)
	s := State{Valid: true, Pos: wpt(db, "YSSY").Pos, GSKt: 150, TrackTrue: 200, MagVar: 12.8}
	e.Update(s)
	e.DirectTo(plan.Waypoints[2])
	if e.ActiveIndex() != 2 {
		t.Fatalf("active idx %d", e.ActiveIndex())
	}
	seen := map[string]bool{}
	fly(e, s, 150, 2*3600, func(sol Solution) { seen[sol.ToIdent] = true })
	if !seen["YSCB"] {
		t.Fatal("did not continue plan after direct-to")
	}
}
