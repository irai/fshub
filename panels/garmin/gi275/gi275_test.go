package gi275

import (
	"context"
	"fmt"
	"github.com/irai/fshub/gns/geo"
	"image"
	"image/color"
	"image/png"
	"io"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/garmin/efis"
	"github.com/irai/fshub/panels/sim"
	"github.com/irai/fshub/panels/sim/simtest"
)

// cruise is a state in level cruise with every source valid, on a VOR.
func cruise() state {
	return state{
		now:      time.Unix(0, 0),
		in:       defaultInstall,
		settings: defaultSettings,
		att:      labels.AttitudeRec{HeadingMag: 166},
		attOK:    true,
		air:      labels.AirDataRec{IAS: 132, AltIndFt: 5300, BaroMB: 1009, OATC: 5},
		airOK:    true,
		gps:      labels.GPSPositionRec{Lat: -33.9, Lon: 151, AltFt: 5420, GSKt: 140, TrackTrue: 180, Fix: true},
		gpsOK:    true,
		sim:      labels.SimInfoRec{MagVar: 12},
		simOK:    true,
		nav:      efis.VLOC{Crs: 160, Dev: 0.4, Valid: true, ToFrom: labels.ToFromTo, Ident: "SY"},
		navOK:    true,
		tasKt:    140,
		baroMB:   1009,
		profile:  efis.DefaultProfile,
	}
}

func draw(st state) *image.RGBA {
	c := gfx.New(W, H)
	render(c, st)
	return c.Img
}

func savePNG(t *testing.T, name string, img image.Image) {
	dir := os.Getenv("GI_SCREENSHOTS")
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

func isSky(c color.Color) bool {
	r, g, b, _ := c.RGBA()
	return b > 2*r && b > g
}

func isGround(c color.Color) bool {
	r, g, b, _ := c.RGBA()
	return r > b && g > b && r > 0x5000
}

// near reports whether a pixel within d of p satisfies f.
func near(img *image.RGBA, p image.Point, d int, f func(color.RGBA) bool) bool {
	for dx := -d; dx <= d; dx++ {
		for dy := -d; dy <= d; dy++ {
			if f(img.RGBAAt(p.X+dx, p.Y+dy)) {
				return true
			}
		}
	}
	return false
}

func isRed(c color.RGBA) bool     { return c.R > 0xc0 && c.G < 0x40 && c.B < 0x40 }
func isYellow(c color.RGBA) bool  { return c.R > 0xc0 && c.G > 0xc0 && c.B < 0x40 }
func isMagenta(c color.RGBA) bool { return c.R > 0xc0 && c.G < 0x60 && c.B > 0xc0 }
func isGreen(c color.RGBA) bool   { return c.G > 0xc0 && c.R < 0x60 && c.B < 0x60 }
func isCyan(c color.RGBA) bool    { return c.G > 0xc0 && c.B > 0xc0 && c.R < 0x60 }

// The horizon: level, nose up and banked right. In a right bank the
// horizon's right side rises (PG 2-9).
func TestAttitude(t *testing.T) {
	cy := layoutFor(defaultInstall).cy
	tests := []struct {
		name        string
		pitch, roll float32
		pt          image.Point
		sky, ground bool
	}{
		{"level sky", 0, 0, image.Pt(cx+60, cy-60), true, false},
		{"level ground", 0, 0, image.Pt(cx+60, cy+40), false, true},
		{"nose up 5: the horizon drops", 5, 0, image.Pt(cx+60, cy+30), true, false},
		{"right bank: ground rises on the right", 0, 30, image.Pt(cx+90, cy-30), false, true},
		{"right bank: sky stays up on the left", 0, 30, image.Pt(cx-90, cy-30), true, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			st := cruise()
			st.att.Pitch, st.att.Roll = tt.pitch, tt.roll
			px := draw(st).At(tt.pt.X, tt.pt.Y)
			if tt.sky && !isSky(px) {
				t.Errorf("%v: want sky, got %v", tt.pt, px)
			}
			if tt.ground && !isGround(px) {
				t.Errorf("%v: want ground, got %v", tt.pt, px)
			}
		})
	}
}

