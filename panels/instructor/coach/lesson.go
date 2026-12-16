package coach

import (
	"bytes"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// A Lesson is one training flight: what the student sets up, the legs to
// fly, the altitudes to hold, who to talk to and what to say. It is data:
// the monitor (monitor.go) runs any lesson.
//
// Lessons are JSON files. The built-in ones are embedded from lessons/; a
// file in the user's lessons folder with the same id replaces a built-in
// one. A lesson names its waypoints and holds no navigation data: positions
// come from this host's navigation data or the student's flight plan at run
// time (Points is for places neither has).
type Lesson struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Summary string `json:"summary,omitempty"`
	// Callsign as spoken on the radio, for the {callsign} placeholder.
	Callsign string `json:"callsign,omitempty"`
	// Squawk is the transponder code of the clearance, for {squawk} and the
	// squawk check. Empty: not checked.
	Squawk string `json:"squawk,omitempty"`
	// Frequencies are the ATC units of the flight by key. A step names the
	// one the student should be on; {f.key} in a text gives its frequency.
	Frequencies map[string]Frequency `json:"frequencies,omitempty"`
	// Points gives a position to a name the navigation data lacks.
	Points map[string]Point `json:"points,omitempty"`
	// Plates are the published procedures the lesson is flown on, by key.
	// A step names the one it is held to.
	Plates     map[string]Plate `json:"plates,omitempty"`
	Tolerances Tolerances       `json:"tolerances"`
	// Limits hold for the whole flight; a step's own limits replace the
	// fields it sets.
	Limits Limits `json:"limits,omitzero"`
	// QNHhPa is the altimeter setting the student should have set, in
	// hectopascals. 0: not checked. A step can set its own.
	QNHhPa float64 `json:"qnh_hpa,omitempty"`
	Parts  []Part  `json:"parts"`

	// user: the lesson came from the user's folder, not the binary.
	user bool
}

// Limits are how the aircraft is to be flown, whatever the clearance: the
// speeds, the bank and the rate of descent the instructor allows. A zero
// field is not checked.
type Limits struct {
	// IASMinKt is checked only above 30 kt, so it is silent on the ground.
	IASMinKt float64 `json:"ias_min_kt,omitempty"`
	IASMaxKt float64 `json:"ias_max_kt,omitempty"`
	// BankMaxDeg is the steepest bank, either way.
	BankMaxDeg float64 `json:"bank_max_deg,omitempty"`
	// SinkMaxFPM is the greatest rate of descent, as a positive number.
	SinkMaxFPM float64 `json:"sink_max_fpm,omitempty"`
}

// IsZero reports whether no limit is set.
func (l Limits) IsZero() bool { return l == Limits{} }

// LimitsFor is the limits in effect in step s: the lesson's, with the
// fields the step sets replaced.
func (l *Lesson) LimitsFor(s *Step) Limits {
	out := l.Limits
	for _, f := range []struct{ dst, src *float64 }{{&out.IASMinKt, &s.Limits.IASMinKt}, {&out.IASMaxKt, &s.Limits.IASMaxKt},
		{&out.BankMaxDeg, &s.Limits.BankMaxDeg}, {&out.SinkMaxFPM, &s.Limits.SinkMaxFPM}} {
		if *f.src != 0 {
			*f.dst = *f.src
		}
	}
	return out
}

// QNHFor is the altimeter setting checked in step s, or 0.
func (l *Lesson) QNHFor(s *Step) float64 {
	if s.QNHhPa != 0 {
		return s.QNHhPa
	}
	return l.QNHhPa
}

// Checks reports whether the monitor checks anything while s is current.
// Time in a step that checks nothing (a briefing, a set-up) does not count
// toward the debrief's score.
func (l *Lesson) Checks(s *Step) bool {
	return s.AltFt > 0 || s.MinAltFt > 0 || s.MaxAltFt > 0 || s.To != "" || s.HdgDeg > 0 || !s.Path.IsZero() || s.Plate != "" || s.FollowPlan || s.HoldLevel ||
		l.Frequencies[s.Com].MHz != "" || (s.Squawk && l.Squawk != "") || !l.LimitsFor(s).IsZero() || l.QNHFor(s) != 0
}

