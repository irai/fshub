package flightctl

import (
	"context"
	"fmt"
	"image"
	"image/png"
	"io"
	"log/slog"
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
	"github.com/irai/fshub/fs/facility"
	"github.com/irai/fshub/panels/sim"
	"github.com/irai/fshub/panels/sim/simtest"
)

// rig is a gateway whose sim panel runs a fake simulator, given to it as
// the demo aircraft (so the hooks' demo path is used), and a second
// instance for the panels under test.
type rig struct {
	fake *simtest.FakeSim
	ctl  *controlsSim // the fake with flight controls
	ins  []*bus.Instance
}

// controlsSim is the fake simulator with flight controls
// (fs.FlightControls), recording what the servo extension sets.
type controlsSim struct {
	*simtest.FakeSim
	name     string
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

// Name: the panel works with the demo aircraft only.
func (c *controlsSim) Name() string { return c.name }

func (c *controlsSim) controls() (fs.ControlInput, time.Time, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.in, c.at, c.released
}

func newRig(t *testing.T) *rig { return makeRig(t, "DEMO") }

// makeRig is a rig with a simulator of a name.
func makeRig(t *testing.T, name string, airports ...*facility.Airport) *rig {
	r := &rig{fake: simtest.New()}
	for _, a := range airports {
		if r.fake.Airports == nil {
			r.fake.Airports = map[string]*facility.Airport{}
		}
		r.fake.Airports[a.Ident] = a
	}
	r.ctl = &controlsSim{FakeSim: r.fake, name: name}
	ext := []sim.Extension{sim.Avsys{}, sim.Actuators{}, sim.Servo{}}
	if len(airports) > 0 {
		ext = append(ext, sim.Procs{})
	}
	net := bus.NewMemNet()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	for i := 0; i < 2; i++ {
		cfg := bus.Config{InstanceID: uint64(i + 1), Transport: net.Endpoint(fmt.Sprint(i)), Timing: bus.FastTiming(), Logger: quiet}
		if i == 0 {
			cfg.Sim = sim.Hooks{NoReal: true, Extensions: ext,
				DemoOn: func() bool { return true }, NewDemo: func() fs.FlightSimulatorInterface { return r.ctl }}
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

// startPanel puts a Demo Aircraft window on the second instance and waits
// until it sees the simulator.
func startPanel(t *testing.T, r *rig) *Panel {
	t.Helper()
	p := New()
	r.ins[1].AddPanel("flt", p)
	waitFor(t, "the panel sees the sim", 5*time.Second, func() bool {
		_, ok := p.apState()
		_, ok2 := p.airData()
		_, ok3 := p.ctl().APC() // the heading bug's system
		return ok && ok2 && ok3 && p.simState().name != ""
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

// tap presses a control for a moment.
func tap(p *Panel, x, y int) {
	p.Touch(x, y)
	p.Release(x, y)
}

// minus and plus are points on the halves of a box.
func minus(r image.Rectangle) (x, y int) { return r.Min.X + 14, r.Min.Y + 40 }
func plus(r image.Rectangle) (x, y int)  { return r.Max.X - 14, r.Min.Y + 40 }

// pad is a point on the stick's pad, 1 at the ends of the knob's travel.
func pad(right, up float64) (x, y int) {
	m := padMid()
	return m.X + round(right*padTravelX), m.Y - round(up*padTravelY)
}
func TestControlsSendSimCommands(t *testing.T) { synctest.Test(t, testControlsSendSimCommands) }

func testControlsSendSimCommands(t *testing.T) {
	r := newRig(t)
	r.fake.Update(func(f *simtest.FakeSim) {
		f.AP = fs.Autopilot{HeadingLock: 90, AltitudeTarget: 3500}
		f.Nav = fs.Navigation{Source: "NAV1", ObsCourseMag: 5}
	})
	p := startPanel(t, r)
	waitFor(t, "the heading and the course", 3*time.Second, func() bool { return p.HeadingBug() == 90 && p.Course() == 5 })

	// quick taps build on each other, not on the lagging simulator
	x, y := plus(hdgBox)
	tap(p, x, y)
	tap(p, x, y)
	sets(t, r, "set HEADING_BUG 0 92")
	p.Wheel(x, y, -1, true)
	sets(t, r, "set HEADING_BUG 0 82")

	// the course is NAV 1's OBS, and goes through north
	x, y = minus(crsBox)
	p.Wheel(x, y, -1, true)
	tap(p, x, y)
	sets(t, r, "set NAV_OBS 1 355", "set NAV_OBS 1 354")

	// the speed is the throttle, on the demo aircraft's scale, in steps of 5
	thr := func(kt float64) string { return fmt.Sprintf("set THROTTLE 1 %v", float32(throttlePct(kt))) }
	x, y = plus(spdBox)
	tap(p, x, y)
	sets(t, r, thr(105))
	p.SetSpeed(MinFlight)
	x, y = minus(spdBox)
	tap(p, x, y) // under the slowest flying speed: stop
	sets(t, r, "set THROTTLE 1 0")
	x, y = plus(spdBox)
	tap(p, x, y)
	if p.Speed() != MinFlight {
		t.Fatalf("speed %.0f after one step from a stop", p.Speed())
	}
	p.Knob("SPD", 1000)
	sets(t, r, thr(MaxSpeed))
	savePNG(t, "demo-aircraft-controls.png", p)
	// nothing above engaged or disengaged an autopilot
	for _, s := range r.fake.SetsCopy() {
		if strings.Contains(s, "AP_") || strings.Contains(s, "_HOLD") {
			t.Fatalf("an autopilot write: %s", s)
		}
	}

	x, y = flyBtn.Min.X+5, flyBtn.Min.Y+5
	tap(p, x, y)
	sets(t, r, "set AP_HEADING_HOLD 0 1")
}

// The stick selects a bank and a pitch angle in steps, and the servos fly
// them until it is moved again or LEVEL.
func TestStickFliesTheAircraft(t *testing.T) { synctest.Test(t, testStickFliesTheAircraft) }

func testStickFliesTheAircraft(t *testing.T) {
	r := newRig(t)
	p := startPanel(t, r)
	// the fake stays wings level with the nose on the horizon, so the servos
	// keep moving the controls toward the angles
	surfaces := func(what string, roll, pitch int) {
		t.Helper()
		waitFor(t, what, 3*time.Second, func() bool {
			c, at, _ := r.ctl.controls()
			return time.Since(at) < 200*time.Millisecond && c.UseAileron && c.Aileron*float64(roll) >= 0 && (c.Aileron != 0) == (roll != 0) &&
				c.UseElevator == (pitch != 0) && c.Elevator*float64(pitch) >= 0 && (c.Elevator != 0) == (pitch != 0)
		})
	}
	check := func(what string, bank, pitch int) {
		t.Helper()
		if b, e, held := p.Stick(); b != bank || e != pitch || held != (bank != 0 || pitch != 0) {
			t.Fatalf("%s: stick bank %d pitch %d held %v, want %d %d", what, b, e, held, bank, pitch)
		}
	}
	// a tap on the knob does not move it; drag it half way right: a turn,
	// the altitude left to the aircraft
	x, y := pad(0, 0)
	tap(p, x+5, y-4)
	check("a tap on the knob", 0, 0)
	p.Touch(x+5, y-4)
	p.Drag(x+6, y-4, 0, 0) // a finger that wobbles
	check("a wobble", 0, 0)
	x, y = pad(0.5, 0)
	p.Drag(x+5, y-4, 0, 0)
	check("dragged", 15, 0)
	surfaces("roll right", 1, 0)
	// the finger may leave the pad: the stick stays at its end
	p.Drag(x+200, y-200, 0, 0)
	check("off the pad", MaxBank, MaxPitch)
	p.Release(x, y)
	p.Drag(0, 0, 0, 0) // no finger holds it any more
	check("let go", MaxBank, MaxPitch)
	time.Sleep(5 * time.Second)
	check("later", MaxBank, MaxPitch)
	surfaces("roll right, nose up", 1, 1)

	tap(p, levelBtn.Min.X+5, levelBtn.Min.Y+5)
	waitFor(t, "controls released", 3*time.Second, func() bool { _, _, rel := r.ctl.controls(); return rel })
	check("LEVEL", 0, 0)

	// a tap on an arrow is one step, and holding it is no more than that
	m := padMid()
	right, left, up, down := m.Add(image.Pt(57, 0)), m.Add(image.Pt(-57, 0)), m.Add(image.Pt(0, -45)), m.Add(image.Pt(0, 45))
	for range 3 {
		tap(p, right.X, right.Y)
	}
	p.Touch(up.X, up.Y)
	time.Sleep(3 * time.Second)
	p.Drag(up.X+3, up.Y, 0, 0)
	p.Release(up.X, up.Y)
	tap(p, up.X, up.Y)
	check("taps", 15, 2)
	savePNG(t, "demo-aircraft-stick.png", p)
	tap(p, left.X, left.Y)
	for range 4 {
		tap(p, down.X, down.Y)
	}
	check("taps back", 10, -2)
	surfaces("roll right, nose down", 1, -1)

	p.Knob("ROLL", -100)
	p.Knob("PITCH", -100)
	check("the knobs", -MaxBank, -MaxPitch)

	// a bus command that takes the knob drags it too
	p.Level()
	remote{p}.Drag(m.X+48, m.Y, 48, 0)
	check("a remote drag that took nothing", 0, 0)
	remote{p}.Touch(m.X, m.Y)
	remote{p}.Drag(m.X-16, m.Y+18, -16, 18)
	check("a remote drag", -10, -5)
}

// autopilot is one of fshub's autopilots with AP on, as a GFC 600.
type autopilot struct{}

func (autopilot) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor("test.ap", bus.KindSoftware)
	d.Publishes = []bus.LabelRate{{Label: labels.AFCSState, MaxHz: labels.Info(labels.AFCSState).MaxHz}}
	return d
}

func (autopilot) Run(ctx context.Context, port bus.Port) error {
	tk := time.NewTicker(100 * time.Millisecond)
	defer tk.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tk.C:
			port.Publish(labels.AFCSState, bus.Normal, labels.AFCSStateRec{AP: true, LatActive: "GPS", VertActive: "ALT"}.Append(nil))
		}
	}
}

// The stick takes the aircraft from the demo's own pilot. When that is
// engaged again later the stick lets go, so its bank does not come back.
// fshub's autopilot keeps the aircraft until AP DISENGAGE.
func TestWhoFlies(t *testing.T) { synctest.Test(t, testWhoFlies) }

func testWhoFlies(t *testing.T) {
	r := newRig(t)
	engage := func(on bool) {
		r.fake.Update(func(f *simtest.FakeSim) { f.AP = fs.Autopilot{Master: on, HeadingHold: on} })
	}
	engage(true)
	p := startPanel(t, r)
	waitFor(t, "the demo's pilot seen", 3*time.Second, p.APEngaged)
	if who, how := p.Pilot(); who != "Demo pilot" || how != "to the heading" {
		t.Fatal(who, how)
	}
	p.Key("RIGHT", false)
	if _, _, held := p.Stick(); !held {
		t.Fatal("the stick did not take the aircraft")
	}
	sets(t, r, "set AP_MASTER 0 0")
	engage(false)
	time.Sleep(2 * grabFor)
	if who, _ := p.Pilot(); who != "You" {
		t.Fatalf("flown by %q with the stick held", who)
	}
	engage(true)
	waitFor(t, "the stick let go", 3*time.Second, func() bool { _, _, held := p.Stick(); return !held })

	engage(false)
	r.ins[0].AddPanel("ap", autopilot{})
	waitFor(t, "fshub's autopilot seen", 3*time.Second, func() bool { who, _ := p.Pilot(); return who == "Autopilot" })
	for _, at := range []image.Point{padMid(), levelBtn.Min.Add(image.Pt(5, 5))} {
		if got := p.touch(at.X, at.Y, 1); got != hitNone {
			t.Fatalf("%v with fshub's autopilot on: %v", at, got)
		}
	}
	p.Key("UP", false)
	if _, _, held := p.Stick(); held {
		t.Fatal("the stick moved with fshub's autopilot on")
	}
	savePNG(t, "demo-aircraft-ap.png", p)
	if got := p.touch(apBtn.Min.X+5, apBtn.Min.Y+5, 1); got != hitOnce {
		t.Fatalf("AP DISENGAGE: %v", got)
	}
}

// Holding − or + on a local screen repeats it until the finger comes up or
// slides off, faster after a while; a touch from a bus command never
// repeats.
func TestHoldRepeats(t *testing.T) { synctest.Test(t, testHoldRepeats) }

func testHoldRepeats(t *testing.T) {
	r := newRig(t)
	r.fake.Update(func(f *simtest.FakeSim) { f.AP = fs.Autopilot{HeadingLock: 90} })
	p := startPanel(t, r)
	want := 90.0
	waitFor(t, "the heading", 3*time.Second, func() bool { return p.HeadingBug() == want })
	check := func(what string, by float64) {
		t.Helper()
		if want += by; p.HeadingBug() != want {
			t.Fatalf("%s: heading %.0f, want %.0f", what, p.HeadingBug(), want)
		}
		r.fake.Update(func(f *simtest.FakeSim) { f.AP.HeadingLock = uint32(want) }) // the simulator follows
	}
	x, y := plus(hdgBox)
	p.Touch(x, y)
	time.Sleep(repeatDelay + repeatEvery/2)
	p.Release(x, y)
	time.Sleep(time.Second)
	check("a press and one repeat", 2)

	p.Touch(x, y)
	time.Sleep(repeatDelay + (fastAfter+1)*repeatEvery + repeatEvery/2)
	p.Release(x, y)
	check("held for longer", 1+fastAfter+2*fastBy)

	p.Touch(x, y)
	p.Drag(5, 5, 0, 0)
	time.Sleep(time.Second)
	check("the finger slid off", 1)

	remote{p}.Touch(x, y)
	time.Sleep(time.Second)
	check("a remote touch", 1)
}

// TestTouchHits: what each control does with a touch held down, and the
// screen at twice its size.
func TestTouchHits(t *testing.T) { synctest.Test(t, testTouchHits) }

func testTouchHits(t *testing.T) {
	p := startPanel(t, newRig(t))
	in := func(r image.Rectangle) image.Point { return r.Min.Add(image.Pt(5, 5)) }
	for _, c := range []struct {
		name string
		at   image.Point
		want hit
	}{
		{"HEADING", in(hdgBox), hitRepeat},
		{"COURSE", in(crsBox), hitRepeat},
		{"SPEED", in(spdBox), hitRepeat},
		{"FLY HDG", in(flyBtn), hitOnce},
		{"PAUSE", in(pauseBtn), hitOnce},
		{"LEVEL", in(levelBtn), hitOnce},
		{"the stick's knob", padMid(), hitDrag},
		{"beside the knob", in(stickPad), hitOnce},
		{"AP DISENGAGE with no autopilot", in(apBtn), hitNone},
		{"the view", image.Pt(5, 5), hitNone},
	} {
		if got := p.touch(c.at.X, c.at.Y, 1); got != c.want {
			t.Errorf("%s: %v, want %v", c.name, got, c.want)
		}
	}
	if b := p.DrawScaled(2).Bounds(); b.Dx() != 2*W || b.Dy() != 2*H {
		t.Fatalf("screen %v", b)
	}
}

// With a real simulator the window is off: it shows no flight and sends
// nothing.
func TestOnlyTheDemoAircraft(t *testing.T) { synctest.Test(t, testOnlyTheDemoAircraft) }

func testOnlyTheDemoAircraft(t *testing.T) {
	r := makeRig(t, "XPLANE12")
	p := startPanel(t, r)
	if st := p.simState(); st.demo || st.name != "X-Plane 12" {
		t.Fatalf("%+v", st)
	}
	for _, b := range []image.Rectangle{hdgBox, crsBox, spdBox, flyBtn, pauseBtn, levelBtn, stickPad} {
		tap(p, b.Max.X-10, b.Min.Y+10)
		p.Wheel(b.Max.X-10, b.Min.Y+10, 1, false)
	}
	for _, k := range []string{"LEFT", "UP", "FLY_HDG", "AP_DISC"} {
		p.Key(k, false)
	}
	for _, k := range []string{"HDG", "CRS", "SPD", "ROLL"} {
		p.Knob(k, 1)
	}
	time.Sleep(3 * time.Second)
	if s := r.fake.SetsCopy(); len(s) != 0 {
		t.Fatalf("sent to a real simulator: %v", s)
	}
	if _, _, held := p.Stick(); held {
		t.Fatal("the stick is held")
	}
	savePNG(t, "demo-aircraft-off.png", p)
}
