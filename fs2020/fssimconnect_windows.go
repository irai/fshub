package fs2020

import (
	"github.com/grumpypixel/msfs2020-simconnect-go/simconnect"
	"github.com/irai/fshub/fs"
)

type FlightSimulatorSimconnect struct {
	handler          *SimConnectHandler
	autoPilotOn      bool
	apHeadingHoldOn  bool
	apAltitudeHoldOn bool
}

var _ fs.FlightSimulatorInterface = &FlightSimulatorSimconnect{}

func NewFlightSimulatorSimconnect() (*FlightSimulatorSimconnect, error) {
	h := &FlightSimulatorSimconnect{}
	var err error
	if h.handler, err = NewSimConnectHandler(); err != nil {
		return nil, err
	}
	fs.SetDefaultHandler(h)

	return h, nil
}

func (h *FlightSimulatorSimconnect) Close() error {
	if h.handler == nil {
		return nil
	}
	return h.handler.Close()
}

func (h *FlightSimulatorSimconnect) GetPlanePosition() fs.PlanePosition {
	return fs.PlanePosition{
		Latitude:  h.handler.getSimVar("PLANE LATITUDE").Value,
		Longitude: h.handler.getSimVar("PLANE LONGITUDE").Value,
		Altitude:  h.handler.getSimVar("INDICATED ALTITUDE").Value,
		Heading:   h.handler.getSimVar("HEADING INDICATOR").Value,
	}
}

func (h *FlightSimulatorSimconnect) IsFlying() bool {
	return h.handler.Running && (h.handler.Paused == false)
}

func (h *FlightSimulatorSimconnect) ListenAndServe() error {
	h.handler.ListenAndServe()
	return nil
}

func (h *FlightSimulatorSimconnect) FSCom1Com2Toggle() error {
	if h.handler.ActiveRadio.Name == "COM1" {
		h.handler.SetCommRadio("COM2")
	} else {
		h.handler.SetCommRadio("COM1")
	}
	return nil
}

func (h *FlightSimulatorSimconnect) FSComRadioSwap() error {
	return h.handler.TransmitClientEvent(h.handler.ActiveRadio.swap, 0)
}

func (h *FlightSimulatorSimconnect) FSComRadioWholeDec() error {
	return h.handler.TransmitClientEvent(h.handler.ActiveRadio.wholeDec, 0)
}

func (h *FlightSimulatorSimconnect) FSComRadioWholeInc() error {
	return h.handler.TransmitClientEvent(h.handler.ActiveRadio.wholeInc, 0)
}

func (h *FlightSimulatorSimconnect) FSComRadioFractDec() error {
	return h.handler.TransmitClientEvent(h.handler.ActiveRadio.fracDec, 0)
}

func (h *FlightSimulatorSimconnect) FSComRadioFractInc() error {
	return h.handler.TransmitClientEvent(h.handler.ActiveRadio.fracInc, 0)
}

func (h *FlightSimulatorSimconnect) FSMasterOn() error {
	return nil
}

func (h *FlightSimulatorSimconnect) FSMasterOff() error {
	return nil
}

func (h *FlightSimulatorSimconnect) FSAlternatorOn() error {
	return nil
}

func (h *FlightSimulatorSimconnect) FSAlternatorOff() error {
	return nil
}

func (h *FlightSimulatorSimconnect) FSSetHeadingBug() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["HEADING_BUG_SET"], simconnect.DWord(h.handler.getSimVar("HEADING INDICATOR").Value))
}

func (h *FlightSimulatorSimconnect) FSIncHeadingBug() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["HEADING_BUG_INC"], 1)
}

func (h *FlightSimulatorSimconnect) FSDecHeadingBug() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["HEADING_BUG_DEC"], 1)
}

func (h *FlightSimulatorSimconnect) FSDecAltitude() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_ALT_VAR_DEC"], 1)
}

func (h *FlightSimulatorSimconnect) FSIncAltitude() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_ALT_VAR_INC"], 1)
}

func (h *FlightSimulatorSimconnect) FSFlapsFull() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["FLAPS_DOWN"], 1)
}

func (h *FlightSimulatorSimconnect) FSFlaps10() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["FLAPS_1"], 1)
}

func (h *FlightSimulatorSimconnect) FSFlaps20() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["FLAPS_2"], 1)
}

func (h *FlightSimulatorSimconnect) FSFlapsRetract() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["FLAPS_UP"], 1)
}

func (h *FlightSimulatorSimconnect) FSMagsOff() error {
	return nil
}

