package unit

import (
	"image"
	"strings"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// newGNC is a GNC 355 at Bankstown with COM 118.00 / 122.75 (the trainer's
// start-up frequencies).
func newGNC(t *testing.T) *Unit {
	t.Helper()
	db := navdb.Demo()
	u := NewModel(db, GNC355)
	ysbk := db.Find("YSBK", geo.LatLon{})[0]
	u.Update(nav.State{Valid: true, Pos: ysbk.Pos, GSKt: 0, TrackTrue: 284, MagVar: 12.5, AltFt: 30, Time: time.Now().UTC()})
	u.SetCOM(118000, 122750)
	return u
}

// touchIn taps the centre of r.
func touchIn(u *Unit, r image.Rectangle) {
	u.Touch(r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2)
}

// typeGNC types s on the GNC keypad, choosing each character's keyset with
// its key as a pilot would.
func typeGNC(t *testing.T, u *Unit, s string) {
	t.Helper()
	for _, ch := range s {
		found := false
		for set, rows := range gncKeySets {
			for row, chars := range rows {
				if col := strings.IndexRune(chars, ch); col >= 0 {
					touchIn(u, [3]image.Rectangle{gkSetAM, gkSetNZ, gncKey(0, 7)}[set])
					touchIn(u, gncKey(row, col))
					found = true
				}
			}
		}
		if !found {
			t.Fatalf("no key for %q", ch)
		}
	}
}

// tapTile taps the tile captioned label on the GNC menu shown.
func tapGNCTile(t *testing.T, u *Unit, label string) {
	t.Helper()
	m, ok := u.top().(*gncMenu)
	if !ok {
		t.Fatalf("page %q is not a GNC menu", u.Page())
	}
	for i, tl := range m.tiles {
		if tl.label == label {
			touchIn(u, gncTileRect(gncGeom.main, i, len(m.tiles)))
			return
		}
	}
	t.Fatalf("no tile %q on %q", label, u.Page())
}

func TestGNCScreen(t *testing.T) {
	u := newGNC(t)
	if w, h := u.Size(); w != 600 || h != 195 {
		t.Fatalf("size %dx%d, want 600x195", w, h)
	}
	if u.Page() != "Home" {
		t.Fatalf("starts on %q", u.Page())
	}
	shot(t, u, "gnc-home")
}

// TestGNCMenus opens each Home tile and each tile of the sub-menus: every
// page must draw, and Back returns to the menu.
func TestGNCMenus(t *testing.T) {
	u := newGNC(t)
	for _, ht := range gncHomeTiles {
		u.Press(KeyHome)
		tapGNCTile(t, u, ht.label)
		name := u.Page()
		shot(t, u, "gnc-"+safeName(name))
		m, ok := u.top().(*gncMenu)
		if !ok {
			continue
		}
		for _, st := range m.tiles {
			tapGNCTile(t, u, st.label)
			shot(t, u, "gnc-"+safeName(name)+"-"+safeName(u.Page()))
			u.Press(KeyHome)
			tapGNCTile(t, u, ht.label)
		}
	}
}

func safeName(s string) string {
	b := []byte(s)
	for i, c := range b {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			b[i] = '_'
		}
	}
	return string(b)
}

// TestGNCKnobFocus follows PG 1-14: push for standby tuning, again for the
// volume, again back to page navigation.
func TestGNCKnobFocus(t *testing.T) {
	u := newGNC(t)
	var stby []int
	var vols []int
	u.SetCOMControl(COMControl{Standby: func(k int) { stby = append(stby, k) }, Volume: func(p int) { vols = append(vols, p) }})

	u.Press(KeyPush)
	if u.gnc.focus != focusStby {
		t.Fatalf("one push: focus %d, want standby tuning", u.gnc.focus)
	}
	shot(t, u, "gnc-push1")
	u.Turn(Large, 1) // 123.75
	u.Turn(Small, 2) // 123.80
	if _, s := u.COM(); s != 123800 {
		t.Fatalf("standby %d, want 123800", s)
	}
	if len(stby) != 2 || stby[1] != 123800 {
		t.Fatalf("simulator standby calls %v", stby)
	}
	u.Press(KeyPush)
	if u.gnc.focus != focusVol {
		t.Fatalf("two pushes: focus %d, want volume", u.gnc.focus)
	}
	shot(t, u, "gnc-push2")
	u.Turn(Small, 3)
	u.Turn(Large, -1)
	if u.com.vol != 53 || len(vols) != 2 {
		t.Fatalf("volume %d (calls %v), want 53", u.com.vol, vols)
	}
	u.Press(KeyPush)
	if u.gnc.focus != focusPage || u.Page() != "Home" {
		t.Fatalf("three pushes: focus %d on %q", u.gnc.focus, u.Page())
	}
}