// Path is the vertical path of a step that descends along its leg: an
// approach's final segment, or a descent between two fixes. The aircraft is
// held to the path's altitude at its distance from the step's To.
//
// With AngleDeg the path rises from ToAltFt at To at that angle (a 3 degree
// final to 50 ft over the threshold); FromAltFt, if set, caps it, so the
// aircraft flies level at FromAltFt until the path comes down to it.
// Without AngleDeg the path is a straight line from FromAltFt at the step's
// From to ToAltFt at To.
type Path struct {
	AngleDeg  float64 `json:"angle_deg,omitempty"`
	ToAltFt   float64 `json:"to_alt_ft,omitempty"`
	FromAltFt float64 `json:"from_alt_ft,omitempty"`
	// TolFt replaces the lesson's path tolerance.
	TolFt float64 `json:"tol_ft,omitempty"`
}

// IsZero reports whether the step has no vertical path.
func (p Path) IsZero() bool { return p == Path{} }

// Frequency is an ATC unit. An empty MHz means the lesson does not know it
// yet: the frequency is then not checked.
type Frequency struct {
	Name string `json:"name"`
	MHz  string `json:"mhz,omitempty"`
	// Control: the unit gives a control service (ground, tower, approach,
	// departures), so on its frequency the pilot flies what ATC cleared.
	// Without it (a centre giving traffic information, a CTAF) the pilot
	// flies the flight plan.
	Control bool `json:"control,omitempty"`
}

// Authority is what the aircraft is held to in a step: "cleared" when the
// step is on a controlling unit's frequency, else "planned". On an IFR
// flight ATC tells the pilot what to do, and the instructor holds the pilot
// to it; outside controlled airspace the instructor holds the pilot to the
// flight plan.
func (l *Lesson) Authority(s *Step) string {
	if l.Frequencies[s.Com].Control {
		return "cleared"
	}
	return "planned"
}

// Point is a position in degrees.
type Point struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

// Tolerances are how far the student may be off before the instructor
// speaks. Zero fields take the defaults of Defaults.
type Tolerances struct {
	AltFt   float64 `json:"alt_ft,omitempty"`
	TrackNM float64 `json:"track_nm,omitempty"`
	// SettleSec is how long the student has to change frequency or set the
	// squawk after a step begins.
	SettleSec float64 `json:"settle_sec,omitempty"`
	// RepeatSec is how often a finding that stays is said again.
	RepeatSec float64 `json:"repeat_sec,omitempty"`
	// PathFt is how far above or below a step's vertical path, and HdgDeg
	// how far off an assigned heading.
	PathFt float64 `json:"path_ft,omitempty"`
	HdgDeg float64 `json:"hdg_deg,omitempty"`
}

// Defaults are the tolerances of a lesson that sets none: the instrument
// rating's 100 ft, 1 NM en route and 5 degrees of heading, and 100 ft of a
// descent path.
var Defaults = Tolerances{AltFt: 100, TrackNM: 1, SettleSec: 30, RepeatSec: 30, PathFt: 100, HdgDeg: 5}

// Part is a section of a lesson the student can start from: the outbound
// leg, the airwork, the return.
type Part struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Steps []Step `json:"steps"`
}

