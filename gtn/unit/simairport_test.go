package unit

import (
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// TestFlightPlanSimAirport: an airport the database lacks (YBTH, Bathurst,
// is not in the demo data) is taken from the simulator's navigation
// database when its ident is entered, as the pilot expects of an airport the
// simulator has.
func TestFlightPlanSimAirport(t *testing.T) {
	u := newTestUnit(t)
	ybth := geo.LatLon{Lat: -33.4068, Lon: 149.6512}
	u.Procs = navdb.NewFetchProcDB(func(ident string) (func() *navdb.AirportProcs, error) {
		if ident != "YBTH" {
			return nil, nil
		}
		return func() *navdb.AirportProcs {
			w := u.DB.Match(ident, navdb.Airport, "", ybth, 12)
			w.Name = "BATHURST"
			return navdb.NewAirportProcs(w, 12, nil)
		}, nil
	}, time.Second, nil)

	tapTile(u, 1, 1)
	for _, id := range []string{"YSBK", "YBTH"} {
		u.Touch(fplRow.Min.X+50, fplRow.Min.Y+fplPitch*len(planIdents(u))+20)
		if u.Page() != "Waypoint Identifier" {
			t.Fatalf("Add Waypoint shows %q", u.Page())
		}
		typeIdent(t, u, id)
		u.Press(KeyPush)
	}
	fp := u.Nav.Plan()
	if fp == nil || len(fp.Waypoints) != 2 || fp.Waypoints[1].Ident != "YBTH" || fp.Waypoints[1].Kind != navdb.Airport {
		t.Fatalf("plan %v", planIdents(u))
	}
	if l := u.DB.Find("YBTH", ybth); len(l) != 1 || l[0] != fp.Waypoints[1] {
		t.Fatal("YBTH not added to the database")
	}
	shot(t, u, "fpl-sim-airport")
}
