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
	u.Turn(RightOuter, -1) // NRST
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
	u.Turn(RightOuter, -10)
	u.Turn(RightOuter, 1)
	u.Press(KeyCLR)
	u.Press(KeyENT)
	if len(fp.Waypoints) != 2 || fp.Waypoints[1].Ident != "YWOL" {
		t.Fatalf("after remove: %v", fp.Waypoints)
	}

	// MENU -> Delete Flight Plan? -> Yes?
	u.Press(KeyMENU)
	u.mu.Lock()
	items := len(u.menu.items)
	u.mu.Unlock()
	u.Turn(RightOuter, items) // last item = delete
	u.Press(KeyENT)
	u.Press(KeyENT)
	if u.Nav.Plan() != nil {
		t.Fatal("plan not deleted")
	}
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
