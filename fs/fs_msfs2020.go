package fs

import (
	"time"

	"github.com/irai/fshub/simconnect"
)

var _ FlightSimulatorInterface = &FS2020{}

func NewFS2020() (*FS2020, error) {
	var err error
	fs := &FS2020{simEvents: make(map[string]*simEvent)}
	if fs.simConnect, err = simconnect.Open("fshub", simconnect.DefaultAddr); err != nil {
		return nil, err
	}

	if err := fs.setupVars(); err != nil {
		fs.Close()
		return nil, err
	}

	if err := fs.setupEvents(); err != nil {
		fs.Close()
		return nil, err
	}

	fs.notification = NewNotification()

	return fs, nil
}

func (s *FS2020) Close() error {
	s.shutdown = true
	time.Sleep(500 * time.Millisecond)
	return s.simConnect.Close()
}

func (h *FS2020) Name() string {
	return "SimConnectHandler"
}

func (h *FS2020) GetCoreInstruments() CoreInstruments {
	return h.coreInstruments
}
func (h *FS2020) GetFlight() Flight {
	return h.flight
}

func (h *FS2020) GetLandingGear() LandingGear {
	return h.aircraftLandingGear
}

func (h *FS2020) GetEngine(number int) Engine {
	return h.aircraftEngine1
}

func (h *FS2020) GetAutopilot() Autopilot {
	return h.aircraftAutopilot
}
func (h *FS2020) GetRadio() Radio {
	return h.aircraftRadio
}

func (h *FS2020) RegisterNotification(id string, notification string, f func() error) error {
	return h.notification.register(id, notification, f)
}

func (h *FS2020) IsFlying() bool {
	return h.Running && !h.Paused
}

func (h *FS2020) FSCom1Com2Toggle() error {
	if h.activeRadio.Name == "COM1" {
		h.SetCommRadio("COM2")
	} else {
		h.SetCommRadio("COM1")
	}
	return nil
}

func (h *FS2020) FSComRadioSwap() error {
	return h.transmitClientEvent(h.activeRadio.swap, 0)
}

func (h *FS2020) FSComRadioWholeDec() error {
	return h.transmitClientEvent(h.activeRadio.wholeDec, 0)
}

func (h *FS2020) FSComRadioWholeInc() error {
	return h.transmitClientEvent(h.activeRadio.wholeInc, 0)
}

func (h *FS2020) FSComRadioFractDec() error {
	return h.transmitClientEvent(h.activeRadio.fracDec, 0)
}

func (h *FS2020) FSComRadioFractInc() error {
	return h.transmitClientEvent(h.activeRadio.fracInc, 0)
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

func (h *FS2020) FSSetHeadingBug(value float32) error {
	return h.transmitClientEvent(h.simEvents["HEADING_BUG_SET"], uint32(h.coreInstruments.HeadingIndicator))
}

func (h *FS2020) FSIncHeadingBug(value float32) error {
	if value > 0 {
		return h.transmitClientEvent(h.simEvents["HEADING_BUG_INC"], 1)
	}
	return h.transmitClientEvent(h.simEvents["HEADING_BUG_DEC"], 1)
}

func (h *FS2020) FSIncAltitude(value float32) error {
	if value > 0 {
		return h.transmitClientEvent(h.simEvents["AP_ALT_VAR_INC"], 1)
	}
	return h.transmitClientEvent(h.simEvents["AP_ALT_VAR_DEC"], 1)
}

func (h *FS2020) FSSetFlaps(pos float32) error {
	if int(pos) <= h.aircraft.NumberFlapPositions {
		return h.transmitClientEvent(h.simEvents["FLAPS_SET"], uint32(int(pos)*ms2020AxisResolution/h.aircraft.NumberFlapPositions))
	}
	// if not a position then it is a percentage
	return h.transmitClientEvent(h.simEvents["FLAPS_SET"], pToAxis(pos))
}

func (h *FS2020) FSSetSpoilers(percentage float32) error {
	return h.transmitClientEvent(h.simEvents["SPOILERS_SET"], pToAxis(percentage))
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
		return h.transmitClientEvent(h.simEvents["PARKING_BRAKE_SET"], 1)
	}
	return h.transmitClientEvent(h.simEvents["PARKING_BRAKE_SET"], 0)
}

func (h *FS2020) FSFuelBothTanks() error {
	return h.transmitClientEvent(h.simEvents["FUEL_SELECTOR_ALL"], 1)
}

