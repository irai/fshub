package navbus

import (
	"testing"

	"github.com/irai/fshub/msfs/bridge"
)

func TestEFBRouteRoundTrip(t *testing.T) {
	var r bridge.Route
	r.DepartureAirport.Ident = "YSBK"
	r.DestinationAirport.Ident = "YSCN"
	src, got, err := DecodeRoute(bridge.EncodeRoute(bridge.SourceEFBBroadcast, r))
	if err != nil {
		t.Fatal(err)
	}
	if src != bridge.SourceEFBBroadcast || got.DepartureAirport.Ident != "YSBK" || got.DestinationAirport.Ident != "YSCN" {
		t.Fatalf("got %v %+v", src, got)
	}
}
