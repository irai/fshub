package gdu1210

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"math"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/garmin/efis"
	"github.com/irai/fshub/panels/sensor"
	"github.com/irai/fshub/panels/sim"
	"github.com/irai/fshub/panels/sim/demo"
	"github.com/irai/fshub/panels/sim/simtest"
)

// cruise is a state in level cruise with every source valid.
func cruise() state {
	return state{
		now:      time.Unix(0, 0),
		att:      labels.AttitudeRec{HeadingMag: 166, HeadingTrue: 178},
		attOK:    true,
		air:      labels.AirDataRec{IAS: 132, AltIndFt: 5300, VSFPM: 0, BaroMB: 1009, OATC: 5},
		airOK:    true,
		gps:      labels.GPSPositionRec{Lat: -33.9, Lon: 151, GSKt: 140, TrackTrue: 180, Fix: true},
		gpsOK:    true,
		sim:      labels.SimInfoRec{MagVar: 12, WindDir: 300, WindKt: 10, ZuluSec: 6*3600 + 35*60},
		simOK:    true,
		ap:       labels.APStateRec{Master: true, HeadingHold: true, AltitudeHold: true, HeadingLock: 170, AltitudeLock: 5300, AltitudeTarget: 5300},
		apOK:     true,
		eng:      []efis.Engine{{RPM: 2340, MAPInHg: math.NaN(), FFGPH: 10, EGTF: 1380, CHTF: math.NaN(), OilPSI: 60, OilF: 190, FuelPSI: math.NaN()}},
		engOK:    true,
		afr:      labels.AirframeRec{LeftMainGal: 12, RightMainGal: 12, LeftAuxGal: 12, RightAuxGal: 3, BusVolts: 29.2, AltAmps: 11, BatAmps: 1, GLoad: 1},
		afrOK:    true,
		tasKt:    140,
		nav:      navView{ok: true, name: "GPS1", valid: true, crs: 150, dev: 0.3, toFrom: labels.ToFromTo, ident: "KXMP", disNM: 12.4, disOK: true, phase: "ENR"},
		knob:     "HDG",
		profile:  defaultProfile,
		settings: defaultSettings,
		db:       navdb.Demo(),
		traffic: []labels.TrafficRec{
			{ID: "VH-ABC", Lat: -33.95, Lon: 151.0, AltFt: 5500, VSFpm: -700},
			{ID: "VH-XYZ", Lat: -34.0, Lon: 150.9, AltFt: 3000},
			{ID: "VH-TA", Lat: -33.915, Lon: 151.0, AltFt: 5200},
		},
		trafficOK: true,
		hasPlan:   true,
		plan: nav.SharedPlan{Active: "KXMP", Waypoints: []nav.SharedWaypoint{
			{Ident: "YSSY", Lat: -33.75, Lon: 151.08}, {Ident: "KXMP", Lat: -34.10, Lon: 150.95}, {Ident: "BOBET", Lat: -34.30, Lon: 150.70}}},
	}
}

func draw(st state) *image.RGBA {
	c := gfx.New(W, H)
	render(c, st)
	return c.Img
}

func isSky(c color.Color) bool {
	r, g, b, _ := c.RGBA()
	return b > 2*r && b > g
}

func isGround(c color.Color) bool {
	r, g, b, _ := c.RGBA()
	return r > b && g > b && r > 0x5000
}

func savePNG(t *testing.T, name string, img image.Image) {
	dir := os.Getenv("GDU_SCREENSHOTS")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// TestAttitude checks the horizon: level, nose up and banked right. In a
// right bank the horizon's right side rises (PG 3-17).
func TestAttitude(t *testing.T) {
	tests := []struct {
		name        string
		pitch, roll float32
		pt          image.Point
		sky, ground bool
	}{
		{"level sky", 0, 0, image.Pt(360, 150), true, false},
		{"level ground", 0, 0, image.Pt(360, 280), false, true},
		{"nose up 5: the horizon drops", 5, 0, image.Pt(360, attCY+40), true, false},
		{"right bank: ground rises on the right", 0, 30, image.Pt(attCX+120, attCY-30), false, true},
		{"right bank: sky stays up on the left", 0, 30, image.Pt(attCX-120, attCY-30), true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := cruise()
			st.att.Pitch, st.att.Roll = tt.pitch, tt.roll
			img := draw(st)
			px := img.At(tt.pt.X, tt.pt.Y)
			if tt.sky && !isSky(px) {
				t.Errorf("%v: want sky, got %v", tt.pt, px)
			}
			if tt.ground && !isGround(px) {
				t.Errorf("%v: want ground, got %v", tt.pt, px)
			}
		})
	}
}

