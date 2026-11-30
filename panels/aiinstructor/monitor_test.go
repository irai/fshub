package aiinstructor

import (
	"strings"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
)

// The test lesson's places are fictional: AAA, and BBB 60 NM north of it.
var (
	ptA = geo.LatLon{Lat: -34, Lon: 150}
	ptB = geo.LatLon{Lat: -33, Lon: 150}
)

func testResolver(id string, _ geo.LatLon) (geo.LatLon, bool) {
	switch id {
	case "AAA":
		return ptA, true
	case "BBB":
		return ptB, true
	}
	return geo.LatLon{}, false
}

// testLesson returns a lesson with the given steps in one part.
func testLesson(t *testing.T, steps ...Step) *Lesson {
	t.Helper()
	for i := range steps {
		if steps[i].ID == "" {
			steps[i].ID = string(rune('a' + i))
		}
		if steps[i].Title == "" {
			steps[i].Title = "step " + steps[i].ID
		}
	}
	l := &Lesson{ID: "t", Title: "Test", Callsign: "Victor India Quebec", Squawk: "3241",
		Frequencies: map[string]Frequency{"dep": {Name: "Sydney Departures", MHz: "118.400", Control: true}, "ctaf": {Name: "Bathurst CTAF"}},
		Parts:       []Part{{ID: "p", Title: "Part", Steps: steps}}}
	if err := l.check(); err != nil {
		t.Fatal(err)
	}
	return l
}

// flight drives a monitor one second at a time.
type flight struct {
	t   *testing.T
	m   *Monitor
	now time.Time
	st  State
	log []Event
}

func newFlight(t *testing.T, l *Lesson, st State) *flight {
	st.Valid = true
	return &flight{t: t, m: NewMonitor(l, 0, testResolver), now: time.Unix(1_700_000_000, 0), st: st}
}

// fly runs for sec seconds, calling change (if any) before each tick, and
// returns what was said.
func (f *flight) fly(sec int, change func(st *State)) []Event {
	var out []Event
	for i := 0; i < sec; i++ {
		f.now = f.now.Add(time.Second)
		if change != nil {
			change(&f.st)
		}
		out = append(out, f.m.Tick(f.now, f.st)...)
	}
	f.log = append(f.log, out...)
	return out
}

func said(ev []Event, kind, sub string) bool {
	for _, e := range ev {
		if e.Kind == kind && strings.Contains(e.Text, sub) {
			return true
		}
	}
	return false
}

func texts(ev []Event) string {
	var b strings.Builder
	for _, e := range ev {
		b.WriteString(e.Who + ": " + e.Text + "\n")
	}
	return b.String()
}

// A climb to the cleared altitude is not a finding; leaving it is, with the
// altitude to return to, and returning is acknowledged.
func TestAltitude(t *testing.T) {
	f := newFlight(t, testLesson(t, Step{AltFt: 4000}), State{Pos: ptA, AltFt: 1500})
	ev := f.fly(60, func(st *State) {
		if st.AltFt, st.VSFPM = st.AltFt+50, 500; st.AltFt >= 4000 {
			st.AltFt, st.VSFPM = 4000, 0
		}
	})
	if said(ev, KindAltitude, "") {
		t.Fatalf("a finding during the climb:\n%s", texts(ev))
	}
	f.st.AltFt, f.st.VSFPM = 3790, 0
	if ev = f.fly(3, nil); said(ev, KindAltitude, "") {
		t.Fatalf("said before the deviation lasted:\n%s", texts(ev))
	}
	if ev = f.fly(5, nil); !said(ev, KindAltitude, "210 ft low. Climb to your planned level, 4000 ft.") {
		t.Fatalf("no altitude finding:\n%s", texts(ev))
	}
	if got := f.m.Findings(); len(got) != 1 || got[0].Kind != KindAltitude {
		t.Fatalf("findings = %+v", got)
	}
	// it is said again only after the repeat time
	if ev = f.fly(20, nil); said(ev, KindAltitude, "") {
		t.Fatalf("repeated too soon:\n%s", texts(ev))
	}
	if ev = f.fly(15, nil); !said(ev, KindAltitude, "low") {
		t.Fatalf("not repeated:\n%s", texts(ev))
	}
	f.st.AltFt = 4020
	if ev = f.fly(1, nil); !said(ev, KindAltitude, "back on altitude") {
		t.Fatalf("return not acknowledged:\n%s", texts(ev))
	}
	if len(f.m.Findings()) != 0 || f.m.Raised[KindAltitude] != 1 {
		t.Fatalf("findings %+v, raised %v", f.m.Findings(), f.m.Raised)
	}
}

