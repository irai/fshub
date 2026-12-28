package nav

import (
	"math"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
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
	// x along the inbound course, y to its right
	y, x = geo.Offset(h.fix, p, h.inbound)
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
		try(cand{d - r, r - d, geo.Deg(math.Atan2(dy, dx)) + 90})
	}
	// turn at the far end: centre (-L,r), from (-L,2r) to (-L,0) through x<-L
	if x <= -L {
		dx, dy := x+L, y-r
		d := math.Hypot(dx, dy)
		try(cand{d - r, r - d, geo.Deg(math.Atan2(dy, dx)) + 90})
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

// position is the inverse of local.
func (h *holdGeom) position(x, y float64) geo.LatLon {
	if !h.right {
		y = -y
	}
	return geo.FromOffset(h.fix, y, x, h.inbound)
}

// holdPt is a point of a hold's path in the hold frame, with the path's
// course there relative to the inbound course.
type holdPt struct{ x, y, crs float64 }

// holdStepNM is how far apart the points of an entry path are.
const holdStepNM = 0.02

// teardropDeg is the angle between the inbound course and the tangent from
// the fix to the turn at the far end: a teardrop entry flies out along it and
// a parallel entry comes back along it. The trainer flew 205° out of a right
// hold with a 060° inbound course and one-minute legs, 35° off the outbound
// course, as a standard rate turn gives.
func (h *holdGeom) teardropDeg() float64 { return 2 * geo.Deg(math.Atan2(h.r, h.legNM)) }

// tangent is where that tangent meets the turn.
func (h *holdGeom) tangent() (x, y float64) {
	s, c := math.Sincos(geo.Rad(h.teardropDeg()))
	return -h.legNM * c, h.legNM * s
}

// line and arc append points to a path. An arc goes round (cx, cy) from the
// course crs through change degrees, positive to the right.
func holdLine(pts []holdPt, x0, y0, x1, y1 float64) []holdPt {
	crs := geo.Deg(math.Atan2(y1-y0, x1-x0))
	n := max(1, int(math.Hypot(x1-x0, y1-y0)/holdStepNM))
	for i := 0; i <= n; i++ {
		f := float64(i) / float64(n)
		pts = append(pts, holdPt{x0 + (x1-x0)*f, y0 + (y1-y0)*f, crs})
	}
	return pts
}

func holdArc(pts []holdPt, cx, cy, r, crs, change float64) []holdPt {
	n := max(1, int(r*geo.Rad(math.Abs(change))/holdStepNM))
	side := math.Copysign(1, change)
	for i := 0; i <= n; i++ {
		c := crs + change*float64(i)/float64(n)
		s, co := math.Sincos(geo.Rad(c))
		// the centre is on the side of the turn: r to the right (-sin, cos)
		pts = append(pts, holdPt{cx + side*r*s, cy - side*r*co, c})
	}
	return pts
}

// entry is the path of a teardrop or parallel entry, from the fix until it is
// back at the fix; nil for a direct entry, which is the pattern itself.
//
//   - teardrop: out along the tangent to the far turn, round it and in;
//   - parallel: out along the inbound leg, round the far turn the other way,
//     and back to the fix along the tangent.
func (h *holdGeom) entry(kind string) []holdPt {
	r, L, a := h.r, h.legNM, h.teardropDeg()
	tx, ty := h.tangent()
	switch kind {
	case "teardrop":
		pts := holdLine(nil, 0, 0, tx, ty)
		pts = holdArc(pts, -L, r, r, 180-a, 180+a)
		return holdLine(pts, -L, 0, 0, 0)
	case "parallel":
		pts := holdLine(nil, 0, 0, -L, 0)
		pts = holdArc(pts, -L, r, r, 180, -180-a)
		return holdLine(pts, tx, ty, 0, 0)
	}
	return nil
}

// lap is once round the pattern from the fix.
func (h *holdGeom) lap() []holdPt {
	pts := holdArc(nil, 0, h.r, h.r, 0, 180)
	pts = holdLine(pts, 0, 2*h.r, -h.legNM, 2*h.r)
	pts = holdArc(pts, -h.legNM, h.r, h.r, 180, 180)
	return holdLine(pts, -h.legNM, 0, 0, 0)
}

// positions puts a path on the earth, a point every 0.1 NM or so.
func (h *holdGeom) positions(pts []holdPt) []geo.LatLon {
	var out []geo.LatLon
	for i, p := range pts {
		if i%5 == 0 || i == len(pts)-1 {
			out = append(out, h.position(p.x, p.y))
		}
	}
	return out
}

// HoldLap returns the racetrack of hold leg l, from the fix round to the fix,
// as flown at gsKt and altFt, for the maps; nil when l is not a hold.
func HoldLap(l *PlanLeg, gsKt, altFt float64) []geo.LatLon {
	if l == nil || !l.IsHold() {
		return nil
	}
	h := newHold(l, gsKt, altFt)
	if h == nil {
		return nil
	}
	return h.positions(h.lap())
}

// HoldLapNM is the length of once round hold leg l.
func HoldLapNM(l *PlanLeg, gsKt, altFt float64) float64 {
	if l == nil || !l.IsHold() {
		return 0
	}
	h := newHold(l, gsKt, altFt)
	if h == nil {
		return 0
	}
	return 2*h.legNM + 2*math.Pi*h.r
}

// HoldEntryPath returns the entry path into the hold at plan waypoint i when
// the entry is a teardrop or parallel one: the entry being flown when i is
// the active leg, else the one the plan's course into the fix gives. It is
// nil for a direct entry, and once the hold is established (PG 8.8: "removed
// once the hold is active").
func (e *Engine) HoldEntryPath(i int) []geo.LatLon {
	if e.plan == nil || i < 1 || i >= len(e.plan.Waypoints) {
		return nil
	}
	l := e.plan.Leg(e.plan.Waypoints[i])
	if l == nil || !l.IsHold() {
		return nil
	}
	h := newHold(l, e.last.GSKt, e.last.AltFt)
	if h == nil {
		return nil
	}
	if e.planNav && e.direct == nil && i == e.activeIdx {
		if e.holdEntry == "" {
			return nil
		}
		return h.positions(h.entry(e.holdEntry))
	}
	return h.positions(h.entry(HoldEntry(e.arrival(i), l.Course, l.Turn)))
}

// arrival is the course (true) on which the plan arrives at the fix of the
// hold at plan waypoint i.
func (e *Engine) arrival(i int) float64 {
	fix := e.plan.Waypoints[i].Pos
	if e.direct != nil && geo.Distance(e.direct.Pos, fix) < 0.1 && geo.Distance(e.directOrigin, fix) > 0.1 {
		return geo.Norm360(geo.Bearing(fix, e.directOrigin) + 180)
	}
	for j := i - 1; j >= 0; j-- {
		if p := e.plan.Waypoints[j].Pos; geo.Distance(p, fix) > 0.1 {
			return geo.Norm360(geo.Bearing(fix, p) + 180)
		}
	}
	return e.last.TrackTrue
}

// entryTurn is the turn at the fix onto a teardrop or parallel entry,
// anticipated like any other turn: the trainer gave "Left to 205° in 10 SEC"
// after "Hold teardrop" and sequenced to the hold at the bisector. Nil for a
// direct entry, whose turn starts at the fix.
func (e *Engine) entryTurn(i int, inFrom geo.LatLon, l *PlanLeg, gs float64) *turnGeom {
	h := newHold(l, gs, e.last.AltFt)
	if h == nil || !e.HoldCues {
		return nil
	}
	w := e.plan.Waypoints[i]
	x, y := -h.legNM, 0.0
	switch HoldEntry(geo.Norm360(geo.Bearing(w.Pos, inFrom)+180), l.Course, l.Turn) {
	case "teardrop":
		x, y = h.tangent()
	case "parallel":
	default:
		return nil
	}
	return newTurn(inFrom, w, w.Pos, &navdb.Waypoint{Pos: h.position(x, y)}, gs)
}

// steerEntry steers along the entry path, always forwards: the path comes
// back close to itself at the fix. It reports false when the entry is over.
func (e *Engine) steerEntry(s State, sol *Solution, h *holdGeom) bool {
	pts := h.entry(e.holdEntry)
	if len(pts) == 0 {
		return false
	}
	x, y := h.local(s.Pos)
	best, bestD := e.holdProg, math.Inf(1)
	for i := e.holdProg; i < len(pts) && i <= e.holdProg+int(1/holdStepNM); i++ {
		if d := math.Hypot(pts[i].x-x, pts[i].y-y); d < bestD {
			best, bestD = i, d
		}
	}
	e.holdProg = best
	if best >= len(pts)-2 {
		return false
	}
	p := pts[best]
	sn, cs := math.Sincos(geo.Rad(p.crs))
	xtk, crs := (y-p.y)*cs-(x-p.x)*sn, p.crs
	if !h.right {
		xtk, crs = -xtk, -crs
	}
	sol.SteerXTKNM, sol.steerTrue = xtk, geo.Norm360(h.inbound+crs)
	// how far to where the path begins to turn
	d := 0.0
	for i := best; i+1 < len(pts); i++ {
		if turned := geo.Norm180(pts[i+1].crs - p.crs); math.Abs(turned) > 0.01 {
			e.holdCue(s, sol, h, d, h.inbound, turned > 0)
			return true
		}
		d += holdStepNM
	}
	if e.holdEntry == "teardrop" {
		return false // on the inbound leg: the hold is established (trainer)
	}
	if e.susp {
		e.holdCue(s, sol, h, d, h.inbound+180, true)
	}
	return true
}

// InHold reports whether a holding leg is the active leg.
func (e *Engine) InHold() bool {
	return e.ActiveHold() != nil
}

// ExitHold leaves the active hold when the aircraft next crosses the fix:
// sequencing is no longer suspended (trainer, Hold Options).
func (e *Engine) ExitHold() {
	if e.InHold() {
		e.susp = false
		if o := e.offHold(); o != nil {
			o.susp = false
		}
	}
}

// leaving reports whether the aircraft is leaving the hold h for the next
// leg: it is on the inbound leg, or in the turn it began from there.
func (e *Engine) leaving(s State, h *holdGeom) bool {
	if !e.HoldCues || e.susp || !e.holdEntered || e.holdEntry != "" || e.activeIdx+1 >= len(e.plan.Waypoints) {
		e.holdLeaving = false
		return false
	}
	x, y := h.local(s.Pos)
	if x > -h.legNM && x < 0 && math.Abs(y) < h.r/2 && math.Abs(geo.Norm180(s.TrackTrue-h.inbound)) < 45 {
		e.holdLeaving = true
	}
	return e.holdLeaving
}

// holdCue announces the turn onto course (true) at one end of the hold,
// distNM ahead: "Right to 060° in 11 SEC", then "now" (trainer).
func (e *Engine) holdCue(s State, sol *Solution, h *holdGeom, distNM, course float64, right bool) {
	if !e.HoldCues || s.GSKt < 30 {
		return
	}
	t := turnGeom{bank: geo.Deg(math.Atan(math.Pow(s.GSKt*1852/3600, 2) / (gravity * h.r * 1852)))}
	secs := distNM/s.GSKt*3600 - t.nowLead()
	if secs > alertSecs {
		return
	}
	change := 90.0
	if right != h.right {
		change = -90
	}
	sol.Alert = turnAdvisory(change, toMag(course, s.MagVar), math.Max(secs, 0))
}

// holdStep adds racetrack steering and the hold timer once the aircraft has
// crossed the holding fix the first time.
func (e *Engine) holdStep(s State, sol *Solution, l *PlanLeg) {
	h := newHold(l, s.GSKt, s.AltFt)
	if h == nil {
		return
	}
	if !e.holdEntered {
		// sequenced here by the turn onto the entry, or crossing the fix
		if (e.holdSeq || sol.ToFrom == "FROM") && geo.Distance(s.Pos, h.fix) < 1.5 {
			e.holdEntered = true
			e.holdTimer = s.Time
			e.holdPhaseOut = true
			if k := HoldEntry(e.arrival(e.activeIdx), l.Course, l.Turn); k != "direct" {
				e.holdEntry, e.holdProg = k, 0
			}
		} else {
			return
		}
	}
	sol.steerXTK = true
	x, y := h.local(s.Pos)
	if e.holdEntry != "" && !e.steerEntry(s, sol, h) {
		e.holdEntry = ""
	}
	if e.holdEntry == "" {
		sol.SteerXTKNM, sol.steerTrue = h.steer(s.Pos)
		switch straight := x > -h.legNM && x < 0; {
		case straight && math.Abs(y-2*h.r) < h.r/2 && math.Abs(geo.Norm180(s.TrackTrue-h.inbound-180)) < 30:
			e.holdCue(s, sol, h, x+h.legNM, h.inbound, true)
		case straight && math.Abs(y) < h.r/2 && math.Abs(geo.Norm180(s.TrackTrue-h.inbound)) < 30 && e.susp:
			e.holdCue(s, sol, h, -x, h.inbound+180, true)
		}
	}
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
	if e.HoldCues && !e.holdStraight(x, y, h) {
		e.holdTimer = s.Time // trainer: 00:00 through each turn, then the straight leg's time
	}
	if !s.Time.IsZero() && !e.holdTimer.IsZero() {
		sol.HoldTimer = s.Time.Sub(e.holdTimer)
	}
}

// holdStraight reports whether the aircraft, at x, y in the hold's frame, is
// on a straight leg of the pattern or of the entry being flown.
func (e *Engine) holdStraight(x, y float64, h *holdGeom) bool {
	if e.holdEntry == "" {
		return x > -h.legNM && x < 0
	}
	pts := h.entry(e.holdEntry)
	i := e.holdProg
	return i+1 >= len(pts) || math.Abs(geo.Norm180(pts[i+1].crs-pts[i].crs)) < 0.01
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