// Step is one stage of the flight. While it is current the monitor checks
// what it sets and leaves the rest alone.
type Step struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	// Do is the instructor's briefing for the step.
	Do string `json:"do,omitempty"`
	// Calls are the radio calls of the step, in order.
	Calls []Call `json:"calls,omitempty"`
	// From and To are the leg to track. With no From the leg starts where
	// the aircraft was when the step began (a direct-to). With no To the
	// track is not checked.
	From string `json:"from,omitempty"`
	To   string `json:"to,omitempty"`
	// TrackNM replaces the lesson's track tolerance (an approach).
	TrackNM float64 `json:"track_nm,omitempty"`
	// Plate is the key of the plate the step is flown on: the track and
	// the altitudes come from it, so the step sets no From, To or Path.
	// PlateFrom and PlateTo are the first and last fix of the part of the
	// plate this step covers; empty: its start and its end. With no Until
	// the step ends when the aircraft passes the last fix.
	Plate     string `json:"plate,omitempty"`
	PlateFrom string `json:"plate_from,omitempty"`
	PlateTo   string `json:"plate_to,omitempty"`
	// AltFt is the cleared altitude: climb or descend to it, then hold it.
	AltFt float64 `json:"alt_ft,omitempty"`
	// MinAltFt is an altitude the aircraft must never be below.
	MinAltFt float64 `json:"min_alt_ft,omitempty"`
	// MaxAltFt is an altitude the aircraft must not be above (an "at or
	// below" on a procedure, the base of controlled airspace).
	MaxAltFt float64 `json:"max_alt_ft,omitempty"`
	// Path is the vertical path along the leg (an approach).
	Path Path `json:"path,omitzero"`
	// HdgDeg is an assigned magnetic heading, 1 to 360 (a radar vector).
	HdgDeg float64 `json:"hdg_deg,omitempty"`
	// Limits replace the lesson's limits while the step is current.
	Limits Limits `json:"limits,omitzero"`
	// QNHhPa replaces the lesson's altimeter setting.
	QNHhPa float64 `json:"qnh_hpa,omitempty"`
	// Com is the key of the frequency the student should be on.
	Com string `json:"com,omitempty"`
	// Squawk: the lesson's code must be set.
	Squawk bool `json:"squawk,omitempty"`
	// Until is what ends the step. Empty: the student presses Next.
	Until Cond `json:"until,omitzero"`
	// FollowPlan: the track is the active leg of the navigator's flight
	// plan, whatever it is, so the student flies their own route. With no
	// Until the step ends when the leg is on the plan's arrival or
	// approach, or the aircraft reaches the plan's last waypoint.
	FollowPlan bool `json:"follow_plan,omitempty"`
	// HoldLevel: once the aircraft levels off, it holds that level. A
	// deliberate climb or descent is not a finding; the next level-off is
	// the new level. For a step with no cleared altitude.
	HoldLevel bool `json:"hold_level,omitempty"`
}

// Who makes a call.
const (
	WhoYou        = "you"        // the student's call
	WhoATC        = "atc"        // what ATC says
	WhoInstructor = "instructor" // the instructor's briefing or correction
)

// Call is one radio call of a step.
type Call struct {
	Who  string `json:"who"`
	Text string `json:"text"`
}

// Cond is what ends a step: every field that is set must hold. A Cond with
// nothing set never holds, and the student moves on with Next.
type Cond struct {
	AltAbove float64 `json:"alt_above,omitempty"` // indicated altitude, ft
	AltBelow float64 `json:"alt_below,omitempty"`
	IASAbove float64 `json:"ias_above,omitempty"` // kt
	IASBelow float64 `json:"ias_below,omitempty"` // kt: slowed down after landing
	// WithinNM or BeyondNM of the waypoint Of.
	WithinNM float64 `json:"within_nm,omitempty"`
	BeyondNM float64 `json:"beyond_nm,omitempty"`
	Of       string  `json:"of,omitempty"`
	// Reached: within 1 NM of the waypoint.
	Reached string `json:"reached,omitempty"`
	// Com: the frequency with this key is the active COM 1 frequency.
	Com string `json:"com,omitempty"`
	// Squawk: the lesson's code is set.
	Squawk bool `json:"squawk,omitempty"`
	// PlanHas: a flight plan in the cockpit has these waypoints in order.
	PlanHas []string `json:"plan_has,omitempty"`
}

// IsZero reports whether nothing is set, so the step ends with Next.
func (c Cond) IsZero() bool {
	return c.AltAbove == 0 && c.AltBelow == 0 && c.IASAbove == 0 && c.IASBelow == 0 && c.WithinNM == 0 && c.BeyondNM == 0 &&
		c.Reached == "" && c.Com == "" && !c.Squawk && len(c.PlanHas) == 0
}

// ErrLesson is wrapped by every error Parse returns.
var ErrLesson = errors.New("bad lesson")

// Parse reads and checks a lesson. Fields it does not know are skipped, so
// a lesson written for a newer fshub still loads.
func Parse(b []byte) (*Lesson, error) { return parse(b, false) }

// ParseStrict is Parse for telling a lesson's author what is wrong: a field it
// does not know is an error, because a misspelt check ("alt_feet") would
// otherwise never be made, and nobody would find out until the flight.
func ParseStrict(b []byte) (*Lesson, error) { return parse(b, true) }

func parse(b []byte, strict bool) (*Lesson, error) {
	var l Lesson
	dec := json.NewDecoder(bytes.NewReader(b))
	if strict {
		dec.DisallowUnknownFields()
	}
	if err := dec.Decode(&l); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrLesson, err)
	}
	if err := l.check(); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrLesson, err)
	}
	return &l, nil
}

