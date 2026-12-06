package aiinstructor

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"
)

// StepScore is how one step was flown.
type StepScore struct {
	Part  string `json:"part"`
	Step  string `json:"step"`
	Title string `json:"title"`
	// Checked: the step holds the aircraft to something. Only checked
	// steps count toward the debrief's score.
	Checked bool `json:"checked"`
	// Seconds is the time flown in the step, and OutSeconds the part of it
	// with at least one finding in effect.
	Seconds    float64 `json:"seconds"`
	OutSeconds float64 `json:"outSeconds"`
	// Out is the seconds each kind of finding was in effect, and Count how
	// many times each was raised.
	Out   map[string]float64 `json:"out,omitempty"`
	Count map[string]int     `json:"count,omitempty"`
	// The worst deviations: from the cleared altitude once level at it,
	// from the track, and from the descent path.
	MaxAltFt   float64 `json:"maxAltFt,omitempty"`
	MaxTrackNM float64 `json:"maxTrackNM,omitempty"`
	MaxPathFt  float64 `json:"maxPathFt,omitempty"`
}

// Debrief is the record of a run: what the instructor tells the student
// afterwards, and what the page saves.
type Debrief struct {
	LessonID string    `json:"lessonId"`
	Lesson   string    `json:"lesson"`
	Started  time.Time `json:"started,omitzero"`
	Ended    time.Time `json:"ended,omitzero"`
	Done     bool      `json:"done"` // the lesson was flown to its end
	// Seconds and OutSeconds are summed over the checked steps. Score is
	// the per cent of that time flown with no finding in effect; it means
	// nothing when Seconds is 0.
	Seconds    float64        `json:"seconds"`
	OutSeconds float64        `json:"outSeconds"`
	Score      int            `json:"score"`
	Raised     map[string]int `json:"raised,omitempty"`
	Steps      []StepScore    `json:"steps"`
	// Summary is the debrief in a sentence or two.
	Summary string `json:"summary"`
	// Profiles are the plates flown, for the page's graphs. They hold the
	// simulator's fixes, so they are not saved with the debrief.
	Profiles []Profile `json:"-"`
}

// score is the score of the current step, made on its first tick.
func (m *Monitor) score() *StepScore {
	key := [2]int{m.part, m.step}
	if i, ok := m.scoreAt[key]; ok {
		return m.scores[i]
	}
	p := &m.L.Parts[m.part]
	s := &p.Steps[m.step]
	sc := &StepScore{Part: p.Title, Step: s.ID, Title: s.Title, Checked: m.L.Checks(s), Out: map[string]float64{}, Count: map[string]int{}}
	m.scoreAt[key] = len(m.scores)
	m.scores = append(m.scores, sc)
	return sc
}

// Debrief is the record of the run so far. now is used as its end while
// the lesson is running.
func (m *Monitor) Debrief(now time.Time) Debrief {
	d := Debrief{LessonID: m.L.ID, Lesson: m.L.Title, Started: m.started, Ended: now, Done: m.done, Raised: map[string]int{}}
	if m.done && !m.ended.IsZero() {
		d.Ended = m.ended
	}
	for _, sc := range m.scores {
		c := *sc
		c.Out, c.Count = map[string]float64{}, map[string]int{}
		for k, v := range sc.Out {
			c.Out[k] = math.Round(v)
		}
		for k, v := range sc.Count {
			c.Count[k] = v
			d.Raised[k] += v
		}
		c.Seconds, c.OutSeconds = math.Round(c.Seconds), math.Round(c.OutSeconds)
		c.MaxAltFt, c.MaxPathFt, c.MaxTrackNM = math.Round(c.MaxAltFt), math.Round(c.MaxPathFt), math.Round(c.MaxTrackNM*10)/10
		d.Steps = append(d.Steps, c)
		if c.Checked {
			d.Seconds += c.Seconds
			d.OutSeconds += c.OutSeconds
		}
	}
	if d.Seconds > 0 {
		d.Score = int(math.Round(100 * (1 - d.OutSeconds/d.Seconds)))
	}
	// a copy of each record: the monitor only appends to them, so the
	// copy's points never change under a reader
	for _, p := range m.profiles {
		d.Profiles = append(d.Profiles, *p)
	}
	d.Summary = d.summary()
	return d
}

// kindNames are the kinds of finding in the instructor's words.
var kindNames = map[string]string{
	KindAltitude: "altitude", KindMinimum: "below a minimum altitude", KindMaximum: "above a maximum altitude",
	KindPath: "descent path", KindTrack: "track", KindHeading: "heading", KindSpeed: "airspeed", KindBank: "bank angle",
	KindSink: "sink rate", KindCom: "frequency", KindSquawk: "squawk", KindQNH: "altimeter setting",
	KindCrossing: "altitude at a fix",
}

func (d Debrief) summary() string {
	if d.Seconds == 0 {
		return "Nothing was checked."
	}
	if len(d.Raised) == 0 {
		return "No corrections: you flew it within the limits throughout."
	}
	ks := make([]string, 0, len(d.Raised))
	for k := range d.Raised {
		ks = append(ks, k)
	}
	// most often first; the page's order breaks a tie
	order := map[string]int{}
	for i, k := range kinds {
		order[k] = i
	}
	sort.Slice(ks, func(i, j int) bool {
		if d.Raised[ks[i]] != d.Raised[ks[j]] {
			return d.Raised[ks[i]] > d.Raised[ks[j]]
		}
		return order[ks[i]] < order[ks[j]]
	})
	parts := make([]string, len(ks))
	for i, k := range ks {
		parts[i] = fmt.Sprintf("%s %d", kindNames[k], d.Raised[k])
	}
	return fmt.Sprintf("You were within the limits %d%% of the time. Corrections: %s. Work on your %s.",
		d.Score, strings.Join(parts, ", "), kindNames[ks[0]])
}
