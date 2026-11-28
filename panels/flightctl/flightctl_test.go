package flightctl

import (
	"context"
	"fmt"
	"image/png"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/panels/sim"
	"github.com/irai/fshub/panels/sim/simtest"
)

// rig is a gateway whose sim panel runs a fake simulator, given to it as
// the demo aircraft (so the hooks' demo path is used), and a second
// instance for the panels under test.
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

// startPanel puts a flight test panel on the second instance and waits
// until it sees the simulator.
func startPanel(t *testing.T, r *rig) *Panel {
	t.Helper()
	p := New()
	r.ins[1].AddPanel("flt", p)
	waitFor(t, "the panel sees the sim", 5*time.Second, func() bool {
		_, ok := p.apState()
		_, ok2 := p.airData()
		return ok && ok2
	})
	return p
}

func savePNG(t *testing.T, name string, p *Panel) {
	dir := os.Getenv("FSHUB_SCREENSHOTS")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	png.Encode(f, p.DrawScaled(2))
}

// sets waits for the fake simulator to have received want, in order (other
// commands may come between).
func sets(t *testing.T, r *rig, want ...string) {
	t.Helper()
	waitFor(t, "sim commands "+strings.Join(want, ", "), 3*time.Second, func() bool {
		i := 0
		for _, s := range r.fake.SetsCopy() {
			if i < len(want) && s == want[i] {
				i++
			}
		}
		return i == len(want)
	})
}

func TestControlsSendSimCommands(t *testing.T) { synctest.Test(t, testControlsSendSimCommands) }

func testControlsSendSimCommands(t *testing.T) {
	r := newRig(t)
	r.fake.Update(func(f *simtest.FakeSim) {
		f.AP = fs.Autopilot{HeadingLock: 90, AltitudeTarget: 3500}
		f.Nav = fs.Navigation{Source: "NAV1", ObsCourseMag: 5}
	})
	p := startPanel(t, r)
	if got := p.ModeText(); got != "AP OFF" {
		t.Fatalf("mode readout %q", got)
	}

	// HDG with the autopilot off engages it too
	p.Key("HDG", false)
	sets(t, r, "set AP_MASTER 0 1", "set AP_HEADING_HOLD 0 1")

	// two quick HDG knob clicks build on each other, not on the lagging sim
	p.Knob("HDG", 5)
	p.Knob("HDG", 5)
	sets(t, r, "set HEADING_BUG 0 95", "set HEADING_BUG 0 100")

	// CRS knob: NAV1 OBS, wrapping through north
	p.Knob("CRS", -10)
	sets(t, r, "set NAV_OBS 1 355")

	// UP twice, DN once, quickly: the sim panel merges the steps (writes.go),
	// so the simulator sees the net one detent up
	p.Key("UP", false)
	p.Key("UP", false)
	p.Key("DN", false)
	sets(t, r, "inc AP_ALTITUDE 0 1")
	time.Sleep(100 * time.Millisecond)
	if n := strings.Count(strings.Join(r.fake.SetsCopy(), "\n"), "AP_ALTITUDE"); n != 1 {
		t.Fatalf("%d AP_ALTITUDE writes for a net one detent", n)
	}

	// the slider: top is the maximum speed, a drag moves it
	p.Touch(sliderSlot.Min.X+8, sliderSlot.Min.Y)
	p.Drag(sliderSlot.Min.X+8, sliderY(150), 0, 0)
	sets(t, r, fmt.Sprintf("set AP_AIRSPEED 0 %d", MaxSpeed), "set AP_AIRSPEED 0 150")
	if s := p.Speed(); s != 150 {
		t.Fatalf("slider shows %.0f", s)
	}
	// the bottom of the slider is 0 (stop); the SPD knob steps from 0 to
	// the slowest flying speed and back
	p.Drag(sliderSlot.Min.X+8, sliderSlot.Max.Y, 0, 0)
	sets(t, r, "set AP_AIRSPEED 0 0")
	p.Knob("SPD", 1)
	sets(t, r, fmt.Sprintf("set AP_AIRSPEED 0 %d", MinFlight))
	p.Knob("SPD", -1)
	sets(t, r, "set AP_AIRSPEED 0 0")
	p.SetSpeed(150)
	sets(t, r, "set AP_AIRSPEED 0 150")

	// a mode that is on goes off; the readout follows the sim
	r.fake.Update(func(f *simtest.FakeSim) {
		f.AP = fs.Autopilot{Master: true, NavHold: true, AltitudeHold: true, HeadingLock: 100, AltitudeTarget: 3600}
	})
	waitFor(t, "readout NAV ALT", 3*time.Second, func() bool { return p.ModeText() == "NAV  ALT" })
	p.Touch(modeBtns[1].Min.X+5, modeBtns[1].Min.Y+5) // NAV
	sets(t, r, "set AP_NAV_HOLD 0 0")
	savePNG(t, "flightctl-controls.png", p)
}