// The screen is round: black outside the circle, at any scale.
func TestRoundScreen(t *testing.T) {
	for _, s := range []int{1, 2} {
		c := gfx.NewScaled(W, H, s)
		render(c, cruise())
		for _, p := range []image.Point{{2, 2}, {W*s - 3, 2}, {2, H*s - 3}, {W*s - 3, H*s - 3}, {int(float64(W*s) * 0.12), int(float64(H*s) * 0.12)}} {
			if got := c.Img.RGBAAt(p.X, p.Y); got != (color.RGBA{0, 0, 0, 0xff}) {
				t.Errorf("scale %d: %v is %v, want black", s, p, got)
			}
		}
		if got := c.Img.At(W*s/2+60*s, H*s/2-80*s); !isSky(got) {
			t.Errorf("scale %d: the middle is not drawn: %v", s, got)
		}
	}
}

// The VSI range sets the tapes' ranges (PG 2-14).
func TestTapeRanges(t *testing.T) {
	for _, tc := range []struct{ vsi, kt, ft float64 }{{2000, 60, 500}, {3000, 70, 600}, {4000, 80, 700}} {
		if kt, ft := tapeRanges(tc.vsi); kt != tc.kt || ft != tc.ft {
			t.Errorf("±%v fpm: %v kt, %v ft, want %v, %v", tc.vsi, kt, ft, tc.kt, tc.ft)
		}
	}
}

// Failures: a red X over the attitude, the GSL altitude when the ADC
// fails, and the GPS track in magenta without the magnetometer (PG 1-4,
// 2-14, 2-19).
func TestFailures(t *testing.T) {
	l := layoutFor(defaultInstall)

	st := cruise()
	st.attOK = false
	img := draw(st)
	savePNG(t, "gi275-ahrs-fail.png", img)
	if !near(img, image.Pt(150+45, l.cy-100+50), 3, isRed) {
		t.Error("no red X over the attitude")
	}
	if !near(img, l.hdgBox.Min.Add(image.Pt(36, 14)), 20, isMagenta) {
		t.Error("no magenta GPS track in the heading box")
	}

	st = cruise()
	st.airOK = false
	img = draw(st)
	savePNG(t, "gi275-adc-fail-gsl.png", img)
	if !near(img, image.Pt(l.spd.Min.X+l.spd.Dx()/4, l.spd.Min.Y+l.spd.Dy()/4), 3, isRed) {
		t.Error("no red X over the airspeed")
	}
	if g := l.gsl; !near(img, g.Min.Add(image.Pt(g.Dx()/2, 10)), 8, isYellow) {
		t.Error("no GSL label at the top of the altimeter")
	}
	if near(img, l.baro.Min.Add(image.Pt(l.baro.Dx()/2, 12)), 10, isCyan) {
		t.Error("the baro setting is not disabled on GSL")
	}

	st.in.gsl = false
	img = draw(st)
	if !near(img, image.Pt(l.alt.Min.X+l.alt.Dx()/4, l.alt.Min.Y+l.alt.Dy()/4), 4, isRed) {
		t.Error("no red X over the altimeter without GSL")
	}
}

// At an extreme attitude the baro setting and the other fields declutter
// and the knob and touches do nothing (PG 2-20).
func TestUnusualAttitude(t *testing.T) {
	l := layoutFor(defaultInstall)
	st := cruise()
	if st.unusual() {
		t.Fatal("cruise is unusual")
	}
	if img := draw(st); !near(img, l.baro.Min.Add(image.Pt(l.baro.Dx()/2, 12)), 12, isCyan) {
		t.Error("no baro setting in cruise")
	}
	for _, a := range [][2]float32{{35, 0}, {-25, 0}, {0, 45}, {0, -40}} {
		st := cruise()
		st.att.Pitch, st.att.Roll = a[0], a[1]
		if !st.unusual() {
			t.Errorf("pitch %v roll %v: not unusual", a[0], a[1])
		}
		img := draw(st)
		if near(img, l.baro.Min.Add(image.Pt(l.baro.Dx()/2, 12)), 12, isCyan) {
			t.Errorf("pitch %v roll %v: the baro setting is shown", a[0], a[1])
		}
	}
	st.att.Pitch = 55
	img := draw(st)
	savePNG(t, "gi275-extreme-pitch.png", img)
	// the 60° chevron's tip, pointing down at the horizon, is just above
	// the aircraft symbol
	a := l.adi
	x, y := a.Point(55, 0, 0, 56)
	if !near(img, image.Pt(int(x), int(y)), 6, isRed) {
		t.Error("no extreme pitch chevron")
	}
}

