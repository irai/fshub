package nav

import (
	"testing"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// TestDrawFrom: the maps draw the active and upcoming legs, not the legs
// already flown (Garmin PG 190-03123-01, Flight Plan Navigation
// Indications). Direct to a waypoint of the plan, the legs to it are
// replaced by the direct-to course; direct to a waypoint off the plan, the
// whole plan is still ahead.
func TestDrawFrom(t *testing.T) {
	var fp FlightPlan
	for i, id := range []string{"A", "B", "C", "D"} {
		fp.Waypoints = append(fp.Waypoints, &navdb.Waypoint{Ident: id, Pos: geo.LatLon{Lat: -34 + float64(i)*0.3, Lon: 150}})
	}
	e := New()
	if got := e.DrawFrom(); got != 1 {
		t.Errorf("no plan: %d, want 1", got)
	}
	e.ActivatePlan(&fp)
	if got := e.DrawFrom(); got != 1 {
		t.Errorf("first leg active: from %d, want 1", got)
	}
	e.ActivateLeg(3) // C to D: A-B and B-C are behind
	if got := e.DrawFrom(); got != 3 {
		t.Errorf("leg to D active: from %d, want 3", got)
	}
	e.DirectTo(fp.Waypoints[2]) // direct C: only C-D is still a plan leg to fly
	if got := e.DrawFrom(); got != 3 {
		t.Errorf("direct to C: from %d, want 3 (the leg after C)", got)
	}
	e.DirectTo(&navdb.Waypoint{Ident: "OFF", Pos: geo.LatLon{Lat: -35, Lon: 151}})
	if got := e.DrawFrom(); got != 1 {
		t.Errorf("direct off the plan: from %d, want every leg", got)
	}
}
