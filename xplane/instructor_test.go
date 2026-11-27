package xplane

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/irai/fshub/fs"
)

// VEHX: "VEHX\0", aircraft index, lat, lon, elevation (m) as doubles, then
// heading, pitch and roll as floats.
func TestEncodeVEHX(t *testing.T) {
	b := encodeVEHX(fs.Position{Lat: -33.9, Lon: 151.1, AltFt: 1000, HeadingTrue: 90})
	if len(b) != 45 || string(b[:5]) != "VEHX\x00" || binary.LittleEndian.Uint32(b[5:]) != 0 {
		t.Fatalf("header % x", b[:9])
	}
	d := func(o int) float64 { return math.Float64frombits(binary.LittleEndian.Uint64(b[o:])) }
	if d(9) != -33.9 || d(17) != 151.1 || math.Abs(d(25)-304.8) > 1e-9 {
		t.Errorf("lat %v lon %v ele %v", d(9), d(17), d(25))
	}
	if h := math.Float32frombits(binary.LittleEndian.Uint32(b[33:])); h != 90 {
		t.Errorf("heading %v", h)
	}
}

// A failure dataref read back over RREF shows as active at 6 and clears
// otherwise; non-failure ids are left alone.
func TestFailureDatarefs(t *testing.T) {
	h := &XPlane12{}
	if !h.failureValue(varFailEngine[1].id, failNow) || !h.failureValue(varFailPitot.id, failNow) {
		t.Fatal("failure datarefs not recognised")
	}
	if h.failureValue(varOnGround.id, 1) {
		t.Fatal("a non-failure dataref taken as a failure")
	}
	got := h.ActiveFailures()
	if len(got) != 2 || got[0] != (fs.FailureKey{Name: fs.FailEngine, Index: 2}) || got[1] != (fs.FailureKey{Name: fs.FailPitot}) {
		t.Fatalf("active %v", got)
	}
	h.failureValue(varFailPitot.id, failWorking)
	if got := h.ActiveFailures(); len(got) != 1 {
		t.Fatalf("active %v after the pitot cleared", got)
	}
	if _, err := failureRef(fs.FailureKey{Name: fs.FailEngine, Index: 5}); err == nil {
		t.Error("engine 5 accepted")
	}
}
