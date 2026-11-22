package fs

// GPSOutput is navigation computed by an external GPS navigator (gns) for
// the simulator's own HSI/CDI and autopilot. Angles are degrees magnetic,
// distances nautical miles; CrossTrackNM is positive right of course.
type GPSOutput struct {
	Active           bool // a destination is active
	NextIdent        string
	DesiredTrackMag  float64
	BearingMag       float64
	DistanceNM       float64
	CrossTrackNM     float64
	CourseToSteerMag float64 // roll-steering course (GPSS)
	TrackErrorDeg    float64 // track angle error, positive = track right of DTK
	CDIScaleNM       float64 // full-scale deflection
	ToFrom           string  // "TO", "FROM" or ""
}

// GPSDriver is implemented by simulator handlers that can let an external
// navigator drive the simulator's GPS (and through it the HSI and the
// autopilot in GPS/NAV mode). It is optional: use a type assertion.
type GPSDriver interface {
	// SetGPSOutput takes over the simulator's GPS with o.
	SetGPSOutput(o GPSOutput) error
	// ReleaseGPS hands the GPS back to the simulator.
	ReleaseGPS() error
}

// FlightSessioner is implemented by simulator handlers that can tell when a
// new flight starts: Seq changes on every flight start, Aircraft is the
// loaded aircraft's title. It is optional: use a type assertion.
type FlightSessioner interface {
	FlightSession() (seq uint64, aircraft string)
}