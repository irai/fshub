//go:build integration

package xplane

// Live checks of the servos' controls (controls.go) against a running
// X-Plane 12. TestLiveControlsRead only reads. TestLiveControlsPulse moves
// the flight controls of an airborne aircraft, a quarter of their travel
// for under a second each, so it runs only with FSHUB_LIVE_FLY=1:
//
//	$env:FSHUB_LIVE_FLY=1; install\test.ps1 -Only fshub/xplane -Tags integration -Run LiveControls

import (
	"fmt"
	"math"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/irai/fshub/fs"
)

// liveXP connects to the running X-Plane.
func liveXP(t *testing.T) *XPlane12 {
	t.Helper()
	if !XplaneIsRunning() {
		t.Skip("X-Plane is not running")
	}
	h, err := NewXplane12Client()
	if err != nil {
		t.Fatal(err)
	}
	go h.ListenAndServe()
	t.Cleanup(func() { h.Close() })
	waitXP(t, 10*time.Second, "core data", func() bool { return h.GetCoreInstruments().Latitude != 0 })
	return h
}

func waitXP(t *testing.T, d time.Duration, what string, f func() bool) {
	t.Helper()
	for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if f() {
			return
		}
	}
	t.Fatalf("timed out waiting for %s", what)
}

func xpControlState(t *testing.T, h *XPlane12) fs.ControlState {
	t.Helper()
	var cs fs.ControlState
	waitXP(t, 5*time.Second, "servo data", func() bool {
		var ok bool
		cs, ok = h.ControlState()
		return ok
	})
	return cs
}

// TestLiveControlsRead compares the servos' datarefs with the core
// instruments.
func TestLiveControlsRead(t *testing.T) {
	h := liveXP(t)
	for i := 0; i < 5; i++ {
		cs := xpControlState(t, h)
		ci := h.GetCoreInstruments()
		t.Logf("servo: pitch %6.2f bank %6.2f q %6.2f p %6.2f r %6.2f ball %5.2f ias %5.1f vs %6.0f ground %v elev %5.2f trim %5.2f simAP %v",
			cs.PitchDeg, cs.BankDeg, cs.PitchRate, cs.RollRate, cs.YawRate, cs.SlipBall, cs.IASKt, cs.VSFPM, cs.OnGround, cs.Elevator, cs.Trim, cs.SimAPOn)
		t.Logf("core:  pitch %6.2f bank %6.2f hdg %6.1f ias %5.1f alt %6.0f vs %6.0f ball %5.2f lat %.4f lon %.4f",
			ci.PitchDegrees, ci.RollDegrees, ci.HeadingIndicator, ci.IAS, ci.IndicatedAltitute, ci.VSI, ci.TurnCoordinator, ci.Latitude, ci.Longitude)
		time.Sleep(500 * time.Millisecond)
	}
	t.Logf("autopilot: %+v", h.GetAutopilot())
}

