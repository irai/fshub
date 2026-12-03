package demo

import (
	"math"
	"testing"
	"time"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/link"
)

func newSim() *Sim {
	return New(Options{Start: geo.LatLon{Lat: -33.92, Lon: 150.99}, HeadingMag: 100, IASKt: 120, AltFt: 3500})
}

// fly steps the aircraft for d in 100 ms steps.
func fly(s *Sim, d time.Duration) {
	for t := time.Duration(0); t < d; t += 100 * time.Millisecond {
		s.Step(100 * time.Millisecond)
	}
}

func near(a, b, tol float64) bool { return math.Abs(geo.Norm180(a-b)) <= tol }

func TestHDGFliesTheBug(t *testing.T) {
	s := newSim()
	s.FSSet(fs.InstrumentHeadingBug, 0, 160)
	fly(s, 5*time.Second)
	if h := s.GetCoreInstruments().HeadingIndicator; !near(h, 100, 0.5) {
		t.Fatalf("turned with no lateral mode: heading %.1f", h)
	}
	s.FSSet(fs.AutopilotHeadingHold, 0, 1)
	fly(s, 10*time.Second) // standard rate: 30° in 10 s
	ci := s.GetCoreInstruments()
	if !near(ci.HeadingIndicator, 130, 1) || ci.RollDegrees <= 0 {
		t.Fatalf("after 10 s: heading %.1f roll %.1f, want 130 turning right", ci.HeadingIndicator, ci.RollDegrees)
	}
	fly(s, 15*time.Second)
	if h := s.GetCoreInstruments().HeadingIndicator; !near(h, 160, 0.5) {
		t.Fatalf("heading %.1f, want the bug 160", h)
	}
	if ap := s.GetAutopilot(); !ap.Master || !ap.HeadingHold || ap.HeadingLock != 160 {
		t.Fatalf("autopilot %+v", ap)
	}
	s.FSInc(fs.InstrumentHeadingBug, 0, -5)
	if ap := s.GetAutopilot(); ap.HeadingLock != 155 {
		t.Fatalf("bug after -5: %d", ap.HeadingLock)
	}
}

// NAV mode flies the GPS output the coupler writes: the course to steer
// plus an intercept toward the course line.
func TestNAVFliesTheGPSOutput(t *testing.T) {
	s := newSim()
	s.FSSet(fs.AutopilotNavHold, 0, 1)
	fly(s, 3*time.Second)
	if h := s.GetCoreInstruments().HeadingIndicator; !near(h, 100, 0.5) {
		t.Fatalf("NAV with no GPS output turned the aircraft: %.1f", h)
	}
	// on course 090 with 0.5 NM of cross-track to the right: intercept left
	s.SetGPSOutput(fs.GPSOutput{Active: true, DesiredTrackMag: 90, CourseToSteerMag: 90, CrossTrackNM: 0.5, CDIScaleNM: 1, ToFrom: "TO"})
	fly(s, 20*time.Second)
	want := 90 - 0.5*gainDegNM // 75, plus a little drift correction
	if h := s.GetCoreInstruments().HeadingIndicator; !near(h, want, 6) {
		t.Fatalf("heading %.1f, want about %.0f", h, want)
	}
	if n := s.GetNavigation(); n.Source != "GPS" || !n.CdiValid || n.CdiNeedle >= 0 || n.DesiredTrackMag != 90 {
		t.Fatalf("HSI %+v", n)
	}
	// HDG cancels NAV
	s.FSSet(fs.AutopilotHeadingHold, 0, 1)
	if ap := s.GetAutopilot(); ap.NavHold || !ap.HeadingHold {
		t.Fatalf("HDG did not replace NAV: %+v", ap)
	}
	s.ReleaseGPS()
	if n := s.GetNavigation(); n.CdiValid {
		t.Fatal("HSI still valid after the GPS was released")
	}
}

