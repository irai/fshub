package lan

import "github.com/irai/fshub/fs"

type FlightSimulatorProxy struct {
	conn *TCPMessenger
}

var _ fs.FlightSimulatorInterface = &FlightSimulatorProxy{}

func NewFlightSimulatorProxy(conn *TCPMessenger) *FlightSimulatorProxy {
	return &FlightSimulatorProxy{conn: conn}
}

func (f *FlightSimulatorProxy) Close() error {
	return nil
}

func (h *FlightSimulatorProxy) GetPlanePosition() fs.PlanePosition {
	return fs.PlanePosition{}
}

func (f *FlightSimulatorProxy) sendGeneric(s string) error {
	msg := make(map[string]interface{})
	msg["type"] = s
	return f.conn.Send(msg)
}

func (f *FlightSimulatorProxy) FSCom1Com2Toggle() error {
	return f.sendGeneric("FSCom1Com2Toggle")
}

func (f *FlightSimulatorProxy) FSComRadioSwap() error {
	return f.sendGeneric("FSComRadioSwap")
}

func (f *FlightSimulatorProxy) FSComRadioWholeDec() error {
	return f.sendGeneric("FSComRadioWholeDec")
}

func (f *FlightSimulatorProxy) FSComRadioWholeInc() error {
	return f.sendGeneric("FSComRadioWholeInc")
}

func (f *FlightSimulatorProxy) FSComRadioFractDec() error {
	return f.sendGeneric("FSComRadioFractDec")
}

func (f *FlightSimulatorProxy) FSComRadioFractInc() error {
	return f.sendGeneric("FSComRadioFractInc")
}

func (f *FlightSimulatorProxy) FSMasterOn() error {
	return f.sendGeneric("FSMasterOn")
}

func (f *FlightSimulatorProxy) FSMasterOff() error {
	return f.sendGeneric("FSMasterOff")
}

func (f *FlightSimulatorProxy) FSAlternatorOn() error {
	return f.sendGeneric("FSAlternatorOn")
}

func (f *FlightSimulatorProxy) FSAlternatorOff() error {
	return f.sendGeneric("FSAlternatorOff")
}

func (f *FlightSimulatorProxy) FSSetHeadingBug() error {
	return f.sendGeneric("HEADING_BUG_INC")
}

func (f *FlightSimulatorProxy) FSIncHeadingBug() error {
	msg := make(map[string]interface{})
	msg["type"] = "HEADING_BUG_INC"
	msg["value"] = 1
	return f.conn.Send(msg)
}

func (f *FlightSimulatorProxy) FSDecHeadingBug() error {
	msg := make(map[string]interface{})
	msg["type"] = "HEADING_BUG_DEC"
	msg["value"] = -1
	return f.conn.Send(msg)
}

func (f *FlightSimulatorProxy) FSDecAltitude() error {
	return f.sendGeneric("FSDecAltitude")
}

func (f *FlightSimulatorProxy) FSIncAltitude() error {
	return f.sendGeneric("FSIncAltitude")
}

func (f *FlightSimulatorProxy) FSFlapsFull() error {
	return f.sendGeneric("FSFlapsFull")
}

func (f *FlightSimulatorProxy) FSFlaps10() error {
	return f.sendGeneric("FSFlaps10")
}

func (f *FlightSimulatorProxy) FSFlaps20() error {
	return f.sendGeneric("FSFlaps20")
}

func (f *FlightSimulatorProxy) FSFlapsRetract() error {
	return f.sendGeneric("FSFlapsRetract")
}

func (f *FlightSimulatorProxy) FSMagsOff() error {
	return f.sendGeneric("FSMagsOff")
}

func (f *FlightSimulatorProxy) FSRightMagON() error {
	return f.sendGeneric("FSRightMagON")
}

func (f *FlightSimulatorProxy) FSLeftMagON() error {
	return f.sendGeneric("FSLeftMagON")
}

