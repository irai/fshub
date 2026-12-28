package nav

import (
	"fmt"
	"math"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// Turn anticipation, as described in the 500W pilot guide (FAQ: "When does
// turn anticipation begin, and what bank angle is expected?") and measured on
// the trainer (gns/checks/2026-11-22-sequencing.md):
//
//   - leg transitions are smoothed with an arc flown at a nominal 15° bank,
//     increased up to 30° when the legs are too short for it;
//   - "Left/Right to ###° in xx sec" counts down about 11 s to the "now" cue;
//   - "Left/Right to ###° now" appears before the arc starts, early enough
//     to roll into the arc's bank (see nowLead), and shows for at least 6 s;
//     the desired track switches to the next leg where the arc starts;
//   - the active waypoint sequences at the midpoint of the turn (the bisector),
//     where the TO/FROM flag flips momentarily.
//
// Trainer at 150 and 317 kt (gns/checks/2026-11-24-turns-and-distances.md):
// DTK switched and the active waypoint sequenced exactly where the arc puts
// them; "now" led a 15° arc by 4 s at both speeds and the 34° arc of a 158°
// turn by 7-8 s.
const (
	nominalBankDeg = 15.0
	maxBankDeg     = 30.0
	alertSecs      = 11.0  // countdown length: the trainer's first value was "in 11 sec" or "in 10 sec"
	maxLeadSecs    = 60.0  // longest turn anticipation, in flight time (trainer, 158° turn at 150 kt)
	nowShowSecs    = 6.0   // shortest time "now" shows
	holdEntrySecs  = 9.0   // how long the trainer names a hold's entry before the countdown of the turn onto it
	rollRateDegS   = 5.0   // roll-in rate behind the "now" lead
	maxTurnDeg     = 175.0 // the guide's "Steep turn ahead" limit
	gravity        = 9.80665
)

// turnRadiusNM is the radius of a coordinated turn at bank b degrees.
func turnRadiusNM(gsKt, bankDeg float64) float64 {
	v := gsKt * 1852 / 3600 // m/s
	return v * v / (gravity * math.Tan(geo.Rad(bankDeg))) / 1852
}

// turnGeom is the fly-by arc joining two legs at a waypoint, in a local flat
// frame centred on the waypoint (x east, y north, NM).
type turnGeom struct {
	wp        *navdb.Waypoint
	inTrue    float64 // inbound course at the waypoint
	outTrue   float64 // outbound course
	change    float64 // signed course change, negative = left
	r, lead   float64 // radius and anticipation distance
	bank      float64 // bank angle that flies the arc at the turn's speed, degrees
	cx, cy    float64 // arc centre
	uin, uout [2]float64
}

func (t *turnGeom) left() bool { return t.change < 0 }

// nowLead is how many seconds before the arc starts the "now" cue appears:
// one second plus the time to roll into the arc's bank at 5°/s. This gives
// the trainer's 4 s for a 15° arc (75° and 83° turns at 150 kt, 75° at
// 317 kt) and 7.8 s for the 34° arc of its 158° turn (observed 7-8 s).
func (t *turnGeom) nowLead() float64 { return 1 + t.bank/rollRateDegS }

// nowAfter is how long "now" stays once the arc has started, so that it
// shows for at least nowShowSecs in all (2 s after a 15° arc's start; none
// after the 158° turn's, as on the trainer).
func (t *turnGeom) nowAfter() float64 { return math.Max(0, nowShowSecs-t.nowLead()) }

// local converts p to the flat frame centred on the waypoint.
func (t *turnGeom) local(p geo.LatLon) (float64, float64) {
	return geo.Offset(t.wp.Pos, p, 0)
}

// newTurn builds the arc at wp between the leg from prev and the leg from
// outFrom to next (outFrom is wp itself for TF legs, or a point on the
// course for course-to-fix legs). It returns nil when there is no
// meaningful turn.
func newTurn(prev geo.LatLon, wp *navdb.Waypoint, outFrom geo.LatLon, next *navdb.Waypoint, gsKt float64) *turnGeom {
	inLen := geo.Distance(prev, wp.Pos)
	outLen := geo.Distance(wp.Pos, next.Pos)
	if inLen < 0.05 || outLen < 0.05 || gsKt < 30 {
		return nil
	}
	t := &turnGeom{wp: wp}
	t.inTrue = geo.Norm360(geo.Bearing(wp.Pos, prev) + 180)
	t.outTrue = geo.Bearing(wp.Pos, next.Pos)
	if geo.Distance(outFrom, wp.Pos) > 0.05 {
		t.outTrue = geo.Bearing(outFrom, next.Pos)
	}
	t.change = geo.Norm180(t.outTrue - t.inTrue)
	a := math.Min(math.Abs(t.change), maxTurnDeg)
	if a < 1 {
		return nil
	}
	half := math.Tan(a * math.Pi / 360)
	t.r = turnRadiusNM(gsKt, nominalBankDeg)
	// Not enough room on either leg: tighten the turn, up to maxBankDeg.
	if avail := math.Min(inLen, outLen); t.r*half > avail {
		t.r = math.Max(avail/half, turnRadiusNM(gsKt, maxBankDeg))
	}
	t.lead = t.r * half
	// Big course changes would start the turn minutes early; the trainer
	// started a 158° turn at 150 kt one minute (2.5 NM) out, which a tighter
	// arc then joins (hypothesis from one turn, see the check record).
	if maxLead := gsKt * maxLeadSecs / 3600; t.lead > maxLead {
		t.lead = maxLead
		t.r = maxLead / half
	}
	v := gsKt * 1852 / 3600
	t.bank = geo.Deg(math.Atan(v * v / (gravity * t.r * 1852)))

	si, ci := math.Sincos(geo.Rad(t.inTrue))
	so, co := math.Sincos(geo.Rad(t.outTrue))
	t.uin = [2]float64{si, ci}
	t.uout = [2]float64{so, co}
	// turn start point, then step sideways by r toward the inside of the turn
	sx, sy := -t.lead*si, -t.lead*ci
	nx, ny := ci, -si // right normal of the inbound course
	if t.left() {
		nx, ny = -ci, si
	}
	t.cx, t.cy = sx+t.r*nx, sy+t.r*ny
	return t
}

// remaining is the distance to go to the waypoint along the inbound course.
func (t *turnGeom) remaining(p geo.LatLon) float64 {
	x, y := t.local(p)
	return -(x*t.uin[0] + y*t.uin[1])
}

// pastBisector reports whether p has crossed the turn's bisector.
func (t *turnGeom) pastBisector(p geo.LatLon) bool {
	x, y := t.local(p)
	return x*(t.uin[0]+t.uout[0])+y*(t.uin[1]+t.uout[1]) >= 0
}

// outboundDist is how far p is along the outbound course from the waypoint.
func (t *turnGeom) outboundDist(p geo.LatLon) float64 {
	x, y := t.local(p)
	return x*t.uout[0] + y*t.uout[1]
}

// onArc returns the cross-track error from the arc (positive = right of the
// path) and the arc's tangent course at the closest point (degrees true).
func (t *turnGeom) onArc(p geo.LatLon) (xtk, tangent float64) {
	x, y := t.local(p)
	dx, dy := x-t.cx, y-t.cy
	d := math.Hypot(dx, dy)
	phi := geo.Deg(math.Atan2(dx, dy)) // bearing from centre to p
	if t.left() {
		return d - t.r, geo.Norm360(phi - 90)
	}
	return t.r - d, geo.Norm360(phi + 90)
}

// arcLen is the length of the arc, NM.
func (t *turnGeom) arcLen() float64 {
	return t.r * geo.Rad(math.Min(math.Abs(t.change), maxTurnDeg))
}

// along is how far p is along the turn's path from where the arc starts,
// NM: negative on the inbound leg before it, more than arcLen on the
// outbound leg after it.
func (t *turnGeom) along(p geo.LatLon) float64 {
	switch past := t.pastBisector(p); {
	case !past && t.remaining(p) > t.lead:
		return t.lead - t.remaining(p)
	case past && t.outboundDist(p) > t.lead:
		return t.arcLen() + t.outboundDist(p) - t.lead
	}
	_, tan := t.onArc(p)
	return t.r * geo.Rad(math.Min(math.Abs(geo.Norm180(tan-t.inTrue)), math.Abs(t.change)))
}

// aheadSecs is how far ahead, in flight time, the turn rate given to an
// autopilot looks (Solution.SteerRate): half the time to roll into the
// arc's bank at rollRateDegS, so that the bank is half in where the arc
// starts and half out where it ends, plus half a second for the autopilot
// to answer. For a 15° arc, 2 s.
func (t *turnGeom) aheadSecs() float64 { return 0.5 + t.bank/(2*rollRateDegS) }

// rateAhead is the turn rate of the turn's path aheadSecs ahead of p at
// gsKt, degrees per second, positive to the right: the arc's rate where
// that point is on the arc, else 0.
func (t *turnGeom) rateAhead(p geo.LatLon, gsKt float64) float64 {
	a := t.along(p) + gsKt/3600*t.aheadSecs()
	if a < 0 || a > t.arcLen() {
		return 0
	}
	return math.Copysign(geo.Deg(gsKt/3600/t.r), t.change)
}

// turnAdvisory formats the lower-right turn cue.
func turnAdvisory(change, nextMag float64, secs float64) string {
	if math.Abs(change) < 5 {
		if secs <= 0 {
			return fmt.Sprintf("Next DTK %03.0f°", nextMag)
		}
		return fmt.Sprintf("Next DTK %03.0f° in %d sec", nextMag, int(math.Ceil(secs)))
	}
	dir := "Right"
	if change < 0 {
		dir = "Left"
	}
	if secs <= 0 {
		return fmt.Sprintf("%s to %03.0f° now", dir, nextMag)
	}
	return fmt.Sprintf("%s to %03.0f° in %d sec", dir, nextMag, int(math.Ceil(secs)))
}

// nextDTKAdvisory is the cue for a waypoint flown without turn anticipation
// (fly-over, the end of a DME arc, the fix before an arc): the trainer
// counted "Next DTK 088° in 11 sec" down to the fix itself whatever the
// course change (90° left at D178N, 98° at D163P, 1° at SOSIJ).
func nextDTKAdvisory(nextMag, secs float64) string {
	if secs <= 0 {
		return fmt.Sprintf("Next DTK %03.0f°", nextMag)
	}
	return fmt.Sprintf("Next DTK %03.0f° in %d sec", nextMag, int(math.Ceil(secs)))
}

// applyTurn adds turn anticipation to a straight-leg solution and performs
// waypoint sequencing. from/to are the active leg; legLen its length.
func (e *Engine) applyTurn(s State, sol *Solution, from geo.LatLon, to *navdb.Waypoint, legLen float64) {
	auto := !e.obs && !e.susp

	// 1. Still finishing the turn onto this leg (sequenced at the bisector,
	//    not yet rolled out): keep arc guidance.
	if auto && e.direct == nil && e.planNav && e.activeIdx >= 1 {
		if t := e.rolloutTurn(s.GSKt); t != nil &&
			t.outboundDist(s.Pos) < t.lead && t.pastBisector(s.Pos) {
			sol.XTKNM, sol.steerTrue = t.onArc(s.Pos)
			sol.SteerRate = t.rateAhead(s.Pos, s.GSKt)
			if e.turnLeg == e.activeIdx-1 && !e.turnStart.IsZero() && s.Time.Sub(e.turnStart).Seconds() < t.nowAfter() {
				sol.Alert = turnAdvisory(t.change, toMag(t.outTrue, s.MagVar), 0)
			}
		}
	}

	hasNext := e.planNav && e.plan != nil && e.activeIdx+1 < len(e.plan.Waypoints)
	remaining := legLen - geo.AlongTrack(from, to.Pos, s.Pos)
	mayPass := e.obs || e.mayPass(from, to.Pos, remaining)
	cur := e.curLeg() // also when direct to a procedure waypoint
	// The MAP stops sequencing: "Arriving at waypoint", then SUSP with a FROM
	// flag and guidance on the extended final course until OBS is pressed.
	isMAP := cur != nil && cur.MAP && cur.Seg == SegApproach
	var t *turnGeom
	if hasNext && !isMAP {
		t = e.turnAt(e.activeIdx, from, s.GSKt)
	}
	if t != nil {
		remaining = t.remaining(s.Pos)
	}

	// Arrival at the last waypoint (or the MAP): alert 10 s out, no sequencing.
	if !hasNext || isMAP {
		if s.GSKt > 30 && sol.ToFrom == "TO" && !e.obs {
			if secs := remaining / s.GSKt * 3600; secs > 0 && secs <= alertSecs {
				sol.Alert = "Arriving at waypoint"
			}
		}
		if sol.ToFrom == "FROM" {
			if isMAP && !e.atMAP && !e.obs {
				e.atMAP, e.susp = true, true
			} else if !isMAP {
				e.passedEnd = true
			}
		}
		return
	}
	if !auto || !mayPass {
		return // not mayPass: the leg's own course, with a FROM flag
	}
	if t == nil {
		var next *PlanLeg
		if hasNext {
			next = e.plan.Leg(e.plan.Waypoints[e.activeIdx+1])
		}
		secs := math.Inf(1)
		if s.GSKt > 30 {
			secs = remaining / s.GSKt * 3600
		}
		switch {
		case next != nil && next.IsHold() && geo.Distance(next.Src.Fix.Pos, to.Pos) < 0.1:
			// holding at this fix: recommend the entry
			if secs <= alertSecs {
				sol.Alert = "Hold " + HoldEntry(s.TrackTrue, next.Course, next.Turn)
			}
		case (cur != nil && cur.ATK == nil || next != nil && next.ATK == nil) && secs <= alertSecs:
			if nc, ok := e.nextCourse(e.activeIdx); ok {
				sol.Alert = nextDTKAdvisory(toMag(nc, s.MagVar), secs)
			}
		}
		// no turn (straight on, fly-over, or too slow): sequence on passing,
		// but not taxiing or stopped (minSequenceKt)
		if remaining <= 0 && s.GSKt >= minSequenceKt {
			e.advance()
		}
		return
	}

	nextMag := toMag(t.outTrue, s.MagVar)
	if r := t.rateAhead(s.Pos, s.GSKt); r != 0 {
		sol.SteerRate = r // the next turn, even while rolling out of the last
	}
	switch {
	case remaining > t.lead:
		// countdown to the "now" cue, which leads the arc by t.nowLead()
		secs := (remaining-t.lead)/s.GSKt*3600 - t.nowLead()
		if secs <= alertSecs {
			sol.Alert = turnAdvisory(t.change, nextMag, math.Max(secs, 0))
		} else if next := e.plan.Leg(e.plan.Waypoints[e.activeIdx+1]); next.IsHoldAt(to.Pos) && secs <= alertSecs+holdEntrySecs {
			// "Hold teardrop", then the turn onto the entry (trainer)
			sol.Alert = "Hold " + HoldEntry(t.inTrue, next.Course, next.Turn)
		}
	default:
		// In the turn: guidance follows the arc, DTK shows the next leg.
		if e.turnLeg != e.activeIdx || e.turnStart.IsZero() {
			e.turnStart, e.turnLeg = s.Time, e.activeIdx
		}
		sol.XTKNM, sol.steerTrue = t.onArc(s.Pos)
		sol.DTKMag = nextMag
		if s.Time.Sub(e.turnStart).Seconds() < t.nowAfter() {
			sol.Alert = turnAdvisory(t.change, nextMag, 0)
		}
		if t.pastBisector(s.Pos) {
			e.advance()
			// keep flying this arc to the roll-out (see rolloutTurn)
			e.rollout, e.rolloutPlan, e.rolloutNext = t, e.plan, e.plan.Waypoints[e.activeIdx]
		}
	}
}

// sequence moves to the next leg because a partner of the same system did
// (Load): as passing the waypoint here would, keeping the fly-by arc for the
// roll-out when the turn had begun. The partners compute the same turn from
// the same aircraft state, and whichever passes the bisector first sends
// the next leg to the others.
func (e *Engine) sequence() {
	var t *turnGeom
	if s := e.last; s.Valid && !e.obs {
		if cur := e.curLeg(); cur == nil || !cur.MAP || cur.Seg != SegApproach {
			from, _ := e.legOrigin()
			t = e.turnAt(e.activeIdx, from, s.GSKt)
		}
		if t != nil && t.remaining(s.Pos) > t.lead {
			t = nil // not in the turn yet: nothing to roll out of
		}
	}
	e.advance()
	if t != nil {
		e.rollout, e.rolloutPlan, e.rolloutNext = t, e.plan, e.plan.Waypoints[e.activeIdx]
	}
}

// approachEntry reports whether plan waypoint i is the first fix of an
// approach that follows the destination airport. The plan has no leg from
// the airport to it: the approach is flown from a direct-to its first fix
// (Activate Approach) or from vectors, so no turn is built into it from the
// airport. A STAR's first fix, which the en route plan does lead to, is not
// one.
func (e *Engine) approachEntry(i int) bool {
	if e.plan == nil || i < 1 || i >= len(e.plan.Waypoints) || i != e.approachStart() {
		return false
	}
	prev := e.plan.Waypoints[i-1]
	return e.plan.Leg(prev) == nil && prev.Kind == navdb.Airport
}

// rolloutTurn is the fly-by arc onto the active leg, for guidance after the
// waypoint sequenced at the bisector: the arc that was being flown when it
// sequenced, while the plan still has those waypoints either side of it,
// else the arc from the previous leg of the plan. Rebuilding it from the
// plan after a direct-to (to an IAF, say) would put the second half of the
// turn on a different arc, entered from the plan's previous waypoint, and
// the cross-track would jump at the bisector.
func (e *Engine) rolloutTurn(gs float64) *turnGeom {
	if e.plan == nil || e.activeIdx >= len(e.plan.Waypoints) {
		return nil
	}
	if t := e.rollout; t != nil && e.rolloutPlan == e.plan && e.activeIdx >= 1 &&
		e.plan.Waypoints[e.activeIdx] == e.rolloutNext && e.plan.Waypoints[e.activeIdx-1] == t.wp {
		return t
	}
	if e.activeIdx < 2 || e.approachEntry(e.activeIdx-1) {
		// no leg into the waypoint just passed, so no arc from it: a unit
		// that loaded the plan after an approach's first fix sequenced
		// built one from the airport, a mile off
		return nil
	}
	return e.turnAt(e.activeIdx-1, e.legFrom(e.activeIdx-1), gs)
}

// TurnArcs returns the fly-by arcs ahead of the aircraft (at the active TO
// waypoint and later plan waypoints) as polylines, for drawing on the maps.
func (e *Engine) TurnArcs() [][]geo.LatLon {
	s := e.last
	var out [][]geo.LatLon
	if o := e.offHold(); o != nil {
		return o.TurnArcs()
	}
	if e.dturn != nil && e.direct == e.dturn.wp {
		// the turn onto the direct-to course, from the aircraft
		if pts := e.dturn.points(s.Pos, 16); pts != nil {
			out = append(out, pts)
		}
	}
	if e.plan == nil || !e.planNav || s.GSKt < 30 {
		return out
	}
	for i := e.activeIdx; i+1 < len(e.plan.Waypoints); i++ {
		var prev geo.LatLon
		if i == e.activeIdx {
			prev, _ = e.legOrigin() // direct-to origin or previous plan waypoint
		} else {
			prev = e.legFrom(i)
		}
		t := e.turnAt(i, prev, s.GSKt)
		if t == nil {
			continue
		}
		out = append(out, t.points(16))
	}
	return out
}

// points samples the arc from the turn start to the roll-out point.
func (t *turnGeom) points(n int) []geo.LatLon {
	base := t.inTrue + 90
	if !t.left() {
		base = t.inTrue - 90
	}
	pts := make([]geo.LatLon, 0, n+1)
	for i := 0; i <= n; i++ {
		phi := geo.Rad(base + t.change*float64(i)/float64(n))
		x := t.cx + t.r*math.Sin(phi)
		y := t.cy + t.r*math.Cos(phi)
		pts = append(pts, geo.FromOffset(t.wp.Pos, x, y, 0))
	}
	return pts
}

// minSequenceKt is the ground speed below which the plan never sequences
// by itself. On the ground the aircraft is often past the first legs along
// their track (parked at the airport the route leaves from), and sequencing
// there skipped every leg as the pilot entered the plan, leaving the last
// one active, and undid Activate Leg at once (user report 2026-12-07). The
// engine already treats 30 kt as too slow for turn anticipation and alerts.
// An fshub choice: the pilot's guides do not give the real units' figure.
const minSequenceKt = 30

// mayPass reports whether passing the end of the active leg (from, to)
// sequences the plan: only when the aircraft has been before that end with
// the leg active, or the leg became active by sequencing. remaining is the
// distance to the end along the leg, negative past it.
//
// Without this a plan entered, or a leg activated, when the aircraft was
// already past the first legs along their track ran on to the last leg: at
// once in the air, and on the takeoff roll at minSequenceKt for a plan
// entered while parked. The pilot expects the plan to stay on the leg it was
// put on (user reports 2026-12-07 and 2026-12-22).
//
// The leg is known by its ends, not its index or waypoint values: loading a
// partner's copy of the plan makes new ones.
func (e *Engine) mayPass(from, to geo.LatLon, remaining float64) bool {
	if leg := [2]geo.LatLon{from, to}; leg != e.passLeg {
		e.passLeg, e.flown = leg, e.advanced
	}
	e.advanced = false
	if remaining > 0 || geo.Distance(from, to) < 0.01 { // a leg with no length has no before
		e.flown = true
	}
	return e.flown
}

func (e *Engine) advance() {
	e.direct = nil
	e.activeIdx++
	e.advanced = true
	e.passedEnd = false
	e.atMAP = false
}
