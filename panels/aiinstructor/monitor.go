package aiinstructor

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/irai/fshub/gns/geo"
)

// State is what the monitor knows about the aircraft and the cockpit at
// one moment, as read from the bus.
type State struct {
	// Valid is false until the bus has a position.
	Valid                       bool
	Pos                         geo.LatLon
	AltFt, VSFPM, IASKt, MagVar float64
	// HaveAtt: HdgMag (magnetic heading) and BankDeg are known.
	HaveAtt         bool
	HdgMag, BankDeg float64
	// BaroHPa is the altimeter setting, or 0 when the bus has none.
	BaroHPa float64
	// Com1 is the active COM 1 frequency and Squawk the transponder code,
	// as text; empty when the bus has none.
	Com1, Squawk string
	// Plans are the waypoint idents of each flight plan in the cockpit: the
	// navigators' and the simulator's own.
	Plans [][]string
	// Leg is the navigator's active leg, for a step that follows the plan.
	Leg PlanLeg
	// GSKt is the ground speed, 0 when unknown.
	GSKt float64
	// Nav is what the navigator says of its active leg (NAV_SOLUTION).
	Nav NavState
}

// NavState is the navigator's solution: the waypoint it flies to, the
// distance to it, and its CDI phase ("ENR", "TERM", "LPV", ...).
type NavState struct {
	Valid bool
	To    string
	DisNM float64
	Phase string
}

// Resolver finds a waypoint's position, the nearest to near when several
// share the ident.
type Resolver func(ident string, near geo.LatLon) (geo.LatLon, bool)

// Event is one line of the instructor's feed: a call to make, what ATC
// says, or a correction.
type Event struct {
	At   time.Time `json:"at"`
	Who  string    `json:"who"`            // WhoYou, WhoATC, WhoInstructor
	Kind string    `json:"kind,omitempty"` // a finding's kind, or "" for a scripted line
	Text string    `json:"text"`
}

// The kinds of finding.
const (
	KindAltitude = "altitude"
	KindMinimum  = "minimum"
	KindTrack    = "track"
	KindCom      = "com"
	KindSquawk   = "squawk"
	KindMaximum  = "maximum"
	KindPath     = "path"
	KindHeading  = "heading"
	KindSpeed    = "speed"
	KindBank     = "bank"
	KindSink     = "sink"
	KindQNH      = "qnh"
	// KindCrossing is a fix of a plate crossed outside its altitudes. It
	// is said once, as the fix is passed, and is never in effect.
	KindCrossing = "crossing"
)

// kinds is every kind of finding, in the order the page shows them.
var kinds = []string{KindMinimum, KindSink, KindSpeed, KindAltitude, KindMaximum, KindPath, KindTrack, KindHeading, KindBank,
	KindCom, KindSquawk, KindQNH, KindCrossing}

// Gauge is how far the aircraft is from one thing the step holds it to,
// for the page to draw: the student sees a deviation grow before it is a
// finding.
type Gauge struct {
	Kind  string `json:"kind"`
	Label string `json:"label"`
	// Value is the deviation and Limit the tolerance, both in Unit. A
	// positive Value is high, right of track, or right of the heading.
	Value float64 `json:"value"`
	Limit float64 `json:"limit"`
	Unit  string  `json:"unit"`
}

// Finding is something the student is doing wrong now.
type Finding struct {
	Kind string `json:"kind"`
	Text string `json:"text"`
	// Urgent findings are safety matters: said at once and shown in red.
	Urgent bool `json:"urgent,omitempty"`
}

