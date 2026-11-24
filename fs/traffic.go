package fs

// TrafficTarget is another aircraft in the simulator: AI or multiplayer
// traffic near the user's aircraft.
type TrafficTarget struct {
	ID        string // ATC ID: registration or call sign
	Lat, Lon  float64
	AltFt     float64 // MSL
	TrackTrue float64
	GSKt      float64
	VSFpm     float64
	OnGround  bool
}

// TrafficReporter is implemented by simulator handlers that can list the
// other aircraft near the user's. ok is false while the handler has no
// current list (not requested yet, or the simulator stopped answering).
type TrafficReporter interface {
	Traffic() (targets []TrafficTarget, ok bool)
}