func (f *FlightSimulatorProxy) FSBothMags() error {
	return f.sendGeneric("FSBothMags")
}

func (f *FlightSimulatorProxy) FSEngineStart() error {
	return f.sendGeneric("FSEngineStart")
}

func (f *FlightSimulatorProxy) FSParkBrakeOn() error {
	return f.sendGeneric("FSParkBrakeOn")
}
func (f *FlightSimulatorProxy) FSParkBrakeOff() error {
	return f.sendGeneric("FSParkBrakeOff")
}

func (f *FlightSimulatorProxy) FSFuelBothTanks() error {
	return f.sendGeneric("FSFuelBothTanks")
}

func (f *FlightSimulatorProxy) FSFuelOff() error {
	return f.sendGeneric("FSFuelOff")
}

func (f *FlightSimulatorProxy) FSFuelOn() error {
	return f.sendGeneric("FSFuelOn")
}

func (f *FlightSimulatorProxy) FSFuelLeftTank() error {
	return f.sendGeneric("FSFuelLeftTank")
}

func (f *FlightSimulatorProxy) FSFuelRightTank() error {
	return f.sendGeneric("FSFuelRightTank")
}

func (f *FlightSimulatorProxy) FSStrobeLightOn() error {
	return f.sendGeneric("FSStrobeLightOn")
}

func (f *FlightSimulatorProxy) FSStrobeLightOff() error {
	return f.sendGeneric("FSStrobeLightOff")
}

func (f *FlightSimulatorProxy) FSNavLightOn() error {
	return f.sendGeneric("FSNavLightOn")
}

func (f *FlightSimulatorProxy) FSNavLightOff() error {
	return f.sendGeneric("FSNavLightOff")
}

func (f *FlightSimulatorProxy) FSTaxiLightOn() error {
	return f.sendGeneric("FSTaxiLightOn")
}

func (f *FlightSimulatorProxy) FSTaxiLightOff() error {
	return f.sendGeneric("FSTaxiLightOff")
}

func (f *FlightSimulatorProxy) FSLandingLightOn() error {
	return f.sendGeneric("FSLandingLightOn")
}

func (f *FlightSimulatorProxy) FSLandingLightOff() error {
	return f.sendGeneric("FSLandingLightOff")
}

func (f *FlightSimulatorProxy) FSBeaconLightOn() error {
	return f.sendGeneric("FSBeaconLightOn")
}

func (f *FlightSimulatorProxy) FSBeaconLightOff() error {
	return f.sendGeneric("FSBeaconLightOff")
}

func (f *FlightSimulatorProxy) FSPitotHeatOn() error {
	return f.sendGeneric("FSPitotHeatOn")
}

func (f *FlightSimulatorProxy) FSPitotHeatOff() error {
	return f.sendGeneric("FSPitotHeatOff")
}

func (f *FlightSimulatorProxy) FSFuelPumpOn() error {
	return f.sendGeneric("FSFuelPumpOn")
}

func (f *FlightSimulatorProxy) FSFuelPumpOff() error {
	return f.sendGeneric("FSFuelPumpOff")
}

func (f *FlightSimulatorProxy) MasterBatteryOn() error {
	return f.sendGeneric("MasterBatteryOn")
}

func (f *FlightSimulatorProxy) MasterBatteryOff() error {
	return f.sendGeneric("MasterBatteryOff")
}

func (f *FlightSimulatorProxy) FSAvionicsOn() error {
	return f.sendGeneric("FSAvionicsOn")
}

func (f *FlightSimulatorProxy) FSAvionicsOff() error {
	return f.sendGeneric("FSAvionicsOff")
}

func (f *FlightSimulatorProxy) FSGearUp() error {
	return f.sendGeneric("FSGearUp")
}

func (f *FlightSimulatorProxy) FSGearDown() error {
	return f.sendGeneric("FSGearDown")
}

