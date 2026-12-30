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
	"slices"
	"strings"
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

	// BaroValid reports a baro-corrected altitude input. With it, legs that
	// end at an altitude (CA, VA, FA, HA) sequence automatically; without it
	// they are flown in SUSP and the pilot sequences them with OBS.
	BaroValid bool
	BaroAltFt float64

	// IndValid reports that IndAltFt holds the altimeter's reading. Unlike
	// BaroValid it changes nothing by itself: see AltimeterFt.
	IndValid bool
	IndAltFt float64

	// Integrity is the GPS receiver's own bound on its position error
	// (integrity.go). The zero value is "not reported": no monitoring.
	Integrity Integrity
}

// AltimeterFt is the altitude to compare with a charted or selected
// altitude, which the pilot flies on the altimeter: the indicated altitude,
// or the GPS altitude when there is none. Terrain, traffic and an SBAS
// glidepath use AltFt.
func (s State) AltimeterFt() float64 {
	if s.IndValid {
		return s.IndAltFt
	}
	return s.AltFt
}

// CDIScale is the manual CDI scale setting (AUX page).
type CDIScale int

const (
	CDIAuto CDIScale = iota
	CDI0_3
	CDI1_0
	CDI5_0
	CDI2_0 // GTN: the choices are Auto, 2.0, 1.0 and 0.3 NM
)

func (c CDIScale) nm() float64 {
	switch c {
	case CDI0_3:
		return 0.3
	case CDI1_0:
		return 1.0
	case CDI5_0:
		return 5.0
	case CDI2_0:
		return 2.0
	}
	return math.Inf(1)
}

func (c CDIScale) String() string {
	return [...]string{"Auto", "0.30nm", "1.00nm", "5.00nm", "2.00nm"}[c]
}

// FlightPlan is an ordered list of waypoints. Waypoints loaded from a
// procedure carry a PlanLeg (see Leg).
type FlightPlan struct {
	Waypoints []*navdb.Waypoint
	// Comment is the pilot's one-line name for the plan; empty means the
	// default "FIRST / LAST".
	Comment string

	legs  map[*navdb.Waypoint]*PlanLeg
	procs [3]*ProcRef // by navdb.ProcKind
}

// Clone returns a shallow copy (waypoints are shared, slice is not).
func (fp *FlightPlan) Clone() *FlightPlan {
	if fp == nil {
		return nil
	}
	c := &FlightPlan{Waypoints: append([]*navdb.Waypoint(nil), fp.Waypoints...), Comment: fp.Comment, procs: fp.procs}
	if fp.legs != nil {
		c.legs = make(map[*navdb.Waypoint]*PlanLeg, len(fp.legs))
		for k, v := range fp.legs {
			c.legs[k] = v
		}
	}
	return c
}

// Insert places w before index i (i == len appends). Nothing goes between a
// waypoint and the user hold at it: w goes behind the hold.
func (fp *FlightPlan) Insert(i int, w *navdb.Waypoint) {
	i = fp.insertIndex(i)
	fp.Waypoints = append(fp.Waypoints, nil)
	copy(fp.Waypoints[i+1:], fp.Waypoints[i:])
	fp.Waypoints[i] = w
}

// insertIndex is where Insert puts a waypoint asked for at i.
func (fp *FlightPlan) insertIndex(i int) int {
	i = max(0, min(len(fp.Waypoints), i))
	if fp.HoldAt(i-1) >= 0 {
		i++
	}
	return i
}

// Remove deletes waypoint i, and with it the user hold at it (trainer). Its
// Along Track waypoints stay where they are.
func (fp *FlightPlan) Remove(i int) {
	if i < 0 || i >= len(fp.Waypoints) {
		return
	}
	if j := fp.HoldAt(i); j >= 0 {
		fp.Remove(j)
	}
	delete(fp.legs, fp.Waypoints[i])
	fp.Waypoints = append(fp.Waypoints[:i], fp.Waypoints[i+1:]...)
}