// Climbing through the cleared altitude, and descending before reaching
// it, are findings.
func TestAltitudeBustAndWrongWay(t *testing.T) {
	f := newFlight(t, testLesson(t, Step{AltFt: 3000}), State{Pos: ptA, AltFt: 2000})
	ev := f.fly(40, func(st *State) { st.AltFt, st.VSFPM = st.AltFt+40, 800 }) // through 3000 without levelling
	if !said(ev, KindAltitude, "climbed through your planned level, 3000 ft. Descend to 3000 ft.") {
		t.Fatalf("no finding for the bust:\n%s", texts(ev))
	}

	f = newFlight(t, testLesson(t, Step{AltFt: 3000}), State{Pos: ptA, AltFt: 2000})
	ev = f.fly(20, func(st *State) { st.AltFt, st.VSFPM = st.AltFt-5, -300 })
	if !said(ev, KindAltitude, "Climb to your planned level, 3000 ft.") {
		t.Fatalf("no finding for descending away from the cleared altitude:\n%s", texts(ev))
	}

	// level 500 ft short of the cleared altitude
	f = newFlight(t, testLesson(t, Step{AltFt: 4000}), State{Pos: ptA, AltFt: 3500})
	if ev = f.fly(14, nil); said(ev, KindAltitude, "") {
		t.Fatalf("said before the student had time to start the climb:\n%s", texts(ev))
	}
	if ev = f.fly(3, nil); !said(ev, KindAltitude, "Climb to your planned level, 4000 ft.") {
		t.Fatalf("no finding for levelling off short of the cleared altitude:\n%s", texts(ev))
	}
}

// On a controlling unit's frequency the instructor holds the pilot to the
// clearance, and says so.
func TestClearedNotPlanned(t *testing.T) {
	f := newFlight(t, testLesson(t, Step{Com: "dep", AltFt: 4000, From: "AAA", To: "BBB"}),
		State{Pos: geo.Destination(geo.Destination(ptA, 0, 20), 90, 2), AltFt: 3500, Com1: "118.400"})
	ev := f.fly(20, nil)
	if !said(ev, KindAltitude, "Climb to your cleared level, 4000 ft.") || !said(ev, KindTrack, "right of your cleared track") {
		t.Fatalf("findings do not cite the clearance:\n%s", texts(ev))
	}
}

// Below a minimum altitude is said at once and is urgent.
func TestMinimumAltitude(t *testing.T) {
	f := newFlight(t, testLesson(t, Step{MinAltFt: 4700}), State{Pos: ptA, AltFt: 5000})
	f.fly(5, nil)
	f.st.AltFt = 4650
	ev := f.fly(1, nil)
	if !said(ev, KindMinimum, "Climb immediately to 4700 ft.") {
		t.Fatalf("no minimum finding:\n%s", texts(ev))
	}
	if got := f.m.Findings(); len(got) != 1 || !got[0].Urgent {
		t.Fatalf("findings = %+v", got)
	}
}

