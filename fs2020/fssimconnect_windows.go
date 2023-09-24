package fs2020

import (
	"log/slog"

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
	slog.Info("FSCom1Com2Toggle called")
	if h.handler.ActiveRadio.Name == "COM1" {
		h.handler.SetCommRadio("COM2")
	} else {
		h.handler.SetCommRadio("COM1")
	}
	return nil
}

func (h *FlightSimulatorSimconnect) FSComRadioSwap() error {
	slog.Info("FSComRadioSwap called")
	return h.handler.TransmitClientEvent(h.handler.ActiveRadio.swap, 0)
}

func (h *FlightSimulatorSimconnect) FSComRadioWholeDec() error {
	slog.Info("FSComRadioWholeDec called")
	return h.handler.TransmitClientEvent(h.handler.ActiveRadio.wholeDec, 0)
}

func (h *FlightSimulatorSimconnect) FSComRadioWholeInc() error {
	slog.Info("FSComRadioWholeInc called")
	return h.handler.TransmitClientEvent(h.handler.ActiveRadio.wholeInc, 0)
}

func (h *FlightSimulatorSimconnect) FSComRadioFractDec() error {
	slog.Info("FSComRadioFractDec called")
	return h.handler.TransmitClientEvent(h.handler.ActiveRadio.fracDec, 0)
}

func (h *FlightSimulatorSimconnect) FSComRadioFractInc() error {
	slog.Info("FSComRadioFractInc called")
	return h.handler.TransmitClientEvent(h.handler.ActiveRadio.fracInc, 0)
}

func (h *FlightSimulatorSimconnect) FSMasterOn() error {
	slog.Info("FSMasterOn called")
	return nil
}

func (h *FlightSimulatorSimconnect) FSMasterOff() error {
	slog.Info("FSMasterOff called")
	return nil
}

func (h *FlightSimulatorSimconnect) FSAlternatorOn() error {
	slog.Info("FSAlternatorOn called")
	return nil
}

func (h *FlightSimulatorSimconnect) FSAlternatorOff() error {
	slog.Info("FSAlternatorOff called")
	return nil
}