// TestGNCStbyTimeout: standby tuning ends after 10 s without a turn (PG 2-30).
func TestGNCStbyTimeout(t *testing.T) {
	u := newGNC(t)
	now := time.Now()
	u.now = func() time.Time { return now }
	u.Press(KeyPush)
	now = now.Add(11 * time.Second)
	u.Draw()
	if u.gnc.focus != focusPage {
		t.Fatal("standby tuning still on after 11 s")
	}
}

// TestGNCLocator: the outer knob steps MAP > TERR > NRST and back (trainer).
func TestGNCLocator(t *testing.T) {
	u := newGNC(t)
	for _, step := range []struct {
		n    int
		want string
	}{{1, "Map"}, {1, "Terrain"}, {1, "Nearest Airport"}, {1, "Nearest Airport"}, {-2, "Map"}} {
		u.Turn(Large, step.n)
		if got := u.Page(); got != step.want {
			t.Fatalf("outer %+d: page %q, want %q", step.n, got, step.want)
		}
		shot(t, u, "gnc-locator-"+safeName(step.want))
	}
	// the inner knob zooms the map
	r := u.mapRange
	u.Turn(Small, 1)
	if u.mapRange != r-1 {
		t.Fatalf("inner knob on the map: range %d, want %d", u.mapRange, r-1)
	}
}

// TestGNCFlipFlop: touching the active window or holding the knob swaps
// (PG 2-31).
func TestGNCFlipFlop(t *testing.T) {
	u := newGNC(t)
	swaps := 0
	u.SetCOMControl(COMControl{Swap: func() { swaps++ }})
	touchIn(u, gncGeom.comActive)
	if a, s := u.COM(); a != 122750 || s != 118000 {
		t.Fatalf("after touch: %d / %d", a, s)
	}
	u.Hold(KeyPush)
	if a, s := u.COM(); a != 118000 || s != 122750 || swaps != 2 {
		t.Fatalf("after hold: %d / %d, %d swaps", a, s, swaps)
	}
	// the simulator's stale standby is ignored right after a swap
	u.SetCOM(118000, 118000)
	if _, s := u.COM(); s != 122750 {
		t.Fatalf("stale simulator standby shown: %d", s)
	}
}

// TestGNCCOMNoFlicker: while the simulator moves to the frequency the pilot
// set, its in-between values are not shown; the window takes the
// simulator's value once it matches, or after comHold.
func TestGNCCOMNoFlicker(t *testing.T) {
	u := newGNC(t)
	now := time.Now()
	u.now = func() time.Time { return now }
	u.setStby(119900)
	for _, sim := range []int{122750, 119750, 119905, 119880} {
		now = now.Add(300 * time.Millisecond)
		u.SetCOM(118000, sim)
		if _, s := u.COM(); s != 119900 {
			t.Fatalf("simulator at %d: window shows %d, want 119900", sim, s)
		}
	}
	u.SetCOM(118000, 119900) // arrived
	now = now.Add(time.Second)
	u.SetCOM(118000, 121500) // the pilot turned the sim's own knob: shown at once
	if _, s := u.COM(); s != 121500 {
		t.Fatalf("after arriving, simulator change shows %d", s)
	}
	// a simulator that never gets there: its value after comHold
	u.setStby(119900)
	now = now.Add(comHold + time.Second)
	u.SetCOM(118000, 119905)
	if _, s := u.COM(); s != 119905 {
		t.Fatalf("after comHold: %d, want the simulator's 119905", s)
	}
}