// The coupler's Auto check finds the demo takes the GPS output, so NAV
// mode follows the navigator directly (GPS override), as on MSFS.
func TestCouplerAcceptsTheDemoGPS(t *testing.T) {
	s := newSim()
	if err := s.SetGPSOutput(fs.GPSOutput{Active: true, NextIdent: "TEST", DesiredTrackMag: 190, CourseToSteerMag: 190,
		CrossTrackNM: 1, CDIScaleNM: 1, ToFrom: "TO"}); err != nil {
		t.Fatal(err)
	}
	if !link.SimGPSAccepted(s.GetNavigation(), 190) {
		t.Fatalf("Auto check would fail: %+v", s.GetNavigation())
	}
}

// The selected altitude and airspeed are targets: ALT holds the altitude
// it has, VS and FLC climb to the selected altitude and capture it, and
// only FLC flies the selected airspeed. The power (THROTTLE) sets the
// speed otherwise.
func TestAltitudeAndSpeed(t *testing.T) {
	s := newSim()
	for i := 0; i < 5; i++ {
		s.FSInc(fs.AutopilotAltitude, 0, 1)
	}
	if ap := s.GetAutopilot(); ap.AltitudeTarget != 4000 || !ap.AltitudeHold || ap.AltitudeLock != 3500 {
		t.Fatalf("selected altitude %+v", ap)
	}
	s.FSSet(fs.AutopilotAirspeed, 0, 150)
	fly(s, 10*time.Second)
	if ci := s.GetCoreInstruments(); ci.IndicatedAltitute != 3500 || ci.IAS != 120 {
		t.Fatalf("new selections moved the aircraft in ALT: %.0f ft, %.0f kt", ci.IndicatedAltitute, ci.IAS)
	}
	if ap := s.GetAutopilot(); ap.AirspeedTarget != 150 {
		t.Fatalf("selected airspeed %v", ap.AirspeedTarget)
	}

	// VS climbs at the selected rate and captures the selected altitude
	s.FSInc(fs.AutopilotVerticalSpeed, 0, 5)
	s.FSSet(fs.AutopilotVerticalSpeedHold, 0, 1)
	if ap := s.GetAutopilot(); !ap.VsHold || ap.AltitudeHold || !ap.AltitudeArm {
		t.Fatalf("VS: %+v", ap)
	}
	fly(s, 30*time.Second)
	if ci := s.GetCoreInstruments(); math.Abs(ci.IndicatedAltitute-3750) > 5 || ci.VSI != 500 {
		t.Fatalf("VS after 30 s: %.0f ft at %.0f fpm", ci.IndicatedAltitute, ci.VSI)
	}
	fly(s, 40*time.Second)
	ci := s.GetCoreInstruments()
	if ap := s.GetAutopilot(); ci.IndicatedAltitute != 4000 || ci.VSI != 0 || !ap.AltitudeHold || ap.VsHold {
		t.Fatalf("not captured at 4000: %.0f ft %.0f fpm, %+v", ci.IndicatedAltitute, ci.VSI, ap)
	}

	// FLC flies the selected airspeed to the selected altitude
	s.FSInc(fs.AutopilotAltitude, 0, -10)
	s.FSSet(fs.AutopilotFLC, 0, 1)
	fly(s, 2*time.Second)
	if ias := s.GetCoreInstruments().IAS; math.Abs(ias-130) > 0.5 {
		t.Fatalf("IAS %.1f after 2 s, want 130 (5 kt/s)", ias)
	}
	fly(s, 28*time.Second)
	if ci := s.GetCoreInstruments(); ci.IAS != 150 || ci.VSI != -climbFPM {
		t.Fatalf("FLC: %.0f kt at %.0f fpm, want 150 kt descending", ci.IAS, ci.VSI)
	}
	gs, _, _ := s.GroundVelocity()
	if gs < 140 || gs > 175 {
		t.Fatalf("ground speed %.0f at 150 KIAS, 3500 ft, 10 kt wind", gs)
	}
	fly(s, 40*time.Second)
	ci = s.GetCoreInstruments()
	if ap := s.GetAutopilot(); ci.IndicatedAltitute != 3000 || !ap.AltitudeHold || ap.FLC {
		t.Fatalf("FLC: %.0f ft, %+v", ci.IndicatedAltitute, ap)
	}
	// out of FLC the speed is the power's again
	fly(s, 10*time.Second)
	if ias := s.GetCoreInstruments().IAS; ias != 120 {
		t.Fatalf("IAS %.0f after FLC, want the power's 120", ias)
	}
	s.FSSet(fs.EngineThrottle, 1, 50)
	fly(s, 10*time.Second)
	if ias := s.GetCoreInstruments().IAS; ias != 150 {
		t.Fatalf("IAS %.0f at 50 %% throttle, want 150", ias)
	}

	// ALT off: the aircraft stays where it is, even when the selection moves
	s.FSSet(fs.AutopilotAltitudeHold, 0, 0)
	s.FSInc(fs.AutopilotAltitude, 0, 3)
	fly(s, 5*time.Second)
	if alt := s.GetCoreInstruments().IndicatedAltitute; alt != 3000 {
		t.Fatalf("climbed with ALT off: %.0f", alt)
	}
	// AP master off clears every mode
	s.FSSet(fs.AutopilotHeadingHold, 0, 1)
	s.FSSet(fs.AutopilotMaster, 0, 0)
	if ap := s.GetAutopilot(); ap.Master || ap.HeadingHold {
		t.Fatalf("modes left on: %+v", ap)
	}
}