func (h *FS2020) FSFuelOff() error {
	return h.transmitClientEvent(h.simEvents["SHUTOFF_VALVE_TOGGLE"], 1)
}

func (h *FS2020) FSFuelOn() error {
	return h.transmitClientEvent(h.simEvents["FUEL_SELECTOR_ALL"], 1)
}

func (h *FS2020) FSFuelLeftTank() error {
	return h.transmitClientEvent(h.simEvents["FUEL_SELECTOR_LEFT"], 1)
}

func (h *FS2020) FSFuelRightTank() error {
	return h.transmitClientEvent(h.simEvents["FUEL_SELECTOR_RIGHT"], 1)
}

func (h *FS2020) FSStrobeLightOn() error {
	return h.transmitClientEvent(h.simEvents["STROBES_ON"], 0)
}

func (h *FS2020) FSStrobeLightOff() error {
	return h.transmitClientEvent(h.simEvents["STROBES_OFF"], 0)
}

func (h *FS2020) FSNavLightOn() error {
	return h.transmitClientEvent(h.simEvents["NAV_LIGHTS_ON"], 0)
}

func (h *FS2020) FSNavLightOff() error {
	return h.transmitClientEvent(h.simEvents["NAV_LIGHTS_OFF"], 0)
}

func (h *FS2020) FSTaxiLightOn() error {
	return h.transmitClientEvent(h.simEvents["TAXI_LIGHTS_ON"], 0)
}

func (h *FS2020) FSTaxiLightOff() error {
	return h.transmitClientEvent(h.simEvents["TAXI_LIGHTS_OFF"], 0)
}

func (h *FS2020) FSLandingLightOn() error {
	return h.transmitClientEvent(h.simEvents["LANDING_LIGHTS_ON"], 0)
}

func (h *FS2020) FSLandingLightOff() error {
	return h.transmitClientEvent(h.simEvents["LANDING_LIGHTS_OFF"], 0)
}

func (h *FS2020) FSBeaconLightOn() error {
	return h.transmitClientEvent(h.simEvents["BEACON_LIGHTS_ON"], 0)
}

func (h *FS2020) FSBeaconLightOff() error {
	return h.transmitClientEvent(h.simEvents["BEACON_LIGHTS_OFF"], 0)
}

func (h *FS2020) FSSetPitotHeat(value float32) error {
	if value == 0 {
		return h.transmitClientEvent(h.simEvents["PITOT_HEAT_OFF"], 0)
	}
	return h.transmitClientEvent(h.simEvents["PITOT_HEAT_ON"], 0)
}

