package fs

// Instructor services: a simulator handler that can move the user aircraft
// or inject failures implements these, and the sim panel offers them on the
// bus (SIM_POSITION, SIM_FAILURE) only then.

// Position is where to put the user aircraft: in flight, wings level,
// flying a true heading.
type Position struct {
	Lat, Lon    float64
	AltFt       float64 // above mean sea level
	HeadingTrue float64
	IASKt       float64 // 0: keep the current airspeed
}

// Positioner is implemented by simulator handlers that can move the user
// aircraft.
type Positioner interface {
	SetPosition(p Position) error
}

// Pauser is implemented by simulator handlers that can pause and resume
// the simulator.
type Pauser interface {
	SetPaused(paused bool) error
	// Paused reports whether the simulator is paused.
	Paused() bool
}

// Failure names, as in the bus registry (bus/labels SimFailureNames).
const (
	FailEngine     = "ENGINE" // index: engine number, from 1
	FailVacuum     = "VACUUM"
	FailPitot      = "PITOT"  // pitot tube blocked
	FailStatic     = "STATIC" // static port blocked
	FailElectrical = "ELECTRICAL"
)

// FailureKey names one failure: Index is the engine number for FailEngine
// and 0 for the others.
type FailureKey struct {
	Name  string
	Index int
}

// FailureSetter is implemented by simulator handlers that can fail and
// restore aircraft systems.
type FailureSetter interface {
	// Failures lists the failures this simulator supports (FailEngine
	// once, for every engine).
	Failures() []string
	// SetFailure fails (failed true) or restores a system.
	SetFailure(k FailureKey, failed bool) error
	// ActiveFailures lists the failures in effect.
	ActiveFailures() []FailureKey
}