// TestLiveDatarefs prints the datarefs named in FSHUB_XP_REFS (comma
// separated) for a few seconds. It only reads.
func TestLiveDatarefs(t *testing.T) {
	names := strings.Split(os.Getenv("FSHUB_XP_REFS"), ",")
	if names[0] == "" {
		t.Skip("set FSHUB_XP_REFS")
	}
	h := liveXP(t)
	var mu sync.Mutex
	vals := map[string]float32{}
	for _, n := range names {
		n := n
		if _, err := h.WatchDataref(n, 5, func(v float32) { mu.Lock(); vals[n] = v; mu.Unlock() }); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 4; i++ {
		time.Sleep(time.Second)
		mu.Lock()
		t.Logf("%v", vals)
		mu.Unlock()
	}
}

// TestLiveWrite writes FSHUB_XP_WRITE ("dataref=value") once.
func TestLiveWrite(t *testing.T) {
	name, val, ok := strings.Cut(os.Getenv("FSHUB_XP_WRITE"), "=")
	if !ok {
		t.Skip("set FSHUB_XP_WRITE=dataref=value")
	}
	var v float32
	if _, err := fmt.Sscanf(val, "%g", &v); err != nil {
		t.Fatal(err)
	}
	h := liveXP(t)
	if err := h.sendDREF(name, v); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
}

// TestLiveReposition puts the aircraft where FSHUB_XP_POS says
// ("lat,lon,altFt,headingTrue,kt"), unpauses X-Plane and gives the
// aircraft to the simulator's autopilot (heading and altitude hold), so
// the flying tests start from a known, safe place:
//
//	$env:FSHUB_LIVE_FLY=1; $env:FSHUB_XP_POS="-33.60,151.15,5000,165,140"; install\test.ps1 -Only fshub/xplane -Tags integration -Run LiveReposition
func TestLiveReposition(t *testing.T) {
	if os.Getenv("FSHUB_LIVE_FLY") != "1" {
		t.Skip("moves the aircraft: set FSHUB_LIVE_FLY=1")
	}
	var p fs.Position
	if _, err := fmt.Sscanf(os.Getenv("FSHUB_XP_POS"), "%g,%g,%g,%g,%g", &p.Lat, &p.Lon, &p.AltFt, &p.HeadingTrue, &p.IASKt); err != nil {
		t.Skipf("set FSHUB_XP_POS=lat,lon,altFt,headingTrue,kt: %v", err)
	}
	h := liveXP(t)
	if err := h.SetPosition(p); err != nil {
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond)
	if err := h.sendCMND("sim/operation/pause_off"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Second)
	ci := h.GetCoreInstruments()
	h.FSSet(fs.InstrumentHeadingBug, 0, float32(ci.HeadingIndicator))
	h.FSSet(fs.AutopilotAltitude, 0, float32(math.Round(p.AltFt/100)*100))
	h.FSSet(fs.AutopilotMaster, 0, 1)
	h.FSSet(fs.AutopilotHeadingHold, 0, 1)
	h.FSSet(fs.AutopilotAltitudeHold, 0, 1)
	for i := 0; i < 10; i++ {
		time.Sleep(time.Second)
		ci := h.GetCoreInstruments()
		t.Logf("pitch %5.1f bank %5.1f hdg %5.1f ias %5.1f alt %6.0f vs %5.0f lat %.4f lon %.4f ap %+v", ci.PitchDegrees, ci.RollDegrees,
			ci.HeadingIndicator, ci.IAS, ci.IndicatedAltitute, ci.VSI, ci.Latitude, ci.Longitude, h.GetAutopilot().Master)
	}
}

// TestLiveControlsPulse nudges each axis and reports which way the
// aircraft answers, in the core instruments' signs.
func TestLiveControlsPulse(t *testing.T) {
	if os.Getenv("FSHUB_LIVE_FLY") != "1" {
		t.Skip("moves the flight controls: set FSHUB_LIVE_FLY=1")
	}
	h := liveXP(t)
	cs := xpControlState(t, h)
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
		cs fs.ControlState
		ci fs.CoreInstruments
	}
	take := func() sample {
		cs, _ := h.ControlState()
		return sample{cs, h.GetCoreInstruments()}
	}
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

	a := take()
	hold(fs.ControlInput{UseAileron: true, Aileron: 0.25}, 800*time.Millisecond)
	b := take()
	t.Logf("AILERON +0.25: core bank %.1f -> %.1f (right positive); servo bank %.1f -> %.1f, roll rate during %.1f",
		a.ci.RollDegrees, b.ci.RollDegrees, a.cs.BankDeg, b.cs.BankDeg, b.cs.RollRate)
	settle()
	hold(fs.ControlInput{UseAileron: true, Aileron: -0.25}, 800*time.Millisecond)
	settle()

	a = take()
	hold(fs.ControlInput{UseElevator: true, Elevator: 0.25}, 700*time.Millisecond)
	b = take()
	t.Logf("ELEVATOR +0.25: core pitch %.1f -> %.1f (up positive); servo pitch %.1f -> %.1f, pitch rate during %.1f, elevator read %.2f",
		a.ci.PitchDegrees, b.ci.PitchDegrees, a.cs.PitchDeg, b.cs.PitchDeg, b.cs.PitchRate, b.cs.Elevator)
	settle()
	hold(fs.ControlInput{UseElevator: true, Elevator: -0.25}, 700*time.Millisecond)
	settle()

	a = take()
	hold(fs.ControlInput{UseRudder: true, Rudder: 0.3}, 800*time.Millisecond)
	b = take()
	t.Logf("RUDDER +0.3: heading %.1f -> %.1f (change %.1f, right positive); yaw rate during %.1f; servo ball %.2f core ball %.2f",
		a.ci.HeadingIndicator, b.ci.HeadingIndicator, norm(b.ci.HeadingIndicator-a.ci.HeadingIndicator), b.cs.YawRate, b.cs.SlipBall, b.ci.TurnCoordinator)
	settle()

	a = take()
	hold(fs.ControlInput{UseTrim: true, Trim: a.cs.Trim + 0.1}, 500*time.Millisecond)
	b = take()
	t.Logf("TRIM %.3f -> asked %.3f, read %.3f", a.cs.Trim, a.cs.Trim+0.1, b.cs.Trim)
	hold(fs.ControlInput{UseTrim: true, Trim: a.cs.Trim}, 500*time.Millisecond)
	t.Logf("TRIM restored: read %.3f", take().cs.Trim)
}