// The CDI is green on a VOR, and a localizer shows ILS with its VDI, or
// NO GS without a glideslope (PG 2-16, 2-17).
func TestNav(t *testing.T) {
	l := layoutFor(defaultInstall)
	st := cruise()
	img := draw(st)
	bar := image.Pt(cx+26, l.cdiY) // 0.4 of full scale, 64 px
	if !near(img, bar, 2, isGreen) {
		t.Error("no green deviation bar right of centre")
	}

	st.nav = efis.VLOC{Crs: 160, Dev: -0.5, Valid: true, LOC: true, GSOK: true, GSDev: 0.5}
	img = draw(st)
	savePNG(t, "gi275-ils.png", img)
	if !near(img, image.Pt(l.vdiX, l.cy-28), 3, isGreen) {
		t.Error("no green glideslope diamond")
	}

	st.nav.GSOK = false
	img = draw(st)
	if !near(img, image.Pt(l.vdiX, l.cy), 8, isYellow) {
		t.Error("no NO GS")
	}

	// NAV > CDI Source GPS1: the navigator's deviation and glidepath in
	// magenta, with no NO GS
	st.cdi = efis.Nav{OK: true, Name: "GPS1", Valid: true, Crs: 175, Dev: -0.4, ToFrom: labels.ToFromTo,
		GSOK: true, GSDev: -0.5}
	img = draw(st)
	savePNG(t, "gi275-adi-gps1.png", img)
	if !near(img, image.Pt(cx-26, l.cdiY), 2, isMagenta) {
		t.Error("GPS1: no magenta deviation bar left of centre")
	}
	if !near(img, image.Pt(l.vdiX, l.cy+28), 3, isMagenta) {
		t.Error("GPS1: no magenta glidepath diamond")
	}
	if near(img, image.Pt(l.vdiX, l.cy), 8, isYellow) {
		t.Error("GPS1: NO GS shown")
	}
	st.cdi = efis.Nav{OK: true, Name: "GPS1"} // no navigator: the bar is removed
	img = draw(st)
	if near(img, image.Pt(cx-26, l.cdiY), 4, isMagenta) || near(img, image.Pt(l.vdiX, l.cy), 8, isYellow) {
		t.Error("GPS1 without a navigator: deviation or NO GS shown")
	}
	st.cdi = efis.Nav{}

	st.crsDevs = false
	img = draw(st)
	if near(img, image.Pt(cx-32, l.cdiY), 6, isGreen) || near(img, image.Pt(l.vdiX, l.cy), 8, isYellow) {
		t.Error("course deviations shown with CRS DEVS off")
	}
}

// The flight director's command bars: magenta, a chevron the aircraft
// symbol fits inside when the aircraft is on the command, neither over
// the other; above the symbol for a pitch-up command,
// absent with the flight director off. fshub's own autopilot's flight
// director replaces the simulator's.
func TestFlightDirector(t *testing.T) {
	l := layoutFor(defaultInstall)
	wing := func(dy int) image.Point { return image.Pt(cx+50, l.cy+12+dy) } // on a bar, just above the symbol's wing
	st := cruise()
	if near(draw(st), wing(0), 6, isMagenta) {
		t.Error("command bars with the flight director off")
	}
	st.apOK, st.ap.FDActive = true, true
	st.ap.FDPitch, st.ap.FDBank = st.att.Pitch, st.att.Roll
	if !near(draw(st), wing(0), 3, isMagenta) {
		t.Error("no command bars around the symbol")
	}
	// the symbol's wing is whole under the bar
	if got := draw(st).RGBAAt(cx+50, l.cy+21); !isYellow(got) {
		t.Errorf("the command bar covers the aircraft symbol: %v", got)
	}
	st.ap.FDPitch = st.att.Pitch + 5
	img := draw(st)
	savePNG(t, "gi275-fd.png", img)
	up := -int(5 * l.adi.PxPerDeg)
	if !near(img, wing(up), 3, isMagenta) || near(img, wing(0), 3, isMagenta) {
		t.Error("the command bars are not 5° above the symbol")
	}
	// the GFC 600's flight director, off, hides the simulator's
	st.afcsOK = true
	if near(draw(st), wing(up), 6, isMagenta) {
		t.Error("the simulator's bars shown with the GFC's flight director off")
	}
	st.afcs.FD, st.afcs.FDPitch = true, st.att.Pitch
	if !near(draw(st), wing(0), 3, isMagenta) {
		t.Error("no bars from the GFC's flight director")
	}
}