func (h *FS2020) FSSetFuelPump(index uint32, value float32) error {
	switch value {
	case 0: // pump off
		if h.aircraft.NewFuelSystem { // newer and complex aircraft
			return h.transmitClientEvent(h.simEvents["FUELSYSTEM_PUMP_OFF"], 1) // FUEL_SYSTEM - P28A fuel pump
		}

		if h.aircraftEngine1.FuelPump {
			return h.transmitClientEvent(h.simEvents["FUEL_PUMP"], 0) // toggle - legacy FUEL cessna 182 fueld pump
		}
	default:

		if h.aircraft.NewFuelSystem { // newer and complex aircraft
			return h.transmitClientEvent(h.simEvents["FUELSYSTEM_PUMP_ON"], 1) // FUEL_SYSTEM - P28A fuel pump
		}

		// toggle - used in simple aircraft
		// cessna 182, diamond da40
		if !h.aircraftEngine1.FuelPump {
			return h.transmitClientEvent(h.simEvents["FUEL_PUMP"], 0)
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
	return h.transmitClientEvent(h.simEvents["GEAR_UP"], 1)
}

func (h *FS2020) FSGearDown() error {
	return h.transmitClientEvent(h.simEvents["GEAR_DOWN"], 1)
}

func (h *FS2020) FSSetCarbyHeat(value float32) error {
	if value == 0 {
		return h.transmitClientEvent(h.simEvents["ANTI_ICE_OFF"], 1)
		// return h.transmitClientEvent(h.simEvents["ANTI_ICE_SET"], 0)
	}
	// not working on diamond da40
	return h.transmitClientEvent(h.simEvents["ANTI_ICE_ON"], 0)
	// return h.transmitClientEvent(h.simEvents["ANTI_ICE_SET"], 1)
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
		return h.transmitClientEvent(h.simEvents["THROTTLE1_SET"], pToAxis(percentage))
	case 2:
		return h.transmitClientEvent(h.simEvents["THROTTLE2_SET"], pToAxis(percentage))
	case 3:
		return h.transmitClientEvent(h.simEvents["THROTTLE3_SET"], pToAxis(percentage))
	case 4:
		return h.transmitClientEvent(h.simEvents["THROTTLE4_SET"], pToAxis(percentage))
	default:
		return h.transmitClientEvent(h.simEvents["THROTTLE_SET"], pToAxis(percentage))
	}
}

func (h *FS2020) FSSetReverseTrust(index uint32, percentage float32) error {
	// negative value sets reverse thrust
	// tested with King Air 350i and TBM930
	return h.transmitClientEvent(h.simEvents["THROTTLE_SET"], pToAxis(percentage)-1)

}

func (h *FS2020) FSSetMixture(index uint32, percentage float32) error {
	switch index {
	case 1:
		return h.transmitClientEvent(h.simEvents["MIXTURE1_SET"], pToAxis(percentage))
	case 2:
		return h.transmitClientEvent(h.simEvents["MIXTURE2_SET"], pToAxis(percentage))
	case 3:
		return h.transmitClientEvent(h.simEvents["MIXTURE3_SET"], pToAxis(percentage))
	case 4:
		return h.transmitClientEvent(h.simEvents["MIXTURE4_SET"], pToAxis(percentage))
	default:
		return h.transmitClientEvent(h.simEvents["MIXTURE_SET"], pToAxis(percentage))
	}
}

func (h *FS2020) FSSetPropellerPitch(index uint32, percentage float32) error {
	switch index {
	case 1:
		return h.transmitClientEvent(h.simEvents["PROP_PITCH1_SET"], pToAxis(percentage))
	case 2:
		return h.transmitClientEvent(h.simEvents["PROP_PITCH2_SET"], pToAxis(percentage))
	case 3:
		return h.transmitClientEvent(h.simEvents["PROP_PITCH3_SET"], pToAxis(percentage))
	case 4:
		return h.transmitClientEvent(h.simEvents["PROP_PITCH4_SET"], pToAxis(percentage))
	default:
		return h.transmitClientEvent(h.simEvents["PROP_PITCH_SET"], pToAxis(percentage))
	}
}

func (h *FS2020) FSSetElevatorTrim(value float32) error {
	if value > 0 {
		return h.transmitClientEvent(h.simEvents["ELEV_TRIM_UP"], 1)
	}
	return h.transmitClientEvent(h.simEvents["ELEV_TRIM_DN"], 1)
}

func (h *FS2020) FSAPSetMaster(value float32) error {
	if h.aircraftAutopilot.Master {
		return h.transmitClientEvent(h.simEvents["AP_MASTER"], 0)
	}
	return h.transmitClientEvent(h.simEvents["AP_MASTER"], 0)
}

func (h *FS2020) FSAPSetHeadingHold(value float32) error {
	if h.aircraftAutopilot.HeadingHold {
		return h.transmitClientEvent(h.simEvents["AP_HDG_HOLD"], 0)
	}
	return h.transmitClientEvent(h.simEvents["AP_HDG_HOLD"], 0)
}

func (h *FS2020) FSAPSetAltitudeHold(value float32) error {
	if h.aircraftAutopilot.AltitudeHold {
		return h.transmitClientEvent(h.simEvents["AP_ALT_HOLD"], 0)
	}
	return h.transmitClientEvent(h.simEvents["AP_ALT_HOLD"], 0)
}

func (h *FS2020) FSAPSetVerticalSpeedHold(value float32) error {
	return h.transmitClientEvent(h.simEvents["AP_VS_HOLD"], 0)
}
func (h *FS2020) FSAPSetApproachHold(value float32) error {
	return h.transmitClientEvent(h.simEvents["AP_APR_HOLD"], 0)
}
func (h *FS2020) FSAPSetNavHold(value float32) error {
	return h.transmitClientEvent(h.simEvents["AP_NAV1_HOLD"], 0)
}

func (h *FS2020) FSAPSetFlightDirector(value float32) error {
	return h.transmitClientEvent(h.simEvents["TOGGLE_FLIGHT_DIRECTOR"], 0)
}

func (h *FS2020) FSAPIncVerticalSpeed(value float32) error {
	if value > 0 {
		return h.transmitClientEvent(h.simEvents["AP_VS_VAR_INC"], 0)
	}
	return h.transmitClientEvent(h.simEvents["AP_VS_VAR_DEC"], 0)
}
