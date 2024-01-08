package fs

import (
	"errors"
	"log/slog"
)

var (
	ErrInvalidNotification = errors.New("invalid notification")
)

func NoAction() error { return nil }

type FlightSimulatorInterface interface {
	Calls
	FuelSystem
	LightSystem
	RadioSystem
	InstrumentSystem
	AutopilotSystem
	FlightControlSystem
	ElectricalSystem
	EngineSystem
}

type Calls interface {
	Close() error
	Name() string
	GetCoreInstruments() CoreInstruments
	GetFlight() Flight
	GetLandingGear() LandingGear
	GetRadio() Radio
	GetEngine(int) Engine
	RegisterNotification(id string, notification string, f func() error) error
	IsFlying() bool
	ListenAndServe() error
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
	IAS               float64
	IndicatedAltitute float64
	PitchDegrees      float64
	HeadingIndicator  float64
	VSI               float64
	RollDegrees       float64 // i.e. bank
	Latitude          float64
	Longitude         float64
	TurnCoordinator   float64
	TurnRate          float64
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
	Master       bool
	AirspeedHold bool
	AltitudeHold bool
	AttitudeHold bool
	HeadingHold  bool
	VsHold       bool
	NavHold      bool
	HeadingLock  uint32  // same as heading bug
	AltitudeLock float32 // same as altitude
}

