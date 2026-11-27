package msfs

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/irai/fshub/fs"
)

// SIMCONNECT_DATA_INITPOSITION: six doubles, then OnGround and Airspeed.
func TestEncodeInitPosition(t *testing.T) {
	b := encodeInitPosition(fs.Position{Lat: -33.9, Lon: 151.1, AltFt: 4500, HeadingTrue: 270, IASKt: 105.4})
	if len(b) != 56 {
		t.Fatalf("%d bytes, want 56", len(b))
	}
	f := func(i int) float64 { return math.Float64frombits(binary.LittleEndian.Uint64(b[i*8:])) }
	if f(0) != -33.9 || f(1) != 151.1 || f(2) != 4500 || f(3) != 0 || f(4) != 0 || f(5) != 270 {
		t.Errorf("doubles %v %v %v %v %v %v", f(0), f(1), f(2), f(3), f(4), f(5))
	}
	if g, s := binary.LittleEndian.Uint32(b[48:]), binary.LittleEndian.Uint32(b[52:]); g != 0 || s != 105 {
		t.Errorf("on ground %d, airspeed %d; want 0, 105", g, s)
	}
	keep := encodeInitPosition(fs.Position{})
	if s := int32(binary.LittleEndian.Uint32(keep[52:])); s != -2 {
		t.Errorf("airspeed %d with none given, want -2 (keep)", s)
	}
}