// TestFailures checks the red X over data that is missing.
func TestFailures(t *testing.T) {
	st := cruise()
	st.attOK, st.airOK = false, false
	img := draw(st)
	savePNG(t, "gdu1210-failed.png", img)
	redAt := func(p image.Point) bool {
		r, g, b, _ := img.At(p.X, p.Y).RGBA()
		return r > 0xc000 && g < 0x4000 && b < 0x4000
	}
	// the X's diagonals cross the centre of each box
	for _, p := range []image.Point{{110 + (385-110)/4, 40 + (380-40)/4}, {spdTape.Min.X + 24, selSpdBox.Min.Y + (spdTape.Max.Y-selSpdBox.Min.Y)/4}} {
		found := false
		for dx := -3; dx <= 3 && !found; dx++ {
			for dy := -3; dy <= 3 && !found; dy++ {
				found = redAt(p.Add(image.Pt(dx, dy)))
			}
		}
		if !found {
			t.Errorf("no red X near %v", p)
		}
	}
}

// TestScreens renders the layouts a pilot sees and saves them when
// GDU_SCREENSHOTS names a folder.
func TestScreens(t *testing.T) {
	st := cruise()
	savePNG(t, "gdu1210-cruise.png", draw(st))

	st.att.Pitch, st.att.Roll = 6, -22
	st.air.IAS, st.air.VSFPM, st.altTrend, st.iasTrend, st.hdgTrend, st.turnRate = 95, 900, 90, -6, -18, -3
	st.nav = navView{ok: true, vloc: true, name: "LOC1", valid: true, crs: 160, dev: -0.5, toFrom: labels.ToFromTo, ident: "ISY", gsOK: true, gsDev: 0.4}
	savePNG(t, "gdu1210-approach.png", draw(st))

	st = cruise()
	st.engOK, st.eng, st.gpsOK, st.simOK, st.apOK = false, nil, false, false, false
	st.nav = navView{}
	savePNG(t, "gdu1210-nodata.png", draw(st))
}

// TestPages renders each MFD page and the standard HSI, with and without
// north up.
func TestPages(t *testing.T) {
	for _, pg := range mfdPages {
		for _, north := range []bool{false, true} {
			st := cruise()
			st.mfdPage, st.northUp = pg, north
			name := "gdu1210-page-" + pg
			if north {
				name += "-north"
			}
			savePNG(t, name+".png", draw(st))
		}
	}
	st := cruise()
	st.hsiMap = false
	savePNG(t, "gdu1210-standard-hsi.png", draw(st))
	// a direct-to on the flight plan page
	st = cruise()
	st.mfdPage = pageFPL
	st.plan.Direct = &nav.SharedWaypoint{Ident: "YSCN", Lat: -34.04, Lon: 150.69}
	savePNG(t, "gdu1210-page-FPL-direct.png", draw(st))
}

// TestPlanProcedureLegs: on a missed approach the active leg ("5700ft",
// a climb to an altitude) is a procedure leg, not an en route waypoint.
// The map draws it in magenta from the navigator's legs; a navigator that
// sends only the en route waypoints leaves no active leg to draw.
func TestPlanProcedureLegs(t *testing.T) {
	here := geo.LatLon{Lat: -33.70, Lon: 150.85}
	enroute := []nav.SharedWaypoint{{Ident: "YSBK", Lat: -33.92, Lon: 150.99}, {Ident: "YBTH", Lat: -33.53, Lon: 150.27}}
	legs := []nav.SharedWaypoint{enroute[0],
		{Ident: "RW35", Lat: -33.78, Lon: 150.84}, {Ident: "5700ft", Lat: -33.60, Lon: 150.82}, {Ident: "BTHMH", Lat: -33.55, Lon: 150.60}}
	magentaPx := func(sp nav.SharedPlan) int {
		st := cruise()
		st.plan = sp
		c := gfx.New(400, 400)
		v := mapView{efis.MapView{C: c, Here: here, AC: image.Pt(200, 200), Up: 0, PxPerNM: 10}}
		v.plan(st)
		n := 0
		for i := 0; i < len(c.Img.Pix); i += 4 {
			if c.Img.Pix[i] == efis.Magenta.R && c.Img.Pix[i+1] == efis.Magenta.G && c.Img.Pix[i+2] == efis.Magenta.B {
				n++
			}
		}
		return n
	}
	if n := magentaPx(nav.SharedPlan{Active: "5700ft", Waypoints: enroute, Legs: legs, ActiveLeg: 2}); n < 200 {
		t.Errorf("active missed approach leg: %d magenta pixels, want the leg drawn", n)
	}
	if n := magentaPx(nav.SharedPlan{Active: "5700ft", Waypoints: enroute}); n != 0 {
		t.Errorf("no legs from the navigator: %d magenta pixels, want none", n)
	}
	st := cruise()
	st.plan = nav.SharedPlan{Active: "5700ft", Waypoints: enroute, Legs: legs, ActiveLeg: 2}
	if got := activeIndex(st); got != 2 {
		t.Errorf("activeIndex %d, want 2", got)
	}
	st.mfdPage = pageFPL
	savePNG(t, "gdu1210-page-FPL-procedure.png", draw(st))
}

