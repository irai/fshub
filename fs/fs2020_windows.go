package fs

import (
	"github.com/grumpypixel/msfs2020-simconnect-go/simconnect"
)

// FS2020 implements the FlightSimulatorInterface for Microsoft Flight Simulator 2020 using SimConnect.
type FS2020 struct {
	handler *SimConnectHandler
}

var _ FlightSimulatorInterface = &FS2020{}

func NewFS2020() (*FS2020, error) {
	h := &FS2020{}
	var err error
	if h.handler, err = NewSimConnectHandler(); err != nil {
		return nil, err
	}
	setDefaultHandler(h)

	return h, nil
}

func (h *FS2020) Close() error {
	if h.handler == nil {
		return nil
	}
	return h.handler.Close()
}

func (h *FS2020) GetPlanePosition() PlanePosition {
	return h.handler.aircraftPosition
}
func (h *FS2020) GetLandingGear() LandingGear {
	return h.handler.aircraftLandingGear
}

func (h *FS2020) RegisterNotification(id string, notification string, f func() error) error {
	return h.handler.registerNotification(id, notification, f)
}

func (h *FS2020) IsFlying() bool {
	return h.handler.Running && (h.handler.Paused == false)
}

func (h *FS2020) ListenAndServe() error {
	h.handler.ListenAndServe()
	return nil
}

func (h *FS2020) FSCom1Com2Toggle() error {
	if h.handler.ActiveRadio.Name == "COM1" {
		h.handler.SetCommRadio("COM2")
	} else {
		h.handler.SetCommRadio("COM1")
	}
	return nil
}

func (h *FS2020) FSComRadioSwap() error {
	return h.handler.TransmitClientEvent(h.handler.ActiveRadio.swap, 0)
}

func (h *FS2020) FSComRadioWholeDec() error {
	return h.handler.TransmitClientEvent(h.handler.ActiveRadio.wholeDec, 0)
}

func (h *FS2020) FSComRadioWholeInc() error {
	return h.handler.TransmitClientEvent(h.handler.ActiveRadio.wholeInc, 0)
}

func (h *FS2020) FSComRadioFractDec() error {
	return h.handler.TransmitClientEvent(h.handler.ActiveRadio.fracDec, 0)
}

func (h *FS2020) FSComRadioFractInc() error {
	return h.handler.TransmitClientEvent(h.handler.ActiveRadio.fracInc, 0)
}

func (h *FS2020) FSMasterOn() error {
	return nil
}

func (h *FS2020) FSMasterOff() error {
	return nil
}

func (h *FS2020) FSAlternatorOn() error {
	return nil
}

func (h *FS2020) FSAlternatorOff() error {
	return nil
}

func (h *FS2020) FSSetHeadingBug() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["HEADING_BUG_SET"], simconnect.DWord(h.handler.aircraftPosition.Heading))
}

func (h *FS2020) FSIncHeadingBug() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["HEADING_BUG_INC"], 1)
}

func (h *FS2020) FSDecHeadingBug() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["HEADING_BUG_DEC"], 1)
}

func (h *FS2020) FSDecAltitude() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_ALT_VAR_DEC"], 1)
}

func (h *FS2020) FSIncAltitude() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_ALT_VAR_INC"], 1)
}

func (h *FS2020) FSFlapsFull() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["FLAPS_DOWN"], 1)
}

func (h *FS2020) FSFlaps1() error {
	if h.handler.aircraft.NumberFlapPositions >= 1 {
		return h.handler.TransmitClientEvent(h.handler.simEvents["FLAPS_SET"], simconnect.DWord(1*AXIS_RANGE/h.handler.aircraft.NumberFlapPositions))
	}
	return nil
}

func (h *FS2020) FSFlaps2() error {
	if h.handler.aircraft.NumberFlapPositions >= 2 {
		return h.handler.TransmitClientEvent(h.handler.simEvents["FLAPS_SET"], simconnect.DWord(2*AXIS_RANGE/h.handler.aircraft.NumberFlapPositions))
	}
	return nil
}

func (h *FS2020) FSFlapsRetract() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["FLAPS_UP"], 1)
}

func (h *FS2020) FSSetSpoiler(value int) error {
	value = potValueToSimConnectValue(value)
	return h.handler.TransmitClientEvent(h.handler.simEvents["SPOILERS_SET"], simconnect.DWord(value))
}

func (h *FS2020) FSMagsOff() error {
	return nil
}

