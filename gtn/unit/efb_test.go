package unit

import (
	"testing"

	"github.com/irai/fshub/gns/efbroute"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/msfs/bridge"
)

func TestEFBSync(t *testing.T) {
	src := newTestUnit(t)
	fp := &nav.FlightPlan{}
	for _, id := range []string{"YSBK", "YSCN"} {
		fp.Waypoints = append(fp.Waypoints, src.DB.Find(id, src.state.Pos)[0])
	}
	route := efbroute.FromPlan(fp)

	u := newTestUnit(t)
	// the EFB's route on connection is only offered with no plan; this one is
	// sent by the player
	u.OfferEFBRoute(route, false)
	if u.efb.popup != efbPopupOffer {
		t.Fatal("no offer pop-up")
	}
	shot(t, u, "200-efb-offer")
	u.Touch(centre(efbPopupKeys[1])) // Activate
	if got := planIdents(u); len(got) != 2 || got[0] != "YSBK" || got[1] != "YSCN" {
		t.Fatalf("active plan %v", got)
	}
	if u.Page() != "Active Flight Plan" {
		t.Fatalf("after Activate: %q", u.Page())
	}
	// the same route coming back is ignored
	u.OfferEFBRoute(route, false)
	if u.efb.popup != efbPopupNone {
		t.Fatal("own plan coming back should be ignored")
	}

	// "Sync Route From Avionics": send the active plan
	var sent *bridge.Route
	u.EFBRouteRequest(func(r bridge.Route) { sent = &r })
	if u.efb.popup != efbPopupRequest {
		t.Fatal("no request pop-up")
	}
	shot(t, u, "201-efb-request")
	u.Touch(centre(efbPopupKeys[1])) // Send
	if sent == nil || efbroute.Key(*sent) != efbroute.Key(route) {
		t.Fatalf("sent %v", sent)
	}

	// the Flight Plan menu offers the EFB route while connected
	u.OfferEFBRoute(bridge.Route{DepartureAirport: route.DestinationAirport, DestinationAirport: route.DepartureAirport}, false)
	u.Touch(centre(efbPopupKeys[0])) // Ignore
	u.Touch(centre(slotMenu))
	shot(t, u, "202-efb-menu")
	u.Touch(centre(fplMenuKey(5))) // Activate EFB FPL
	if got := planIdents(u); len(got) == 0 || got[0] != "YSCN" {
		t.Fatalf("menu activate: %v", got)
	}
}