func TestClipCircle(t *testing.T) {
	tests := []struct {
		name               string
		x0, y0, x1, y1     float64
		ok                 bool
		wx0, wy0, wx1, wy1 float64
	}{
		{"inside", -1, 0, 1, 0, true, -1, 0, 1, 0},
		{"through", -20, 0, 20, 0, true, -10, 0, 10, 0},
		{"half out", 0, 0, 0, 30, true, 0, 0, 0, 10},
		{"outside", 20, 20, 30, 20, false, 0, 0, 0, 0},
	}
	for _, tt := range tests {
		x0, y0, x1, y1, ok := efis.ClipCircle(tt.x0, tt.y0, tt.x1, tt.y1, 0, 0, 10)
		if ok != tt.ok || (ok && (math.Abs(x0-tt.wx0) > 1e-9 || math.Abs(y0-tt.wy0) > 1e-9 || math.Abs(x1-tt.wx1) > 1e-9 || math.Abs(y1-tt.wy1) > 1e-9)) {
			t.Errorf("%s: got %v %v %v %v %v", tt.name, x0, y0, x1, y1, ok)
		}
	}
}

func TestStepRange(t *testing.T) {
	if r := efis.StepRange(efis.MapRanges, 20, 1); r != 40 {
		t.Errorf("20 +1 = %v", r)
	}
	if r := efis.StepRange(efis.MapRanges, 20, -10); r != 1 {
		t.Errorf("20 -10 = %v", r)
	}
	if r := efis.StepRange(efis.MapRanges, 300, 3); r != 300 {
		t.Errorf("300 +3 = %v", r)
	}
}

// TestTouchBar checks the knob function bar: touching a page shows it,
// touching a knob function selects it.
func TestTouchBar(t *testing.T) {
	p := New()
	pfd, mfd := barLayout(false)
	for _, k := range mfd {
		if k.name == pageFPL {
			p.Touch(k.r.Min.X+k.r.Dx()/2, k.r.Min.Y+k.r.Dy()/2)
		}
	}
	for _, k := range pfd {
		if k.name == "CRS" {
			p.Touch(k.r.Min.X+k.r.Dx()/2, k.r.Min.Y+k.r.Dy()/2)
		}
	}
	if p.set.mfdPage != pageFPL || p.knob != "CRS" {
		t.Errorf("page %s, knob %s; want FPL, CRS", p.set.mfdPage, p.knob)
	}
	p.Key("MFD", false)
	if p.set.mfdPage != pageChrt {
		t.Errorf("MFD key from FPL: %s, want CHRT", p.set.mfdPage)
	}
	p.Knob("RANGE", 1)
	if p.set.rangeNM != 40 {
		t.Errorf("range %v, want 40", p.set.rangeNM)
	}
}