// Invert reverses the plan. Procedures do not invert and are removed.
//
// The pilot's ATK waypoints and holds go too, as on the trainer: they belong
// to the direction the plan was flown in.
func (fp *FlightPlan) Invert() {
	if len(fp.legs) > 0 {
		*fp = *fp.WithoutProcedures()
		fp.Waypoints = slices.DeleteFunc(fp.Waypoints, func(w *navdb.Waypoint) bool {
			return fp.ATK(w) != nil || fp.Leg(w).IsUserHold()
		})
		fp.legs = nil
	}
	fp.procs = [3]*ProcRef{}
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
	if fp != nil && fp.Comment != "" {
		return fp.Comment
	}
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
	// ModeOCN is oceanic. The engine does not enter it yet; a mode read
	// from elsewhere may be it, and it counts as en route.
	ModeOCN Mode = "OCN"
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

	// SteerMag is the course along the desired path at the aircraft's
	// position: DTK on straight legs, the arc tangent during a fly-by turn.
	// An autopilot in NAV/GPSS mode steers this plus a cross-track correction.
	SteerMag  float64
	steerTrue float64
	// SteerXTKNM is the cross-track error from the steering path (positive
	// = right of it). It equals XTKNM except in holds, where the CDI stays
	// on the inbound course but steering follows the racetrack.
	SteerXTKNM float64
	steerXTK   bool
	// SteerRate is the turn rate of the steering path a roll-in time ahead
	// of the aircraft (turnGeom.aheadSecs), degrees per second, positive to
	// the right: the turn an autopilot should be rolling into now, so its
	// bank is the fly-by arc's where the arc starts and level where it
	// ends. An autopilot that waits for SteerMag to turn rolls in late and
	// runs wide of the arc. SteerRateOK is false where the engine does not
	// give it (holds, procedure turns, DME arcs, the turn onto a direct-to).
	SteerRate   float64
	SteerRateOK bool

	// Holding is set while flying a holding pattern (after crossing the
	// fix); HoldTimer is the time since the last abeam / inbound reset,
	// shown on the Default NAV page.
	Holding   bool
	HoldTimer time.Duration

	// GPValid: on an approach with vertical guidance (LPV, L/VNAV,
	// LNAV+V) in approach mode, GPDevFt is the aircraft's height above the
	// final approach path (from State.AltFt), GPFullScaleFt the
	// deviation's full scale and GPAngleDeg the path angle (glidepath).
	// LOI: the GPS position's integrity is not assured for the phase of
	// flight. Downgraded: the approach was downgraded to LNAV for want of
	// integrity (integrity.go).
	LOI        bool
	Downgraded bool

	GPValid       bool
	GPDevFt       float64
	GPFullScaleFt float64
	GPAngleDeg    float64
}

