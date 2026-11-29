package nav

import (
	"math"
	"testing"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// reversalRun flies a direct-to a waypoint 15 NM away that is off degrees
// from the aircraft's track (180 is dead astern), coupled to the engine's
// steering at standard rate. It returns the largest cross-track from the
// direct-to course once the aircraft is tracking within 5° of it, and how
// close it passed to the waypoint.
func reversalRun(t *testing.T, off, gs float64, arc bool) (maxXTK, passed float64) {
	t.Helper()
	start := geo.LatLon{Lat: -33.9, Lon: 150.9}
	const track = 40.0
	w := &navdb.Waypoint{Ident: "REVRS", Kind: navdb.Intersection, Pos: geo.Destination(start, track+off, 15)}
	e := New()
	m := newSim(t, e, start, track, gs)
	// the engine needs a fix before Direct-To, as the unit has
	e.Update(m.s)
	e.DirectTo(w)
	if !arc {
		e.dturn, e.directOrigin = nil, m.s.Pos // the course from the present position
	}
	passed = math.Inf(1)
	for i := 0; i < 900; i++ {
		sol := m.step()
		d := geo.Distance(m.s.Pos, w.Pos)
		if d < passed {
			passed = d
		}
		if passed < 2 && d > passed+0.5 {
			break // gone by
		}
		if math.Abs(geo.Norm180(sol.TRKMag-sol.DTKMag)) < 5 && math.Abs(sol.XTKNM) > maxXTK {
			maxXTK = math.Abs(sol.XTKNM)
		}
	}
	return maxXTK, passed
}

// TestDirectToCourseReversal: Direct-To pressed while tracking away from
// the waypoint. The course starts where the turn can end, and roll steering
// flies the turn, so the aircraft rolls out on the course. With the course
// drawn from the present position it rolled out two turn radii beside it:
// 1.2 NM at 120 kt, as the live MSFS and X-Plane flights showed.
func TestDirectToCourseReversal(t *testing.T) {
	for _, off := range []float64{180, 135, -135, 90, -90, 45} {
		for _, gs := range []float64{90, 120, 180} {
			xtk, passed := reversalRun(t, off, gs, true)
			if xtk > 0.05 || passed > 0.05 {
				t.Errorf("%v° off at %v kt: rolled out %.2f NM off the course, passed %.2f NM from the waypoint", off, gs, xtk, passed)
			}
		}
	}
	// what it was: the reversal at 120 kt leaves the aircraft beside the
	// course, by about the 1.2 NM the live flights measured
	if xtk, _ := reversalRun(t, 180, 120, false); xtk < 0.9 {
		t.Errorf("a course from the present position: %.2f NM off after the reversal; the test expects the old fault to show (about 1.2 NM)", xtk)
	}
}

// TestDirectTurnGeometry: the arc leaves along the present track, meets the
// course at a tangent, and turns the short way. No arc for a small change
// of track, a slow aircraft, or a waypoint inside the turn.
func TestDirectTurnGeometry(t *testing.T) {
	pos := geo.LatLon{Lat: -33.9, Lon: 150.9}
	s := State{Valid: true, Pos: pos, TrackTrue: 40, GSKt: 120}
	wp := func(off, dist float64) *navdb.Waypoint {
		return &navdb.Waypoint{Ident: "X", Pos: geo.Destination(pos, s.TrackTrue+off, dist)}
	}
	for _, c := range []struct {
		off  float64
		left bool
	}{{120, false}, {-120, true}, {179, false}, {60, false}, {-60, true}} {
		d := newDirectTurn(s, wp(c.off, 15))
		if d == nil {
			t.Fatalf("%v° off: no arc", c.off)
		}
		if d.left != c.left {
			t.Errorf("%v° off: left %v, want %v", c.off, d.left, c.left)
		}
		// at the aircraft the arc's course is the aircraft's track
		if xtk, crs := d.steer(pos); math.Abs(xtk) > 0.001 || math.Abs(geo.Norm180(crs-s.TrackTrue)) > 0.1 {
			t.Errorf("%v° off: at the aircraft the arc is %.3f NM away on course %.1f°, want on it on %.1f°", c.off, xtk, crs, s.TrackTrue)
		}
		// at its end the arc's course is the course to the waypoint
		if xtk, crs := d.steer(d.end); math.Abs(xtk) > 0.001 || math.Abs(geo.Norm180(crs-d.crs)) > 0.1 {
			t.Errorf("%v° off: at its end the arc is on course %.1f°, the leg on %.1f°", c.off, crs, d.crs)
		}
		if math.Abs(d.sweep-math.Abs(c.off)) > 15 {
			t.Errorf("%v° off: a turn of %.0f°", c.off, d.sweep)
		}
	}
	if newDirectTurn(s, wp(10, 15)) != nil {
		t.Error("an arc for a 10° change of track")
	}
	if newDirectTurn(s, wp(90, 0.3)) != nil {
		t.Error("an arc to a waypoint inside the turn")
	}
	slow := s
	slow.GSKt = 10
	if newDirectTurn(slow, wp(180, 15)) != nil {
		t.Error("an arc at taxi speed")
	}
}

// TestDirectTurnKeepsTheCDIOnTheCourse: during the turn the CDI and desired
// track show the course to the waypoint, not the arc; roll steering alone
// follows the arc. A selected course (the CRS field) has no arc.
func TestDirectTurnKeepsTheCDIOnTheCourse(t *testing.T) {
	start := geo.LatLon{Lat: -33.9, Lon: 150.9}
	w := &navdb.Waypoint{Ident: "REVRS", Pos: geo.Destination(start, 220, 15)}
	e := New()
	m := newSim(t, e, start, 40, 120)
	e.Update(m.s)
	e.DirectTo(w)
	sol := m.step()
	crs := geo.Bearing(e.DirectOrigin(), w.Pos)
	if got := geo.Norm360(sol.DTKMag + m.s.MagVar); math.Abs(geo.Norm180(got-crs)) > 1 {
		t.Errorf("DTK %.0f° true in the turn, want the course %.0f°", got, crs)
	}
	if math.Abs(geo.Norm180(sol.SteerMag-sol.DTKMag)) < 90 {
		t.Errorf("roll steering %.0f° at the start of a reversal, DTK %.0f°: it should still be along the aircraft's track", sol.SteerMag, sol.DTKMag)
	}
	if len(e.TurnArcs()) != 1 {
		t.Errorf("%d arcs for the map, want the turn onto the course", len(e.TurnArcs()))
	}
	e.DirectToCourse(w, 250)
	if e.dturn != nil {
		t.Error("an arc onto a course the pilot selected")
	}
}
