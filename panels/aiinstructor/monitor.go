package aiinstructor

import (
	"fmt"
	"math"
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
	// Com1 is the active COM 1 frequency and Squawk the transponder code,
	// as text; empty when the bus has none.
	Com1, Squawk string
	// Plans are the waypoint idents of each flight plan in the cockpit: the
	// navigators' and the simulator's own.
	Plans [][]string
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
)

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

	part, step int
	entered    bool
	done       bool
	enteredAt  time.Time
	startPos   geo.LatLon
	startAlt   float64
	captured   bool // the cleared altitude has been reached in this step
	finds      map[string]*find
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
	return &Monitor{L: l, resolve: r, part: part, finds: map[string]*find{}, Raised: map[string]int{}}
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
			m.part, m.done = len(m.L.Parts)-1, true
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
	m.entered, m.captured, m.Missing = false, false, nil
	m.finds = map[string]*find{}
}

// Findings are the findings in effect, urgent first.
func (m *Monitor) Findings() []Finding {
	var out []Finding
	for _, urgent := range []bool{true, false} {
		for _, k := range []string{KindMinimum, KindAltitude, KindTrack, KindCom, KindSquawk} {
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
	var out []Event
	// a step can end the moment it begins (the squawk is already set), so
	// several may pass in one tick; the bound stops a lesson of such steps
	// from running away
	for i := 0; i < 4 && !m.done; i++ {
		s := m.Step()
		if !m.entered {
			out = append(out, m.enter(now, st, s)...)
		}
		if !s.Until.IsZero() && m.met(s.Until, st) {
			m.Next()
			continue
		}
		out = append(out, m.check(now, st, s)...)
		return out
	}
	if m.done {
		out = append(out, Event{At: now, Who: WhoInstructor, Text: "Lesson complete."})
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
		if _, ok := m.resolve(id, st.Pos); !ok && !contains(m.Missing, id) {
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
func (m *Monitor) check(now time.Time, st State, s *Step) []Event {
	tol := m.L.Tolerances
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
		}
		f.said, f.f = now, Finding{Kind: kind, Text: text(), Urgent: urgent}
		out = append(out, Event{At: now, Who: WhoInstructor, Kind: kind, Text: f.f.Text})
	}

	// In controlled airspace the pilot flies what ATC cleared; outside it,
	// the flight plan. The instructor says which the aircraft has left.
	auth := m.L.Authority(s)

	// below a minimum: at once
	set(KindMinimum, s.MinAltFt > 0 && st.AltFt < s.MinAltFt, 0, true, func() string {
		return fmt.Sprintf("Below the minimum altitude. Climb immediately to %s.", feet(s.MinAltFt))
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
	set(KindAltitude, altOn, altHoldFor, false, func() string { return altText })

	// the track
	xtk, hdg, trackOn := 0.0, 0.0, false
	if s.To != "" {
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
				trackOn = math.Abs(xtk) > limit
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
		}
	}
	set(KindTrack, trackOn, trackHold, false, func() string {
		side, turn := "left", "right"
		if xtk > 0 {
			side, turn = "right", "left"
		}
		return fmt.Sprintf("You are %.1f miles %s of your %s track. Turn %s heading %03.0f to intercept.", math.Abs(xtk), side, auth, turn, roundTo(hdg, 5))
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
	return out
}

// cleared is what the instructor says when a finding ends.
var cleared = map[string]string{
	KindAltitude: "Good, back on altitude.",
	KindTrack:    "Good, back on track.",
	KindMinimum:  "Above the minimum.",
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

func contains(l []string, s string) bool {
	for _, x := range l {
		if x == s {
			return true
		}
	}
	return false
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