// check finds the mistakes that would otherwise show up in flight.
func (l *Lesson) check() error {
	if l.ID == "" || l.Title == "" {
		return errors.New("a lesson needs an id and a title")
	}
	if len(l.Parts) == 0 {
		return errors.New("a lesson needs at least one part")
	}
	d := Defaults
	t := &l.Tolerances
	for _, f := range []struct{ v, def *float64 }{{&t.AltFt, &d.AltFt}, {&t.TrackNM, &d.TrackNM}, {&t.SettleSec, &d.SettleSec}, {&t.RepeatSec, &d.RepeatSec},
		{&t.PathFt, &d.PathFt}, {&t.HdgDeg, &d.HdgDeg}} {
		if *f.v < 0 {
			return errors.New("a tolerance is negative")
		}
		if *f.v == 0 {
			*f.v = *f.def
		}
	}
	if err := l.Limits.check(); err != nil {
		return err
	}
	if l.QNHhPa != 0 && (l.QNHhPa < 900 || l.QNHhPa > 1100) {
		return errors.New("qnh_hpa is in hectopascals: 900 to 1100")
	}
	for k, p := range l.Plates {
		if err := p.check(); err != nil {
			return fmt.Errorf("plate %s: %w", k, err)
		}
	}
	seen := map[string]bool{}
	com := func(where, key string) error {
		if _, ok := l.Frequencies[key]; key != "" && !ok {
			return fmt.Errorf("%s: no frequency %q in the lesson", where, key)
		}
		return nil
	}
	for pi := range l.Parts {
		p := &l.Parts[pi]
		if p.ID == "" || p.Title == "" {
			return fmt.Errorf("part %d needs an id and a title", pi+1)
		}
		if len(p.Steps) == 0 {
			return fmt.Errorf("part %s has no steps", p.ID)
		}
		for si := range p.Steps {
			s := &p.Steps[si]
			where := p.ID + "/" + s.ID
			if s.ID == "" || s.Title == "" {
				return fmt.Errorf("part %s step %d needs an id and a title", p.ID, si+1)
			}
			if seen[where] {
				return fmt.Errorf("%s: duplicate step id", where)
			}
			seen[where] = true
			if err := com(where, s.Com); err != nil {
				return err
			}
			if err := com(where, s.Until.Com); err != nil {
				return err
			}
			if (s.Until.WithinNM != 0 || s.Until.BeyondNM != 0) && s.Until.Of == "" {
				return fmt.Errorf("%s: within_nm and beyond_nm need \"of\"", where)
			}
			if s.MinAltFt > 0 && s.AltFt > 0 && s.AltFt < s.MinAltFt {
				return fmt.Errorf("%s: the cleared altitude is below the minimum", where)
			}
			if s.MaxAltFt > 0 && (s.AltFt > s.MaxAltFt || s.MinAltFt > s.MaxAltFt) {
				return fmt.Errorf("%s: the maximum altitude is below the cleared or the minimum altitude", where)
			}
			if s.HdgDeg < 0 || s.HdgDeg > 360 {
				return fmt.Errorf("%s: hdg_deg is a magnetic heading, 1 to 360", where)
			}
			if s.TrackNM < 0 {
				return fmt.Errorf("%s: track_nm is negative", where)
			}
			if s.QNHhPa != 0 && (s.QNHhPa < 900 || s.QNHhPa > 1100) {
				return fmt.Errorf("%s: qnh_hpa is in hectopascals: 900 to 1100", where)
			}
			if err := s.Limits.check(); err != nil {
				return fmt.Errorf("%s: %w", where, err)
			}
			if lim := l.LimitsFor(s); lim.IASMinKt > 0 && lim.IASMaxKt > 0 && lim.IASMinKt > lim.IASMaxKt {
				return fmt.Errorf("%s: the minimum speed is above the maximum", where)
			}
			if err := s.checkPath(); err != nil {
				return fmt.Errorf("%s: %w", where, err)
			}
			switch _, ok := l.Plates[s.Plate]; {
			case s.Plate == "" && (s.PlateFrom != "" || s.PlateTo != ""):
				return fmt.Errorf("%s: plate_from and plate_to need \"plate\"", where)
			case s.Plate != "" && !ok:
				return fmt.Errorf("%s: no plate %q in the lesson", where, s.Plate)
			case s.Plate != "" && (s.From != "" || s.To != "" || !s.Path.IsZero()):
				return fmt.Errorf("%s: the plate gives the track and the path, so the step sets no from, to or path", where)
			case s.FollowPlan && (s.Plate != "" || s.To != "" || s.HdgDeg > 0):
				return fmt.Errorf("%s: follow_plan takes the track from the flight plan, so the step sets no plate, to or hdg_deg", where)
			case s.HoldLevel && (s.AltFt > 0 || !s.Path.IsZero()):
				return fmt.Errorf("%s: hold_level is for a step with no alt_ft or path", where)
			}
			for _, c := range s.Calls {
				if c.Who != WhoYou && c.Who != WhoATC && c.Who != WhoInstructor {
					return fmt.Errorf("%s: a call is by %q; want you, atc or instructor", where, c.Who)
				}
			}
		}
	}
	return nil
}

