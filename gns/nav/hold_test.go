package nav

import (
	"math"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// holdPlan is START -> FIX with a manual hold (HM) at FIX: inbound 360°
// true, turns as given, one-minute legs.
func holdPlan(turn byte) (*Engine, *navdb.Waypoint) {
	fix := &navdb.Waypoint{Ident: "HOLDX", Kind: navdb.Intersection, Pos: geo.LatLon{Lat: -34, Lon: 151}, MagVar: math.NaN()}
	start := &navdb.Waypoint{Ident: "START", Kind: navdb.Intersection, Pos: geo.Destination(fix.Pos, 180, 12), MagVar: math.NaN()}
	fp := &FlightPlan{Waypoints: []*navdb.Waypoint{start, fix}}
	fp.legs = map[*navdb.Waypoint]*PlanLeg{fix: {
		Type: "HM", Src: navdb.Leg{Type: "HM", Fix: fix, Turn: turn},
		Course: 0, HasCourse: true, Turn: turn,
	}}
	e := New()
	e.ActivatePlan(fp)
	return e, fix
}

func TestHoldRacetrackSteeringAndTimer(t *testing.T) {
	for _, turn := range []byte{'R', 'L'} {
		e, fix := holdPlan(turn)
		m := newSim(t, e, geo.Destination(fix.Pos, 180, 6), 0, 120)
		m.s.AltFt = 5000
		var maxXTK, maxOut, maxTimer float64
		resets, holding := 0, false
		prevTimer := time.Duration(0)
		for i := 0; i < 12*60; i++ {
			sol := m.step()
			if !sol.Holding {
				continue
			}
			if !holding {
				holding = true
				continue
			}
			if i > 5*60 { // after the entry lap
				maxXTK = math.Max(maxXTK, math.Abs(sol.SteerXTKNM))
			}
			// distance south of the fix along the inbound course
			x := geo.AlongTrack(geo.Destination(fix.Pos, 180, 10), fix.Pos, m.s.Pos) - 10
			maxOut = math.Max(maxOut, -x)
			if sol.HoldTimer < prevTimer {
				resets++
			}
			prevTimer = sol.HoldTimer
			maxTimer = math.Max(maxTimer, sol.HoldTimer.Seconds())
			// CDI stays on the inbound course: XTK is the lateral offset from it
			if math.Abs(geo.Norm180(m.s.TrackTrue)) < 10 && x < -0.3 {
				if xi := geo.CrossTrack(geo.Destination(fix.Pos, 180, 10), fix.Pos, m.s.Pos); math.Abs(sol.XTKNM-xi) > 0.05 {
					t.Fatalf("turn %c: inbound XTK %.2f, offset from inbound course %.2f", turn, sol.XTKNM, xi)
				}
			}
		}
		if !holding {
			t.Fatalf("turn %c: never entered the hold", turn)
		}
		t.Logf("turn %c: max steer xtk %.3f NM, outbound %.2f NM, %d timer resets, max timer %.0f s", turn, maxXTK, maxOut, resets, maxTimer)
		if maxXTK > 0.35 {
			t.Errorf("turn %c: steering error %.2f NM on the racetrack", turn, maxXTK)
		}
		// one-minute legs at 120 kt = 2 NM, plus the turn
		if maxOut < 1.5 || maxOut > 3.5 {
			t.Errorf("turn %c: went %.1f NM outbound, want about 2", turn, maxOut)
		}
		// timer resets twice a lap (abeam outbound, turning inbound); a lap
		// is about 4 minutes at standard rate with 1-minute legs
		if resets < 4 {
			t.Errorf("turn %c: timer reset %d times in the hold", turn, resets)
		}
		if maxTimer > 150 {
			t.Errorf("turn %c: timer reached %.0f s without a reset", turn, maxTimer)
		}
	}
}

// TestCDIScaleRamp: the automatic scale ramps between 2.0 and 1.0 NM over
// the mile from 31 to 30 NM of the destination airport.
func TestCDIScaleRamp(t *testing.T) {
	db := navdb.Demo()
	e := New()
	dst := db.Find("YSCB", geo.LatLon{})[0]
	for _, c := range []struct{ d, want float64 }{{40, 2}, {31, 2}, {30.5, 1.5}, {30, 1}, {10, 1}} {
		e.DirectTo(dst)
		p := geo.Destination(dst.Pos, 45, c.d)
		e.directOrigin = geo.Destination(dst.Pos, 45, 60)
		sol := e.Update(State{Valid: true, Pos: p, GSKt: 120, TrackTrue: 225, MagVar: 12})
		if math.Abs(sol.CDIScaleNM-c.want) > 0.01 {
			t.Errorf("%.1f NM from destination: scale %.2f, want %.2f", c.d, sol.CDIScaleNM, c.want)
		}
	}
}

func TestHoldGeometry(t *testing.T) {
	l := &PlanLeg{Type: "HM", Src: navdb.Leg{Fix: &navdb.Waypoint{Pos: geo.LatLon{Lat: 0, Lon: 0}}, DistNM: 4}, Course: 90, HasCourse: true, Turn: 'R'}
	h := newHold(l, 120, 5000)
	if h.legNM != 4 {
		t.Fatalf("leg %v", h.legNM)
	}
	// inbound 090 true, right turns: the outbound leg is south of the fix line
	out := geo.Destination(geo.Destination(h.fix, 270, 2), 180, 2*h.r)
	xtk, crs := h.steer(out)
	if math.Abs(xtk) > 0.02 || math.Abs(geo.Norm180(crs-270)) > 1 {
		t.Fatalf("on the outbound leg: xtk %.3f crs %.0f", xtk, crs)
	}
	// just past the fix the path turns right (course increasing)
	_, c1 := h.steer(geo.Destination(h.fix, 90, 0.2))
	if geo.Norm180(c1-90) <= 0 {
		t.Fatalf("turn after the fix should be right of 090, got %.0f", c1)
	}
	// 25° bank limit above 170 kt or so: radius grows faster than standard rate
	if holdRadius(250) <= 250/(60*math.Pi) {
		t.Fatal("hold radius should use 25° bank at high speed")
	}
}
