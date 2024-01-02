package fs

import (
	"errors"
	"log/slog"
)

var (
	ErrInvalidNotification = errors.New("Invalid notification")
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
	GetCoreInstruments() CoreInstruments
	GetFlight() Flight
	GetLandingGear() LandingGear
	GetAutopilot() Autopilot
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
}

type Flight struct {
	OriginLatitude  float64
	OriginLongitude float64
}

type OtherInstruments struct {
	headingMagnetic               float64
	headingTrue                   float64
	magneticHeading               float64
	gyroHeading                   float64
	planBankDegrees               float64
	planePitchDegrees             float64
	attitudeIndicatorPitchDegrees float64
	verticalSpeedIndicator        float64
	Latitude                      float64
	Longitude                     float64
	Altitude                      float64
	Heading                       float64
	IAS                           float64
}

type FuelSystem interface {
	FSFuelBothTanks() error
	FSFuelOff() error
	FSFuelOn() error
	FSFuelLeftTank() error
	FSFuelRightTank() error
	FSFuelPumpOn() error
	FSFuelPumpOff() error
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
	FSSetHeadingBug() error
	FSIncHeadingBug() error
	FSDecHeadingBug() error
}

type AutopilotSystem interface {
	FSAutoPilotOn() error
	FSAutoPilotOff() error
	FSAPHeadingHoldOn() error
	FSAPHeadingHoldOff() error
	FSAPAltitudeHoldOn() error
	FSAPAltitudeHoldOff() error

	FSAPNavHoldOn() error
	FSAPNavHoldOff() error
	FSAPApproachHoldOn() error
	FSAPApproachHoldOff() error
	FSFlightDirectorOn() error
	FSFlightDirectorOff() error
	FSVerticalSpeedHoldOn() error
	FSVerticalSpeedHoldOff() error
	FSVerticalSpeedInc() error
	FSVerticalSpeedDec() error
}