// The autopilot's mode bar: absent with everything off; the simulator's
// autopilot in heading and altitude hold shows HDG, AP and ALT in green;
// fshub's own autopilot's modes replace the simulator's.
func TestAPBar(t *testing.T) {
	l := layoutFor(defaultInstall)
	y := l.apBar.Min.Y + l.apBar.Dy()/2
	at := func(x int) image.Point { return image.Pt(x, y) }
	st := cruise()
	st.apOK = true
	if m := st.apModes(); m.shown() {
		t.Errorf("modes with the autopilot off: %+v", m)
	}
	if got := draw(st).RGBAAt(cx, y); !isGround(got) {
		t.Errorf("a bar with the autopilot off: %v", got)
	}
	st.ap.Master, st.ap.HeadingHold, st.ap.AltitudeHold, st.ap.NavArm = true, true, true, true
	if m := st.apModes(); m.lat != "HDG" || m.latArm != "NAV" || m.vert != "ALT" || !m.ap {
		t.Errorf("simulator autopilot: %+v", m)
	}
	img := draw(st)
	for _, x := range []int{cx - 70, cx, cx + 70} { // HDG, AP, ALT
		if !near(img, at(x), 14, isGreen) {
			t.Errorf("no green annunciation near x=%d", x)
		}
	}
	// the GFC 600: flight director only, in ROL and PIT with ALTS armed
	st.afcsOK = true
	st.afcs = labels.AFCSStateRec{FD: true, YD: true, LatActive: "ROL", VertActive: "VS", VSRefFPM: 500, VertArm1: "ALTS"}
	m := st.apModes()
	if m.lat != "ROL" || m.vert != "VS 500" || m.vertArm != "ALTS" || m.ap || !m.fd || !m.yd {
		t.Errorf("GFC 600: %+v", m)
	}
	img = draw(st)
	savePNG(t, "gi275-ap-bar.png", img)
	if !near(img, at(cx-16), 8, isWhite) {
		t.Error("FD alone is not white")
	}
}

// The CDI source is the unit's, not a page's: the ADI's CDI, its NAV
// Options, and the HSI and CDI pages' CDI button all show the one source,
// whichever page set it.
func TestOneCDISource(t *testing.T) {
	for _, tt := range []struct {
		name string
		cdi  efis.Nav
		want string
		col  color.Color
	}{
		{"VOR set on the CDI page", efis.Nav{OK: true, VLOC: true, Name: "VOR1"}, "VOR1", green},
		{"GPS set on the HSI page", efis.Nav{OK: true, Name: "GPS1", Valid: true}, "GPS1", magenta},
	} {
		st := cruise()
		st.cdi = tt.cdi
		name, col, _, _, _, _, _ := st.adiCourse()
		if name != tt.want || col != tt.col {
			t.Errorf("%s: the ADI's CDI shows %q %v", tt.name, name, col)
		}
		if v := pages["nav"][1].value(st); v != tt.want {
			t.Errorf("%s: ADI NAV Options show %q", tt.name, v)
		}
		if v, _ := cdiValue(st); v != tt.want {
			t.Errorf("%s: the CDI button shows %q", tt.name, v)
		}
	}
	// no source selected yet: the ADI shows the NAV receiver
	st := cruise()
	if name, col, _, _, _, _, _ := st.adiCourse(); name != "VOR1" || col != green {
		t.Errorf("no source: the ADI's CDI shows %q", name)
	}
}