// How long a deviation must last before it is a finding, so a bump or a
// turn onto a leg is not called out.
const (
	altHold   = 5 * time.Second
	trackHold = 10 * time.Second
	// noProgress is how long an aircraft that has not reached its cleared
	// altitude may fail to climb or descend toward it, and progressFPM the
	// least vertical speed that counts as on the way.
	noProgress  = 15 * time.Second
	progressFPM = 200.0
	reachedNM   = 1.0
	// levelFPM is the vertical speed below which an aircraft within the
	// tolerance of its cleared altitude has levelled off there.
	levelFPM = 300.0
	// hdgTurn is how long the student has to turn onto an assigned heading
	// (a half turn at rate one takes a minute), and hdgHold how long the
	// aircraft may be off it afterwards.
	hdgTurn = 90 * time.Second
	hdgHold = 10 * time.Second
	// limitHold is how long a speed, bank or sink limit may be exceeded: a
	// gust is not a finding.
	limitHold = 3 * time.Second
	// flyingKt: below this the aircraft is not flying, and the minimum
	// speed is not checked.
	flyingKt = 30.0
	// qnhTolHPa is how far the altimeter setting may be from the lesson's.
	qnhTolHPa = 1.0
	// levelSettle is how long an aircraft holding a level of its own
	// choosing must be level before that is its level, and levelLeave how
	// long it must climb or descend at levelFPM or more to leave it.
	levelSettle = 20 * time.Second
	levelLeave  = 5 * time.Second
	// levelRound: a level of the student's choosing is rounded to it.
	levelRound = 100.0
	ftPerNM    = 6076.12
)

// find is the life of one finding.
type find struct {
	since time.Time // when the condition began
	said  time.Time // when it was last said; zero: not yet a finding
	f     Finding
}

// Monitor runs a lesson: it follows the steps and compares the aircraft
// with what the current step asks. It is not safe for concurrent use; the
// panel holds its mutex.
//
// The monitor decides every number it says (altitudes, headings,
// frequencies) from the lesson and the aircraft. A voice in front of it
// only chooses the words.
type Monitor struct {
	L       *Lesson
	resolve Resolver
	// Plates finds the lesson's plates; nil: there are none to be had.
	Plates PlateSource
	plate  *plateRun // the plate of the current step, or nil
	// plateSaid are the plates the student was told can't be had, so each
	// is said once in a lesson, not once in each of its steps
	plateSaid map[string]bool

	part, step int
	entered    bool
	done       bool
	enteredAt  time.Time
	startPos   geo.LatLon
	startAlt   float64
	captured   bool // the cleared altitude has been reached in this step
	onHdg      bool // the assigned heading has been reached in this step
	// for a step that holds the level the student chose: the level (0:
	// none yet), whether the aircraft is climbing or descending, and since
	// when it has been so
	level   float64
	moving  bool
	vsSince time.Time
	finds   map[string]*find
	gauges  []Gauge
	// for the debrief: when the run began and ended, the last tick, and
	// the score of each step flown
	started, ended, last time.Time
	scores               []*StepScore
	scoreAt              map[[2]int]int
	// profiles are the plates flown, for the debrief's graphs, by plate
	// key in profileAt; raisedNow are the findings first said in this
	// tick, to mark on them.
	profiles  []*Profile
	profileAt map[string]int
	raisedNow []Event
	// Raised counts the findings of the run by kind, for the debrief.
	Raised map[string]int
	// Missing are the waypoints of the current step that have no position.
	Missing []string
}

// NewMonitor starts lesson l at its part with index part.
func NewMonitor(l *Lesson, part int, r Resolver) *Monitor {
	if part < 0 || part >= len(l.Parts) {
		part = 0
	}
	return &Monitor{L: l, resolve: r, part: part, finds: map[string]*find{}, Raised: map[string]int{}, scoreAt: map[[2]int]int{},
		plateSaid: map[string]bool{}, profileAt: map[string]int{}}
}

// Done reports whether the lesson has ended.
func (m *Monitor) Done() bool { return m.done }

// Position is the current part and step.
func (m *Monitor) Position() (part, step int) { return m.part, m.step }

// Step is the current step, or nil when the lesson has ended.
func (m *Monitor) Step() *Step {
	if m.done {
		return nil
	}
	return &m.L.Parts[m.part].Steps[m.step]
}

// Next ends the current step: the student's "done", or a skip.
func (m *Monitor) Next() {
	if m.done {
		return
	}
	m.leave()
	if m.step++; m.step >= len(m.L.Parts[m.part].Steps) {
		m.step = 0
		if m.part++; m.part >= len(m.L.Parts) {
			m.part, m.done, m.ended = len(m.L.Parts)-1, true, m.last
			m.step = len(m.L.Parts[m.part].Steps) - 1
		}
	}
}

// Back returns to the previous step, to do it again.
func (m *Monitor) Back() {
	m.leave()
	m.done = false
	if m.step--; m.step < 0 {
		if m.part == 0 {
			m.step = 0
			return
		}
		m.part--
		m.step = len(m.L.Parts[m.part].Steps) - 1
	}
}

