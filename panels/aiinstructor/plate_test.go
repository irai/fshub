package aiinstructor

import (
	"math"
	"strings"
	"testing"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// The test plate is a fictional RNAV 35 at XMPA, whose runway is at BBB:
// XMPIA (the IAF, at or above 4500) 5 NM east to XMPIF (at or above 3500),
// then north 5 NM to XMPFF (the FAF, at or above 2400) and 5 NM on a 3
// degree path to RW35 at 750 ft, then a missed approach.
var (
	xRW = ptB
	xFF = geo.Destination(xRW, 180, 5)
	xIF = geo.Destination(xRW, 180, 10)
	xIA = geo.Destination(xIF, 270, 5)
)

func testProcs() *navdb.AirportProcs {
	wp := func(id string, pos geo.LatLon) *navdb.Waypoint { return &navdb.Waypoint{Ident: id, Pos: pos} }
	ia, ifx, ff, rw := wp("XMPIA", xIA), wp("XMPIF", xIF), wp("XMPFF", xFF), wp("RW35", xRW)
	ap := navdb.NewAirportProcs(&navdb.Waypoint{Ident: "XMPA", Pos: xRW, ElevFt: 700}, 0, nil)
	ap.Add(&navdb.Procedure{Kind: navdb.Approach, Ident: "R35", Name: "RNAV 35", RouteType: 'R',
		Transitions: []*navdb.Transition{{Name: "XMPIA", Legs: []navdb.Leg{
			{Type: "IF", Fix: ia, FixIdent: "XMPIA", Desc: "   A", AltDesc: '+', Alt1: 4500},
			{Type: "TF", Fix: ifx, FixIdent: "XMPIF", Desc: "    ", AltDesc: '+', Alt1: 3500}}}},
		Common: []navdb.Leg{
			{Type: "IF", Fix: ifx, FixIdent: "XMPIF", Desc: "    ", AltDesc: '+', Alt1: 3500},
			{Type: "TF", Fix: ff, FixIdent: "XMPFF", Desc: "   F", AltDesc: '+', Alt1: 2400},
			{Type: "TF", Fix: rw, FixIdent: "RW35", Desc: " Y M", AltDesc: ' ', Alt1: 750, VertAngle: -3},
			{Type: "CA", Desc: "  M ", Course: 350, HasCourse: true, AltDesc: '+', Alt1: 3000},
			{Type: "DF", Fix: ifx, FixIdent: "XMPIF", Desc: "    "}}})
	ap.Add(&navdb.Procedure{Kind: navdb.Departure, Ident: "XMP1", Name: "XMP1",
		Runways: []*navdb.Transition{{Name: "RW35", Legs: []navdb.Leg{
			{Type: "CA", Course: 350, HasCourse: true, AltDesc: '+', Alt1: 1200},
			{Type: "DF", Fix: ff, FixIdent: "XMPFF", AltDesc: '-', Alt1: 3000},
			{Type: "TF", Fix: ifx, FixIdent: "XMPIF", AltDesc: 'B', Alt1: 5000, Alt2: 4000}}}}})
	return ap
}

var testPlate = Plate{Airport: "xmpa", Kind: PlateApproach, Name: "rnav35", Transition: "XMPIA"}

// A plate is found by the name a navigator lists it under or by its ident,
// and laid out fix by fix up to the missed approach point.
func TestBuildPlate(t *testing.T) {
	d, err := BuildPlate(testProcs(), testPlate)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range d.Fixes {
		s := f.Ident + " " + f.Alt()
		for flag, on := range map[string]bool{" FAF": f.FAF, " MAP": f.MAP, " final": f.Final, " free": f.Free} {
			if on {
				s += flag
			}
		}
		got = append(got, s)
	}
	want := []string{"XMPIA at or above 4500 ft free", "XMPIF at or above 3500 ft", "XMPFF at or above 2400 ft FAF", "RW35 at 750 ft"}
	for i := range want {
		if i >= len(got) || !strings.HasPrefix(got[i], want[i]) {
			t.Fatalf("fixes = %q", got)
		}
	}
	if len(got) != 4 || !d.Fixes[3].MAP || !d.Fixes[3].Final || d.Fixes[3].AngleDeg != 3 || d.Title != "XMPA rnav35, XMPIA transition" {
		t.Fatalf("fixes = %q, title %q", got, d.Title)
	}
	if d, err = BuildPlate(testProcs(), Plate{Airport: "XMPA", Kind: PlateApproach, Name: "R35"}); err != nil || len(d.Fixes) != 3 {
		t.Fatalf("by ident, vectors: %v %+v", err, d)
	}
	// a departure: a climb on a heading, then direct, so no line to the
	// first fix; "at or below", and a window
	d, err = BuildPlate(testProcs(), Plate{Airport: "XMPA", Kind: PlateDeparture, Name: "XMP1", Runway: "rw35"})
	if err != nil || len(d.Fixes) != 2 || !d.Fixes[0].Free || d.Fixes[0].Alt() != "at or below 3000 ft" || d.Fixes[1].Alt() != "4000 ft to 5000 ft" {
		t.Fatalf("departure: %v %+v", err, d)
	}
	for name, c := range map[string]struct {
		p    Plate
		want string
	}{
		"no such approach":   {Plate{Airport: "XMPA", Kind: PlateApproach, Name: "ILS 17"}, `XMPA has no approach "ILS 17"; it has RNAV 35`},
		"no such transition": {Plate{Airport: "XMPA", Kind: PlateApproach, Name: "RNAV 35", Transition: "NOPE"}, `RNAV 35 has no transition "NOPE"; it has VECTORS, XMPIA`},
		"no arrivals":        {Plate{Airport: "XMPA", Kind: PlateArrival, Name: "X"}, "XMPA has no arrival procedures"},
	} {
		if _, err := BuildPlate(testProcs(), c.p); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	if s, err := d.slice("XMPIF", ""); err != nil || len(s.Fixes) != 1 {
		t.Fatalf("slice: %v %+v", err, s)
	}
	if _, err := d.slice("", "KADAM"); err == nil {
		t.Fatal("a slice to a fix the plate lacks")
	}
}

// plateFlight starts a lesson of one step on the test plate. The plate
// arrives on the third tick, as it does from the gateway.
func plateFlight(t *testing.T, s Step, st State) *flight {
	s.ID, s.Title = "a", "On the plate"
	l := &Lesson{ID: "t", Title: "Test", Plates: map[string]Plate{"app": testPlate}, Parts: []Part{{ID: "p", Title: "Part", Steps: []Step{s}}}}
	if err := l.check(); err != nil {
		t.Fatal(err)
	}
	f := newFlight(t, l, st)
	asked := 0
	f.m.Plates = func(p Plate) (*PlateData, bool, error) {
		if asked++; asked < 3 {
			return nil, false, nil
		}
		d, err := BuildPlate(testProcs(), p)
		return d, true, err
	}
	return f
}

// on is the point d NM from a along the leg a to b.
func on(a, b geo.LatLon, d float64) geo.LatLon { return geo.Destination(a, geo.Bearing(a, b), d) }

// The student is held to the plate: its track leg by leg, the altitude of
// the next fix until it is passed, the altitude at each fix as it is
// crossed, and on the final approach the plate's descent path and the
// tighter track. The lesson adds the minimum, which the plate's data lacks.
// The step ends at the missed approach point.
func TestFlyPlate(t *testing.T) {
	f := plateFlight(t, Step{Plate: "app", MinAltFt: 1200}, State{Pos: on(xIA, xIF, 1), AltFt: 4000})
	state := func() (int, string) { _, to, note := f.m.PlateState(); return to, note }

	if ev := f.fly(2, nil); len(ev) != 0 {
		t.Fatalf("said while the plate was on its way:\n%s", texts(ev))
	}
	if _, note := state(); note != "Fetching the plate from the gateway." {
		t.Fatalf("note = %q", note)
	}
	// established on the first leg, at 4000 ft: above the 3500 ft of XMPIF
	if ev := f.fly(20, nil); len(ev) != 0 {
		t.Fatalf("a finding on the plate:\n%s", texts(ev))
	}
	if to, note := state(); to != 1 || note != "" {
		t.Fatalf("flying to fix %d (%q), want XMPIF", to, note)
	}
	if g := f.m.Gauges(); len(g) != 1 || g[0].Kind != KindTrack || g[0].Limit != 1 {
		t.Fatalf("gauges = %+v", g)
	}

	// past XMPIF and round the corner: nothing to say
	f.st.Pos = on(xIA, xIF, 5.02)
	if ev := f.fly(1, nil); len(ev) != 0 {
		t.Fatalf("said at the turn:\n%s", texts(ev))
	}
	if to, _ := state(); to != 2 {
		t.Fatalf("flying to fix %d, want XMPFF", to)
	}

	// 1.5 NM right of the leg to XMPFF
	f.st.Pos, f.st.AltFt = geo.Destination(on(xIF, xFF, 2), 90, 1.5), 3000
	if ev := f.fly(12, nil); !said(ev, KindTrack, "1.5 miles right of the plate's track, XMPIF to XMPFF. Turn left heading 330 to intercept.") {
		t.Fatalf("no track finding:\n%s", texts(ev))
	}
	// back on it, but below the 2400 ft of the fix ahead
	f.st.Pos, f.st.AltFt = on(xIF, xFF, 3), 2250
	ev := f.fly(1, nil)
	if !said(ev, KindTrack, "back on track") || !said(ev, KindMinimum, "Below the plate's altitude: not below 2400 ft until XMPFF. Climb immediately to 2400 ft.") {
		t.Fatalf("no finding below the segment's altitude:\n%s", texts(ev))
	}
	if got := f.m.Findings(); len(got) != 1 || !got[0].Urgent {
		t.Fatalf("findings = %+v", got)
	}
	f.st.AltFt = 2320 // within the altitude tolerance of 2400
	if f.fly(1, nil); len(f.m.Findings()) != 0 {
		t.Fatalf("findings = %+v", f.m.Findings())
	}

	// across the FAF 150 ft low: said once, as it is crossed
	f.st.Pos, f.st.AltFt = on(xIF, xFF, 5.02), 2250
	ev = f.fly(3, nil)
	if n := strings.Count(texts(ev), "You crossed XMPFF at 2250 ft. The plate has it at or above 2400 ft."); n != 1 {
		t.Fatalf("crossing said %d times:\n%s", n, texts(ev))
	}
	if to, _ := state(); to != 3 {
		t.Fatalf("flying to fix %d, want RW35", to)
	}

	// the final approach: the 3 degree path to 750 ft, 1705 ft at 3 NM
	f.st.Pos, f.st.AltFt = on(xFF, xRW, 2), 1705
	if ev = f.fly(10, nil); len(ev) != 0 {
		t.Fatalf("a finding on the path:\n%s", texts(ev))
	}
	if g := f.m.Gauges(); len(g) != 2 || g[0].Kind != KindPath || g[1].Kind != KindTrack || g[1].Limit != 0.3 {
		t.Fatalf("gauges on final = %+v", g)
	}
	f.st.AltFt = 1905
	if ev = f.fly(6, nil); !said(ev, KindPath, "200 ft high at 3.0 miles from RW35; you should be at 1710 ft. Increase your rate of descent.") {
		t.Fatalf("no path finding:\n%s", texts(ev))
	}
	// 0.4 NM off the final track is outside its 0.3 NM
	f.st.Pos, f.st.AltFt = geo.Destination(on(xFF, xRW, 2.5), 90, 0.4), 1546
	ev = f.fly(11, nil)
	if !said(ev, KindPath, "back on the path") || !said(ev, KindTrack, "0.4 miles right of the plate's track, XMPFF to RW35.") {
		t.Fatalf("no track finding on final:\n%s", texts(ev))
	}
	// below the lesson's minimum, which has no tolerance
	f.st.Pos, f.st.AltFt = on(xFF, xRW, 4), 1150
	if ev = f.fly(1, nil); !said(ev, KindMinimum, "Below the minimum altitude. Climb immediately to 1200 ft.") {
		t.Fatalf("no finding below the minimum:\n%s", texts(ev))
	}

	// past the missed approach point: no crossing check there, and the step ends
	f.st.Pos, f.st.AltFt = on(xFF, xRW, 5.02), 1200
	ev = f.fly(2, nil)
	if !f.m.Done() || !strings.Contains(texts(ev), "Lesson complete.") || strings.Contains(texts(ev), "You crossed") {
		t.Fatalf("the step did not end at the missed approach point:\n%s", texts(ev))
	}
	d := f.m.Debrief(f.now)
	if d.Raised[KindCrossing] != 1 || d.Raised[KindTrack] != 2 || d.Raised[KindMinimum] != 2 || d.Raised[KindPath] != 1 || !d.Steps[0].Checked {
		t.Fatalf("debrief = %+v", d)
	}
}

// A step can cover part of a plate, and its own track tolerance replaces
// the plate's.
func TestPlatePartAndTolerance(t *testing.T) {
	f := plateFlight(t, Step{Plate: "app", PlateFrom: "XMPIF", PlateTo: "XMPFF", TrackNM: 0.5}, State{Pos: geo.Destination(on(xIF, xFF, 1), 90, 0.7), AltFt: 3000})
	if ev := f.fly(15, nil); !said(ev, KindTrack, "0.7 miles right of the plate's track, XMPIF to XMPFF.") {
		t.Fatalf("no finding at 0.7 NM with a 0.5 NM tolerance:\n%s", texts(ev))
	}
	if d, _, _ := f.m.PlateState(); d == nil || len(d.Fixes) != 2 {
		t.Fatalf("plate = %+v", d)
	}
	f.st.Pos = on(xIF, xFF, 5.02)
	if f.fly(2, nil); !f.m.Done() {
		t.Fatal("the step did not end at plate_to")
	}
}

// Just past a final approach fix with a turn, the track is held to the leg
// before (the aircraft is on it), but the descent path still ends at the
// runway, not at the fix just passed.
func TestPathNearTheFAF(t *testing.T) {
	ifx := geo.Destination(xFF, 270, 5)
	f := plateFlight(t, Step{Plate: "app"}, State{Pos: on(ifx, xFF, 4.75), AltFt: 2400})
	f.m.Plates = func(Plate) (*PlateData, bool, error) {
		return &PlateData{Title: "XMPA turn at the FAF", Kind: PlateApproach, Fixes: []PlateFix{
			{Ident: "XMPIF", Pos: ifx, MinFt: 3000, Free: true},
			{Ident: "XMPFF", Pos: xFF, MinFt: 2400, FAF: true},
			{Ident: "RW35", Pos: xRW, MinFt: 750, MaxFt: 750, AngleDeg: 3, MAP: true, Final: true}}}, true, nil
	}
	if ev := f.fly(8, nil); said(ev, KindPath, "") {
		t.Fatalf("a path finding at the FAF, on the path:\n%s", texts(ev))
	}
	if _, to, _ := f.m.PlateState(); to != 2 {
		t.Fatalf("flying to fix %d, want RW35", to)
	}
	if g := f.m.Gauges(); len(g) == 0 || g[0].Kind != KindPath || math.Abs(g[0].Value) > 100 {
		t.Fatalf("gauges = %+v", g)
	}
}

// On a straight-in the leg before the final approach fix and the final are
// one line. Before the fix the aircraft is held to the leg it is on, with
// its tolerance, not the final's.
func TestStraightInBeforeTheFAF(t *testing.T) {
	f := plateFlight(t, Step{Plate: "app"}, State{Pos: on(xIF, xFF, 4.2), AltFt: 2500})
	for i := 0; i < 8; i++ {
		f.st.Pos = on(xIF, xFF, 4.2+0.02*float64(i))
		f.fly(1, nil)
		if i < 2 {
			continue // the plate is on its way
		}
		if g := f.m.Gauges(); len(g) != 1 || g[0].Kind != KindTrack || g[0].Limit != 1 {
			t.Fatalf("%d s: gauges = %+v", i, g)
		}
	}
}

// With no plate to be had the instructor says so once, the page has the
// reason, and the rest of the step is still checked.
func TestPlateMissing(t *testing.T) {
	f := plateFlight(t, Step{Plate: "app", MinAltFt: 1200}, State{Pos: xIF, AltFt: 3000})
	f.m.L.Plates["app"] = Plate{Airport: "XMPA", Kind: PlateApproach, Name: "RNAV 36"}
	ev := f.fly(40, nil)
	want := `I can't check you against the plate XMPA RNAV 36: XMPA has no approach "RNAV 36"; it has RNAV 35.`
	if n := strings.Count(texts(ev), want); n != 1 {
		t.Fatalf("said %d times:\n%s", n, texts(ev))
	}
	if _, _, note := f.m.PlateState(); !strings.Contains(note, "it has RNAV 35") {
		t.Fatalf("note = %q", note)
	}
	f.st.AltFt = 1100
	if ev = f.fly(1, nil); !said(ev, KindMinimum, "Climb immediately to 1200 ft.") {
		t.Fatalf("the minimum is not checked without the plate:\n%s", texts(ev))
	}

	f = plateFlight(t, Step{Plate: "app"}, State{Pos: xIF, AltFt: 3000})
	f.m.Plates = nil
	if ev = f.fly(5, nil); strings.Count(texts(ev), "this host has no procedure data") != 1 {
		t.Fatalf("no source:\n%s", texts(ev))
	}
}