// Installation options from the panel's options.
func TestInstallOptions(t *testing.T) {
	in := installFrom(map[string]string{})
	if !reflect.DeepEqual(in, defaultInstall) {
		t.Errorf("no options: %+v, want the default", in)
	}
	in = installFrom(map[string]string{"config": "3-1", "pointer": "sky", "symbol": "white", "vsi": "4000", "alive": "40",
		"ticks": "off", "gsl": "off", "baro": "std", "extreme": "50", "rollarc": "off", "trend": "10"})
	want := install{heading: false, skyPointer: true, rollArc: false, symbolCol: "white", vsiRange: 4000, alive: 40,
		minorTicks: false, gsl: false, stdPrev: false, upPitch: 50, downPitch: 30, fov: 20, unit: unitStandby, pages: allPages,
		start: pageHSI, trendSecs: 10}
	if !reflect.DeepEqual(in, want) {
		t.Errorf("options: %+v, want %+v", in, want)
	}
	// the configurations, and pages picked from them
	// the start page: the MFD's HSI, else the first page
	for _, tt := range []struct {
		opts  map[string]string
		unit  string
		pages []string
		start string
	}{
		{map[string]string{"unit": "primary"}, unitPrimaryADI, []string{pageADI}, pageADI},
		{map[string]string{"unit": "secondary"}, unitStandby, allPages, pageHSI},
		{map[string]string{"unit": "primary-hsi"}, unitPrimaryHSI, []string{pageHSI, pageHSIMap}, pageHSI},
		{map[string]string{"unit": "standby-hsi"}, unitStandbyHSI, []string{pageHSI, pageHSIMap, pageADI}, pageHSI},
		{map[string]string{"pages": "map, adi,Fuel,weather"}, unitStandby, []string{pageMap, pageADI, pageFuel}, pageMap},
		{map[string]string{"unit": "primary-hsi", "pages": "map"}, unitPrimaryHSI, []string{pageHSI, pageHSIMap}, pageHSI},
	} {
		in := installFrom(tt.opts)
		if in.unit != tt.unit || !reflect.DeepEqual(in.pages, tt.pages) || in.startPage() != tt.start {
			t.Errorf("%v: unit %q pages %v start %q, want %q %v %q", tt.opts, in.unit, in.pages, in.startPage(), tt.unit, tt.pages, tt.start)
		}
	}
	in = installFrom(map[string]string{"vsi": "2500", "alive": "25"})
	if in.vsiRange != 2000 || in.alive != 20 {
		t.Errorf("bad values taken: %+v", in)
	}
}

// The menu opens with a held push, a touch or not at all at an extreme
// attitude; the Large knob moves the selection, a push or a touch picks an
// item, Back goes up (PG 1-2).
func TestMenu(t *testing.T) {
	p := newOnADI()
	p.Key("PUSH", true)
	if p.menu.page != "main" {
		t.Fatalf("held push: page %q", p.menu.page)
	}
	p.Key("PUSH", false) // Page Options: the ADI's
	if p.menu.page != optPage(pageADI) {
		t.Fatalf("Page Options: page %q", p.menu.page)
	}
	p.Knob("LARGE", 1) // NAV Options
	p.Key("PUSH", false)
	if p.menu.page != "nav" {
		t.Fatalf("NAV: page %q", p.menu.page)
	}
	p.Knob("SMALL", 2) // CRS is grey without a NAV receiver: SMALL moves the selection
	if p.menu.sel != 2 {
		t.Errorf("selection %d, want CRS DEVS (2)", p.menu.sel)
	}
	p.Key("PUSH", false)
	if p.set.crsDevs {
		t.Error("CRS DEVS still on")
	}
	p.Knob("LARGE", 2) // Mode, scrolled into view
	p.Touch(cx, rowRect(4-p.snapshot().firstRow()).Min.Y+10)
	if !p.set.backCrs {
		t.Error("touching Mode did not select BC")
	}
	p.Touch(backKey.Min.X+5, backKey.Min.Y+5)
	if p.menu.page != optPage(pageADI) {
		t.Errorf("Back: page %q", p.menu.page)
	}
	p.Touch(cx, rowRect(0).Min.Y+10) // Misc. Field
	if p.menu.page != "misc" || p.menu.sel != 0 {
		t.Fatalf("Misc. Field: page %q, selection %d", p.menu.page, p.menu.sel)
	}
	p.Touch(cx, rowRect(1).Min.Y+10) // GS, and back to the options
	if p.set.misc != "GS" || p.menu.page != optPage(pageADI) {
		t.Errorf("misc %q on page %q, want GS on the ADI options", p.set.misc, p.menu.page)
	}
	p.Key("BACK", false)
	p.Touch(cx, rowRect(1).Min.Y+10) // Backlight
	p.Touch(menuX1-5, rowRect(0).Min.Y+10)
	p.Knob("SMALL", -3)
	if p.set.backlight != -2 {
		t.Errorf("backlight %d, want -2", p.set.backlight)
	}
	p.Key("BACK", false)
	p.Key("PUSH", true)
	if p.menu.page != "" {
		t.Errorf("held push did not close the menu: %q", p.menu.page)
	}
	p.Touch(cx, cx)
	if p.menu.page != "" {
		t.Errorf("a touch on the attitude opened the menu: %q", p.menu.page)
	}
	// a touch and hold of Back closes the menu (PG p. 9)
	p.Key("PUSH", true)
	p.Key("PUSH", false)
	p.TouchHold(backKey.Min.X+5, backKey.Min.Y+5)
	if p.menu.page != "" {
		t.Errorf("held Back: page %q", p.menu.page)
	}
}

