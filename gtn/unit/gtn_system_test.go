package unit

import (
	"image/color"
	"strings"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// openTile goes HOME and touches tile (row, col) of the Home page, row 2
// being the third row (after Down).
func openTile(u *Unit, row, col int) {
	u.Press(KeyHome)
	if row == 2 {
		u.Touch(rightKeys.Max.X-20, rightKeys.Min.Y+20) // Down
		row = 1
	}
	tapTile(u, row, col)
}

// TestGTNHomeScrollResets: HOME shows the top of the Home page, from
// another page or from Home itself (trainer).
func TestGTNHomeScrollResets(t *testing.T) {
	u := newGTN635(t)
	openTile(u, 2, 3)
	if u.Page() != "System" {
		t.Fatalf("third row, fourth tile: %q", u.Page())
	}
	u.Press(KeyHome)
	tapTile(u, 0, 3)
	if u.Page() != "Weather" {
		t.Fatalf("after HOME, first row: %q", u.Page())
	}
	u.Press(KeyHome)
	u.Touch(rightKeys.Max.X-20, rightKeys.Min.Y+20)
	u.Press(KeyHome)
	tapTile(u, 0, 0)
	if u.Page() != "Map" {
		t.Fatalf("HOME on Home did not scroll back: %q", u.Page())
	}
}

// TestGTN635SystemMenu: the 635's System tiles (trainer): no User Fields,
// Backlight, and Connext Setup greyed out.
func TestGTN635SystemMenu(t *testing.T) {
	u := newGTN635(t)
	openTile(u, 2, 3)
	shot(t, u, "gtn635-system")
	var names []string
	for _, tl := range u.systemTiles() {
		names = append(names, strings.ReplaceAll(tl.label, "\n", " "))
	}
	want := "System Status,GPS Status,External LRUs,Setup,Alerts,Units,Audio,Backlight,Connext Setup"
	if got := strings.Join(names, ","); got != want {
		t.Fatalf("tiles %s", got)
	}
	u.Touch(rightKeys.Max.X-20, rightKeys.Min.Y+20) // Down
	tapTile(u, 1, 0)                                // Connext Setup
	if u.Page() != "System" {
		t.Fatalf("greyed Connext Setup opened %q", u.Page())
	}
	// the GTN 625 keeps its User Fields tile
	u6 := newTestUnit(t)
	if len(u6.systemTiles()) != 10 || u6.systemTiles()[5].label != "User\nFields" {
		t.Fatal("GTN 625 System tiles changed")
	}
}

// TestGTNSystemPages opens every System page and its sub pages.
func TestGTNSystemPages(t *testing.T) {
	u := newGTN635(t)
	open := func(i int) {
		openTile(u, 2, 3)
		if i >= 4 {
			tapTile(u, 1, i-4)
		} else {
			tapTile(u, 0, i)
		}
	}
	for i, want := range []string{"System - System Status", "System - GPS Status", "System - External LRUs", "System - Setup",
		"System - Alerts", "System - Units", "System - Audio", "System - Backlight"} {
		open(i)
		if u.Page() != want {
			t.Fatalf("tile %d opened %q, want %q", i, u.Page(), want)
		}
		shot(t, u, "gtn635-"+strings.ToLower(strings.ReplaceAll(strings.TrimPrefix(want, "System - "), " ", "-")))
	}
	open(0)
	u.Touch(centre(ssInfo))
	if u.Page() != "System - System Info" {
		t.Fatalf("System Info: %q", u.Page())
	}
	open(0)
	u.Touch(centre(ssDB[0]))
	if u.Page() != "System - Active Database Info" {
		t.Fatalf("Active: %q", u.Page())
	}
	open(0)
	u.Touch(centre(ssDB[2])) // Conflicts: greyed
	if u.Page() != "System - System Status" {
		t.Fatalf("Conflicts: %q", u.Page())
	}
	open(1)
	u.Touch(centre(slotMenu)) // SBAS
	if u.Page() != "SBAS Providers" {
		t.Fatalf("SBAS: %q", u.Page())
	}
	u.Touch(275, 65) // WAAS off
	if !u.gsys.sbasOff[0] {
		t.Fatal("WAAS not turned off")
	}
}

// TestGTN635SetupCOM: Setup has a COM tile on the 635; its page sets the
// channel spacing, reverse look-up and sidetone (PG 15.4.4).
func TestGTN635SetupCOM(t *testing.T) {
	u := newGTN635(t)
	openTile(u, 2, 3)
	tapTile(u, 0, 3) // Setup
	shot(t, u, "gtn635-setup")
	u.Touch(centre(setup635Tiles[3]))
	if u.Page() != "System - Setup COM" {
		t.Fatalf("COM tile opened %q", u.Page())
	}
	u.Touch(170, 70) // channel spacing
	u.Touch(378, 70) // reverse look-up
	u.Touch(440, 195)
	shot(t, u, "gtn635-setup-com")
	if !u.com.spacing833 || u.com.lookup || u.com.sideOffset != 1 {
		t.Fatalf("spacing833 %v lookup %v sidetone %d", u.com.spacing833, u.com.lookup, u.com.sideOffset)
	}
	// 8.33 kHz channels now: the small knob steps 5 kHz
	u.Press(KeyHome)
	_, s0 := u.COM()
	u.Turn(Small, 1)
	if _, s := u.COM(); s-s0 != 5 {
		t.Fatalf("8.33 kHz step %d", s-s0)
	}
}

// TestGTNArrivalAlert: with Arrival on, a message when the aircraft comes
// within the proximity of the destination (PG 15.5), once.
func TestGTNArrivalAlert(t *testing.T) {
	u := newTestUnit(t)
	dest := u.DB.Find("YSSY", geo.LatLon{})[0]
	fp := &nav.FlightPlan{}
	fp.Waypoints = append(fp.Waypoints, u.DB.Find("YSBK", geo.LatLon{})[0], dest)
	u.Nav.ActivatePlan(fp)
	openTile(u, 2, 3)
	tapTile(u, 1, 0) // Alerts
	if u.Page() != "System - Alerts" {
		t.Fatalf("on %q", u.Page())
	}
	u.Touch(194, 94) // Arrival on
	u.Touch(356, 94) // Proximity
	typeNum(u, "050")
	u.Touch(centre(rightKeys)) // Enter
	if !u.gsys.arrival || u.gsys.arrivalNM != 5 {
		t.Fatalf("arrival %v %.1f NM", u.gsys.arrival, u.gsys.arrivalNM)
	}
	n := len(u.msgs)
	at := func(nm float64) {
		u.Update(nav.State{Valid: true, Pos: geo.Destination(dest.Pos, 270, nm), GSKt: 120, TrackTrue: 90, MagVar: 12.5, AltFt: 2000, Time: time.Now().UTC()})
	}
	at(8)
	at(4)
	at(3)
	if len(u.msgs) != n+1 || !strings.Contains(u.msgs[n], "YSSY") {
		t.Fatalf("messages %q", u.msgs[n:])
	}
}

// TestGTNAirspaceAlertSettings: the GTN's Airspace Alert Options set the
// alert groups and buffer the alerts use.
func TestGTNAirspaceAlertSettings(t *testing.T) {
	u := newGTN635(t)
	openTile(u, 2, 3)
	tapTile(u, 1, 0)
	u.Touch(274, 204) // Airspace Alert Options
	if u.Page() != "System - Airspace Alerts" {
		t.Fatalf("on %q", u.Page())
	}
	shot(t, u, "gtn635-airspace-alerts")
	u.Touch(413, 60) // Class D off
	if u.gnc.airAlert[gncAlertD] || !u.gnc.airAlert[gncAlertB] || u.airBufferFt() != 200 {
		t.Fatalf("alerts %v buffer %.0f", u.gnc.airAlert, u.airBufferFt())
	}
}

// TestGTNUnitsPage: the Units list scrolls and sets units; the variation is
// set only for a User NAV angle.
func TestGTNUnitsPage(t *testing.T) {
	u := newGTN635(t)
	openTile(u, 2, 3)
	tapTile(u, 1, 1)
	u.Touch(274, 134) // Distance/Speed
	if u.Page() != "Distance/Speed" {
		t.Fatalf("on %q", u.Page())
	}
	u.Touch(r1c2()) // Statute Miles
	if u.units.dist != distSM {
		t.Fatal("distance not set")
	}
	p := u.top().(*gtnUnitsPage)
	u.Turn(Large, 2) // the 635's knobs tune the COM here
	u.Touch(rightKeys.Max.X-20, rightKeys.Min.Y+20)
	u.Touch(rightKeys.Max.X-20, rightKeys.Min.Y+20)
	if p.top != 2 {
		t.Fatalf("Down twice: top %d", p.top)
	}
	shot(t, u, "gtn635-units-down")
	u.Touch(274, 134) // Magnetic Variation (second row): greyed for a magnetic NAV angle
	if u.Page() != "System - Units" {
		t.Fatalf("variation opened %q", u.Page())
	}
}

// r1c2 is the second choice key of a choicePage.
func r1c2() (int, int) { return gtnGeom.main.Min.X + 40 + 175 + 80, gtnGeom.main.Min.Y + 34 + 31 }

// TestGTNWeatherServicesUtilities: the Weather and Services menus and the
// Utilities pages that were missing.
func TestGTNWeatherServicesUtilities(t *testing.T) {
	u := newGTN635(t)
	openTile(u, 0, 3)
	if u.Page() != "Weather" {
		t.Fatalf("Weather tile: %q", u.Page())
	}
	shot(t, u, "gtn635-weather")
	u.Touch(340, 78)
	if u.Page() != "FIS-B Weather" {
		t.Fatalf("FIS-B tile: %q", u.Page())
	}
	openTile(u, 2, 1)
	if u.Page() != "Services" {
		t.Fatalf("Services tile: %q", u.Page())
	}
	shot(t, u, "gtn635-services")
	u.Touch(140, 80)
	if u.Page() != "Services - Phone" {
		t.Fatalf("Phone tile: %q", u.Page())
	}
	for _, c := range []struct {
		x, y int
		want string
	}{{273, 70, "Utilities - RAIM Prediction"}, {273, 180, "Utilities - Checklists"}, {410, 180, "Utilities - Logs"}} {
		openTile(u, 2, 2)
		u.Touch(rightKeys.Max.X-20, rightKeys.Min.Y+20) // Down
		u.Touch(c.x, c.y)
		if u.Page() != c.want {
			t.Fatalf("got %q, want %q", u.Page(), c.want)
		}
		shot(t, u, "gtn635-"+strings.ToLower(strings.ReplaceAll(strings.TrimPrefix(c.want, "Utilities - "), " ", "-")))
	}
}

// TestGTNTrafficPage: the GTN's Traffic page has In / Out over the GTN's
// ranges, starts at 24 NM (trainer), and its menu takes the keys away.
func TestGTNTrafficPage(t *testing.T) {
	u := newGTN635(t)
	openTile(u, 0, 1)
	if u.Page() != "Traffic" {
		t.Fatalf("Traffic tile: %q", u.Page())
	}
	if r := u.trfRanges()[u.trfc.rng]; r != 24 {
		t.Fatalf("range %.0f NM", r)
	}
	u.Touch(rightKeys.Max.X-20, rightKeys.Min.Y+20) // Out
	if r := u.trfRanges()[u.trfc.rng]; r != 40 {
		t.Fatalf("Out: %.0f NM", r)
	}
	pos := u.state.Pos
	u.SetTraffic([]Traffic{{ID: "VH-ABC", Pos: geo.Destination(pos, 300, 10), AltFt: u.state.AltFt + 400, TrackTrue: 120, GSKt: 100}})
	shot(t, u, "gtn635-traffic")
	u.Touch(centre(slotMenu))
	fk := u.top().keys(u)
	if fk.menu != nil || len(fk.right) != 0 {
		t.Fatal("Traffic Menu keeps the Menu or range keys")
	}
	shot(t, u, "gtn635-traffic-menu")
	u.Touch(centre(slotBack))
	if u.Page() != "Traffic" || u.top().(*trafficPage).menu {
		t.Fatal("Back did not close the menu")
	}
}

// TestGTNTerrainMenuKeys: the Terrain Menu takes the Menu and range keys
// away; Back closes it (trainer).
func TestGTNTerrainMenuKeys(t *testing.T) {
	u := newGTN635(t)
	openTile(u, 0, 2)
	u.Touch(centre(slotMenu))
	fk := u.top().keys(u)
	if fk.menu != nil || len(fk.right) != 0 {
		t.Fatal("Terrain Menu keeps the Menu or range keys")
	}
	u.Touch(centre(slotBack))
	if u.Page() != "Terrain" || u.top().(*terrainPage).menu {
		t.Fatal("Back did not close the menu")
	}
}

// TestGTNStartup: the start-up screens (PG 1.4): databases, Continue, the
// Instrument Panel Self-Test with fuel, Continue, Home. HOME and Direct-To
// wait until then.
func TestGTNStartup(t *testing.T) {
	u := newGTN635(t)
	u.ShowStartup()
	if u.Page() != "Start-Up Databases" {
		t.Fatalf("starts on %q", u.Page())
	}
	shot(t, u, "gtn635-startup-db")
	u.Press(KeyHome)
	u.Press(KeyDirect)
	u.Hold(KeyHome)
	if u.Page() != "Start-Up Databases" {
		t.Fatalf("HOME / Direct-To left the start-up screen: %q", u.Page())
	}
	u.Touch(centre(rightKeys)) // Continue
	if u.Page() != "Instrument Panel Self-Test" {
		t.Fatalf("after Continue: %q", u.Page())
	}
	u.Touch(170, 150) // Fuel on Board
	typeNum(u, "40")
	u.Touch(centre(rightKeys)) // Enter
	if u.trip.fob != 40 || u.Page() != "Instrument Panel Self-Test" {
		t.Fatalf("fuel on board %.0f, on %q", u.trip.fob, u.Page())
	}
	shot(t, u, "gtn635-startup-test")
	u.Touch(centre(rightKeys)) // Continue
	if u.Page() != "Home" {
		t.Fatalf("after Continue: %q", u.Page())
	}
	// the GNC 355 has no start-up screens here
	g := NewModel(u.DB, GNC355)
	g.ShowStartup()
	if g.onStartup() {
		t.Fatal("GNC 355 shows the GTN start-up screens")
	}
}

// TestDBValidity: the navigation database line of the start-up screen and
// the dates on Active Database Info, as the GTN 635 trainer shows its
// cycle 2409 database: "2409, Expired 03-OCT-24" once it has expired, in
// amber when not current (PG 1.4.1, 8.7.3).
func TestDBValidity(t *testing.T) {
	c, _ := navdb.ParseCycle("2409")
	tests := []struct {
		at       time.Time
		line     string
		amber    bool
		eff, exp color.RGBA
	}{
		{time.Date(2024, 9, 20, 12, 0, 0, 0, time.UTC), "2409, Expires 03-OCT-24", false, white, white},
		{time.Date(2024, 10, 3, 0, 0, 0, 0, time.UTC), "2409, Expired 03-OCT-24", true, white, yellow},
		{time.Date(2024, 9, 1, 0, 0, 0, 0, time.UTC), "2409, Effective 05-SEP-24", true, yellow, white},
	}
	for _, tt := range tests {
		line, col := dbValidity(c, tt.at)
		if line != tt.line || (col == yellow) != tt.amber {
			t.Errorf("%v: %q amber %v", tt.at, line, col == yellow)
		}
		if eff, exp := cycleColors(c, tt.at); eff != tt.eff || exp != tt.exp {
			t.Errorf("%v: dates %v %v", tt.at, eff, exp)
		}
	}
	if line, _ := dbValidity(navdb.Cycle{}, time.Now()); line != "unknown" {
		t.Errorf("no cycle: %q", line)
	}
	// the unit shows the cycle its data states, else today's
	u := newGTN635(t)
	u.now = func() time.Time { return time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC) }
	if v := u.navVersion(); v.Cycle.String() != "2612" {
		t.Errorf("demo data: cycle %s", v.Cycle)
	}
	u.DB.SetVersion(navdb.Version{Region: "X-Plane", Cycle: c})
	if v := u.navVersion(); v.Cycle != c || v.Region != "X-Plane" {
		t.Errorf("X-Plane data: %+v", v)
	}
	u.ShowStartup()
	shot(t, u, "gtn635-startup-db-expired")
	u.push(&gtnDBPage{})
	shot(t, u, "gtn635-active-db")
}
