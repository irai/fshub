package fs

// FS2020 implements the FlightSimulatorInterface for Microsoft Flight Simulator 2020 using SimConnect.
type FS2020 struct {
	handler *SimConnectHandler
}

const AXIS_RESOLUTION = 16384 // 14 bits

func validateAxisValue(value int) int {
	if value >= AXIS_RESOLUTION {
		value = AXIS_RESOLUTION - 1
	} else if value < 0 {
		value = 0
	}

	return value
}

var _ FlightSimulatorInterface = &FS2020{}

func NewFS2020() (*FS2020, error) {
	h := &FS2020{}
	var err error
	if h.handler, err = NewSimConnectHandler(); err != nil {
		return nil, err
	}

	return h, nil
}

func (h *FS2020) Close() error {
	if h.handler == nil {
		return nil
	}
	err := h.handler.Close()
	return err
}

func (h *FS2020) Name() string {
	return "FS2020"
}

func (h *FS2020) GetCoreInstruments() CoreInstruments {
	return h.handler.coreInstruments
}
func (h *FS2020) GetFlight() Flight {
	return h.handler.flight
}

func (h *FS2020) GetLandingGear() LandingGear {
	return h.handler.aircraftLandingGear
}

func (h *FS2020) GetEngine(number int) Engine {
	return h.handler.aircraftEngine1
}

func (h *FS2020) GetAutopilot() Autopilot {
	return h.handler.aircraftAutopilot
}
func (h *FS2020) GetRadio() Radio {
	return h.handler.aircraftRadio
}

func (h *FS2020) RegisterNotification(id string, notification string, f func() error) error {
	return h.handler.notification.register(id, notification, f)
}

func (h *FS2020) IsFlying() bool {
	return h.handler.Running && !h.handler.Paused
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
	return h.handler.TransmitClientEvent(h.handler.simEvents["HEADING_BUG_SET"], uint32(h.handler.coreInstruments.HeadingIndicator))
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

func (h *FS2020) FSSetFlaps(pos float32) error {
	if int(pos) <= h.handler.aircraft.NumberFlapPositions {
		return h.handler.TransmitClientEvent(h.handler.simEvents["FLAPS_SET"], uint32(int(pos)*AXIS_RESOLUTION/h.handler.aircraft.NumberFlapPositions))
	}
	// if not a position then it is a percentage
	return h.handler.TransmitClientEvent(h.handler.simEvents["FLAPS_SET"], uint32(pos*AXIS_RESOLUTION/100))
}

func (h *FS2020) FSSetSpoilers(percentage float32) error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["SPOILERS_SET"], uint32(AXIS_RESOLUTION/100*percentage))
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

