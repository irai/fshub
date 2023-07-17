package simconnect

import (
	"fmt"

	"github.com/irai/fshub/fs"
)

type FlightSimulator struct {
	handler *SimConnectHandler
}

var _ fs.FlightSimulatorInterface = &FlightSimulator{}

func NewFlightSimulatorProxy(h *SimConnectHandler) *FlightSimulator {
	return &FlightSimulator{handler: h}
}

func (fs *FlightSimulator) FSCom1Com2Toggle() error {
	fmt.Println("FSCom1Com2Toggle called")
	return nil
}

func (fs *FlightSimulator) FSComRadioSwap() error {
	fmt.Println("FSComRadioSwap called")
	return nil
}

func (fs *FlightSimulator) FSComRadioWholeDec() error {
	fmt.Println("FSComRadioWholeDec called")
	return nil
}

func (fs *FlightSimulator) FSComRadioWholeInc() error {
	fmt.Println("FSComRadioWholeInc called")
	return nil
}

func (fs *FlightSimulator) FSComRadioFractDec() error {
	fmt.Println("FSComRadioFractDec called")
	return nil
}

func (fs *FlightSimulator) FSComRadioFractInc() error {
	fmt.Println("FSComRadioFractInc called")
	return nil
}

func (fs *FlightSimulator) FSMasterOn() error {
	fmt.Println("FSMasterOn called")
	return nil
}

func (fs *FlightSimulator) FSMasterOff() error {
	fmt.Println("FSMasterOff called")
	return nil
}

func (fs *FlightSimulator) FSAlternatorOn() error {
	fmt.Println("FSAlternatorOn called")
	return nil
}

func (fs *FlightSimulator) FSAlternatorOff() error {
	fmt.Println("FSAlternatorOff called")
	return nil
}

func (fs *FlightSimulator) FSSetHeadingBug() error {
	fmt.Println("FSSetHeadingBug called")
	return nil
}

func (fs *FlightSimulator) FSIncHeadingBug() error {
	fmt.Println("FSIncHeadingBug called")
	return nil
}

func (fs *FlightSimulator) FSDecHeadingBug() error {
	fmt.Println("FSDecHeadingBug called")
	return nil
}

func (fs *FlightSimulator) FSDecAltitude() error {
	fmt.Println("FSDecAltitude called")
	return nil
}

func (fs *FlightSimulator) FSIncAltitude() error {
	fmt.Println("FSIncAltitude called")
	return nil
}

func (fs *FlightSimulator) FSFlapsFull() error {
	fmt.Println("FSFlapsFull called")
	return nil
}

func (fs *FlightSimulator) FSFlaps10() error {
	fmt.Println("FSFlaps10 called")
	return nil
}

func (fs *FlightSimulator) FSFlaps20() error {
	fmt.Println("FSFlaps20 called")
	return nil
}

func (fs *FlightSimulator) FSFlapsRetract() error {
	fmt.Println("FSFlapsRetract called")
	return nil
}

func (fs *FlightSimulator) FSMagsOff() error {
	fmt.Println("FSMagsOff called")
	return nil
}

func (fs *FlightSimulator) FSRightMagON() error {
	fmt.Println("FSRightMagON called")
	return nil
}

func (fs *FlightSimulator) FSLeftMagON() error {
	fmt.Println("FSLeftMagON called")
	return nil
}

func (fs *FlightSimulator) FSBothMags() error {
	fmt.Println("FSBothMags called")
	return nil
}

func (fs *FlightSimulator) FSEngineStart() error {
	fmt.Println("FSEngineStart called")
	return nil
}

func (fs *FlightSimulator) FSParkBrakeToggle() error {
	fmt.Println("FSParkBrakeToggle called")
	return nil
}

func (fs *FlightSimulator) FSFuelBothTanks() error {
	fmt.Println("FSFuelBothTanks called")
	return nil
}

func (fs *FlightSimulator) FSFuelOff() error {
	fmt.Println("FSFuelOff called")
	return nil
}

func (fs *FlightSimulator) FSFuelOn() error {
	fmt.Println("FSFuelOn called")
	return nil
}

func (fs *FlightSimulator) FSFuelLeftTank() error {
	fmt.Println("FSFuelLeftTank called")
	return nil
}

func (fs *FlightSimulator) FSFuelRightTank() error {
	fmt.Println("FSFuelRightTank called")
	return nil
}

func (fs *FlightSimulator) FSStrobeLightOn() error {
	fmt.Println("FSStrobeLightOn called")
	return nil
}

func (fs *FlightSimulator) FSStrobeLightOff() error {
	fmt.Println("FSStrobeLightOff called")
	return nil
}

func (fs *FlightSimulator) FSNavLightOn() error {
	fmt.Println("FSNavLightOn called")
	return nil
}