// TestAltAlert follows the selected altitude alerting through a climb to
// 6000 ft and a later deviation (PG 3-40).
func TestAltAlert(t *testing.T) {
	var a efis.AltAlert
	t0 := time.Unix(1000, 0)
	steps := []struct {
		sec  int
		alt  float64
		want int
	}{
		{0, 4000, efis.AlertNone},
		{10, 5100, efis.Alert1000},
		{14, 5300, efis.Alert1000},
		{16, 5500, efis.AlertNone}, // five seconds are over
		{20, 5850, efis.Alert200},
		{22, 6000, efis.Alert200},
		{40, 6010, efis.AlertNone},
		{60, 6300, efis.AlertDeviate},
		{62, 6250, efis.AlertDeviate},
	}
	for _, s := range steps {
		now := t0.Add(time.Duration(s.sec) * time.Second)
		a.Update(now, s.alt, 6000)
		if got := a.Active(now); got != s.want {
			t.Errorf("t=%ds alt %v: alert %d, want %d", s.sec, s.alt, got, s.want)
		}
	}
	// a new selection resets the alerting: 750 ft below 7000 ft is
	// approaching it
	a.Update(t0.Add(70*time.Second), 6250, 7000)
	if a.Reached || a.State != efis.Alert1000 {
		t.Errorf("after a new selection: reached %v, state %d; want false, approaching", a.Reached, a.State)
	}
}

// TestMenu opens the PFD menu, closes it, and switches the layout.
func TestMenu(t *testing.T) {
	p := New()
	p.Key("MENU", false)
	if p.set.pm.menu != "pfd" {
		t.Fatal("menu not open")
	}
	p.Touch(menuKey.Min.X+5, menuKey.Min.Y+5) // Close
	if p.set.pm.menu != "" {
		t.Error("menu still open")
	}
	p.Touch(fullKey.Min.X+5, fullKey.Min.Y+5)
	if !p.set.full {
		t.Error("Full key did not switch the layout")
	}
	// in the full layout the Full key is gone: the MFD key at the right
	// switches back
	p.Touch(fullKey.Min.X+fullShift+5, fullKey.Min.Y+5)
	if !p.set.full {
		t.Error("touching where the Full key was switched the layout")
	}
	p.Touch(mfdKey.Min.X+5, mfdKey.Min.Y+5)
	if p.set.full {
		t.Error("MFD key in the full layout did not switch back")
	}
}

// TestHomePage: the MFD opens on Home; its keys open pages; Back and Home
// return; the map menu turns overlays on and off.
func TestHomePage(t *testing.T) {
	p := New()
	if p.set.mfdPage != pageHome {
		t.Fatalf("power-up page %s, want HOME", p.set.mfdPage)
	}
	tap := func(r image.Rectangle) { p.Touch(r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2) }
	tile := func(page string) image.Rectangle {
		for _, ti := range homeTiles {
			if ti.page == page {
				return ti.r
			}
		}
		t.Fatalf("no Home key for %s", page)
		return image.Rectangle{}
	}
	tap(tile(pageTrfc))
	if p.set.mfdPage != pageTrfc {
		t.Fatalf("Traffic key: %s", p.set.mfdPage)
	}
	tap(homeKey)
	tap(tile(pageMap))
	if p.set.mfdPage != pageMap {
		t.Fatalf("Map key: %s", p.set.mfdPage)
	}
	tap(mapMenuKey)
	if p.set.mm.menu != pageMap {
		t.Fatal("map menu not open")
	}
	tap(menuKeyNamed(t, mfdMenus[pageMap], "Airspaces"))
	if p.set.mapAirspace {
		t.Error("Airspaces still on")
	}
	tap(backKey) // closes the menu first
	if p.set.mm.menu != "" || p.set.mfdPage != pageMap {
		t.Fatalf("Back with the menu open: menu %q page %s", p.set.mm.menu, p.set.mfdPage)
	}
	tap(backKey)
	if p.set.mfdPage != pageHome {
		t.Errorf("Back from Map: %s, want HOME", p.set.mfdPage)
	}
	// the MFD knob from Home: the first page
	p.Knob("MFD_OUTER", 1)
	if p.set.mfdPage != pageMap {
		t.Errorf("MFD knob from Home: %s", p.set.mfdPage)
	}
	// in the full layout the right knob works the PFD
	p.Key("FULL", false)
	p.Knob("MFD_OUTER", 1)
	if p.knob != "ALT" || p.set.mfdPage != pageMap {
		t.Errorf("full layout, right knob: function %s page %s", p.knob, p.set.mfdPage)
	}
	st := cruise()
	st.full = true
	savePNG(t, "gdu1210-full.png", draw(st))
	st.full = false
	st.mfdPage = pageHome
	savePNG(t, "gdu1210-home.png", draw(st))
	st.mfdPage, st.mm = pageMap, menuNav{menu: pageMap}
	savePNG(t, "gdu1210-mapmenu.png", draw(st))
}

