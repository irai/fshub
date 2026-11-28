package navbus

import (
	"testing"

	"github.com/irai/fshub/gns/nav"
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

// The key ignores the active leg (it moves as the aircraft flies) but not
// the route.
func TestEFBKey(t *testing.T) {
	base := nav.SharedPlan{Waypoints: []nav.SharedWaypoint{{Ident: "YSBK", Kind: "APT"}, {Ident: "YSCN", Kind: "APT"}}, Active: "YSBK"}
	flown := base
	flown.Active = "YSCN"
	if efbKey(base) != efbKey(flown) {
		t.Error("the active waypoint changed the key")
	}
	for name, sp := range map[string]nav.SharedPlan{
		"waypoint": {Waypoints: []nav.SharedWaypoint{{Ident: "YSBK", Kind: "APT"}, {Ident: "YSCB", Kind: "APT"}}},
		"proc":     {Waypoints: base.Waypoints, Procs: []nav.SharedProc{{Kind: 2, Airport: "YSCN", Ident: "RNAV 06"}}},
		"direct":   {Waypoints: base.Waypoints, Direct: &nav.SharedWaypoint{Ident: "WOL", Kind: "VOR"}},
	} {
		if efbKey(sp) == efbKey(base) {
			t.Errorf("a different %s gave the same key", name)
		}
	}
}

// The stale message shows once per change after a sync, again after a new
// sync, and not before any sync.
func TestEFBSyncCheck(t *testing.T) {
	var s efbSync
	if s.check("a") {
		t.Fatal("stale before any sync")
	}
	s.sentPlan("a")
	if s.check("a") {
		t.Fatal("stale with the plan the EFB took")
	}
	if !s.check("b") {
		t.Fatal("not stale after a change")
	}
	if s.check("b") || s.check("c") {
		t.Fatal("shown more than once")
	}
	s.check("a") // changed back: the EFB is current again
	if !s.check("b") {
		t.Fatal("not stale after changing again")
	}
	s.sentPlan("b")
	if s.check("b") {
		t.Fatal("stale right after a new sync")
	}
}