// Engine is the navigation state machine. Not safe for concurrent use.
type Engine struct {
	CDIScale CDIScale
	// HoldCues gives turn advisories into and around a hold, and anticipates
	// the turn onto a teardrop or parallel entry, as the GTN and GNC do
	// (trainer). The GNS and G1000 only name the entry.
	HoldCues bool

	plan      *FlightPlan // active flight plan (may be nil)
	activeIdx int         // index in plan of the active TO waypoint (>=1 when plan navigating)
	planNav   bool        // navigating the plan (vs direct to an off-plan waypoint)

	direct       *navdb.Waypoint // direct-to target, nil if none
	directOrigin geo.LatLon
	dturn        *directTurn // the turn onto the direct-to course, while it is flown
	dhold        *directHold // a hold on a direct-to off the plan (directhold.go)

	// integrity monitoring (integrity.go)
	aprDown  bool     // the approach was downgraded to LNAV
	aprAbort bool     // the approach was aborted: terminal limits
	loi      bool     // integrity is lost for the phase of flight
	msgs     []string // messages posted, until TakeMessages

	ptk       float64   // parallel track offset, NM right (offset.go)
	obs       bool      // OBS mode (course selected by pilot)
	obsCourse float64   // magnetic
	susp      bool      // automatic sequencing suspended
	passedEnd bool      // passed last waypoint -> FROM
	turnStart time.Time // when the turn onto the leg after turnLeg began
	turnLeg   int
	// flown says whether the leg passLeg may sequence by passing its end
	// (mayPass); advanced marks a leg that became active by sequencing.
	flown    bool
	passLeg  [2]geo.LatLon
	advanced bool
	// rollout is the fly-by arc being flown when the waypoint sequenced at
	// its bisector, kept for the second half of the turn. It can't be
	// rebuilt from the plan: after a direct-to the turn was entered from the
	// direct-to origin, not from the previous plan waypoint.
	rollout     *turnGeom
	rolloutPlan *FlightPlan
	rolloutNext *navdb.Waypoint // the active waypoint the arc turns onto

	// procedures
	vtf            bool        // approach activated with vectors to final
	aprActivations int         // Activate Approach / VTF count (FinalApproach)
	aprMode        bool        // approach CDI scaling engaged
	atMAP          bool        // passed the MAP, suspended there
	seenIdx        int         // active index when legStart was taken
	seenPlan       *FlightPlan //
	legStart       geo.LatLon  // where the active leg was started (DF, heading legs)
	hasLegStart    bool
	holdLaps       int
	holdWasTo      bool
	legStartTime   time.Time
	// holding pattern state (hold.go)
	holdEntered  bool
	holdTimer    time.Time
	holdPhaseOut bool // true from the inbound turn until abeam the fix outbound
	holdPrevX    float64
	holdLeaving  bool   // on the way out to the next leg
	holdEntry    string // the entry being flown, "" for a direct one or once it is over
	holdProg     int    // how far along the entry's path, an index into it
	holdSeq      bool   // the hold became active by sequencing

	last    State
	lastFix geo.LatLon // the last valid position, zero for none yet
	sol     Solution
}

// New returns an idle engine.
func New() *Engine { return &Engine{seenIdx: -2} }

// resetProc clears per-activation procedure state.
func (e *Engine) resetProc() {
	e.vtf, e.aprMode, e.atMAP = false, false, false
	e.aprDown, e.aprAbort = false, false // a new approach is checked again
}

// Plan returns the active flight plan (nil if none). Callers may edit it and
// then call PlanChanged.
func (e *Engine) Plan() *FlightPlan { return e.plan }

// DrawFrom returns the plan index of the first leg the maps draw: the leg
// ending at that waypoint and every leg after it. A Garmin pilot's guide
// says "active and upcoming flight plan legs are displayed on maps"
// (190-03123-01, Flight Plan Navigation Indications), so:
//
//   - flying the plan, the active leg and the legs after it;
//   - direct to a waypoint of the plan, the legs after that waypoint: the
//     direct-to course is the active leg, and the legs before the waypoint
//     were flown or are bypassed;
//   - not flying the plan (a direct-to off it, or nothing active), every
//     leg: none of it is behind the aircraft.
//
// Legs already flown are not drawn. They used to stay on the map for the
// rest of the flight, beside the course being flown.
func (e *Engine) DrawFrom() int {
	if e.plan == nil || !e.planNav {
		return 1
	}
	if e.direct != nil {
		return e.activeIdx + 1
	}
	return max(1, e.activeIdx)
}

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
	e.ptk = 0
	e.passedEnd = false
	e.obs = false
	e.susp = false
	e.resetProc()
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
	e.ptk = 0
	e.resetProc()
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
	if !e.planNav && e.direct != nil {
		// a direct-to set before its waypoint was in the plan (Direct-To the
		// airport, then load its approach): it is now a plan waypoint, so
		// the plan continues after it
		for i, w := range e.plan.Waypoints {
			if w == e.direct {
				e.planNav, e.activeIdx = true, i
				return
			}
		}
	}
	if e.activeIdx >= n {
		e.activeIdx = n - 1
	}
	if e.activeIdx < 1 && !(e.direct != nil && e.plan.Waypoints[e.activeIdx] == e.direct) {
		e.activeIdx = 1
	}
}

// InsertWaypoint inserts w before plan index i, creating the plan if needed,
// and keeps the active leg on the same waypoints.
func (e *Engine) InsertWaypoint(i int, w *navdb.Waypoint) {
	if e.plan == nil {
		e.plan = &FlightPlan{}
	}
	e.insertPlain(e.plan.insertIndex(i), w)
	e.PlanChanged()
}

