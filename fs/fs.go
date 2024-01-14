package fs

import (
	"errors"
	"log/slog"
)

var (
	ErrInvalidNotification = errors.New("invalid notification")
)

const (
	HeadingBugID = iota
	AltitudeID
	ParkingBrakeID
	PitotHeatID
	StrobeLightsID
	NavLightsID
	TaxiLightsID
	LandingLightsID
	BeaconLightsID
	AutopiloMasterID
	AutopilotHeadingHoldID
	AutopilotAltitudeHoldID
	AutopilotVerticalSpeedHoldID
	AutopilotNavHoldID
	AutopilotFlightDirHoldID
	AutopilotApproachHoldID
	AutopilotVerticalSpeedID
	LandingGearID
	CarbyHeatID
	FuelPumpID
	// flighcontrol
	ThrottleID
	MixtureID
	PropellerPitchID
	ReverseThrustID
	ElevatorTrimID
	FlapsID
	SpoilersID
	// engine
	MagnetoRightID
	MagnetoLeftID
	MagnetoBothID
	// electrical
	MasterBatteryID
	AlternatorID
	AvionicsID
	// radio
	Com1Com2ToggleID
	ComRadioSwapID
	ComRadioWholeID
	ComRadioFractID
	AtcID
	// Fueld
	FuelTankID
	FuelShutoffValveID
)

func NoAction() error { return nil }

type FlightSimulatorInterface interface {
	Close() error
	Name() string
	GetCoreInstruments() CoreInstruments
	GetFlight() Flight
	GetLandingGear() LandingGear
	GetRadio() Radio
	GetEngine(int) Engine
	GetAutopilot() Autopilot
	RegisterNotification(id string, notification string, f func() error) error
	IsFlying() bool
	ListenAndServe() error
	FSInc(id int, value float32) error
	FSSet(id int, value float32) error
	FSSetN(id int, index uint32, value float32) error
	FSIncN(id int, index uint32, value float32) error
	RadioSystem
}

type AircraftDefinition struct {
	Title               string
	EngineType          int
	NumberofEngines     int
	CarbHeatAvailable   bool
	NewFuelSystem       bool
	AutopilotAvailable  bool
	SpoilerAvailable    bool
	NumberFlapPositions int
	VS0                 int
	VS1                 int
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
	HeadingLock      uint32 // same as heading bug
	AltitudeLock     uint32
	VerticalHoldLock int32
}

type Flight struct {
	OriginLatitude  float64
	OriginLongitude float64
}

type OtherInstruments struct {
	Latitude  float64
	Longitude float64
	Altitude  float64
	Heading   float64
	IAS       float64
}

type Radio struct {
	Name            string
	Com1ActiveFreq  string
	Com1StandbyFreq string
	Com2ActiveFreq  string
	Com2StandbyFreq string
}

type RadioSystem interface {
	FSCom1Com2Toggle() error
	FSComRadioSwap() error
	FSComRadioWholeDec() error
	FSComRadioWholeInc() error
	FSComRadioFractDec() error
	FSComRadioFractInc() error
}

// Global handler to the main flight simulator instance.
var handler FlightSimulatorInterface = &FSEmpty{}

func SetDefaultHandler(h FlightSimulatorInterface) {
	handler = h
}

func GetDefaultHandler() FlightSimulatorInterface {
	return handler
}

func FSCom1Com2Toggle() error {
	slog.Info("FSCom1Com2Toggle called")
	return handler.FSCom1Com2Toggle()
}

func FSComRadioSwap() error {
	slog.Info("FSComRadioSwap called")
	return handler.FSComRadioSwap()
}

func FSComRadioWholeDec() error {
	slog.Info("FSComRadioWholeDec called")
	return handler.FSComRadioWholeDec()
}

func FSComRadioWholeInc() error {
	slog.Info("FSComRadioWholeInc called")
	return handler.FSComRadioWholeInc()
}

func FSComRadioFractDec() error {
	slog.Info("FSComRadioFractDec called")
	return handler.FSComRadioFractDec()
}

func FSComRadioFractInc() error {
	slog.Info("FSComRadioFractInc called")
	return handler.FSComRadioFractInc()
}