// a navigator stand-in that publishes a solution and says it drives HSI 1.
type fakeNav struct {
	sol labels.NavSolutionRec
	src labels.CDISourceRec
}

func (f *fakeNav) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor("test.nav", bus.KindSoftware)
	d.Roles = []string{"navigator", "nav-source"}
	d.Publishes = []bus.LabelRate{{Label: labels.NavSolution, MaxHz: 5}, {Label: labels.CDISource, MaxHz: 5}}
	return d
}

func (f *fakeNav) Run(ctx context.Context, port bus.Port) error {
	tk := time.NewTicker(50 * time.Millisecond)
	defer tk.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tk.C:
		}
		src := f.src
		src.Src = uint8(port.Addr())
		port.Publish(labels.NavSolution, bus.Normal, f.sol.Append(nil))
		port.Publish(labels.CDISource, bus.Normal, src.Append(nil))
	}
}

func TestHSIShowsTheNavSource(t *testing.T) { synctest.Test(t, testHSIShowsTheNavSource) }

func testHSIShowsTheNavSource(t *testing.T) {
	r := newRig(t)
	r.fake.Update(func(f *simtest.FakeSim) {
		f.CI.HeadingIndicator = 40
		f.Nav = fs.Navigation{Source: "VOR1", ObsCourseMag: 120, CdiNeedle: 64, CdiValid: true, ToFrom: "FROM",
			GlideslopeValid: true, GlideslopeDev: -32}
	})
	p := startPanel(t, r)
	if d := p.CDI(); d.Source != "" {
		t.Fatalf("a nav source with none on the bus: %+v", d)
	}
	nav := &fakeNav{sol: labels.NavSolutionRec{Valid: true, Active: true, ToIdent: "YSCN", DTKMag: 45, XTKNM: 0.25,
		CDIScaleNM: 1, ToFrom: labels.ToFromTo}}
	r.ins[0].AddPanel("nav", nav)
	waitFor(t, "GPS deviation on the HSI", 3*time.Second, func() bool {
		d := p.CDI()
		return d.Source == "GPS" && d.Valid && d.CourseMag == 45 && math.Abs(d.Dev+0.25) < 1e-6 && d.ToFrom == labels.ToFromTo && !d.GSValid
	})
	savePNG(t, "flightctl-gps.png", p)

	// the CDI key on VLOC: the NAV receiver drives the HSI
	r.ins[0].RemovePanel("nav")
	nav = &fakeNav{src: labels.CDISourceRec{HSI: 1, VLOC: true}}
	r.ins[0].AddPanel("nav", nav)
	waitFor(t, "VLOC on the HSI", 3*time.Second, func() bool {
		d := p.CDI()
		return d.Source == "VLOC" && d.Valid && d.CourseMag == 120 && math.Abs(d.Dev-64.0/127) < 1e-6 &&
			d.ToFrom == labels.ToFromFrom && d.GSValid && d.GSDev < 0
	})
	savePNG(t, "flightctl-vloc.png", p)
}

func TestBrowserEndpoints(t *testing.T) {
	p := New()
	srv := httptest.NewServer(p.Handler())
	defer srv.Close()
	touch := func(x, y int) string {
		res, err := http.Post(fmt.Sprintf("%s/touch?x=%d&y=%d", srv.URL, x, y), "", nil)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return string(b)
	}
	for _, c := range []struct {
		name string
		x, y int
		want string
	}{
		{"UP", upBtn.Min.X + 5, upBtn.Min.Y + 5, "repeat"},
		{"DN", dnBtn.Min.X + 5, dnBtn.Min.Y + 5, "repeat"},
		{"CRS knob", crsKnob.X - 5, crsKnob.Y, "repeat"},
		{"HDG knob", hdgKnob.X + 5, hdgKnob.Y, "repeat"},
		{"slider", sliderSlot.Min.X + 8, sliderSlot.Min.Y + 40, "drag"},
		{"HDG button", modeBtns[0].Min.X + 5, modeBtns[0].Min.Y + 5, "once"},
		{"nothing", 5, 5, "none"},
	} {
		if got := touch(c.x, c.y); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	res, err := http.Get(srv.URL + "/screen.png?s=2")
	if err != nil {
		t.Fatal(err)
	}
	img, err := png.Decode(res.Body)
	res.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 2*W || b.Dy() != 2*H {
		t.Fatalf("screen %v", b)
	}
	if res, _ := http.Get(srv.URL + "/touch?x=1&y=1"); res.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("GET touch: %d", res.StatusCode)
	}
}

func TestSliderScale(t *testing.T) {
	for _, kt := range []float64{MinSpeed, 100, 150, MaxSpeed} {
		if got := speedAt(sliderY(kt)); math.Abs(got-kt) > 1 {
			t.Errorf("%.0f kt -> y %d -> %.1f kt", kt, sliderY(kt), got)
		}
	}
	if speedAt(0) != MaxSpeed || speedAt(H) != MinSpeed {
		t.Fatal("slider does not clamp")
	}
}
