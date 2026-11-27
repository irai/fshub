package demo

import (
	"math"
	"testing"
	"time"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/geo"
)

func TestDemoFailures(t *testing.T) {
	s := New(Options{Start: geo.LatLon{Lat: -33.9, Lon: 151}, HeadingMag: 90, IASKt: 120, AltFt: 3500})
	step := func(sec int) {
		for i := 0; i < sec*10; i++ {
			s.Step(100 * time.Millisecond)
		}
	}
	for _, k := range []fs.FailureKey{{Name: fs.FailPitot}, {Name: fs.FailStatic}, {Name: fs.FailVacuum}, {Name: fs.FailElectrical}, {Name: fs.FailEngine, Index: 1}} {
		if err := s.SetFailure(k, true); err != nil {
			t.Fatal(k, err)
		}
	}
	if got := len(s.ActiveFailures()); got != 5 {
		t.Fatalf("%d active failures, want 5", got)
	}
	step(10)
	ci := s.GetCoreInstruments()
	// blocked pitot and static: the instruments are stuck at their values
	// when they failed, though the aircraft slows and descends
	if ci.IAS != 120 || ci.IndicatedAltitute != 3500 || ci.VSI != 0 {
		t.Errorf("IAS %.0f, altitude %.0f, VSI %.0f; want stuck at 120, 3500, 0", ci.IAS, ci.IndicatedAltitute, ci.VSI)
	}
	s.mu.Lock()
	ias, alt := s.ias, s.alt
	s.mu.Unlock()
	if ias > 80 || alt > 3500-100 {
		t.Errorf("engine out: true IAS %.0f, altitude %.0f; want slowing to 70 and descending", ias, alt)
	}
	e := s.GetEngines()[0]
	if e.FuelFlowGPH != 0 || e.Vacuum != 0 {
		t.Errorf("fuel flow %.1f, vacuum %.2f; want 0, 0", e.FuelFlowGPH, e.Vacuum)
	}
	if a, _ := s.Airframe(); a.BusVolts != 0 {
		t.Errorf("bus volts %.1f with the electrical system failed", a.BusVolts)
	}

	for _, k := range s.ActiveFailures() {
		s.SetFailure(k, false)
	}
	step(1)
	ci = s.GetCoreInstruments()
	if math.Abs(ci.IAS-ias) > 10 || ci.IndicatedAltitute == 3500 {
		t.Errorf("restored: IAS %.0f, altitude %.0f still stuck", ci.IAS, ci.IndicatedAltitute)
	}
	if err := s.SetFailure(fs.FailureKey{Name: fs.FailEngine, Index: 2}, true); err == nil {
		t.Error("engine 2 failed on a single-engine aircraft")
	}
}

func TestDemoSetPosition(t *testing.T) {
	s := New(Options{Start: geo.LatLon{Lat: -33.9, Lon: 151}, HeadingMag: 90, IASKt: 120, AltFt: 3500})
	s.SetPosition(fs.Position{Lat: -34.5, Lon: 150.5, AltFt: 6000, HeadingTrue: 200, IASKt: 0})
	ci := s.GetCoreInstruments()
	if ci.Latitude != -34.5 || ci.Longitude != 150.5 || ci.IndicatedAltitute != 6000 || ci.HeadingIndicatorTrue != 200 || ci.IAS != 120 {
		t.Fatalf("got %+v", ci)
	}
	// the autopilot holds the new altitude
	for i := 0; i < 50; i++ {
		s.Step(100 * time.Millisecond)
	}
	if ci := s.GetCoreInstruments(); ci.IndicatedAltitute != 6000 {
		t.Errorf("altitude %.0f after 5 s, want 6000 held", ci.IndicatedAltitute)
	}
}