func (l Limits) check() error {
	if l.IASMinKt < 0 || l.IASMaxKt < 0 || l.BankMaxDeg < 0 || l.SinkMaxFPM < 0 {
		return errors.New("a limit is negative (sink_max_fpm is a positive number)")
	}
	if l.IASMinKt > 0 && l.IASMaxKt > 0 && l.IASMinKt > l.IASMaxKt {
		return errors.New("the minimum speed is above the maximum")
	}
	if l.BankMaxDeg > 90 {
		return errors.New("bank_max_deg is in degrees")
	}
	return nil
}

// checkPath checks the step's vertical path.
func (s *Step) checkPath() error {
	p := s.Path
	switch {
	case p.IsZero():
		return nil
	case s.To == "":
		return errors.New("a path needs \"to\": the waypoint it descends to")
	case s.AltFt > 0:
		return errors.New("a step has a path or a cleared altitude (alt_ft), not both")
	case p.ToAltFt == 0:
		return errors.New("a path needs to_alt_ft, its altitude at \"to\"")
	case p.AngleDeg < 0 || p.AngleDeg > 10 || p.TolFt < 0:
		return errors.New("a path's angle_deg is 0 to 10 degrees, and its tol_ft is not negative")
	case p.AngleDeg == 0 && (s.From == "" || p.FromAltFt == 0):
		return errors.New("a path with no angle_deg needs \"from\" and from_alt_ft")
	case p.FromAltFt != 0 && p.FromAltFt < p.ToAltFt:
		return errors.New("a path descends: from_alt_ft is below to_alt_ft")
	case s.MinAltFt > p.ToAltFt:
		return errors.New("the path ends below the step's minimum altitude")
	}
	return nil
}

// Text fills the placeholders of a lesson text: {callsign}, {squawk} and
// {f.key}, the frequency with that key.
func (l *Lesson) Text(s string) string {
	if !strings.Contains(s, "{") {
		return s
	}
	rep := []string{"{callsign}", l.Callsign, "{squawk}", l.Squawk}
	for k, f := range l.Frequencies {
		rep = append(rep, "{f."+k+"}", f.MHz)
	}
	return strings.NewReplacer(rep...).Replace(s)
}

//go:embed lessons/*.json
var builtin embed.FS

// Load returns the built-in lessons and those in dir (empty: none), sorted
// by title, and a note for each file that could not be used. A lesson in
// dir replaces a built-in one with the same id.
func Load(dir string) ([]*Lesson, []string) {
	byID := map[string]*Lesson{}
	var notes []string
	ents, _ := builtin.ReadDir("lessons")
	for _, e := range ents {
		b, _ := builtin.ReadFile("lessons/" + e.Name())
		l, err := Parse(b)
		if err != nil {
			// a programming error: the tests parse every built-in lesson
			notes = append(notes, e.Name()+": "+err.Error())
			continue
		}
		byID[l.ID] = l
	}
	if dir != "" {
		files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
		sort.Strings(files)
		for _, f := range files {
			b, err := os.ReadFile(f)
			if err != nil {
				notes = append(notes, filepath.Base(f)+": "+err.Error())
				continue
			}
			l, err := Parse(b)
			if err != nil {
				notes = append(notes, filepath.Base(f)+": "+err.Error())
				continue
			}
			if _, err := ParseStrict(b); err != nil {
				// the lesson works, but a misspelt check would never be made
				notes = append(notes, filepath.Base(f)+" is in use, but part of it is not: "+err.Error())
			}
			l.user = true
			byID[l.ID] = l
		}
	}
	out := make([]*Lesson, 0, len(byID))
	for _, l := range byID {
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Title < out[j].Title })
	return out, notes
}
