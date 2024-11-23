package fs

import (
	"errors"
	"log/slog"
	"strings"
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

	b := make([]byte, 1024*4)
	msg, err := fs.simConnect.GetNextDispatch(b)
	if err != nil {
		return nil, err
	}

	if msg.Type() != simconnect.RECV_OPEN {
		return nil, errors.New("unexpected message type")
	}
	data := msg.ToRecvOpen()
	slog.Debug("recv_id_open from simconnect", "data", data)
	fs.fsVersion = data.Version()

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
	return h.fsVersion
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

func (h *FS2020) GetEngines() []Engine {
	engines := make([]Engine, h.aircraft.NumberofEngines)
	copy(engines, h.aircraftEngines[:h.aircraft.NumberofEngines])
	return engines
}

func (h *FS2020) GetAutopilot() Autopilot {
	return h.aircraftAutopilot
}
func (h *FS2020) GetRadio() Radio {
	return h.aircraftRadio
}

func (h *FS2020) GetWeather() Weather {
	return h.weather
}

func (h *FS2020) RegisterNotification(id string, notification string, f func() error) error {
	return h.notification.register(id, notification, f)
}

func (h *FS2020) IsFlying() bool {
	// Flightsimulator automatically start a demo flight plan during the main menu screen.
	// ignore it.
	if h.flightPlan == "" || strings.Contains(h.flightPlan, "MainMenu.FLT") {
		return false
	}
	return h.running && !h.paused
}

func (h *FS2020) FSSet(variable Variable, index uint32, value float32) error {
	return fs2020Actions[variable.ID].set(h, index, value)
}

func (h *FS2020) FSInc(variable Variable, index uint32, value float32) error {
	return fs2020Actions[variable.ID].inc(h, index, value)
}

type fs2020Action struct {
	id  Variable
	set func(h *FS2020, index uint32, value float32) error
	inc func(h *FS2020, index uint32, value float32) error
}

var fs2020Actions [256]fs2020Action // 256 entry is enough for now

func fs2020NoAction(h *FS2020, index uint32, value float32) error {
	slog.Error("invalid", "index", index, "value", value)
	return nil
}

func init() {
	// instruments
	fs2020Actions[InstrumentHeadingBug.ID] = fs2020Action{id: InstrumentHeadingBug,
		set: fs2020SetHeadingBug, inc: fs2020Inc("HEADING_BUG_INC", "HEADING_BUG_DEC")}
	fs2020Actions[PressureAltitude.ID] = fs2020Action{id: PressureAltitude,
		set: nil, inc: fs2020Inc("KOHLSMAN_INC", "KOHLSMAN_DEC")}

	// lights
	fs2020Actions[LightsStrobeLights.ID] = fs2020Action{id: LightsStrobeLights, set: fs2020SetOnOff("STROBES_ON", "STROBES_OFF")}
	fs2020Actions[LightsLandingLights.ID] = fs2020Action{id: LightsLandingLights, set: fs2020SetOnOff("LANDING_LIGHTS_ON", "LANDING_LIGHTS_OFF")}
	fs2020Actions[LightsTaxiLights.ID] = fs2020Action{id: LightsTaxiLights, set: fs2020SetOnOff("TAXI_LIGHTS_ON", "TAXI_LIGHTS_OFF")}
	fs2020Actions[LightsBeaconLights.ID] = fs2020Action{id: LightsBeaconLights, set: fs2020SetOnOff("BEACON_LIGHTS_ON", "BEACON_LIGHTS_OFF")}
	fs2020Actions[LightsNavLights.ID] = fs2020Action{id: LightsNavLights, set: fs2020SetOnOff("NAV_LIGHTS_ON", "NAV_LIGHTS_OFF")}

	// autopilot
	fs2020Actions[AutopilotMaster.ID] = fs2020Action{id: AutopilotMaster, set: fs2020SetOnOff("AP_MASTER", "AP_MASTER")}
	fs2020Actions[AutopilotHeadingHold.ID] = fs2020Action{id: AutopilotHeadingHold, set: fs2020SetOnOff("AP_HDG_HOLD", "AP_HDG_HOLD")}
	fs2020Actions[AutopilotAltitudeHold.ID] = fs2020Action{id: AutopilotAltitudeHold, set: fs2020SetOnOff("AP_ALT_HOLD", "AP_ALT_HOLD")}
	fs2020Actions[AutopilotVerticalSpeedHold.ID] = fs2020Action{id: AutopilotVerticalSpeedHold, set: fs2020SetOnOff("AP_VS_HOLD", "AP_VS_HOLD")}
	fs2020Actions[AutopilotNavHold.ID] = fs2020Action{id: AutopilotNavHold, set: fs2020SetOnOff("AP_NAV1_HOLD", "AP_NAV1_HOLD")}
	fs2020Actions[AutopilotFlightDir.ID] = fs2020Action{id: AutopilotFlightDir, set: fs2020SetOnOff("TOGGLE_FLIGHT_DIRECTOR", "TOGGLE_FLIGHT_DIRECTOR")}
	fs2020Actions[AutopilotApproachHold.ID] = fs2020Action{id: AutopilotApproachHold, set: fs2020SetOnOff("AP_APR_HOLD", "AP_APR_HOLD")}
	fs2020Actions[AutopilotFLC.ID] = fs2020Action{id: AutopilotFlightDir, set: fs2020SetOnOff("FLIGHT_LEVEL_CHANGE", "FLIGHT_LEVEL_CHANGE")}
	fs2020Actions[AutopilotVerticalSpeed.ID] = fs2020Action{id: AutopilotVerticalSpeed, inc: fs2020Inc("AP_VS_VAR_INC", "AP_VS_VAR_DEC")}
	fs2020Actions[AutopilotAltitude.ID] = fs2020Action{id: AutopilotAltitude, inc: fs2020Inc("AP_ALT_VAR_INC", "AP_ALT_VAR_DEC")}

	// controls
	fs2020Actions[ControlFlaps.ID] = fs2020Action{id: ControlFlaps, set: fs2020SetFlaps}
	fs2020Actions[ControlSpoilers.ID] = fs2020Action{id: ControlSpoilers, set: fs2020Percentage("SPOILERS_SET")}
	fs2020Actions[ControlElevatorTrim.ID] = fs2020Action{id: ControlElevatorTrim, inc: fs2020Inc("ELEV_TRIM_UP", "ELEV_TRIM_DN")}
	fs2020Actions[ControlPitotHeat.ID] = fs2020Action{id: ControlPitotHeat, set: fs2020SetOnOff("PITOT_HEAT_ON", "PITOT_HEAT_OFF")}
	fs2020Actions[ControlParkingBrake.ID] = fs2020Action{id: ControlParkingBrake, set: fs2020SetOnOff("PARKING_BRAKE_SET", "PARKING_BRAKE_SET")}
	fs2020Actions[ControlLandingGearDown.ID] = fs2020Action{id: ControlLandingGearDown, set: fs2020SetOnOff("GEAR_DOWN", "GEAR_UP")}

	// fuel
	fs2020Actions[FuelPump.ID] = fs2020Action{id: FuelPump, set: ms2020SetFuelPump}
	fs2020Actions[FuelShutoffValve.ID] = fs2020Action{id: FuelShutoffValve, set: fs2020SetOnOff("SHUTOFF_VALVE_TOGGLE", "SHUTOFF_VALVE_TOGGLE")}
	fs2020Actions[FuelTankSelector.ID] = fs2020Action{id: FuelTankSelector, set: fs2020FuelTanks}

	// engine
	fs2020Actions[EngineThrottle.ID] = fs2020Action{id: EngineThrottle, set: ms2020SetThrotle}
	fs2020Actions[EngineMixture.ID] = fs2020Action{id: EngineMixture, set: fs2020SetMixture}
	fs2020Actions[EnginePropellerPitch.ID] = fs2020Action{id: EnginePropellerPitch, set: fs2020SetPropellerPitch}
	fs2020Actions[EngineReverseThrust.ID] = fs2020Action{id: EngineReverseThrust, set: fs2020SetReverseTrust}
	fs2020Actions[EngineCarbHeat.ID] = fs2020Action{id: EngineCarbHeat, set: fs2020SetOnOff("ANTI_ICE_ON", "ANTI_ICE_OFF")}

	//radio
	fs2020Actions[ComRadioActiveToggle.ID] = fs2020Action{id: ComRadioActiveToggle, set: fs2020Com1Com2Toggle}
	fs2020Actions[ComRadioStandbySwap.ID] = fs2020Action{id: ComRadioStandbySwap, set: fs2020ComRadioSwap}
	fs2020Actions[ComRadioFreqWhole.ID] = fs2020Action{id: ComRadioFreqWhole, inc: fs2020IncComRadioWhole}
	fs2020Actions[ComRadioFreqFract.ID] = fs2020Action{id: ComRadioFreqFract, inc: fs2020IncComRadioFract}
	fs2020Actions[NavRadioActiveToggle.ID] = fs2020Action{id: NavRadioActiveToggle, set: fs2020Nav1Nav2Toggle}
	fs2020Actions[NavRadioStandbySwap.ID] = fs2020Action{id: NavRadioStandbySwap, set: fs2020NavRadioSwap}
	fs2020Actions[NavRadioFreqWhole.ID] = fs2020Action{id: NavRadioFreqWhole, inc: fs2020IncNavRadioWhole}
	fs2020Actions[NavRadioFreqFract.ID] = fs2020Action{id: NavRadioFreqFract, inc: fs2020IncNavRadioFract}
	fs2020Actions[TransponderDigit1.ID] = fs2020Action{id: TransponderDigit1, inc: fs2020Inc("XPNDR_1_INC", "XPNDR_1_DEC")}
	fs2020Actions[TransponderDigit2.ID] = fs2020Action{id: TransponderDigit2, inc: fs2020Inc("XPNDR_10_INC", "XPNDR_10_DEC")}
	fs2020Actions[TransponderDigit3.ID] = fs2020Action{id: TransponderDigit3, inc: fs2020Inc("XPNDR_100_INC", "XPNDR_100_DEC")}
	fs2020Actions[Transponder.ID] = fs2020Action{id: Transponder, set: fs2020SetTransponder}
	fs2020Actions[TransponderIdent.ID] = fs2020Action{id: TransponderIdent, set: fs2020SetOnOff("XPNDR_IDENT_ON", "XPNDR_IDENT_OFF")}
	fs2020Actions[TransponderState.ID] = fs2020Action{id: TransponderState, set: fs2020SetTransponderState}

	// to be safe populate all empty actions with a default
	for i := range fs2020Actions {
		if fs2020Actions[i].set == nil {
			fs2020Actions[i].set = fs2020NoAction
		}
		if fs2020Actions[i].inc == nil {
			fs2020Actions[i].inc = fs2020NoAction
		}
	}
}

func fs2020SetOnOff(on, off string) func(h *FS2020, index uint32, value float32) error {
	return func(h *FS2020, index uint32, value float32) error {
		if value > 0 {
			return h.transmitClientEvent(h.simEvents[on], 1)
		}
		return h.transmitClientEvent(h.simEvents[off], 0)
	}
}

func fs2020Inc(inc, dec string) func(h *FS2020, index uint32, value float32) error {
	return func(h *FS2020, index uint32, value float32) error {
		if value > 0 {
			return h.transmitClientEvent(h.simEvents[inc], 1)
		}
		return h.transmitClientEvent(h.simEvents[dec], 1)
	}
}

func fs2020Percentage(s string) func(h *FS2020, index uint32, value float32) error {
	return func(h *FS2020, index uint32, value float32) error {
		return h.transmitClientEvent(h.simEvents[s], pToAxis(value))
	}
}

func fs2020SetHeadingBug(h *FS2020, index uint32, value float32) error {
	return h.transmitClientEvent(h.simEvents["HEADING_BUG_SET"], uint32(h.coreInstruments.HeadingIndicator))
}

func fs2020SetFlaps(h *FS2020, index uint32, pos float32) error {
	if int(pos) <= h.aircraft.NumberFlapPositions && h.aircraft.NumberFlapPositions > 0 {
		return h.transmitClientEvent(h.simEvents["FLAPS_SET"], uint32(int(pos)*ms2020AxisResolution/h.aircraft.NumberFlapPositions))
	}
	// if not a position then it is a percentage
	return h.transmitClientEvent(h.simEvents["FLAPS_SET"], pToAxis(pos))
}

func fs2020FuelTanks(h *FS2020, index uint32, value float32) error {
	switch value {
	case 1:
		return h.transmitClientEvent(h.simEvents["FUEL_SELECTOR_LEFT"], 1)
	case 2:
		return h.transmitClientEvent(h.simEvents["FUEL_SELECTOR_RIGHT"], 1)
	default:
		return h.transmitClientEvent(h.simEvents["FUEL_SELECTOR_ALL"], 1)
	}
}

func ms2020SetFuelPump(h *FS2020, index uint32, value float32) error {
	switch value {
	case 0: // pump off
		if h.aircraft.NewFuelSystem { // newer and complex aircraft
			return h.transmitClientEvent(h.simEvents["FUELSYSTEM_PUMP_OFF"], 1) // FUEL_SYSTEM - P28A fuel pump
		}

		if h.aircraftEngines[0].FuelPump {
			return h.transmitClientEvent(h.simEvents["FUEL_PUMP"], 0) // toggle - legacy FUEL cessna 182 fueld pump
		}
	default:

		if h.aircraft.NewFuelSystem { // newer and complex aircraft
			return h.transmitClientEvent(h.simEvents["FUELSYSTEM_PUMP_ON"], 1) // FUEL_SYSTEM - P28A fuel pump
		}

		// toggle - used in simple aircraft
		// cessna 182, diamond da40
		if !h.aircraftEngines[0].FuelPump {
			return h.transmitClientEvent(h.simEvents["FUEL_PUMP"], 0)
		}
	}
	return nil
}

func ms2020SetThrotle(h *FS2020, index uint32, percentage float32) error {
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

func fs2020SetReverseTrust(h *FS2020, index uint32, percentage float32) error {
	// negative value sets reverse thrust
	// tested with King Air 350i and TBM930
	return h.transmitClientEvent(h.simEvents["THROTTLE_SET"], pToAxis(percentage)-1)

}

func fs2020SetMixture(h *FS2020, index uint32, percentage float32) error {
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

func fs2020SetPropellerPitch(h *FS2020, index uint32, percentage float32) error {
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

func fs2020Com1Com2Toggle(h *FS2020, index uint32, value float32) error {
	if h.radioComSelected.Name == "COM1" {
		h.SetComRadio("COM2")
	} else {
		h.SetComRadio("COM1")
	}
	return nil
}

func fs2020ComRadioSwap(h *FS2020, index uint32, value float32) error {
	switch index {
	case 1:
		return h.transmitClientEvent(h.radioCom1.swap, 1)
	case 2:
		return h.transmitClientEvent(h.radioCom2.swap, 1)
	default:
		return h.transmitClientEvent(h.radioComSelected.swap, 0)
	}
}

func fs2020IncComRadioWhole(h *FS2020, index uint32, value float32) error {
	switch index {
	case 1:
		if value > 0 {
			return h.transmitClientEvent(h.radioCom1.wholeInc, 1)
		}
		return h.transmitClientEvent(h.radioCom1.wholeDec, 1)
	case 2:
		if value > 0 {
			return h.transmitClientEvent(h.radioCom2.wholeInc, 1)
		}
		return h.transmitClientEvent(h.radioCom2.wholeDec, 1)
	default:
		if value > 0 {
			return h.transmitClientEvent(h.radioComSelected.wholeInc, 0)
		}
		return h.transmitClientEvent(h.radioComSelected.wholeDec, 0)
	}
}

func fs2020IncComRadioFract(h *FS2020, index uint32, value float32) error {
	switch index {
	case 1:
		if value > 0 {
			return h.transmitClientEvent(h.radioCom1.fracInc, 1)
		}
		return h.transmitClientEvent(h.radioCom1.fracDec, 1)
	case 2:
		if value > 0 {
			return h.transmitClientEvent(h.radioCom2.fracInc, 1)
		}
		return h.transmitClientEvent(h.radioCom2.fracDec, 1)
	default:
		if value > 0 {
			return h.transmitClientEvent(h.radioComSelected.fracInc, 0)
		}
		return h.transmitClientEvent(h.radioComSelected.fracDec, 0)
	}
}

func fs2020Nav1Nav2Toggle(h *FS2020, index uint32, value float32) error {
	if h.radioNavSelected.Name == "NAV1" {
		h.SetNavRadio("NAV2")
	} else {
		h.SetNavRadio("NAV1")
	}
	return nil
}

func fs2020NavRadioSwap(h *FS2020, index uint32, value float32) error {
	switch index {
	case 1:
		return h.transmitClientEvent(h.radioNav1.swap, 1)
	case 2:
		return h.transmitClientEvent(h.radioNav2.swap, 1)
	default:
		return h.transmitClientEvent(h.radioNavSelected.swap, 0)
	}
}

func fs2020IncNavRadioWhole(h *FS2020, index uint32, value float32) error {
	switch index {
	case 1:
		if value > 0 {
			return h.transmitClientEvent(h.radioNav1.wholeInc, 1)
		}
		return h.transmitClientEvent(h.radioNav1.wholeDec, 1)
	case 2:
		if value > 0 {
			return h.transmitClientEvent(h.radioNav2.wholeInc, 1)
		}
		return h.transmitClientEvent(h.radioNav2.wholeDec, 1)
	default:
		if value > 0 {
			return h.transmitClientEvent(h.radioNavSelected.wholeInc, 0)
		}
		return h.transmitClientEvent(h.radioNavSelected.wholeDec, 0)
	}
}

func fs2020IncNavRadioFract(h *FS2020, index uint32, value float32) error {
	switch index {
	case 1:
		if value > 0 {
			return h.transmitClientEvent(h.radioNav1.fracInc, 1)
		}
		return h.transmitClientEvent(h.radioNav1.fracDec, 1)
	case 2:
		if value > 0 {
			return h.transmitClientEvent(h.radioNav2.fracInc, 1)
		}
		return h.transmitClientEvent(h.radioNav2.fracDec, 1)
	default:
		if value > 0 {
			return h.transmitClientEvent(h.radioNavSelected.fracInc, 0)
		}
		return h.transmitClientEvent(h.radioNavSelected.fracDec, 0)
	}
}

func fs2020SetTransponder(h *FS2020, index uint32, value float32) error {
	return h.transmitClientEvent(h.simEvents["XPNDR_SET"], simconnect.FloatToBCD16(value))
}

func fs2020SetTransponderState(h *FS2020, index uint32, value float32) error {
	v := uint32(value)
	return h.setClientData(h.transponderStateVarID, v)
}
