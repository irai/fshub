package efbout

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"math"
	"testing"

	"github.com/irai/fshub/bus/labels"
)

// BECN matches a beacon captured from X-Plane 11.41 (xplane/xplane_test.go,
// host FB-CORSAIR): AvPlan finds the simulator by it.
func TestBECN(t *testing.T) {
	want, _ := hex.DecodeString("4245434e00" + "0102" + "01000000" + "b4bd0100" + "01000000" + "68bf" +
		hex.EncodeToString([]byte("FB-CORSAIR")) + "00" + "72bf")
	if got := BECN("FB-CORSAIR"); !bytes.Equal(got, want) {
		t.Fatalf("BECN\n got %x\nwant %x", got, want)
	}
}

// DATA20 carries latitude, longitude and altitude in X-Plane's layout.
func TestDATA20(t *testing.T) {
	b := DATA20(labels.GPSPositionRec{Lat: -33.9, Lon: 151, AltFt: 3500, Fix: true})
	if len(b) != 5+4+8*4 || string(b[:5]) != "DATA\x00" || binary.LittleEndian.Uint32(b[5:]) != 20 {
		t.Fatalf("header %x", b)
	}
	f := func(i int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(b[9+4*i:])) }
	if f(0) != -33.9 || f(1) != 151 || f(2) != 3500 {
		t.Fatalf("lat %v lon %v alt %v", f(0), f(1), f(2))
	}
}