// TestWebPage serves the browser page and turns the PFD knob through it.
func TestWebPage(t *testing.T) {
	p := New()
	h := p.Handler()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "GDU 1210") {
		t.Fatalf("page: %d", rec.Code)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("POST", "/knob?name=PFD_OUTER&n=2", nil))
	if rec.Code != 204 || p.knob != "VS" {
		t.Errorf("knob: %d, function %s; want VS", rec.Code, p.knob)
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/screen.png?s=1", nil))
	if rec.Code != 200 {
		t.Errorf("screen: %d", rec.Code)
	}
}

// TestPhase5Screens renders the flight director, bearing pointers,
// minimums and the menu, and the full layout.
func TestPhase5Screens(t *testing.T) {
	st := cruise()
	st.hsiMap = false
	st.ap.FDActive, st.ap.FDPitch, st.ap.FDBank = true, 4, 15
	st.att.Pitch, st.att.Roll = 1, 15
	st.hdgTrend, st.turnRate = 18, 3 // a standard rate turn: the trend reaches the mark
	st.bearing[0] = bearingView{src: "NAV1", ok: true, brg: 120, ident: "SY", disNM: 8.2, disOK: true}
	st.bearing[1] = bearingView{src: "GPS1", ok: true, brg: 210, ident: "KXMP", disNM: 12.4, disOK: true}
	st.bearing1, st.bearing2, st.brgOn = "NAV1", "GPS1", [2]bool{true, true}
	st.vsOn = [4]bool{true, true, true, true}
	st.minsOn, st.minsFt = true, 5200
	st.selIAS = 140
	st.altAlert = efis.Alert1000
	st.tas, st.terrainLevel = 1, efis.TerrainWarning
	st.stallKt = 115 // in the low-speed band: red readout, approach cue at 150
	savePNG(t, "gdu1210-fd-bearings-mins.png", draw(st))
	st.tas, st.terrainLevel, st.stallKt = 0, efis.TerrainNone, 0
	st.nav.gsOK, st.nav.gsDev = true, -0.4 // 200 ft above the VNAV path
	st.nav.vnavOK, st.nav.vsrFPM, st.nav.vnavTargetFt = true, -800, 3000
	savePNG(t, "gdu1210-vnav.png", draw(st))
	st.nav.gsOK, st.nav.vnavOK = false, false
	st.pm = menuNav{menu: "pfd"}
	savePNG(t, "gdu1210-menu.png", draw(st))
	st = cruise()
	st.full = true
	savePNG(t, "gdu1210-full.png", draw(st))
}

// TestGFCAnnunciations: with fshub's own autopilot (garmin.gfc600) in the
// cockpit, the mode strip and the flight director follow its AFCS_STATE,
// not the simulator's autopilot.
func TestGFCAnnunciations(t *testing.T) {
	st := cruise()
	st.hsiMap = false
	st.ap = labels.APStateRec{} // the simulator's autopilot is off
	st.afcsOK = true
	st.afcs = labels.AFCSStateRec{AP: true, YD: true, FD: true, LatActive: "GPS", VertActive: "ALT", VertArm1: "ALTS",
		SelAltFt: 6000, FDPitch: 4, FDBank: 15}
	st.att.Pitch, st.att.Roll = 1, 15
	img := draw(st)
	savePNG(t, "gdu1210-gfc600.png", img)
	strip := image.Rect(104, 0, 390, 26)
	if n := count(img, strip, efis.Green); n == 0 {
		t.Error("no green mode annunciations from AFCS_STATE")
	}
	if n := count(img, image.Rect(attCX-120, attCY-120, attCX+120, attCY+60), efis.Magenta); n == 0 {
		t.Error("no flight director from AFCS_STATE")
	}
	st.afcs = labels.AFCSStateRec{}
	img = draw(st)
	if n := count(img, strip, efis.Green); n != 0 {
		t.Errorf("%d green pixels in the mode strip with the GFC off", n)
	}
}

// count counts the pixels of colour col in r.
func count(img image.Image, r image.Rectangle, col color.RGBA) int {
	n := 0
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if cr, cg, cb, _ := img.At(x, y).RGBA(); uint8(cr>>8) == col.R && uint8(cg>>8) == col.G && uint8(cb>>8) == col.B {
				n++
			}
		}
	}
	return n
}

