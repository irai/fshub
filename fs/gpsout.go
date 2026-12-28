package fs

// GPSOutput is navigation computed by an external GPS navigator (gns) for
// the simulator's own HSI/CDI and autopilot. Angles are degrees magnetic,
// distances nautical miles; CrossTrackNM is positive right of course. In a
// hold it and TrackErrorDeg are from the racetrack, for the autopilot.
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

// GroundVelocityReporter is implemented by simulator handlers that report
// ground speed (knots) and true ground track (degrees) from the simulator's
// flight model. ok is false until the first value arrives. It is optional:
// use a type assertion. Without it, the sim panel derives both from
// successive positions, which is noisy.
type GroundVelocityReporter interface {
	GroundVelocity() (gsKt, trackTrue float64, ok bool)
}

// GPSLeg is the active leg of the simulator's own GPS flight plan: the
// FROM and TO waypoint positions (degrees). The MSFS 2024 avionics publish
// only these positions, not the waypoint list or names. HasPrev is false
// on a direct-to.
//
// Hidden means the leg can't be read now, which is not the same as no leg:
// while fshub overrides the simulator's GPS, its GPS variables are fshub's
// own output. Readers then keep the leg they last had.
type GPSLeg struct {
	Valid            bool
	HasPrev          bool
	PrevLat, PrevLon float64
	NextLat, NextLon float64
	Hidden           bool
}

// GPSLegReporter is implemented by simulator handlers that can read the
// active leg of the simulator's GPS flight plan. It is optional: use a type
// assertion.
type GPSLegReporter interface {
	GPSLeg() GPSLeg
}