func (h *FS2020) FSSetParkBrake(value float32) error {
	if value != 0 {
		return h.handler.TransmitClientEvent(h.handler.simEvents["PARKING_BRAKE_SET"], 1)
	}
	return h.handler.TransmitClientEvent(h.handler.simEvents["PARKING_BRAKE_SET"], 0)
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

func (h *FS2020) FSSetPitotHeat(value float32) error {
	if value == 0 {
		return h.handler.TransmitClientEvent(h.handler.simEvents["PITOT_HEAT_OFF"], 0)
	}
	return h.handler.TransmitClientEvent(h.handler.simEvents["PITOT_HEAT_ON"], 0)
}

func (h *FS2020) FSSetFuelPump(index uint32, value float32) error {
	switch value {
	case 0: // pump off
		if h.handler.aircraft.NewFuelSystem { // newer and complex aircraft
			return h.handler.TransmitClientEvent(h.handler.simEvents["FUELSYSTEM_PUMP_OFF"], 1) // FUEL_SYSTEM - P28A fuel pump
		}

		if h.handler.aircraftEngine1.FuelPump {
			return h.handler.TransmitClientEvent(h.handler.simEvents["FUEL_PUMP"], 0) // toggle - legacy FUEL cessna 182 fueld pump
		}
	default:

		if h.handler.aircraft.NewFuelSystem { // newer and complex aircraft
			return h.handler.TransmitClientEvent(h.handler.simEvents["FUELSYSTEM_PUMP_ON"], 1) // FUEL_SYSTEM - P28A fuel pump
		}

		// toggle - used in simple aircraft
		// cessna 182, diamond da40
		if !h.handler.aircraftEngine1.FuelPump {
			return h.handler.TransmitClientEvent(h.handler.simEvents["FUEL_PUMP"], 0)
		}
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

func (h *FS2020) FSSetCarbyHeat(value float32) error {
	if value == 0 {
		return h.handler.TransmitClientEvent(h.handler.simEvents["ANTI_ICE_OFF"], 1)
		// return h.handler.TransmitClientEvent(h.handler.simEvents["ANTI_ICE_SET"], 0)
	}
	// not working on diamond da40
	return h.handler.TransmitClientEvent(h.handler.simEvents["ANTI_ICE_ON"], 0)
	// return h.handler.TransmitClientEvent(h.handler.simEvents["ANTI_ICE_SET"], 1)
}

func (h *FS2020) FSAtcOn() error {
	return nil
}

func (h *FS2020) FSAtcOff() error {
	return nil
}

func (h *FS2020) FSSetThrotle(index uint32, percentage float32) error {
	switch index {
	case 1:
		return h.handler.TransmitClientEvent(h.handler.simEvents["THROTTLE1_SET"], uint32(AXIS_RESOLUTION*percentage/100))
	case 2:
		return h.handler.TransmitClientEvent(h.handler.simEvents["THROTTLE2_SET"], uint32(AXIS_RESOLUTION*percentage/100))
	case 3:
		return h.handler.TransmitClientEvent(h.handler.simEvents["THROTTLE3_SET"], uint32(AXIS_RESOLUTION*percentage/100))
	case 4:
		return h.handler.TransmitClientEvent(h.handler.simEvents["THROTTLE4_SET"], uint32(AXIS_RESOLUTION*percentage/100))
	default:
		return h.handler.TransmitClientEvent(h.handler.simEvents["THROTTLE_SET"], uint32(AXIS_RESOLUTION*percentage/100))
	}
}

func (h *FS2020) FSSetReverseTrust(index uint32, percentage float32) error {
	// negative value sets reverse thrust
	// tested with King Air 350i and TBM930
	return h.handler.TransmitClientEvent(h.handler.simEvents["THROTTLE_SET"], uint32(AXIS_RESOLUTION*percentage/100*-1))

}

func (h *FS2020) FSSetMixture(index uint32, percentage float32) error {
	switch index {
	case 1:
		return h.handler.TransmitClientEvent(h.handler.simEvents["MIXTURE1_SET"], uint32(AXIS_RESOLUTION*percentage/100))
	case 2:
		return h.handler.TransmitClientEvent(h.handler.simEvents["MIXTURE2_SET"], uint32(AXIS_RESOLUTION*percentage/100))
	case 3:
		return h.handler.TransmitClientEvent(h.handler.simEvents["MIXTURE3_SET"], uint32(AXIS_RESOLUTION*percentage/100))
	case 4:
		return h.handler.TransmitClientEvent(h.handler.simEvents["MIXTURE4_SET"], uint32(AXIS_RESOLUTION*percentage/100))
	default:
		return h.handler.TransmitClientEvent(h.handler.simEvents["MIXTURE_SET"], uint32(AXIS_RESOLUTION*percentage/100))
	}
}

func (h *FS2020) FSSetPropellerPitch(index uint32, percentage float32) error {
	switch index {
	case 1:
		return h.handler.TransmitClientEvent(h.handler.simEvents["PROP_PITCH1_SET"], uint32(AXIS_RESOLUTION*percentage/100))
	case 2:
		return h.handler.TransmitClientEvent(h.handler.simEvents["PROP_PITCH2_SET"], uint32(AXIS_RESOLUTION*percentage/100))
	case 3:
		return h.handler.TransmitClientEvent(h.handler.simEvents["PROP_PITCH3_SET"], uint32(AXIS_RESOLUTION*percentage/100))
	case 4:
		return h.handler.TransmitClientEvent(h.handler.simEvents["PROP_PITCH4_SET"], uint32(AXIS_RESOLUTION*percentage/100))
	default:
		return h.handler.TransmitClientEvent(h.handler.simEvents["PROP_PITCH_SET"], uint32(AXIS_RESOLUTION*percentage/100))
	}
}

func (h *FS2020) FSSetElevatorTrim(value float32) error {
	if value > 0 {
		return h.handler.TransmitClientEvent(h.handler.simEvents["ELEV_TRIM_UP"], 1)
	}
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
