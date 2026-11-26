package xplane

import (
	"testing"

	"github.com/irai/fshub/fs"
)

func TestDemandGroups(t *testing.T) {
	tests := map[string]string{
		varEngineRPM.name:         fs.GroupEngine,
		varEngineVacuum.name:      fs.GroupEngine,
		varAPHeadingDial.name:     fs.GroupAutopilot,
		varAircraftRadioCom1.name: fs.GroupRadio,
		varTransponderCode.name:   fs.GroupRadio,
		varNav1HdefDots.name:      fs.GroupNavigation,
		varHSISelector.name:       fs.GroupNavigation,
		varGroundSpeed.name:       "",
		varZuluTime.name:          "",
	}
	for name, want := range tests {
		if got := groupOf(name); got != want {
			t.Errorf("groupOf(%s) = %q, want %q", name, got, want)
		}
	}
	h := &XPlane12{}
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
