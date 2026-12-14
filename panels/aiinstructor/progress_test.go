package aiinstructor

import (
	"strings"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// approachPlan is AAA en route, then the test plate's RNAV 35 from XMPIA,
// with its missed approach back to XMPIF: the legs a navigator lists.
func approachPlan() nav.SharedPlan {
	return nav.SharedPlan{
		Waypoints: []nav.SharedWaypoint{sw("AAA", ptA)},
		Procs:     []nav.SharedProc{{Kind: int(navdb.Approach), Airport: "XMPA", Ident: "R35", Trans: "XMPIA"}},
		Legs:      []nav.SharedWaypoint{sw("AAA", ptA), sw("XMPIA", xIA), sw("XMPIF", xIF), sw("XMPFF", xFF), sw("RW35", xRW), sw("XMPIF", xIF)},
		ActiveLeg: 1,
	}
}

func approachPlates(t *testing.T) map[string]*PlateData {
	t.Helper()
	d, err := BuildPlate(testProcs(), Plate{Airport: "XMPA", Kind: PlateApproach, Name: "R35", Transition: "XMPIA"})
	if err != nil {
		t.Fatal(err)
	}
	return map[string]*PlateData{groupApproach: d}
}

// The legs are sorted into the parts of the plan, with the plate's
// altitudes at each fix, and the missed approach after the MAP.
func TestProgressLegs(t *testing.T) {
	p := NewProgress(1100, 100)
	plates := approachPlates(t)
	if plates[groupApproach].MissedAltFt != 3000 || plates[groupApproach].MissedTo != "XMPIF" {
		t.Fatalf("missed approach: %+v", plates[groupApproach])
	}
	st := State{Valid: true, Pos: geo.Destination(xIA, 180, 20), AltFt: 6000, IASKt: 120, GSKt: 120}
	p.Update(time.Unix(0, 0), approachPlan(), plates, st, 0)
	var got []string
	for _, l := range p.legs {
		got = append(got, l.Ident+":"+l.Group)
	}
	want := "AAA:enroute XMPIA:approach XMPIF:approach XMPFF:approach RW35:approach XMPIF:missed"
	if strings.Join(got, " ") != want {
		t.Fatalf("groups = %s", strings.Join(got, " "))
	}
	if p.Phase() != PhApproach {
		t.Fatalf("phase = %s (%v)", p.Phase(), p.phases)
	}
	if strings.Join(p.phases, ",") != "Taxi,Takeoff,En route,Descent,Approach,Landing" {
		t.Fatalf("phases = %v", p.phases)
	}
	v := p.View(st)
	// AAA is where the plan starts: no leg into it
	if len(v.Groups) != 2 || v.Groups[0].State != "now" || v.Groups[0].Legs[0].State != "now" || v.Groups[0].Legs[2].Role != "Final approach fix" ||
		v.Groups[0].Legs[2].Constraint != "at or above 2400 ft" || v.Groups[0].Legs[3].Constraint != "at 750 ft, 3.0° path" || v.Groups[1].Title != "Missed approach" {
		t.Fatalf("view = %+v", v.Groups)
	}
	if v.Next == nil || v.Next.Ident != "XMPIA" || v.Next.Title != "Start of the approach" || v.Next.ToGoSec == 0 {
		t.Fatalf("next = %+v", v.Next)
	}
}

// The 5Ts light only what the fix asks for.
func TestFiveTs(t *testing.T) {
	p := NewProgress(1100, 100)
	plates := approachPlates(t)
	sp := approachPlan()
	st := State{Valid: true, Pos: xIA, AltFt: 4500, IASKt: 110, GSKt: 120}
	p.Update(time.Unix(0, 0), sp, plates, st, 0)
	lit := func(i int) string {
		var s []string
		for _, x := range p.fiveTs(i, st) {
			if x.On {
				s = append(s, x.Name+": "+x.Text)
			}
		}
		return strings.Join(s, " | ")
	}
	// the IAF: the approach begins, and a turn east
	if s := lit(1); !strings.Contains(s, "Turn right to 090") || !strings.Contains(s, "Talk: Tell ATC you are starting RNAV 35") {
		t.Errorf("XMPIA: %s", s)
	}
	// the IF: a turn north, nothing else
	if s := lit(2); s != "Turn: Turn left to 360" {
		t.Errorf("XMPIF: %s", s)
	}
	// the FAF: straight on; CDI, power for the path, the call
	if s := lit(3); strings.Contains(s, "Turn") || !strings.Contains(s, "Throttle: Power back for about 650 ft/min down the 3.0° path") ||
		!strings.Contains(s, `Talk: "Final, RNAV 35"`) || !strings.Contains(s, "Twist: ") || strings.Contains(s, "Time") {
		t.Errorf("XMPFF: %s", s)
	}
	// the MAP: what to do if going around
	if s := lit(4); !strings.Contains(s, "climb to 3000 ft") || !strings.Contains(s, "Going around") || !strings.Contains(s, "If you go around: turn left to 180") {
		t.Errorf("RW35: %s", s)
	}
	// below the next fix's altitude: climb, with the rate
	st.AltFt = 3000
	if s := lit(1); !strings.Contains(s, "Throttle: Climb to 3500 ft by XMPIF: about ") {
		t.Errorf("climb: %s", s)
	}
}

// progFlight flies a plan straight from fix to fix at 120 kt, sequencing
// the plan as a navigator does, and returns what was said.
func progFlight(t *testing.T, p *Progress, sp nav.SharedPlan, plates map[string]*PlateData, st State, alt func(to string) float64) []Event {
	t.Helper()
	now := time.Unix(1_700_000_000, 0)
	var out []Event
	for sp.ActiveLeg < len(sp.Legs) && sp.ActiveLeg > 0 {
		to := geo.LatLon{Lat: sp.Legs[sp.ActiveLeg].Lat, Lon: sp.Legs[sp.ActiveLeg].Lon}
		for geo.Distance(st.Pos, to) > 120.0/3600 {
			now = now.Add(time.Second)
			st.Pos = geo.Destination(st.Pos, geo.Bearing(st.Pos, to), 120.0/3600)
			// the altitude follows a tick behind, so the fix is crossed at the
			// altitude of the leg into it
			out = append(out, p.Update(now, sp, plates, st, 0)...)
			st.AltFt = alt(sp.Legs[sp.ActiveLeg].Ident)
		}
		st.Pos = to
		if sp.ActiveLeg++; sp.ActiveLeg >= len(sp.Legs)-1 {
			break // the MAP: the navigator suspends there
		}
	}
	return out
}

// Flying the approach: the brief once, a prompt about a minute before each
// fix where there is something to do, "good" at a fix crossed within its
// altitudes, and nothing else.
func TestProgressPrompts(t *testing.T) {
	p := NewProgress(1100, 100)
	sp := approachPlan()
	start := geo.Destination(xIA, 270, 5)
	sp.Legs[0] = sw("AAA", start)
	sp.Waypoints[0] = sw("AAA", start)
	alts := map[string]float64{"XMPIA": 4600, "XMPIF": 3600, "XMPFF": 2500, "RW35": 1500}
	ev := progFlight(t, p, sp, approachPlates(t), State{Valid: true, Pos: start, AltFt: 4600, IASKt: 110, GSKt: 120}, func(to string) float64 { return alts[to] })
	got := texts(ev)
	for _, want := range []string{
		"Approach brief: XMPA RNAV 35, XMPIA transition. Final approach fix XMPFF at or above 2400 ft. Minimum 1100 ft. Missed approach: climb to 3000 ft, to XMPIF.",
		"XMPIA coming up. Check the approach is loaded",
		"XMPIA at 4600 ft. Good.",
		"XMPIF at 3600 ft. Good.",
		"XMPIF coming up. Turn left to 360.",
		"XMPFF coming up. Check the CDI",
		"RW35 coming up.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("not said: %q\n%s", want, got)
		}
	}
	if n := strings.Count(got, "coming up"); n != 4 {
		t.Errorf("%d prompts, want 4:\n%s", n, got)
	}
	if n := strings.Count(got, "Approach brief"); n != 1 {
		t.Errorf("%d briefs:\n%s", n, got)
	}
	// a prompt is about a minute before its fix: XMPIF is 150 s from XMPIA
	// at 120 kt, so its prompt is half way
	for i, e := range ev {
		if strings.Contains(e.Text, "XMPIF coming up") && (i == 0 || !strings.Contains(ev[i-1].Text, "XMPIA")) {
			t.Errorf("the XMPIF prompt is not after XMPIA:\n%s", got)
		}
	}
	v := p.View(State{Valid: true, Pos: xRW, AltFt: 800, GSKt: 100})
	legs := v.Groups[0].Legs
	if !legs[0].Good || legs[0].Result != "crossed 4600 ft, within limits" || legs[1].State != "done" || legs[3].State != "now" {
		t.Fatalf("results = %+v", legs)
	}
}

