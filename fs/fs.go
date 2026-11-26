package fs

import (
	"errors"
)

var (
	ErrInvalidNotification = errors.New("invalid notification")
)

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
	RegisterNotification(id string, notification string, f func() error) error
	IsFlying() bool
	ListenAndServe() error
	FSInc(variable Variable, index uint32, value float32) error
	FSSet(variable Variable, index uint32, value float32) error
	FSSetString(variable Variable, index uint32, value string) error
}