func (fs *FlightSimulator) FSNavLightOff() error {
	fmt.Println("FSNavLightOff called")
	return nil
}

func (fs *FlightSimulator) FSTaxiLightOn() error {
	fmt.Println("FSTaxiLightOn called")
	return nil
}

func (fs *FlightSimulator) FSTaxiLightOff() error {
	fmt.Println("FSTaxiLightOff called")
	return nil
}

func (fs *FlightSimulator) FSLandingLightOn() error {
	fmt.Println("FSLandingLightOn called")
	return nil
}

func (fs *FlightSimulator) FSLandingLightOff() error {
	fmt.Println("FSLandingLightOff called")
	return nil
}

func (fs *FlightSimulator) FSBeaconLightOn() error {
	fmt.Println("FSBeaconLightOn called")
	return nil
}

func (fs *FlightSimulator) FSBeaconLightOff() error {
	fmt.Println("FSBeaconLightOff called")
	return nil
}

func (fs *FlightSimulator) FSPitotHeatOn() error {
	fmt.Println("FSPitotHeatOn called")
	return nil
}

func (fs *FlightSimulator) FSPitotHeatOff() error {
	fmt.Println("FSPitotHeatOff called")
	return nil
}

func (fs *FlightSimulator) FSFuelPumpOn() error {
	fmt.Println("FSFuelPumpOn called")
	return nil
}

func (fs *FlightSimulator) FSFuelPumpOff() error {
	fmt.Println("FSFuelPumpOff called")
	return nil
}

func (fs *FlightSimulator) MasterBatteryOn() error {
	fmt.Println("MasterBatteryOn called")
	return nil
}

func (fs *FlightSimulator) MasterBatteryOff() error {
	fmt.Println("MasterBatteryOff called")
	return nil
}

func (fs *FlightSimulator) FSAvionicsOn() error {
	fmt.Println("FSAvionicsOn called")
	return nil
}

func (fs *FlightSimulator) FSAvionicsOff() error {
	fmt.Println("FSAvionicsOff called")
	return nil
}

func (fs *FlightSimulator) FSGearUp() error {
	fmt.Println("FSGearUp called")
	return nil
}

func (fs *FlightSimulator) FSGearDown() error {
	fmt.Println("FSGearDown called")
	return nil
}

func (fs *FlightSimulator) FSCarbyHeatOn() error {
	fmt.Println("FSCarbyHeatOn called")
	return nil
}

func (fs *FlightSimulator) FSCarbyHeatOff() error {
	fmt.Println("FSCarbyHeatOff called")
	return nil
}

func (fs *FlightSimulator) FSAtcOn() error {
	fmt.Println("FSAtcOn called")
	return nil
}

func (fs *FlightSimulator) FSAtcOff() error {
	fmt.Println("FSAtcOff called")
	return nil
}

func (fs *FlightSimulator) FSSetThrotleMax() error {
	fmt.Println("FSSetThrotleMax called")
	return nil
}

func (fs *FlightSimulator) FSSetThrotleMin() error {
	fmt.Println("FSSetThrotleMin called")
	return nil
}

func (fs *FlightSimulator) FSSetThrotle(value int) error {
	fmt.Println("FSSetThrotle called with value: ", value)
	return nil
}

func (fs *FlightSimulator) FSSetMixtureMax() error {
	fmt.Println("FSSetMixtureMax called")
	return nil
}

func (fs *FlightSimulator) FSSetMixtureMin() error {
	fmt.Println("FSSetMixtureMin called")
	return nil
}

func (fs *FlightSimulator) FSSetMixture(value int) error {
	fmt.Println("FSSetMixture called with value: ", value)
	return nil
}

func (fs *FlightSimulator) FSSetPropellerPitchMax() error {
	fmt.Println("FSSetPropellerPitchMax called")
	return nil
}

func (fs *FlightSimulator) FSSetPropellerPitchMin() error {
	fmt.Println("FSSetPropellerPitchMin called")
	return nil
}

func (fs *FlightSimulator) FSSetPropellerPitch(value int) error {
	fmt.Println("FSSetPropellerPitch called with value: ", value)
	return nil
}

func (fs *FlightSimulator) FSElevatorTrimUp() error {
	fmt.Println("FSElevatorTrimUp called")
	return nil
}

func (fs *FlightSimulator) ElevatorTrimDown() error {
	fmt.Println("ElevatorTrimDown called")
	return nil
}

func (fs *FlightSimulator) FSAutoPilotToggle() error {
	fmt.Println("FSAutoPilotToggle called")
	return nil
}

func (fs *FlightSimulator) FSAPHeadingHoldToggle() error {
	fmt.Println("FSAPHeadingHoldToggle called")
	return nil
}

func (fs *FlightSimulator) FSAPAltitudeHoldToggle() error {
	fmt.Println("FSAPAltitudeHoldToggle called")
	return nil
}
