package aiinstructor

import (
	"math"
	"strings"
	"testing"

	"github.com/irai/fshub/gns/geo"
)

// On a 3 degree path to 1000 ft at BBB the aircraft is held to the path's
// altitude at its distance: on it nothing is said, below it and above it
// are findings with the altitude it should be at, and the page has a gauge.
func TestPathAngle(t *testing.T) {
	l := testLesson(t, Step{From: "AAA", To: "BBB", Path: Path{AngleDeg: 3, ToAltFt: 1000, FromAltFt: 4000}})
	at := func(nm float64) float64 { return 1000 + nm*ftPerNM*math.Tan(3*math.Pi/180) } // 318 ft per NM
	pos := func(nm float64) geo.LatLon { return geo.Destination(ptB, 180, nm) }

	// level at 4000 ft until the path comes down to it (9.4 NM), then down it
	nm := 15.0
	f := newFlight(t, l, State{Pos: pos(nm), AltFt: 4000})
	ev := f.fly(300, func(st *State) {
		nm -= 0.03 // 108 kt
		st.Pos, st.AltFt = pos(nm), math.Min(4000, at(nm))
	})
	if said(ev, KindPath, "") || said(ev, KindTrack, "") {
		t.Fatalf("a finding on the path:\n%s", texts(ev))
	}
	g := f.m.Gauges()
	if len(g) != 2 || g[0].Kind != KindPath || g[0].Limit != 100 || math.Abs(g[0].Value) > 1 || g[1].Kind != KindTrack {
		t.Fatalf("gauges = %+v", g)
	}

	// 150 ft low at 5 NM, where the path is at 2592 ft
	f.st.Pos, f.st.AltFt = pos(5), at(5)-150
	if ev = f.fly(4, nil); said(ev, KindPath, "") {
		t.Fatalf("said before the deviation lasted:\n%s", texts(ev))
	}
	if ev = f.fly(3, nil); !said(ev, KindPath, "150 ft low at 5.0 miles from BBB; you should be at 2590 ft. Reduce your rate of descent.") {
		t.Fatalf("no low finding:\n%s", texts(ev))
	}
	f.st.AltFt = at(5)
	if ev = f.fly(1, nil); !said(ev, KindPath, "back on the path") {
		t.Fatalf("return not acknowledged:\n%s", texts(ev))
	}
	f.st.AltFt = at(5) + 200
	if ev = f.fly(6, nil); !said(ev, KindPath, "200 ft high") || !said(ev, KindPath, "Increase your rate of descent.") {
		t.Fatalf("no high finding:\n%s", texts(ev))
	}
	if d := f.m.Debrief(f.now); d.Steps[0].MaxPathFt != 200 || d.Raised[KindPath] != 2 {
		t.Fatalf("debrief = %+v", d)
	}
}

// With no angle the path is a straight line between the altitudes at From
// and To, and a step's own tolerance replaces the lesson's.
func TestPathBetweenFixes(t *testing.T) {
	l := testLesson(t, Step{From: "AAA", To: "BBB", Path: Path{FromAltFt: 5000, ToAltFt: 3000, TolFt: 300}})
	half := geo.Destination(ptA, 0, geo.Distance(ptA, ptB)/2)
	f := newFlight(t, l, State{Pos: half, AltFt: 4250}) // 250 ft above the 4000 ft of half way
	if ev := f.fly(20, nil); said(ev, KindPath, "") {
		t.Fatalf("a finding within the step's tolerance:\n%s", texts(ev))
	}
	f.st.AltFt = 3650
	if ev := f.fly(6, nil); !said(ev, KindPath, "Descent path. 350 ft low at ") || !said(ev, KindPath, " miles from BBB; you should be at 4000 ft.") {
		t.Fatalf("no finding:\n%s", texts(ev))
	}
}

// Above a maximum altitude is a finding, with no tolerance.
func TestMaximumAltitude(t *testing.T) {
	f := newFlight(t, testLesson(t, Step{MaxAltFt: 2500}), State{Pos: ptA, AltFt: 2500})
	if ev := f.fly(10, nil); said(ev, KindMaximum, "") {
		t.Fatalf("a finding at the maximum:\n%s", texts(ev))
	}
	f.st.AltFt = 2540
	if ev := f.fly(6, nil); !said(ev, KindMaximum, "Descend to 2500 ft or below.") {
		t.Fatalf("no finding:\n%s", texts(ev))
	}
}