func (f *FlightSimulatorProxy) FSCarbyHeatOn() error {
	return f.sendGeneric("FSCarbyHeatOn")
}

func (f *FlightSimulatorProxy) FSCarbyHeatOff() error {
	return f.sendGeneric("FSCarbyHeatOff")
}

func (f *FlightSimulatorProxy) FSAtcOn() error {
	return nil
}

func (f *FlightSimulatorProxy) FSAtcOff() error {
	return nil
}

func (f *FlightSimulatorProxy) FSSetThrottleFull() error {
	return nil
}

func (f *FlightSimulatorProxy) FSSetThrottleCut() error {
	return nil
}

func (f *FlightSimulatorProxy) FSSetThrotle(value int) error {
	return nil
}

func (f *FlightSimulatorProxy) FSSetMixtureRich() error {
	return nil
}

func (f *FlightSimulatorProxy) FSSetMixtureLean() error {
	return nil
}

func (f *FlightSimulatorProxy) FSSetMixture(value int) error {
	return nil
}

func (f *FlightSimulatorProxy) FSSetPropellerPitchMax() error {
	return nil
}

func (f *FlightSimulatorProxy) FSSetPropellerPitchMin() error {
	return nil
}

func (f *FlightSimulatorProxy) FSSetPropellerPitch(value int) error {
	return nil
}

func (f *FlightSimulatorProxy) FSElevatorTrimUp() error {
	return f.sendGeneric("FSElevatorTrimUp")
}

func (f *FlightSimulatorProxy) ElevatorTrimDown() error {
	return f.sendGeneric("ElevatorTrimDown")
}

func (f *FlightSimulatorProxy) FSAutoPilotOn() error {
	return f.sendGeneric("FSAutoPilotOn")
}
func (f *FlightSimulatorProxy) FSAutoPilotOff() error {
	return f.sendGeneric("FSAutoPilotOff")
}

func (f *FlightSimulatorProxy) FSAPHeadingHoldOn() error {
	return nil
}
func (f *FlightSimulatorProxy) FSAPHeadingHoldOff() error {
	return nil
}

func (f *FlightSimulatorProxy) FSAPAltitudeHoldOn() error {
	return nil
}
func (f *FlightSimulatorProxy) FSAPAltitudeHoldOff() error {
	return nil
}

// add all missing interface methods
func (f *FlightSimulatorProxy) FSAPNavHoldOn() error {
	return nil
}
func (f *FlightSimulatorProxy) FSAPNavHoldOff() error {
	return nil
}
func (f *FlightSimulatorProxy) FSAPApproachHoldOn() error {
	return nil
}
func (f *FlightSimulatorProxy) FSAPApproachHoldOff() error {
	return nil
}
func (f *FlightSimulatorProxy) FSFlightDirectorOn() error {
	return nil
}
func (f *FlightSimulatorProxy) FSFlightDirectorOff() error {
	return nil
}
func (f *FlightSimulatorProxy) FSVerticalSpeedHoldOn() error {
	return nil
}
func (f *FlightSimulatorProxy) FSVerticalSpeedHoldOff() error {
	return nil
}
func (f *FlightSimulatorProxy) FSVerticalSpeedInc() error {
	return nil
}
func (f *FlightSimulatorProxy) FSVerticalSpeedDec() error {
	return nil
}
func (f *FlightSimulatorProxy) FSIncAltitudeHold() error {
	return nil
}
func (f *FlightSimulatorProxy) FSDecAltitudeHold() error {
	return nil
}
func (f *FlightSimulatorProxy) FSIncHeadingHold() error {
	return nil
}
func (f *FlightSimulatorProxy) FSDecHeadingHold() error {
	return nil
}
func (f *FlightSimulatorProxy) FSIncHeading() error {
	return nil
}
func (f *FlightSimulatorProxy) FSDecHeading() error {
	return nil
}
