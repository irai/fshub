//go:build integration

package msfs

// Live checks of the instructor controls (instructor.go) against a running
// MSFS with an aircraft in flight. They move the aircraft (a turn on the
// spot and back) and pause the simulator, so they run only with
// FSHUB_LIVE_FLY=1:
//
//	$env:FSHUB_LIVE_FLY=1; install\test.ps1 -Only fshub/msfs -Tags integration -Run LiveInstructor

import (
	"fmt"
	"math"
	"os"
	"sync/atomic"
	"testing"
	"time"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/msfs/bridge"
)

// TestLiveInstructorGyro turns the aircraft 90° with SetPosition and
// checks the heading indicator follows (GYRO DRIFT ERROR back to zero),
// then turns it back. It needs the EFB bridge to read the drift.
func TestLiveInstructorGyro(t *testing.T) {
	if os.Getenv("FSHUB_LIVE_FLY") != "1" {
		t.Skip("moves the aircraft: set FSHUB_LIVE_FLY=1")
	}
	h := live(t)
	waitFor(t, 5*time.Second, "core data", func() bool { return h.GetCoreInstruments().Latitude != 0 })
	var drift, dg, compass atomic64
	for _, w := range []struct {
		code string
		v    *atomic64
	}{
		{"(A:GYRO DRIFT ERROR, degrees)", &drift},
		{"(A:HEADING INDICATOR, degrees)", &dg},
		{"(A:WISKEY COMPASS INDICATION DEGREES, degrees)", &compass},
	} {
		v := w.v
		if _, err := h.WatchCalc(w.code, bridge.CalcNumber, 0, func(c bridge.CalcValue) { v.Store(c.Number) }); err != nil {
			t.Skipf("no EFB bridge to read the gyro: %v", err)
		}
	}
	time.Sleep(time.Second)
	ci := h.GetCoreInstruments()
	// Move only an aircraft that is flying normally. On 2026-12-01 a move
	// of a held aircraft (paused, 0 kt at 23,600 ft) with "keep the
	// airspeed" left it at 0 kt in the air, and it stalled.
	if h.Paused() || ci.IAS < 60 {
		t.Skipf("not flying normally: paused %v, %.0f kt", h.Paused(), ci.IAS)
	}
	start := ci.HeadingIndicatorTrue
	for _, turn := range []float64{90, 0} {
		p := fs.Position{Lat: ci.Latitude, Lon: ci.Longitude, AltFt: ci.IndicatedAltitute, HeadingTrue: math.Mod(start+turn, 360),
			IASKt: math.Round(ci.IAS)}
		if err := h.SetPosition(p); err != nil {
			t.Fatal(err)
		}
		time.Sleep(gyroSetAfter[len(gyroSetAfter)-1] + time.Second)
		t.Logf("turn %+.0f°: heading indicator %.1f, compass %.1f, drift %.1f", turn, dg.Load(), compass.Load(), drift.Load())
		if math.Abs(drift.Load()) > 2 {
			t.Errorf("turn %+.0f°: gyro drift %.1f°, want 0", turn, drift.Load())
		}
	}
}

// TestLiveInstructorPause pauses the simulator and resumes it.
func TestLiveInstructorPause(t *testing.T) {
	if os.Getenv("FSHUB_LIVE_FLY") != "1" {
		t.Skip("pauses the simulator: set FSHUB_LIVE_FLY=1")
	}
	h := live(t)
	waitFor(t, 5*time.Second, "core data", func() bool { return h.GetCoreInstruments().Latitude != 0 })
	time.Sleep(time.Second) // the Pause event that says it is paused already
	was := h.Paused()
	t.Logf("paused at the start: %v", was)
	// toggle it, then put it back as it was
	for _, want := range []bool{!was, was} {
		if err := h.SetPaused(want); err != nil {
			t.Fatal(err)
		}
		waitFor(t, 3*time.Second, fmt.Sprintf("paused %v", want), func() bool { return h.Paused() == want })
		a := h.GetCoreInstruments()
		time.Sleep(time.Second)
		b := h.GetCoreInstruments()
		t.Logf("paused %v: lat %.6f -> %.6f", want, a.Latitude, b.Latitude)
		if moved := a.Latitude != b.Latitude || a.Longitude != b.Longitude; moved == want {
			t.Errorf("paused %v but the aircraft moved %v", want, moved)
		}
	}
}

// atomic64 is a float64 the watch callback writes and the test reads.
type atomic64 struct{ b atomic.Uint64 }

func (a *atomic64) Store(v float64) { a.b.Store(math.Float64bits(v)) }
func (a *atomic64) Load() float64   { return math.Float64frombits(a.b.Load()) }
