package xplane

import (
	"encoding/binary"
	"math"
	"testing"
)

// The probe takes only X-Plane's version as proof it is running: fshub's
// own X-Plane UDP facade answers 0 for the version dataref, and a stale
// stream on another index doesn't count.
func TestProbeVersion(t *testing.T) {
	rref := func(pairs ...any) []byte {
		b := []byte("RREF,")
		for i := 0; i < len(pairs); i += 2 {
			b = binary.LittleEndian.AppendUint32(b, uint32(pairs[i].(int32)))
			b = binary.LittleEndian.AppendUint32(b, math.Float32bits(pairs[i+1].(float32)))
		}
		return b
	}
	tests := []struct {
		name string
		b    []byte
		want bool
	}{
		{"x-plane", rref(probeID, float32(120400)), true},
		{"facade answers 0", rref(probeID, float32(0)), false},
		{"stale stream", rref(int32(1), float32(5)), false},
		{"among others", rref(int32(3), float32(1), probeID, float32(120400)), true},
		{"short", []byte("RREF,\x01"), false},
	}
	for _, tt := range tests {
		if got := probeVersion(tt.b, probeID) > 0; got != tt.want {
			t.Errorf("%s: got %v", tt.name, got)
		}
	}
}