// Off the leg, the instructor gives the side, the distance and a heading
// that turns the aircraft back toward the track.
func TestTrack(t *testing.T) {
	l := testLesson(t, Step{From: "AAA", To: "BBB"})
	// 2 NM east of the northbound leg: right of track
	east := geo.Destination(geo.Destination(ptA, 0, 20), 90, 2)
	f := newFlight(t, l, State{Pos: east, MagVar: 12})
	if ev := f.fly(8, nil); said(ev, KindTrack, "") {
		t.Fatalf("said before the deviation lasted:\n%s", texts(ev))
	}
	// track 000 true, cut 30 left = 330 true, variation 12 east = 318, to the nearest 5
	if ev := f.fly(5, nil); !said(ev, KindTrack, "2.0 miles right of your planned track. Turn left heading 320 to intercept.") {
		t.Fatalf("wrong track finding:\n%s", texts(ev))
	}
	f.st.Pos = geo.Destination(ptA, 0, 22)
	if ev := f.fly(1, nil); !said(ev, KindTrack, "back on track") {
		t.Fatalf("return not acknowledged:\n%s", texts(ev))
	}

	// well left of track: a 45 degree cut to the right
	west := geo.Destination(geo.Destination(ptA, 0, 20), 270, 4)
	f = newFlight(t, l, State{Pos: west})
	if ev := f.fly(12, nil); !said(ev, KindTrack, "4.0 miles left of your planned track. Turn right heading 045 to intercept.") {
		t.Fatalf("wrong track finding:\n%s", texts(ev))
	}
}

// A direct-to (no From) is tracked from where the step began, and a step's
// own tolerance replaces the lesson's.
func TestTrackDirectAndStepTolerance(t *testing.T) {
	start := geo.Destination(ptB, 180, 30)
	f := newFlight(t, testLesson(t, Step{To: "BBB", TrackNM: 0.3}), State{Pos: start})
	f.fly(2, nil)
	f.st.Pos = geo.Destination(geo.Destination(start, 0, 5), 270, 0.5)
	if ev := f.fly(12, nil); !said(ev, KindTrack, "0.5 miles left of your planned track") {
		t.Fatalf("no finding at 0.5 NM with a 0.3 NM tolerance:\n%s", texts(ev))
	}
}

// A waypoint with no position is reported once, and the track to it is
// not checked.
func TestMissingWaypoint(t *testing.T) {
	f := newFlight(t, testLesson(t, Step{To: "KADAM"}), State{Pos: ptA})
	ev := f.fly(30, nil)
	if n := strings.Count(texts(ev), "I can't find KADAM"); n != 1 {
		t.Fatalf("missing waypoint reported %d times:\n%s", n, texts(ev))
	}
	if len(f.m.Missing) != 1 || said(ev, KindTrack, "") {
		t.Fatalf("missing %v:\n%s", f.m.Missing, texts(ev))
	}
}

// The frequency and squawk are checked once the student has had time to
// set them. A frequency the lesson lacks is never checked.
func TestFrequencyAndSquawk(t *testing.T) {
	f := newFlight(t, testLesson(t, Step{Com: "dep", Squawk: true}, Step{Com: "ctaf"}), State{Pos: ptA, Com1: "125.800", Squawk: "1200"})
	if ev := f.fly(29, nil); said(ev, KindCom, "") || said(ev, KindSquawk, "") {
		t.Fatalf("said before the settle time:\n%s", texts(ev))
	}
	ev := f.fly(2, nil)
	if !said(ev, KindCom, "You are on 125.800. Sydney Departures is 118.400.") || !said(ev, KindSquawk, "Check your squawk: 3241.") {
		t.Fatalf("frequency or squawk not called:\n%s", texts(ev))
	}
	f.st.Com1, f.st.Squawk = "118.4", "3241"
	f.fly(1, nil)
	if got := f.m.Findings(); len(got) != 0 {
		t.Fatalf("findings remain: %+v", got)
	}
	f.m.Next()
	if ev = f.fly(60, nil); said(ev, KindCom, "") {
		t.Fatalf("checked a frequency the lesson lacks:\n%s", texts(ev))
	}
}

