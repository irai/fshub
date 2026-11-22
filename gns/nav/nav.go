// Package nav is the navigator's lateral navigation engine: Direct-To,
// flight plan legs and sequencing, OBS/SUSP, CDI scaling and the computed
// navigation data shown on the unit's pages.
//
// Behaviour follows the published 500W/400W pilot guides:
//   - CDI full scale is 2.0 NM en route (ENR) and 1.0 NM in the terminal area
//     (TERM: within 30 NM of the departure airport or 31 NM of the destination),
//     or the manual CDI scale if smaller.
//   - The unit always navigates TO a waypoint unless OBS/SUSP is set or the
//     last waypoint of the plan has been passed.
//   - Turn advisories / "Next DTK" alerts appear before a waypoint.
package nav

import (
	"fmt"
	"math"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// State is the aircraft state the engine navigates from.
type State struct {
	Valid     bool       // a position fix is available
	Pos       geo.LatLon //
	GSKt      float64    // ground speed in knots
	TrackTrue float64    // ground track, degrees true
	MagVar    float64    // local variation, east positive (mag = true - var)
	AltFt     float64    // GPS altitude MSL
	Time      time.Time  // UTC
}

// CDIScale is the manual CDI scale setting (AUX page).
type CDIScale int

const (
	CDIAuto CDIScale = iota
	CDI0_3
	CDI1_0
	CDI5_0
)

func (c CDIScale) nm() float64 {
	switch c {
	case CDI0_3:
		return 0.3
	case CDI1_0:
		return 1.0
	case CDI5_0:
		return 5.0
	}
	return math.Inf(1)
}

func (c CDIScale) String() string {
	return [...]string{"Auto", "0.30nm", "1.00nm", "5.00nm"}[c]
}

// FlightPlan is an ordered list of waypoints.
type FlightPlan struct {
	Waypoints []*navdb.Waypoint
}

// Clone returns a shallow copy (waypoints are shared, slice is not).
func (fp *FlightPlan) Clone() *FlightPlan {
	if fp == nil {
		return nil
	}
	return &FlightPlan{Waypoints: append([]*navdb.Waypoint(nil), fp.Waypoints...)}
}

// Insert places w before index i (i == len appends).
func (fp *FlightPlan) Insert(i int, w *navdb.Waypoint) {
	if i < 0 {
		i = 0
	}
	if i > len(fp.Waypoints) {
		i = len(fp.Waypoints)
	}
	fp.Waypoints = append(fp.Waypoints, nil)
	copy(fp.Waypoints[i+1:], fp.Waypoints[i:])
	fp.Waypoints[i] = w
}

// Remove deletes waypoint i.
func (fp *FlightPlan) Remove(i int) {
	if i < 0 || i >= len(fp.Waypoints) {
		return
	}
	fp.Waypoints = append(fp.Waypoints[:i], fp.Waypoints[i+1:]...)
}

// Invert reverses the plan.
func (fp *FlightPlan) Invert() {
	w := fp.Waypoints
	for i, j := 0, len(w)-1; i < j; i, j = i+1, j-1 {
		w[i], w[j] = w[j], w[i]
	}
}

// LegDistance returns the distance of the leg ending at waypoint i (0 for i==0).
func (fp *FlightPlan) LegDistance(i int) float64 {
	if i <= 0 || i >= len(fp.Waypoints) {
		return 0
	}
	return geo.Distance(fp.Waypoints[i-1].Pos, fp.Waypoints[i].Pos)
}

// Name is "FIRST / LAST" as shown in the flight plan catalog.
func (fp *FlightPlan) Name() string {
	if fp == nil || len(fp.Waypoints) == 0 {
		return "_____ / _____"
	}
	return fmt.Sprintf("%s / %s", fp.Waypoints[0].Ident, fp.Waypoints[len(fp.Waypoints)-1].Ident)
}

// Mode is the CDI/flight phase annunciation.
type Mode string

const (
	ModeENR  Mode = "ENR"
	ModeTERM Mode = "TERM"
)

// Solution is everything the pages need from the engine for one update.
type Solution struct {
	Active     bool   // a destination is set
	FromIdent  string // blank for direct-to
	ToIdent    string
	DirectTo   bool
	ToWaypoint *navdb.Waypoint

	DTKMag     float64 // desired track
	BRGMag     float64 // bearing to active waypoint
	DISNM      float64 // distance to active waypoint
	DestDISNM  float64 // distance to final destination along the plan
	ETE        time.Duration
	DestETE    time.Duration
	ETA        time.Time // at active waypoint
	DestETA    time.Time
	XTKNM      float64 // cross track, positive = right of course
	TKE        float64 // track angle error, positive = track right of DTK
	TRKMag     float64
	GSKt       float64
	ToFrom     string  // "TO", "FROM" or ""
	CDI        float64 // needle deflection -1..1; positive = needle right (fly right)
	CDIScaleNM float64
	Mode       Mode
	OBSAnnun   string // "OBS", "SUSP" or ""
	OBSCourse  float64
	Alert      string // waypoint alert / turn advisory for the lower-right field
}

// Engine is the navigation state machine. Not safe for concurrent use.
type Engine struct {
	CDIScale CDIScale

	plan      *FlightPlan // active flight plan (may be nil)
	activeIdx int         // index in plan of the active TO waypoint (>=1 when plan navigating)
	planNav   bool        // navigating the plan (vs direct to an off-plan waypoint)

	direct       *navdb.Waypoint // direct-to target, nil if none
	directOrigin geo.LatLon

	obs       bool    // OBS mode (course selected by pilot)
	obsCourse float64 // magnetic
	susp      bool    // automatic sequencing suspended
	passedEnd bool    // passed last waypoint -> FROM

	last State
	sol  Solution
}

// New returns an idle engine.
func New() *Engine { return &Engine{} }

// Plan returns the active flight plan (nil if none). Callers may edit it and
// then call PlanChanged.
func (e *Engine) Plan() *FlightPlan { return e.plan }

// ActiveIndex is the index of the active TO waypoint in the plan, or -1.
func (e *Engine) ActiveIndex() int {
	if e.plan == nil {
		return -1
	}
	if e.direct != nil && !e.planNav {
		return -1
	}
	return e.activeIdx
}

// DirectTarget returns the direct-to waypoint or nil.
func (e *Engine) DirectTarget() *navdb.Waypoint { return e.direct }

// DirectOrigin returns where the active direct-to course starts.
func (e *Engine) DirectOrigin() geo.LatLon { return e.directOrigin }

// Solution returns the last computed solution.
func (e *Engine) Solution() Solution { return e.sol }

// ActivatePlan makes fp the active plan, navigating the first leg.
func (e *Engine) ActivatePlan(fp *FlightPlan) {
	e.plan = fp
	e.direct = nil
	e.passedEnd = false
	e.obs = false
	e.susp = false
	e.planNav = fp != nil && len(fp.Waypoints) >= 2
	e.activeIdx = 1
	if fp != nil && len(fp.Waypoints) == 1 {
		e.DirectTo(fp.Waypoints[0])
	}
}

// SetPlan replaces the active flight plan without starting navigation (used
// while building a plan on the active FPL page).
func (e *Engine) SetPlan(fp *FlightPlan) {
	e.plan = fp
	if fp == nil {
		e.planNav = false
		e.activeIdx = 0
	}
}

// DeletePlan removes the active flight plan and stops plan navigation.
func (e *Engine) DeletePlan() {
	e.plan = nil
	e.planNav = false
	e.activeIdx = 0
	if e.direct == nil {
		e.passedEnd = false
		e.obs = false
		e.susp = false
	}
}

// PlanChanged must be called after editing the plan returned by Plan().
// It keeps the active leg valid and starts navigating once there are two waypoints.
func (e *Engine) PlanChanged() {
	if e.plan == nil {
		return
	}
	n := len(e.plan.Waypoints)
	if n < 2 {
		e.planNav = false
		return
	}
	if !e.planNav && e.direct == nil {
		e.planNav = true
		e.activeIdx = 1
	}
	if e.activeIdx >= n {
		e.activeIdx = n - 1
	}
	if e.activeIdx < 1 {
		e.activeIdx = 1
	}
}

// InsertWaypoint inserts w before plan index i, creating the plan if needed,
// and keeps the active leg on the same waypoints.
func (e *Engine) InsertWaypoint(i int, w *navdb.Waypoint) {
	if e.plan == nil {
		e.plan = &FlightPlan{}
	}
	e.plan.Insert(i, w)
	if e.planNav && i <= e.activeIdx {
		e.activeIdx++
	}
	e.PlanChanged()
}

// RemoveWaypoint deletes plan waypoint i. Removing the active TO waypoint
// makes the following waypoint active.
func (e *Engine) RemoveWaypoint(i int) {
	if e.plan == nil || i < 0 || i >= len(e.plan.Waypoints) {
		return
	}
	removed := e.plan.Waypoints[i]
	e.plan.Remove(i)
	if e.direct == removed {
		e.direct = nil
	}
	if e.planNav && i < e.activeIdx {
		e.activeIdx--
	}
	if len(e.plan.Waypoints) < 2 {
		e.planNav = false
	}
	e.PlanChanged()
}

// InvertPlan reverses the active plan and activates its first leg.
func (e *Engine) InvertPlan() {
	if e.plan == nil {
		return
	}
	e.plan.Invert()
	e.ActivatePlan(e.plan)
}

// ActivateLeg makes the leg ending at plan waypoint i active.
func (e *Engine) ActivateLeg(i int) {
	if e.plan == nil || i < 1 || i >= len(e.plan.Waypoints) {
		return
	}
	e.direct = nil
	e.planNav = true
	e.activeIdx = i
	e.passedEnd = false
}

// DirectTo starts direct navigation from the present position to w. If w is in
// the active plan, plan navigation continues after it.
func (e *Engine) DirectTo(w *navdb.Waypoint) {
	if w == nil {
		return
	}
	e.direct = w
	e.directOrigin = e.last.Pos
	e.passedEnd = false
	e.obs = false
	e.susp = false
	e.planNav = false
	if e.plan != nil {
		for i, pw := range e.plan.Waypoints {
			if pw == w {
				e.planNav = true
				e.activeIdx = i
				break
			}
		}
	}
}

// CancelDirect removes direct-to navigation, resuming the plan if any.
func (e *Engine) CancelDirect() {
	e.direct = nil
	if e.plan != nil && len(e.plan.Waypoints) >= 2 {
		e.planNav = true
		if e.activeIdx < 1 {
			e.activeIdx = 1
		}
	}
}

// PressOBS toggles OBS mode (or SUSP release), as the OBS key does.
func (e *Engine) PressOBS() {
	if e.susp {
		e.susp = false
		return
	}
	if e.obs {
		e.obs = false
		// resume: if we passed the waypoint, sequence now
		return
	}
	if _, ok := e.toWaypoint(); !ok {
		return
	}
	e.obs = true
	e.obsCourse = e.sol.DTKMag
	if e.sol.ToFrom == "" {
		e.obsCourse = e.sol.BRGMag
	}
}

// SetOBSCourse sets the selected course in OBS mode (from the OBS page or
// an external HSI/CDI course selector).
func (e *Engine) SetOBSCourse(magDeg float64) { e.obsCourse = geo.Norm360(magDeg) }

// OBS reports whether OBS mode is active and its course.
func (e *Engine) OBS() (bool, float64) { return e.obs, e.obsCourse }

// toWaypoint returns the active TO waypoint and the leg origin.
func (e *Engine) toWaypoint() (*navdb.Waypoint, bool) {
	if e.direct != nil {
		return e.direct, true
	}
	if e.planNav && e.plan != nil && e.activeIdx < len(e.plan.Waypoints) {
		return e.plan.Waypoints[e.activeIdx], true
	}
	return nil, false
}

func (e *Engine) legOrigin() (geo.LatLon, string) {
	if e.direct != nil {
		return e.directOrigin, ""
	}
	w := e.plan.Waypoints[e.activeIdx-1]
	return w.Pos, w.Ident
}

func toMag(trueDeg, magVar float64) float64 { return geo.Norm360(trueDeg - magVar) }

// Update recomputes the solution for a new aircraft state and performs
// waypoint sequencing.
func (e *Engine) Update(s State) Solution {
	e.last = s
	sol := Solution{TRKMag: toMag(s.TrackTrue, s.MagVar), GSKt: s.GSKt, Mode: ModeENR}
	defer func() { e.sol = sol }()

	if e.CDIScale != CDIAuto {
		sol.CDIScaleNM = math.Min(2.0, e.CDIScale.nm())
	} else {
		sol.CDIScaleNM = 2.0
	}
	if !s.Valid {
		return sol
	}

	to, ok := e.toWaypoint()
	if !ok {
		return sol
	}

	if e.direct != nil && e.directOrigin == (geo.LatLon{}) {
		e.directOrigin = s.Pos
	}

	from, fromIdent := e.legOrigin()
	sol.Active = true
	sol.ToWaypoint = to
	sol.ToIdent = to.Ident
	sol.FromIdent = fromIdent
	sol.DirectTo = e.direct != nil

	// OBS mode replaces the leg with a course through the TO waypoint.
	if e.obs {
		crsTrue := geo.Norm360(e.obsCourse + s.MagVar)
		from = geo.Destination(to.Pos, crsTrue+180, 100)
		sol.OBSAnnun = "OBS"
		sol.OBSCourse = e.obsCourse
	} else if e.susp {
		sol.OBSAnnun = "SUSP"
	}

	legLen := geo.Distance(from, to.Pos)
	sol.BRGMag = toMag(geo.Bearing(s.Pos, to.Pos), s.MagVar)
	sol.DISNM = geo.Distance(s.Pos, to.Pos)

	var dtkTrue float64
	if legLen < 0.01 {
		dtkTrue = geo.Bearing(s.Pos, to.Pos)
		sol.XTKNM = 0
	} else {
		atk := geo.AlongTrack(from, to.Pos, s.Pos)
		abeam := geo.Destination(from, geo.Bearing(from, to.Pos), atk)
		if atk < legLen-0.05 {
			dtkTrue = geo.Bearing(abeam, to.Pos)
		} else {
			// at/past the waypoint: course continues beyond it
			dtkTrue = geo.Norm360(geo.Bearing(to.Pos, from) + 180)
		}
		sol.XTKNM = geo.CrossTrack(from, to.Pos, s.Pos)
	}
	if e.obs {
		dtkTrue = geo.Norm360(e.obsCourse + s.MagVar)
	}
	sol.DTKMag = toMag(dtkTrue, s.MagVar)
	sol.TKE = geo.Norm180(s.TrackTrue - dtkTrue)

	// TO/FROM: are we before or past the waypoint along the course?
	if math.Abs(geo.Norm180(geo.Bearing(s.Pos, to.Pos)-dtkTrue)) <= 90 {
		sol.ToFrom = "TO"
	} else {
		sol.ToFrom = "FROM"
	}

	// Destination distance along the remaining plan.
	sol.DestDISNM = sol.DISNM
	if e.planNav && e.plan != nil {
		for i := e.activeIdx + 1; i < len(e.plan.Waypoints); i++ {
			sol.DestDISNM += e.plan.LegDistance(i)
		}
	}
	if s.GSKt > 30 {
		sol.ETE = time.Duration(sol.DISNM / s.GSKt * float64(time.Hour))
		sol.DestETE = time.Duration(sol.DestDISNM / s.GSKt * float64(time.Hour))
		if !s.Time.IsZero() {
			sol.ETA = s.Time.Add(sol.ETE)
			sol.DestETA = s.Time.Add(sol.DestETE)
		}
	}

	// Flight phase / CDI scaling.
	sol.Mode = e.phase(s)
	full := 2.0
	if sol.Mode == ModeTERM {
		full = 1.0
	}
	if e.CDIScale != CDIAuto {
		full = math.Min(full, e.CDIScale.nm())
	}
	sol.CDIScaleNM = full
	sol.CDI = math.Max(-1, math.Min(1, -sol.XTKNM/full))

	e.sequence(s, &sol, from, to, legLen)
	return sol
}

func (e *Engine) phase(s State) Mode {
	if e.plan != nil && len(e.plan.Waypoints) > 0 {
		dep := e.plan.Waypoints[0]
		dst := e.plan.Waypoints[len(e.plan.Waypoints)-1]
		if dst.Kind == navdb.Airport && geo.Distance(s.Pos, dst.Pos) <= 31 {
			return ModeTERM
		}
		if dep.Kind == navdb.Airport && geo.Distance(s.Pos, dep.Pos) <= 30 && e.activeIdx <= 1 && e.direct == nil {
			return ModeTERM
		}
	}
	if e.direct != nil && e.direct.Kind == navdb.Airport && geo.Distance(s.Pos, e.direct.Pos) <= 31 {
		return ModeTERM
	}
	return ModeENR
}

// turnAnticipation returns the distance before the waypoint at which a
// standard-rate turn onto the next course should begin.
func turnAnticipation(gsKt, courseChange float64) float64 {
	r := gsKt / (60 * math.Pi) // standard rate radius, NM
	a := math.Abs(courseChange)
	if a > 120 {
		a = 120
	}
	return r * math.Tan(a*math.Pi/360)
}

func (e *Engine) sequence(s State, sol *Solution, from geo.LatLon, to *navdb.Waypoint, legLen float64) {
	hasNext := e.planNav && e.plan != nil && e.activeIdx+1 < len(e.plan.Waypoints)
	var nextDTKTrue float64
	lead := 0.0
	if hasNext {
		next := e.plan.Waypoints[e.activeIdx+1]
		nextDTKTrue = geo.Bearing(to.Pos, next.Pos)
		inbound := geo.Norm360(geo.Bearing(to.Pos, from) + 180)
		lead = turnAnticipation(s.GSKt, geo.Norm180(nextDTKTrue-inbound))
	}

	remaining := legLen - geo.AlongTrack(from, to.Pos, s.Pos)
	if e.obs {
		remaining = sol.DISNM
		if sol.ToFrom == "FROM" {
			remaining = -sol.DISNM
		}
	}

	// Alerts: about 10 s before the turn (or arrival), as in the guide.
	if s.GSKt > 30 && sol.ToFrom == "TO" {
		secs := (remaining - lead) / s.GSKt * 3600
		if hasNext && !e.obs && !e.susp && secs <= 10 && secs > 0 {
			n := toMag(nextDTKTrue, s.MagVar)
			dir := "Right"
			if geo.Norm180(nextDTKTrue-geo.Bearing(s.Pos, to.Pos)) < 0 {
				dir = "Left"
			}
			if math.Abs(geo.Norm180(nextDTKTrue-geo.Bearing(s.Pos, to.Pos))) < 5 {
				sol.Alert = fmt.Sprintf("Next DTK %03.0f°", n)
			} else {
				sol.Alert = fmt.Sprintf("%s to %03.0f° in %.0fs", dir, n, secs)
			}
		} else if !hasNext && secs <= 10 && secs > 0 {
			sol.Alert = "Arriving at waypoint"
		}
	}

	if e.obs || e.susp || !hasNext {
		if !hasNext && sol.ToFrom == "FROM" {
			e.passedEnd = true
		}
		return
	}
	if remaining <= lead && remaining < legLen {
		// sequence to next leg
		if e.direct != nil {
			e.direct = nil
		}
		e.activeIdx++
		e.passedEnd = false
	}
}
