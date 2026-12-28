package nav

// Procedures (pilot guide section 5): departures, arrivals and approaches
// loaded into the active flight plan, the leg types they use beyond TF,
// approach CDI scaling, the missed approach and holding entries.

import (
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// Segment is the part of a flight plan a waypoint belongs to.
type Segment int

const (
	SegEnroute Segment = iota
	SegDeparture
	SegArrival
	SegApproach
	SegMissed
)

// PlanLeg is how the plan reaches a procedure waypoint, an Along Track
// waypoint or a user hold (userleg.go). Ordinary flight plan waypoints have
// none (a great-circle TF leg from the previous waypoint).
type PlanLeg struct {
	Seg  Segment
	Proc *navdb.Procedure
	Type string    // ARINC path terminator; computed points (FD, PI outbound...) are "TF"
	Src  navdb.Leg // the CIFP leg it came from

	Course    float64 // degrees true (CF, holds, course legs, PI turn)
	HasCourse bool
	Turn      byte // 'L' or 'R': arc direction, holding turns, procedure turn
	Arc       bool // RF / AF
	Center    geo.LatLon
	Radius    float64
	Start     geo.LatLon // FA/FM: the fix the course starts from
	HasStart  bool
	Inbound   float64 // PI: final inbound course, degrees true
	AltFt     float64 // CA/VA/FA/HA: altitude that ends the leg
	FAF, MAP  bool
	Flyover   bool

	ATK  *AlongTrack // an Along Track waypoint: what it is along track from
	User bool        // a hold the pilot defined
	EFC  time.Time   // user hold: expect further clearance, zero for none
}

// IsHold reports a holding leg.
func (l *PlanLeg) IsHold() bool { return l.Type == "HM" || l.Type == "HF" || l.Type == "HA" }

// courseLeg: a leg flown on a course from where it started (no fix at its end).
func (l *PlanLeg) courseLeg() bool {
	switch l.Type {
	case "CA", "VA", "FA", "VM", "FM", "VI", "CI", "VR", "CR":
		return true
	}
	return false
}

func (l *PlanLeg) altLeg() bool { return l.Type == "CA" || l.Type == "VA" || l.Type == "FA" }

// manual: sequencing needs the pilot (OBS) unless an altitude ends the leg
// and a baro altitude is available.
func (l *PlanLeg) manual(baro bool) bool {
	if l.courseLeg() {
		return !(l.altLeg() && baro)
	}
	return l.Type == "HM" || (l.Type == "HA" && !baro)
}

// ProcRef records a procedure loaded into the plan.
type ProcRef struct {
	Proc   *navdb.Procedure
	Trans  string
	Runway string
}

// Name is the procedure as shown on the PROC and FPL pages, e.g.
// "KLYH-VOR 04.LYH" or "KBAF-CSTL2.GEDIC".
func (r *ProcRef) Name() string {
	if r == nil || r.Proc == nil {
		return ""
	}
	s := r.Proc.Airport.Ident + "-" + r.Proc.Name
	if r.Trans != "" {
		s += "." + r.Trans
	}
	return s
}

// Leg returns the procedure leg for plan waypoint w, or nil.
func (fp *FlightPlan) Leg(w *navdb.Waypoint) *PlanLeg {
	if fp == nil || fp.legs == nil {
		return nil
	}
	return fp.legs[w]
}

// Procedure returns the loaded procedure of kind k, or nil.
func (fp *FlightPlan) Procedure(k navdb.ProcKind) *ProcRef {
	if fp == nil {
		return nil
	}
	return fp.procs[k]
}

// WithoutProcedures returns a copy of the plan with procedure waypoints
// removed (used when storing a plan in the catalog). The pilot's own Along
// Track waypoints and holds in the en route part stay.
func (fp *FlightPlan) WithoutProcedures() *FlightPlan {
	out := &FlightPlan{Comment: fp.Comment}
	for _, w := range fp.Waypoints {
		if fp.Enroute(w) {
			out.Waypoints = append(out.Waypoints, w)
			if l := fp.Leg(w); l != nil {
				out.setLeg(w, l)
			}
		}
	}
	return out
}

func segOf(k navdb.ProcKind) Segment {
	switch k {
	case navdb.Departure:
		return SegDeparture
	case navdb.Arrival:
		return SegArrival
	}
	return SegApproach
}

func (s Segment) kind() (navdb.ProcKind, bool) {
	switch s {
	case SegDeparture:
		return navdb.Departure, true
	case SegArrival:
		return navdb.Arrival, true
	case SegApproach, SegMissed:
		return navdb.Approach, true
	}
	return 0, false
}

// distIdent names a course-to-distance point as the unit does: "D" and the
// distance in tenths, e.g. "D13.0".
func distIdent(d float64) string { return fmt.Sprintf("D%.1f", d) }

// BuildProcedure turns a procedure into flight plan waypoints with their
// legs. start, if ok, is where the procedure begins (the runway for a SID).
func BuildProcedure(ref ProcRef, start geo.LatLon, hasStart bool) ([]*navdb.Waypoint, []*PlanLeg) {
	p := ref.Proc
	legs := p.Legs(ref.Trans, ref.Runway)
	missed := len(legs)
	if p.Kind == navdb.Approach {
		missed = navdb.MissedIndex(legs)
	}
	var wps []*navdb.Waypoint
	var pls []*PlanLeg
	cur, hasCur := start, hasStart
	// altitude expected at cur, for sizing altitude-terminated legs: the
	// runway for a SID, then each leg's altitude constraint
	alt := math.NaN()
	if p.Kind == navdb.Departure && p.Airport != nil {
		alt = p.Airport.ElevFt
	}
	add := func(w *navdb.Waypoint, pl *PlanLeg) {
		wps = append(wps, w)
		pls = append(pls, pl)
		cur, hasCur = w.Pos, true
	}
	point := func(ident string, pos geo.LatLon) *navdb.Waypoint {
		return navdb.NewUserWaypoint(ident, "", pos)
	}
	fixCopy := func(f *navdb.Waypoint) *navdb.Waypoint {
		c := *f
		return &c
	}
	for i := range legs {
		l := legs[i]
		seg := segOf(p.Kind)
		if i >= missed {
			seg = SegMissed
		}
		if i == missed && i > 0 && p.Airport != nil && !(legs[i-1].Alt1 > 0 && legs[i-1].AltDesc != 0) {
			alt = p.Airport.ElevFt // missed approach from a MAP without an altitude
		}
		prevAlt := alt
		if l.Alt1 > 0 && l.AltDesc != 0 {
			alt = l.Alt1
		}
		pl := &PlanLeg{Seg: seg, Proc: p, Type: l.Type, Src: l, Turn: l.Turn, FAF: l.FAF(), MAP: l.MAP() || (i == missed-1 && missed < len(legs)), Flyover: l.Flyover()}
		if l.HasCourse {
			pl.Course, pl.HasCourse = l.CourseTrueDeg(p.MagVar), true
		}
		from := cur
		if l.Fix != nil && (l.Type == "FA" || l.Type == "FM" || l.Type == "FD" || l.Type == "FC" || l.Type == "PI") {
			from = l.Fix.Pos
			pl.Start, pl.HasStart = from, true
		}
		switch l.Type {
		case "PI":
			// Procedure turn: an outbound leg from the fix, then the 45° turn
			// leg; sequencing to the inbound course follows the 180° turn.
			inbound := geo.Norm360(pl.Course + 180 + 45)
			if i+1 < len(legs) && legs[i+1].HasCourse {
				inbound = legs[i+1].CourseTrueDeg(p.MagVar)
			}
			if len(wps) == 0 || wps[len(wps)-1].Ident != l.Fix.Ident {
				add(fixCopy(l.Fix), &PlanLeg{Seg: seg, Proc: p, Type: "TF", Src: l})
			}
			dOut := 3.0
			if l.DistNM > 0 {
				dOut = math.Min(dOut, l.DistNM/2)
			}
			out := geo.Norm360(inbound + 180)
			add(point(distIdent(dOut), geo.Destination(l.Fix.Pos, out, dOut)), &PlanLeg{Seg: seg, Proc: p, Type: "TF", Src: l, Course: out, HasCourse: true})
			pl.Inbound = inbound
			pl.Type = "PI"
			add(point("PTURN", geo.Destination(cur, pl.Course, 2)), pl)
			continue
		case "FD", "CD", "VD", "FC":
			if !hasCur && !pl.HasStart {
				continue
			}
			d := l.DistNM
			if l.Type != "FC" && l.Navaid != nil {
				d = alongToDME(from, pl.Course, l.Navaid.Pos, l.DistNM)
			}
			pl.Type = "TF"
			add(point(distIdent(l.DistNM), geo.Destination(from, pl.Course, d)), pl)
			continue
		case "CA", "VA", "FA", "VM", "FM", "VI", "CI", "VR", "CR":
			ident := "man seq"
			dist := 5.0
			if pl.altLeg() {
				pl.AltFt = l.Alt1
				ident = fmt.Sprintf("%.0fft", l.Alt1)
				dist = climbDistNM(prevAlt, l.Alt1)
			}
			if !hasCur && !pl.HasStart {
				if l.Fix == nil {
					continue
				}
				from = l.Fix.Pos
			}
			add(point(ident, geo.Destination(from, pl.Course, dist)), pl)
			continue
		}
		if l.Fix == nil {
			continue
		}
		switch l.Type {
		case "RF":
			pl.Arc = true
			if l.Center != nil {
				pl.Center = l.Center.Pos
				pl.Radius = geo.Distance(l.Center.Pos, l.Fix.Pos)
			} else {
				pl.Arc = false // no centre: fly it as TF
			}
		case "AF":
			pl.Arc = l.Navaid != nil
			if pl.Arc {
				pl.Center = l.Navaid.Pos
				pl.Radius = geo.Distance(l.Navaid.Pos, l.Fix.Pos)
			}
		case "HM", "HF", "HA":
			pl.AltFt = l.Alt1
			if pl.Turn == 0 {
				pl.Turn = 'R'
			}
		case "IF", "TF", "DF", "CF":
		default:
			pl.Type = "TF"
		}
		if pl.Arc && pl.Turn == 0 {
			pl.Turn = 'R'
		}
		// Joining parts: an IF at the fix just reached adds nothing, but
		// keeps its FAF/MAP role.
		if n := len(wps); n > 0 && wps[n-1].Ident == l.Fix.Ident && (l.Type == "IF" || l.Type == "TF") {
			pls[n-1].FAF = pls[n-1].FAF || pl.FAF
			pls[n-1].MAP = pls[n-1].MAP || pl.MAP
			continue
		}
		add(fixCopy(l.Fix), pl)
	}
	return wps, pls
}

// ClimbGradientFtNM is the climb assumed to place the end of an altitude-
// terminated leg (CA, VA, FA): the standard minimum IFR climb gradient. The
// leg still sequences on reaching the altitude; this only sets where its
// end is drawn and the leg distance shown.
const ClimbGradientFtNM = 200

// climbDistNM is the distance to climb from the altitude at the start of
// the leg (NaN if unknown) to target: at least 0.5 NM, 3 NM when the start
// altitude is unknown.
func climbDistNM(from, target float64) float64 {
	if math.IsNaN(from) || target <= 0 {
		return 3
	}
	return math.Max(0.5, (target-from)/ClimbGradientFtNM)
}

// alongToDME returns how far along course (true) from start the DME distance
// from navaid equals dme; falls back to dme itself.
func alongToDME(start geo.LatLon, course float64, navaid geo.LatLon, dme float64) float64 {
	f := func(t float64) float64 { return geo.Distance(navaid, geo.Destination(start, course, t)) - dme }
	lo, hi := 0.0, 0.0
	for t := 0.5; t <= 120; t += 0.5 {
		if (f(lo) < 0) != (f(t) < 0) {
			hi = t
			break
		}
		lo = t
	}
	if hi == 0 {
		return dme
	}
	for k := 0; k < 40; k++ {
		m := (lo + hi) / 2
		if (f(lo) < 0) != (f(m) < 0) {
			hi = m
		} else {
			lo = m
		}
	}
	return (lo + hi) / 2
}

// ErrNoAirport is returned when a procedure's airport cannot be placed.
var ErrNoAirport = errors.New("nav: procedure has no airport")

// LoadProcedure adds (or replaces) a procedure in the active flight plan
// without activating it ("Load?"). Approaches go at the end of the plan,
// arrivals before the destination airport, departures after the departure
// airport; the airport is added when the plan does not contain it.
func (e *Engine) LoadProcedure(ref ProcRef) error {
	p := ref.Proc
	if p == nil || p.Airport == nil {
		return ErrNoAirport
	}
	if e.plan == nil {
		e.plan = &FlightPlan{}
	}
	e.RemoveProcedure(p.Kind)
	fp := e.plan
	plain := 0
	for _, w := range fp.Waypoints {
		if fp.Leg(w) == nil {
			plain++
		}
	}
	aptIdx := -1
	for i, w := range fp.Waypoints {
		if i == 0 && p.Kind != navdb.Departure && plain > 1 {
			continue // the departure airport, not the destination
		}
		if fp.Leg(w) == nil && w.Kind == navdb.Airport && w.Ident == p.Airport.Ident {
			aptIdx = i
			if p.Kind == navdb.Departure {
				break
			}
		}
	}
	var start geo.LatLon
	hasStart := false
	if p.Kind == navdb.Departure {
		start, hasStart = p.RunwayThreshold(ref.Runway)
		if !hasStart {
			start, hasStart = p.Airport.Pos, true
		}
	}
	wps, pls := BuildProcedure(ref, start, hasStart)
	if len(wps) == 0 {
		return fmt.Errorf("nav: %s has no usable legs", p.Name)
	}
	var at int
	switch p.Kind {
	case navdb.Departure:
		if aptIdx < 0 {
			e.insertPlain(0, p.Airport)
			aptIdx = 0
		}
		at = aptIdx + 1
	case navdb.Arrival:
		if aptIdx < 0 {
			e.insertPlain(e.approachStart(), p.Airport)
			aptIdx = e.approachStart() - 1
		}
		at = aptIdx
	default:
		if aptIdx < 0 {
			e.insertPlain(len(fp.Waypoints), p.Airport)
		}
		at = len(fp.Waypoints)
	}
	if fp.legs == nil {
		fp.legs = map[*navdb.Waypoint]*PlanLeg{}
	}
	for i, w := range wps {
		fp.legs[w] = pls[i]
		e.insertPlain(at+i, w)
	}
	r := ref
	fp.procs[p.Kind] = &r
	e.PlanChanged()
	return nil
}

// insertPlain inserts w keeping the active leg on the same waypoints.
func (e *Engine) insertPlain(i int, w *navdb.Waypoint) {
	e.plan.Insert(i, w)
	if e.planNav && i <= e.activeIdx {
		e.activeIdx++
	}
}

// approachStart is the plan index where the approach begins (len if none).
func (e *Engine) approachStart() int {
	for i, w := range e.plan.Waypoints {
		if l := e.plan.Leg(w); l != nil && (l.Seg == SegApproach || l.Seg == SegMissed) {
			return i
		}
	}
	return len(e.plan.Waypoints)
}

// RemoveProcedure deletes a loaded procedure of kind k from the plan.
func (e *Engine) RemoveProcedure(k navdb.ProcKind) {
	if e.plan == nil {
		return
	}
	for i := len(e.plan.Waypoints) - 1; i >= 0; i-- {
		w := e.plan.Waypoints[i]
		if l := e.plan.Leg(w); l != nil {
			if lk, ok := l.Seg.kind(); ok && lk == k {
				e.RemoveWaypoint(i)
			}
		}
	}
	e.plan.procs[k] = nil
	if k == navdb.Approach {
		e.vtf = false
	}
}

// approachIdx returns the plan indexes of the FAF and MAP (-1 if absent).
func (e *Engine) approachIdx() (faf, mapIdx int) {
	faf, mapIdx = -1, -1
	if e.plan == nil {
		return
	}
	for i, w := range e.plan.Waypoints {
		l := e.plan.Leg(w)
		if l == nil || l.Seg != SegApproach {
			continue
		}
		if l.FAF {
			faf = i
		}
		if l.MAP && mapIdx < 0 {
			mapIdx = i
		}
	}
	if mapIdx < 0 {
		// no coded MAP: the last approach waypoint before the missed approach
		for i, w := range e.plan.Waypoints {
			if l := e.plan.Leg(w); l != nil && l.Seg == SegApproach {
				mapIdx = i
			}
		}
	}
	return
}

// ApproachLoaded reports whether an approach is in the plan.
func (e *Engine) ApproachLoaded() bool { return e.plan.Procedure(navdb.Approach) != nil }

// ApproachActive reports whether the active leg belongs to the approach.
func (e *Engine) ApproachActive() bool {
	l := e.curLeg() // includes direct to the IAF after Activate Approach
	return l != nil && (l.Seg == SegApproach || l.Seg == SegMissed)
}

// PastMAP reports whether the MAP has been passed (approach suspended there,
// or flying the missed approach).
func (e *Engine) PastMAP() bool {
	l := e.curLeg()
	return l != nil && (l.Seg == SegMissed || (l.MAP && e.atMAP))
}

// ActivateApproach starts the loaded approach: direct to its first waypoint
// (the IAF), or vectors-to-final if it was loaded with VECTORS.
func (e *Engine) ActivateApproach() bool {
	ref := e.plan.Procedure(navdb.Approach)
	if ref == nil {
		return false
	}
	if ref.Trans == navdb.VectorsOption || ref.Trans == "" {
		return e.ActivateVTF()
	}
	i := e.approachStart()
	if i >= len(e.plan.Waypoints) {
		return false
	}
	e.DirectTo(e.plan.Waypoints[i])
	e.aprActivations++
	return true
}

// ActivateVTF activates the loaded approach with vectors to final: the leg
// to the FAF on the extended final course becomes active, approach CDI
// scaling starts at once and SUSP ends.
func (e *Engine) ActivateVTF() bool {
	faf, _ := e.approachIdx()
	if faf < 1 {
		return false
	}
	e.direct = nil
	e.planNav = true
	e.activeIdx = faf
	e.obs, e.susp, e.passedEnd, e.atMAP = false, false, false, false
	e.aprDown, e.aprAbort = false, false // a new approach is checked again
	e.vtf = true
	e.aprActivations++
	return true
}

// VTF reports whether the approach was activated with vectors to final.
func (e *Engine) VTF() bool { return e.vtf }

// FinalApproach is where the aircraft is relative to the loaded approach's
// final course (for ILS CDI switching and the approach VLOC messages).
type FinalApproach struct {
	Proc        *navdb.Procedure
	Active      bool       // an approach leg is the active leg (approach activated)
	Inbound     bool       // the FAF has not been passed
	FAF         geo.LatLon //
	CourseTrue  float64    // final approach course through the FAF
	ToFAFNM     float64    // along the final course to the FAF (negative past it)
	XTKNM       float64    // from the final course line, positive right
	Activations int        // counts Activate Approach / Vectors-To-Final
}

// FinalApproach reports the loaded approach's final course relative to the
// aircraft position p; false when no approach with a FAF is loaded.
func (e *Engine) FinalApproach(p geo.LatLon) (FinalApproach, bool) {
	if e.plan == nil {
		return FinalApproach{}, false
	}
	ref := e.plan.Procedure(navdb.Approach)
	faf, _ := e.approachIdx()
	if ref == nil || faf < 1 {
		return FinalApproach{}, false
	}
	f := FinalApproach{Proc: ref.Proc, FAF: e.plan.Waypoints[faf].Pos, CourseTrue: e.finalCourse(faf), Activations: e.aprActivations}
	if l := e.curLeg(); l != nil && l.Seg == SegApproach {
		f.Active = true
		f.Inbound = e.activeIdx <= faf
	}
	back := geo.Destination(f.FAF, f.CourseTrue+180, 30)
	f.ToFAFNM = 30 - geo.AlongTrack(back, f.FAF, p)
	f.XTKNM = geo.CrossTrack(back, f.FAF, p)
	return f, true
}

// finalCourse is the final approach course (true) through the FAF.
func (e *Engine) finalCourse(faf int) float64 {
	wps := e.plan.Waypoints
	if l := e.plan.Leg(wps[faf]); l != nil && l.Type == "CF" && l.HasCourse {
		return l.Course
	}
	if faf+1 < len(wps) {
		return geo.Bearing(wps[faf].Pos, wps[faf+1].Pos)
	}
	return geo.Bearing(wps[faf-1].Pos, wps[faf].Pos)
}

// activeLeg is the procedure leg being flown (nil off-procedure or on a
// direct-to an off-plan waypoint).
func (e *Engine) activeLeg() *PlanLeg {
	if e.plan == nil || !e.planNav || e.activeIdx < 1 || e.activeIdx >= len(e.plan.Waypoints) {
		return nil
	}
	if e.direct != nil {
		return nil
	}
	return e.plan.Leg(e.plan.Waypoints[e.activeIdx])
}

// curLeg is the procedure leg of the active plan waypoint, including when it
// is the target of a direct-to.
func (e *Engine) curLeg() *PlanLeg {
	if e.plan == nil || !e.planNav || e.activeIdx < 0 || e.activeIdx >= len(e.plan.Waypoints) {
		return nil
	}
	return e.plan.Leg(e.plan.Waypoints[e.activeIdx])
}

// legFrom returns where the leg ending at plan waypoint i starts, for the
// straight-line guidance: the previous waypoint for TF legs, a point behind
// the fix on the course for course-to-fix legs and holds, the position the
// leg was started from for DF and heading/course legs.
func (e *Engine) legFrom(i int) geo.LatLon {
	wps := e.plan.Waypoints
	w := wps[i]
	prev := w.Pos
	if i > 0 {
		prev = wps[i-1].Pos
	}
	l := e.plan.Leg(w)
	if l == nil {
		return prev
	}
	if e.vtf && l.FAF && l.Seg == SegApproach {
		return geo.Destination(w.Pos, e.finalCourse(i)+180, 30)
	}
	active := i == e.activeIdx && e.hasLegStart && e.direct == nil
	switch {
	case (l.Type == "CF" || l.IsHold()) && l.HasCourse:
		back := math.Max(geo.Distance(prev, w.Pos), 2)
		return geo.Destination(w.Pos, l.Course+180, back)
	case l.Type == "DF" && active:
		return e.legStart
	case l.courseLeg():
		if l.HasStart {
			return l.Start
		}
		if active {
			return e.legStart
		}
	}
	return prev
}

// flyBy reports whether the waypoint at plan index i is flown with turn
// anticipation onto the next leg.
func (e *Engine) flyBy(i int) bool {
	wps := e.plan.Waypoints
	if i+1 >= len(wps) {
		return false
	}
	if l := e.plan.Leg(wps[i]); l != nil {
		if l.Flyover || l.MAP || l.Arc || l.IsHold() && !(e.HoldCues && !e.susp && i == e.activeIdx) || l.courseLeg() || l.Type == "PI" {
			return false
		}
	}
	if n := e.plan.Leg(wps[i+1]); n != nil {
		switch n.Type {
		case "TF", "IF", "DF", "CF", "PI":
		default:
			return false
		}
		if n.Arc {
			return false
		}
	}
	return true
}

// turnAt is the fly-by turn at plan waypoint i, entered on a leg from inFrom.
func (e *Engine) turnAt(i int, inFrom geo.LatLon, gs float64) *turnGeom {
	if !e.flyBy(i) {
		if i+1 < len(e.plan.Waypoints) {
			if l := e.plan.Leg(e.plan.Waypoints[i+1]); l != nil && l.IsHold() && geo.Distance(l.Src.Fix.Pos, e.plan.Waypoints[i].Pos) < 0.1 {
				return e.entryTurn(i, inFrom, l, gs)
			}
		}
		return nil
	}
	return newTurn(inFrom, e.plan.Waypoints[i], e.legFrom(i+1), e.plan.Waypoints[i+1], gs)
}

// nextCourse is the initial course (true) of the leg after plan index i.
func (e *Engine) nextCourse(i int) (float64, bool) {
	wps := e.plan.Waypoints
	if i+1 >= len(wps) {
		return 0, false
	}
	if l := e.plan.Leg(wps[i+1]); l != nil {
		switch {
		case l.Arc:
			return arcTangent(l, wps[i].Pos), true
		case l.HasCourse && (l.Type == "CF" || l.courseLeg() || l.IsHold()):
			return l.Course, true
		}
	}
	return geo.Bearing(wps[i].Pos, wps[i+1].Pos), true
}

// ---- arcs (RF, AF / DME arc) ----

func arcTangent(l *PlanLeg, p geo.LatLon) float64 {
	b := geo.Bearing(l.Center, p)
	if l.Turn == 'L' {
		return geo.Norm360(b - 90)
	}
	return geo.Norm360(b + 90)
}

// arcTrack returns cross-track (positive = right of path), the tangent
// course (true) and the distance still to fly along the arc to end.
func arcTrack(l *PlanLeg, p, end geo.LatLon) (xtk, tangent, remaining float64) {
	d := geo.Distance(l.Center, p)
	b := geo.Bearing(l.Center, p)
	eb := geo.Bearing(l.Center, end)
	if l.Turn == 'L' {
		return d - l.Radius, geo.Norm360(b - 90), geo.Rad(geo.Norm180(b-eb)) * l.Radius
	}
	return l.Radius - d, geo.Norm360(b + 90), geo.Rad(geo.Norm180(eb-b)) * l.Radius
}

// ---- holding ----

// HoldEntry returns the recommended entry ("direct", "parallel" or
// "teardrop") for a hold with the given inbound course (true) and turn
// direction, arriving at the fix on track (true). Sectors per the AIM: the
// direct sector spans 180°, the parallel 110° and the teardrop 70°.
func HoldEntry(trackTrue, inboundTrue float64, turn byte) string {
	d := geo.Norm180(trackTrue - inboundTrue)
	if turn == 'L' {
		d = -d
	}
	switch {
	case d >= -70 && d <= 110:
		return "direct"
	case d > 110:
		return "teardrop"
	}
	return "parallel"
}

// trackActive notices a new active leg: it records where the leg started
// and suspends sequencing on manual legs (SUSP).
func (e *Engine) trackActive(s State) {
	idx := -1
	if e.plan != nil && e.planNav && e.direct == nil {
		idx = e.activeIdx
	}
	if idx == e.seenIdx && e.plan == e.seenPlan {
		return
	}
	e.seenIdx, e.seenPlan = idx, e.plan
	e.legStart, e.hasLegStart = s.Pos, true
	e.legStartTime = s.Time
	e.holdLaps, e.holdWasTo = 0, false
	e.holdEntered, e.holdTimer, e.holdPhaseOut, e.holdPrevX = false, time.Time{}, false, 0
	e.holdEntry, e.holdProg, e.holdSeq, e.holdLeaving = "", 0, e.advanced, false
	if l := e.activeLeg(); l != nil && l.manual(s.BaroValid) {
		e.susp = true
	}
}

// procStep handles sequencing of procedure legs other than straight ones.
// It returns false when the straight-leg logic (applyTurn) should run.
func (e *Engine) procStep(s State, sol *Solution, l *PlanLeg, to *navdb.Waypoint) bool {
	if l == nil || e.obs {
		return false
	}
	gsOK := s.GSKt > 30
	switch {
	case l.Arc:
		_, _, rem := arcTrack(l, s.Pos, to.Pos)
		mayPass := e.mayPass(e.legFrom(e.activeIdx), to.Pos, rem)
		if rem <= 0 {
			if mayPass && e.activeIdx+1 < len(e.plan.Waypoints) && !e.susp && s.GSKt >= minSequenceKt {
				e.advance()
			}
			return true
		}
		if gsOK {
			if secs := rem / s.GSKt * 3600; secs <= alertSecs {
				if nc, ok := e.nextCourse(e.activeIdx); ok {
					// the arc end is not anticipated (trainer, D163P)
					sol.Alert = nextDTKAdvisory(toMag(nc, s.MagVar), secs)
				} else {
					sol.Alert = "Arriving at waypoint"
				}
			}
		}
		return true
	case l.Type == "PI":
		e.piSteer(s, sol, l)
		// Sequence to the inbound leg once turned back toward the final course.
		if gsOK && !e.susp && math.Abs(geo.Norm180(s.TrackTrue-l.Inbound)) < 90 {
			e.advance()
		}
		return true
	case l.courseLeg():
		if l.altLeg() && s.BaroValid && s.BaroAltFt >= l.AltFt && e.activeIdx+1 < len(e.plan.Waypoints) {
			e.susp = false
			e.advance()
		}
		return true
	case l.IsHold():
		e.holdStep(s, sol, l)
		if h := newHold(l, s.GSKt, s.AltFt); h != nil && e.leaving(s, h) {
			// the turn onto the next leg, as from any other: steered by its arc,
			// not by the racetrack
			sol.steerXTK = false
			return false
		}
		inbound := math.Abs(geo.Norm180(s.TrackTrue-l.Course)) < 90
		if sol.ToFrom == "TO" && inbound && gsOK {
			if secs := sol.DISNM / s.GSKt * 3600; secs <= alertSecs {
				sol.Alert = "Arriving at waypoint"
			}
		}
		passed := e.holdWasTo && sol.ToFrom == "FROM" && inbound
		e.holdWasTo = sol.ToFrom == "TO"
		if passed {
			e.holdLaps++
			end := l.Type == "HF" || e.HoldCues || (l.Type == "HA" && s.BaroValid && s.BaroAltFt >= l.AltFt)
			if end && !e.susp && e.activeIdx+1 < len(e.plan.Waypoints) {
				e.advance()
			}
		}
		return true
	}
	return false
}

// ---- approach modes and CDI scaling ----

const (
	angularFSD = 2.0               // degrees, angular full-scale deflection
	minFSDNM   = 350.0 / FeetPerNM // 350 ft
)

// Approach annunciations (pilot guide section 5).
const (
	ModeLPV   Mode = "LPV"
	ModeLVNAV Mode = "L/VNAV"
	ModeLP    Mode = "LP"
	ModeLNAVV Mode = "LNAV+V"
	ModeLNAV  Mode = "LNAV"
	ModeMAPR  Mode = "MAPR"
	// ModeDPRT: on a departure procedure, "non-precision approach
	// integrity", 0.3 NM full scale (guide, flight mode annunciations).
	ModeDPRT Mode = "DPRT"
)

// approachAnnun is the approach-mode annunciation the data allows: LPV with
// an SBAS final approach path, L/VNAV with LNAV/VNAV minima, LP with LP
// minima, LNAV+V with a coded vertical angle (advisory vertical guidance),
// else LNAV.
func (e *Engine) approachAnnun(p *navdb.Procedure) Mode {
	switch {
	case !p.GPS():
		return ModeLNAV // monitoring only (trainer, YSSY ILS 34L)
	case p.SBAS:
		return ModeLPV
	case p.LNAVVNAV:
		return ModeLVNAV
	case p.LP:
		return ModeLP
	}
	faf, mapIdx := e.approachIdx()
	for i := faf; i >= 0 && i <= mapIdx; i++ {
		if l := e.plan.Leg(e.plan.Waypoints[i]); l != nil && l.Src.VertAngle != 0 {
			return ModeLNAVV
		}
	}
	return ModeLNAV
}

// approachScale returns the approach mode and full-scale deflection when
// approach (or missed approach) CDI scaling applies.
//
//   - Approach mode starts when the FAF is the TO waypoint and the track is
//     within 45° of the final course; over the last 2 NM to the FAF the scale
//     tightens from 1.0 NM to the final segment's scale at the FAF.
//   - After the FAF it follows the final segment's scale (finalScaleNM),
//     whose shape depends on the level of service.
//   - Vectors-to-final gives the final segment's scale from activation
//     (max 1 NM).
//   - The missed approach is MAPR, 0.3 NM.
func (e *Engine) approachScale(s State, sol *Solution, idx int) (Mode, float64, bool) {
	// idx is the active index the solution was computed for (before any
	// sequencing in this update); its leg also applies when it is the
	// target of a direct-to (e.g. direct to the FAF).
	var l *PlanLeg
	if e.plan != nil && e.planNav && idx >= 0 && idx < len(e.plan.Waypoints) {
		l = e.plan.Leg(e.plan.Waypoints[idx])
	}
	// Non-GPS approaches (ILS, VOR) are monitored the same way: the trainer
	// annunciated LNAV on the YSSY ILS 34L once the FAF was the TO waypoint.
	if l == nil || l.Proc == nil || (!l.Proc.GPS() && l.Seg == SegMissed) {
		e.aprMode = false
		return "", 0, false
	}
	if l.Seg == SegMissed {
		e.aprMode = false
		return ModeMAPR, 0.3, true
	}
	if l.Seg != SegApproach {
		e.aprMode = false
		return "", 0, false
	}
	faf, mapIdx := e.approachIdx()
	if faf < 0 || mapIdx < 0 {
		return "", 0, false
	}
	switch {
	case idx > mapIdx:
		e.aprMode = false
	case idx > faf || e.vtf:
		e.aprMode = true
	case idx == faf && math.Abs(sol.TKE) < 45:
		e.aprMode = true
	case idx < faf:
		e.aprMode = false
	}
	if !e.aprMode {
		return "", 0, false
	}
	// along-path distance to the MAP (negative once past it)
	dThr := sol.DISNM
	if sol.ToFrom == "FROM" {
		dThr = -dThr
	}
	dThr += e.plan.Distance(idx, mapIdx)
	// the level of service the receiver's integrity allows
	mode, ok := e.monitorApproach(s, sol, e.approachAnnun(l.Proc), idx, faf)
	if !ok {
		e.aprMode = false
		return "", 0, false
	}
	final := func(d float64) float64 { return finalScaleNM(mode, d) }
	var full float64
	switch {
	case e.vtf:
		full = math.Min(final(dThr), 1.0)
		if !localizerLike(mode) {
			// as before: the angle alone, out to the terminal scale
			full = math.Min(math.Max(dThr*math.Tan(geo.Rad(angularFSD)), minFSDNM), 1.0)
		}
	case idx == faf:
		atFAF := final(dThr - sol.DISNM)
		if d := sol.DISNM; d >= 2 {
			full = 1.0
		} else {
			full = atFAF + (1.0-atFAF)*d/2
		}
	default:
		full = final(dThr)
	}
	return mode, full, true
}

// localizerLike reports whether an approach's lateral guidance is scaled
// like a localizer: the levels of service with a final approach segment
// defined to the runway (LPV, LP, LNAV/VNAV).
func localizerLike(m Mode) bool { return m == ModeLPV || m == ModeLP || m == ModeLVNAV }

// finalScaleNM is the CDI's full-scale deflection on the final approach
// segment, dNM along the path before the threshold (the MAP). A Garmin
// pilot's guide draws two shapes (190-03123-01 Rev B, "Course Deviation
// Indicator (CDI) Scaling", the figures for each group of service levels):
//
//   - LNAV, LNAV+V: the smaller of 0.3 NM and an angle, down to 350 ft,
//     which it reaches before the threshold and then holds;
//   - LNAV/VNAV, LP, LPV: an angle "based on database information" all the
//     way, narrowing to the course width exactly at the landing threshold,
//     as a localizer does. There is no 0.3 NM limit: the scale at the FAF
//     is whatever the angle gives there.
//
// The second is the certified SBAS shape: the angle's apex is beyond the
// far end of the runway, so the scale is still closing at the threshold.
// fshub's data has no final approach segment data block, so it uses the
// nominal values: a course width of 350 ft (106.75 m) and 2°. Those two
// give 0.3 NM at 6.9 NM from the threshold, which is the "more than seven
// nautical miles" from FAF to MAP of the 2011 bulletin about this scale
// (EASA SIB CE-11-16). As that bulletin was about LNAV/VNAV going past the
// 0.3 NM its minima allow, LNAV/VNAV is held to 0.3 NM here; LPV and LP
// are not, and stop only at the terminal scale.
func finalScaleNM(mode Mode, dNM float64) float64 {
	tan := math.Tan(geo.Rad(angularFSD))
	if !localizerLike(mode) {
		return math.Min(math.Max(dNM*tan, minFSDNM), 0.3)
	}
	full := minFSDNM + math.Max(dNM, 0)*tan
	if mode == ModeLVNAV {
		return math.Min(full, 0.3)
	}
	return math.Min(full, 1.0)
}

// Glidepath full scale, as a certified SBAS receiver scales it. Full-scale
// deflection is angular with an upper and a lower limit:
//
//   - angular: a quarter of the glidepath angle either side of the path
//     (±0.75° on a 3° path), measured from where the path meets the ground,
//     the threshold crossing height behind the threshold. This is the scale
//     RTCA DO-229D defines, as EASA's AMC 20-27 clarification quotes it
//     ("a Full Scale Deviation of ±0.25 x glide path angle");
//   - never more than ±492 ft (150 m);
//   - never less than ±49 ft (15 m) on an LPV, or ±148 ft (45 m) on
//     LNAV/VNAV and LNAV+V. The limits are from a Garmin pilot's guide
//     (190-03123-01 Rev B, "Glidepath - GPS Source").
//
// So an LPV's scale tightens all the way down to about 0.6 NM from the
// threshold, as an ILS glideslope does, while an LNAV/VNAV's stops
// tightening at about 1.9 NM.
const (
	gpAngularFraction = 0.25  // of the glidepath angle
	gpMaxFSFt         = 492.0 // 150 m
	gpMinFSFtLPV      = 49.0  // 15 m
	gpMinFSFtBaro     = 148.0 // 45 m: LNAV/VNAV and LNAV+V
	// gpTCHFt is the threshold crossing height used when the runway leg
	// gives no altitude or the threshold's elevation is not known.
	gpTCHFt = 50.0
)

// gpFullScaleFt is the glidepath's full-scale deflection in feet, dFt along
// the path before the threshold on a path of angle degrees that crosses the
// threshold tchFt above it.
func gpFullScaleFt(mode Mode, dFt, angle, tchFt float64) float64 {
	rad := geo.Rad(angle)
	// the angle is measured from where the path meets the ground
	origin := dFt + tchFt/math.Tan(rad)
	fs := origin * math.Tan(gpAngularFraction*rad)
	lo := gpMinFSFtBaro
	if mode == ModeLPV {
		lo = gpMinFSFtLPV
	}
	return math.Max(lo, math.Min(gpMaxFSFt, fs))
}

// glidepath sets the solution's vertical deviation from the final approach
// path, on an approach with vertical guidance (LPV, L/VNAV, LNAV+V) in
// approach mode, up to the MAP. The path is the coded vertical angle
// through the MAP (the runway threshold) at its altitude, the threshold
// crossing height above the threshold: public approach geometry, not
// anything from Garmin.
func (e *Engine) glidepath(s State, sol *Solution, idx int) {
	switch sol.Mode {
	case ModeLPV, ModeLVNAV, ModeLNAVV:
	default:
		return
	}
	faf, mapIdx := e.approachIdx()
	if faf < 0 || mapIdx < 0 || idx > mapIdx || e.plan == nil {
		return
	}
	angle := 0.0
	var mapLeg *PlanLeg
	for i := faf; i <= mapIdx; i++ {
		if l := e.plan.Leg(e.plan.Waypoints[i]); l != nil && l.Src.VertAngle != 0 {
			angle = math.Abs(l.Src.VertAngle)
		}
	}
	mapLeg = e.plan.Leg(e.plan.Waypoints[mapIdx])
	if angle == 0 || angle > 10 || mapLeg == nil {
		return
	}
	mapAlt, tch := mapLeg.Src.Alt1, gpTCHFt
	w := e.plan.Waypoints[mapIdx]
	if mapAlt == 0 {
		mapAlt = w.ElevFt + gpTCHFt
	} else if h := mapAlt - w.ElevFt; w.ElevFt != 0 && h >= 20 && h <= 100 {
		tch = h // the coded crossing height above a threshold of known elevation
	}
	// along-path distance to the MAP, as for the CDI scale
	d := sol.DISNM
	if sol.ToFrom == "FROM" {
		d = -d
	}
	d += e.plan.Distance(idx, mapIdx)
	if d < 0 {
		return
	}
	dFt := d * FeetPerNM
	tan := math.Tan(geo.Rad(angle))
	path := mapAlt + dFt*tan
	sol.GPValid = true
	sol.GPDevFt = s.AltFt - path
	sol.GPAngleDeg = angle
	sol.GPFullScaleFt = gpFullScaleFt(sol.Mode, dFt, angle, tch)
}