// Steps end on their conditions: each begins with the briefing and the
// calls, with the placeholders filled.
func TestStepsAdvance(t *testing.T) {
	l := testLesson(t,
		Step{Do: "Enter the plan.", Until: Cond{PlanHas: []string{"AAA", "BBB"}}},
		Step{Calls: []Call{{WhoATC, "{callsign}, squawk {squawk}."}}, Until: Cond{Squawk: true}},
		Step{Calls: []Call{{WhoATC, "{callsign}, contact Sydney Departures {f.dep}."}}, Until: Cond{AltAbove: 1500, Com: "dep"}},
		Step{To: "BBB", Until: Cond{WithinNM: 5, Of: "BBB"}},
		Step{Do: "Fly the hold."},
	)
	f := newFlight(t, l, State{Pos: ptA, AltFt: 100, Squawk: "1200", Com1: "119.900"})
	step := func() int { _, s := f.m.Position(); return s }

	ev := f.fly(3, nil)
	if step() != 0 || !strings.Contains(texts(ev), "instructor: Enter the plan.") || strings.Count(texts(ev), "Enter the plan") != 1 {
		t.Fatalf("step %d:\n%s", step(), texts(ev))
	}
	f.st.Plans = [][]string{{"AAA", "BBB"}, {"AAA", "MECKO", "NOLAN", "bbb"}}
	ev = f.fly(1, nil)
	if step() != 1 || !strings.Contains(texts(ev), "atc: Victor India Quebec, squawk 3241.") {
		t.Fatalf("step %d:\n%s", step(), texts(ev))
	}
	f.st.Squawk = "3241"
	ev = f.fly(1, nil)
	if step() != 2 || !strings.Contains(texts(ev), "contact Sydney Departures 118.400.") {
		t.Fatalf("step %d:\n%s", step(), texts(ev))
	}
	f.st.AltFt = 1600 // above 1500 but not on the frequency yet
	if f.fly(2, nil); step() != 2 {
		t.Fatalf("step %d: ended with only one of two conditions", step())
	}
	f.st.Com1 = "118.400"
	if f.fly(1, nil); step() != 3 {
		t.Fatalf("step %d, want 3", step())
	}
	f.st.Pos = geo.Destination(ptB, 180, 4)
	if f.fly(1, nil); step() != 4 {
		t.Fatalf("step %d, want 4", step())
	}
	// the last step waits for Next
	if f.fly(30, nil); step() != 4 || f.m.Done() {
		t.Fatal("a step with no condition ended by itself")
	}
	f.m.Next()
	if !f.m.Done() || f.m.Step() != nil {
		t.Fatal("the lesson did not end")
	}
	f.m.Back()
	if f.m.Done() || step() != 3 {
		t.Fatalf("Back from the end: done %v, step %d", f.m.Done(), step())
	}
}

// A new step forgets the findings of the one before.
func TestStepChangeClearsFindings(t *testing.T) {
	f := newFlight(t, testLesson(t, Step{AltFt: 3000}, Step{}), State{Pos: ptA, AltFt: 3000})
	f.fly(2, nil)
	f.st.AltFt = 3300
	f.fly(10, nil)
	if len(f.m.Findings()) != 1 {
		t.Fatal("no finding to clear")
	}
	f.m.Next()
	if ev := f.fly(5, nil); len(f.m.Findings()) != 0 || said(ev, KindAltitude, "") {
		t.Fatalf("finding carried into the next step:\n%s", texts(ev))
	}
}

// With no aircraft data the monitor says nothing and does not start.
func TestNoData(t *testing.T) {
	m := NewMonitor(testLesson(t, Step{Do: "Go."}), 0, testResolver)
	if ev := m.Tick(time.Now(), State{}); len(ev) != 0 {
		t.Fatalf("said %v with no data", ev)
	}
}