func (h *FlightSimulatorSimconnect) FSRightMagON() error {
	return nil
}

func (h *FlightSimulatorSimconnect) FSLeftMagON() error {
	return nil
}

func (h *FlightSimulatorSimconnect) FSBothMags() error {
	return nil
}

func (h *FlightSimulatorSimconnect) FSEngineStart() error {
	return nil
}

func (h *FlightSimulatorSimconnect) FSParkBrakeOn() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["PARKING_BRAKE_SET"], 1)
}

func (h *FlightSimulatorSimconnect) FSParkBrakeOff() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["PARKING_BRAKE_SET"], 0)
}

func (h *FlightSimulatorSimconnect) FSFuelBothTanks() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["FUEL_SELECTOR_ALL"], 1)
}

func (h *FlightSimulatorSimconnect) FSFuelOff() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["SHUTOFF_VALVE_TOGGLE"], 1)
}

func (h *FlightSimulatorSimconnect) FSFuelOn() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["FUEL_SELECTOR_ALL"], 1)
}

func (h *FlightSimulatorSimconnect) FSFuelLeftTank() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["FUEL_SELECTOR_LEFT"], 1)
}

func (h *FlightSimulatorSimconnect) FSFuelRightTank() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["FUEL_SELECTOR_RIGHT"], 1)
}

func (h *FlightSimulatorSimconnect) FSStrobeLightOn() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["STROBES_ON"], 0)
}

func (h *FlightSimulatorSimconnect) FSStrobeLightOff() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["STROBES_OFF"], 0)
}

func (h *FlightSimulatorSimconnect) FSNavLightOn() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["NAV_LIGHTS_ON"], 0)
}

func (h *FlightSimulatorSimconnect) FSNavLightOff() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["NAV_LIGHTS_OFF"], 0)
}

func (h *FlightSimulatorSimconnect) FSTaxiLightOn() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["TAXI_LIGHTS_ON"], 0)
}

func (h *FlightSimulatorSimconnect) FSTaxiLightOff() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["TAXI_LIGHTS_OFF"], 0)
}

func (h *FlightSimulatorSimconnect) FSLandingLightOn() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["LANDING_LIGHTS_ON"], 0)
}

func (h *FlightSimulatorSimconnect) FSLandingLightOff() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["LANDING_LIGHTS_OFF"], 0)
}

func (h *FlightSimulatorSimconnect) FSBeaconLightOn() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["BEACON_LIGHTS_ON"], 0)
}

func (h *FlightSimulatorSimconnect) FSBeaconLightOff() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["BEACON_LIGHTS_OFF"], 0)
}

func (h *FlightSimulatorSimconnect) FSPitotHeatOn() error {
	return nil
}

func (h *FlightSimulatorSimconnect) FSPitotHeatOff() error {
	return nil
}

func (h *FlightSimulatorSimconnect) FSFuelPumpOn() error {
	h.handler.TransmitClientEvent(h.handler.simEvents["FUEL_PUMP"], 1)                 // legacy FUEL cessna 182 fueld pump
	return h.handler.TransmitClientEvent(h.handler.simEvents["FUELSYSTEM_PUMP_ON"], 1) // FUEL_SYSTEM - P28A fuel pump
}

func (h *FlightSimulatorSimconnect) FSFuelPumpOff() error {
	h.handler.TransmitClientEvent(h.handler.simEvents["FUEL_PUMP"], 1)                  // legacy FUEL cessna 182 fueld pump
	return h.handler.TransmitClientEvent(h.handler.simEvents["FUELSYSTEM_PUMP_OFF"], 1) // FUEL_SYSTEM - P28A fuel pump
}

func (h *FlightSimulatorSimconnect) MasterBatteryOn() error {
	return nil
}

func (h *FlightSimulatorSimconnect) MasterBatteryOff() error {
	return nil
}

func (h *FlightSimulatorSimconnect) FSAvionicsOn() error {
	return nil
}

func (h *FlightSimulatorSimconnect) FSAvionicsOff() error {
	return nil
}

func (h *FlightSimulatorSimconnect) FSGearUp() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["GEAR_UP"], 1)
}

func (h *FlightSimulatorSimconnect) FSGearDown() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["GEAR_DOWN"], 1)
}

func (h *FlightSimulatorSimconnect) FSCarbyHeatOn() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["ANTI_ICE_ON"], 1)
}

func (h *FlightSimulatorSimconnect) FSCarbyHeatOff() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["ANTI_ICE_OFF"], 0)
}