// RemoveWaypoint deletes plan waypoint i. Removing the active TO waypoint
// makes the following waypoint active.
func (e *Engine) RemoveWaypoint(i int) {
	if e.plan == nil || i < 0 || i >= len(e.plan.Waypoints) {
		return
	}
	removed := e.plan.Waypoints[i]
	if l := e.activeLeg(); l.IsUserHold() && (i == e.activeIdx || e.plan.HoldAt(i) == e.activeIdx) {
		e.susp = false // the hold being flown goes, and its suspension
	}
	if j := e.plan.HoldAt(i); j >= 0 {
		if e.direct == e.plan.Waypoints[j] {
			e.direct = nil
		}
		if e.planNav && j < e.activeIdx {
			e.activeIdx--
		}
	}
	e.plan.Remove(i) // with its hold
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
	e.susp = false
	e.passLeg, e.advanced = [2]geo.LatLon{}, false // the pilot's choice: mayPass starts again
	e.resetProc()
}

// DirectTo starts direct navigation from the present position to w. If w is in
// the active plan, plan navigation continues after it.
func (e *Engine) DirectTo(w *navdb.Waypoint) {
	if w == nil {
		return
	}
	e.direct, e.dhold = w, nil
	e.directOrigin = e.last.Pos
	// tracking away from the waypoint: the course starts where the turn
	// onto it can end, and roll steering flies the turn (directturn.go)
	if e.dturn = newDirectTurn(e.last, w); e.dturn != nil {
		e.directOrigin = e.dturn.end
	}
	e.passedEnd = false
	e.obs = false
	e.susp = false
	e.resetProc()
	e.planNav = false
	if i := e.planIndex(w); i >= 0 {
		e.planNav = true
		e.activeIdx = i
	}
}

// planIndex is the index of w in the active plan, or -1. A waypoint that is
// not the plan's own but has its ident and position also counts: the same
// fix found again in the database (typed on the Direct-To keypad) or from a
// crossfilled plan, whose procedure waypoints are built after the direct-to
// is resolved. Going direct to it must still continue the plan, with turn
// anticipation onto the next leg; as an off-plan waypoint the turn would
// only start at the fix.
func (e *Engine) planIndex(w *navdb.Waypoint) int {
	if e.plan == nil {
		return -1
	}
	for i, pw := range e.plan.Waypoints {
		if pw == w {
			return i
		}
	}
	for i, pw := range e.plan.Waypoints {
		if strings.EqualFold(pw.Ident, w.Ident) && geo.Distance(pw.Pos, w.Pos) < 0.01 {
			return i
		}
	}
	return -1
}

// DirectToCourse is a direct-to w flown on a selected course (the
// Direct-To page CRS field, degrees true): the course line through w on
// crsTrue, starting behind the aircraft's distance from w, so the CDI shows
// the cross-track from that line.
func (e *Engine) DirectToCourse(w *navdb.Waypoint, crsTrue float64) {
	if w == nil {
		return
	}
	e.DirectTo(w)
	dist := geo.Distance(e.last.Pos, w.Pos)
	if dist < 1 {
		dist = 1
	}
	back := crsTrue + 180
	o := geo.Destination(w.Pos, back, dist)
	for i := 0; i < 4; i++ { // initial course o -> w == crsTrue
		back -= geo.Norm180(geo.Bearing(o, w.Pos) - crsTrue)
		o = geo.Destination(w.Pos, back, dist)
	}
	e.directOrigin = o
	e.dturn = nil // the pilot chose the course: no arc onto another
}

// CancelDirect removes direct-to navigation, resuming the plan if any
// "along the closest leg" (guide, Direct-To options).
func (e *Engine) CancelDirect() {
	e.direct = nil
	e.ptk = 0
	if e.plan != nil && len(e.plan.Waypoints) >= 2 {
		e.planNav = true
		e.resetProc()
		e.susp, e.passedEnd = false, false
		if e.last.Valid {
			e.activeIdx = e.plan.ClosestLeg(e.last.Pos)
		}
		if e.activeIdx < 1 {
			e.activeIdx = 1
		}
	}
}

