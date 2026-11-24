package nav

import (
	"math"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// turnEvents flies YSBK -> YSCN -> YWOL (75° left turn at YSCN) at gs knots
// with a coupled autopilot and returns the distance to YSCN when each turn
// cue first shows, when DTK switches to the next leg, and when the active
// waypoint sequences.
func turnEvents(t *testing.T, gs float64) (alert, now, dtk, seq float64) {
	t.Helper()
	db := navdb.Demo()
	e := New()
	plan := &FlightPlan{Waypoints: []*navdb.Waypoint{wpt(db, "YSBK"), wpt(db, "YSCN"), wpt(db, "YWOL")}}
	e.ActivatePlan(plan)
	yscn := plan.Waypoints[1].Pos
	s := State{Valid: true, Pos: plan.Waypoints[0].Pos, GSKt: gs, TrackTrue: 245, MagVar: 12.8, Time: time.Unix(0, 0).UTC()}
	// a tenth of a second per step, so the distances are not quantised
	for i := 0; i < 20000 && seq == 0; i++ {
		sol := e.Update(s)
		d := geo.Distance(s.Pos, yscn)
		switch {
		case sol.ToIdent == "YWOL":
			seq = d
		case sol.Alert == "Left to 158° in 10 sec" && alert == 0:
			alert = d
		case sol.Alert == "Left to 158° now" && now == 0:
			now = d
		}
		if sol.ToIdent == "YSCN" && math.Round(sol.DTKMag) == 158 && dtk == 0 {
			dtk = d
		}
		corr := math.Max(-30, math.Min(30, -sol.SteerXTKNM*30))
		want := geo.Norm360(sol.SteerMag + s.MagVar + corr)
		turn := math.Max(-0.3, math.Min(0.3, geo.Norm180(want-s.TrackTrue)))
		s.TrackTrue = geo.Norm360(s.TrackTrue + turn)
		s.Pos = geo.Destination(s.Pos, s.TrackTrue, s.GSKt/36000)
		s.Time = s.Time.Add(100 * time.Millisecond)
	}
	return
}

// TestBigTurnLead: a 158° right turn at 150 kt (020° inbound, 178° outbound,
// as at SY on the trainer's YSSY ILS 34L) starts one minute (2.5 NM) out and
// sequences on the bisector of the tightened arc, 2.08 NM from the fix.
func TestBigTurnLead(t *testing.T) {
	fix := &navdb.Waypoint{Ident: "FIX", Pos: geo.LatLon{Lat: -34, Lon: 151}}
	in := &navdb.Waypoint{Ident: "IN", Pos: geo.Destination(fix.Pos, 200, 20)}
	out := &navdb.Waypoint{Ident: "OUT", Pos: geo.Destination(fix.Pos, 178, 14)}
	e := New()
	e.ActivatePlan(&FlightPlan{Waypoints: []*navdb.Waypoint{in, fix, out}})
	s := State{Valid: true, Pos: in.Pos, GSKt: 150, TrackTrue: 20, Time: time.Unix(0, 0).UTC()}
	var dtk, seq, now float64
	nowAfterDTK := false
	for i := 0; i < 20000 && seq == 0; i++ {
		sol := e.Update(s)
		d := geo.Distance(s.Pos, fix.Pos)
		if sol.Alert == "Right to 178° now" {
			if now == 0 {
				now = d
			}
			if dtk != 0 {
				nowAfterDTK = true
			}
		}
		if sol.ToIdent == "OUT" {
			seq = d
		} else if math.Round(sol.DTKMag) == 178 && dtk == 0 {
			dtk = d
		}
		corr := math.Max(-30, math.Min(30, -sol.SteerXTKNM*30))
		want := geo.Norm360(sol.SteerMag + s.MagVar + corr)
		turn := math.Max(-0.6, math.Min(0.6, geo.Norm180(want-s.TrackTrue)))
		s.TrackTrue = geo.Norm360(s.TrackTrue + turn)
		s.Pos = geo.Destination(s.Pos, s.TrackTrue, s.GSKt/36000)
		s.Time = s.Time.Add(100 * time.Millisecond)
	}
	if math.Abs(dtk-2.5) > 0.05 {
		t.Errorf("DTK switched %.2f NM out, trainer 2.49-2.54", dtk)
	}
	if math.Abs(seq-2.08) > 0.1 {
		t.Errorf("sequenced %.2f NM from the fix, trainer 2.08", seq)
	}
	// "now" leads this 34° arc by 7-8 s: first shown between 2.83 and 2.79 NM
	if now < 2.77 || now > 2.85 {
		t.Errorf("\"now\" first at %.2f NM, trainer 2.79-2.83", now)
	}
	if nowAfterDTK {
		t.Error("\"now\" still shown after the arc started; the trainer cleared it")
	}
}

// TestTurnTiming150 compares the turn cues at 150 kt with the trainer
// (gns/checks/2026-11-24-turns-and-distances.md): "in 10 sec" at 1.52 NM,
// "now" between 1.11 and 1.07 NM, DTK 158° between 0.95 and 0.91 NM,
// sequenced at 0.33 NM (on the bisector).
func TestTurnTiming150(t *testing.T) {
	alert, now, dtk, seq := turnEvents(t, 150)
	t.Logf("alert %.2f now %.2f dtk %.2f seq %.2f", alert, now, dtk, seq)
	within := func(name string, got, want, tol float64) {
		t.Helper()
		if math.Abs(got-want) > tol {
			t.Errorf("%s at %.2f NM, trainer %.2f NM (tolerance %.2f)", name, got, want, tol)
		}
	}
	// the trainer showed a new value once a second (0.04 NM at 150 kt)
	within("\"in 10 sec\"", alert, 1.54, 0.05)
	within("\"now\"", now, 1.09, 0.05)
	within("DTK switch", dtk, 0.93, 0.05)
	within("sequencing", seq, 0.33, 0.05)
}