func (h *FS2020) FSRightMagON() error {
	return nil
}

func (h *FS2020) FSLeftMagON() error {
	return nil
}

func (h *FS2020) FSBothMags() error {
	return nil
}

func (h *FS2020) FSEngineStart() error {
	return nil
}

func (h *FS2020) FSParkBrakeOn() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["PARKING_BRAKE_SET"], 0)
}

func (h *FS2020) FSParkBrakeOff() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["PARKING_BRAKE_SET"], 1)
}

func (h *FS2020) FSFuelBothTanks() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["FUEL_SELECTOR_ALL"], 1)
}

func (h *FS2020) FSFuelOff() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["SHUTOFF_VALVE_TOGGLE"], 1)
}

func (h *FS2020) FSFuelOn() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["FUEL_SELECTOR_ALL"], 1)
}

func (h *FS2020) FSFuelLeftTank() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["FUEL_SELECTOR_LEFT"], 1)
}

func (h *FS2020) FSFuelRightTank() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["FUEL_SELECTOR_RIGHT"], 1)
}

func (h *FS2020) FSStrobeLightOn() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["STROBES_ON"], 0)
}

func (h *FS2020) FSStrobeLightOff() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["STROBES_OFF"], 0)
}

func (h *FS2020) FSNavLightOn() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["NAV_LIGHTS_ON"], 0)
}

func (h *FS2020) FSNavLightOff() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["NAV_LIGHTS_OFF"], 0)
}

func (h *FS2020) FSTaxiLightOn() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["TAXI_LIGHTS_ON"], 0)
}

func (h *FS2020) FSTaxiLightOff() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["TAXI_LIGHTS_OFF"], 0)
}

func (h *FS2020) FSLandingLightOn() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["LANDING_LIGHTS_ON"], 0)
}

func (h *FS2020) FSLandingLightOff() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["LANDING_LIGHTS_OFF"], 0)
}

func (h *FS2020) FSBeaconLightOn() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["BEACON_LIGHTS_ON"], 0)
}

func (h *FS2020) FSBeaconLightOff() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["BEACON_LIGHTS_OFF"], 0)
}

func (h *FS2020) FSPitotHeatOn() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["PITOT_HEAT_ON"], 0)
}

func (h *FS2020) FSPitotHeatOff() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["PITOT_HEAT_OFF"], 0)
}

func (h *FS2020) FSFuelPumpOn() error {
	if h.handler.aircraft.NewFuelSystem { // newer and complex aircraft
		return h.handler.TransmitClientEvent(h.handler.simEvents["FUELSYSTEM_PUMP_ON"], 1) // FUEL_SYSTEM - P28A fuel pump
	}

	// toggle - used in simple aircraft
	// cessna 182, diamond da40
	if !h.handler.aircraftEngine1.FuelPump {
		return h.handler.TransmitClientEvent(h.handler.simEvents["FUEL_PUMP"], 0)
	}
	return nil

}

func (h *FS2020) FSFuelPumpOff() error {
	if h.handler.aircraft.NewFuelSystem { // newer and complex aircraft
		return h.handler.TransmitClientEvent(h.handler.simEvents["FUELSYSTEM_PUMP_OFF"], 1) // FUEL_SYSTEM - P28A fuel pump
	}

	if h.handler.aircraftEngine1.FuelPump {
		return h.handler.TransmitClientEvent(h.handler.simEvents["FUEL_PUMP"], 0) // toggle - legacy FUEL cessna 182 fueld pump
	}
	return nil
}

func (h *FS2020) MasterBatteryOn() error {
	return nil
}

func (h *FS2020) MasterBatteryOff() error {
	return nil
}

func (h *FS2020) FSAvionicsOn() error {
	return nil
}

func (h *FS2020) FSAvionicsOff() error {
	return nil
}

func (h *FS2020) FSGearUp() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["GEAR_UP"], 1)
}

func (h *FS2020) FSGearDown() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["GEAR_DOWN"], 1)
}

func (h *FS2020) FSCarbyHeatOn() error {
	// not working on diamond da40
	return h.handler.TransmitClientEvent(h.handler.simEvents["ANTI_ICE_ON"], 0)
	// return h.handler.TransmitClientEvent(h.handler.simEvents["ANTI_ICE_SET"], 1)
}

func (h *FS2020) FSCarbyHeatOff() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["ANTI_ICE_OFF"], 1)
	// return h.handler.TransmitClientEvent(h.handler.simEvents["ANTI_ICE_SET"], 0)
}

