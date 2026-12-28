package unit

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
)

// openUtil opens Home > Utilities (third row of the Home page).
func openUtil(t *testing.T, u *Unit) *utilMenu {
	t.Helper()
	u.Press(KeyHome)
	u.Touch(rightKeys.Max.X-20, rightKeys.Min.Y+20) // Down
	tapTile(u, 1, 2)
	m, ok := u.top().(*utilMenu)
	if !ok {
		t.Fatalf("Utilities tile opened %q", u.Page())
	}
	return m
}

func tapUtil(u *Unit, row, col int) {
	u.Touch(utilX[col]+utilW/2, utilY[row]+utilH/2)
}

// typeNum types digits on the numeric keypad.
func typeNum(u *Unit, digits string) {
	for _, d := range []byte(digits) {
		u.Touch(u.numLayout().key(d).X, u.numLayout().key(d).Y)
	}
}

// fakeClock makes the unit's clock settable.
func fakeClock(u *Unit, at time.Time) *time.Time {
	clk := at
	u.now = func() time.Time { return clk }
	return &clk
}

func TestUtilitiesMenu(t *testing.T) {
	u := newTestUnit(t)
	m := openUtil(t, u)
	shot(t, u, "90-util")
	u.Touch(rightKeys.Max.X-20, rightKeys.Min.Y+20) // Down
	u.Touch(rightKeys.Max.X-20, rightKeys.Min.Y+20)
	if m.row != 2 {
		t.Fatalf("Down twice: row %d", m.row)
	}
	shot(t, u, "91-util-down")
	// the last row's lone Clean Screen tile sits in the middle (trainer)
	tapUtil(u, 1, 1)
	if u.Page() != "Clean Screen" {
		t.Fatalf("middle tile of the last row opened %q", u.Page())
	}
	shot(t, u, "92-clean")
	u.Touch(centre(slotBack))
	u.Touch(300, 120)
	if u.Page() != "Clean Screen" {
		t.Fatal("the screen should ignore touches while cleaning")
	}
	u.Press(KeyHome)
	if u.Page() != "Home" {
		t.Fatal("HOME should end Clean Screen")
	}
}

func TestTripPlanning(t *testing.T) {
	u := newTestUnit(t)
	fakeClock(u, time.Date(2026, 11, 23, 0, 59, 0, 0, time.UTC))
	u.Press(KeyDirect)
	u.Touch(centre(dtGTN.wpt))
	typeIdent(t, u, "YSCN")
	u.Press(KeyPush)
	u.Press(KeyPush) // direct to YSCN, as on the trainer
	openUtil(t, u)
	tapUtil(u, 0, 1)
	p, ok := u.top().(*tripPage)
	if !ok || p.fuel {
		t.Fatalf("Trip Planning tile opened %q", u.Page())
	}
	shot(t, u, "93-trip")
	if u.trip.to == nil || u.trip.to.Ident != "YSCN" {
		t.Fatalf("To %v, want the active waypoint YSCN (trainer)", u.trip.to)
	}
	u.Touch(centre(tpRow3[2])) // Ground Speed
	if _, ok := u.top().(*numPage); !ok {
		t.Fatalf("Ground Speed opened %q", u.Page())
	}
	shot(t, u, "94-numpad")
	typeNum(u, "120")
	u.Press(KeyPush)
	if u.trip.gsKt != 120 {
		t.Fatalf("ground speed %v", u.trip.gsKt)
	}
	u.Touch(centre(rightKeys)) // Compute Data
	if !p.computed {
		t.Fatal("Compute Data")
	}
	shot(t, u, "95-trip-computed")
	pts, _, single := u.tripRoute()
	if len(pts) != 2 || !single {
		t.Fatal("point to point route")
	}
	// trainer: 16.6 NM at 120 KT, ETE 00:08:17 (its database); ours 16.5
	dis := 0.0
	for i := 1; i < len(pts); i++ {
		dis += geo.Distance(pts[i-1], pts[i])
	}
	ete := time.Duration(dis / 120 * float64(time.Hour))
	if ete < 8*time.Minute || ete > 8*time.Minute+30*time.Second {
		t.Fatalf("ETE %v", ete)
	}
}

