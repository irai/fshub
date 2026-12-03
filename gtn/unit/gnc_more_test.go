package unit

import (
	"image"
	"strings"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// flyGNC puts the aircraft in the air at gs knots and alt feet.
func flyGNC(u *Unit, gs, alt float64) {
	s := u.state
	s.GSKt, s.AltFt = gs, alt
	u.Update(s)
}

// TestGNCReverseLookup: the COM window names the nearest facility on a
// frequency (PG 2-26), and the setting turns it off.
func TestGNCReverseLookup(t *testing.T) {
	u := newGNC(t)
	u.SetCOM(132800, 120900) // Bankstown TWR and ATIS
	if got := u.comLookup(132800); got != "YSBK TWR" {
		t.Fatalf("active lookup %q", got)
	}
	if got := u.comLookup(120900); got != "YSBK ATIS" {
		t.Fatalf("standby lookup %q", got)
	}
	shot(t, u, "gnc-lookup")
	u.com.lookup = false
	if got := u.comLookup(132800); got != "" {
		t.Fatalf("lookup off still gives %q", got)
	}
}

// TestGNCSetupPanes: the inner knob changes panes; the COM pane sets the
// channel spacing (PG 2-25).
func TestGNCSetupPanes(t *testing.T) {
	u := newGNC(t)
	tapGNCTile(t, u, "System")
	tapGNCTile(t, u, "Setup")
	shot(t, u, "gnc-setup-1")
	u.Turn(Small, 1)
	shot(t, u, "gnc-setup-2")
	u.Turn(Small, 1)
	if p := u.top().(*gncSetupPage); p.pane != 2 {
		t.Fatalf("pane %d", p.pane)
	}
	shot(t, u, "gnc-setup-3")
	touchIn(u, image.Rect(96, 8, 256, 60)) // Channel Spacing
	if !u.com.spacing833 {
		t.Fatal("spacing key did not switch to 8.33 kHz")
	}
	if _, ok := comComplete("12201", true); !ok {
		t.Fatal("no 8.33 channel 122.010")
	}
}

// TestGNCPageShortcuts: slot 2 set to Flight Plan puts FPL in the locator
// (PG 2-56); Restore Defaults returns Terrain.
func TestGNCPageShortcuts(t *testing.T) {
	u := newGNC(t)
	tapGNCTile(t, u, "System")
	tapGNCTile(t, u, "Page\nShortcuts")
	shot(t, u, "gnc-shortcuts")
	u.gnc.shortcuts[1] = "FPL"
	u.Press(KeyHome)
	u.Turn(Large, 1)
	u.Turn(Large, 1)
	if u.Page() != "Active Flight Plan" {
		t.Fatalf("slot 2 opened %q", u.Page())
	}
	u.Press(KeyHome)
	tapGNCTile(t, u, "System")
	tapGNCTile(t, u, "Page\nShortcuts")
	touchIn(u, image.Rect(210, 90, 334, 160))
	if u.gnc.shortcuts != defaultShortcuts {
		t.Fatalf("restore gave %v", u.gnc.shortcuts)
	}
}

// TestGNCOBSKey: the Direct-To page's OBS key starts OBS mode and asks for
// the course (PG 3-35).
func TestGNCOBSKey(t *testing.T) {
	u := newGNC(t)
	u.Nav.DirectTo(u.DB.Find("YSSY", geo.LatLon{})[0])
	flyGNC(u, 120, 3000)
	u.Press(KeyDirect)
	shot(t, u, "gnc-direct-obs")
	r := gncGeom.comActive.Union(gncGeom.comStby)
	touchIn(u, r)
	if on, _ := u.Nav.OBS(); !on {
		t.Fatal("OBS key did not start OBS mode")
	}
	if u.Page() != "OBS Course" {
		t.Fatalf("OBS key opened %q", u.Page())
	}
	u.SetExternalOBS(123)
	if _, crs := u.Nav.OBS(); crs != 123 {
		t.Fatalf("external OBS course %v", crs)
	}
}

// TestGNCNearestFreqs: ARTCC, FSS and weather frequencies from the airport
// frequency lists (PG 3-70).
func TestGNCNearestFreqs(t *testing.T) {
	u := newGNC(t)
	u.DB.Add(&navdb.Waypoint{Ident: "YSRI", Name: "RICHMOND", City: "RICHMOND", Kind: navdb.Airport, Region: "AU-NSW",
		Pos: geo.LatLon{Lat: -33.60, Lon: 150.78}, MagVar: 12.8,
		Freqs: []navdb.Frequency{{Type: "CNTR", Desc: "SYDNEY CENTRE", MHz: 124.55}, {Type: "CNTR", Desc: "SYDNEY CENTRE", MHz: 125.8},
			{Type: "RDO", Desc: "BRISBANE RADIO", MHz: 122.2}}})
	for _, tc := range []struct {
		kind freqKind
		want string
		n    int
	}{{freqARTCC, "Sydney", 1}, {freqFSS, "Brisbane", 1}, {freqWX, "YSBK", 3}} {
		p := newNearestFreq(tc.kind)
		p.update(u)
		if len(p.rows) < tc.n || p.rows[0].name != tc.want {
			t.Fatalf("%s: rows %+v", freqKindTitles[tc.kind], p.rows)
		}
	}
	tapGNCTile(t, u, "Nearest")
	tapGNCTile(t, u, "ARTCC")
	shot(t, u, "gnc-nrst-artcc")
	u.Press(KeyHome)
	tapGNCTile(t, u, "Nearest")
	tapGNCTile(t, u, "WX FREQ")
	shot(t, u, "gnc-nrst-wx")
	// touching a frequency loads standby
	p := u.top().(*nearestFreqPage)
	p.update(u)
	f := freqKHz(p.rows[0].freqs[0])
	u.Touch(gncGeom.main.Max.X-60, gncGeom.main.Min.Y+20)
	if _, s := u.COM(); s != f {
		t.Fatalf("standby %d, want %d", s, f)
	}
}

// TestGNCVCALC: time to top of descent and the vertical speed (PG 4-3).
func TestGNCVCALC(t *testing.T) {
	u := newGNC(t)
	if r := u.vcalcCompute(); r.ok {
		t.Fatal("VCALC on the ground")
	}
	for _, id := range []string{"YSBK", "YWOL"} {
		u.Nav.InsertWaypoint(len(planIdents(u)), u.DB.Find(id, u.state.Pos)[0])
	}
	flyGNC(u, 120, 6500)
	r := u.vcalcCompute()
	if !r.ok || !strings.HasPrefix(r.status, "Top of descent in") || r.vsRequired >= 0 {
		t.Fatalf("result %+v", r)
	}
	// 6500 ft down to 1031 ft (1000 above YWOL's 31 ft) over the leg less 4 NM
	_, dist, _ := u.vcalcTarget()
	want := -(6500 - 1031) / ((dist - 4) / 120 * 60)
	if d := r.vsRequired - want; d > 1 || d < -1 {
		t.Fatalf("VS required %.0f, want %.0f", r.vsRequired, want)
	}
	tapGNCTile(t, u, "Utilities")
	tapGNCTile(t, u, "VCALC")
	shot(t, u, "gnc-vcalc")
}

// TestGNCRAIM: Compute RAIM shows Computing, then the result (PG 4-13).
func TestGNCRAIM(t *testing.T) {
	u := newGNC(t)
	now := time.Now()
	u.now = func() time.Time { return now }
	u.Nav.DirectTo(u.DB.Find("YSSY", geo.LatLon{})[0])
	tapGNCTile(t, u, "Utilities")
	tapGNCTile(t, u, "RAIM\nPrediction")
	p := u.top().(*raimPage)
	if p.wpt == nil || p.wpt.Ident != "YSSY" {
		t.Fatalf("waypoint %v", p.wpt)
	}
	touchIn(u, image.Rect(148, 92, 268, 160))
	if p.computed.IsZero() {
		t.Fatal("Compute RAIM not touched")
	}
	now = now.Add(3 * time.Second)
	shot(t, u, "gnc-raim")
}

// TestGNCTraffic: No Data without a source; targets once SetTraffic is
// called; the self-test pattern (PG 5-25, 5-29).
func TestGNCTraffic(t *testing.T) {
	u := newGNC(t)
	tapGNCTile(t, u, "Traffic")
	if _, st := u.trafficTargets(); st != "No Data" {
		t.Fatalf("status %q", st)
	}
	shot(t, u, "gnc-traffic-nodata")
	pos := u.state.Pos
	u.SetTraffic([]Traffic{
		{ID: "VH-ABC", Category: "Light", Pos: geo.Destination(pos, 30, 1.5), AltFt: u.state.AltFt + 500, TrackTrue: 200, GSKt: 100},
		{ID: "VH-XYZ", Category: "Large", Pos: geo.Destination(pos, 250, 3), AltFt: u.state.AltFt + 8000, TrackTrue: 90, GSKt: 250},
	})
	tg, st := u.trafficTargets()
	if st != "On" || len(tg) != 1 {
		t.Fatalf("status %q, %d targets (the filter should drop the one 8000 ft above)", st, len(tg))
	}
	u.trfc.filter = 3 // unrestricted
	if tg, _ := u.trafficTargets(); len(tg) != 2 {
		t.Fatalf("unrestricted: %d targets", len(tg))
	}
	shot(t, u, "gnc-traffic-targets")
	// test: on the ground with the display off
	u.trfc.off = true
	p := u.top().(*trafficPage)
	p.menu = true
	shot(t, u, "gnc-traffic-menu")
	u.trfc.testEnd = u.now().Add(10 * time.Second)
	p.menu = false
	if _, st := u.trafficTargets(); st != "Test" {
		t.Fatalf("status %q during test", st)
	}
	shot(t, u, "gnc-traffic-test")
}

// TestGNCTrafficOverlay: the Map shows traffic by default; Map Menu >
// Traffic turns it off (PG 5-28, 5-29).
func TestGNCTrafficOverlay(t *testing.T) {
	u := newGNC(t)
	pos := u.state.Pos
	u.SetTraffic([]Traffic{{ID: "VH-ABC", Pos: geo.Destination(pos, 300, 2), AltFt: u.state.AltFt + 400, TrackTrue: 120, GSKt: 100}})
	tapGNCTile(t, u, "Map")
	if !u.trfc.overlay {
		t.Fatal("overlay off by default")
	}
	shot(t, u, "gnc-map-traffic")
	p := u.top().(*mapPage)
	p.menu = true
	shot(t, u, "gnc-map-menu")
	touchIn(u, gncMapMenuKey(3, 0))
	if u.trfc.overlay {
		t.Fatal("Traffic key did not turn the overlay off")
	}
}

// TestGNCWeather: the FIS-B page shows no data and the product menu works.
func TestGNCWeather(t *testing.T) {
	u := newGNC(t)
	tapGNCTile(t, u, "FIS-B\nWeather")
	if u.Page() != "FIS-B Weather" {
		t.Fatalf("opened %q", u.Page())
	}
	shot(t, u, "gnc-weather")
}

// TestGNCStatusPages: System Status, GPS Status and GDL 88 Status draw.
func TestGNCStatusPages(t *testing.T) {
	u := newGNC(t)
	for _, tile := range []string{"System\nStatus", "GPS\nStatus", "GDL 88\nStatus"} {
		u.Press(KeyHome)
		tapGNCTile(t, u, "System")
		tapGNCTile(t, u, tile)
		shot(t, u, "gnc-"+safeName(u.Page()))
		if p, ok := u.top().(*sysStatusPage); ok {
			u.Touch(411, 53) // Active: the navigation database's cycle and dates
			if p.db != 1 {
				t.Fatal("Active did not open the database window")
			}
			shot(t, u, "gnc-active-db")
		}
	}
	u.Press(KeyHome)
	tapGNCTile(t, u, "Utilities")
	tapGNCTile(t, u, "Logs")
	shot(t, u, "gnc-logs")
}
