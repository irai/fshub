package navdb

import (
	"math"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
)

// TestFindOrFetch: an airport the database lacks (YBTH on the demo data)
// comes from the procedure source once, is added to the database, and is
// found by later lookups and nearest searches.
func TestFindOrFetch(t *testing.T) {
	db := Demo()
	ybth := geo.LatLon{Lat: -33.4068, Lon: 149.6512}
	var calls atomic.Int32
	procs := NewFetchProcDB(func(ident string) (func() *AirportProcs, error) {
		calls.Add(1)
		if ident != "YBTH" {
			return nil, nil // unknown to the simulator
		}
		return func() *AirportProcs {
			w := db.Match(ident, Airport, "", ybth, 12)
			w.Name = "BATHURST"
			return NewAirportProcs(w, 12, nil)
		}, nil
	}, time.Second, nil)

	if l := db.FindOrFetch("YBTH", ybth, nil); len(l) != 0 {
		t.Fatalf("no source: got %v", l)
	}
	l := db.FindOrFetch("ybth", ybth, procs)
	if len(l) != 1 || l[0].Ident != "YBTH" || l[0].Kind != Airport || l[0].Name != "BATHURST" {
		t.Fatalf("fetched %+v", l)
	}
	if f := db.Find("YBTH", ybth); len(f) != 1 || f[0] != l[0] {
		t.Fatalf("not added: %v", f)
	}
	if n := db.Nearest(ybth, Airport, 1, 5, nil); len(n) != 1 || n[0].W != l[0] {
		t.Fatalf("nearest %v", n)
	}
	if l2 := db.FindOrFetch("YBTH", ybth, procs); len(l2) != 1 || l2[0] != l[0] || calls.Load() != 1 {
		t.Fatalf("second lookup: %v, %d fetches", l2, calls.Load())
	}

	// in the database: no fetch; unknown or too short: nil
	if l := db.FindOrFetch("YSSY", ybth, procs); len(l) != 1 || calls.Load() != 1 {
		t.Fatalf("YSSY: %v, %d fetches", l, calls.Load())
	}
	if l := db.FindOrFetch("ZZZZ", ybth, procs); len(l) != 0 {
		t.Fatalf("unknown: %v", l)
	}
	if l := db.FindOrFetch("SY", ybth, procs); len(l) != 1 || l[0].Kind != VOR {
		t.Fatalf("SY: %v", l)
	}
	if calls.Load() != 2 { // YBTH, ZZZZ
		t.Fatalf("%d fetches", calls.Load())
	}
}

// TestAddAirportConcurrent: navigators sharing one database add the same
// fetched airport at once, while others read; one waypoint results.
func TestAddAirportConcurrent(t *testing.T) {
	db := Demo()
	p := geo.LatLon{Lat: -33.4, Lon: 149.65}
	var wg sync.WaitGroup
	got := make([]*Waypoint, 8)
	for i := range got {
		wg.Add(2)
		go func() {
			defer wg.Done()
			got[i] = db.AddAirport(&Waypoint{Ident: "YBTH", Kind: Airport, Pos: p, MagVar: math.NaN()})
		}()
		go func() {
			defer wg.Done()
			db.SpellNFind("YB")
			db.Nearest(p, Airport, 5, 100, nil)
		}()
	}
	wg.Wait()
	for _, w := range got {
		if w != got[0] {
			t.Fatal("AddAirport returned different waypoints")
		}
	}
	if l := db.Find("YBTH", p); len(l) != 1 {
		t.Fatalf("%d YBTH waypoints", len(l))
	}
}
