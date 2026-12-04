package flightctl

import (
	"context"
	"fmt"
	"image"
	"image/png"
	"io"
	"log/slog"
	"math"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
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
	ctl  *controlsSim // with newStickRig: the fake with flight controls
	ins  []*bus.Instance
}

// controlsSim is the fake simulator with flight controls
// (fs.FlightControls), recording what the servo extension sets.
type controlsSim struct {
	*simtest.FakeSim
	mu       sync.Mutex
	in       fs.ControlInput
	at       time.Time
	released bool
}

// ControlState: wings level at 120 kt, so the servos roll toward any bank
// they are asked for.
func (c *controlsSim) ControlState() (fs.ControlState, bool) {
	return fs.ControlState{IASKt: 120, SampleTime: time.Now()}, true
}

func (c *controlsSim) SetControls(in fs.ControlInput) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.in, c.at, c.released = in, time.Now(), false
	return nil
}

func (c *controlsSim) ReleaseControls() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.in, c.released = fs.ControlInput{}, true
	return nil
}

func (c *controlsSim) controls() (fs.ControlInput, time.Time, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.in, c.at, c.released
}

func newRig(t *testing.T) *rig { return makeRig(t, false) }

// newStickRig is a rig whose sim panel has the servo extension and a
// simulator that can move the controls.
func newStickRig(t *testing.T) *rig { return makeRig(t, true) }

func makeRig(t *testing.T, controls bool) *rig {
	r := &rig{fake: simtest.New()}
	var simIf fs.FlightSimulatorInterface = r.fake
	ext := []sim.Extension{sim.Avsys{}, sim.Actuators{}}
	if controls {
		r.ctl = &controlsSim{FakeSim: r.fake}
		simIf, ext = r.ctl, append(ext, sim.Servo{})
	}
	net := bus.NewMemNet()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	for i := 0; i < 2; i++ {
		cfg := bus.Config{InstanceID: uint64(i + 1), Transport: net.Endpoint(fmt.Sprint(i)), Timing: bus.FastTiming(), Logger: quiet}
		if i == 0 {
			cfg.Sim = sim.Hooks{NoReal: true, Extensions: ext,
				DemoOn: func() bool { return true }, NewDemo: func() fs.FlightSimulatorInterface { return simIf }}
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
		_, ok3 := p.ctl().APC() // the heading bug's system
		return ok && ok2 && ok3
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

	// two quick HDG knob clicks build on each other, not on the lagging sim
	p.Knob("HDG", 5)
	p.Knob("HDG", 5)
	sets(t, r, "set HEADING_BUG 0 100")

	// CRS knob: NAV1 OBS, wrapping through north
	p.Knob("CRS", -10)
	sets(t, r, "set NAV_OBS 1 355")

	// the slider: top is the maximum speed, a drag moves it
	p.Touch(sliderSlot.Min.X+8, sliderSlot.Min.Y)
	p.Drag(sliderSlot.Min.X+8, sliderY(150), 0, 0)
	// the slider is the throttle, on the demo aircraft's scale
	thr := func(kt float64) string { return fmt.Sprintf("set THROTTLE 1 %v", float32(throttlePct(kt))) }
	sets(t, r, thr(MaxSpeed), thr(150))
	if s := p.Speed(); s != 150 {
		t.Fatalf("slider shows %.0f", s)
	}
	// the bottom of the slider is 0 (stop); the SPD knob steps from 0 to
	// the slowest flying speed and back
	p.Drag(sliderSlot.Min.X+8, sliderSlot.Max.Y, 0, 0)
	sets(t, r, "set THROTTLE 1 0")
	p.Knob("SPD", 1)
	sets(t, r, thr(MinFlight))
	p.Knob("SPD", -1)
	sets(t, r, "set THROTTLE 1 0")
	p.SetSpeed(150)
	sets(t, r, thr(150))
	savePNG(t, "flightctl-controls.png", p)
	// no autopilot modes or targets: nothing above touched them
	for _, s := range r.fake.SetsCopy() {
		if strings.Contains(s, "AP_") || strings.Contains(s, "_HOLD") {
			t.Fatalf("an autopilot write: %s", s)
		}
	}
}

// The stick: each ROLL click banks 5° further and the servos hold it, PITCH
// moves the elevator in steps that stay, LEVEL lets go.
func TestStickFliesTheAircraft(t *testing.T) { synctest.Test(t, testStickFliesTheAircraft) }

func testStickFliesTheAircraft(t *testing.T) {
	r := newStickRig(t)
	p := startPanel(t, r)
	// rollRight: the servos roll toward the bank (the fake stays wings
	// level), and the elevator is the stick's
	surfaces := func(what string, rollRight bool, elev float64) {
		t.Helper()
		waitFor(t, what, 3*time.Second, func() bool {
			c, at, _ := r.ctl.controls()
			return time.Since(at) < 200*time.Millisecond && c.UseAileron && (c.Aileron > 0) == rollRight && c.Aileron != 0 &&
				c.UseElevator && math.Abs(c.Elevator-elev) < 1e-6
		})
	}
	click := func(btn image.Rectangle) {
		p.Touch(btn.Min.X+5, btn.Min.Y+5)
		p.Release(0, 0)
	}
	check := func(bank, elev float64) {
		t.Helper()
		if b, e, held := p.Stick(); !held || b != bank || math.Abs(e-elev) > 1e-6 {
			t.Fatalf("stick bank %.0f elevator %.2f held %v, want %.0f %.2f", b, e, held, bank, elev)
		}
	}
	click(rollRBtn)
	click(rollRBtn)
	p.Key("UP", false)
	p.Key("LEFT", false)
	check(BankStep, PitchStep)
	surfaces("roll right, elevator up", true, PitchStep)

	// holding a ROLL button does not repeat
	p.Touch(rollRBtn.Min.X+5, rollRBtn.Min.Y+5)
	time.Sleep(time.Second)
	p.Release(0, 0)
	check(2*BankStep, PitchStep)

	// the bank and the elevator stop at their limits
	p.Knob("ROLL", -100)
	p.Knob("PITCH", -100)
	check(-MaxBank, -MaxStick)
	surfaces("roll left, elevator down", false, -MaxStick)
	savePNG(t, "flightctl-stick.png", p)

	// LEVEL: centred, and the controls go back
	p.Touch(levelBtn.Min.X+5, levelBtn.Min.Y+5)
	waitFor(t, "controls released", 3*time.Second, func() bool { _, _, rel := r.ctl.controls(); return rel })
	if _, _, held := p.Stick(); held {
		t.Fatal("stick still held after LEVEL")
	}
}

// While an autopilot flies, the stick is off and lets go of any bank it
// held, and the status box is AP DISENGAGE, which turns the autopilot off.
func TestStickOffWithTheAutopilot(t *testing.T) { synctest.Test(t, testStickOffWithTheAutopilot) }

func testStickOffWithTheAutopilot(t *testing.T) {
	r := newStickRig(t)
	p := startPanel(t, r)
	p.Roll(1)
	if _, _, held := p.Stick(); !held {
		t.Fatal("stick not held with the autopilot off")
	}
	if got := p.touch(apBtn.Min.X+5, apBtn.Min.Y+5); got != hitNone {
		t.Fatalf("status box with the autopilot off: %v", got)
	}
	r.fake.Update(func(f *simtest.FakeSim) { f.AP = fs.Autopilot{Master: true, AltitudeHold: true} })
	waitFor(t, "the autopilot seen", 3*time.Second, p.APEngaged)
	waitFor(t, "the stick let go", 3*time.Second, func() bool { _, _, held := p.Stick(); return !held })
	for _, b := range []image.Rectangle{rollRBtn, pitchUpBtn, levelBtn} {
		if got := p.touch(b.Min.X+5, b.Min.Y+5); got != hitNone {
			t.Fatalf("stick button %v with the autopilot on: %v", b, got)
		}
	}
	p.Key("UP", false)
	if _, _, held := p.Stick(); held {
		t.Fatal("the stick moved with the autopilot on")
	}
	savePNG(t, "flightctl-ap.png", p)
	if got := p.touch(apBtn.Min.X+5, apBtn.Min.Y+5); got != hitOnce {
		t.Fatalf("AP DISENGAGE: %v", got)
	}
	sets(t, r, "set AP_MASTER 0 0")
}

// Holding a button on a local screen repeats it until the finger comes up;
// a touch from a bus command never repeats.
func TestHoldRepeats(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		p := New()
		p.Touch(pitchDnBtn.Min.X+5, pitchDnBtn.Min.Y+5)
		time.Sleep(repeatDelay + 2*repeatEvery + repeatEvery/2)
		p.Release(0, 0)
		time.Sleep(time.Second)
		if _, e, _ := p.Stick(); math.Abs(e+4*PitchStep) > 1e-6 {
			t.Fatalf("elevator %.2f after a press and three repeats", e)
		}
		// a finger sliding off stops the repeat
		p.Level()
		p.Touch(pitchUpBtn.Min.X+5, pitchUpBtn.Min.Y+5)
		p.Drag(5, 5, 0, 0)
		time.Sleep(time.Second)
		if _, e, _ := p.Stick(); math.Abs(e-PitchStep) > 1e-6 {
			t.Fatalf("elevator %.2f after sliding off", e)
		}
		p.Level()
		remote{p}.Touch(pitchUpBtn.Min.X+5, pitchUpBtn.Min.Y+5)
		time.Sleep(time.Second)
		if _, e, _ := p.Stick(); math.Abs(e-PitchStep) > 1e-6 {
			t.Fatalf("elevator %.2f after a remote touch", e)
		}
	})
}