func TestSunriseSunset(t *testing.T) {
	// trainer: YSCN on 23-NOV-26, 18:41 / 08:45 (UTC)
	rise, set, ok := sunTimes(time.Date(2026, 11, 23, 0, 59, 0, 0, time.UTC), -34.04, 150.687)
	if !ok {
		t.Fatal("no sunrise")
	}
	near := func(got time.Time, h, m int) bool {
		want := h*60 + m
		g := got.Hour()*60 + got.Minute()
		return math.Abs(float64(g-want)) <= 3
	}
	if !near(rise, 18, 41) || !near(set, 8, 45) {
		t.Fatalf("sunrise %s sunset %s, want about 18:41 / 08:45", rise.Format("15:04"), set.Format("15:04"))
	}
}

func TestFuelPlanning(t *testing.T) {
	u := newTestUnit(t)
	u.trip.to = u.DB.Find("YSCN", u.state.Pos)[0]
	u.trip.gsKt, u.trip.fob, u.trip.ff = 120, 40, 10
	openUtil(t, u)
	tapUtil(u, 0, 2)
	p, ok := u.top().(*tripPage)
	if !ok || !p.fuel {
		t.Fatalf("Fuel Planning tile opened %q", u.Page())
	}
	shot(t, u, "96-fuel")
	u.Touch(centre(rightKeys))
	shot(t, u, "97-fuel-computed")
}

func TestDALTTASWinds(t *testing.T) {
	in := daltInputs{altFt: 5000, baroIn: 29.92, casKt: 100, tatC: 15}
	in.ok = [7]bool{true, true, true, true}
	r := computeDALT(in)
	// ISA at 5000 ft is 5 °C; about 9 °C warmer gives about 6100 ft
	if r.densityAltFt < 5900 || r.densityAltFt > 6300 {
		t.Fatalf("density altitude %.0f", r.densityAltFt)
	}
	if r.tasKt < 105 || r.tasKt > 113 {
		t.Fatalf("TAS %.1f", r.tasKt)
	}
	// wind from 270 at 20 kt, heading north: ground track and speed follow
	tas := r.tasKt
	gx, gy := 20.0, tas
	in.hdg, in.trk, in.gsKt = 0, math.Mod(geo.Deg(math.Atan2(gx, gy))+360, 360), math.Hypot(gx, gy)
	in.ok = [7]bool{true, true, true, true, true, true, true}
	r = computeDALT(in)
	if math.Abs(r.windFrom-270) > 1 || math.Abs(r.windKt-20) > 0.5 || math.Abs(r.headwindKt) > 0.5 {
		t.Fatalf("wind %.0f/%.1f head %.1f, want 270/20, no head wind", r.windFrom, r.windKt, r.headwindKt)
	}

	u := newTestUnit(t)
	openUtil(t, u)
	tapUtil(u, 1, 0)
	if _, ok := u.top().(*daltPage); !ok {
		t.Fatalf("DALT tile opened %q", u.Page())
	}
	u.Touch(centre(daltKeys[1])) // BARO "##.##"
	typeNum(u, "2992")
	u.Press(KeyPush)
	if !u.dalt.ok[1] || u.dalt.baroIn != 29.92 {
		t.Fatalf("BARO %v", u.dalt.baroIn)
	}
	shot(t, u, "98-dalt")
}

