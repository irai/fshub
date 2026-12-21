package msfs

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/simconnect"
)

// trafficBytes lays out one object as trafficVars defines it.
func trafficBytes(id string, lat, lon, alt, hdg, gs, vs float64, ground bool) []byte {
	b := make([]byte, trafficLen)
	copy(b[0:32], id)
	for i, v := range []float64{lat, lon, alt, hdg, gs, vs} {
		binary.LittleEndian.PutUint64(b[32+i*8:], math.Float64bits(v))
	}
	if ground {
		binary.LittleEndian.PutUint32(b[80:], 1)
	}
	return b
}

// TestTrafficBatches: the list is complete when the last numbered entry
// arrives; the user's own aircraft is left out; an empty reply clears it.
func TestTrafficBatches(t *testing.T) {
	s := &FS2020{}
	tr := &s.traffic
	tr.reqs, tr.partial, tr.done, tr.types = map[uint32]bool{}, map[uint32][]fs.TrafficTarget{}, map[uint32][]fs.TrafficTarget{}, map[uint32]uint32{}
	user := fs.CoreInstruments{Latitude: -33.9, Longitude: 151.0, IndicatedAltitute: 2200, GPSAltitude: 3000}
	tr.reqs[7], tr.types[7] = true, simconnect.SIMOBJECT_TYPE_AIRCRAFT

	obj := func(n, of uint32) simconnect.RecvSimObjectData {
		return simconnect.RecvSimObjectData{RequestID: 7, ObjectID: 100 + n, EntryNumber: n, OutOf: of}
	}
	s.trafficData(obj(1, 3), trafficBytes("", -33.9, 151.0, 3050, 90, 120, 0, false), user) // the user
	s.trafficData(obj(2, 3), trafficBytes("VH-AAA", -33.95, 151.05, 4000, 180, 140, -500, false), user)
	if _, ok := s.Traffic(); ok {
		t.Fatal("list reported before the last entry")
	}
	s.trafficData(obj(3, 3), trafficBytes("", -33.8, 151.1, 0, 270, 0, 0, true), user)
	ts, ok := s.Traffic()
	if !ok || len(ts) != 2 {
		t.Fatalf("got %d targets (%v), want 2", len(ts), ok)
	}
	if ts[0].ID != "VH-AAA" || ts[0].VSFpm != -500 || ts[0].TrackTrue != 180 {
		t.Fatalf("first target %+v", ts[0])
	}
	if ts[1].ID != "AI 103" || !ts[1].OnGround {
		t.Fatalf("unnamed target %+v", ts[1])
	}
	// next round: nothing in range
	tr.reqs[8], tr.types[8] = true, simconnect.SIMOBJECT_TYPE_AIRCRAFT
	s.trafficData(simconnect.RecvSimObjectData{RequestID: 8, OutOf: 0}, nil, user)
	if ts, ok := s.Traffic(); !ok || len(ts) != 0 {
		t.Fatalf("after an empty reply: %d targets (%v)", len(ts), ok)
	}
}