func (m *Monitor) leave() {
	m.entered, m.captured, m.onHdg, m.Missing, m.gauges, m.plate = false, false, false, nil, nil, nil
	m.level, m.moving, m.vsSince = 0, false, time.Time{}
	m.finds = map[string]*find{}
}

// Level is the level the student chose and holds in a hold_level step, or
// 0 when there is none yet.
func (m *Monitor) Level() float64 { return m.level }

// planDone reports whether a step that follows the plan has flown it: the
// navigator's leg is on the arrival or the approach, or the aircraft is at
// the plan's last waypoint.
func planDone(s *Step, st State) bool {
	l := st.Leg
	return s.FollowPlan && l.Valid && (l.Phase == PhaseTerminal || l.Last && geo.Distance(st.Pos, l.ToPos) <= reachedNM)
}

// Gauges are the deviations of the last tick.
func (m *Monitor) Gauges() []Gauge { return m.gauges }

// Findings are the findings in effect, urgent first.
func (m *Monitor) Findings() []Finding {
	var out []Finding
	for _, urgent := range []bool{true, false} {
		for _, k := range kinds {
			if f := m.finds[k]; f != nil && !f.said.IsZero() && f.f.Urgent == urgent {
				out = append(out, f.f)
			}
		}
	}
	return out
}

// Tick compares the aircraft with the current step and returns what the
// instructor and ATC say. Call it about once a second.
func (m *Monitor) Tick(now time.Time, st State) []Event {
	if m.done || !st.Valid {
		return nil
	}
	// the time since the last tick, for the debrief; a gap (the simulator
	// paused, the bus lost) is not counted
	dt := 0.0
	if !m.last.IsZero() {
		dt = math.Max(0, math.Min(5, now.Sub(m.last).Seconds()))
	}
	if m.last = now; m.started.IsZero() {
		m.started = now
	}
	var out []Event
	// a step can end the moment it begins (the squawk is already set), so
	// several may pass in one tick; the bound stops a lesson of such steps
	// from running away
	for i := 0; i < 4 && !m.done; i++ {
		s := m.Step()
		if !m.entered {
			out = append(out, m.enter(now, st, s)...)
		}
		// a step on a plate with no condition of its own ends at the
		// plate's last fix
		if (!s.Until.IsZero() && m.met(s.Until, st)) || (s.Until.IsZero() && (m.plate.done() || planDone(s, st))) {
			m.Next()
			continue
		}
		out = append(out, m.check(now, st, s, dt)...)
		return out
	}
	if m.done {
		out = append(out, Event{At: now, Who: WhoInstructor, Text: "Lesson complete. " + m.Debrief(now).Summary})
	}
	return out
}

// enter begins a step: the briefing, then the calls.
func (m *Monitor) enter(now time.Time, st State, s *Step) []Event {
	m.entered, m.enteredAt, m.startPos, m.startAlt = true, now, st.Pos, st.AltFt
	m.captured = s.AltFt > 0 && math.Abs(st.AltFt-s.AltFt) <= m.L.Tolerances.AltFt && math.Abs(st.VSFPM) <= levelFPM
	var out []Event
	if s.Do != "" {
		out = append(out, Event{At: now, Who: WhoInstructor, Text: m.L.Text(s.Do)})
	}
	for _, c := range s.Calls {
		out = append(out, Event{At: now, Who: c.Who, Text: m.L.Text(c.Text)})
	}
	m.Missing = nil
	for _, id := range []string{s.From, s.To, s.Until.Of, s.Until.Reached} {
		if id == "" {
			continue
		}
		if _, ok := m.resolve(id, st.Pos); !ok && !slices.Contains(m.Missing, id) {
			m.Missing = append(m.Missing, id)
		}
	}
	if len(m.Missing) > 0 {
		out = append(out, Event{At: now, Who: WhoInstructor, Text: "I can't find " + strings.Join(m.Missing, ", ") +
			" in the navigation data or your flight plan, so I can't check your track to it."})
	}
	return out
}