// The demo has no autopilot of its own: while fshub's autopilot runs,
// AP_STATE is that autopilot's state, with the aircraft's own heading bug,
// selected altitude and VS selection. The test pilot never counts as an
// autopilot that fights the servos.
func TestShowsFshubAutopilot(t *testing.T) {
	s := newSim()
	s.FSSet(fs.InstrumentHeadingBug, 0, 200)
	s.FSSet(fs.AutopilotAltitude, 0, 6000)
	s.FSInc(fs.AutopilotVerticalSpeed, 0, 5)
	s.FSSet(fs.AutopilotHeadingHold, 0, 1) // the test pilot
	if cs, _ := s.ControlState(); cs.SimAPOn {
		t.Fatal("the test pilot counts as the simulator's autopilot")
	}
	s.ShowAutopilot(fs.Autopilot{Master: true, NavHold: true, AltitudeHold: true, HeadingLock: 1, AltitudeTarget: 2}, true)
	ap := s.GetAutopilot()
	if !ap.Master || !ap.NavHold || ap.HeadingHold || !ap.AltitudeHold {
		t.Fatalf("modes %+v, want the autopilot's (AP, NAV, ALT)", ap)
	}
	if ap.HeadingLock != 200 || ap.AltitudeTarget != 6000 || ap.VerticalHoldLock != 500 {
		t.Fatalf("bug %d, selected altitude %d, VS %d: want the aircraft's 200, 6000, 500", ap.HeadingLock, ap.AltitudeTarget, ap.VerticalHoldLock)
	}
	// the autopilot is off: AP_STATE says so, even with the test pilot on
	s.ShowAutopilot(fs.Autopilot{}, true)
	if ap := s.GetAutopilot(); ap.Master || ap.HeadingHold {
		t.Fatalf("autopilot off, AP_STATE %+v", ap)
	}
	// no flight control system: the test pilot's modes again
	s.ShowAutopilot(fs.Autopilot{}, false)
	if ap := s.GetAutopilot(); !ap.Master || !ap.HeadingHold {
		t.Fatalf("no autopilot, AP_STATE %+v, want the test pilot's HDG", ap)
	}
}

func TestMovesWithTheWind(t *testing.T) {
	s := newSim()
	start := s.GetCoreInstruments()
	fly(s, 60*time.Second)
	end := s.GetCoreInstruments()
	d := geo.Distance(geo.LatLon{Lat: start.Latitude, Lon: start.Longitude}, geo.LatLon{Lat: end.Latitude, Lon: end.Longitude})
	gs, trk, _ := s.GroundVelocity()
	if math.Abs(d-gs/60) > 0.05 {
		t.Fatalf("moved %.2f NM in a minute at %.0f kt", d, gs)
	}
	// wind from 300 on a 100° heading pushes the track right of the heading
	if drift := geo.Norm180(trk - end.HeadingIndicatorTrue); drift <= 0 {
		t.Fatalf("drift %.1f°, want positive", drift)
	}
}

