package nav

import (
	"math"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// FeetPerNM is the number of feet in a nautical mile.
const FeetPerNM = 6076.12

// Distance returns the length of fp along its legs from waypoint i to
// waypoint j (0 when j <= i).
func (fp *FlightPlan) Distance(i, j int) float64 {
	d := 0.0
	for k := max(i, 0) + 1; k <= j && k < len(fp.Waypoints); k++ {
		d += fp.LegDistance(k)
	}
	return d
}

// DistanceAhead returns the distance along the active plan from the
// aircraft to plan waypoint i: sol.DISNM to the active waypoint, then the
// legs. It is false with no active plan leg or when i is behind the active
// waypoint.
func (e *Engine) DistanceAhead(sol Solution, i int) (float64, bool) {
	a := e.ActiveIndex()
	if e.plan == nil || a < 0 || i < a || i >= len(e.plan.Waypoints) {
		return 0, false
	}
	return sol.DISNM + e.plan.Distance(a, i), true
}

// FlyTime returns how long distNM takes at gsKt (0 when not moving).
func FlyTime(distNM, gsKt float64) time.Duration {
	if gsKt <= 0 {
		return 0
	}
	return time.Duration(distNM / gsKt * float64(time.Hour))
}

// VSRequired returns the vertical speed in feet per minute that changes
// altitude by diffFt (negative descends) over distNM at gsKt.
func VSRequired(diffFt, distNM, gsKt float64) float64 {
	return diffFt / (distNM / gsKt * 60)
}

// PathNM returns the distance in which a path of fpaDeg degrees changes
// altitude by diffFt (either sign).
func PathNM(diffFt, fpaDeg float64) float64 {
	return math.Abs(diffFt) / (FeetPerNM * math.Tan(geo.Rad(fpaDeg)))
}

// PathVS returns the vertical speed in feet per minute (a magnitude) of a
// path of fpaDeg degrees at gsKt.
func PathVS(gsKt, fpaDeg float64) float64 {
	return gsKt * FeetPerNM / 60 * math.Tan(geo.Rad(fpaDeg))
}

// PathAngle returns the angle in degrees of a path that changes altitude by
// diffFt over distNM (positive when diffFt is).
func PathAngle(diffFt, distNM float64) float64 {
	return geo.Deg(math.Atan2(diffFt, distNM*FeetPerNM))
}

// VCalc is a vertical calculator: reach an altitude at, before or after a
// waypoint at a chosen vertical speed. The GNS VNAV page and the GNC 355
// VCALC (PG 4-3) both work this way.
type VCalc struct {
	TargetFt float64 // the altitude to reach, MSL or above the waypoint
	AboveWpt bool    // TargetFt is above the waypoint's elevation
	OffsetNM float64 // the target point's distance from the waypoint
	After    bool    // the target point is after the waypoint, else before
	// VSFpm is the profile's vertical speed, negative for a descent; a
	// profile going the other way from the target never starts.
	VSFpm float64
}

// VCalcResult is a VCalc worked out at the aircraft.
type VCalcResult struct {
	DistNM     float64       // along the route to the target point
	TargetMSL  float64       // the target altitude, MSL
	DiffFt     float64       // TargetMSL minus the aircraft's altitude
	VSRequired float64       // feet per minute, to reach it now
	ToStart    time.Duration // until the profile starts; 0 once it has
}

// At works v out for an aircraft at altFt and gsKt that is toWptNM along
// the route from waypoint w. It is false when the target point is behind
// the aircraft.
func (v VCalc) At(w *navdb.Waypoint, toWptNM, altFt, gsKt float64) (VCalcResult, bool) {
	var r VCalcResult
	r.DistNM = toWptNM - v.OffsetNM
	if v.After {
		r.DistNM = toWptNM + v.OffsetNM
	}
	if r.DistNM <= 0 {
		return r, false
	}
	r.TargetMSL = v.TargetFt
	if v.AboveWpt {
		r.TargetMSL += w.ElevFt
	}
	r.DiffFt = r.TargetMSL - altFt
	r.VSRequired = VSRequired(r.DiffFt, r.DistNM, gsKt)
	if v.VSFpm != 0 && r.DiffFt/v.VSFpm > 0 {
		need := r.DiffFt / v.VSFpm / 60 * gsKt // NM the profile takes
		if d := r.DistNM - need; d > 0 {
			r.ToStart = FlyTime(d, gsKt)
		}
	}
	return r, true
}