// check raises and clears the findings of the step.
func (m *Monitor) check(now time.Time, st State, s *Step, dt float64) []Event {
	tol := m.L.Tolerances
	sc := m.score()
	m.gauges = m.gauges[:0]
	m.raisedNow = m.raisedNow[:0]
	var out []Event
	set := func(kind string, on bool, hold time.Duration, urgent bool, text func() string) {
		f := m.finds[kind]
		if !on {
			if f != nil && !f.said.IsZero() {
				if good := cleared[kind]; good != "" {
					out = append(out, Event{At: now, Who: WhoInstructor, Kind: kind, Text: good})
				}
			}
			delete(m.finds, kind)
			return
		}
		if f == nil {
			f = &find{since: now}
			m.finds[kind] = f
		}
		if now.Sub(f.since) < hold {
			return
		}
		repeat := time.Duration(tol.RepeatSec * float64(time.Second))
		if !f.said.IsZero() && now.Sub(f.said) < repeat {
			f.f.Text = text() // the page shows the latest numbers
			return
		}
		if f.said.IsZero() {
			m.Raised[kind]++
			sc.Count[kind]++
		}
		first := f.said.IsZero()
		f.said, f.f = now, Finding{Kind: kind, Text: text(), Urgent: urgent}
		ev := Event{At: now, Who: WhoInstructor, Kind: kind, Text: f.f.Text}
		out = append(out, ev)
		if first {
			m.raisedNow = append(m.raisedNow, ev)
		}
	}

	// In controlled airspace the pilot flies what ATC cleared; outside it,
	// the flight plan. The instructor says which the aircraft has left.
	auth := m.L.Authority(s)

	// the plate: where the aircraft is on it, and what it asks there
	var pc plateCheck
	if s.Plate != "" {
		out = append(out, m.loadPlate(now, st, s)...)
		var ev []Event
		pc, ev = m.flyPlate(now, st, s, sc)
		out = append(out, ev...)
		m.raisedNow = append(m.raisedNow, ev...) // fixes crossed outside their altitudes
	}

	// below a minimum: at once. The step's own (the MDA) has no tolerance;
	// a plate's segment altitude is flown to the altitude tolerance.
	belowStep := s.MinAltFt > 0 && st.AltFt < s.MinAltFt
	belowPlate := pc.floor > 0 && st.AltFt < pc.floor-tol.AltFt
	set(KindMinimum, belowStep || belowPlate, 0, true, func() string {
		if belowStep {
			return fmt.Sprintf("Below the minimum altitude. Climb immediately to %s.", feet(s.MinAltFt))
		}
		return fmt.Sprintf("Below the plate's altitude: not below %s until %s. Climb immediately to %s.", feet(pc.floor), pc.floorTo, feet(pc.floor))
	})

	// the cleared altitude
	altOn, altHoldFor, altText := false, altHold, ""
	if s.AltFt > 0 {
		err := st.AltFt - s.AltFt
		switch {
		case math.Abs(err) <= tol.AltFt:
			// levelling off, not passing through on the way up or down
			m.captured = m.captured || math.Abs(st.VSFPM) <= levelFPM
		case m.captured:
			sc.MaxAltFt = math.Max(sc.MaxAltFt, math.Abs(err))
			altOn = true
			altText = fmt.Sprintf("Altitude. %s %s. %s to your %s level, %s.", feet(roundTo(math.Abs(err), 10)), highLow(err), climbDescend(err), auth, feet(s.AltFt))
		case (m.startAlt < s.AltFt) == (err > 0):
			// through the level it was climbing or descending to
			altOn = true
			through := "climbed"
			if err < 0 {
				through = "descended"
			}
			altText = fmt.Sprintf("You have %s through your %s level, %s. %s to %s.", through, auth, feet(s.AltFt), climbDescend(err), feet(s.AltFt))
		case (err < 0 && st.VSFPM < progressFPM) || (err > 0 && st.VSFPM > -progressFPM):
			// not on the way to it: level short of it, or going the other way
			altOn, altHoldFor = true, noProgress
			altText = fmt.Sprintf("%s to your %s level, %s.", climbDescend(err), auth, feet(s.AltFt))
		}
	}
	// the level the student chose: taken once level for a while, left by
	// a deliberate climb or descent
	if s.HoldLevel && s.AltFt == 0 {
		moving := math.Abs(st.VSFPM) >= levelFPM
		if moving != m.moving || m.vsSince.IsZero() {
			m.moving, m.vsSince = moving, now
		}
		switch {
		case st.IASKt < flyingKt:
			m.level = 0 // on the ground
		case moving && now.Sub(m.vsSince) >= levelLeave:
			m.level = 0
		case !moving && m.level == 0 && now.Sub(m.vsSince) >= levelSettle:
			m.level = roundTo(st.AltFt, levelRound)
		}
		if m.level > 0 {
			err := st.AltFt - m.level
			if !moving && math.Abs(err) > tol.AltFt {
				sc.MaxAltFt = math.Max(sc.MaxAltFt, math.Abs(err))
				altOn, altHoldFor = true, altHold
				altText = fmt.Sprintf("Altitude. %s %s. %s to %s, the level you were holding.", feet(roundTo(math.Abs(err), 10)), highLow(err), climbDescend(err), feet(m.level))
			}
		}
	}
	set(KindAltitude, altOn, altHoldFor, false, func() string { return altText })
	if s.AltFt > 0 && m.captured {
		m.gauges = append(m.gauges, Gauge{KindAltitude, "Altitude", st.AltFt - s.AltFt, tol.AltFt, "ft"})
	} else if m.level > 0 {
		m.gauges = append(m.gauges, Gauge{KindAltitude, "Level " + feet(m.level), st.AltFt - m.level, tol.AltFt, "ft"})
	}

	// above a maximum: a limit, so no tolerance
	set(KindMaximum, s.MaxAltFt > 0 && st.AltFt > s.MaxAltFt, altHold, false, func() string {
		return fmt.Sprintf("Above the maximum altitude. Descend to %s or below.", feet(s.MaxAltFt))
	})

	// the vertical path: the step's own, or the plate's final approach
	pathErr, pathAlt, pathDist, pathOn, pathTo := 0.0, 0.0, 0.0, false, s.To
	path, pathFrom, pathEnd, havePath := s.Path, geo.LatLon{}, geo.LatLon{}, false
	if !s.Path.IsZero() {
		if pathEnd, havePath = m.resolve(s.To, st.Pos); havePath && path.AngleDeg == 0 {
			pathFrom, havePath = m.resolve(s.From, pathEnd)
		}
	} else if pc.pathOK {
		path, pathEnd, pathTo, havePath = pc.path, pc.pathTo.Pos, pc.pathTo.Ident, true
	}
	pathLim := 0.0
	if havePath {
		pathLim = tol.PathFt
		if path.TolFt > 0 {
			pathLim = path.TolFt
		}
		pathAlt, pathDist = pathAltAt(path, pathFrom, pathEnd, st.Pos)
		pathErr = st.AltFt - pathAlt
		pathOn = math.Abs(pathErr) > pathLim
		sc.MaxPathFt = math.Max(sc.MaxPathFt, math.Abs(pathErr))
		m.gauges = append(m.gauges, Gauge{KindPath, "Descent path", pathErr, pathLim, "ft"})
	}
	set(KindPath, pathOn, altHold, false, func() string {
		fix := "Reduce your rate of descent."
		if pathErr > 0 {
			fix = "Increase your rate of descent."
		}
		return fmt.Sprintf("Descent path. %s %s at %.1f miles from %s; you should be at %s. %s",
			feet(roundTo(math.Abs(pathErr), 10)), highLow(pathErr), pathDist, pathTo, feet(roundTo(pathAlt, 10)), fix)
	})

	// the track: the step's leg, or the plate's
	xtk, hdg, trackOn := 0.0, 0.0, false
	trackName := "your " + auth + " track"
	leg := func(from, to geo.LatLon, limit float64) {
		trackOn = math.Abs(xtk) > limit
		sc.MaxTrackNM = math.Max(sc.MaxTrackNM, math.Abs(xtk))
		m.gauges = append(m.gauges, Gauge{KindTrack, "Track", xtk, limit, "NM"})
		// intercept at 30 degrees, 45 when well off; right of course
		// (positive) turns left
		cut := 30.0
		if math.Abs(xtk) > 3*limit {
			cut = 45
		}
		if xtk > 0 {
			cut = -cut
		}
		hdg = geo.Norm360(geo.Bearing(from, to) + cut - st.MagVar)
	}
	if pc.trackOK {
		xtk, trackName = pc.xtk, "the plate's track, "+pc.from.Ident+" to "+pc.to.Ident
		leg(pc.from.Pos, pc.to.Pos, pc.limit)
	} else if pl := st.Leg; s.FollowPlan {
		// the navigator's active leg, once flying: on the ground the
		// aircraft taxis where it must
		if pl.Valid && pl.HaveFrom && st.IASKt >= flyingKt && geo.Distance(pl.FromPos, pl.ToPos) > 1 {
			limit := tol.TrackNM
			if s.TrackNM > 0 {
				limit = s.TrackNM
			}
			xtk, trackName = geo.CrossTrack(pl.FromPos, pl.ToPos, st.Pos), "the flight plan's track, "+pl.From+" to "+pl.To
			leg(pl.FromPos, pl.ToPos, limit)
		}
	} else if s.To != "" {
		if to, ok := m.resolve(s.To, st.Pos); ok {
			from, haveFrom := m.startPos, true
			if s.From != "" {
				from, haveFrom = m.resolve(s.From, to)
			}
			if haveFrom && geo.Distance(from, to) > 1 {
				limit := tol.TrackNM
				if s.TrackNM > 0 {
					limit = s.TrackNM
				}
				xtk = geo.CrossTrack(from, to, st.Pos)
				leg(from, to, limit)
			}
		}
	}
	set(KindTrack, trackOn, trackHold, false, func() string {
		side, turn := "left", "right"
		if xtk > 0 {
			side, turn = "right", "left"
		}
		return fmt.Sprintf("You are %.1f miles %s of %s. Turn %s heading %03.0f to intercept.", math.Abs(xtk), side, trackName, turn, roundTo(hdg, 5))
	})

	// the frequency and the squawk, once the student has had time
	settled := now.Sub(m.enteredAt) >= time.Duration(tol.SettleSec*float64(time.Second))
	f := m.L.Frequencies[s.Com]
	set(KindCom, settled && f.MHz != "" && st.Com1 != "" && !sameFreq(st.Com1, f.MHz), 0, false, func() string {
		return fmt.Sprintf("You are on %s. %s is %s.", st.Com1, f.Name, f.MHz)
	})
	set(KindSquawk, settled && s.Squawk && m.L.Squawk != "" && st.Squawk != "" && !sameCode(st.Squawk, m.L.Squawk), 0, false, func() string {
		return "Check your squawk: " + m.L.Squawk + "."
	})
	qnh := m.L.QNHFor(s)
	set(KindQNH, settled && qnh != 0 && st.BaroHPa != 0 && math.Abs(st.BaroHPa-qnh) > qnhTolHPa, 0, false, func() string {
		return fmt.Sprintf("Check your altimeter setting. You have %.0f; the QNH is %.0f.", st.BaroHPa, qnh)
	})

	// an assigned heading: time to turn onto it, then held to it
	hdgErr, hdgOn, hdgFor := 0.0, false, hdgHold
	if s.HdgDeg > 0 && st.HaveAtt {
		hdgErr = math.Mod(st.HdgMag-s.HdgDeg+540, 360) - 180
		switch {
		case math.Abs(hdgErr) <= tol.HdgDeg:
			m.onHdg = true
		case m.onHdg:
			hdgOn = true
		default:
			hdgOn, hdgFor = true, hdgTurn
		}
		if m.onHdg {
			m.gauges = append(m.gauges, Gauge{KindHeading, "Heading", hdgErr, tol.HdgDeg, "°"})
		}
	}
	set(KindHeading, hdgOn, hdgFor, false, func() string {
		turn, word := "right", "planned"
		if hdgErr > 0 {
			turn = "left"
		}
		if auth == "cleared" {
			word = "assigned"
		}
		return fmt.Sprintf("Heading. You are on %03.0f; your %s heading is %03.0f. Turn %s.", hdg360(st.HdgMag), word, s.HdgDeg, turn)
	})

	// the limits: speed, bank and rate of descent
	lim := m.L.LimitsFor(s)
	slow := lim.IASMinKt > 0 && st.IASKt >= flyingKt && st.IASKt < lim.IASMinKt
	fast := lim.IASMaxKt > 0 && st.IASKt > lim.IASMaxKt
	set(KindSpeed, slow || fast, limitHold, slow, func() string {
		if slow {
			return fmt.Sprintf("Airspeed. %.0f knots; not below %.0f. Lower the nose and add power.", st.IASKt, lim.IASMinKt)
		}
		return fmt.Sprintf("Airspeed. %.0f knots; not above %.0f. Reduce power.", st.IASKt, lim.IASMaxKt)
	})
	set(KindBank, lim.BankMaxDeg > 0 && st.HaveAtt && math.Abs(st.BankDeg) > lim.BankMaxDeg, limitHold, false, func() string {
		return fmt.Sprintf("Bank angle. %.0f degrees; no more than %.0f.", math.Abs(st.BankDeg), lim.BankMaxDeg)
	})
	set(KindSink, lim.SinkMaxFPM > 0 && st.VSFPM < -lim.SinkMaxFPM, limitHold, true, func() string {
		return fmt.Sprintf("Sink rate. %.0f feet per minute down; no more than %.0f. Reduce your rate of descent.", roundTo(-st.VSFPM, 50), lim.SinkMaxFPM)
	})

	// the debrief: the time flown in this step, and the time with a finding
	sc.Seconds += dt
	off := false
	for k, f := range m.finds {
		if !f.said.IsZero() {
			sc.Out[k] += dt
			off = true
		}
	}
	if off {
		sc.OutSeconds += dt
	}

	// the plate's record, for the graphs of the debrief
	if r := m.plate; r != nil && r.prof != nil && r.d != nil {
		floor := math.Max(s.MinAltFt, pc.floor)
		pt := ProfilePoint{Run: r.run, AltFt: st.AltFt, FloorFt: floor}
		if pc.trackOK {
			pt.Xtk, pt.XtkLim = pc.xtk, pc.limit
			if trackOn {
				pt.Off = append(pt.Off, KindTrack)
			}
		}
		if havePath {
			pt.PathFt, pt.PathLim = pathAlt, pathLim
			if pathOn {
				pt.Off = append(pt.Off, KindPath)
			}
		}
		if belowStep || belowPlate {
			pt.Off = append(pt.Off, KindMinimum)
		}
		for _, k := range kinds {
			if f := m.finds[k]; f != nil && !f.said.IsZero() {
				pt.Out = append(pt.Out, k)
			}
		}
		r.prof.add(now.Sub(m.started).Seconds(), r.d.base+r.to, st.Pos, pt, m.raisedNow)
	}
	return out
}

