package fs

import (
	"time"

	"github.com/grumpypixel/msfs2020-simconnect-go/simconnect"
)

// FSEmpty is a dummy implementation of the FlightSimulatorInterface used for testing whitout a flight simulator instance running.
type FSEmpty struct {
}

var _ FlightSimulatorInterface = &FSEmpty{}

func NewEmptyHandler() *FSEmpty {
	h := &FSEmpty{}
	return h
}

func (h *FSEmpty) Close() error {
	return nil
}

func (h *FSEmpty) GetCoreInstruments() CoreInstruments {
	return CoreInstruments{}
}

func (h *FSEmpty) GetFlight() Flight {
	return Flight{}
}

func (h *FSEmpty) GetLandingGear() LandingGear {
	return LandingGear{}
}

func (h *FSEmpty) GetEngine(number int) Engine {
	return Engine{}
}

func (h *FSEmpty) GetAutopilot() Autopilot {
	return Autopilot{}
}
func (h *FSEmpty) GetRadio() Radio {
	return Radio{}
}

func (h *FSEmpty) RegisterNotification(id string, notification string, f func() error) error {
	return nil
}
func (h *FSEmpty) IsFlying() bool {
	return false
}

// ListenAndServe is a blocking function that will wait for a connection to the flight simulator.
func (h *FSEmpty) ListenAndServe() error {
	for {
		time.Sleep(time.Second * 3)
		simConnect := simconnect.NewSimConnect()
		if err := simConnect.Open("fshub"); err == nil {
			simConnect.Close()
			return nil
		}
	}
}

func (h *FSEmpty) FSCom1Com2Toggle() error {
	return nil
}

func (h *FSEmpty) FSComRadioSwap() error {
	return nil
}

func (h *FSEmpty) FSComRadioWholeDec() error {
	return nil
}

func (h *FSEmpty) FSComRadioWholeInc() error {
	return nil
}

func (h *FSEmpty) FSComRadioFractDec() error {
	return nil
}

func (h *FSEmpty) FSComRadioFractInc() error {
	return nil
}

func (h *FSEmpty) FSMasterOn() error {
	return nil
}

func (h *FSEmpty) FSMasterOff() error {
	return nil
}

func (h *FSEmpty) FSAlternatorOn() error {
	return nil
}

func (h *FSEmpty) FSAlternatorOff() error {
	return nil
}

func (h *FSEmpty) FSSetHeadingBug() error {
	return nil
}

func (h *FSEmpty) FSIncHeadingBug() error {
	return nil
}

func (h *FSEmpty) FSDecHeadingBug() error {
	return nil
}

func (h *FSEmpty) FSDecAltitude() error {
	return nil
}

func (h *FSEmpty) FSIncAltitude() error {
	return nil
}

func (h *FSEmpty) FSFlapsFull() error {
	return nil
}

func (h *FSEmpty) FSFlaps1() error {
	return nil
}

func (h *FSEmpty) FSFlaps2() error {
	return nil
}

func (h *FSEmpty) FSFlapsRetract() error {
	return nil
}

func (h *FSEmpty) FSSetSpoiler(value int) error {
	return nil
}

func (h *FSEmpty) FSMagsOff() error {
	return nil
}

func (h *FSEmpty) FSRightMagON() error {
	return nil
}

func (h *FSEmpty) FSLeftMagON() error {
	return nil
}

func (h *FSEmpty) FSBothMags() error {
	return nil
}

func (h *FSEmpty) FSEngineStart() error {
	return nil
}

func (h *FSEmpty) FSParkBrakeOn() error {
	return nil
}

func (h *FSEmpty) FSParkBrakeOff() error {
	return nil
}

func (h *FSEmpty) FSFuelBothTanks() error {
	return nil
}

func (h *FSEmpty) FSFuelOff() error {
	return nil
}

func (h *FSEmpty) FSFuelOn() error {
	return nil
}

func (h *FSEmpty) FSFuelLeftTank() error {
	return nil
}

func (h *FSEmpty) FSFuelRightTank() error {
	return nil
}

func (h *FSEmpty) FSStrobeLightOn() error {
	return nil
}