// The throttle closed (the flight test panel's slider at the bottom) slows
// the aircraft down and stops it where it is, wind or not; a little
// throttle starts it again at the slowest flying speed.
func TestStop(t *testing.T) {
	s := newSim()
	s.FSSet(fs.EngineThrottle, 1, 0)
	fly(s, 30*time.Second) // 120 kt at 5 kt/s
	if ias := s.GetCoreInstruments().IAS; ias != 0 {
		t.Fatalf("IAS %.0f after slowing, want 0", ias)
	}
	start := s.GetCoreInstruments()
	s.FSInc(fs.AutopilotAltitude, 0, 10) // a climb selected while stopped
	fly(s, 60*time.Second)
	end := s.GetCoreInstruments()
	if d := geo.Distance(geo.LatLon{Lat: start.Latitude, Lon: start.Longitude}, geo.LatLon{Lat: end.Latitude, Lon: end.Longitude}); d > 1e-6 {
		t.Fatalf("stopped aircraft moved %.3f NM", d)
	}
	if gs, _, _ := s.GroundVelocity(); gs != 0 || end.IndicatedAltitute != start.IndicatedAltitute || end.VSI != 0 {
		t.Fatalf("stopped: GS %.1f, altitude %.0f -> %.0f, VS %.0f", gs, start.IndicatedAltitute, end.IndicatedAltitute, end.VSI)
	}
	s.FSSet(fs.EngineThrottle, 1, 1)
	fly(s, 10*time.Second)
	if ias := s.GetCoreInstruments().IAS; ias != minIAS {
		t.Fatalf("a little throttle from stopped: %.0f kt, want %v", ias, minIAS)
	}
}

func TestTransponder(t *testing.T) {
	s := newSim()
	s.FSSet(fs.Transponder, 1, 452)
	s.FSSetString(fs.TransponderState, 1, fs.TransponderStateAlt)
	if r := s.GetRadio(); r.Transponder != "0452" || r.TransponderState != fs.TransponderStateAlt {
		t.Fatalf("radio %+v", r)
	}
}

func TestListenAndServeEndsOnClose(t *testing.T) {
	s := newSim()
	done := make(chan error)
	go func() { done <- s.ListenAndServe() }()
	time.Sleep(120 * time.Millisecond)
	s.Close()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("ListenAndServe did not end")
	}
}

// TestCOM1: the demo's COM 1 steps and swaps as the simulators do.
func TestCOM1(t *testing.T) {
	s := newSim()
	s.FSInc(fs.ComRadioFreqWhole, 1, 3)   // 124.500
	s.FSInc(fs.ComRadioFreqFract, 1, -21) // 124.975: the channel wraps in the MHz
	if r := s.GetRadio(); r.Com1StandbyFreq != "124.975" {
		t.Fatalf("standby %s, want 124.975", r.Com1StandbyFreq)
	}
	s.FSInc(fs.ComRadioFreqWhole, 1, 12) // 136.975; one more wraps to 118
	s.FSInc(fs.ComRadioFreqWhole, 1, 1)
	if r := s.GetRadio(); r.Com1StandbyFreq != "118.975" {
		t.Fatalf("standby %s, want 118.975", r.Com1StandbyFreq)
	}
	s.FSSet(fs.ComRadioStandbySet, 1, 119905) // a direct set, any spacing
	if r := s.GetRadio(); r.Com1StandbyFreq != "119.905" {
		t.Fatalf("direct set: standby %s", r.Com1StandbyFreq)
	}
	s.FSSet(fs.ComRadioStandbySet, 1, 118975)
	s.FSSet(fs.ComRadioStandbySwap, 1, 1)
	if r := s.GetRadio(); r.Com1ActiveFreq != "118.975" || r.Com1StandbyFreq != "118.100" {
		t.Fatalf("after swap %s / %s", r.Com1ActiveFreq, r.Com1StandbyFreq)
	}
}