// A primary ADI has the half-screen menu: tiles scrolled side to side
// under the instruments, the generic Options button, and a touch off the
// menu closes it (PG p. 9, 10, 39).
func TestHalfMenu(t *testing.T) {
	p := NewWith(installFrom(map[string]string{"unit": "primary"}))
	p.Key("PUSH", true)
	st := p.snapshot()
	if !st.halfMenu() {
		t.Fatal("a primary ADI has the full-screen menu")
	}
	if got := pages["main"][0].labelNow(st); got != "Options" {
		t.Errorf("first item %q, want Options", got)
	}
	if got := pages["main"][0].labelNow(p.snapshot()); New().snapshot().halfMenu() || got != "Options" {
		t.Errorf("standby unit with the half-screen menu")
	}
	if got := pages["main"][0].labelNow(New().snapshot()); got != "HSI Options" {
		t.Errorf("standby's first item %q, want HSI Options", got)
	}
	r := tileRect(1)
	p.Touch(r.Min.X+r.Dx()/2, r.Min.Y+10) // Backlight
	if p.menu.page != "backlight" {
		t.Fatalf("tile touch: page %q", p.menu.page)
	}
	p.Touch(halfBack.Min.X+5, halfBack.Min.Y+5)
	p.Drag(cx, 300, -60, 0) // swipe left: the next tile
	if p.menu.sel != 2 {
		t.Errorf("swipe left: selection %d, want 2", p.menu.sel)
	}
	savePNG(t, "gi275-half-menu.png", draw(p.snapshot()))
	p.Touch(cx, 100) // the attitude, above the menu
	if p.menu.page != "" {
		t.Errorf("a touch off the menu left it open: %q", p.menu.page)
	}
}

// A touch on an ADI field gives it the Small knob, and it stays
// highlighted; a touch and hold syncs it. Other touches on the page do
// nothing (PG p. 43, 44, 46).
func TestTouchFields(t *testing.T) { synctest.Test(t, testTouchFields) }

// newLevel is a display on its ADI page on the bus, reading a fake
// simulator in level flight.
func newLevel(t *testing.T) *Panel {
	r := newRig(t)
	p := newOnADI()
	r.ins[1].AddPanel("gi", p)
	waitFor(t, "the display sees the simulator", 5*time.Second, func() bool {
		st := p.snapshot()
		return st.attOK && st.airOK
	})
	return p
}