// A fix on a straight leg with nothing to change gets no prompt.
func TestNoPromptOnAStraightLeg(t *testing.T) {
	a, b, c := ptA, geo.Destination(ptA, 0, 10), geo.Destination(ptA, 0, 20)
	sp := nav.SharedPlan{Waypoints: []nav.SharedWaypoint{sw("AAA", a), sw("MID", b), sw("END", c)}, Legs: []nav.SharedWaypoint{sw("AAA", a), sw("MID", b), sw("END", c)}, ActiveLeg: 1}
	p := NewProgress(0, 100)
	ev := progFlight(t, p, sp, nil, State{Valid: true, Pos: a, AltFt: 5000, IASKt: 120, GSKt: 120}, func(string) float64 { return 5000 })
	if len(ev) != 0 {
		t.Fatalf("said on a straight route:\n%s", texts(ev))
	}
	if p.Phase() != PhEnroute {
		t.Fatalf("phase %s", p.Phase())
	}
}

// The top of descent is called once, a minute before a 3 degree path to
// the approach's first altitude.
func TestTopOfDescent(t *testing.T) {
	sp := approachPlan()
	start := geo.Destination(xIA, 180, 40)
	sp.Legs[0], sp.Waypoints[0] = sw("AAA", start), sw("AAA", start)
	p := NewProgress(0, 100)
	var said []Event
	st := State{Valid: true, Pos: start, AltFt: 9000, IASKt: 140, GSKt: 120}
	now := time.Unix(1_700_000_000, 0)
	plates := approachPlates(t)
	for i := 0; i < 1200 && geo.Distance(st.Pos, xIA) > 1; i++ {
		now = now.Add(time.Second)
		st.Pos = geo.Destination(st.Pos, geo.Bearing(st.Pos, xIA), 120.0/3600)
		for _, e := range p.Update(now, sp, plates, st, 0) {
			if strings.Contains(e.Text, "descent") {
				said = append(said, e)
				// 4500 ft to lose at 318 ft/NM is 14.2 NM; a minute before is 2 NM more
				if d := geo.Distance(st.Pos, xIA); d < 15.5 || d > 16.5 {
					t.Errorf("called %.1f NM out", d)
				}
			}
		}
	}
	if len(said) != 1 || !strings.Contains(said[0].Text, "Top of descent in about a minute: descend to 4500 ft by XMPIA, about 650 ft/min.") {
		t.Fatalf("said:\n%s", texts(said))
	}
	// the en route part sees the aircraft descend: the descent phase
	for i := 0; i < 25; i++ {
		now = now.Add(time.Second)
		st.VSFPM = -700
		p.Update(now, sp, plates, st, 0)
	}
	if p.Phase() != PhApproach && p.Phase() != PhDescent {
		t.Fatalf("phase %s", p.Phase())
	}
}

