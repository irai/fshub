package unit

import (
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

func newTestUnit(t *testing.T) *Unit {
	t.Helper()
	u := New(navdb.Demo())
	u.Update(nav.State{Valid: true, Pos: geo.LatLon{Lat: -33.93, Lon: 151.0}, GSKt: 110, TrackTrue: 180, MagVar: 12.8, Time: time.Unix(0, 0).UTC()})
	return u
}

// spell enters an ident on the field under the cursor by turning the knobs
// exactly as a pilot would: small knob to pick each character, large knob
// to move to the next character.
func spell(u *Unit, ident string) {
	for i, ch := range ident {
		if i > 0 {
			u.Turn(RightOuter, 1)
		}
		// rotate from the current character to ch
		cur := byte('A' - 1)
		u.mu.Lock()
		var ed *identEdit
		switch p := u.current().(type) {
		case *directPage:
			ed = &p.ed
		case *fplGroup:
			ed = &p.active.ed
			if p.idx == 1 && p.catalog.edit != nil {
				ed = &p.catalog.edit.ed
			}
		case *aptInfoPage:
			ed = &p.h.ed
		}
		if ed.editing && ed.pos < len(ed.text) {
			cur = ed.text[ed.pos]
		}
		u.mu.Unlock()
		target := indexChar(byte(ch))
		from := indexChar(cur)
		n := target - from
		if from < 0 {
			n = target + 1 // blank character starts at A
			u.mu.Lock()
			if i == 0 && ed.text == "" && u.seedChar() != 0 {
				// first click (either way) lands on the seed, then one letter per click
				d := target - indexChar(u.seedChar())
				n = d + sign(d)
				if d == 0 {
					n = 1
				}
			}
			u.mu.Unlock()
		}
		u.Turn(RightInner, n)
	}
}

func indexChar(c byte) int {
	for i := 0; i < len(identChars); i++ {
		if identChars[i] == c {
			return i
		}
	}
	return -1
}

func TestPageNavigation(t *testing.T) {
	u := newTestUnit(t)
	if g, p := u.Page(); g != "NAV" || p != "MAP" { // trainer: Map page after power-up
		t.Fatalf("start page %s %s", g, p)
	}
	u.Turn(RightInner, -1)
	if _, p := u.Page(); p != "DEFAULT NAV" {
		t.Fatalf("page %s", p)
	}
	u.Turn(RightOuter, 1)
	if g, _ := u.Page(); g != "WPT" {
		t.Fatalf("group %s", g)
	}
	u.Turn(RightOuter, 2)
	if g, p := u.Page(); g != "NRST" || p != "NRST APT" {
		t.Fatalf("group %s %s", g, p)
	}
	u.Hold(KeyCLR)
	if g, p := u.Page(); g != "NAV" || p != "DEFAULT NAV" {
		t.Fatalf("after CLR hold %s %s", g, p)
	}
}

func TestDirectToBySpelling(t *testing.T) {
	u := newTestUnit(t)
	u.Press(KeyDirect)
	if _, p := u.Page(); p != "DIRECT TO" {
		t.Fatalf("page %s", p)
	}
	spell(u, "YSC")
	u.mu.Lock()
	got := u.overlay.(*directPage).ed.text
	u.mu.Unlock()
	if got != "YSCB" { // Spell'N'Find: first match in ident order
		t.Fatalf("spell YSC -> %q", got)
	}
	u.Turn(RightOuter, 1)
	spell(u, "N") // YSCN
	u.Press(KeyENT)
	u.Press(KeyENT)
	sol := u.Solution()
	if !sol.Active || sol.ToIdent != "YSCN" || !sol.DirectTo {
		t.Fatalf("direct-to not active: %+v", sol)
	}
	if _, p := u.Page(); p != "MAP" { // back to the page Direct-To was pressed on
		t.Fatalf("after activate page %s", p)
	}
}

func TestDirectToFromNearest(t *testing.T) {
	u := newTestUnit(t)
	u.Turn(RightOuter, 3) // NRST, the last group
	u.Press(KeyRightPush)
	u.Turn(RightOuter, 1) // second nearest
	u.Press(KeyDirect)
	u.Press(KeyENT)
	u.Press(KeyENT)
	sol := u.Solution()
	n := u.DB.Nearest(geo.LatLon{Lat: -33.93, Lon: 151.0}, navdb.Airport, 2, 200, nil)
	if sol.ToIdent != n[1].W.Ident {
		t.Fatalf("direct to %s, want %s", sol.ToIdent, n[1].W.Ident)
	}
}

func TestBuildFlightPlan(t *testing.T) {
	u := newTestUnit(t)
	u.Press(KeyFPL)
	u.Press(KeyRightPush)
	u.Turn(RightOuter, 1) // from the comment line to the first row
	for _, id := range []string{"YSBK", "TWRN", "YWOL"} {
		spell(u, id)
		u.Press(KeyENT)
	}
	fp := u.Nav.Plan()
	if fp == nil || len(fp.Waypoints) != 3 {
		t.Fatalf("plan = %v", fp)
	}
	for i, id := range []string{"YSBK", "TWRN", "YWOL"} {
		if fp.Waypoints[i].Ident != id {
			t.Fatalf("wpt %d = %s", i, fp.Waypoints[i].Ident)
		}
	}
	u.Update(nav.State{Valid: true, Pos: geo.LatLon{Lat: -33.93, Lon: 151.0}, GSKt: 110, TrackTrue: 180, MagVar: 12.8})
	if sol := u.Solution(); sol.ToIdent != "TWRN" || sol.FromIdent != "YSBK" {
		t.Fatalf("active leg %s -> %s", sol.FromIdent, sol.ToIdent)
	}

	// remove TWRN: cursor to row 1, CLR, ENT on "Yes?"
	u.Turn(RightOuter, -10) // to the comment line
	u.Turn(RightOuter, 2)
	u.Press(KeyCLR)
	u.Press(KeyENT)
	if len(fp.Waypoints) != 2 || fp.Waypoints[0].Ident != "YSBK" || fp.Waypoints[1].Ident != "YWOL" {
		t.Fatalf("after remove: %v", fp.Waypoints)
	}

	// MENU -> Delete Flight Plan? -> DELETE FLIGHT PLAN window, Yes?
	u.Press(KeyMENU)
	u.mu.Lock()
	m := u.menu
	labels := make([]string, len(m.items))
	for i, it := range m.items {
		labels[i] = it.label
	}
	first := m.items[m.sel].label
	u.mu.Unlock()
	if m.title != "PAGE MENU" || labels[0] != "Activate Leg?" || labels[4] != "Delete Flight Plan?" || len(labels) != 15 {
		t.Fatalf("FPL menu %q %q", m.title, labels)
	}
	if first != "Activate Leg?" { // cursor on YWOL: Activate Leg is available
		t.Fatalf("menu cursor starts on %q", first)
	}
	u.Turn(RightOuter, 3) // Crossfill? is greyed and skipped
	u.mu.Lock()
	cur := u.menu.items[u.menu.sel].label
	u.mu.Unlock()
	if cur != "Delete Flight Plan?" {
		t.Fatalf("3 clicks down lands on %q", cur)
	}
	u.Press(KeyENT)
	u.mu.Lock()
	if u.menu == nil || u.menu.title != "DELETE FLIGHT PLAN" || u.menu.items[u.menu.sel].label != "Yes?" {
		t.Fatalf("delete confirmation %+v", u.menu)
	}
	u.mu.Unlock()
	u.Press(KeyENT)
	if u.Nav.Plan() != nil {
		t.Fatal("plan not deleted")
	}
	if u.cursor {
		t.Fatal("cursor still on after Delete Flight Plan")
	}
}

// TestFPLTrainerFlows covers the trainer flows recorded in
// gns/checks/2026-11-22-fpl-fidelity.md.
func TestFPLTrainerFlows(t *testing.T) {
	u := newTestUnit(t)
	at := nav.State{Valid: true, Pos: geo.LatLon{Lat: -33.924, Lon: 150.988}, GSKt: 0, TrackTrue: 0, MagVar: 12.8}
	u.Update(at)
	u.Press(KeyFPL)
	u.Press(KeyRightPush)
	u.Turn(RightOuter, 1)
	for _, id := range []string{"YSBK", "YSCN", "YWOL"} {
		spell(u, id)
		u.Press(KeyENT)
	}
	u.Update(at)
	u.mu.Lock()
	name := planName(u.Nav.Plan())
	u.mu.Unlock()
	if name != "YSBK / YWOL" {
		t.Fatalf("plan name %q", name)
	}

	// cursor on: first waypoint once the plan has two or more
	u.Press(KeyRightPush)
	u.Press(KeyRightPush)
	u.mu.Lock()
	fp := u.overlay.(*fplGroup).active
	sel := fp.sel
	u.mu.Unlock()
	if sel != 0 {
		t.Fatalf("cursor on row %d, want 0 (YSBK)", sel)
	}

	// cursor on YWOL, D-> : Direct-To page with YWOL and "Activate?" selected
	u.Turn(RightOuter, 2)
	u.Press(KeyDirect)
	u.mu.Lock()
	d := u.overlay.(*directPage)
	if d.target == nil || d.target.Ident != "YWOL" || d.sel != dActivate || d.fplIdx != 2 {
		t.Fatalf("direct page target %v sel %d fplIdx %d", d.target, d.sel, d.fplIdx)
	}
	u.mu.Unlock()

	// D-> again: ACTIVATE LEG "Fly Leg YSCN -> YWOL"; ENT flies that leg
	u.Press(KeyDirect)
	u.mu.Lock()
	if u.menu == nil || u.menu.title != "ACTIVATE LEG" || u.menu.leg != [2]string{"YSCN", "YWOL"} {
		t.Fatalf("second D->: %+v", u.menu)
	}
	u.mu.Unlock()
	u.Press(KeyENT)
	u.Update(at)
	if s := u.Solution(); s.FromIdent != "YSCN" || s.ToIdent != "YWOL" || s.DirectTo {
		t.Fatalf("after D-> D-> ENT: %s -> %s direct %v", s.FromIdent, s.ToIdent, s.DirectTo)
	}
	if u.overlay != nil {
		t.Fatalf("overlay %T still shown", u.overlay)
	}

	// D-> from the NAV page: active waypoint, cursor on the ident; ENT
	// highlights Activate?, ENT flies direct from present position
	u.Press(KeyDirect)
	u.mu.Lock()
	d = u.overlay.(*directPage)
	if d.target.Ident != "YWOL" || d.sel != 0 {
		t.Fatalf("NAV page D->: target %s sel %d", d.target.Ident, d.sel)
	}
	u.mu.Unlock()
	u.Press(KeyENT)
	u.Press(KeyENT)
	u.Update(at)
	if s := u.Solution(); !s.DirectTo || s.ToIdent != "YWOL" {
		t.Fatalf("D-> ENT ENT: %+v", s)
	}
	// in-plan direct-to keeps the plan name; FPL Activate Leg asks first
	u.Press(KeyFPL)
	u.Press(KeyRightPush)
	u.Turn(RightOuter, 1) // YSCN
	u.Press(KeyMENU)
	u.Press(KeyENT) // Activate Leg?
	u.mu.Lock()
	if u.menu == nil || u.menu.leg != [2]string{"YSBK", "YSCN"} {
		t.Fatalf("Activate Leg window %+v", u.menu)
	}
	u.mu.Unlock()
	u.Press(KeyENT)
	u.Update(at)
	if s := u.Solution(); s.ToIdent != "YSCN" || s.DirectTo || u.overlay != nil {
		t.Fatalf("after Activate Leg: to %s direct %v overlay %T", s.ToIdent, s.DirectTo, u.overlay)
	}

	// CLR on a waypoint: REMOVE WAYPOINT window with the ident, Yes? first
	u.Press(KeyFPL)
	u.Press(KeyRightPush)
	u.Turn(RightOuter, 2) // YWOL
	u.Press(KeyCLR)
	u.mu.Lock()
	if u.menu == nil || u.menu.title != "REMOVE WAYPOINT" || u.menu.body[0] != "YWOL" || u.menu.sel != 0 {
		t.Fatalf("remove window %+v", u.menu)
	}
	u.mu.Unlock()
	u.Press(KeyENT)
	if got := u.planIdents(); got != "YSBK YSCN" {
		t.Fatalf("after remove %q", got)
	}
	u.Draw()
}

func TestRadios(t *testing.T) {
	u := newTestUnit(t)
	var sent []Radios
	u.OnRadios = func(r Radios) { sent = append(sent, r) }
	// COM standby starts 136.975; +1 MHz wraps to 118, +1 kHz step wraps to .000
	u.Turn(LeftOuter, 1)
	u.Turn(LeftInner, 1)
	if u.Radio.ComStandby != 118000 {
		t.Fatalf("com standby %s", FmtCom(u.Radio.ComStandby))
	}
	u.Turn(LeftInner, 28) // 118.700
	if FmtCom(u.Radio.ComStandby) != "118.700" {
		t.Fatalf("com standby %s", FmtCom(u.Radio.ComStandby))
	}
	u.Press(KeyCOMFlip)
	if FmtCom(u.Radio.ComActive) != "118.700" || len(sent) != 1 {
		t.Fatalf("flip: active %s sent %d", FmtCom(u.Radio.ComActive), len(sent))
	}
	u.Hold(KeyCOMFlip)
	if u.Radio.ComActive != 121500 {
		t.Fatalf("emergency %s", FmtCom(u.Radio.ComActive))
	}
	u.Press(KeyLeftPush) // tuning cursor to VLOC
	u.Turn(LeftOuter, -6)
	if FmtNav(u.Radio.NavStandby) != "111.95" {
		t.Fatalf("nav standby %s", FmtNav(u.Radio.NavStandby))
	}

	// auto-tune from the airport frequency page
	u.Turn(RightOuter, 1) // WPT
	u.Turn(RightInner, 2) // APT FREQ
	u.mu.Lock()
	u.wptSel[navdb.Airport] = u.DB.Find("YSSY", geo.LatLon{})[0]
	u.mu.Unlock()
	u.Press(KeyRightPush)
	u.Turn(RightOuter, 2) // TWR 120.500
	u.Press(KeyENT)
	if FmtCom(u.Radio.ComStandby) != "120.500" {
		t.Fatalf("auto-tune %s", FmtCom(u.Radio.ComStandby))
	}
}

func TestOBSKeyAnnunciation(t *testing.T) {
	u := newTestUnit(t)
	u.Press(KeyDirect)
	spell(u, "YSCN")
	u.Press(KeyENT)
	u.Press(KeyENT)
	u.Press(KeyOBS)
	u.Update(nav.State{Valid: true, Pos: geo.LatLon{Lat: -33.93, Lon: 151.0}, GSKt: 110, TrackTrue: 180, MagVar: 12.8})
	if sol := u.Solution(); sol.OBSAnnun != "OBS" {
		t.Fatalf("annun %q", sol.OBSAnnun)
	}
	u.SetExternalOBS(270)
	u.Update(nav.State{Valid: true, Pos: geo.LatLon{Lat: -33.93, Lon: 151.0}, GSKt: 110, TrackTrue: 180, MagVar: 12.8})
	if sol := u.Solution(); math.Round(sol.DTKMag) != 270 {
		t.Fatalf("external OBS course not applied: DTK %.0f", sol.DTKMag)
	}
	u.Press(KeyOBS)
	u.SetExternalOBS(90) // ignored when OBS is off
	if on, crs := u.Nav.OBS(); on || crs != 270 {
		t.Fatalf("OBS %v %.0f", on, crs)
	}
}

// TestRenderAllPages draws every page (catches panics) and writes PNGs to
// GNS_SCREENSHOTS if set, for visual comparison against the trainer.
func TestRenderAllPages(t *testing.T) {
	u := newTestUnit(t)
	u.Nav.ActivatePlan(&nav.FlightPlan{Waypoints: []*navdb.Waypoint{
		u.DB.Find("YSBK", geo.LatLon{})[0], u.DB.Find("TWRN", geo.LatLon{})[0], u.DB.Find("YWOL", geo.LatLon{})[0]}})
	u.Update(nav.State{Valid: true, Pos: geo.LatLon{Lat: -33.95, Lon: 150.99}, GSKt: 110, TrackTrue: 180, MagVar: 12.8, Time: time.Unix(0, 0).UTC()})
	dir := os.Getenv("GNS_SCREENSHOTS")
	save := func(name string) {
		img := u.Draw()
		if img.Bounds().Dx() != ScreenW || img.Bounds().Dy() != ScreenH {
			t.Fatalf("size %v", img.Bounds())
		}
		if dir == "" {
			return
		}
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		png.Encode(f, img)
	}
	for g := 0; g < int(groupCount); g++ {
		for i := range u.groups[g] {
			u.grp, u.pageIdx[g] = Group(g), i
			_, title := u.Page()
			save(Group(g).String() + "_" + title)
		}
	}
	u.Hold(KeyCLR)
	u.Press(KeyFPL)
	save("FPL")
	u.Press(KeyRightPush)
	u.Press(KeyMENU)
	save("FPL_menu")
	u.Hold(KeyCLR)
	u.Press(KeyDirect)
	save("DIRECT")
	u.Hold(KeyCLR)
	u.Press(KeyMENU)
	save("NAV_menu")
}

// The right knobs stop at the first and last page group and at the first
// and last page of a group; they never wrap round (real GNS 530).
func TestRightKnobsStopAtEnds(t *testing.T) {
	u := newTestUnit(t)
	page := func() string { g, p := u.Page(); return g + "/" + p }

	u.Turn(RightOuter, -1) // NAV is the first group
	if g, _ := u.Page(); g != "NAV" {
		t.Fatalf("large knob left of NAV: %s", g)
	}
	u.Turn(RightOuter, 10) // NRST is the last
	if g, _ := u.Page(); g != "NRST" {
		t.Fatalf("large knob past NRST: %s", g)
	}
	u.Turn(RightOuter, 1)
	if g, _ := u.Page(); g != "NRST" {
		t.Fatalf("large knob right of NRST: %s", g)
	}

	for g := 0; g < int(groupCount); g++ {
		u.Turn(RightOuter, -10)
		u.Turn(RightOuter, g)
		u.Turn(RightInner, -20)
		first := page()
		u.Turn(RightInner, -1)
		if got := page(); got != first {
			t.Errorf("small knob left of the first page %s: %s", first, got)
		}
		n := len(u.groups[g])
		u.Turn(RightInner, n-1)
		last := page()
		u.Turn(RightInner, 1)
		if got := page(); got != last {
			t.Errorf("small knob right of the last page %s: %s", last, got)
		}
		u.Turn(RightInner, -(n - 1))
		if got := page(); got != first {
			t.Errorf("back from %s: %s, want %s", last, got, first)
		}
	}

	// FPL: the active plan (page 0) and the catalogue (page 1), no wrap
	u.Press(KeyFPL)
	fplPage := func() int {
		u.mu.Lock()
		defer u.mu.Unlock()
		return u.overlay.(*fplGroup).idx
	}
	for _, tt := range []struct{ turn, want int }{{-1, 0}, {1, 1}, {1, 1}, {-1, 0}} {
		u.Turn(RightInner, tt.turn)
		if got := fplPage(); got != tt.want {
			t.Errorf("FPL small knob %+d: page %d, want %d", tt.turn, got, tt.want)
		}
	}
}