// ClosestLeg returns the index of the waypoint ending the plan leg nearest
// to p (distance to the leg segment); 1 for a plan of fewer than two legs.
func (fp *FlightPlan) ClosestLeg(p geo.LatLon) int {
	best, bestD := 1, math.Inf(1)
	for i := 1; i < len(fp.Waypoints); i++ {
		_, d, _ := segmentClosest(fp.Waypoints[i-1].Pos, fp.Waypoints[i].Pos, p)
		if d < bestD-1e-9 {
			best, bestD = i, d
		}
	}
	return best
}

// segmentClosest returns the point of the great-circle segment a-b nearest
// to p, its distance from p, and whether it lies strictly between a and b.
func segmentClosest(a, b, p geo.LatLon) (geo.LatLon, float64, bool) {
	l := geo.Distance(a, b)
	if l < 1e-6 {
		return a, geo.Distance(a, p), false
	}
	atk := geo.AlongTrack(a, b, p)
	switch {
	case atk <= 0:
		return a, geo.Distance(a, p), false
	case atk >= l:
		return b, geo.Distance(b, p), false
	}
	q := geo.Destination(a, geo.Bearing(a, b), atk)
	return q, geo.Distance(q, p), true
}

// PressOBS toggles OBS mode (or SUSP release), as the OBS key does.
//
// In a hold the GTN's key only suspends and resumes sequencing: resumed, the
// hold is flown round to the fix and the plan goes on from there, with the
// turn onto the next leg anticipated (trainer; Exit Hold does the same).
func (e *Engine) PressOBS() {
	if o := e.offHold(); o != nil {
		o.PressOBS()
		e.susp, e.obs, e.obsCourse = o.susp, o.obs, o.obsCourse
		return
	}
	if e.HoldCues && e.InHold() {
		e.susp = !e.susp
		return
	}
	if e.susp {
		// Releasing SUSP on a manual leg, a manual hold or at the MAP
		// sequences to the next leg (the missed approach at the MAP).
		e.susp = false
		if l := e.activeLeg(); l != nil && (e.atMAP || l.courseLeg() || l.IsHold()) &&
			e.activeIdx+1 < len(e.plan.Waypoints) {
			e.advance()
		}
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
func (e *Engine) SetOBSCourse(magDeg float64) {
	e.obsCourse = geo.Norm360(magDeg)
	if o := e.offHold(); o != nil {
		o.obsCourse = e.obsCourse
	}
}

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
	if l := e.plan.Leg(e.plan.Waypoints[e.activeIdx]); e.vtf && l != nil && l.FAF {
		return e.legFrom(e.activeIdx), "VTF" // shown on the active leg
	}
	return e.legFrom(e.activeIdx), w.Ident
}

func toMag(trueDeg, magVar float64) float64 { return geo.Norm360(trueDeg - magVar) }

// Update recomputes the solution for a new aircraft state and performs
// waypoint sequencing.
func (e *Engine) Update(s State) Solution {
	e.last = s
	if s.Valid {
		e.lastFix = s.Pos
	}
	if o := e.offHold(); o != nil {
		e.sol = e.updateOffHold(s, o)
		return e.sol
	}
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

	e.trackActive(s)
	from, fromIdent := e.legOrigin()
	sol.Active = true
	sol.ToWaypoint = to
	sol.ToIdent = to.Ident
	sol.FromIdent = fromIdent
	sol.DirectTo = e.direct != nil
	pl := e.activeLeg()

	// OBS mode replaces the leg with a course through the TO waypoint.
	if e.obs {
		crsTrue := geo.Norm360(e.obsCourse + s.MagVar)
		from = geo.Destination(to.Pos, crsTrue+180, 100)
		sol.OBSAnnun = "OBS"
		sol.OBSCourse = e.obsCourse
	} else if e.susp {
		sol.OBSAnnun = "SUSP"
	}

	// Course legs (heading/course to altitude, manual, intercept) have no
	// fix at their end: guidance is along the course from where they began.
	toPos := to.Pos
	courseLeg := pl != nil && !e.obs && pl.courseLeg() && pl.HasCourse
	if courseLeg {
		toPos = geo.Destination(from, pl.Course, 30)
	}

	legLen := geo.Distance(from, toPos)
	sol.BRGMag = toMag(geo.Bearing(s.Pos, to.Pos), s.MagVar)
	sol.DISNM = geo.Distance(s.Pos, to.Pos)

	var dtkTrue float64
	if legLen < 0.01 {
		dtkTrue = geo.Bearing(s.Pos, toPos)
		sol.XTKNM = 0
	} else {
		atk := geo.AlongTrack(from, toPos, s.Pos)
		abeam := geo.Destination(from, geo.Bearing(from, toPos), atk)
		if atk < legLen-0.05 {
			dtkTrue = geo.Bearing(abeam, toPos)
		} else {
			// at/past the waypoint: course continues beyond it
			dtkTrue = geo.Norm360(geo.Bearing(toPos, from) + 180)
		}
		sol.XTKNM = geo.CrossTrack(from, toPos, s.Pos)
	}
	arc := pl != nil && pl.Arc && !e.obs
	arcRem := 0.0
	if arc {
		sol.XTKNM, dtkTrue, arcRem = arcTrack(pl, s.Pos, to.Pos)
	}
	if e.obs {
		dtkTrue = geo.Norm360(e.obsCourse + s.MagVar)
	}
	sol.DTKMag = toMag(dtkTrue, s.MagVar)
	sol.TKE = geo.Norm180(s.TrackTrue - dtkTrue)

	// TO/FROM: are we before or past the waypoint along the course?
	switch {
	case courseLeg:
		// distance is FROM where the leg began
		sol.ToFrom = "FROM"
		sol.DISNM = geo.Distance(from, s.Pos)
	case arc:
		sol.ToFrom = "TO"
		if arcRem <= 0 {
			sol.ToFrom = "FROM"
		} else {
			// distance along the path: onto the arc, then round it (trainer:
			// 6.16 NM at D178N, 2 NM inside a 4.2 NM arc of 16 DME)
			sol.DISNM = arcRem + math.Abs(sol.XTKNM)
		}
	case math.Abs(geo.Norm180(geo.Bearing(s.Pos, to.Pos)-dtkTrue)) <= 90:
		sol.ToFrom = "TO"
	default:
		sol.ToFrom = "FROM"
	}

	// Destination distance along the remaining plan.
	sol.DestDISNM = sol.DISNM
	if e.planNav && e.plan != nil {
		sol.DestDISNM += e.plan.Distance(e.activeIdx, len(e.plan.Waypoints)-1)
	}
	if s.GSKt > 30 {
		sol.ETE = time.Duration(sol.DISNM / s.GSKt * float64(time.Hour))
		sol.DestETE = time.Duration(sol.DestDISNM / s.GSKt * float64(time.Hour))
		if !s.Time.IsZero() {
			sol.ETA = s.Time.Add(sol.ETE)
			sol.DestETA = s.Time.Add(sol.DestETE)
		}
	}

	// Turn anticipation and sequencing (may replace XTK/DTK with arc guidance).
	sol.steerTrue = dtkTrue
	solIdx := e.activeIdx
	if !e.procStep(s, &sol, pl, to) {
		sol.SteerRateOK = true // a straight leg, unless applyTurn finds a turn
		e.applyTurn(s, &sol, from, to, legLen)
	}
	if e.susp && !e.obs {
		sol.OBSAnnun = "SUSP" // may have been set while sequencing
	} else if sol.OBSAnnun == "SUSP" {
		sol.OBSAnnun = ""
	}
	e.steerDirectTurn(s, &sol)
	sol.SteerMag = toMag(sol.steerTrue, s.MagVar)
	if !sol.steerXTK {
		sol.SteerXTKNM = sol.XTKNM
	}
	e.applyPTK(s, &sol, from, to)

	// Flight phase / CDI scaling.
	if m, full, ok := e.approachScale(s, &sol, solIdx); ok {
		sol.Mode, sol.CDIScaleNM = m, full
	} else {
		sol.Mode = e.phase(s)
		full := e.termScale(s)
		if sol.Mode == ModeDPRT {
			full = 0.3
		}
		if e.CDIScale != CDIAuto {
			full = math.Min(full, e.CDIScale.nm())
		}
		sol.CDIScaleNM = full
	}
	sol.CDI = math.Max(-1, math.Min(1, -sol.XTKNM/sol.CDIScaleNM))
	e.monitorIntegrity(s, &sol)
	e.glidepath(s, &sol, solIdx)
	return sol
}

// endpoints returns the plan's departure and destination airports (or
// first/last waypoints), taking loaded procedures into account.
func (fp *FlightPlan) endpoints() (dep, dst *navdb.Waypoint) {
	dep = fp.Waypoints[0]
	dst = fp.Waypoints[len(fp.Waypoints)-1]
	if r := fp.procs[navdb.Departure]; r != nil {
		dep = r.Proc.Airport
	}
	if r := fp.procs[navdb.Approach]; r != nil {
		dst = r.Proc.Airport
	} else if r := fp.procs[navdb.Arrival]; r != nil {
		dst = r.Proc.Airport
	}
	return
}

// termScale is the automatic en-route/terminal CDI full scale. Guide (AUX
// Setup 1, CDI / Alarms): "Within 31 NM of your destination airport, the
// CDI scale gradually ramps down to 1.0 NM (terminal area). Likewise, when
// leaving your departure airport the CDI scale is set to 1.0 NM and
// gradually ramps up to 2 NM beyond 30 NM." We ramp linearly over the mile
// between 30 and 31 NM.
func (e *Engine) termScale(s State) float64 {
	ramp := func(d float64) float64 { return 1 + math.Max(0, math.Min(1, d-30)) }
	full := 2.0
	if l := e.curLeg(); l != nil && (l.Seg == SegArrival || l.Seg == SegDeparture) {
		return 1.0
	}
	if e.plan != nil && len(e.plan.Waypoints) > 0 {
		dep, dst := e.plan.endpoints()
		if dst.Kind == navdb.Airport {
			full = math.Min(full, ramp(geo.Distance(s.Pos, dst.Pos)))
		}
		if dep.Kind == navdb.Airport {
			full = math.Min(full, ramp(geo.Distance(s.Pos, dep.Pos)))
		}
	}
	if e.direct != nil && e.direct.Kind == navdb.Airport {
		full = math.Min(full, ramp(geo.Distance(s.Pos, e.direct.Pos)))
	}
	return full
}

func (e *Engine) phase(s State) Mode {
	// On a departure procedure within 30 NM of the departure airport the
	// unit is in DPRT (0.3 NM); further out, and on an arrival, in terminal
	// mode (approach legs use the 31 NM rule below).
	if l := e.curLeg(); l != nil && (l.Seg == SegArrival || l.Seg == SegDeparture) {
		if l.Seg == SegDeparture && l.Proc != nil && l.Proc.Airport != nil &&
			geo.Distance(s.Pos, l.Proc.Airport.Pos) <= 30 {
			return ModeDPRT
		}
		return ModeTERM
	}
	if e.plan != nil && len(e.plan.Waypoints) > 0 {
		dep, dst := e.plan.endpoints()
		if dst.Kind == navdb.Airport && geo.Distance(s.Pos, dst.Pos) <= 31 {
			return ModeTERM
		}
		// Within 30 NM of the departure airport stays TERM on any leg: the
		// trainer kept TERM after sequencing YSCN (still 16 NM from YSBK)
		// although YWOL was then 32 NM away.
		if dep.Kind == navdb.Airport && geo.Distance(s.Pos, dep.Pos) <= 30 {
			return ModeTERM
		}
	}
	if e.direct != nil && e.direct.Kind == navdb.Airport && geo.Distance(s.Pos, e.direct.Pos) <= 31 {
		return ModeTERM
	}
	return ModeENR
}
