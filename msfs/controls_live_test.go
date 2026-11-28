//go:build integration

package msfs

// Live checks of the servos' controls (controls.go) against a running
// MSFS. TestLiveControlsRead only reads. TestLiveControlsPulse moves the
// flight controls of an airborne aircraft, a quarter of their travel for
// under a second each, so it runs only with FSHUB_LIVE_FLY=1:
//
//	$env:FSHUB_LIVE_FLY=1; install\test.ps1 -Only fshub/msfs -Tags integration -Run LiveControls

import (
	"math"
	"os"
	"testing"
	"time"

	"github.com/irai/fshub/fs"
)

// controlState polls ControlState until it has data.
func controlState(t *testing.T, h *FS2020) fs.ControlState {
	t.Helper()
	var cs fs.ControlState
	waitFor(t, 5*time.Second, "servo data", func() bool {
		var ok bool
		cs, ok = h.ControlState()
		return ok
	})
	return cs
}

// TestLiveControlsRead compares the servos' block with the core
// instruments, whose signs the PFD has been checked with.
func TestLiveControlsRead(t *testing.T) {
	h := live(t)
	waitFor(t, 5*time.Second, "core data", func() bool { return h.GetCoreInstruments().Latitude != 0 })
	for i := 0; i < 5; i++ {
		cs := controlState(t, h)
		ci := h.GetCoreInstruments()
		t.Logf("servo: pitch %6.2f bank %6.2f q %6.2f p %6.2f r %6.2f ball %5.2f ias %5.1f vs %6.0f ground %v elev %5.2f trim %5.2f simAP %v",
			cs.PitchDeg, cs.BankDeg, cs.PitchRate, cs.RollRate, cs.YawRate, cs.SlipBall, cs.IASKt, cs.VSFPM, cs.OnGround, cs.Elevator, cs.Trim, cs.SimAPOn)
		t.Logf("core:  pitch %6.2f bank %6.2f hdg %6.1f ias %5.1f alt %6.0f vs %6.0f ball %5.2f", ci.PitchDegrees, ci.RollDegrees, ci.HeadingIndicator, ci.IAS, ci.IndicatedAltitute, ci.VSI, ci.TurnCoordinator)
		time.Sleep(500 * time.Millisecond)
	}
	t.Logf("aircraft: %+v", h.GetFlight())
}

// TestLiveControlsPulse nudges each axis and reports which way the
// aircraft answers, in the core instruments' signs.
func TestLiveControlsPulse(t *testing.T) {
	if os.Getenv("FSHUB_LIVE_FLY") != "1" {
		t.Skip("moves the flight controls: set FSHUB_LIVE_FLY=1")
	}
	h := live(t)
	waitFor(t, 5*time.Second, "core data", func() bool { return h.GetCoreInstruments().Latitude != 0 })
	cs := controlState(t, h)
	if cs.OnGround || cs.IASKt < 60 {
		t.Skipf("not flying: on ground %v, %.0f kt", cs.OnGround, cs.IASKt)
	}
	if cs.SimAPOn {
		t.Log("the simulator's autopilot is on: switching it off")
		if err := h.FSSet(fs.AutopilotMaster, 0, 0); err != nil {
			t.Fatal(err)
		}
		time.Sleep(time.Second)
	}
	defer h.ReleaseControls()

	type sample struct {
		cs   fs.ControlState
		ci   fs.CoreInstruments
		at   time.Time
		head float64
	}
	take := func() sample {
		cs, _ := h.ControlState()
		ci := h.GetCoreInstruments()
		return sample{cs, ci, time.Now(), ci.HeadingIndicator}
	}
	// hold drives in for d, polling every 20 ms as the servos do
	hold := func(in fs.ControlInput, d time.Duration) {
		for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			if err := h.SetControls(in); err != nil {
				t.Fatal(err)
			}
			h.ControlState()
		}
	}
	settle := func() {
		h.ReleaseControls()
		for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			h.ControlState()
		}
	}
	norm := func(d float64) float64 { return math.Mod(d+540, 360) - 180 }

	// aileron right: right bank should grow
	a := take()
	hold(fs.ControlInput{UseAileron: true, Aileron: 0.25}, 800*time.Millisecond)
	b := take()
	t.Logf("AILERON +0.25: core bank %.1f -> %.1f (right positive); servo bank %.1f -> %.1f, roll rate during %.1f",
		a.ci.RollDegrees, b.ci.RollDegrees, a.cs.BankDeg, b.cs.BankDeg, b.cs.RollRate)
	settle()
	hold(fs.ControlInput{UseAileron: true, Aileron: -0.25}, 800*time.Millisecond) // and back
	settle()

	// elevator nose up: pitch should rise
	a = take()
	hold(fs.ControlInput{UseElevator: true, Elevator: 0.25}, 700*time.Millisecond)
	b = take()
	t.Logf("ELEVATOR +0.25: core pitch %.1f -> %.1f (up positive); servo pitch %.1f -> %.1f, pitch rate during %.1f, elevator read %.2f",
		a.ci.PitchDegrees, b.ci.PitchDegrees, a.cs.PitchDeg, b.cs.PitchDeg, b.cs.PitchRate, b.cs.Elevator)
	settle()
	hold(fs.ControlInput{UseElevator: true, Elevator: -0.25}, 700*time.Millisecond)
	settle()

	// rudder right: heading should increase, the ball go left
	a = take()
	hold(fs.ControlInput{UseRudder: true, Rudder: 0.3}, 800*time.Millisecond)
	b = take()
	t.Logf("RUDDER +0.3: heading %.1f -> %.1f (change %.1f, right positive); yaw rate during %.1f; servo ball %.2f core ball %.2f",
		a.head, b.head, norm(b.head-a.head), b.cs.YawRate, b.cs.SlipBall, b.ci.TurnCoordinator)
	settle()

	// trim nose up a little, read it back, then put it back
	a = take()
	hold(fs.ControlInput{UseTrim: true, Trim: a.cs.Trim + 0.1}, 500*time.Millisecond)
	b = take()
	t.Logf("TRIM %.3f -> asked %.3f, read %.3f", a.cs.Trim, a.cs.Trim+0.1, b.cs.Trim)
	hold(fs.ControlInput{UseTrim: true, Trim: a.cs.Trim}, 500*time.Millisecond)
	c := take()
	t.Logf("TRIM restored: read %.3f", c.cs.Trim)
}