// The HDG knob repeats too: a press and one repeat are two degrees.
func TestHoldRepeatsHeading(t *testing.T) { synctest.Test(t, testHoldRepeatsHeading) }

func testHoldRepeatsHeading(t *testing.T) {
	r := newRig(t)
	r.fake.Update(func(f *simtest.FakeSim) { f.AP = fs.Autopilot{HeadingLock: 90} })
	p := startPanel(t, r)
	waitFor(t, "the heading bug", 3*time.Second, func() bool { return p.HeadingBug() == 90 })
	p.Touch(hdgKnob.X+5, hdgKnob.Y)
	time.Sleep(repeatDelay + repeatEvery/2)
	p.Release(0, 0)
	if b := p.HeadingBug(); b != 92 {
		t.Fatalf("heading bug %.0f after a press and one repeat", b)
	}
	sets(t, r, "set HEADING_BUG 0 92")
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
		{"ROLL L", rollLBtn.Min.X + 5, rollLBtn.Min.Y + 5, "once"},
		{"ROLL R", rollRBtn.Min.X + 5, rollRBtn.Min.Y + 5, "once"},
		{"PITCH UP", pitchUpBtn.Min.X + 5, pitchUpBtn.Min.Y + 5, "repeat"},
		{"PITCH DN", pitchDnBtn.Min.X + 5, pitchDnBtn.Min.Y + 5, "repeat"},
		{"LEVEL", levelBtn.Min.X + 5, levelBtn.Min.Y + 5, "once"},
		{"CRS knob", crsKnob.X - 5, crsKnob.Y, "repeat"},
		{"HDG knob", hdgKnob.X + 5, hdgKnob.Y, "repeat"},
		{"slider", sliderSlot.Min.X + 8, sliderSlot.Min.Y + 40, "drag"},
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
