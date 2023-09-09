package fs2020

import (
	"log/slog"
	"time"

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

	return h, nil
}

func (fs *FlightSimulatorSimconnect) Close() error {
	if fs.handler == nil {
		return nil
	}
	return fs.handler.Close()
}

func (h *FlightSimulatorSimconnect) GetPlanePosition() fs.PlanePosition {
	return fs.PlanePosition{
		Latitude:  h.handler.simVars["PLANE LATITUDE"].Value,
		Longitude: h.handler.simVars["PLANE LONGITUDE"].Value,
		Altitude:  h.handler.simVars["INDICATED ALTITUDE"].Value,
		Heading:   h.handler.simVars["HEADING INDICATOR"].Value,
	}
}

func processVars(vars []SimVar) error {
	type PlanePosition struct {
		ICAO24    string
		CallSign  string
		Latitude  float64
		Longitude float64
		Heading   int
		Altitude  int
		IAS       int
	}
	pos := PlanePosition{}
	for _, data := range vars {
		switch data.Name {
		case "PLANE LONGITUDE":
			pos.Longitude = data.Value
		case "PLANE LATITUDE":
			pos.Latitude = data.Value
		case "HEADING INDICATOR":
			pos.Heading = int(data.Value)
		case "INDICATED ALTITUDE":
			pos.Altitude = int(data.Value)
		case "AIRSPEED INDICATED":
			pos.IAS = int(data.Value)
		}
		// slog.Info("sending message", "pos", pos)
	}
	return nil
}

func (fs *FlightSimulatorSimconnect) ListenAndServe() {
	requestDataInterval := time.Millisecond * 2000
	reqDataTicker := time.NewTicker(requestDataInterval)
	defer reqDataTicker.Stop()

	// msg receive polling interval
	// It is important to call GetNextDispatch sufficiently frequently
	// that the queue of information received from the server is processed.
	receiveDataInterval := time.Millisecond * 50
	recvDataTicker := time.NewTicker(receiveDataInterval)
	defer recvDataTicker.Stop()

	for {
		select {
		case <-reqDataTicker.C:
			fs.handler.RequestDataOnSimObjectType()

		case <-recvDataTicker.C:
			vars, err := fs.handler.GetNextDispatch()
			if err != nil {
				slog.Error("GetNextDispatch error", "error", err)
				return
			}
			processVars(vars)
		}
	}
}

func (fs *FlightSimulatorSimconnect) FSCom1Com2Toggle() error {
	slog.Info("FSCom1Com2Toggle called")
	if fs.handler.ActiveRadio.Name == "COM1" {
		fs.handler.SetCommRadio("COM2")
	} else {
		fs.handler.SetCommRadio("COM1")
	}
	return nil
}

func (fs *FlightSimulatorSimconnect) FSComRadioSwap() error {
	slog.Info("FSComRadioSwap called")
	return fs.handler.TransmitClientEvent(fs.handler.ActiveRadio.swap, 0)
}

func (fs *FlightSimulatorSimconnect) FSComRadioWholeDec() error {
	slog.Info("FSComRadioWholeDec called")
	return fs.handler.TransmitClientEvent(fs.handler.ActiveRadio.wholeDec, 0)
}

func (fs *FlightSimulatorSimconnect) FSComRadioWholeInc() error {
	slog.Info("FSComRadioWholeInc called")
	return fs.handler.TransmitClientEvent(fs.handler.ActiveRadio.wholeInc, 0)
}

func (fs *FlightSimulatorSimconnect) FSComRadioFractDec() error {
	slog.Info("FSComRadioFractDec called")
	return fs.handler.TransmitClientEvent(fs.handler.ActiveRadio.fracDec, 0)
}

func (fs *FlightSimulatorSimconnect) FSComRadioFractInc() error {
	slog.Info("FSComRadioFractInc called")
	return fs.handler.TransmitClientEvent(fs.handler.ActiveRadio.fracInc, 0)
}