func testTouchFields(t *testing.T) {
	l := layoutFor(defaultInstall)
	mid := func(r image.Rectangle) (int, int) { return r.Min.X + r.Dx()/2, r.Min.Y + r.Dy()/2 }
	p := newLevel(t)
	if p.snapshot().knobFn() != knobBaro {
		t.Fatal("the ADI's knob is not on BARO")
	}
	for _, tt := range []struct {
		name string
		r    image.Rectangle
	}{{"misc", l.misc}, {"msg", l.msg}, {"overlay", l.overlay}, {"attitude", image.Rect(cx, l.cy-60, cx+1, l.cy-59)}} {
		p.Touch(mid(tt.r))
		if st := p.snapshot(); st.menu.page != "" || st.knob != "" {
			t.Errorf("%s: menu %q, knob %q; want nothing", tt.name, st.menu.page, st.knob)
		}
	}
	waitFor(t, "the autopilot's state", 5*time.Second, func() bool { return p.snapshot().apOK && apKnown(p) })
	// a touch on a field opens its keypad and gives it the Small knob,
	// which it keeps after the keypad closes
	touchField := func(r image.Rectangle, title, want string) {
		t.Helper()
		p.Touch(mid(r))
		st := p.snapshot()
		it, _, ok := st.entryNow()
		if !ok || it.label != title || st.knobFn() != want {
			t.Fatalf("%s touch: keypad %v %q, knob %q", title, ok, it.label, st.knobFn())
		}
		p.Key("BACK", false)
		if st := p.snapshot(); st.menu.page != "" || st.knobFn() != want {
			t.Fatalf("%s Back: menu %q, knob %q", title, st.menu.page, st.knobFn())
		}
	}
	touchField(l.selAlt, "ALT", knobAlt)
	time.Sleep(time.Minute) // the selection stays
	if p.snapshot().knobFn() != knobAlt {
		t.Error("the Selected Altitude lost the knob")
	}
	touchField(l.hdgField, "HDG", knobHdg)
	// the airspeed reference: the knob steps it 1 kt a detent, a touch and
	// hold syncs it to the airspeed
	touchField(l.spdRef, "IAS", knobIAS)
	st := p.snapshot()
	base := st.selIAS
	if base <= 0 {
		base = math.Round(float64(st.air.IAS))
	}
	p.Knob("SMALL", 3)
	if got := p.snapshot().selIAS; got != base+3 {
		t.Errorf("airspeed reference turned to %v, want %v", got, base+3)
	}
	p.TouchHold(mid(l.spdRef))
	if got, want := p.snapshot().selIAS, math.Round(float64(p.snapshot().air.IAS)); got != want {
		t.Errorf("airspeed reference synced to %v, want %v", got, want)
	}
	// a touch and hold of BARO toggles STD BARO
	bx, by := mid(l.baro)
	p.Touch(bx, by) // opens the keypad; the hold closes it and syncs
	p.TouchHold(bx, by)
	if !p.set.std || p.pendingOr("BARO", 0) != 1013.25 || p.menu.page != "" {
		t.Errorf("BARO held: std %v, setting %v, menu %q", p.set.std, p.pendingOr("BARO", 0), p.menu.page)
	}
	p.Knob("SMALL", 1)
	if p.set.std {
		t.Error("turning the setting left STD BARO on")
	}

	// the BARO keypad in inches: 3 0 1 2 is 30.12 in; the knobs work it
	// too; out of range stays open
	p.Touch(bx, by)
	if k := p.menu.kp; k.point != 2 || len(k.digits()) != 4 {
		t.Fatalf("BARO keypad %+v", k)
	}
	savePNG(t, "gi275-keypad-baro.png", draw(p.snapshot()))
	kpTouchKeys(p, "3", "0", "1", "2")
	p.Key("PUSH", false)
	if got := p.pendingOr("BARO", 0); math.Abs(got-30.12/0.0295300) > 0.01 || p.menu.page != "" {
		t.Errorf("BARO 30.12: %v hPa, menu %q", got, p.menu.page)
	}
	p.Touch(bx, by)
	kpTouchKeys(p, "4", "0", "0", "0")
	p.Key("PUSH", false)
	if !p.menu.kp.bad {
		t.Error("BARO 40.00 taken")
	}
	p.Key("BACK", false)

	// ALT by the knobs: the cursor to the thousands, up two
	p.Touch(mid(l.selAlt))
	before := p.menu.kp.digits()
	p.Knob("LARGE", 1)
	p.Knob("SMALL", 2)
	d := (int(before[1]-'0') + 2) % 10
	if want := before[:1] + strconv.Itoa(d) + before[2:]; p.menu.kp.digits() != want {
		t.Errorf("ALT by the knobs: %q, want %q", p.menu.kp.digits(), want)
	}
	p.Key("PUSH", false)
	if p.menu.page != "" {
		t.Errorf("ALT entered: menu %q", p.menu.page)
	}
}

// Every menu page draws.
func TestMenuScreens(t *testing.T) {
	for page := range titles {
		st := cruise()
		st.menu = menuState{page: page, sel: 1}
		st.msgs = []string{"GPS INOP"}
		img := draw(st)
		savePNG(t, "gi275-menu-"+page+".png", img)
		if !near(img, image.Pt(backKey.Min.X+4, backKey.Min.Y+20), 3, func(c color.RGBA) bool { return c.R > 0x20 }) {
			t.Errorf("%s: no Back button", page)
		}
	}
}

