package msfs

import (
	"testing"

	"github.com/irai/fshub/simconnect"
)

func TestPeriodFor(t *testing.T) {
	tests := []struct {
		hz               float64
		period, interval uint32
	}{
		{0, simconnect.SIMOBJECT_PERIOD_NEVER, 0},
		{0.5, simconnect.SIMOBJECT_PERIOD_SECOND, 0},
		{1, simconnect.SIMOBJECT_PERIOD_SECOND, 0},
		{50, simconnect.SIMOBJECT_PERIOD_VISUAL_FRAME, 0},  // every frame
		{20, simconnect.SIMOBJECT_PERIOD_VISUAL_FRAME, 2},  // every 3rd
		{10, simconnect.SIMOBJECT_PERIOD_VISUAL_FRAME, 5},  // every 6th
		{5, simconnect.SIMOBJECT_PERIOD_VISUAL_FRAME, 11},  // every 12th
		{200, simconnect.SIMOBJECT_PERIOD_VISUAL_FRAME, 0}, // no faster than a frame
	}
	for _, tt := range tests {
		p, i := periodFor(tt.hz)
		if p != tt.period || i != tt.interval {
			t.Errorf("periodFor(%v) = %d, %d; want %d, %d", tt.hz, p, i, tt.period, tt.interval)
		}
	}
}