func (fs *FlightSimulatorSimconnect) FSMasterOn() error {
	slog.Info("FSMasterOn called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSMasterOff() error {
	slog.Info("FSMasterOff called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSAlternatorOn() error {
	slog.Info("FSAlternatorOn called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSAlternatorOff() error {
	slog.Info("FSAlternatorOff called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSSetHeadingBug() error {
	slog.Info("FSSetHeadingBug called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["HEADING_BUG_SET"], 180)
}

func (fs *FlightSimulatorSimconnect) FSIncHeadingBug() error {
	slog.Info("FSIncHeadingBug new called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["HEADING_BUG_INC"], 1)
}

func (fs *FlightSimulatorSimconnect) FSDecHeadingBug() error {
	slog.Info("FSDecHeadingBug new called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["HEADING_BUG_DEC"], 1)
}

func (fs *FlightSimulatorSimconnect) FSDecAltitude() error {
	slog.Info("FSDecAltitude called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSIncAltitude() error {
	slog.Info("FSIncAltitude called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSFlapsFull() error {
	slog.Info("FSFlapsFull called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["FLAPS_DOWN"], 1)
}

func (fs *FlightSimulatorSimconnect) FSFlaps10() error {
	slog.Info("FSFlaps10 called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["FLAPS_1"], 1)
}

func (fs *FlightSimulatorSimconnect) FSFlaps20() error {
	slog.Info("FSFlaps20 called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["FLAPS_2"], 1)
}

func (fs *FlightSimulatorSimconnect) FSFlapsRetract() error {
	slog.Info("FSFlapsRetract called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["FLAPS_UP"], 1)
}

func (fs *FlightSimulatorSimconnect) FSMagsOff() error {
	slog.Info("FSMagsOff called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSRightMagON() error {
	slog.Info("FSRightMagON called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSLeftMagON() error {
	slog.Info("FSLeftMagON called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSBothMags() error {
	slog.Info("FSBothMags called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSEngineStart() error {
	slog.Info("FSEngineStart called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSParkBrakeOn() error {
	slog.Info("FSParkBrakeOn called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["PARKING_BRAKE_SET"], 1)
}

func (fs *FlightSimulatorSimconnect) FSParkBrakeOff() error {
	slog.Info("FSParkBrakeOff called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["PARKING_BRAKE_SET"], 0)
}

func (fs *FlightSimulatorSimconnect) FSFuelBothTanks() error {
	slog.Info("FSFuelBothTanks called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["FUEL_SELECTOR_ALL"], 1)
}

func (fs *FlightSimulatorSimconnect) FSFuelOff() error {
	slog.Info("FSFuelOff called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["FUEL_SELECTOR_OFF"], 1)
}

func (fs *FlightSimulatorSimconnect) FSFuelOn() error {
	slog.Info("FSFuelOn called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["FUEL_SELECTOR_ALL"], 1)
}

func (fs *FlightSimulatorSimconnect) FSFuelLeftTank() error {
	slog.Info("FSFuelLeftTank called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["FUEL_SELECTOR_LEFT"], 1)
}

func (fs *FlightSimulatorSimconnect) FSFuelRightTank() error {
	slog.Info("FSFuelRightTank called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["FUEL_SELECTOR_RIGHT"], 1)
}

func (fs *FlightSimulatorSimconnect) FSStrobeLightOn() error {
	slog.Info("FSStrobeLightOn called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["STROBES_ON"], 0)
}

func (fs *FlightSimulatorSimconnect) FSStrobeLightOff() error {
	slog.Info("FSStrobeLightOff called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["STROBES_OFF"], 0)
}

func (fs *FlightSimulatorSimconnect) FSNavLightOn() error {
	slog.Info("FSNavLightOn called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["NAV_LIGHTS_ON"], 0)
}

func (fs *FlightSimulatorSimconnect) FSNavLightOff() error {
	slog.Info("FSNavLightOff called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["NAV_LIGHTS_OFF"], 0)
}

func (fs *FlightSimulatorSimconnect) FSTaxiLightOn() error {
	slog.Info("FSTaxiLightOn called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["TAXI_LIGHTS_ON"], 0)
}

func (fs *FlightSimulatorSimconnect) FSTaxiLightOff() error {
	slog.Info("FSTaxiLightOff called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["TAXI_LIGHTS_OFF"], 0)
}

func (fs *FlightSimulatorSimconnect) FSLandingLightOn() error {
	slog.Info("FSLandingLightOn called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["LANDING_LIGHTS_ON"], 0)
}

func (fs *FlightSimulatorSimconnect) FSLandingLightOff() error {
	slog.Info("FSLandingLightOff called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["LANDING_LIGHTS_OFF"], 0)
}

func (fs *FlightSimulatorSimconnect) FSBeaconLightOn() error {
	slog.Info("FSBeaconLightOn called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["BEACON_LIGHTS_ON"], 0)
}

func (fs *FlightSimulatorSimconnect) FSBeaconLightOff() error {
	slog.Info("FSBeaconLightOff called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["BEACON_LIGHTS_OFF"], 0)
}

func (fs *FlightSimulatorSimconnect) FSPitotHeatOn() error {
	slog.Info("FSPitotHeatOn called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSPitotHeatOff() error {
	slog.Info("FSPitotHeatOff called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSFuelPumpOn() error {
	slog.Info("FSFuelPumpOn called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["FUELSYSTEM_PUMP_ON"], 1)
}

func (fs *FlightSimulatorSimconnect) FSFuelPumpOff() error {
	slog.Info("FSFuelPumpOff called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["FUELSYSTEM_PUMP_OFF"], 1)
}

func (fs *FlightSimulatorSimconnect) MasterBatteryOn() error {
	slog.Info("MasterBatteryOn called")
	return nil
}

func (fs *FlightSimulatorSimconnect) MasterBatteryOff() error {
	slog.Info("MasterBatteryOff called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSAvionicsOn() error {
	slog.Info("FSAvionicsOn called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSAvionicsOff() error {
	slog.Info("FSAvionicsOff called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSGearUp() error {
	slog.Info("FSGearUp called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["GEAR_UP"], 1)
}

func (fs *FlightSimulatorSimconnect) FSGearDown() error {
	slog.Info("FSGearDown called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["GEAR_DOWN"], 1)
}

func (fs *FlightSimulatorSimconnect) FSCarbyHeatOn() error {
	slog.Info("FSCarbyHeatOn called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["ANTI_ICE_ON"], 1)
}

func (fs *FlightSimulatorSimconnect) FSCarbyHeatOff() error {
	slog.Info("FSCarbyHeatOff called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["ANTI_ICE_OFF"], 0)
}

func (fs *FlightSimulatorSimconnect) FSAtcOn() error {
	slog.Info("FSAtcOn called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSAtcOff() error {
	slog.Info("FSAtcOff called")
	return nil
}

func (fs *FlightSimulatorSimconnect) FSSetThrottleFull() error {
	slog.Info("FSSetThrottleFull called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["THROTTLE_FULL"], 1)
}

func (fs *FlightSimulatorSimconnect) FSSetThrottleCut() error {
	slog.Info("FSSetThrottleCut called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["THROTTLE_CUT"], 0)
}

func (fs *FlightSimulatorSimconnect) FSSetThrotle(value int) error {
	slog.Info("FSSetThrotle called with value: ", "value", value)
	value = value * (16383 / 1024)
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["THROTTLE_SET"], simconnect.DWord(value))
}

func (fs *FlightSimulatorSimconnect) FSSetMixtureRich() error {
	slog.Info("FSSetMixtureRich called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["MIXTURE_RICH"], 1)
}

func (fs *FlightSimulatorSimconnect) FSSetMixtureLean() error {
	slog.Info("FSSetMixtureLean called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["MIXTURE_LEAN"], 1)
}

func (fs *FlightSimulatorSimconnect) FSSetMixture(value int) error {
	slog.Info("FSSetMixture called with value: ", "value", value)
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["MIXTURE_SET"], simconnect.DWord(value*(16383/1024)))
}

func (fs *FlightSimulatorSimconnect) FSSetPropellerPitchMax() error {
	slog.Info("FSSetPropellerPitchMax called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["PROP_PITCH_LO"], 0)
}

func (fs *FlightSimulatorSimconnect) FSSetPropellerPitchMin() error {
	slog.Info("FSSetPropellerPitchMin called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["PROP_PITCH_HI"], 0)
}

func (fs *FlightSimulatorSimconnect) FSSetPropellerPitch(value int) error {
	slog.Info("FSSetPropellerPitch called with value: ", "value", value)
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["PROP_PITCH_SET"], simconnect.DWord(value*(16383/1024)))
}

func (fs *FlightSimulatorSimconnect) FSElevatorTrimUp() error {
	slog.Info("FSElevatorTrimUp called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["ELEV_TRIM_UP"], 1)
}

func (fs *FlightSimulatorSimconnect) ElevatorTrimDown() error {
	slog.Info("ElevatorTrimDown called")
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["ELEV_TRIM_DN"], 1)
}

func (fs *FlightSimulatorSimconnect) FSAutoPilotOn() error {
	if fs.autoPilotOn {
		return fs.FSAutoPilotOff()
	}
	slog.Info("FSAutoPilotToggle called")
	fs.autoPilotOn = true
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["AUTOPILOT_ON"], 0)
}
func (fs *FlightSimulatorSimconnect) FSAutoPilotOff() error {
	slog.Info("FSAutoPilotOff called")
	fs.autoPilotOn = false
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["AUTOPILOT_OFF"], 0)
}

func (fs *FlightSimulatorSimconnect) FSAPHeadingHoldOn() error {
	if fs.apHeadingHoldOn {
		return fs.FSAPHeadingHoldOff()
	}
	slog.Info("FSAPHeadingHoldToggle called")
	fs.apHeadingHoldOn = true
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["AP_HDG_HOLD_ON"], 0)
}
func (fs *FlightSimulatorSimconnect) FSAPHeadingHoldOff() error {
	slog.Info("FSAPHeadingHoldToggle called")
	fs.apHeadingHoldOn = false
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["AP_HDG_HOLD_OFF"], 0)
}

func (fs *FlightSimulatorSimconnect) FSAPAltitudeHoldOn() error {
	if fs.apAltitudeHoldOn {
		return fs.FSAPAltitudeHoldOff()
	}
	slog.Info("FSAPAltitudeHoldToggle called")
	fs.apAltitudeHoldOn = true
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["AP_ALT_HOLD_ON"], 0)
}
func (fs *FlightSimulatorSimconnect) FSAPAltitudeHoldOff() error {
	slog.Info("FSAPAltitudeHoldToggle called")
	fs.apAltitudeHoldOn = false
	return fs.handler.TransmitClientEvent(fs.handler.simEvents["AP_ALT_HOLD_OFF"], 0)
}
