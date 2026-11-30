package aiinstructor

import (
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
	Points     map[string]Point `json:"points,omitempty"`
	Tolerances Tolerances       `json:"tolerances"`
	Parts      []Part           `json:"parts"`
}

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
}

// Defaults are the tolerances of a lesson that sets none: the instrument
// rating's 100 ft, and 1 NM en route.
var Defaults = Tolerances{AltFt: 100, TrackNM: 1, SettleSec: 30, RepeatSec: 30}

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
	// AltFt is the cleared altitude: climb or descend to it, then hold it.
	AltFt float64 `json:"alt_ft,omitempty"`
	// MinAltFt is an altitude the aircraft must never be below.
	MinAltFt float64 `json:"min_alt_ft,omitempty"`
	// Com is the key of the frequency the student should be on.
	Com string `json:"com,omitempty"`
	// Squawk: the lesson's code must be set.
	Squawk bool `json:"squawk,omitempty"`
	// Until is what ends the step. Empty: the student presses Next.
	Until Cond `json:"until,omitzero"`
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
	return c.AltAbove == 0 && c.AltBelow == 0 && c.IASAbove == 0 && c.WithinNM == 0 && c.BeyondNM == 0 &&
		c.Reached == "" && c.Com == "" && !c.Squawk && len(c.PlanHas) == 0
}

// ErrLesson is wrapped by every error Parse returns.
var ErrLesson = errors.New("aiinstructor: bad lesson")

// Parse reads and checks a lesson.
func Parse(b []byte) (*Lesson, error) {
	var l Lesson
	if err := json.Unmarshal(b, &l); err != nil {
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
	for _, f := range []struct{ v, def *float64 }{{&t.AltFt, &d.AltFt}, {&t.TrackNM, &d.TrackNM}, {&t.SettleSec, &d.SettleSec}, {&t.RepeatSec, &d.RepeatSec}} {
		if *f.v < 0 {
			return errors.New("a tolerance is negative")
		}
		if *f.v == 0 {
			*f.v = *f.def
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
			for _, c := range s.Calls {
				if c.Who != WhoYou && c.Who != WhoATC && c.Who != WhoInstructor {
					return fmt.Errorf("%s: a call is by %q; want you, atc or instructor", where, c.Who)
				}
			}
		}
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
