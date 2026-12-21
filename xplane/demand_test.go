package xplane

import (
	"math"
	"testing"

	"github.com/irai/fshub/fs"
)

// The variation is east positive, from X-Plane's headings (live values at
// Sydney: true 124.03, magnetic 111.24, 12.8°E).
func TestMagVar(t *testing.T) {
	for _, tt := range []struct{ tru, mag, want float64 }{
		{124.03, 111.24, 12.79},
		{5, 355, 10},   // across north
		{350, 10, -20}, // west
	} {
		if got := xplaneMagVar(tt.tru, tt.mag); math.Abs(got-tt.want) > 0.01 {
			t.Errorf("xplaneMagVar(%v, %v) = %v, want %v", tt.tru, tt.mag, got, tt.want)
		}
	}
	if got := xplaneTrueToMag(318.36, xplaneMagVar(124.03, 111.24)); math.Abs(got-305.57) > 0.01 {
		t.Errorf("true track 318.36 is magnetic %v, want 305.57", got)
	}
}

func TestDemandGroups(t *testing.T) {
	tests := map[string]string{
		varEngine[0][efRPM].name:  fs.GroupEngine,
		varEngine[3][efEGTC].name: fs.GroupEngine,
		varGearDeploy[1].name:     fs.GroupGear,
		varGearType[0].name:       fs.GroupGear,
		varGearRetract.name:       fs.GroupGear,
		varPitch.name:             fs.GroupCore,
		varAltitude.name:          fs.GroupCore,
		varEngineVacuum.name:      fs.GroupEngine,
		varAPHeadingDial.name:     fs.GroupAutopilot,
		varAircraftRadioCom1.name: fs.GroupRadio,
		varTransponderCode.name:   fs.GroupRadio,
		varNav1HdefDots.name:      fs.GroupNavigation,
		varHSISelector.name:       fs.GroupNavigation,
		varGroundSpeed.name:       fs.GroupCore,
		varZuluTime.name:          "",
	}
	for name, want := range tests {
		if got := groupOf(name); got != want {
			t.Errorf("groupOf(%s) = %q, want %q", name, got, want)
		}
	}
	h := &XPlane12{}
	varEngineRPM := varEngine[1][efRPM]
	h.SetDemand(fs.GroupEngine, 0) // no connection yet: only remembered
	if f := h.freqOf(varEngineRPM); f != 1 {
		t.Errorf("engine RPM at %d Hz with no demand, want 1", f)
	}
	if f := h.freqOf(varAPHeadingDial); f != varAPHeadingDial.freq {
		t.Errorf("autopilot dial at %d Hz, want its own %d", f, varAPHeadingDial.freq)
	}
	h.SetDemand(fs.GroupEngine, 5)
	if f := h.freqOf(varEngineRPM); f != varEngineRPM.freq {
		t.Errorf("engine RPM at %d Hz with demand, want %d", f, varEngineRPM.freq)
	}
}