func (h *FS2020) FSAtcOn() error {
	return nil
}

func (h *FS2020) FSAtcOff() error {
	return nil
}

func (h *FS2020) FSSetThrottleFull() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["THROTTLE_FULL"], 1)
}

func (h *FS2020) FSSetThrottleCut() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["THROTTLE_CUT"], 0)
}

// const POT_RESOLUTION = 4096 // 12 bits
const POT_RESOLUTION = 1024 // 10 bits

func validatePotValue(value int) int {
	if value >= POT_RESOLUTION {
		value = POT_RESOLUTION - 1
	} else if value < 0 {
		value = 0
	}

	return value
}

func potValueToSimConnectValue(value int) int {
	value = validatePotValue(value)
	return value * (AXIS_RANGE / POT_RESOLUTION)
}

func (h *FS2020) FSSetReverseTrust(value int) error {
	value = potValueToSimConnectValue(value) * -1 // negative value sets reverse trust

	// tested with King Air 350i and TBM930
	return h.handler.TransmitClientEvent(h.handler.simEvents["THROTTLE_SET"], simconnect.DWord(value))

}

func (h *FS2020) FSSetThrotle(value int) error {
	value = value * (16383 / 1024) // our pot has 1024 values
	return h.handler.TransmitClientEvent(h.handler.simEvents["THROTTLE_SET"], simconnect.DWord(value))
}

func (h *FS2020) FSSetMixtureRich() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["MIXTURE_RICH"], 1)
}

func (h *FS2020) FSSetMixtureLean() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["MIXTURE_LEAN"], 1)
}

func (h *FS2020) FSSetMixture(value int) error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["MIXTURE_SET"], simconnect.DWord(value*(16383/1024)))
}

func (h *FS2020) FSSetPropellerPitchMax() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["PROP_PITCH_LO"], 0)
}

func (h *FS2020) FSSetPropellerPitchMin() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["PROP_PITCH_HI"], 0)
}

func (h *FS2020) FSSetPropellerPitch(value int) error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["PROP_PITCH_SET"], simconnect.DWord(value*(16383/1024)))
}

func (h *FS2020) FSElevatorTrimUp() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["ELEV_TRIM_UP"], 1)
}

func (h *FS2020) ElevatorTrimDown() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["ELEV_TRIM_DN"], 1)
}

func (h *FS2020) FSAutoPilotOn() error {
	if h.handler.aircraftAutopilot.Master {
		return h.FSAutoPilotOff()
	}
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_MASTER"], 0)
}
func (h *FS2020) FSAutoPilotOff() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_MASTER"], 0)
}

func (h *FS2020) FSAPHeadingHoldOn() error {
	if h.handler.aircraftAutopilot.HeadingHold {
		return h.FSAPHeadingHoldOff()
	}
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_HDG_HOLD"], 0)
}

func (h *FS2020) FSAPHeadingHoldOff() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_HDG_HOLD"], 0)
}

func (h *FS2020) FSAPAltitudeHoldOn() error {
	if h.handler.aircraftAutopilot.AltitudeHold {
		return h.FSAPAltitudeHoldOff()
	}
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_ALT_HOLD"], 0)
}

func (h *FS2020) FSAPAltitudeHoldOff() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_ALT_HOLD"], 0)
}

func (h *FS2020) FSVerticalSpeedHoldOn() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_VS_HOLD"], 0)
}
func (h *FS2020) FSVerticalSpeedHoldOff() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_VS_HOLD"], 0)
}
func (h *FS2020) FSAPApproachHoldOn() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_APR_HOLD"], 0)
}
func (h *FS2020) FSAPApproachHoldOff() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_APR_HOLD"], 0)
}
func (h *FS2020) FSAPNavHoldOn() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_NAV1_HOLD"], 0)
}
func (h *FS2020) FSAPNavHoldOff() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_NAV1_HOLD"], 0)
}

func (h *FS2020) FSFlightDirectorOn() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["TOGGLE_FLIGHT_DIRECTOR"], 0)
}

func (h *FS2020) FSFlightDirectorOff() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["TOGGLE_FLIGHT_DIRECTOR"], 0)
}

// FSVerticalSpeedInc() error
func (h *FS2020) FSVerticalSpeedInc() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_VS_VAR_INC"], 0)
}

// FSVerticalSpeedDec() error
func (h *FS2020) FSVerticalSpeedDec() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_VS_VAR_DEC"], 0)
}