// The Message Alert Indicator flashes until the Messages page is seen,
// and again when the messages change (PG 1-3).
func TestMessageIndicator(t *testing.T) {
	p := New() // no bus: GPS and NAV inoperative
	st := p.snapshot()
	if !st.msgNew || strings.Join(st.msgs, ",") != "GPS INOP,NAV INOP" {
		t.Fatalf("messages %q, new %v", st.msgs, st.msgNew)
	}
	p.setMenu("messages")
	p.snapshot()
	p.setMenu("")
	if st := p.snapshot(); st.msgNew {
		t.Error("still new after viewing")
	}
}

// The screens a pilot sees, saved when GI_SCREENSHOTS names a folder.
func TestScreens(t *testing.T) {
	st := cruise()
	savePNG(t, "gi275-cruise.png", draw(st))

	st.att.Pitch, st.att.Roll, st.att.TurnCoordinator = 6, -22, 2
	st.air.IAS, st.air.VSFPM = 95, 900
	savePNG(t, "gi275-climb-turn.png", draw(st))

	st = cruise()
	st.in = installFrom(map[string]string{"config": "3-1", "pointer": "sky", "symbol": "white"})
	st.standard, st.metres, st.hPa, st.misc = true, true, true, "OAT"
	st.att.Roll = 20
	savePNG(t, "gi275-3-1-metric.png", draw(st))

	st = cruise()
	st.air.IAS = 210
	st.std, st.baroMB = true, 1013
	savePNG(t, "gi275-vne-std.png", draw(st))

	st = cruise()
	st.msgs, st.msgNew = []string{"NAV INOP"}, true
	st.navOK, st.nav = false, efis.VLOC{}
	savePNG(t, "gi275-msg.png", draw(st))
}

// rig is a gateway whose sim panel runs a fake simulator, and a second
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

// sets lists the fake simulator's sets by variable, each variable's in
// the order they came: "set VAR i v; ...". The sim panel paces each
// variable's writes, so the order across variables is not kept.
func sets(log []string) string {
	var out []string
	for _, w := range log {
		if strings.HasPrefix(w, "set ") {
			out = append(out, w)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return strings.Fields(out[i])[1] < strings.Fields(out[j])[1] })
	return strings.Join(out, "; ")
}

// The display on a second instance reads the simulator through the
// gateway, and its knob sets the altimeter and the course.
func TestOnTheBus(t *testing.T) { synctest.Test(t, testOnTheBus) }

func testOnTheBus(t *testing.T) {
	r := newRig(t)
	r.fake.Update(func(f *simtest.FakeSim) {
		f.CI.PitchDegrees, f.CI.HeadingIndicator, f.CI.BaroSettingMB, f.CI.VSI = 2, 166, 1009, 500
	})
	p := newOnADI()
	r.ins[1].AddPanel("gi", p)
	waitFor(t, "the display sees the simulator", 5*time.Second, func() bool {
		st := p.snapshot()
		return st.attOK && st.airOK && st.navOK
	})
	st := p.snapshot()
	if st.att.HeadingMag != 166 || st.baroMB != 1009 {
		t.Errorf("snapshot: heading %v, baro %v", st.att.HeadingMag, st.baroMB)
	}
	savePNG(t, "gi275-bus.png", p.Draw())

	p.Knob("SMALL", 2)   // 1011 hPa
	p.Key("PUSH", false) // STD BARO
	// Page Options > NAV Options > CRS, one degree right of the
	// receiver's course
	p.Key("PUSH", true)
	p.Key("PUSH", false)
	p.Knob("LARGE", 1)
	p.Key("PUSH", false)
	crs := geo.Norm360(float64(int(p.snapshot().nav.Crs + 0.5)))
	p.Knob("SMALL", 1)
	want := "set BARO_SETTING_MB 0 1011; set BARO_SETTING_MB 0 1013.25; set NAV_OBS 1 " + strconv.FormatFloat(geo.Norm360(crs+1), 'f', -1, 64)
	deadline := time.Now().Add(5 * time.Second)
	for sets(r.fake.SetsCopy()) != want && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if got := sets(r.fake.SetsCopy()); got != want {
		t.Fatalf("simulator got %q, want %q", got, want)
	}
	if st := p.snapshot(); !st.std {
		t.Error("STD BARO not shown")
	}
}
