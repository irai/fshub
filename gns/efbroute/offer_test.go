package efbroute

import (
	"testing"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/msfs/bridge"
)

func TestReceivedAndRequested(t *testing.T) {
	db := navdb.Demo()
	here := geo.LatLon{Lat: -33.97, Lon: 150.99}
	fp := &nav.FlightPlan{}
	for _, id := range []string{"YSBK", "YSCN"} {
		fp.Waypoints = append(fp.Waypoints, db.Find(id, here)[0])
	}
	route := FromPlan(fp)

	// sent with no plan: offered
	imp, msgs := Received(route, false, nil, db, nil, here)
	if imp == nil || len(msgs) != 0 || len(imp.Plan.Waypoints) != 2 {
		t.Fatalf("no plan: %v %v", imp, msgs)
	}
	// the navigator's own plan coming back: ignored
	if imp, _ := Received(route, false, fp, db, nil, here); imp != nil {
		t.Fatal("own plan offered")
	}
	// the EFB's route on connection, with a plan: ignored
	other := bridge.Route{DepartureAirport: route.DestinationAirport, DestinationAirport: route.DepartureAirport}
	if imp, _ := Received(other, true, fp, db, nil, here); imp != nil {
		t.Fatal("query offered over a plan")
	}
	// sent by the player, with a plan: offered
	if imp, _ := Received(other, false, fp, db, nil, here); imp == nil {
		t.Fatal("player's route not offered")
	}
	// empty: ignored
	if imp, msgs := Received(bridge.Route{}, false, nil, db, nil, here); imp != nil || msgs != nil {
		t.Fatal("empty route offered")
	}
	// nothing usable: a message
	bad := bridge.Route{DepartureAirport: bridge.ICAO{Ident: "ZZZZ"}}
	if imp, msgs := Received(bad, false, nil, db, nil, here); imp != nil || len(msgs) == 0 || msgs[len(msgs)-1] != "EFB flight plan not usable" {
		t.Fatalf("unusable route: %v %v", imp, msgs)
	}

	if _, ok := Requested(nil); ok {
		t.Fatal("answered with no plan")
	}
	if r, ok := Requested(fp); !ok || Key(r) != Key(route) {
		t.Fatalf("requested %v %v", r, ok)
	}
}
