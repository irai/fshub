package unit

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gns/terrain"
)

// Synthetic S34E151 tile (121 x 121 samples, 30"): flat 100 m (328 ft) with
// a 900 m (2953 ft) peak at S33°30' E151°30'.
var terrPeak = geo.LatLon{Lat: -33.5, Lon: 151.5}

func terrainUnit(t *testing.T) *Unit {
	t.Helper()
	path := filepath.Join(t.TempDir(), "S34E151.hgt")
	err := terrain.WriteHGT(path, 121, func(r, c int) int16 {
		if r == 60 && c == 60 {
			return 900
		}
		return 100
	})
	if err != nil {
		t.Fatal(err)
	}
	db, err := terrain.Open(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	u := New(navdb.Demo())
	u.startup = startupDone
	u.SetTerrain(db)
	return u
}

// fly puts the aircraft distNM from the peak on bearing brg, tracking trk.
func fly(u *Unit, brg, distNM, trk, gs, alt float64) {
	u.Update(nav.State{Valid: true, Pos: geo.Destination(terrPeak, brg, distNM), GSKt: gs, TrackTrue: trk,
		MagVar: 12.8, AltFt: alt, Time: time.Unix(0, 0).UTC()})
}

func annun(u *Unit) string {
	u.mu.Lock()
	defer u.mu.Unlock()
	switch {
	case u.terr.inhibit:
		return "Ter INHB"
	case !u.terrainAvailable():
		return "Ter N/A"
	case u.terr.alert == terrain.Warning:
		return "TERRAIN warning"
	case u.terr.alert == terrain.Caution:
		return "TERRAIN caution"
	}
	return ""
}

func showTerrainPage(t *testing.T, u *Unit) {
	t.Helper()
	u.mu.Lock()
	u.showDefaultNav()
	u.mu.Unlock()
	u.Turn(RightInner, 3)
	if _, title := u.Page(); title != "TERRAIN" {
		t.Fatalf("page %q, want TERRAIN", title)
	}
}

func TestTerrainNotAvailable(t *testing.T) {
	u := newTestUnit(t)
	u.startup = startupDone
	if a := annun(u); a != "Ter N/A" {
		t.Errorf("annunciator %q without terrain data", a)
	}
	if v := u.itemValue(itemMSA); v != "____" {
		t.Errorf("MSA %q without terrain data", v)
	}
	showTerrainPage(t, u)
	u.Draw() // "TERRAIN NOT AVAILABLE", must not panic
	// SATELLITE STATUS follows TERRAIN and is the last NAV page: the small
	// knob stops there
	u.Turn(RightInner, 1)
	u.Turn(RightInner, 1)
	if _, title := u.Page(); title != "SATELLITE STATUS" {
		t.Errorf("after TERRAIN: %q", title)
	}

	// outside the tiles
	u2 := terrainUnit(t)
	u2.Update(nav.State{Valid: true, Pos: geo.LatLon{Lat: -33.5, Lon: 152.5}, GSKt: 100})
	if a := annun(u2); a != "Ter N/A" {
		t.Errorf("annunciator %q outside coverage", a)
	}
}

func TestTerrainMSAESA(t *testing.T) {
	u := terrainUnit(t)
	fly(u, 0, 5, 0, 120, 5000) // 5 NM north of the peak
	if v := u.itemValue(itemMSA); v != "4000ft" {
		t.Errorf("MSA near the peak = %q, want 4000ft (2953 + 1000, rounded up)", v)
	}
	fly(u, 180, 15, 0, 120, 5000) // 15 NM south: only flat ground within 10 NM
	if v := u.itemValue(itemMSA); v != "1400ft" {
		t.Errorf("MSA away from the peak = %q, want 1400ft", v)
	}
	if v := u.itemValue(itemESA); v != "____" {
		t.Errorf("ESA without a route = %q", v)
	}
	u.mu.Lock()
	u.Nav.DirectTo(&navdb.Waypoint{Ident: "NORTH", Kind: navdb.Intersection, Pos: geo.Destination(terrPeak, 0, 15)})
	u.mu.Unlock()
	fly(u, 180, 15, 0, 120, 5000)
	if v := u.itemValue(itemESA); v != "4000ft" {
		t.Errorf("ESA over the peak = %q, want 4000ft", v)
	}
	if v := u.itemValue(itemMSA); v != "1400ft" {
		t.Errorf("MSA with a route = %q", v)
	}
}

func TestTerrainAlerts(t *testing.T) {
	u := terrainUnit(t)
	fly(u, 180, 5, 0, 120, 3500) // peak 5 NM ahead, 2 NM per minute
	if a := annun(u); a != "" {
		t.Errorf("annunciator %q with the peak beyond the look-ahead", a)
	}
	fly(u, 180, 5, 0, 360, 3500) // 6 NM per minute: peak inside 700 ft clearance
	if a := annun(u); a != "TERRAIN caution" {
		t.Errorf("annunciator %q, want caution", a)
	}
	fly(u, 180, 5, 0, 720, 3000) // within 30 s, within 100 ft below
	if a := annun(u); a != "TERRAIN warning" {
		t.Errorf("annunciator %q, want warning", a)
	}
	fly(u, 180, 5, 180, 720, 3000) // flying away
	if a := annun(u); a != "" {
		t.Errorf("annunciator %q flying away", a)
	}

	// inhibit and enable from the page menu
	fly(u, 180, 5, 0, 720, 3000)
	showTerrainPage(t, u)
	u.Press(KeyMENU)
	u.mu.Lock()
	if u.menu == nil || u.menu.items[u.menu.sel].label != "Inhibit Terrain?" {
		t.Fatalf("menu %+v", u.menu)
	}
	u.mu.Unlock()
	u.Press(KeyENT)
	if a := annun(u); a != "Ter INHB" {
		t.Errorf("annunciator %q after inhibit", a)
	}
	fly(u, 180, 5, 0, 720, 3000)
	if u.terr.alert != terrain.NoAlert {
		t.Error("alert while inhibited")
	}
	u.Press(KeyMENU)
	u.mu.Lock()
	if l := u.menu.items[u.menu.sel].label; l != "Enable Terrain?" {
		t.Errorf("menu default %q", l)
	}
	u.mu.Unlock()
	u.Press(KeyENT)
	fly(u, 180, 5, 0, 720, 3000)
	if a := annun(u); a != "TERRAIN warning" {
		t.Errorf("annunciator %q after enable", a)
	}
}

func TestTerrainPage(t *testing.T) {
	u := terrainUnit(t)
	showTerrainPage(t, u)
	mapRange := u.mapRange
	u.Press(KeyRNGDown)
	u.Press(KeyRNGDown)
	if got := terrRanges[u.terr.rng]; got != 2 || u.mapRange != mapRange {
		t.Errorf("range %v NM (map range index %d -> %d)", got, mapRange, u.mapRange)
	}
	u.Press(KeyRNGUp)
	u.Press(KeyRNGUp) // back to 10 NM

	colours := func() (red, yellow int) {
		img := u.Draw()
		for y := gpsRect.Min.Y + gfx.CharH + 4; y < gpsRect.Max.Y-gfx.CharH; y++ {
			for x := gpsRect.Min.X; x < gpsRect.Max.X; x++ {
				switch img.RGBAAt(x, y) {
				case gfx.Red:
					red++
				case gfx.Yellow:
					yellow++
				}
			}
		}
		return
	}
	fly(u, 180, 5, 0, 120, 6000) // peak 3000 ft below: black
	if r, y := colours(); r != 0 || y != 0 {
		t.Errorf("6000 ft: red %d yellow %d, want none", r, y)
	}
	fly(u, 180, 5, 0, 120, 3500) // 550 ft below: yellow
	if r, y := colours(); r != 0 || y == 0 {
		t.Errorf("3500 ft: red %d yellow %d, want yellow only", r, y)
	}
	fly(u, 180, 5, 0, 120, 3000) // 50 ft below: red
	if r, _ := colours(); r == 0 {
		t.Error("3000 ft: no red")
	}
	fly(u, 180, 5, 0, 120, 300) // flat ground 28 ft above: red all round
	if r, _ := colours(); r < 1000 {
		t.Errorf("300 ft: only %d red pixels", r)
	}

	// peak behind the aircraft: shown in 360° view, not in 120° view
	fly(u, 0, 5, 0, 120, 3000)
	if r, _ := colours(); r == 0 {
		t.Error("360°: peak behind not shown")
	}
	u.Press(KeyMENU)
	u.Turn(RightInner, 1)
	u.Press(KeyENT) // View 120°?
	if !u.terr.view120 {
		t.Fatal("view 120° not selected")
	}
	if r, _ := colours(); r != 0 {
		t.Errorf("120°: %d red pixels from terrain behind", r)
	}

	// CLR toggles aviation data
	u.Press(KeyCLR)
	if !u.terr.hideAviation {
		t.Error("CLR did not hide aviation data")
	}
}
