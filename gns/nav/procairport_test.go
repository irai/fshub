package nav

import (
	"testing"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

func TestProcAirport(t *testing.T) {
	apt := func(id string, lat float64) *navdb.Waypoint {
		return &navdb.Waypoint{Ident: id, Kind: navdb.Airport, Pos: geo.LatLon{Lat: lat, Lon: 151}}
	}
	dep, dst, near := apt("DEPA", -34), apt("DSTA", -33), apt("NEAR", -34.1)
	fix := &navdb.Waypoint{Ident: "FIX", Kind: navdb.Intersection, Pos: geo.LatLon{Lat: -33.5, Lon: 151}}
	name := func(w *navdb.Waypoint) string {
		if w == nil {
			return "nil"
		}
		return w.Ident
	}
	check := func(what string, got *navdb.Waypoint, want string) {
		t.Helper()
		if name(got) != want {
			t.Errorf("%s: %s, want %s", what, name(got), want)
		}
	}

	e := New()
	check("no plan, departure", e.ProcAirport(navdb.Departure, near), "NEAR")
	check("no plan, approach", e.ProcAirport(navdb.Approach, near), "NEAR")
	check("no plan, nothing near", e.ProcAirport(navdb.Approach, nil), "nil")

	e.SetPlan(&FlightPlan{Waypoints: []*navdb.Waypoint{dep, fix, dst}})
	check("plan, departure", e.ProcAirport(navdb.Departure, near), "DEPA")
	check("plan, arrival", e.ProcAirport(navdb.Arrival, near), "DSTA")
	check("plan, approach", e.ProcAirport(navdb.Approach, near), "DSTA")

	e.SetPlan(&FlightPlan{Waypoints: []*navdb.Waypoint{dep, fix}})
	check("plan ending at a fix, approach", e.ProcAirport(navdb.Approach, near), "NEAR")

	// trainer: parked at YSBK going direct to YSCN offers YSBK departures
	// and YSCN approaches
	e.SetPlan(nil)
	e.DirectTo(dst)
	check("direct-to, approach", e.ProcAirport(navdb.Approach, near), "DSTA")
	check("direct-to, departure", e.ProcAirport(navdb.Departure, near), "NEAR")
}