func (h *FlightSimulatorSimconnect) FSAtcOn() error {
	return nil
}

func (h *FlightSimulatorSimconnect) FSAtcOff() error {
	return nil
}

func (h *FlightSimulatorSimconnect) FSSetThrottleFull() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["THROTTLE_FULL"], 1)
}

func (h *FlightSimulatorSimconnect) FSSetThrottleCut() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["THROTTLE_CUT"], 0)
}

func (h *FlightSimulatorSimconnect) FSSetThrotle(value int) error {
	value = value * (16383 / 1024)
	return h.handler.TransmitClientEvent(h.handler.simEvents["THROTTLE_SET"], simconnect.DWord(value))
}

func (h *FlightSimulatorSimconnect) FSSetMixtureRich() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["MIXTURE_RICH"], 1)
}

func (h *FlightSimulatorSimconnect) FSSetMixtureLean() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["MIXTURE_LEAN"], 1)
}

func (h *FlightSimulatorSimconnect) FSSetMixture(value int) error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["MIXTURE_SET"], simconnect.DWord(value*(16383/1024)))
}

func (h *FlightSimulatorSimconnect) FSSetPropellerPitchMax() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["PROP_PITCH_LO"], 0)
}

func (h *FlightSimulatorSimconnect) FSSetPropellerPitchMin() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["PROP_PITCH_HI"], 0)
}

func (h *FlightSimulatorSimconnect) FSSetPropellerPitch(value int) error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["PROP_PITCH_SET"], simconnect.DWord(value*(16383/1024)))
}

func (h *FlightSimulatorSimconnect) FSElevatorTrimUp() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["ELEV_TRIM_UP"], 1)
}

func (h *FlightSimulatorSimconnect) ElevatorTrimDown() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["ELEV_TRIM_DN"], 1)
}

func (h *FlightSimulatorSimconnect) FSAutoPilotOn() error {
	if h.autoPilotOn {
		return h.FSAutoPilotOff()
	}
	h.autoPilotOn = true
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_MASTER"], 0)
}
func (h *FlightSimulatorSimconnect) FSAutoPilotOff() error {
	h.autoPilotOn = false
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_MASTER"], 0)
}

func (h *FlightSimulatorSimconnect) FSAPHeadingHoldOn() error {
	if h.apHeadingHoldOn {
		return h.FSAPHeadingHoldOff()
	}
	h.apHeadingHoldOn = true
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_HDG_HOLD"], 0)
}

func (h *FlightSimulatorSimconnect) FSAPHeadingHoldOff() error {
	h.apHeadingHoldOn = false
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_HDG_HOLD"], 0)
}

func (h *FlightSimulatorSimconnect) FSAPAltitudeHoldOn() error {
	if h.apAltitudeHoldOn {
		return h.FSAPAltitudeHoldOff()
	}
	h.apAltitudeHoldOn = true
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_ALT_HOLD"], 0)
}

func (h *FlightSimulatorSimconnect) FSAPAltitudeHoldOff() error {
	h.apAltitudeHoldOn = false
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_ALT_HOLD"], 0)
}

func (h *FlightSimulatorSimconnect) FSVerticalSpeedHoldOn() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_VS_HOLD"], 0)
}
func (h *FlightSimulatorSimconnect) FSVerticalSpeedHoldOff() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_VS_HOLD"], 0)
}
func (h *FlightSimulatorSimconnect) FSAPApproachHoldOn() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_APR_HOLD"], 0)
}
func (h *FlightSimulatorSimconnect) FSAPApproachHoldOff() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_APR_HOLD"], 0)
}
func (h *FlightSimulatorSimconnect) FSAPNavHoldOn() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_NAV1_HOLD"], 0)
}
func (h *FlightSimulatorSimconnect) FSAPNavHoldOff() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_NAV1_HOLD"], 0)
}

func (h *FlightSimulatorSimconnect) FSFlightDirectorOn() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["TOGGLE_FLIGHT_DIRECTOR"], 0)
}

func (h *FlightSimulatorSimconnect) FSFlightDirectorOff() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["TOGGLE_FLIGHT_DIRECTOR"], 0)
}

// FSVerticalSpeedInc() error
func (h *FlightSimulatorSimconnect) FSVerticalSpeedInc() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_VS_VAR_INC"], 0)
}

// FSVerticalSpeedDec() error
func (h *FlightSimulatorSimconnect) FSVerticalSpeedDec() error {
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_VS_VAR_DEC"], 0)
}