// TestFailFromInstructor flags ATTITUDE failed at AHRS#1, as the
// instructor station does: the display loses its attitude and heading and
// keeps its air data, which comes from the ADC.
func TestFailFromInstructor(t *testing.T) {
	r := newRig(t)
	p := New()
	r.ins[1].AddPanel("gdu", p)
	waitFor(t, "the display sees the simulator", 5*time.Second, func() bool { return p.snapshot().attOK })
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if _, err := p.port.Command(ctx, bus.ToRole(sensor.RoleAHRS), labels.CmdFail, labels.FailCmd{Label: uint16(labels.Attitude), Status: uint8(bus.FailureWarning)}.Append(nil)); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "attitude flagged failed", 5*time.Second, func() bool { return !p.snapshot().attOK })
	if !p.snapshot().airOK {
		t.Error("air data failed too")
	}
	savePNG(t, "gdu1210-ahrs-fail.png", p.Draw())
}

// TestTwoDisplays runs two GDUs on different instances with the demo
// aircraft: a heading bug set on one shows on the other, through the
// simulator, as two TXi displays stay in step.
func TestTwoDisplays(t *testing.T) { synctest.Test(t, testTwoDisplays) }

func testTwoDisplays(t *testing.T) {
	net := bus.NewMemNet()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	var ins []*bus.Instance
	for i := 0; i < 3; i++ {
		cfg := bus.Config{InstanceID: uint64(i + 1), Transport: net.Endpoint(fmt.Sprint(i)), Timing: bus.FastTiming(), Logger: quiet}
		if i == 0 {
			cfg.Sim = sim.Hooks{NoReal: true, Extensions: []sim.Extension{sim.Avsys{}, sim.Actuators{}}, DemoOn: func() bool { return true },
				NewDemo: func() fs.FlightSimulatorInterface {
					return demo.New(demo.Options{Start: geo.LatLon{Lat: -33.9, Lon: 151}, HeadingMag: 90, IASKt: 120, AltFt: 3500})
				}}
		}
		in, err := bus.New(cfg)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		go in.Run(ctx)
		ins = append(ins, in)
	}
	a, b := New(), New()
	ins[1].AddPanel("gdu", a)
	ins[2].AddPanel("gdu", b)
	waitFor(t, "both displays have the autopilot's references", 5*time.Second, func() bool { return apKnown(a) && apKnown(b) })
	bug := b.snapshot().ap.HeadingLock
	a.Knob("HDG", 10)
	waitFor(t, "the second display shows the new bug", 5*time.Second, func() bool {
		return b.snapshot().ap.HeadingLock == (bug+10)%360
	})
	// engine data from the demo, in real units
	st := b.snapshot()
	if !st.engOK || math.IsNaN(st.eng[0].MAPInHg) || !st.afrOK {
		t.Errorf("engines %v (%+v), airframe %v", st.engOK, st.eng, st.afrOK)
	}
}

// TestSVT shades the attitude display's ground from a synthetic terrain:
// sea to the east, a ridge rising to the south, and checks the ground is
// no longer the plain brown. It also bounds the time a frame takes.
func TestSVT(t *testing.T) {
	st := cruise()
	st.air.AltIndFt = 3000
	st.terrain = func(p geo.LatLon) (float64, bool) {
		if p.Lon > 151.15 {
			return 0, true // the sea
		}
		return math.Max(0, 2500*math.Exp(-math.Pow((p.Lat+34.0)/0.04, 2))), true
	}
	start := time.Now()
	img := draw(st)
	if d := time.Since(start); d > 2*time.Second {
		t.Errorf("a frame with SVT took %v", d)
	}
	savePNG(t, "gdu1210-svt.png", img)
	if isGround(img.At(360, 280)) && img.At(360, 280) == efis.Ground {
		t.Error("the ground is still the plain colour")
	}
	st.svt = false
	if px := draw(st).At(360, 280); px != efis.Ground {
		t.Errorf("SVT off: %v, want the plain ground", px)
	}
}

func TestProfiles(t *testing.T) {
	tests := []struct{ title, want string }{
		{"Cessna Skyhawk G1000 Asobo", "C172"},
		{"Cirrus SR22T", "SR22"},
		{"Piper PA-28-181 Archer III", "PA-28"},
		{"Diamond DA40NG", "DA40"},
		{"Beechcraft Bonanza G36", "G36"},
		{"Some Unknown Jet", "default"},
	}
	for _, tt := range tests {
		p := profileFor(tt.title)
		if p.Name != tt.want {
			t.Errorf("%q: profile %s, want %s", tt.title, p.Name, tt.want)
		}
		if p.VSO <= 0 || p.VSO >= p.VS1 || p.VS1 >= p.VNO || p.VNO >= p.VNE || len(p.Tanks) == 0 || p.TankGal <= 0 {
			t.Errorf("%s: inconsistent profile %+v", p.Name, p)
		}
		savePNG(t, "gdu1210-profile-"+p.Name+".png", func() image.Image {
			st := cruise()
			st.profile = p
			return draw(st)
		}())
	}
}