func TestFlightTimers(t *testing.T) {
	u := newTestUnit(t)
	clk := fakeClock(u, time.Date(2026, 11, 23, 1, 0, 0, 0, time.UTC))
	u.timers = flightTimers{} // power on now
	u.updateTimers(*clk)
	openUtil(t, u)
	tapUtil(u, 1, 2)
	if _, ok := u.top().(*timersPage); !ok {
		t.Fatalf("Flight Timers tile opened %q", u.Page())
	}
	u.Touch(centre(tmKeys[2])) // Start
	*clk = clk.Add(65 * time.Second)
	if g := u.timers.generic(*clk); g != 65*time.Second {
		t.Fatalf("generic timer %v", g)
	}
	shot(t, u, "99-timers")

	// count down from a preset: a message when it runs out
	u.Touch(centre(tmKeys[2])) // Stop
	u.Touch(centre(tmKeys[0])) // Direction: Down
	u.Touch(centre(tmKeys[1])) // Preset
	typeNum(u, "000010")
	u.Press(KeyPush)
	if u.timers.genPreset != 10*time.Second {
		t.Fatalf("preset %v", u.timers.genPreset)
	}
	u.Touch(centre(tmKeys[2])) // Start
	*clk = clk.Add(11 * time.Second)
	u.Update(u.state)
	if len(u.msgs) == 0 || !strings.Contains(u.msgs[len(u.msgs)-1], "timer") {
		t.Fatalf("no message when the countdown ended: %v", u.msgs)
	}

	// trip timer: In Air runs only above 30 kt
	u.Touch(centre(rightKeys)) // Trip / DEP Timers
	shot(t, u, "100-trip-timers")
	u.timers.tripInAir, u.timers.tripAcc, u.timers.tripFrom = true, 0, time.Time{}
	u.Update(u.state) // parked
	*clk = clk.Add(time.Minute)
	if d := u.timers.trip(*clk); d != 0 {
		t.Fatalf("trip timer ran on the ground: %v", d)
	}
	s := u.state
	s.GSKt = 90
	u.Update(s)
	*clk = clk.Add(time.Minute)
	if d := u.timers.trip(*clk); d != time.Minute {
		t.Fatalf("trip timer in the air %v, want 1m", d)
	}
}

func TestScheduledMessages(t *testing.T) {
	u := newTestUnit(t)
	clk := fakeClock(u, time.Date(2026, 11, 23, 1, 0, 0, 0, time.UTC))
	openUtil(t, u)
	u.Touch(rightKeys.Max.X-20, rightKeys.Min.Y+20) // Down
	tapUtil(u, 1, 0)                                // Scheduled Messages
	if _, ok := u.top().(*schedPage); !ok {
		t.Fatalf("Scheduled Messages tile opened %q", u.Page())
	}
	u.Touch(mainRect.Min.X+200, mainRect.Min.Y+60) // Create New Message
	e, ok := u.top().(*schedEdit)
	if !ok {
		t.Fatalf("Create New Message opened %q", u.Page())
	}
	u.Touch(mainRect.Min.X+200, mainRect.Min.Y+60) // Message
	typeIdent(t, u, "FUEL")
	u.Press(KeyPush)
	if e.text != "FUEL" {
		t.Fatalf("message text %q", e.text)
	}
	e.periodic = true
	e.timer = 30 * time.Second
	shot(t, u, "101-sched-edit")
	u.Touch(centre(rightKeys)) // Enter
	if len(u.sched) != 1 {
		t.Fatal("message not saved")
	}
	shot(t, u, "102-sched")
	*clk = clk.Add(31 * time.Second)
	u.Update(u.state)
	*clk = clk.Add(30 * time.Second)
	u.Update(u.state)
	n := 0
	for _, m := range u.msgs {
		if m == "FUEL" {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("periodic message shown %d times, want 2", n)
	}
}

func TestNumPadFormat(t *testing.T) {
	var got string
	p := newNumPage("Depart Time", "UTC", "##:##", 0, "0059", func(d string, _ bool) { got = d })
	if s, _ := p.text(); s != "00:59" {
		t.Fatalf("shows %q", s)
	}
	p.typeDigit('1')
	if s, _ := p.text(); s != "1_:__" || p.complete() {
		t.Fatalf("after typing: %q complete %v", s, p.complete())
	}
	for _, d := range []byte("230") {
		p.typeDigit(d)
	}
	u := newTestUnit(t)
	u.push(p)
	p.accept(u)
	if got != "1230" {
		t.Fatalf("entered %q", got)
	}
}
