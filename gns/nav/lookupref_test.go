package nav

import (
	"testing"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// The reference for duplicate idents: nothing, the plan, the position, and
// the last position once it is lost.
func TestLookupRef(t *testing.T) {
	e := New()
	want := func(step string, p geo.LatLon) {
		t.Helper()
		if got := e.LookupRef(); got != p {
			t.Errorf("%s: %v, want %v", step, got, p)
		}
	}
	want("nothing known", geo.LatLon{})
	db := navdb.Demo()
	e.ActivatePlan(&FlightPlan{Waypoints: []*navdb.Waypoint{wpt(db, "YSBK"), wpt(db, "YSCB")}})
	e.Update(State{})
	want("plan", wpt(db, "YSCB").Pos)
	here := geo.LatLon{Lat: -33.9, Lon: 151}
	e.Update(State{Valid: true, Pos: here})
	want("position", here)
	e.Update(State{})
	want("position lost", here)
}