// TestGNCDirectTuning: STBY opens the control panel; 2-1-5 autofills to
// 121.50 (PG 2-30), Enter loads it.
func TestGNCDirectTuning(t *testing.T) {
	u := newGNC(t)
	touchIn(u, gncGeom.comStby)
	if u.Page() != "COM Standby" {
		t.Fatalf("STBY opened %q", u.Page())
	}
	shot(t, u, "gnc-com-standby")
	p := u.top().(*comPage)
	for _, d := range "215" {
		touchIn(u, comKeyRect(byte(d)))
	}
	if got := navdb.FormatMHz(p.value(u)); got != "121.50" {
		t.Fatalf("2-1-5 gives %s, want 121.50", got)
	}
	shot(t, u, "gnc-com-typed")
	touchIn(u, comKeyRect('9')) // 121.59x is no channel: ignored
	if p.typed != "1215" {
		t.Fatalf("invalid digit accepted: %q", p.typed)
	}
	u.Press(KeyPush) // Enter
	if _, s := u.COM(); s != 121500 || u.Page() != "Home" {
		t.Fatalf("standby %d on %q", s, u.Page())
	}
}

func comKeyRect(d byte) image.Rectangle {
	i := int(d - '1')
	if d == '0' {
		i = 9
	}
	c := image.Pt(comKeyX[i%5], comKeyY[i/5])
	return image.Rect(c.X-10, c.Y-10, c.X+10, c.Y+10)
}

func TestCOMChannels(t *testing.T) {
	for _, tc := range []struct {
		prefix string
		s833   bool
		want   string
		ok     bool
	}{
		{"1", false, "118.00", true},
		{"12", false, "120.00", true},
		{"137", false, "", false},
		{"117", false, "", false},
		{"12277", false, "122.775", true},
		{"12201", false, "122.010", true}, // 122.010 is no 25 kHz channel...
		{"12201", true, "122.01", true},   // ...but is an 8.33 kHz one
	} {
		f, ok := comComplete(tc.prefix, tc.s833)
		if tc.prefix == "12201" && !tc.s833 {
			if ok {
				t.Errorf("%q (25 kHz): got %s, want none", tc.prefix, navdb.FormatMHz(f))
			}
			continue
		}
		if ok != tc.ok || ok && navdb.FormatMHz(f) != tc.want {
			t.Errorf("%q: got %s %v, want %s %v", tc.prefix, navdb.FormatMHz(f), ok, tc.want, tc.ok)
		}
	}
	if got := navdb.FormatMHz(tuneCOM(136975, false, 1, false)); got != "136.00" {
		t.Errorf("inner knob wraps within the MHz: %s", got)
	}
	if got := navdb.FormatMHz(tuneCOM(136975, true, 1, false)); got != "118.975" {
		t.Errorf("outer knob wraps the band: %s", got)
	}
}

// TestGNCDirectKey: the Direct-To key in the right column opens Direct To;
// a knob push there activates, as on the GTN.
func TestGNCDirectKey(t *testing.T) {
	u := newGNC(t)
	touchIn(u, gncGeom.comKey)
	if u.Page() != "Direct To" {
		t.Fatalf("Direct-To key opened %q", u.Page())
	}
	shot(t, u, "gnc-direct")
	// the waypoint key opens the keypad; type YSSY and Enter
	touchIn(u, dtGNC.wpt)
	if u.Page() != "Waypoint Identifier" {
		t.Fatalf("waypoint key opened %q", u.Page())
	}
	typeGNC(t, u, "YSSY")
	shot(t, u, "gnc-keypad")
	touchIn(u, gncEnterKey)
	if d := u.top().(*directPage); d.wpt == nil || d.wpt.Ident != "YSSY" {
		t.Fatalf("keypad gave %v", d.wpt)
	}
	u.Press(KeyPush)
	if u.Nav.DirectTarget() == nil || u.Page() != "Map" {
		t.Fatalf("push did not activate: page %q", u.Page())
	}
	u.Update(u.state)
	shot(t, u, "gnc-map-direct")
}

