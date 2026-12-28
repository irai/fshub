package nav

import (
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// lineWpts are fixes 30 NM apart going north, AAA to DDD.
func lineWpts() []*navdb.Waypoint {
	p := geo.LatLon{Lat: -34, Lon: 151}
	var ws []*navdb.Waypoint
	for i, id := range []string{"AAA", "BBB", "CCC", "DDD"} {
		ws = append(ws, &navdb.Waypoint{Ident: id, Kind: navdb.Intersection, Pos: geo.Destination(p, 0, 30*float64(i)), MagVar: math.NaN()})
	}
	return ws
}

func planIdents(fp *FlightPlan) string {
	var out []string
	for _, w := range fp.Waypoints {
		id := w.Ident
		if fp.Leg(w).IsUserHold() {
			id = "(" + id + ")"
		}
		out = append(out, id)
	}
	return strings.Join(out, ", ")
}

func TestATKOrder(t *testing.T) {
	fp := &FlightPlan{Waypoints: lineWpts()}
	if lo, hi := fp.ATKLimits(1); lo != -30 || hi != 30 {
		t.Errorf("limits at BBB %d to %d, want -30 to 30", lo, hi)
	}
	if lo, hi := fp.ATKLimits(0); lo != 0 || hi != 30 {
		t.Errorf("limits at the first waypoint %d to %d", lo, hi)
	}
	if lo, hi := fp.ATKLimits(3); lo != -30 || hi != 0 {
		t.Errorf("limits at the last waypoint %d to %d", lo, hi)
	}
	fp.SetHold(1, UserHold{Course: 0, Time: time.Minute})
	bbb := func() int {
		for i, w := range fp.Waypoints {
			if w.Ident == "BBB" {
				return i
			}
		}
		return -1
	}
	for _, nm := range []int{-10, -20, 20, 5, -15} {
		if _, err := fp.InsertATK(bbb(), nm); err != nil {
			t.Fatalf("%d: %v", nm, err)
		}
	}
	// in order along the legs, "after" going behind the hold (trainer)
	want := "AAA, BBB -20, BBB -15, BBB -10, BBB, (BBB), BBB +5, BBB +20, CCC, DDD"
	if got := planIdents(fp); got != want {
		t.Fatalf("plan %s\nwant %s", got, want)
	}
	// the limits ignore the ATK waypoints on the leg (trainer)
	if lo, hi := fp.ATKLimits(bbb()); lo != -30 || hi != 30 {
		t.Errorf("limits with ATK waypoints %d to %d", lo, hi)
	}
	for _, c := range []struct {
		nm   int
		want error
	}{{0, ErrATK}, {5, ErrATK}, {31, ErrATKRange}, {-31, ErrATKRange}} {
		if _, err := fp.InsertATK(bbb(), c.nm); !errors.Is(err, c.want) {
			t.Errorf("%d: %v, want %v", c.nm, err, c.want)
		}
	}
	w := fp.Waypoints[1]
	if d := geo.Distance(w.Pos, fp.Waypoints[bbb()].Pos); math.Abs(d-20) > 0.01 {
		t.Errorf("BBB -20 is %.2f NM from BBB", d)
	}
	if w.Name != "20.0 NM Before BBB" {
		t.Errorf("name %q", w.Name)
	}
	// removing the reference keeps its ATK waypoints and removes its hold
	// (trainer)
	fp.Remove(bbb())
	if got := planIdents(fp); got != "AAA, BBB -20, BBB -15, BBB -10, BBB +5, BBB +20, CCC, DDD" {
		t.Errorf("after removing BBB: %s", got)
	}
	// an ATK waypoint is no reference itself
	if fp.CanATK(1) {
		t.Error("an ATK waypoint can be a reference")
	}
}

// TestATKActiveLeg: an ATK waypoint added on the active leg ahead of the
// aircraft is flown to next; one behind it is not; other legs do not change.
func TestATKActiveLeg(t *testing.T) {
	for _, c := range []struct {
		name   string
		at     float64 // aircraft, NM from AAA
		i, nm  int
		wantTo string
	}{
		{"ahead", 5, 1, -10, "BBB -10"},
		{"behind", 25, 1, -10, "BBB"},
		{"earlier leg", 35, 1, -10, "CCC"},
		{"later leg", 5, 2, -10, "BBB"},
	} {
		e := New()
		ws := lineWpts()
		e.ActivatePlan(&FlightPlan{Waypoints: ws})
		if c.at > 30 {
			e.ActivateLeg(2)
		}
		m := newSim(t, e, geo.Destination(ws[0].Pos, 0, c.at), 0, 120)
		m.step()
		if err := e.AddATK(c.i, c.nm); err != nil {
			t.Fatal(err)
		}
		if got := e.Plan().Waypoints[e.ActiveIndex()].Ident; got != c.wantTo {
			t.Errorf("%s: active waypoint %s, want %s", c.name, got, c.wantTo)
		}
	}
}

// TestATKSequence: the plan sequences over an ATK waypoint with no advisory,
// as it is on the course.
func TestATKSequence(t *testing.T) {
	e := New()
	ws := lineWpts()
	e.ActivatePlan(&FlightPlan{Waypoints: ws})
	m := newSim(t, e, geo.Destination(ws[0].Pos, 0, 12), 0, 180)
	m.step()
	if err := e.AddATK(1, -15); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 120; i++ {
		sol := m.step()
		if sol.Alert != "" {
			t.Fatalf("alert %q at the ATK waypoint", sol.Alert)
		}
	}
	if got := e.Solution().ToIdent; got != "BBB" {
		t.Errorf("TO %s after passing BBB -15", got)
	}
}

func TestUserHoldPlanEdits(t *testing.T) {
	e := New()
	ws := lineWpts()
	e.ActivatePlan(&FlightPlan{Waypoints: ws})
	e.ActivateLeg(2) // to CCC
	if !e.SetHold(1, UserHold{Course: 0, Time: time.Minute}) {
		t.Fatal("no hold")
	}
	to := func() string { return e.Plan().Waypoints[e.ActiveIndex()].Ident }
	if to() != "CCC" {
		t.Errorf("active %s after a hold before it", to())
	}
	// editing keeps one hold
	e.SetHold(1, UserHold{Course: 90, Left: true, DistNM: 6})
	if got := planIdents(e.Plan()); got != "AAA, BBB, (BBB), CCC, DDD" {
		t.Fatalf("plan %s", got)
	}
	h := e.Plan().Leg(e.Plan().Waypoints[2]).UserHold()
	if h.Course != 90 || !h.Left || h.DistNM != 6 {
		t.Errorf("hold %+v", h)
	}
	// nothing goes between a waypoint and its hold
	x := &navdb.Waypoint{Ident: "XXX", Kind: navdb.Intersection, Pos: geo.Destination(ws[1].Pos, 45, 10)}
	e.InsertWaypoint(2, x)
	if got := planIdents(e.Plan()); got != "AAA, BBB, (BBB), XXX, CCC, DDD" {
		t.Errorf("plan %s", got)
	}
	if to() != "CCC" {
		t.Errorf("active %s after an insert before it", to())
	}
	e.RemoveWaypoint(1)
	if got := planIdents(e.Plan()); got != "AAA, XXX, CCC, DDD" || to() != "CCC" {
		t.Errorf("plan %s, active %s", got, to())
	}
}

// TestInvertUserLegs: inverting the plan drops ATK waypoints and holds
// (trainer).
func TestInvertUserLegs(t *testing.T) {
	fp := &FlightPlan{Waypoints: lineWpts()}
	fp.SetHold(2, UserHold{Course: 0, Time: time.Minute})
	if _, err := fp.InsertATK(1, -10); err != nil {
		t.Fatal(err)
	}
	fp.Invert()
	if got := planIdents(fp); got != "DDD, CCC, BBB, AAA" {
		t.Errorf("inverted plan %s", got)
	}
}

// TestUserHoldFlown flies each entry into a hold at BBB, round it, and out
// with Exit Hold, as the trainer did at YSCN: the entry named, the turn onto
// the entry counted down, SUSP in the hold, the turn at each end counted
// down, 00:00 in the turns, and the turn onto the next leg on leaving.
func TestUserHoldFlown(t *testing.T) {
	for _, c := range []struct {
		entry  string
		course float64 // inbound, true; the plan arrives on 000
		left   bool
		turn   string // onto the entry, magnetic (variation 3°)
	}{
		{"direct", 0, false, ""},
		{"direct", 40, true, ""},
		{"teardrop", 187, false, "Left to 329°"},
		{"parallel", 160, false, "Left to 337°"},
		{"teardrop", 173, true, "Right to 025°"},
	} {
		name := c.entry
		e := New()
		e.HoldCues = true
		ws := lineWpts()
		// the leg after the hold turns
		ws[2].Pos = geo.Destination(ws[1].Pos, 90, 30)
		e.ActivatePlan(&FlightPlan{Waypoints: ws})
		e.SetHold(1, UserHold{Course: c.course, Left: c.left, Time: time.Minute})
		m := newSim(t, e, geo.Destination(ws[0].Pos, 0, 24), 0, 167)
		alerts := map[string]bool{}
		var maxXTK, maxTimer float64
		holdAt, exited := -1, -1
		sawPath := false
		for i := 0; i < 1500 && exited < 0; i++ {
			sol := m.step()
			if a, _, _ := strings.Cut(sol.Alert, " in "); a != "" {
				alerts[a] = true
			}
			if e.InHold() && holdAt < 0 {
				holdAt = i
				if sol = m.step(); sol.OBSAnnun != "SUSP" {
					t.Errorf("%s: %q on entering the hold", name, sol.OBSAnnun)
				}
				sawPath = e.HoldEntryPath(e.ActiveIndex()) != nil
			}
			if sol.Holding {
				maxTimer = math.Max(maxTimer, sol.HoldTimer.Seconds())
				if i > holdAt+30 {
					maxXTK = math.Max(maxXTK, math.Abs(sol.SteerXTKNM))
				}
			}
			if holdAt >= 0 && i == holdAt+500 { // two laps at 4 minutes
				if !e.InHold() {
					t.Fatalf("%s: left the hold by itself", name)
				}
				e.ExitHold()
			}
			if holdAt >= 0 && i > holdAt && !e.InHold() {
				exited = i
			}
		}
		t.Logf("%s %03.0f: hold at %d s, left at %d s, steering error %.2f NM, timer to %.0f s, alerts %v", name, c.course, holdAt, exited, maxXTK, maxTimer, alerts)
		if holdAt < 0 || exited < 0 {
			t.Errorf("%s: hold entered %d, left %d", name, holdAt, exited)
			continue
		}
		if !alerts["Hold "+c.entry] {
			t.Errorf("%s: entry not named: %v", name, alerts)
		}
		if c.turn != "" && !alerts[c.turn] {
			t.Errorf("%s: no %q: %v", name, c.turn, alerts)
		}
		if sawPath != (c.entry != "direct") {
			t.Errorf("%s: entry path drawn: %v", name, sawPath)
		}
		// a parallel entry comes back to the fix 37° off the inbound course and
		// turns outbound from there: wide of the pattern's own turn
		if limit := map[bool]float64{true: 0.6, false: 0.3}[c.entry == "parallel"]; maxXTK > limit {
			t.Errorf("%s: steering error %.2f NM", name, maxXTK)
		}
		if maxTimer < 40 || maxTimer > 75 {
			t.Errorf("%s: timer reached %.0f s on one-minute legs", name, maxTimer)
		}
		if got := m.step().ToIdent; got != "CCC" {
			t.Errorf("%s: TO %s after the hold", name, got)
		}
	}
}

// TestHoldSuspKey: in a hold the GTN's OBS key suspends and resumes (trainer:
// UNSUSP, SUSP); the GNS's sequences.
func TestHoldSuspKey(t *testing.T) {
	for _, cues := range []bool{true, false} {
		e := New()
		e.HoldCues = cues
		ws := lineWpts()
		e.ActivatePlan(&FlightPlan{Waypoints: ws})
		e.SetHold(1, UserHold{Time: time.Minute})
		m := newSim(t, e, geo.Destination(ws[0].Pos, 0, 27), 0, 120)
		e.ActivateLeg(2)
		if sol := m.step(); sol.OBSAnnun != "SUSP" {
			t.Fatalf("activated hold: %q", sol.OBSAnnun)
		}
		e.PressOBS()
		if e.InHold() != cues {
			t.Errorf("cues %v: in the hold %v after the key", cues, e.InHold())
		}
		if !cues {
			continue
		}
		if sol := m.step(); sol.OBSAnnun != "" {
			t.Errorf("after UNSUSP: %q", sol.OBSAnnun)
		}
		e.PressOBS()
		if sol := m.step(); sol.OBSAnnun != "SUSP" {
			t.Errorf("after SUSP: %q", sol.OBSAnnun)
		}
	}
}

// TestShareUserLegs: ATK waypoints and holds reach a partner in place, and
// one that has none of this data ignores them.
func TestShareUserLegs(t *testing.T) {
	db := navdb.New()
	for _, w := range lineWpts() {
		db.Add(w)
	}
	e := New()
	fp := &FlightPlan{Waypoints: lineWpts()}
	e.ActivatePlan(fp)
	if err := e.AddATK(1, -10); err != nil {
		t.Fatal(err)
	}
	if err := e.AddATK(2, 7); err != nil {
		t.Fatal(err)
	}
	efc := time.Date(2026, 12, 29, 22, 10, 0, 0, time.UTC)
	hold := UserHold{Course: 72.5, Left: true, Time: 90 * time.Second, EFC: efc}
	e.SetHold(2, hold)
	e.ActivateLeg(3) // the hold
	b, err := json.Marshal(e.Share())
	if err != nil {
		t.Fatal(err)
	}
	var sp SharedPlan
	if err := json.Unmarshal(b, &sp); err != nil {
		t.Fatal(err)
	}
	p := New()
	p.Load(Resolve(sp, db, nil))
	if got, want := planIdents(p.Plan()), planIdents(e.Plan()); got != want {
		t.Fatalf("partner %s\nsender  %s", got, want)
	}
	if got := p.Plan().Leg(p.Plan().Waypoints[3]).UserHold(); got != hold {
		t.Errorf("hold %+v, want %+v", got, hold)
	}
	if p.ActiveIndex() != 3 {
		t.Errorf("active %d", p.ActiveIndex())
	}
	if !p.Share().Equal(sp) {
		t.Error("the partner shares a different plan")
	}
	// a changed hold is a changed plan
	hold.Course = 80
	e.SetHold(2, hold)
	if e.Share().Equal(sp) {
		t.Error("an edited hold is not shared")
	}
	p.Load(Resolve(e.Share(), db, nil))
	if got := p.Plan().Leg(p.Plan().Waypoints[3]).UserHold(); got.Course != 80 {
		t.Errorf("partner's hold course %v", got.Course)
	}
}