// pathAltAt is the altitude of vertical path p where the aircraft is, and
// the distance to the path's end. from is used only by a path with no
// angle.
func pathAltAt(p Path, from, to, pos geo.LatLon) (alt, dist float64) {
	dist = geo.Distance(pos, to)
	if p.AngleDeg > 0 {
		alt = p.ToAltFt + dist*ftPerNM*math.Tan(p.AngleDeg*math.Pi/180)
		if p.FromAltFt > 0 && alt > p.FromAltFt {
			alt = p.FromAltFt // level until the path comes down to it
		}
		return alt, dist
	}
	total := geo.Distance(from, to)
	if total <= 0 {
		return p.ToAltFt, dist
	}
	frac := math.Max(0, math.Min(1, dist/total))
	return p.ToAltFt + frac*(p.FromAltFt-p.ToAltFt), dist
}

// hdg360 is a heading as pilots say it: 360, never 000.
func hdg360(h float64) float64 {
	if h = math.Round(geo.Norm360(h)); h == 0 || h == 360 {
		return 360
	}
	return h
}

// cleared is what the instructor says when a finding ends.
var cleared = map[string]string{
	KindAltitude: "Good, back on altitude.",
	KindTrack:    "Good, back on track.",
	KindMinimum:  "Above the minimum.",
	KindPath:     "Good, back on the path.",
	KindHeading:  "Good, on heading.",
	KindSpeed:    "Good, speed is back in limits.",
}