func (h *FlightSimulatorSimconnect) FSSetHeadingBug() error {
	slog.Info("FSSetHeadingBug called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["HEADING_BUG_SET"], simconnect.DWord(h.handler.getSimVar("HEADING INDICATOR").Value))
}

func (h *FlightSimulatorSimconnect) FSIncHeadingBug() error {
	slog.Info("FSIncHeadingBug new called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["HEADING_BUG_INC"], 1)
}

func (h *FlightSimulatorSimconnect) FSDecHeadingBug() error {
	slog.Info("FSDecHeadingBug new called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["HEADING_BUG_DEC"], 1)
}

func (h *FlightSimulatorSimconnect) FSDecAltitude() error {
	slog.Info("FSDecAltitude called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_ALT_VAR_DEC"], 1)
}

func (h *FlightSimulatorSimconnect) FSIncAltitude() error {
	slog.Info("FSIncAltitude called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_ALT_VAR_INC"], 1)
}

func (h *FlightSimulatorSimconnect) FSFlapsFull() error {
	slog.Info("FSFlapsFull called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["FLAPS_DOWN"], 1)
}

func (h *FlightSimulatorSimconnect) FSFlaps10() error {
	slog.Info("FSFlaps10 called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["FLAPS_1"], 1)
}

func (h *FlightSimulatorSimconnect) FSFlaps20() error {
	slog.Info("FSFlaps20 called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["FLAPS_2"], 1)
}

func (h *FlightSimulatorSimconnect) FSFlapsRetract() error {
	slog.Info("FSFlapsRetract called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["FLAPS_UP"], 1)
}

func (h *FlightSimulatorSimconnect) FSMagsOff() error {
	slog.Info("FSMagsOff called")
	return nil
}

func (h *FlightSimulatorSimconnect) FSRightMagON() error {
	slog.Info("FSRightMagON called")
	return nil
}

func (h *FlightSimulatorSimconnect) FSLeftMagON() error {
	slog.Info("FSLeftMagON called")
	return nil
}

func (h *FlightSimulatorSimconnect) FSBothMags() error {
	slog.Info("FSBothMags called")
	return nil
}

func (h *FlightSimulatorSimconnect) FSEngineStart() error {
	slog.Info("FSEngineStart called")
	return nil
}

func (h *FlightSimulatorSimconnect) FSParkBrakeOn() error {
	slog.Info("FSParkBrakeOn called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["PARKING_BRAKE_SET"], 1)
}

func (h *FlightSimulatorSimconnect) FSParkBrakeOff() error {
	slog.Info("FSParkBrakeOff called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["PARKING_BRAKE_SET"], 0)
}

func (h *FlightSimulatorSimconnect) FSFuelBothTanks() error {
	slog.Info("FSFuelBothTanks called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["FUEL_SELECTOR_ALL"], 1)
}

func (h *FlightSimulatorSimconnect) FSFuelOff() error {
	slog.Info("FSFuelOff called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["SHUTOFF_VALVE_TOGGLE"], 1)
}

func (h *FlightSimulatorSimconnect) FSFuelOn() error {
	slog.Info("FSFuelOn called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["FUEL_SELECTOR_ALL"], 1)
}

func (h *FlightSimulatorSimconnect) FSFuelLeftTank() error {
	slog.Info("FSFuelLeftTank called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["FUEL_SELECTOR_LEFT"], 1)
}

func (h *FlightSimulatorSimconnect) FSFuelRightTank() error {
	slog.Info("FSFuelRightTank called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["FUEL_SELECTOR_RIGHT"], 1)
}

func (h *FlightSimulatorSimconnect) FSStrobeLightOn() error {
	slog.Info("FSStrobeLightOn called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["STROBES_ON"], 0)
}

func (h *FlightSimulatorSimconnect) FSStrobeLightOff() error {
	slog.Info("FSStrobeLightOff called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["STROBES_OFF"], 0)
}

func (h *FlightSimulatorSimconnect) FSNavLightOn() error {
	slog.Info("FSNavLightOn called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["NAV_LIGHTS_ON"], 0)
}

func (h *FlightSimulatorSimconnect) FSNavLightOff() error {
	slog.Info("FSNavLightOff called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["NAV_LIGHTS_OFF"], 0)
}

func (h *FlightSimulatorSimconnect) FSTaxiLightOn() error {
	slog.Info("FSTaxiLightOn called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["TAXI_LIGHTS_ON"], 0)
}

func (h *FlightSimulatorSimconnect) FSTaxiLightOff() error {
	slog.Info("FSTaxiLightOff called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["TAXI_LIGHTS_OFF"], 0)
}

func (h *FlightSimulatorSimconnect) FSLandingLightOn() error {
	slog.Info("FSLandingLightOn called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["LANDING_LIGHTS_ON"], 0)
}

func (h *FlightSimulatorSimconnect) FSLandingLightOff() error {
	slog.Info("FSLandingLightOff called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["LANDING_LIGHTS_OFF"], 0)
}

func (h *FlightSimulatorSimconnect) FSBeaconLightOn() error {
	slog.Info("FSBeaconLightOn called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["BEACON_LIGHTS_ON"], 0)
}

func (h *FlightSimulatorSimconnect) FSBeaconLightOff() error {
	slog.Info("FSBeaconLightOff called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["BEACON_LIGHTS_OFF"], 0)
}

func (h *FlightSimulatorSimconnect) FSPitotHeatOn() error {
	slog.Info("FSPitotHeatOn called")
	return nil
}

func (h *FlightSimulatorSimconnect) FSPitotHeatOff() error {
	slog.Info("FSPitotHeatOff called")
	return nil
}

func (h *FlightSimulatorSimconnect) FSFuelPumpOn() error {
	slog.Info("FSFuelPumpOn called")
	h.handler.TransmitClientEvent(h.handler.simEvents["FUEL_PUMP"], 1)                 // legacy FUEL cessna 182 fueld pump
	return h.handler.TransmitClientEvent(h.handler.simEvents["FUELSYSTEM_PUMP_ON"], 1) // FUEL_SYSTEM - P28A fuel pump
}

func (h *FlightSimulatorSimconnect) FSFuelPumpOff() error {
	slog.Info("FSFuelPumpOff called")
	h.handler.TransmitClientEvent(h.handler.simEvents["FUEL_PUMP"], 1)                  // legacy FUEL cessna 182 fueld pump
	return h.handler.TransmitClientEvent(h.handler.simEvents["FUELSYSTEM_PUMP_OFF"], 1) // FUEL_SYSTEM - P28A fuel pump
}

func (h *FlightSimulatorSimconnect) MasterBatteryOn() error {
	slog.Info("MasterBatteryOn called")
	return nil
}

func (h *FlightSimulatorSimconnect) MasterBatteryOff() error {
	slog.Info("MasterBatteryOff called")
	return nil
}

func (h *FlightSimulatorSimconnect) FSAvionicsOn() error {
	slog.Info("FSAvionicsOn called")
	return nil
}

func (h *FlightSimulatorSimconnect) FSAvionicsOff() error {
	slog.Info("FSAvionicsOff called")
	return nil
}

func (h *FlightSimulatorSimconnect) FSGearUp() error {
	slog.Info("FSGearUp called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["GEAR_UP"], 1)
}

func (h *FlightSimulatorSimconnect) FSGearDown() error {
	slog.Info("FSGearDown called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["GEAR_DOWN"], 1)
}

func (h *FlightSimulatorSimconnect) FSCarbyHeatOn() error {
	slog.Info("FSCarbyHeatOn called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["ANTI_ICE_ON"], 1)
}

func (h *FlightSimulatorSimconnect) FSCarbyHeatOff() error {
	slog.Info("FSCarbyHeatOff called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["ANTI_ICE_OFF"], 0)
}

func (h *FlightSimulatorSimconnect) FSAtcOn() error {
	slog.Info("FSAtcOn called")
	return nil
}

func (h *FlightSimulatorSimconnect) FSAtcOff() error {
	slog.Info("FSAtcOff called")
	return nil
}

func (h *FlightSimulatorSimconnect) FSSetThrottleFull() error {
	slog.Info("FSSetThrottleFull called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["THROTTLE_FULL"], 1)
}

func (h *FlightSimulatorSimconnect) FSSetThrottleCut() error {
	slog.Info("FSSetThrottleCut called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["THROTTLE_CUT"], 0)
}

func (h *FlightSimulatorSimconnect) FSSetThrotle(value int) error {
	slog.Info("FSSetThrotle called with value: ", "value", value)
	value = value * (16383 / 1024)
	return h.handler.TransmitClientEvent(h.handler.simEvents["THROTTLE_SET"], simconnect.DWord(value))
}

func (h *FlightSimulatorSimconnect) FSSetMixtureRich() error {
	slog.Info("FSSetMixtureRich called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["MIXTURE_RICH"], 1)
}

func (h *FlightSimulatorSimconnect) FSSetMixtureLean() error {
	slog.Info("FSSetMixtureLean called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["MIXTURE_LEAN"], 1)
}

func (h *FlightSimulatorSimconnect) FSSetMixture(value int) error {
	slog.Info("FSSetMixture called with value: ", "value", value)
	return h.handler.TransmitClientEvent(h.handler.simEvents["MIXTURE_SET"], simconnect.DWord(value*(16383/1024)))
}

func (h *FlightSimulatorSimconnect) FSSetPropellerPitchMax() error {
	slog.Info("FSSetPropellerPitchMax called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["PROP_PITCH_LO"], 0)
}

func (h *FlightSimulatorSimconnect) FSSetPropellerPitchMin() error {
	slog.Info("FSSetPropellerPitchMin called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["PROP_PITCH_HI"], 0)
}

func (h *FlightSimulatorSimconnect) FSSetPropellerPitch(value int) error {
	slog.Info("FSSetPropellerPitch called with value: ", "value", value)
	return h.handler.TransmitClientEvent(h.handler.simEvents["PROP_PITCH_SET"], simconnect.DWord(value*(16383/1024)))
}

func (h *FlightSimulatorSimconnect) FSElevatorTrimUp() error {
	slog.Info("FSElevatorTrimUp called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["ELEV_TRIM_UP"], 1)
}

func (h *FlightSimulatorSimconnect) ElevatorTrimDown() error {
	slog.Info("ElevatorTrimDown called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["ELEV_TRIM_DN"], 1)
}

func (h *FlightSimulatorSimconnect) FSAutoPilotOn() error {
	if h.autoPilotOn {
		return h.FSAutoPilotOff()
	}
	slog.Info("FSAutoPilotToggle called")
	h.autoPilotOn = true
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_MASTER"], 0)
}
func (h *FlightSimulatorSimconnect) FSAutoPilotOff() error {
	slog.Info("FSAutoPilotOff called")
	h.autoPilotOn = false
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_MASTER"], 0)
}

func (h *FlightSimulatorSimconnect) FSAPHeadingHoldOn() error {
	if h.apHeadingHoldOn {
		return h.FSAPHeadingHoldOff()
	}
	slog.Info("FSAPHeadingHoldToggle called")
	h.apHeadingHoldOn = true
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_HDG_HOLD"], 0)
}

func (h *FlightSimulatorSimconnect) FSAPHeadingHoldOff() error {
	slog.Info("FSAPHeadingHoldToggle called")
	h.apHeadingHoldOn = false
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_HDG_HOLD"], 0)
}

func (h *FlightSimulatorSimconnect) FSAPAltitudeHoldOn() error {
	if h.apAltitudeHoldOn {
		return h.FSAPAltitudeHoldOff()
	}
	slog.Info("FSAPAltitudeHoldToggle called")
	h.apAltitudeHoldOn = true
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_ALT_HOLD"], 0)
}

func (h *FlightSimulatorSimconnect) FSAPAltitudeHoldOff() error {
	slog.Info("FSAPAltitudeHoldToggle called")
	h.apAltitudeHoldOn = false
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_ALT_HOLD"], 0)
}

func (h *FlightSimulatorSimconnect) FSVerticalSpeedHoldOn() error {
	slog.Info("FSVerticalSpeedHoldOn called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_VS_HOLD"], 0)
}
func (h *FlightSimulatorSimconnect) FSVerticalSpeedHoldOff() error {
	slog.Info("FSVerticalSpeedHoldOff called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_VS_HOLD"], 0)
}
func (h *FlightSimulatorSimconnect) FSAPApproachHoldOn() error {
	slog.Info("FSAPApproachHoldOff called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_APR_HOLD"], 0)
}
func (h *FlightSimulatorSimconnect) FSAPApproachHoldOff() error {
	slog.Info("FSAPApproachHoldOff called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_APR_HOLD"], 0)
}
func (h *FlightSimulatorSimconnect) FSAPNavHoldOn() error {
	slog.Info("FSAPNavHoldOn called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_NAV1_HOLD"], 0)
}
func (h *FlightSimulatorSimconnect) FSAPNavHoldOff() error {
	slog.Info("FSAPNavHoldOff called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_NAV1_HOLD"], 0)
}

func (h *FlightSimulatorSimconnect) FSFlightDirectorOn() error {
	slog.Info("FSFlightDirectorOn called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["TOGGLE_FLIGHT_DIRECTOR"], 0)
}

func (h *FlightSimulatorSimconnect) FSFlightDirectorOff() error {
	slog.Info("FSFlightDirectorOff called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["TOGGLE_FLIGHT_DIRECTOR"], 0)
}

// FSVerticalSpeedInc() error
func (h *FlightSimulatorSimconnect) FSVerticalSpeedInc() error {
	slog.Info("FSVerticalSpeedInc called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_VS_VAR_INC"], 0)
}

// FSVerticalSpeedDec() error
func (h *FlightSimulatorSimconnect) FSVerticalSpeedDec() error {
	slog.Info("FSVerticalSpeedDec called")
	return h.handler.TransmitClientEvent(h.handler.simEvents["AP_VS_VAR_DEC"], 0)
}