// TestEngineUnits checks both kinds of ENGINES item: real units, and the
// gauge positions older senders have.
func TestEngineUnits(t *testing.T) {
	e := efis.EngineFrom(labels.EngineRec{RPM: 2400, Units: true, ManifoldInHg: 24.5, FuelFlowGPH: 11, EGTF: 1400, CHTF: 350, OilPSI: 60, OilF: 190, FuelPSI: 20})
	if e.MAPInHg != 24.5 || e.FFGPH != 11 || e.OilF != 190 || e.FuelPSI != 20 {
		t.Errorf("real units: %+v", e)
	}
	e = efis.EngineFrom(labels.EngineRec{RPM: 2400, OilPressure: 0.5, OilTemperature: 0.5, FuelFlow: 0.5, EGT: 0.9})
	if e.OilPSI != 60 || e.FFGPH != 10 || !math.IsNaN(e.MAPInHg) || !math.IsNaN(e.FuelPSI) {
		t.Errorf("gauge positions: %+v", e)
	}
	if math.Abs(e.OilF-176) > 0.5 { // 80 Â°C
		t.Errorf("oil temperature %.1f Â°F, want 176", e.OilF)
	}
}

func TestTrueAirspeed(t *testing.T) {
	tests := []struct {
		ias, alt, baro, oat float64
		want                float64
	}{
		{100, 0, 1013.25, 15, 100},
		{100, 10000, 1013.25, -4.8, 116.2}, // ISA at 10,000 ft
		{0, 5000, 1013.25, 5, 0},
	}
	for _, tt := range tests {
		got := efis.TrueAirspeed(tt.ias, tt.alt, tt.baro, tt.oat)
		if math.Abs(got-tt.want) > 1 {
			t.Errorf("TAS(%v kt, %v ft, %v Â°C) = %.1f, want %.1f", tt.ias, tt.alt, tt.oat, got, tt.want)
		}
	}
}

func TestVSIScale(t *testing.T) {
	if y := vsiY(0, 2000); y != attCY {
		t.Errorf("0 fpm at %v, want the centre %d", y, attCY)
	}
	prev := math.Inf(1)
	for v := -2500.0; v <= 2500; v += 100 {
		y := vsiY(v, 2000)
		if y > prev {
			t.Fatalf("scale not monotonic at %v fpm", v)
		}
		prev = y
	}
	if vsiY(3000, 2000) != vsiY(2000, 2000) {
		t.Error("the pointer does not park at the end of the scale")
	}
}

func TestTrends(t *testing.T) {
	var tr efis.Trends
	t0 := time.Unix(0, 0)
	// accelerating 1 kt/s and turning 3Â°/s through north
	for i := 0; i <= 40; i++ {
		at := t0.Add(time.Duration(i) * 200 * time.Millisecond)
		s := float64(i) * 0.2
		tr.Update(at, 100+s, efis.NormDeg(350+3*s))
	}
	if math.Abs(tr.IASRate-1) > 0.05 {
		t.Errorf("airspeed rate %.2f kt/s, want 1", tr.IASRate)
	}
	if math.Abs(tr.HdgRate-3) > 0.1 {
		t.Errorf("turn rate %.2f Â°/s, want 3", tr.HdgRate)
	}
}

// rig is a gateway whose sim panel runs a fake simulator and a second
// instance for the display, as in a networked cockpit.
type rig struct {
	fake *simtest.FakeSim
	ins  []*bus.Instance
}

func newRig(t *testing.T) *rig {
	r := &rig{fake: simtest.New()}
	net := bus.NewMemNet()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	for i := 0; i < 2; i++ {
		cfg := bus.Config{InstanceID: uint64(i + 1), Transport: net.Endpoint(fmt.Sprint(i)), Timing: bus.FastTiming(), Logger: quiet}
		if i == 0 {
			cfg.Sim = sim.Hooks{NoReal: true, Extensions: []sim.Extension{sim.Avsys{}, sim.Actuators{}},
				DemoOn: func() bool { return true }, NewDemo: func() fs.FlightSimulatorInterface { return r.fake }}
		}
		in, err := bus.New(cfg)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		go in.Run(ctx)
		r.ins = append(r.ins, in)
	}
	return r
}