// TestGNCPageScroll: a GTN page taller than the GNC screen scrolls with a
// swipe or the inner knob, and its touch targets move with it.
func TestGNCPageScroll(t *testing.T) {
	u := newGNC(t)
	tapGNCTile(t, u, "Utilities")
	tapGNCTile(t, u, "Fuel\nPlanning")
	u.Drag(300, 150, 0, -100)
	if u.gnc.scroll != gncScrollMax {
		t.Fatalf("scroll %d after swipe up, want %d", u.gnc.scroll, gncScrollMax)
	}
	shot(t, u, "gnc-fuel-scrolled")
	u.Turn(Small, -5)
	if u.gnc.scroll != 0 {
		t.Fatalf("scroll %d after inner knob back, want 0", u.gnc.scroll)
	}
	// a new page starts at the top
	u.Drag(300, 150, 0, -100)
	u.Press(KeyHome)
	tapGNCTile(t, u, "System")
	tapGNCTile(t, u, "Setup")
	u.Draw()
	if u.gnc.scroll != 0 {
		t.Fatalf("new page scrolled %d", u.gnc.scroll)
	}
}

// TestGNCFlightPlanColumns: DTK, DIS and CUM by default (PG 3-39); Edit
// Data Fields changes a column.
func TestGNCFlightPlanColumns(t *testing.T) {
	u := newGNC(t)
	for _, id := range []string{"YSBK", "YSCN", "YWOL"} {
		u.Nav.InsertWaypoint(len(planIdents(u)), u.DB.Find(id, u.state.Pos)[0])
	}
	s := u.state
	s.GSKt = 120
	u.Update(s)
	tapGNCTile(t, u, "Flight\nPlan")
	if u.gnc.fplCols != defaultFPLCols {
		t.Fatalf("columns %v", u.gnc.fplCols)
	}
	fp := u.Nav.Plan()
	dist := u.distancesAhead(fp)
	dtk, _ := u.fplValue(fplDTK, fp, 2, dist, u.Nav.ActiveIndex(), false)
	dis, _ := u.fplValue(fplDIS, fp, 2, dist, u.Nav.ActiveIndex(), false)
	cum, _ := u.fplValue(fplCUM, fp, 2, dist, u.Nav.ActiveIndex(), false)
	if dtk == "___" || dis == "___" || cum == "___" {
		t.Fatalf("YWOL row: DTK %s DIS %s CUM %s", dtk, dis, cum)
	}
	if dis != geo.FormatNM(fp.LegDistance(2)) {
		t.Fatalf("DIS %s is not the leg distance %s", dis, geo.FormatNM(fp.LegDistance(2)))
	}
	shot(t, u, "gnc-fpl")
	// Menu > Edit Data Fields > Column 3 > ETE
	touchIn(u, gncGeom.slotMenu)
	touchIn(u, gmFields)
	if u.Page() != "Data Field CFG" {
		t.Fatalf("menu key opened %q", u.Page())
	}
	shot(t, u, "gnc-fpl-fields")
	u.gnc.fplCols[2] = fplETE
	if v, _ := u.fplValue(fplETE, fp, 2, dist, u.Nav.ActiveIndex(), false); v == "__:__" {
		t.Fatal("no ETE at 120 kt")
	}
	u.Press(KeyHome)
	tapGNCTile(t, u, "Flight\nPlan")
	shot(t, u, "gnc-fpl-ete")
}

// TestGNCMessageKey: the Message key shows only while there are messages
// (PG 6-2).
func TestGNCMessageKey(t *testing.T) {
	u := newGNC(t)
	touchIn(u, gncGeom.slotMsg)
	if u.Page() != "Home" {
		t.Fatalf("empty slot opened %q", u.Page())
	}
	u.AddMessage("Test message")
	touchIn(u, gncGeom.slotMsg)
	if u.Page() != "Messages" {
		t.Fatalf("MSG opened %q", u.Page())
	}
}