// On the ground: taxi; the roll: takeoff; climbing away: the plan's phase.
func TestProgressGroundPhases(t *testing.T) {
	a, b := ptA, geo.Destination(ptA, 0, 20)
	sp := nav.SharedPlan{Waypoints: []nav.SharedWaypoint{sw("AAA", a), sw("BBB", b)}, Legs: []nav.SharedWaypoint{sw("AAA", a), sw("BBB", b)}, ActiveLeg: 1}
	p := NewProgress(0, 100)
	now := time.Unix(1_700_000_000, 0)
	st := State{Valid: true, Pos: a, AltFt: 600}
	step := func(s State) string { now = now.Add(time.Second); p.Update(now, sp, nil, s, 0); return p.Phase() }
	if ph := step(st); ph != PhTaxi {
		t.Fatalf("parked: %s", ph)
	}
	st.IASKt = 60
	if ph := step(st); ph != PhTakeoff {
		t.Fatalf("rolling: %s", ph)
	}
	st.AltFt, st.VSFPM, st.IASKt = 1200, 800, 90
	if ph := step(st); ph != PhEnroute {
		t.Fatalf("climbing away: %s", ph)
	}
	st.AltFt, st.VSFPM, st.IASKt = 600, 0, 20
	if ph := step(st); ph != PhLanding {
		t.Fatalf("landed: %s", ph)
	}
}

// On a direct-to a waypoint of the plan, the leg starts where the direct-to
// started: from the south to XMPIA, the turn to XMPIF is to the right.
func TestFiveTsDirectTo(t *testing.T) {
	p := NewProgress(0, 100)
	sp := approachPlan()
	south := geo.Destination(xIA, 180, 10)
	w := sw("XMPIA", xIA)
	sp.Direct, sp.DirectAt, sp.DirectFrom = &w, 2, &nav.SharedPos{Lat: south.Lat, Lon: south.Lon}
	st := State{Valid: true, Pos: geo.Destination(xIA, 180, 3), AltFt: 4500, IASKt: 110, GSKt: 120}
	p.Update(time.Unix(0, 0), sp, approachPlates(t), st, 0)
	if p.active != 1 {
		t.Fatalf("active %d", p.active)
	}
	if ts := p.fiveTs(1, st); !ts[0].On || ts[0].Text != "Turn right to 090" {
		t.Fatalf("turn = %+v", ts[0])
	}
	if v := p.View(st); v.Groups[0].Legs[0].DistNM != 10 || v.Groups[0].Legs[0].Course != 360 {
		t.Fatalf("leg = %+v", v.Groups[0].Legs[0])
	}
}