type FlightControlSystem interface {
	FSElevatorTrimUp() error
	ElevatorTrimDown() error
	FSGearUp() error
	FSGearDown() error
	FSFlapsFull() error
	FSFlaps1() error
	FSFlaps2() error
	FSFlapsRetract() error
	FSSetSpoiler(value int) error
	FSDecAltitude() error
	FSIncAltitude() error
	FSPitotHeatOn() error
	FSPitotHeatOff() error
	FSParkBrakeOn() error
	FSParkBrakeOff() error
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
	// FSSetThrottleFull() error
	// FSSetThrottleCut() error
	FSSetThrotle(value int) error
	// FSSetMixtureRich() error
	// FSSetMixtureLean() error
	FSSetMixture(value int) error
	// FSSetPropellerPitchMax() error
	// FSSetPropellerPitchMin() error
	FSSetPropellerPitch(value int) error
	FSCarbyHeatOn() error
	FSCarbyHeatOff() error
	FSSetReverseTrust(value int) error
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

func FSSetHeadingBug() error {
	slog.Info("FSSetHeadingBug called")
	return handler.FSSetHeadingBug()
}

func FSIncHeadingBug() error {
	slog.Info("FSIncHeadingBug new called")
	return handler.FSIncHeadingBug()
}

func FSDecHeadingBug() error {
	slog.Info("FSDecHeadingBug new called")
	return handler.FSDecHeadingBug()
}

func FSDecAltitude() error {
	slog.Info("FSDecAltitude called")
	return handler.FSDecAltitude()
}

func FSIncAltitude() error {
	slog.Info("FSIncAltitude called")
	return handler.FSIncAltitude()
}

func FSFlapsFull() error {
	slog.Info("FSFlapsFull called")
	return handler.FSFlapsFull()
}

func FSFlaps1() error {
	slog.Info("FSFlaps1 called")
	return handler.FSFlaps1()
}

func FSFlaps2() error {
	slog.Info("FSFlaps2 called")
	return handler.FSFlaps2()
}

func FSFlapsRetract() error {
	slog.Info("FSFlapsRetract called")
	return handler.FSFlapsRetract()
}

func FSSetSpoiler(value int) error {
	slog.Info("FSSetSpoiler called", slog.Int("value", value))
	return handler.FSSetSpoiler(value)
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

func FSParkBrakeOn() error {
	slog.Info("FSParkBrakeOn called")
	return handler.FSParkBrakeOn()
}

func FSParkBrakeOff() error {
	slog.Info("FSParkBrakeOff called")
	return handler.FSParkBrakeOff()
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

func FSPitotHeatOn() error {
	slog.Info("FSPitotHeatOn called")
	return handler.FSPitotHeatOn()
}

func FSPitotHeatOff() error {
	slog.Info("FSPitotHeatOff called")
	return handler.FSPitotHeatOff()
}

func FSFuelPumpOn() error {
	slog.Info("FSFuelPumpOn called")
	return handler.FSFuelPumpOn()
}

func FSFuelPumpOff() error {
	slog.Info("FSFuelPumpOff called")
	return handler.FSFuelPumpOff()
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

func FSCarbyHeatOn() error {
	slog.Info("FSCarbyHeatOn called")
	return handler.FSCarbyHeatOn()
}

func FSCarbyHeatOff() error {
	slog.Info("FSCarbyHeatOff called")
	return handler.FSCarbyHeatOff()
}

func FSAtcOn() error {
	slog.Info("FSAtcOn called")
	return handler.FSAtcOn()
}

func FSAtcOff() error {
	slog.Info("FSAtcOff called")
	return handler.FSAtcOff()
}

// func FSSetThrottleFull() error {
// 	slog.Info("FSSetThrottleFull called")
// 	return handler.FSSetThrottleFull()
// }

// func FSSetThrottleCut() error {
// 	slog.Info("FSSetThrottleCut called")
// 	return handler.FSSetThrottleCut()
// }

func FSSetThrottle(value int) error {
	slog.Info("FSSetThrotle called", slog.Int("value", value))
	return handler.FSSetThrotle(value)
}

func FSSetReverseTrust(value int) error {
	slog.Info("FSSetReverseThrust called", slog.Int("value", value))
	return handler.FSSetReverseTrust(value)
}

// func FSSetMixtureRich() error {
// 	slog.Info("FSSetMixtureRich called")
// 	return handler.FSSetMixtureRich()
// }

// func FSSetMixtureLean() error {
// 	slog.Info("FSSetMixtureLean called")
// 	return handler.FSSetMixtureLean()
// }

func FSSetMixture(value int) error {
	slog.Info("FSSetMixture called", slog.Int("value", value))
	return handler.FSSetMixture(value)
}

// func FSSetPropellerPitchMax() error {
// 	slog.Info("FSSetPropellerPitchMax called")
// 	return handler.FSSetPropellerPitchMax()
// }

// func FSSetPropellerPitchMin() error {
// 	slog.Info("FSSetPropellerPitchMin called")
// 	return handler.FSSetPropellerPitchMin()
// }

func FSSetPropellerPitch(value int) error {
	slog.Info("FSSetPropellerPitch called", slog.Int("value", value))
	return handler.FSSetPropellerPitch(value)
}

func FSElevatorTrimUp() error {
	slog.Info("FSElevatorTrimUp called")
	return handler.FSElevatorTrimUp()
}

func ElevatorTrimDown() error {
	slog.Info("ElevatorTrimDown called")
	return handler.ElevatorTrimDown()
}

func FSAutoPilotOn() error {
	slog.Info("FSAutoPilotToggle called")
	return handler.FSAutoPilotOn()
}

func FSAutoPilotOff() error {
	slog.Info("FSAutoPilotOff called")
	return handler.FSAutoPilotOff()
}

func FSAPHeadingHoldOn() error {
	slog.Info("FSAPHeadingHoldToggle called")
	return handler.FSAPHeadingHoldOn()
}

func FSAPHeadingHoldOff() error {
	slog.Info("FSAPHeadingHoldToggle called")
	return handler.FSAPHeadingHoldOff()
}

func FSAPAltitudeHoldOn() error {
	slog.Info("FSAPAltitudeHoldToggle called")
	return handler.FSAPAltitudeHoldOn()
}

func FSAPAltitudeHoldOff() error {
	slog.Info("FSAPAltitudeHoldToggle called")
	return handler.FSAPAltitudeHoldOff()
}

func FSVerticalSpeedHoldOn() error {
	slog.Info("FSVerticalSpeedHoldOn called")
	return handler.FSVerticalSpeedHoldOn()
}
func FSVerticalSpeedHoldOff() error {
	slog.Info("FSVerticalSpeedHoldOff called")
	return handler.FSVerticalSpeedHoldOff()
}
func FSAPApproachHoldOn() error {
	slog.Info("FSAPApproachHoldOff called")
	return handler.FSAPApproachHoldOn()
}
func FSAPApproachHoldOff() error {
	slog.Info("FSAPApproachHoldOff called")
	return handler.FSAPApproachHoldOff()
}
func FSAPNavHoldOn() error {
	slog.Info("FSAPNavHoldOn called")
	return handler.FSAPNavHoldOn()
}
func FSAPNavHoldOff() error {
	slog.Info("FSAPNavHoldOff called")
	return handler.FSAPNavHoldOff()
}

func FSFlightDirectorOn() error {
	slog.Info("FSFlightDirectorOn called")
	return handler.FSFlightDirectorOn()
}

func FSFlightDirectorOff() error {
	slog.Info("FSFlightDirectorOff called")
	return handler.FSFlightDirectorOff()
}

func FSVerticalSpeedInc() error {
	slog.Info("FSVerticalSpeedInc called")
	return handler.FSVerticalSpeedInc()
}

func FSVerticalSpeedDec() error {
	slog.Info("FSVerticalSpeedDec called")
	return handler.FSVerticalSpeedDec()
}
