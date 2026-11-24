package msfs

import (
	"encoding/binary"
	"math"
	"testing"
)

// The ground velocity fields follow KOHLSMAN (an INT32) in the core
// instruments block; track comes from the world velocity vector.
func TestVarsToGroundVelocity(t *testing.T) {
	block := func(gs, east, north float64) []byte {
		b := make([]byte, 108)
		binary.LittleEndian.PutUint64(b[84:], math.Float64bits(gs))
		binary.LittleEndian.PutUint64(b[92:], math.Float64bits(east))
		binary.LittleEndian.PutUint64(b[100:], math.Float64bits(north))
		return b
	}
	tests := []struct {
		name        string
		gs, e, n    float64
		prev        groundVelocity
		wantGS, trk float64
	}{
		{"north", 120, 0, 200, groundVelocity{}, 120, 0},
		{"east", 120, 200, 0, groundVelocity{}, 120, 90},
		{"south west", 120, -100, -100, groundVelocity{}, 120, 225},
		{"west north west", 122, -195.6, 57.4, groundVelocity{}, 122, 286.35},
		{"stopped keeps track", 0.5, 1, -1, groundVelocity{trackTrue: 288}, 0.5, 288},
	}
	for _, tt := range tests {
		g, ok := varsToGroundVelocity(block(tt.gs, tt.e, tt.n), tt.prev)
		if !ok {
			t.Fatalf("%s: not ok", tt.name)
		}
		if g.gsKt != tt.wantGS || math.Abs(g.trackTrue-tt.trk) > 0.05 {
			t.Errorf("%s: got %.2f kt %.2f°, want %.2f kt %.2f°", tt.name, g.gsKt, g.trackTrue, tt.wantGS, tt.trk)
		}
	}
	if _, ok := varsToGroundVelocity(make([]byte, 84), groundVelocity{}); ok {
		t.Error("short block accepted")
	}
}
