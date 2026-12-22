package nav

import (
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// Parked past the first legs of a plan (at the airport the route leaves
// from), the plan does not sequence: entering it one waypoint at a time
// keeps the first leg active, and Activate Leg stays (user report
// 2026-12-07: the last leg entered became active, and Activate Leg on the
// GTN 635 was undone). Taking off does not change that (2026-12-22).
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
	s.GSKt = 100 // airborne, still past C
	e.Update(s)
	if got := e.ActiveIndex(); got != 2 {
		t.Fatalf("airborne past C: active %d, want 2, the leg the pilot activated", got)
	}
	// back before C, then past it: the leg was flown, so on to C to D
	s.Pos.Lon = 0.15
	e.Update(s)
	s.Pos.Lon = 0.21
	e.Update(s)
	if got := e.ActiveIndex(); got != 3 {
		t.Fatalf("flown past C: active %d, want 3", got)
	}
}

// A plan entered in the air, or parked and then flown, stays on its first
// leg when the aircraft is already past the first legs, also on a partner
// that loads each edit, and with turns to anticipate.
func TestNewPlanStaysOnTheFirstLeg(t *testing.T) {
	ws := []*navdb.Waypoint{
		{Ident: "A", Pos: geo.LatLon{Lat: 0, Lon: 0}},
		{Ident: "B", Pos: geo.LatLon{Lat: 0.05, Lon: 0.1}},
		{Ident: "C", Pos: geo.LatLon{Lat: 0, Lon: 0.2}},
		{Ident: "D", Pos: geo.LatLon{Lat: 0.3, Lon: 0.2}},
	}
	for _, entryKt := range []float64{0, 100} {
		s := State{Valid: true, Pos: geo.LatLon{Lat: 0, Lon: 0.5}, TrackTrue: 90, GSKt: entryKt, Time: time.Unix(0, 0)}
		e, partner := New(), New()
		step := func() {
			s.Time = s.Time.Add(time.Second)
			e.Update(s)
			partner.Update(s)
		}
		for i, w := range ws {
			e.InsertWaypoint(i, w)
			partner.Load(Resolve(e.Share().WithoutLegs(), navdb.Demo(), nil))
			for range 3 {
				step()
			}
			if e.DirectTarget() != nil || partner.DirectTarget() != nil {
				t.Errorf("%d waypoints entered: direct-to %v, partner %v, want none", i+1, e.DirectTarget(), partner.DirectTarget())
			}
		}
		s.GSKt = 100
		for range 60 {
			s.Pos = geo.Destination(s.Pos, 90, 100.0/3600)
			step()
		}
		if a, b := e.ActiveIndex(), partner.ActiveIndex(); a != 1 || b != 1 {
			t.Errorf("plan entered at %v kt: active %d, partner %d, want 1 (A to B)", entryKt, a, b)
		}
		if sol := e.Solution(); sol.ToIdent != "B" || sol.ToFrom != "FROM" || sol.Alert != "" {
			t.Errorf("plan entered at %v kt: to %s %s, alert %q; want B, FROM and no alert", entryKt, sol.ToIdent, sol.ToFrom, sol.Alert)
		}
	}
}
