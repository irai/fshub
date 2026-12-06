package nav

import (
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// Parked past the first legs of a plan (at the airport the route leaves
// from), the plan does not sequence: entering it one waypoint at a time
// keeps the first leg active, and Activate Leg stays. Once the aircraft
// flies, it sequences as before (user report 2026-12-07: the last leg
// entered became active, and Activate Leg on the GTN 635 was undone).
func TestNoSequencingOnTheGround(t *testing.T) {
	// A, B, C east along the equator, D north of C; the aircraft east of C
	ws := []*navdb.Waypoint{
		{Ident: "A", Pos: geo.LatLon{Lat: 0, Lon: 0}},
		{Ident: "B", Pos: geo.LatLon{Lat: 0, Lon: 0.1}},
		{Ident: "C", Pos: geo.LatLon{Lat: 0, Lon: 0.2}},
		{Ident: "D", Pos: geo.LatLon{Lat: 0.3, Lon: 0.2}},
	}
	s := State{Valid: true, Pos: geo.LatLon{Lat: 0, Lon: 0.5}, TrackTrue: 90, Time: time.Unix(0, 0)}
	e := New()
	for i, w := range ws {
		e.InsertWaypoint(i, w)
		for range 3 {
			e.Update(s)
			s.Time = s.Time.Add(time.Second)
		}
	}
	if got := e.ActiveIndex(); got != 1 {
		t.Fatalf("stopped, plan entered: active %d, want 1 (A to B)", got)
	}
	for _, gs := range []float64{0, 5, 20} { // stopped, then taxiing
		s.GSKt = gs
		e.ActivateLeg(2)
		e.Update(s)
		if got := e.ActiveIndex(); got != 2 {
			t.Fatalf("Activate Leg B to C at %v kt: active %d, want 2", gs, got)
		}
	}
	s.GSKt = 100 // flying: past C, so on to C to D
	e.Update(s)
	if got := e.ActiveIndex(); got != 3 {
		t.Fatalf("flying past C: active %d, want 3", got)
	}
}