// met reports whether a step's end condition holds. What can't be known
// (a waypoint with no position, a frequency the lesson lacks) does not
// hold: the student moves on with Next.
func (m *Monitor) met(c Cond, st State) bool {
	near := func(id string) (float64, bool) {
		p, ok := m.resolve(id, st.Pos)
		if !ok {
			return 0, false
		}
		return geo.Distance(st.Pos, p), true
	}
	if c.AltAbove != 0 && st.AltFt < c.AltAbove {
		return false
	}
	if c.AltBelow != 0 && st.AltFt > c.AltBelow {
		return false
	}
	if c.IASAbove != 0 && st.IASKt < c.IASAbove {
		return false
	}
	if c.IASBelow != 0 && st.IASKt > c.IASBelow {
		return false
	}
	if c.WithinNM != 0 {
		if d, ok := near(c.Of); !ok || d > c.WithinNM {
			return false
		}
	}
	if c.BeyondNM != 0 {
		if d, ok := near(c.Of); !ok || d < c.BeyondNM {
			return false
		}
	}
	if c.Reached != "" {
		if d, ok := near(c.Reached); !ok || d > reachedNM {
			return false
		}
	}
	if c.Com != "" {
		if f := m.L.Frequencies[c.Com]; f.MHz == "" || !sameFreq(st.Com1, f.MHz) {
			return false
		}
	}
	if c.Squawk && (m.L.Squawk == "" || !sameCode(st.Squawk, m.L.Squawk)) {
		return false
	}
	if len(c.PlanHas) > 0 {
		ok := false
		for _, p := range st.Plans {
			ok = ok || inOrder(p, c.PlanHas)
		}
		if !ok {
			return false
		}
	}
	return true
}

