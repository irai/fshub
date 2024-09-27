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
	GetEngines() []Engine
	GetAutopilot() Autopilot
	GetWeather() Weather
	RegisterNotification(id string, notification string, f func() error) error
	IsFlying() bool
	ListenAndServe() error
	FSInc(variable Variable, index uint32, value float32) error
	FSSet(variable Variable, index uint32, value float32) error
}

type AircraftDefinition struct {
	Title                string
	EngineType           int
	NumberofEngines      int
	CarbHeatAvailable    bool
	NewFuelSystem        bool
	AutopilotAvailable   bool
	SpoilerAvailable     bool
	TransponderAvailable bool
	NumberFlapPositions  int
	NumberofComRadios    int
	NumberofNavRadios    int
	VS0                  int
	VS1                  int
}

type CoreInstruments struct {
	IAS                  float64
	IndicatedAltitute    float64
	PitchDegrees         float64
	HeadingIndicator     float64
	HeadingIndicatorTrue float64
	MagneticVariation    float64
	VSI                  float64
	RollDegrees          float64 // i.e. bank
	Latitude             float64
	Longitude            float64
	TurnCoordinator      float64
	TurnRate             float64
	PressureAltitude     uint32
}
type Engine struct {
	FuelPump  bool
	AntiIce   bool
	FuelValve bool
	RPM       uint32
}

type LandingGear struct {
	Left  int
	Right int
	Nose  int
}

type Autopilot struct {
	Master           bool
	AirspeedHold     bool
	AltitudeHold     bool
	AttitudeHold     bool
	HeadingHold      bool
	VsHold           bool
	NavHold          bool
	FLC              bool   // flight level change
	HeadingLock      uint32 // same as heading bug
	AltitudeLock     uint32
	VerticalHoldLock int32
}

type Flight struct {
	OriginLatitude  float64
	OriginLongitude float64
}

type Radio struct {
	ComName          string
	Com1ActiveFreq   string
	Com1StandbyFreq  string
	Com2ActiveFreq   string
	Com2StandbyFreq  string
	Transponder      string
	TransponderState uint32
	NavName          string
	Nav1ActiveFreq   string
	Nav1StandbyFreq  string
	Nav2ActiveFreq   string
	Nav2StandbyFreq  string
}

type Weather struct {
	OutsideAirTemperature int32
	WindDirection         int32
	WindSpeed             int32
	WindNorthSouthSpeed   int32
	WindEastWestSpeed     int32
}
