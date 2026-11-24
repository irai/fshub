package xplane

import (
	"math"
	"testing"
)

// TestTraffic: TCAS values arrive one RREF value at a time; targets past
// tcas_num_acf and empty slots are left out; velocity gives track, speed
// and vertical speed.
func TestTraffic(t *testing.T) {
	h := &XPlane12{}
	if _, ok := h.Traffic(); ok {
		t.Fatal("traffic before any value")
	}
	set := func(j, f int, v float32) {
		if !h.trafficRREF(varTCAS[j][f].id, v) {
			t.Fatalf("target %d field %d not a traffic dataref", j, f)
		}
	}
	h.trafficRREF(varTCASNum.id, 3) // the user and two targets
	// target 1: east at 100 kt (51.44 m/s), climbing 5.08 m/s (1000 fpm), 1000 m
	set(1, tfLat, -33.9)
	set(1, tfLon, 151.1)
	set(1, tfEle, 1000)
	set(1, tfVX, 51.44)
	set(1, tfVY, 5.08)
	set(1, tfVZ, 0)
	for i, ch := range "QFA1" {
		h.trafficRREF(varTCASID[1][i].id, float32(ch))
	}
	// target 2: north (-z), no name
	set(2, tfLat, -33.8)
	set(2, tfLon, 151.0)
	set(2, tfVZ, -60)
	// target 3 is past tcas_num_acf
	set(3, tfLat, -33.7)
	set(3, tfLon, 151.2)

	ts, ok := h.Traffic()
	if !ok || len(ts) != 2 {
		t.Fatalf("got %d targets (%v), want 2", len(ts), ok)
	}
	a := ts[0]
	if a.ID != "QFA1" || math.Abs(a.TrackTrue-90) > 0.5 || math.Abs(a.GSKt-100) > 0.5 ||
		math.Abs(a.VSFpm-1000) > 2 || math.Abs(a.AltFt-3281) > 1 {
		t.Fatalf("target 1 %+v", a)
	}
	if b := ts[1]; b.ID != "AI 2" || math.Abs(b.TrackTrue) > 0.5 && math.Abs(b.TrackTrue-360) > 0.5 {
		t.Fatalf("target 2 %+v", b)
	}
	if h.trafficRREF(varNumEngines.id, 1) {
		t.Fatal("a non-traffic dataref taken as traffic")
	}
}