// TestLiveRestoreAP switches the simulator's autopilot back on after the
// pulse tests, and reports the state.
func TestLiveRestoreAP(t *testing.T) {
	if os.Getenv("FSHUB_LIVE_FLY") != "1" {
		t.Skip("set FSHUB_LIVE_FLY=1")
	}
	h := live(t)
	waitFor(t, 5*time.Second, "core data", func() bool { return h.GetCoreInstruments().Latitude != 0 })
	if err := h.FSSet(fs.AutopilotMaster, 0, 1); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 8; i++ {
		time.Sleep(time.Second)
		cs, _ := h.ControlState()
		ci := h.GetCoreInstruments()
		t.Logf("pitch %.1f bank %.1f ias %.0f alt %.0f vs %.0f simAP %v", cs.PitchDeg, cs.BankDeg, ci.IAS, ci.IndicatedAltitute, ci.VSI, cs.SimAPOn)
	}
}

// TestLiveControlsPitch settles which way the elevator and the trim move
// the nose, with the vertical speed as the reference.
func TestLiveControlsPitch(t *testing.T) {
	if os.Getenv("FSHUB_LIVE_FLY") != "1" {
		t.Skip("moves the flight controls: set FSHUB_LIVE_FLY=1")
	}
	h := live(t)
	waitFor(t, 5*time.Second, "core data", func() bool { return h.GetCoreInstruments().Latitude != 0 })
	cs := controlState(t, h)
	if cs.OnGround || cs.IASKt < 60 {
		t.Skipf("not flying: on ground %v, %.0f kt", cs.OnGround, cs.IASKt)
	}
	if cs.SimAPOn {
		h.FSSet(fs.AutopilotMaster, 0, 0)
	}
	defer h.ReleaseControls()
	run := func(name string, in fs.ControlInput, d time.Duration) {
		ci0, cs0 := h.GetCoreInstruments(), cs
		cs0, _ = h.ControlState()
		for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			h.SetControls(in)
			h.ControlState()
		}
		ci1 := h.GetCoreInstruments()
		cs1, _ := h.ControlState()
		t.Logf("%s: VS %.0f -> %.0f fpm; core pitch %.1f -> %.1f; servo pitch %.1f -> %.1f; servo q %.1f; elev %.2f trim %.2f",
			name, ci0.VSI, ci1.VSI, ci0.PitchDegrees, ci1.PitchDegrees, cs0.PitchDeg, cs1.PitchDeg, cs1.PitchRate, cs1.Elevator, cs1.Trim)
	}
	settle := func() {
		h.ReleaseControls()
		for end := time.Now().Add(4 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			h.ControlState()
		}
	}
	settle()
	run("ELEVATOR +0.2 for 1.5 s", fs.ControlInput{UseElevator: true, Elevator: 0.2}, 1500*time.Millisecond)
	settle()
	run("ELEVATOR -0.2 for 1.5 s", fs.ControlInput{UseElevator: true, Elevator: -0.2}, 1500*time.Millisecond)
	settle()
	cs, _ = h.ControlState()
	trim0 := cs.Trim
	run("TRIM +0.2 for 3 s", fs.ControlInput{UseTrim: true, Trim: trim0 + 0.2}, 3*time.Second)
	run("TRIM back", fs.ControlInput{UseTrim: true, Trim: trim0}, 500*time.Millisecond)
	settle()
}
