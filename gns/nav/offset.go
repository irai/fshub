package nav

// Parallel Track and Closest Point of FPL (pilot guide, section 4, Active
// Flight Plan Options).
//
// Parallel Track: "a parallel course offset of 1 to 99 NM to the left or
// right of your current flight plan ... The aircraft will navigate to the
// parallel track course line." It needs an active flight plan; it is not
// allowed for the active leg of an approach, nor when the active leg is not
// a track-to-fix or direct-to-fix leg. "When you reach the end of the
// flight plan, a message will state 'Parallel offset terminating in X
// seconds'", given when the aircraft is the offset distance from the end of
// the parallel track; the turn advisory list words it "PTK end in xx sec".
//
// Closest Point of FPL: "calculates the bearing and closest distance at
// which a flight plan passes from a reference waypoint"; the point can be
// added to the plan as a user waypoint.

import (
	"errors"
	"fmt"
	"math"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// ErrPTKGeometry is "Bad geometry, parallel offset not activated".
var ErrPTKGeometry = errors.New("nav: bad geometry, parallel offset not activated")

// MaxPTKNM is the largest parallel track offset.
const MaxPTKNM = 99

// ParallelTrack returns the parallel track offset in NM (positive right of
// the plan, negative left; 0 when off).
func (e *Engine) ParallelTrack() float64 { return e.ptk }

// PTKAllowed reports whether a parallel track can be set on the active leg.
func (e *Engine) PTKAllowed() bool {
	return e.plan != nil && e.planNav && !e.obs && e.activeIdx >= 1 && e.ptkLegOK(e.activeIdx)
}

// SetParallelTrack sets a parallel track offset (NM, positive right) or
// cancels it with 0.
func (e *Engine) SetParallelTrack(offsetNM float64) error {
	if offsetNM == 0 {
		e.ptk = 0
		return nil
	}
	if math.Abs(offsetNM) < 1 || math.Abs(offsetNM) > MaxPTKNM || !e.PTKAllowed() {
		return ErrPTKGeometry
	}
	e.ptk = offsetNM
	return nil
}

// ptkLegOK: the leg ending at plan waypoint i is a TF or DF leg outside the
// approach (en route legs count as TF).
func (e *Engine) ptkLegOK(i int) bool {
	if i < 1 || i >= len(e.plan.Waypoints) {
		return false
	}
	if e.direct != nil && i == e.activeIdx && e.direct != e.plan.Waypoints[i] {
		return false
	}
	l := e.plan.Leg(e.plan.Waypoints[i])
	if l == nil {
		return true
	}
	if l.Seg == SegApproach || l.Seg == SegMissed || l.Arc {
		return false
	}
	return l.Type == "TF" || l.Type == "DF" || l.Type == "IF"
}

// PTKLeg reports whether the leg ending at plan waypoint i is flown offset
// (the FPL page marks those "-P").
func (e *Engine) PTKLeg(i int) bool {
	if e.ptk == 0 || e.plan == nil || i < e.activeIdx {
		return false
	}
	for j := e.activeIdx; j <= i; j++ {
		if !e.ptkLegOK(j) {
			return false
		}
	}
	return true
}

// applyPTK shifts the guidance onto the parallel track and ends it before
// the first leg that cannot be flown offset.
func (e *Engine) applyPTK(s State, sol *Solution, from geo.LatLon, to *navdb.Waypoint) {
	if e.ptk == 0 {
		return
	}
	if e.obs || !e.PTKAllowed() {
		e.ptk = 0
		return
	}
	// the offset TO point, abeam the waypoint on the parallel line
	inTrue := geo.Bearing(from, to.Pos)
	side := 90.0
	if e.ptk < 0 {
		side = -90
	}
	off := geo.Destination(to.Pos, geo.Norm360(inTrue+side), math.Abs(e.ptk))
	sol.DISNM = geo.Distance(s.Pos, off)
	sol.BRGMag = toMag(geo.Bearing(s.Pos, off), s.MagVar)
	sol.XTKNM -= e.ptk
	sol.SteerXTKNM -= e.ptk

	// the parallel track ends where the offset distance remains to the
	// last waypoint it can be flown to
	if e.activeIdx+1 < len(e.plan.Waypoints) && e.ptkLegOK(e.activeIdx+1) {
		return
	}
	remaining := geo.Distance(from, to.Pos) - geo.AlongTrack(from, to.Pos, s.Pos) - math.Abs(e.ptk)
	if remaining <= 0 {
		e.ptk = 0 // from the next update the guidance returns to the plan
		return
	}
	if s.GSKt > 30 && sol.Alert == "" {
		if secs := remaining / s.GSKt * 3600; secs <= ptkAlertSecs {
			sol.Alert = fmt.Sprintf("PTK end in %.0f sec", math.Ceil(secs))
		}
	}
}

// ptkAlertSecs: how long before the end of the parallel track the
// terminating message is given.
const ptkAlertSecs = 60.0

// ClosestPoint is the result of Closest Point of FPL.
type ClosestPoint struct {
	Pos     geo.LatLon
	Leg     int     // plan index of the waypoint ending the leg it lies on
	BrgTrue float64 // from the reference waypoint to the point
	DistNM  float64
}

// MaxClosestNM: a reference waypoint further than this from the plan is
// "too far away".
const MaxClosestNM = 500

// ErrClosestPoint is "Invalid closest pt of FPL".
var ErrClosestPoint = errors.New("nav: invalid closest pt of FPL")

// ClosestPoint returns where the plan passes closest to ref: a point within
// one of the legs (not at a plan waypoint). It fails when ref is beyond the
// limits of all legs or too far away.
func (fp *FlightPlan) ClosestPoint(ref geo.LatLon) (ClosestPoint, error) {
	best := ClosestPoint{DistNM: math.Inf(1)}
	for i := 1; fp != nil && i < len(fp.Waypoints); i++ {
		q, d, inside := segmentClosest(fp.Waypoints[i-1].Pos, fp.Waypoints[i].Pos, ref)
		if inside && d < best.DistNM {
			best = ClosestPoint{Pos: q, Leg: i, BrgTrue: geo.Bearing(ref, q), DistNM: d}
		}
	}
	if math.IsInf(best.DistNM, 1) || best.DistNM > MaxClosestNM {
		return ClosestPoint{}, ErrClosestPoint
	}
	return best, nil
}

// InsertClosestPoint adds w (at a ClosestPoint) before plan index leg,
// keeping the active leg.
func (e *Engine) InsertClosestPoint(leg int, w *navdb.Waypoint) { e.InsertWaypoint(leg, w) }
