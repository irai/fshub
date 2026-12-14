package aiinstructor

import (
	"errors"
	"strings"
	"testing"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

func sw(id string, p geo.LatLon) nav.SharedWaypoint {
	return nav.SharedWaypoint{Ident: id, Kind: "Intersection", Lat: p.Lat, Lon: p.Lon}
}

// testPlan is a plan from XMPA on the XMP1 departure, en route AAA, back on
// the RNAV 35 approach from XMPIA. Its legs are the departure's, AAA, then
// the approach's, as a navigator lists them.
func testPlan() nav.SharedPlan {
	return nav.SharedPlan{
		Waypoints: []nav.SharedWaypoint{sw("AAA", ptA)},
		Procs: []nav.SharedProc{
			{Kind: int(navdb.Departure), Airport: "XMPA", Ident: "XMP1", Runway: "RW35"},
			{Kind: int(navdb.Approach), Airport: "XMPA", Ident: "R35", Trans: "XMPIA"},
		},
		Legs: []nav.SharedWaypoint{sw("XMPFF", xFF), sw("XMPIF", xIF), sw("AAA", ptA), sw("XMPIA", xIA), sw("XMPIF", xIF), sw("XMPFF", xFF), sw("RW35", xRW)},
	}
}

// A plan becomes a lesson of a part for each thing it has, in the order
// flown, and the approach takes the minimum the student gave.
func TestPlanLesson(t *testing.T) {
	l, err := PlanLesson(testPlan(), 1100, nil)
	if err != nil {
		t.Fatal(err)
	}
	var parts []string
	for _, p := range l.Parts {
		parts = append(parts, p.ID)
	}
	if strings.Join(parts, ",") != "departure,enroute,approach" {
		t.Fatalf("parts = %v", parts)
	}
	app := l.Parts[2].Steps[0]
	if app.Plate != "approach" || app.MinAltFt != 1100 || !strings.Contains(app.Do, "1100 ft") {
		t.Fatalf("approach step = %+v", app)
	}
	if en := l.Parts[1].Steps[0]; !en.FollowPlan || !en.HoldLevel || !l.Checks(&en) {
		t.Fatalf("en route step = %+v", en)
	}
	if l.Summary != "XMPA XMP1 departure, RW35, then AAA, then XMPA R35, XMPIA transition" {
		t.Fatalf("summary = %q", l.Summary)
	}
	if l.Limits.BankMaxDeg != planBankDeg {
		t.Fatalf("limits = %+v", l.Limits)
	}

	// an approach alone, with vectors to final: no en route part, and the
	// final segments only
	sp := nav.SharedPlan{Procs: []nav.SharedProc{{Kind: int(navdb.Approach), Airport: "xmpa", Ident: "R35", Trans: navdb.VectorsOption}},
		Legs: []nav.SharedWaypoint{sw("XMPIF", xIF), sw("XMPFF", xFF), sw("RW35", xRW)}}
	if l, err = PlanLesson(sp, 0, nil); err != nil || len(l.Parts) != 1 || l.Plates["approach"].Transition != "" ||
		!strings.Contains(l.Parts[0].Steps[0].Do, "no minimum") {
		t.Fatalf("approach alone: %v %+v", err, l)
	}
	if _, err := PlanLesson(nav.SharedPlan{}, 0, nil); !errors.Is(err, ErrNoPlan) {
		t.Fatalf("no plan: %v", err)
	}
	if _, err := PlanLesson(testPlan(), -5, nil); err == nil {
		t.Fatal("a negative minimum")
	}
}

// The active leg says which part of the plan the aircraft is on.
func TestPlanLeg(t *testing.T) {
	sp := testPlan()
	for _, c := range []struct {
		active int
		phase  string
		last   bool
	}{{1, PhaseDeparture, false}, {2, PhaseEnroute, false}, {3, PhaseTerminal, false}, {6, PhaseTerminal, true}} {
		sp.ActiveLeg = c.active
		l := planLeg(sp)
		if !l.Valid || !l.HaveFrom || l.Phase != c.phase || l.Last != c.last || l.To != sp.Legs[c.active].Ident {
			t.Errorf("active %d: %+v", c.active, l)
		}
	}
	// a direct-to a plan waypoint is on its part; its course starts where
	// the navigator says
	sp.ActiveLeg, sp.DirectAt = 0, 4
	sp.Direct = &sp.Legs[3]
	sp.DirectFrom = &nav.SharedPos{Lat: ptB.Lat, Lon: ptB.Lon}
	if l := planLeg(sp); l.Phase != PhaseTerminal || !l.HaveFrom || l.FromPos != ptB {
		t.Errorf("direct-to the IAF: %+v", l)
	}
	sp.OBS = true
	if l := planLeg(sp); l.Valid {
		t.Errorf("OBS: %+v", l)
	}

	// procedures only: the plan does not say which
	sp = testPlan()
	sp.Waypoints, sp.ActiveLeg = nil, 3
	sp.Legs = append(sp.Legs[:2:2], sp.Legs[3:]...)
	if l := planLeg(sp); l.Phase != "" {
		t.Errorf("procedures only: %+v", l)
	}
}

// The lesson starts at the part the navigator is flying; where the plan
// does not tell, the plates' fixes do.
func TestPlanStart(t *testing.T) {
	l, err := PlanLesson(testPlan(), 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	fixes := func(part string) ([]string, bool) {
		switch part {
		case "departure":
			return []string{"XMPFF", "XMPIF"}, true
		case "approach":
			return []string{"XMPIA", "XMPIF", "XMPFF", "RW35"}, true
		}
		return nil, false
	}
	for _, c := range []struct {
		leg  PlanLeg
		want string
	}{
		{PlanLeg{}, "departure"},
		{PlanLeg{Valid: true, Phase: PhaseEnroute}, "enroute"},
		{PlanLeg{Valid: true, Phase: PhaseTerminal, To: "XMPIA"}, "approach"},
		// procedures only: a climb to an altitude is on the departure, a fix
		// of the approach only past it
		{PlanLeg{Valid: true, To: "(1200)"}, "departure"},
		{PlanLeg{Valid: true, To: "XMPIF"}, "departure"},
		{PlanLeg{Valid: true, To: "RW35"}, "approach"},
	} {
		if got := l.Parts[planStart(l, c.leg, fixes)].ID; got != c.want {
			t.Errorf("%+v: part %s, want %s", c.leg, got, c.want)
		}
	}
}

// A step that holds the level the student chose: none on the ground or in
// the climb; the level-off is the level; drifting off it is a finding;
// a deliberate climb is not, and the next level-off is the new level.
func TestHoldLevel(t *testing.T) {
	f := newFlight(t, testLesson(t, Step{HoldLevel: true}), State{Pos: ptA, AltFt: 600, IASKt: 0})
	f.fly(30, nil)
	if f.m.Level() != 0 {
		t.Fatalf("a level on the ground: %v", f.m.Level())
	}
	f.st.IASKt = 120
	ev := f.fly(90, func(st *State) {
		if st.AltFt, st.VSFPM = st.AltFt+50, 600; st.AltFt >= 5000 {
			st.AltFt, st.VSFPM = 5030, 0
		}
	})
	if said(ev, KindAltitude, "") || f.m.Level() != 0 {
		t.Fatalf("level %v during the climb:\n%s", f.m.Level(), texts(ev))
	}
	f.fly(21, nil)
	if f.m.Level() != 5000 {
		t.Fatalf("level = %v, want 5000", f.m.Level())
	}
	f.st.AltFt = 5160 // drifted up, slowly
	if ev = f.fly(6, nil); !said(ev, KindAltitude, "160 ft high. Descend to 5000 ft, the level you were holding.") {
		t.Fatalf("no finding for the drift:\n%s", texts(ev))
	}
	f.st.AltFt = 5000
	if ev = f.fly(2, nil); !said(ev, KindAltitude, "back on altitude") {
		t.Fatalf("not acknowledged:\n%s", texts(ev))
	}
	// a deliberate climb to 7000
	ev = f.fly(60, func(st *State) {
		if st.AltFt, st.VSFPM = st.AltFt+40, 600; st.AltFt >= 7000 {
			st.AltFt, st.VSFPM = 7000, 0
		}
	})
	if said(ev, KindAltitude, "") {
		t.Fatalf("a finding for the climb:\n%s", texts(ev))
	}
	f.fly(21, nil)
	if f.m.Level() != 7000 {
		t.Fatalf("new level = %v, want 7000", f.m.Level())
	}
}

// A step that follows the plan holds the aircraft to the navigator's active
// leg, whatever it is, and ends when the leg is on the arrival or the
// approach.
func TestFollowPlan(t *testing.T) {
	leg := PlanLeg{Valid: true, HaveFrom: true, From: "AAA", To: "BBB", FromPos: ptA, ToPos: ptB, Phase: PhaseEnroute}
	f := newFlight(t, testLesson(t, Step{FollowPlan: true}), State{Pos: ptA, AltFt: 5000, IASKt: 120, Leg: leg})
	f.fly(5, func(st *State) { st.Pos = geo.Destination(st.Pos, 0, 0.03) })
	f.st.Pos = geo.Destination(f.st.Pos, 90, 2)
	if ev := f.fly(12, nil); !said(ev, KindTrack, "2.0 miles right of the flight plan's track, AAA to BBB. Turn left") {
		t.Fatalf("no track finding:\n%s", texts(ev))
	}
	f.st.Leg.Phase = PhaseTerminal
	f.fly(1, nil)
	if !f.m.Done() {
		t.Fatal("the step did not end on the approach")
	}

	// on the ground the track is not checked
	f = newFlight(t, testLesson(t, Step{FollowPlan: true}), State{Pos: geo.Destination(ptA, 90, 2), Leg: leg})
	if ev := f.fly(20, nil); said(ev, KindTrack, "") {
		t.Fatalf("a track finding on the ground:\n%s", texts(ev))
	}
	// the last waypoint ends it too
	leg.Phase, leg.Last = PhaseEnroute, true
	f = newFlight(t, testLesson(t, Step{FollowPlan: true}), State{Pos: geo.Destination(ptB, 180, 0.5), IASKt: 100, Leg: leg})
	if f.fly(1, nil); !f.m.Done() {
		t.Fatal("the step did not end at the last waypoint")
	}
}

// A plan's approach is flown on its plate, found by the procedure's ident
// and shown by its name.
func TestPlanApproachPlate(t *testing.T) {
	sp := nav.SharedPlan{Procs: []nav.SharedProc{{Kind: int(navdb.Approach), Airport: "XMPA", Ident: "R35", Trans: "XMPIA"}},
		Legs: []nav.SharedWaypoint{sw("XMPIA", xIA), sw("XMPIF", xIF), sw("XMPFF", xFF), sw("RW35", xRW)}}
	l, err := PlanLesson(sp, 1100, nil)
	if err != nil {
		t.Fatal(err)
	}
	f := newFlight(t, l, State{Pos: geo.Destination(xIA, 270, 3), AltFt: 4600, IASKt: 110})
	f.m.Plates = func(p Plate) (*PlateData, bool, error) {
		d, err := BuildPlate(testProcs(), p)
		return d, true, err
	}
	f.fly(2, nil)
	d, _, note := f.m.PlateState()
	if d == nil || d.Title != "XMPA RNAV 35, XMPIA transition" || len(d.Fixes) != 4 {
		t.Fatalf("plate: %q %+v", note, d)
	}
	// below the minimum before the missed approach point
	f.st.Pos, f.st.AltFt = on(xFF, xRW, 2), 1000
	if ev := f.fly(1, nil); !said(ev, KindMinimum, "Climb immediately to 1100 ft") {
		t.Fatalf("no minimum finding:\n%s", texts(ev))
	}
}

// The lesson follows the plan the student changes.
func TestPlanKey(t *testing.T) {
	a, b := testPlan(), testPlan()
	b.ActiveLeg = 3
	if planKey(a) != planKey(b) {
		t.Fatal("the active leg changed the plan")
	}
	b.Procs[1].Trans = navdb.VectorsOption
	if planKey(a) == planKey(b) {
		t.Fatal("a new transition is the same plan")
	}
}
