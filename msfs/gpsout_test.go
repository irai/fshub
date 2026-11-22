package msfs

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/irai/fshub/fs"
)

func TestEncodeGPSOutput(t *testing.T) {
	b := encodeGPSOutput(fs.GPSOutput{Active: true, DesiredTrackMag: 233, BearingMag: 232, DistanceNM: 16.5,
		CrossTrackNM: -0.25, CourseToSteerMag: 230, TrackErrorDeg: 3})
	if len(b) != 8*len(gpsOutputVars) {
		t.Fatalf("%d bytes for %d vars", len(b), len(gpsOutputVars))
	}
	const r = math.Pi / 180
	want := []float64{1, 1, 233 * r, 232 * r, 16.5 * 1852, -0.25 * 1852, 230 * r, 3 * r}
	for i, w := range want {
		if got := math.Float64frombits(binary.LittleEndian.Uint64(b[i*8:])); math.Abs(got-w) > 1e-9 {
			t.Errorf("%s = %v, want %v", gpsOutputVars[i].Name, got, w)
		}
	}
	if gpsOutputVars[0].Name != "GPS OVERRIDDEN" {
		t.Fatal("GPS OVERRIDDEN must be written first")
	}
}