// Ends says in words what ends the step, for the page.
func (m *Monitor) Ends(c Cond) string {
	var parts []string
	add := func(format string, a ...any) { parts = append(parts, fmt.Sprintf(format, a...)) }
	if c.AltAbove != 0 {
		add("you climb through %s", feet(c.AltAbove))
	}
	if c.AltBelow != 0 {
		add("you descend through %s", feet(c.AltBelow))
	}
	if c.IASAbove != 0 {
		add("you are faster than %.0f kt", c.IASAbove)
	}
	if c.IASBelow != 0 {
		add("you are slower than %.0f kt", c.IASBelow)
	}
	if c.WithinNM != 0 {
		add("you are within %g NM of %s", c.WithinNM, c.Of)
	}
	if c.BeyondNM != 0 {
		add("you are more than %g NM from %s", c.BeyondNM, c.Of)
	}
	if c.Reached != "" {
		add("you reach %s", c.Reached)
	}
	if c.Com != "" {
		if f := m.L.Frequencies[c.Com]; f.MHz != "" {
			add("COM 1 is on %s (%s)", f.MHz, f.Name)
		} else {
			add("you are on %s (press Next: the lesson has no frequency for it)", f.Name)
		}
	}
	if c.Squawk {
		add("the squawk is %s", m.L.Squawk)
	}
	if len(c.PlanHas) > 0 {
		add("your flight plan has %s", strings.Join(c.PlanHas, ", "))
	}
	if len(parts) == 0 {
		return "you press Next"
	}
	return strings.Join(parts, " and ")
}