// An assigned heading: the student has time to turn onto it, is then held
// to it, and is told which way to turn. Heading 360 is north.
func TestHeading(t *testing.T) {
	f := newFlight(t, testLesson(t, Step{Com: "dep", HdgDeg: 360}), State{Pos: ptA, HaveAtt: true, HdgMag: 180, Com1: "118.400"})
	ev := f.fly(60, func(st *State) { st.HdgMag = geo.Norm360(st.HdgMag + 3) }) // a rate one turn
	if said(ev, KindHeading, "") {
		t.Fatalf("a finding during the turn:\n%s", texts(ev))
	}
	if g := f.m.Gauges(); len(g) != 1 || g[0].Kind != KindHeading {
		t.Fatalf("gauges = %+v", g)
	}
	f.st.HdgMag = 348
	if ev = f.fly(8, nil); said(ev, KindHeading, "") {
		t.Fatalf("said before the deviation lasted:\n%s", texts(ev))
	}
	if ev = f.fly(4, nil); !said(ev, KindHeading, "You are on 348; your assigned heading is 360. Turn right.") {
		t.Fatalf("no finding:\n%s", texts(ev))
	}
	f.st.HdgMag = 2
	if ev = f.fly(1, nil); !said(ev, KindHeading, "on heading") {
		t.Fatalf("return not acknowledged:\n%s", texts(ev))
	}

	// never turned onto it: said after the time to turn
	f = newFlight(t, testLesson(t, Step{HdgDeg: 90}), State{Pos: ptA, HaveAtt: true, HdgMag: 200})
	if ev = f.fly(89, nil); said(ev, KindHeading, "") {
		t.Fatalf("said before the student had time to turn:\n%s", texts(ev))
	}
	if ev = f.fly(3, nil); !said(ev, KindHeading, "your planned heading is 090. Turn left.") {
		t.Fatalf("no finding:\n%s", texts(ev))
	}
	// with no attitude on the bus the heading is not checked
	f = newFlight(t, testLesson(t, Step{HdgDeg: 90}), State{Pos: ptA})
	if ev = f.fly(120, nil); said(ev, KindHeading, "") {
		t.Fatalf("a heading finding with no heading:\n%s", texts(ev))
	}
}

// The limits: speed, bank and rate of descent. A step's limits replace the
// lesson's, and the minimum speed is silent on the ground.
func TestLimits(t *testing.T) {
	l := testLesson(t, Step{}, Step{Limits: Limits{IASMaxKt: 90, SinkMaxFPM: 1000}})
	l.Limits = Limits{IASMinKt: 70, IASMaxKt: 140, BankMaxDeg: 30}
	f := newFlight(t, l, State{Pos: ptA, IASKt: 0, HaveAtt: true})
	if ev := f.fly(20, nil); said(ev, KindSpeed, "") {
		t.Fatalf("a speed finding on the ground:\n%s", texts(ev))
	}
	f.st.IASKt, f.st.BankDeg = 100, -28
	if ev := f.fly(20, nil); len(ev) != 0 {
		t.Fatalf("a finding within the limits:\n%s", texts(ev))
	}
	f.st.IASKt = 64
	ev := f.fly(4, nil)
	if !said(ev, KindSpeed, "64 knots; not below 70. Lower the nose and add power.") {
		t.Fatalf("no slow finding:\n%s", texts(ev))
	}
	if got := f.m.Findings(); len(got) != 1 || !got[0].Urgent {
		t.Fatalf("findings = %+v", got)
	}
	f.st.IASKt, f.st.BankDeg = 100, -42
	ev = f.fly(4, nil)
	if !said(ev, KindSpeed, "back in limits") || !said(ev, KindBank, "42 degrees; no more than 30.") {
		t.Fatalf("speed not cleared or bank not called:\n%s", texts(ev))
	}

	// the next step is the approach: slower, and a limit on the descent
	f.st.BankDeg = 0
	f.m.Next()
	f.st.VSFPM = -1230
	ev = f.fly(4, nil)
	if !said(ev, KindSpeed, "100 knots; not above 90. Reduce power.") || !said(ev, KindSink, "1250 feet per minute down; no more than 1000.") {
		t.Fatalf("the step's limits are not in effect:\n%s", texts(ev))
	}
	if got := f.m.Findings(); len(got) != 2 || got[0].Kind != KindSink || !got[0].Urgent {
		t.Fatalf("findings = %+v", got)
	}
}