func (h *FSEmpty) FSStrobeLightOff() error {
	return nil
}

func (h *FSEmpty) FSNavLightOn() error {
	return nil
}

func (h *FSEmpty) FSNavLightOff() error {
	return nil
}

func (h *FSEmpty) FSTaxiLightOn() error {
	return nil
}

func (h *FSEmpty) FSTaxiLightOff() error {
	return nil
}

func (h *FSEmpty) FSLandingLightOn() error {
	return nil
}

func (h *FSEmpty) FSLandingLightOff() error {
	return nil
}

func (h *FSEmpty) FSBeaconLightOn() error {
	return nil
}

func (h *FSEmpty) FSBeaconLightOff() error {
	return nil
}

func (h *FSEmpty) FSPitotHeatOn() error {
	return nil
}

func (h *FSEmpty) FSPitotHeatOff() error {
	return nil
}

func (h *FSEmpty) FSFuelPumpOn() error {
	return nil
}

func (h *FSEmpty) FSFuelPumpOff() error {
	return nil
}

func (h *FSEmpty) MasterBatteryOn() error {
	return nil
}

func (h *FSEmpty) MasterBatteryOff() error {
	return nil
}

func (h *FSEmpty) FSAvionicsOn() error {
	return nil
}

func (h *FSEmpty) FSAvionicsOff() error {
	return nil
}

func (h *FSEmpty) FSGearUp() error {
	return nil
}

func (h *FSEmpty) FSGearDown() error {
	return nil
}

func (h *FSEmpty) FSCarbyHeatOn() error {
	return nil
}

func (h *FSEmpty) FSCarbyHeatOff() error {
	return nil
}

func (h *FSEmpty) FSAtcOn() error {
	return nil
}

func (h *FSEmpty) FSAtcOff() error {
	return nil
}

func (h *FSEmpty) FSSetThrottleFull() error {
	return nil
}

func (h *FSEmpty) FSSetThrottleCut() error {
	return nil
}

func (h *FSEmpty) FSSetThrotle(value int) error {
	return nil
}

func (h *FSEmpty) FSSetReverseTrust(value int) error {
	return nil
}

func (h *FSEmpty) FSSetMixtureRich() error {
	return nil
}

func (h *FSEmpty) FSSetMixtureLean() error {
	return nil
}

func (h *FSEmpty) FSSetMixture(value int) error {
	return nil
}

func (h *FSEmpty) FSSetPropellerPitchMax() error {
	return nil
}

func (h *FSEmpty) FSSetPropellerPitchMin() error {
	return nil
}

func (h *FSEmpty) FSSetPropellerPitch(value int) error {
	return nil
}

func (h *FSEmpty) FSElevatorTrimUp() error {
	return nil
}

func (h *FSEmpty) ElevatorTrimDown() error {
	return nil
}

func (h *FSEmpty) FSAutoPilotOn() error {
	return nil
}

func (h *FSEmpty) FSAutoPilotOff() error {
	return nil
}

func (h *FSEmpty) FSAPHeadingHoldOn() error {

	return nil
}

func (h *FSEmpty) FSAPHeadingHoldOff() error {
	return nil
}

func (h *FSEmpty) FSAPAltitudeHoldOn() error {
	return nil
}

func (h *FSEmpty) FSAPAltitudeHoldOff() error {
	return nil
}

func (h *FSEmpty) FSVerticalSpeedHoldOn() error {
	return nil
}

func (h *FSEmpty) FSVerticalSpeedHoldOff() error {
	return nil
}

func (h *FSEmpty) FSAPApproachHoldOn() error {
	return nil
}

func (h *FSEmpty) FSAPApproachHoldOff() error {
	return nil
}

func (h *FSEmpty) FSAPNavHoldOn() error {
	return nil
}

func (h *FSEmpty) FSAPNavHoldOff() error {
	return nil
}

func (h *FSEmpty) FSFlightDirectorOn() error {

	return nil
}

func (h *FSEmpty) FSFlightDirectorOff() error {

	return nil
}

func (h *FSEmpty) FSVerticalSpeedInc() error {

	return nil
}

func (h *FSEmpty) FSVerticalSpeedDec() error {

	return nil
}
