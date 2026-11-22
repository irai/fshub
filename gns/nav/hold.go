package nav

import (
	"math"
	"time"

	"github.com/irai/fshub/gns/geo"
)

// Holding patterns and procedure turns.
//
// Quick reference (approaches): "The unit will provide course guidance only
// on the inbound side of the holding pattern, however guidance is provided
// along the entire holding pattern via roll steering-equipped autopilots",
// and likewise the procedure turn "is displayed ... but guidance through the
// turn itself is not provided except via roll steering-equipped autopilots".
// So XTK/CDI stay on the inbound course (procStep) while SteerMag follows the
// whole racetrack or procedure turn here.
//
// "As you fly the holding pattern, a timer appears on the Default NAV Page.
// The timer automatically resets on the outbound side of the hold when you
// are abeam the hold waypoint. The timer again resets as you turn inbound
// (within approximately 30° of the inbound course)."

// holdGeom is a racetrack in a flat frame at the fix: x along the inbound
// course (towards the fix, fix at the origin), y to the right of it.
type holdGeom struct {
	fix     geo.LatLon
	inbound float64 // true
	right   bool    // right-hand pattern
	r       float64 // turn radius, NM
	legNM   float64 // straight leg length, NM
}

// holdRadius is the turn radius for a hold: standard rate or 25° bank,
// whichever needs less bank (the larger radius).
func holdRadius(gsKt float64) float64 {
	std := gsKt / (60 * math.Pi)
	return math.Max(std, turnRadiusNM(gsKt, 25))
}

func newHold(l *PlanLeg, gsKt, altFt float64) *holdGeom {
	if l.Src.Fix == nil || !l.HasCourse {
		return nil
	}
	gs := math.Max(gsKt, 60)
	h := &holdGeom{fix: l.Src.Fix.Pos, inbound: l.Course, right: l.Turn != 'L', r: holdRadius(gs)}
	switch {
	case l.Src.DistNM > 0:
		h.legNM = l.Src.DistNM
	default:
		min := l.Src.HoldMin
		if min <= 0 {
			min = 1
			if altFt > 14000 {
				min = 1.5
			}
		}
		h.legNM = gs * min / 60
	}
	return h
}

// local returns p in the hold frame.
func (h *holdGeom) local(p geo.LatLon) (x, y float64) {
	d := geo.Distance(h.fix, p)
	a := (geo.Bearing(h.fix, p) - h.inbound) * math.Pi / 180
	x, y = d*math.Cos(a), d*math.Sin(a)
	if !h.right {
		y = -y
	}
	return
}

// steer returns the cross-track error from the racetrack (positive = right
// of the path) and the path's course (true) at the closest point.
func (h *holdGeom) steer(p geo.LatLon) (xtk, course float64) {
	x, y := h.local(p)
	r, L := h.r, h.legNM
	type cand struct{ d, xtk, crs float64 }
	var best cand
	best.d = math.Inf(1)
	try := func(c cand) {
		if math.Abs(c.d) < best.d {
			best = cand{math.Abs(c.d), c.xtk, c.crs}
		}
	}
	// inbound leg (-L,0)->(0,0), heading 0 (frame), right of path is +y
	if x >= -L && x <= 0 {
		try(cand{y, y, 0})
	}
	// outbound leg (0,2r)->(-L,2r), heading 180, right of path is -y
	if x >= -L && x <= 0 {
		try(cand{y - 2*r, -(y - 2*r), 180})
	}
	// turn at the fix: centre (0,r), from (0,0) to (0,2r) through x>0
	if x >= 0 {
		dx, dy := x, y-r
		d := math.Hypot(dx, dy)
		// travel is clockwise (right turn in the frame); centre on the right
		try(cand{d - r, r - d, math.Atan2(dy, dx)*180/math.Pi + 90})
	}
	// turn at the far end: centre (-L,r), from (-L,2r) to (-L,0) through x<-L
	if x <= -L {
		dx, dy := x+L, y-r
		d := math.Hypot(dx, dy)
		try(cand{d - r, r - d, math.Atan2(dy, dx)*180/math.Pi + 90})
	}
	if math.IsInf(best.d, 1) {
		// abeam a turn's gap (shouldn't happen): aim at the fix
		return 0, geo.Norm360(geo.Bearing(p, h.fix))
	}
	crs := best.crs
	if !h.right {
		crs = -crs
		best.xtk = -best.xtk
	}
	return best.xtk, geo.Norm360(h.inbound + crs)
}

// holdStep adds racetrack steering and the hold timer once the aircraft has
// crossed the holding fix the first time.
func (e *Engine) holdStep(s State, sol *Solution, l *PlanLeg) {
	h := newHold(l, s.GSKt, s.AltFt)
	if h == nil {
		return
	}
	if !e.holdEntered {
		if sol.ToFrom == "FROM" && geo.Distance(s.Pos, h.fix) < 1.5 {
			e.holdEntered = true
			e.holdTimer = s.Time
			e.holdPhaseOut = true
		}
		return
	}
	sol.SteerXTKNM, sol.steerTrue = h.steer(s.Pos)
	sol.steerXTK = true
	x, _ := h.local(s.Pos)
	inbound := math.Abs(geo.Norm180(s.TrackTrue-h.inbound)) <= 30
	outbound := math.Abs(geo.Norm180(s.TrackTrue-h.inbound-180)) <= 60
	switch {
	case outbound && e.holdPrevX >= 0 && x < 0 && e.holdPhaseOut:
		// abeam the fix on the outbound side
		e.holdTimer = s.Time
		e.holdPhaseOut = false
	case inbound && !e.holdPhaseOut && x < 0:
		// turned inbound (within about 30° of the inbound course)
		e.holdTimer = s.Time
		e.holdPhaseOut = true
	}
	e.holdPrevX = x
	sol.Holding = true
	if !s.Time.IsZero() && !e.holdTimer.IsZero() {
		sol.HoldTimer = s.Time.Sub(e.holdTimer)
	}
}

// piSteer steers a procedure turn leg: the 45° course for about a minute
// from the start of the leg, then a 180° turn away from the outbound leg
// onto the reciprocal, which intercepts the inbound course at 45°.
func (e *Engine) piSteer(s State, sol *Solution, l *PlanLeg) {
	// no path to hold here: steer headings, no cross-track correction
	sol.SteerXTKNM, sol.steerXTK = 0, true
	if !e.legStartTime.IsZero() && s.Time.Sub(e.legStartTime) < time.Minute {
		sol.steerTrue = l.Course
		return
	}
	out := geo.Norm360(l.Inbound + 180)
	dir := 1.0 // the first 45° turn was to the right of the outbound leg
	if geo.Norm180(l.Course-out) < 0 {
		dir = -1
	}
	// turn the other way: aim 179° round so the shorter turn is the right one
	sol.steerTrue = geo.Norm360(l.Course - dir*179)
	if math.Abs(geo.Norm180(s.TrackTrue-(l.Course+180))) < 5 {
		sol.steerTrue = geo.Norm360(l.Course + 180)
	}
}
