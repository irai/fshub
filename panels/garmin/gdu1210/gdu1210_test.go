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
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/panels/sim"
	"github.com/irai/fshub/panels/sim/simtest"
)

// cruise is a state in level cruise with every source valid.
func cruise() state {
	return state{
		now:     time.Unix(0, 0),
		att:     labels.AttitudeRec{HeadingMag: 166, HeadingTrue: 178},
		attOK:   true,
		air:     labels.AirDataRec{IAS: 132, AltIndFt: 5300, VSFPM: 0, BaroMB: 1009, OATC: 5},
		airOK:   true,
		gps:     labels.GPSPositionRec{Lat: -33.9, Lon: 151, GSKt: 140, TrackTrue: 180, Fix: true},
		gpsOK:   true,
		sim:     labels.SimInfoRec{MagVar: 12, WindDir: 300, WindKt: 10, ZuluSec: 6*3600 + 35*60},
		simOK:   true,
		ap:      labels.APStateRec{Master: true, HeadingHold: true, AltitudeHold: true, HeadingLock: 170, AltitudeLock: 5300, AltitudeTarget: 5300},
		apOK:    true,
		eng:     []engine{{rpm: 2340, mapInHg: math.NaN(), ffGPH: 10, egtF: 1380, chtF: math.NaN(), oilPSI: 60, oilF: 190, fuelPSI: math.NaN()}},
		engOK:   true,
		afr:     labels.AirframeRec{LeftMainGal: 12, RightMainGal: 12, LeftAuxGal: 12, RightAuxGal: 3, BusVolts: 29.2, AltAmps: 11, BatAmps: 1, GLoad: 1},
		afrOK:   true,
		tasKt:   140,
		nav:     navView{ok: true, name: "GPS1", valid: true, crs: 150, dev: 0.3, toFrom: labels.ToFromTo, ident: "KXMP", disNM: 12.4, disOK: true, phase: "ENR"},
		knob:    "HDG",
		profile: defaultProfile,
		hasPlan: true,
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
		if p.name != tt.want {
			t.Errorf("%q: profile %s, want %s", tt.title, p.name, tt.want)
		}
		if p.vso <= 0 || p.vso >= p.vs1 || p.vs1 >= p.vno || p.vno >= p.vne || len(p.tanks) == 0 || p.tankGal <= 0 {
			t.Errorf("%s: inconsistent profile %+v", p.name, p)
		}
		savePNG(t, "gdu1210-profile-"+p.name+".png", func() image.Image {
			st := cruise()
			st.profile = p
			return draw(st)
		}())
	}
}

// TestEngineUnits checks both kinds of ENGINES item: real units, and the
// gauge positions older senders have.
func TestEngineUnits(t *testing.T) {
	e := engineFrom(labels.EngineRec{RPM: 2400, Units: true, ManifoldInHg: 24.5, FuelFlowGPH: 11, EGTF: 1400, CHTF: 350, OilPSI: 60, OilF: 190, FuelPSI: 20})
	if e.mapInHg != 24.5 || e.ffGPH != 11 || e.oilF != 190 || e.fuelPSI != 20 {
		t.Errorf("real units: %+v", e)
	}
	e = engineFrom(labels.EngineRec{RPM: 2400, OilPressure: 0.5, OilTemperature: 0.5, FuelFlow: 0.5, EGT: 0.9})
	if e.oilPSI != 60 || e.ffGPH != 10 || !math.IsNaN(e.mapInHg) || !math.IsNaN(e.fuelPSI) {
		t.Errorf("gauge positions: %+v", e)
	}
	if math.Abs(e.oilF-176) > 0.5 { // 80 °C
		t.Errorf("oil temperature %.1f °F, want 176", e.oilF)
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
		got := trueAirspeed(tt.ias, tt.alt, tt.baro, tt.oat)
		if math.Abs(got-tt.want) > 1 {
			t.Errorf("TAS(%v kt, %v ft, %v °C) = %.1f, want %.1f", tt.ias, tt.alt, tt.oat, got, tt.want)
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
	var tr trends
	t0 := time.Unix(0, 0)
	// accelerating 1 kt/s and turning 3°/s through north
	for i := 0; i <= 40; i++ {
		at := t0.Add(time.Duration(i) * 200 * time.Millisecond)
		s := float64(i) * 0.2
		tr.update(at, 100+s, normDeg(350+3*s))
	}
	if math.Abs(tr.iasRate-1) > 0.05 {
		t.Errorf("airspeed rate %.2f kt/s, want 1", tr.iasRate)
	}
	if math.Abs(tr.hdgRate-3) > 0.1 {
		t.Errorf("turn rate %.2f °/s, want 3", tr.hdgRate)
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
			cfg.Sim = sim.Hooks{NoReal: true, Extensions: []sim.Extension{},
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
func TestOnTheBus(t *testing.T) {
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
		return st.attOK && st.airOK && st.apOK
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
	want := []string{"inc HEADING_BUG 0 3", "inc AP_ALTITUDE 0 -2", "inc AP_VERTICAL_SPEED 0 1"}
	waitFor(t, "the knobs reach the simulator", 5*time.Second, func() bool {
		return len(r.fake.SetsCopy()) >= len(want)
	})
	if got := strings.Join(r.fake.SetsCopy(), "; "); got != strings.Join(want, "; ") {
		t.Errorf("simulator got %q, want %q", got, strings.Join(want, "; "))
	}
}