// inOrder reports whether plan has the idents of want in order, with
// anything between them.
func inOrder(plan, want []string) bool {
	i := 0
	for _, p := range plan {
		if i < len(want) && strings.EqualFold(strings.TrimSpace(p), want[i]) {
			i++
		}
	}
	return i == len(want)
}

// sameFreq compares two frequencies in MHz as text ("118.4", "118.400").
func sameFreq(a, b string) bool {
	x, err1 := strconv.ParseFloat(strings.TrimSpace(a), 64)
	y, err2 := strconv.ParseFloat(strings.TrimSpace(b), 64)
	return err1 == nil && err2 == nil && math.Abs(x-y) < 0.004
}

// sameCode compares two transponder codes ("0412", "412").
func sameCode(a, b string) bool {
	x, err1 := strconv.Atoi(strings.TrimSpace(a))
	y, err2 := strconv.Atoi(strings.TrimSpace(b))
	return err1 == nil && err2 == nil && x == y
}

func roundTo(v, step float64) float64 { return math.Round(v/step) * step }

func feet(v float64) string { return strconv.FormatFloat(math.Round(v), 'f', 0, 64) + " ft" }

func highLow(err float64) string {
	if err > 0 {
		return "high"
	}
	return "low"
}

func climbDescend(err float64) string {
	if err > 0 {
		return "Descend"
	}
	return "Climb"
}
