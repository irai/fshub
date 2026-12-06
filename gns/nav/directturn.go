package nav

import (
	"math"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// The turn onto a direct-to course.
//
// A direct-to course drawn from the present position assumes the aircraft
// can point at the waypoint at once. It cannot: it turns on a radius, and
// when the turn is done it is beside the course it was given. After a
// course reversal that is two turn radii: 1.2 NM at 120 kt, as two live
// flights measured (docs/checks/2026-11-26-msfs-r7.md, 2026-11-27-xplane.md).
// The pilot then has to intercept a course that was never flyable, or press
// Direct-To again.
//
// So when Direct-To is pressed with the aircraft tracking away from the
// waypoint, the course starts where the turn can end: the turn is an arc
// from the present position along the present track, at the hold's radius
// (standard rate or 25° of bank), and the course is the tangent from that
// arc to the waypoint. Roll steering follows the arc and then the course,
// so a coupled aircraft rolls out on the course with no cross-track. The
// CDI and the desired track show the course itself throughout, as they
// show the inbound course of a hold while roll steering flies the racetrack
// (hold.go).
//
// This is fshub's own: the 500W guide describes Direct-To as a course from
// the present position and says nothing of the turn, and the trainer has
// not been watched for it.

// directTurnMinDeg is the smallest change of track that gets an arc. Below
// it the aircraft ends within a few hundredths of a mile of a course from
// the present position.
const directTurnMinDeg = 15.0

// directTurnMaxSecs bounds the arc: a turn not finished by then was not
// flown (the pilot did something else), and guidance goes back to the
// course.
const directTurnMaxSecs = 240.0

// directTurn is the arc from the aircraft's track at Direct-To onto the
// course to the waypoint.
type directTurn struct {
	wp     *navdb.Waypoint
	centre geo.LatLon
	r      float64    // NM
	left   bool       // a left turn (anticlockwise)
	end    geo.LatLon // where the arc meets the course
	crs    float64    // the course at end, true
	sweep  float64    // degrees of turn
	since  time.Time
}

// newDirectTurn builds the arc for a direct-to w from state s, or nil when
// no arc is needed or none fits: the aircraft is slow or already tracking
// near the waypoint, or the waypoint is inside the turn.
func newDirectTurn(s State, w *navdb.Waypoint) *directTurn {
	if !s.Valid || s.GSKt < 30 {
		return nil
	}
	off := geo.Norm180(geo.Bearing(s.Pos, w.Pos) - s.TrackTrue)
	if math.Abs(off) < directTurnMinDeg {
		return nil
	}
	t := &directTurn{wp: w, r: holdRadius(s.GSKt), left: off < 0, since: s.Time}
	side := 90.0
	if t.left {
		side = -90
	}
	t.centre = geo.Destination(s.Pos, s.TrackTrue+side, t.r)
	d := geo.Distance(t.centre, w.Pos)
	if d < t.r*1.05 {
		return nil // the waypoint is inside the turn: no tangent to it
	}
	// the tangent point, as a bearing from the centre: a right turn goes
	// clockwise round it, so the tangent that leaves towards the waypoint
	// is the one behind the centre-to-waypoint line
	theta := geo.Bearing(t.centre, w.Pos)
	alpha := geo.Deg(math.Acos(t.r / d))
	phi := theta - alpha
	if t.left {
		phi = theta + alpha
	}
	t.end = geo.Destination(t.centre, phi, t.r)
	t.crs = geo.Bearing(t.end, w.Pos)
	t.sweep = geo.Norm360(t.crs - s.TrackTrue)
	if t.left {
		t.sweep = geo.Norm360(s.TrackTrue - t.crs)
	}
	if t.sweep < directTurnMinDeg || t.sweep > 300 {
		return nil
	}
	return t
}

// steer returns roll steering on the arc at p: the cross-track from it
// (positive right of the path) and the arc's course there, true.
func (t *directTurn) steer(p geo.LatLon) (xtk, course float64) {
	d := geo.Distance(t.centre, p)
	phi := geo.Bearing(t.centre, p)
	if t.left {
		return d - t.r, geo.Norm360(phi - 90)
	}
	return t.r - d, geo.Norm360(phi + 90)
}

// done reports whether the turn is over: the aircraft has passed the point
// where the arc meets the course and is tracking along it, or it has left
// the arc or run out of time, and guidance goes to the course itself.
func (t *directTurn) done(s State) bool {
	if s.Time.Sub(t.since).Seconds() > directTurnMaxSecs {
		return true
	}
	if math.Abs(geo.Distance(t.centre, s.Pos)-t.r) > t.r+0.5 {
		return true
	}
	return geo.AlongTrack(t.end, t.wp.Pos, s.Pos) >= 0 && math.Abs(geo.Norm180(s.TrackTrue-t.crs)) < 45
}

// points samples the arc from p (the aircraft) to its end, for the maps.
func (t *directTurn) points(p geo.LatLon, n int) []geo.LatLon {
	from, to := geo.Bearing(t.centre, p), geo.Bearing(t.centre, t.end)
	span := geo.Norm360(to - from)
	if t.left {
		span = -geo.Norm360(from - to)
	}
	if math.Abs(span) > 300 {
		return nil // past the end
	}
	pts := make([]geo.LatLon, 0, n+1)
	for i := 0; i <= n; i++ {
		pts = append(pts, geo.Destination(t.centre, from+span*float64(i)/float64(n), t.r))
	}
	return pts
}

// steerDirectTurn puts roll steering on the direct-to's arc while it is
// being flown. The CDI and desired track stay on the course.
func (e *Engine) steerDirectTurn(s State, sol *Solution) {
	t := e.dturn
	if t == nil {
		return
	}
	if e.direct != t.wp || e.obs || t.done(s) {
		e.dturn = nil
		return
	}
	sol.SteerXTKNM, sol.steerTrue = t.steer(s.Pos)
	sol.steerXTK = true
	sol.SteerRate, sol.SteerRateOK = 0, false
}