// The altimeter setting is checked once the student has had time to set it.
func TestQNH(t *testing.T) {
	l := testLesson(t, Step{}, Step{QNHhPa: 1021})
	l.QNHhPa = 1013
	f := newFlight(t, l, State{Pos: ptA, BaroHPa: 1009})
	if ev := f.fly(29, nil); said(ev, KindQNH, "") {
		t.Fatalf("said before the settle time:\n%s", texts(ev))
	}
	if ev := f.fly(2, nil); !said(ev, KindQNH, "You have 1009; the QNH is 1013.") {
		t.Fatalf("no finding:\n%s", texts(ev))
	}
	f.st.BaroHPa = 1013
	f.fly(1, nil)
	f.m.Next()
	if ev := f.fly(40, nil); !said(ev, KindQNH, "the QNH is 1021") || len(f.m.Findings()) != 1 {
		t.Fatalf("the step's QNH is not checked:\n%s", texts(ev))
	}
	f.st.BaroHPa = 0 // the bus has no altimeter setting: not checked
	if f.fly(1, nil); len(f.m.Findings()) != 0 {
		t.Fatalf("findings = %+v", f.m.Findings())
	}
}

// The debrief counts the time in each checked step and the part of it
// with a finding in effect, and says what to work on. A step that checks
// nothing does not count toward the score.
func TestDebrief(t *testing.T) {
	l := testLesson(t, Step{Title: "Brief"}, Step{Title: "Cruise", AltFt: 4000, From: "AAA", To: "BBB"})
	f := newFlight(t, l, State{Pos: geo.Destination(ptA, 0, 10), AltFt: 4000})
	f.fly(100, nil) // the briefing: nothing checked
	f.m.Next()
	f.fly(60, nil)
	f.st.AltFt = 4260
	f.fly(25, nil) // a finding after 5 s, in effect for the 20 s that follow
	f.st.AltFt = 4000
	f.fly(15, nil)
	d := f.m.Debrief(f.now)
	if len(d.Steps) != 2 || d.Steps[0].Checked || !d.Steps[1].Checked {
		t.Fatalf("steps = %+v", d.Steps)
	}
	s := d.Steps[1]
	if s.Title != "Cruise" || s.Seconds != 100 || s.OutSeconds != 20 || s.Out[KindAltitude] != 20 || s.Count[KindAltitude] != 1 || s.MaxAltFt != 260 {
		t.Fatalf("cruise = %+v", s)
	}
	if d.Seconds != 100 || d.Score != 80 || d.Done {
		t.Fatalf("debrief = %+v", d)
	}
	if want := "You were within the limits 80% of the time. Corrections: altitude 1. Work on your altitude."; d.Summary != want {
		t.Fatalf("summary = %q", d.Summary)
	}
	f.m.Next()
	if ev := f.fly(1, nil); len(ev) != 0 {
		t.Fatalf("said after the end: %v", ev)
	}
	if d = f.m.Debrief(f.now.Add(1e12)); !d.Done || !d.Ended.Equal(f.now.Add(-1e9)) {
		t.Fatalf("the debrief of a finished lesson does not end when the lesson did: %+v", d)
	}

	// a clean flight
	f = newFlight(t, l, State{Pos: geo.Destination(ptA, 0, 10), AltFt: 4000})
	f.m.Next()
	f.fly(30, nil)
	if d = f.m.Debrief(f.now); d.Score != 100 || !strings.HasPrefix(d.Summary, "No corrections") {
		t.Fatalf("debrief = %+v", d)
	}
}
