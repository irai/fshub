package fs

import (
	"errors"
)

var (
	ErrInvalidNotification = errors.New("invalid notification")
)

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
