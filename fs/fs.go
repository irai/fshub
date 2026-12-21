package fs

import (
	"errors"
	"fmt"
	"time"
)

// ErrUnsupported is what FSSet, FSInc and FSSetString return for a variable
// the simulator link has no action for. The sim panel answers such a
// command with status UNSUPPORTED, so a switch that can do nothing says so.
var ErrUnsupported = errors.New("the simulator link does not support this")

// Unsupported is ErrUnsupported with the action (set, step, set text) and
// the variable.
func Unsupported(action string, v Variable) error {
	return fmt.Errorf("%s %s: %w", action, v.Name, ErrUnsupported)
}

// Support is what a simulator link can do with a variable: set it, step it,
// set it to a text.
type Support struct {
	Set, Inc, SetString bool
}

// LinkStats counts the traffic between fshub and the simulator since the
// connection opened. Counters only grow; callers turn them into rates.
type LinkStats struct {
	RxMsgs, RxBytes uint64 // received from the simulator
	TxMsgs, TxBytes uint64 // sent to the simulator
	// Groups counts data updates received per data group (core, radio,
	// autopilot...). Nil when the simulator has no groups.
	Groups map[string]uint64
}

// LinkStatsReporter is a simulator handler that counts its traffic. The
// gateway shows it, to measure fshub's load on the simulator.
type LinkStatsReporter interface {
	LinkStats() LinkStats
}

// Data groups: the sets of simulator data fshub asks for together. The sim
// panel sets each group's rate from what panels use (DemandSetter).
const (
	GroupCore       = "core"       // position, attitude, air data
	GroupAircraft   = "aircraft"   // title, engines count, capabilities
	GroupEngine     = "engine"     // engine gauges
	GroupRadio      = "radio"      // COM, NAV, transponder
	GroupAudio      = "audio"      // audio panel and marker receiver
	GroupAutopilot  = "autopilot"  // autopilot modes and references
	GroupGear       = "gear"       // landing gear
	GroupWeather    = "weather"    // wind, temperature, time
	GroupNavigation = "navigation" // HSI, CDI, sim GPS needles
	GroupFlightPlan = "flightplan" // the simulator's own flight plan
	GroupGPSLeg     = "gpsleg"     // the simulator GPS's active leg
	GroupTraffic    = "traffic"    // other aircraft
)

// DemandSetter is a simulator handler that can change how often it asks
// the simulator for a data group. hz is the rate wanted: 0 stops the group,
// up to 1 means once a second, more means that many times a second, as
// close as the simulator allows. Handlers start with their own defaults
// until told otherwise, and ignore groups they do not have.
type DemandSetter interface {
	SetDemand(group string, hz float64)
}

// ChangeCounter is a simulator handler that counts the data updates it has
// received. The sim panel publishes when the count moves, instead of
// encoding unchanged data on a timer.
type ChangeCounter interface {
	Changes() uint64
}

// SampleTimer is a simulator handler that knows when its core data
// (position, attitude, air data) last arrived. Labels carry that time, so
// displays can interpolate between samples.
type SampleTimer interface {
	CoreSampleTime() time.Time
}

// AircraftTitler is a simulator handler that knows the loaded aircraft's
// title. The gateway picks the aircraft profile by it.
type AircraftTitler interface {
	AircraftTitle() string
}

// DatarefIO is a simulator handler that reads and writes any dataref and
// runs any command by name (X-Plane). Aircraft profiles bind systems to
// them.
type DatarefIO interface {
	// WatchDataref calls fn with the dataref's value hz times a second
	// until UnwatchDataref.
	WatchDataref(name string, hz int, fn func(float32)) (id int32, err error)
	UnwatchDataref(id int32) error
	WriteDataref(name string, v float32) error
	RunCommand(name string) error
}

// AircraftSystems counts the devices of the aircraft that fshub's panels
// can be units of (panels/avsys): how many COM and NAV radios and
// transponders it has. A panel on a system past the count (COM 2 on an
// aircraft with one COM) works inside fshub only.
type AircraftSystems struct {
	COM, NAV, XPDR int
}

// SystemsReporter is a simulator handler that knows its aircraft's systems.
// Without it the gateway takes two COM radios, two NAV radios and one
// transponder, which is what the simulators' variables reach.
type SystemsReporter interface {
	AircraftSystems() AircraftSystems
}

type FlightSimulatorInterface interface {
	Close() error
	Name() string
	GetCoreInstruments() CoreInstruments
	GetFlight() Flight
	GetLandingGear() LandingGear
	GetRadio() Radio
	GetNavigation() Navigation
	GetFlightPlan() FlightPlan
	GetEngines() []Engine
	GetAutopilot() Autopilot
	GetWeather() Weather
	IsFlying() bool
	ListenAndServe() error
	FSInc(variable Variable, index uint32, value float32) error
	FSSet(variable Variable, index uint32, value float32) error
	FSSetString(variable Variable, index uint32, value string) error
}
