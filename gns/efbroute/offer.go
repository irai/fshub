package efbroute

import (
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/msfs/bridge"
)

// Received decides what a navigator does with route r sent by the EFB.
// query is true for the EFB's current route fetched on connection, which is
// only offered when the navigator has no flight plan (active is nil or
// empty). A route equal to the active plan (the navigator's own plan coming
// back) and an empty route are ignored. It returns the import to offer the
// pilot, or nil, and messages for the pilot when the route could not be
// used. It may wait for airport procedures from the simulator (procs).
func Received(r bridge.Route, query bool, active *nav.FlightPlan, db *navdb.DB, procs *navdb.ProcDB, pos geo.LatLon) (*Import, []string) {
	if active != nil && len(active.Waypoints) > 0 {
		if query || Key(FromPlan(active)) == Key(r) {
			return nil, nil
		}
	}
	if len(r.Legs) == 0 && r.DepartureAirport.IsZero() && r.DestinationAirport.IsZero() {
		return nil, nil // empty EFB route
	}
	imp := ToPlan(r, db, procs, pos)
	if len(imp.Plan.Waypoints) == 0 {
		return nil, append(imp.Notes, "EFB flight plan not usable")
	}
	return &imp, nil
}

// Requested is the answer to the EFB's "Sync Route From Avionics": the
// active plan as a route, or false without one, so the aircraft's own
// avionics can answer instead.
func Requested(active *nav.FlightPlan) (bridge.Route, bool) {
	if active == nil || len(active.Waypoints) == 0 {
		return bridge.Route{}, false
	}
	return FromPlan(active), true
}