type AutopilotSystem interface {
	GetAutopilot() Autopilot
	FSAPSetMaster(value float32) error
	FSAPSetHeadingHold(value float32) error
	FSAPSetAltitudeHold(value float32) error
	FSAPSetNavHold(value float32) error
	FSAPSetApproachHold(value float32) error
	FSAPSetVerticalSpeedHold(value float32) error
	FSAPSetFlightDirector(value float32) error
	FSAPIncVerticalSpeed(value float32) error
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

type FuelSystem interface {
	FSFuelBothTanks() error
	FSFuelOff() error
	FSFuelOn() error
	FSFuelLeftTank() error
	FSFuelRightTank() error
	FSSetFuelPump(index uint32, value float32) error
}

type LightSystem interface {
	FSStrobeLightOn() error
	FSStrobeLightOff() error
	FSNavLightOn() error
	FSNavLightOff() error
	FSTaxiLightOn() error
	FSTaxiLightOff() error
	FSLandingLightOn() error
	FSLandingLightOff() error
	FSBeaconLightOn() error
	FSBeaconLightOff() error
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
	FSAtcOn() error
	FSAtcOff() error
}

type InstrumentSystem interface {
	FSSetHeadingBug(value float32) error
	FSIncHeadingBug(value float32) error
}

type FlightControlSystem interface {
	FSSetElevatorTrim(value float32) error
	FSGearUp() error
	FSGearDown() error
	FSSetFlaps(pos float32) error
	FSSetSpoilers(percentage float32) error
	FSIncAltitude(value float32) error
	FSSetPitotHeat(value float32) error
	FSSetParkBrake(value float32) error
}

type ElectricalSystem interface {
	FSMasterOn() error
	FSMasterOff() error
	FSAlternatorOn() error
	FSAlternatorOff() error
	MasterBatteryOn() error
	MasterBatteryOff() error
	FSAvionicsOn() error
	FSAvionicsOff() error
}

type EngineSystem interface {
	FSEngineStart() error
	FSMagsOff() error
	FSRightMagON() error
	FSLeftMagON() error
	FSBothMags() error
	FSSetThrotle(index uint32, percentage float32) error
	FSSetMixture(index uint32, percentage float32) error
	FSSetPropellerPitch(index uint32, percentage float32) error
	FSSetReverseTrust(index uint32, percentage float32) error
	FSSetCarbyHeat(value float32) error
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

func FSMasterOn() error {
	slog.Info("FSMasterOn called")
	return handler.FSMasterOn()
}

func FSMasterOff() error {
	slog.Info("FSMasterOff called")
	return nil
}

func FSAlternatorOn() error {
	slog.Info("FSAlternatorOn called")
	return handler.FSMasterOff()
}

func FSAlternatorOff() error {
	slog.Info("FSAlternatorOff called")
	return handler.FSAlternatorOff()
}

func FSSetHeadingBug(value float32) error {
	slog.Info("FSSetHeadingBug called", slog.Float64("value", float64(value)))
	return handler.FSSetHeadingBug(value)
}

func FSIncHeadingBug(value float32) error {
	slog.Info("FSIncHeadingBug called", slog.Float64("value", float64(value)))
	return handler.FSIncHeadingBug(value)
}

func FSIncAltitude(value float32) error {
	slog.Info("FSIncAltitude called", slog.Float64("value", float64(value)))
	return handler.FSIncAltitude(value)
}

func FSSetFlaps(pos float32) error {
	slog.Info("FSFlaps called", slog.Float64("pos", float64(pos)))
	return handler.FSSetFlaps(pos)
}

func FSSetSpoiler(value float32) error {
	slog.Info("FSSetSpoiler called", slog.Any("value", value))
	return handler.FSSetSpoilers(value)
}

func FSMagsOff() error {
	slog.Info("FSMagsOff called")
	return handler.FSMagsOff()

}

func FSRightMagON() error {
	slog.Info("FSRightMagON called")
	return handler.FSRightMagON()
}

func FSLeftMagON() error {
	slog.Info("FSLeftMagON called")
	return handler.FSLeftMagON()
}

func FSBothMags() error {
	slog.Info("FSBothMags called")
	return handler.FSBothMags()
}

func FSEngineStart() error {
	slog.Info("FSEngineStart called")
	return handler.FSEngineStart()
}

func FSSetParkBrake(value float32) error {
	slog.Info("FSSetParkBrake called", slog.Any("value", value))
	return handler.FSSetParkBrake(value)
}

func FSFuelBothTanks() error {
	slog.Info("FSFuelBothTanks called")
	return handler.FSFuelBothTanks()
}

func FSFuelOff() error {
	slog.Info("FSFuelOff called")
	return handler.FSFuelOff()
}

func FSFuelOn() error {
	slog.Info("FSFuelOn called")
	return handler.FSFuelOn()
}

func FSFuelLeftTank() error {
	slog.Info("FSFuelLeftTank called")
	return handler.FSFuelLeftTank()
}

func FSFuelRightTank() error {
	slog.Info("FSFuelRightTank called")
	return handler.FSFuelRightTank()
}

func FSStrobeLightOn() error {
	slog.Info("FSStrobeLightOn called")
	return handler.FSStrobeLightOn()
}

func FSStrobeLightOff() error {
	slog.Info("FSStrobeLightOff called")
	return handler.FSStrobeLightOff()
}

func FSNavLightOn() error {
	slog.Info("FSNavLightOn called")
	return handler.FSNavLightOn()
}

func FSNavLightOff() error {
	slog.Info("FSNavLightOff called")
	return handler.FSNavLightOff()
}

func FSTaxiLightOn() error {
	slog.Info("FSTaxiLightOn called")
	return handler.FSTaxiLightOn()
}

func FSTaxiLightOff() error {
	slog.Info("FSTaxiLightOff called")
	return handler.FSTaxiLightOff()
}

func FSLandingLightOn() error {
	slog.Info("FSLandingLightOn called")
	return handler.FSLandingLightOn()
}

func FSLandingLightOff() error {
	slog.Info("FSLandingLightOff called")
	return handler.FSLandingLightOff()
}

func FSBeaconLightOn() error {
	slog.Info("FSBeaconLightOn called")
	return handler.FSBeaconLightOn()
}

func FSBeaconLightOff() error {
	slog.Info("FSBeaconLightOff called")
	return handler.FSBeaconLightOff()
}

func FSSetPitotHeat(value float32) error {
	slog.Info("FSSetPitotHeat called", slog.Float64("value", float64(value)))
	return handler.FSSetPitotHeat(value)
}

func FSSetFuelPump(index uint32, value float32) error {
	slog.Info("FSSetFuelPump called", slog.Any("index", index), slog.Float64("value", float64(value)))
	return handler.FSSetFuelPump(index, value)
}

func MasterBatteryOn() error {
	slog.Info("MasterBatteryOn called")
	return handler.MasterBatteryOn()
}

func MasterBatteryOff() error {
	slog.Info("MasterBatteryOff called")
	return handler.MasterBatteryOff()
}

func FSAvionicsOn() error {
	slog.Info("FSAvionicsOn called")
	return handler.FSAvionicsOn()
}

func FSAvionicsOff() error {
	slog.Info("FSAvionicsOff called")
	return handler.FSAvionicsOff()
}

func FSGearUp() error {
	slog.Info("FSGearUp called")
	return handler.FSGearUp()
}

func FSGearDown() error {
	slog.Info("FSGearDown called")
	return handler.FSGearDown()
}

func FSSetCarbyHeat(value float32) error {
	slog.Info("FSSetCarbyHeat called", slog.Float64("value", float64(value)))
	return handler.FSSetCarbyHeat(value)
}

func FSAtcOn() error {
	slog.Info("FSAtcOn called")
	return handler.FSAtcOn()
}

func FSAtcOff() error {
	slog.Info("FSAtcOff called")
	return handler.FSAtcOff()
}

func FSSetThrottle(index uint32, percentage float32) error {
	slog.Info("FSSetThrotle called", slog.Uint64("index", uint64(index)), slog.Float64("percentage", float64(percentage)))
	return handler.FSSetThrotle(index, percentage)
}

func FSSetReverseTrust(index uint32, percentage float32) error {
	slog.Info("FSSetReverseThrust called", slog.Uint64("index", uint64(index)), slog.Float64("percentage", float64(percentage)))
	return handler.FSSetReverseTrust(index, percentage)
}

func FSSetMixture(index uint32, percentage float32) error {
	slog.Info("FSSetMixture called", slog.Uint64("index", uint64(index)), slog.Float64("percentage", float64(percentage)))
	return handler.FSSetMixture(index, percentage)
}

func FSSetPropellerPitch(index uint32, percentage float32) error {
	slog.Info("FSSetPropellerPitch called", slog.Uint64("index", uint64(index)), slog.Float64("percentage", float64(percentage)))
	return handler.FSSetPropellerPitch(index, percentage)
}

func FSSetElevatorTrim(value float32) error {
	slog.Info("FSSetElevatorTrim called", slog.Float64("value", float64(value)))
	return handler.FSSetElevatorTrim(value)
}

func FSAPSet(value float32) error {
	slog.Info("FSAutoPilot set called", slog.Float64("value", float64(value)))
	return handler.FSAPSetMaster(value)
}

func FSAPSetHeadingHold(value float32) error {
	slog.Info("FSAPHeadingHoldToggle called", slog.Float64("value", float64(value)))
	return handler.FSAPSetHeadingHold(value)
}

func FSAPSetAltitudeHold(value float32) error {
	slog.Info("FSAPAltitudeHoldToggle called", slog.Float64("value", float64(value)))
	return handler.FSAPSetAltitudeHold(value)
}

func FSAPSetVerticalSpeedHold(value float32) error {
	slog.Info("FSVerticalSpeedHoldOn called", slog.Float64("value", float64(value)))
	return handler.FSAPSetVerticalSpeedHold(value)
}
func FSAPSetApproachHold(value float32) error {
	slog.Info("FSAPApproachHoldOff called", slog.Float64("value", float64(value)))
	return handler.FSAPSetApproachHold(value)
}
func FSAPSetNavHold(value float32) error {
	slog.Info("FSAPNavHoldOn called", slog.Float64("value", float64(value)))
	return handler.FSAPSetNavHold(value)
}

func FSAPSetFlightDirector(value float32) error {
	slog.Info("FSFlightDirectorOn called", slog.Float64("value", float64(value)))
	return handler.FSAPSetFlightDirector(value)
}

func FSAPIncVerticalSpeed(value float32) error {
	slog.Info("FSVerticalSpeedInc called", slog.Float64("value", float64(value)))
	return handler.FSAPIncVerticalSpeed(value)
}
