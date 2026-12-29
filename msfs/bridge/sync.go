package bridge

// RouteHandlers receive the bridge's route events. They are called from the
// simulator link's dispatch goroutine and must not block.
type RouteHandlers struct {
	// Route: a route from the EFB, pushed by "Send Route To Avionics"
	// (SourceEFBBroadcast) or answering a request for it (SourceEFBQuery).
	Route func(src RouteSource, r Route)
	// Request: the player pressed "Sync Route From Avionics". Answer at most
	// once with RespondEFBRouteRequest, within 60 s, and only if this
	// navigator should provide the route: the aircraft's own avionics may
	// answer too, and the EFB expects a single answer.
	Request func(id int64)
	// Result: the bridge's answer to a request for the route (no route) or
	// to RespondEFBRouteRequest.
	Result func(res Result)
	// Hello: the bridge (re)started or answered our HELLO.
	Hello func(h Hello)
}

// RouteSyncer is implemented by a simulator link that exchanges routes with
// the simulator's EFB.
type RouteSyncer interface {
	SetEFBRouteHandlers(h RouteHandlers)
	RespondEFBRouteRequest(id int64, r Route) error
}