// apKnown reports whether p's unit of the autopilot controls has its
// system's state: before that, Controls drops a knob's steps.
func apKnown(p *Panel) bool {
	_, ok := p.ctl().APC()
	return ok
}

func waitFor(t *testing.T, what string, d time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(d)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out: %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestOnTheBus puts the display on a second instance: it reads the
// simulator's state through the gateway and its knobs reach the
// simulator.
func TestOnTheBus(t *testing.T) { synctest.Test(t, testOnTheBus) }

func testOnTheBus(t *testing.T) {
	r := newRig(t)
	r.fake.Update(func(f *simtest.FakeSim) {
		f.CI.RollDegrees, f.CI.VSI = 0, 500
		f.CI.PitchDegrees, f.CI.HeadingIndicator, f.CI.BaroSettingMB = 2, 166, 1009
		f.AP = fs.Autopilot{Master: true, HeadingHold: true, HeadingLock: 170, AltitudeTarget: 6000}
	})
	p := New()
	r.ins[1].AddPanel("gdu", p)
	waitFor(t, "the display sees the simulator", 5*time.Second, func() bool {
		st := p.snapshot()
		return st.attOK && st.airOK && st.apOK && apKnown(p)
	})
	st := p.snapshot()
	if st.att.HeadingMag != 166 || st.air.AltIndFt != 3500 || st.ap.AltitudeTarget != 6000 {
		t.Errorf("snapshot: heading %v, altitude %v, selected %v", st.att.HeadingMag, st.air.AltIndFt, st.ap.AltitudeTarget)
	}
	savePNG(t, "gdu1210-bus.png", p.Draw())

	p.Knob("HDG", 3)
	p.Knob("ALT", -2)
	p.Key("PFD_FUNC", false) // ALT -> VS
	p.Knob("PFD", 1)
	p.Touch(cdiKey.Min.X+10, cdiKey.Min.Y+10) // no navigator: nothing to select
	// the knobs step the autopilot system's references, from the
	// simulator's (heading 170, altitude 6000, VS 0); its actuator sets
	// them
	want := "set HEADING_BUG 0 173; set AP_ALTITUDE 0 5800; set AP_VERTICAL_SPEED 0 100"
	deadline0 := time.Now().Add(5 * time.Second)
	for writes(r.fake.SetsCopy()) != want && time.Now().Before(deadline0) {
		time.Sleep(20 * time.Millisecond)
	}
	if got := writes(r.fake.SetsCopy()); got != want {
		t.Fatalf("knobs: simulator got %q, want %q", got, want)
	}

	// pushes of the PFD knob: ALT to the present altitude (3500 ft, set
	// directly), IAS to the present airspeed, STD BARO
	p.Knob("ALT", 0)
	p.Key("PFD_PUSH", false)
	p.Knob("IAS", 0)
	p.Key("PFD_PUSH", false)
	p.Key("BARO_STD", false)
	// the altimeter setting is no system's: its SIM_SET goes straight to
	// the sim panel, ahead of the actuator's next round
	want = "set HEADING_BUG 0 173; set AP_ALTITUDE 0 5800; set AP_VERTICAL_SPEED 0 100; set BARO_SETTING_MB 0 1013.25; set AP_ALTITUDE 0 3500; set AP_AIRSPEED 0 100"
	deadline := time.Now().Add(5 * time.Second)
	for writes(r.fake.SetsCopy()) != want && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if got := writes(r.fake.SetsCopy()); got != want {
		t.Errorf("simulator got %q, want %q", got, want)
	}
}

// writes sums the fake simulator's steps per variable and lists its sets
// in order: "VAR n; ...; set VAR i v; ...".
func writes(log []string) string {
	steps := map[string]float64{}
	var sets []string
	for _, w := range log {
		f := strings.Fields(w)
		if len(f) == 4 && f[0] == "inc" {
			v, _ := strconv.ParseFloat(f[3], 64)
			steps[f[1]] += v
			continue
		}
		sets = append(sets, w)
	}
	var out []string
	for name, n := range steps {
		out = append(out, name+" "+strconv.FormatFloat(n, 'f', -1, 64))
	}
	sort.Strings(out)
	return strings.Join(append(out, sets...), "; ")
}
