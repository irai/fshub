package msfs

import (
	"fmt"
	"math"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/simconnect"
)

// pToAxis converts a percentage to a uint32 axis value
func pToAxis(percentage float32) uint32 {
	return uint32(ms2020AxisResolution * percentage / 100)
}

type fs2020Action struct {
	id        fs.Variable
	set       func(h *FS2020, index uint32, value float32) error
	inc       func(h *FS2020, index uint32, value float32) error
	setString func(h *FS2020, index uint32, value string) error
}

var fs2020Actions [256]fs2020Action // 256 entry is enough for now

func init() {
	// instruments
	fs2020Actions[fs.InstrumentHeadingBug.ID] = fs2020Action{id: fs.InstrumentHeadingBug,
		set: fs2020SetHeadingBug, inc: fs2020Inc("HEADING_BUG_INC", "HEADING_BUG_DEC")}
	fs2020Actions[fs.PressureAltitude.ID] = fs2020Action{id: fs.PressureAltitude,
		set: nil, inc: fs2020Inc("KOHLSMAN_INC", "KOHLSMAN_DEC")}
	fs2020Actions[fs.BaroSettingMB.ID] = fs2020Action{id: fs.BaroSettingMB, set: fs2020SetBaroMB}
	fs2020Actions[fs.NavObs.ID] = fs2020Action{id: fs.NavObs, set: fs2020SetNavObs}
	fs2020Actions[fs.NavSource.ID] = fs2020Action{id: fs.NavSource, set: fs2020SetNavSource}

	// lights
	fs2020Actions[fs.ElectricalMasterBattery.ID] = fs2020Action{id: fs.ElectricalMasterBattery, set: fs2020SetIndexed("MASTER_BATTERY_ON", "MASTER_BATTERY_OFF")}
	fs2020Actions[fs.ElectricalAlternator.ID] = fs2020Action{id: fs.ElectricalAlternator, set: fs2020SetIndexed("ALTERNATOR_ON", "ALTERNATOR_OFF")}
	fs2020Actions[fs.LightsStrobeLights.ID] = fs2020Action{id: fs.LightsStrobeLights, set: fs2020SetOnOff("STROBES_ON", "STROBES_OFF")}
	fs2020Actions[fs.LightsLandingLights.ID] = fs2020Action{id: fs.LightsLandingLights, set: fs2020SetOnOff("LANDING_LIGHTS_ON", "LANDING_LIGHTS_OFF")}
	fs2020Actions[fs.LightsTaxiLights.ID] = fs2020Action{id: fs.LightsTaxiLights, set: fs2020SetOnOff("TAXI_LIGHTS_ON", "TAXI_LIGHTS_OFF")}
	fs2020Actions[fs.LightsBeaconLights.ID] = fs2020Action{id: fs.LightsBeaconLights, set: fs2020SetOnOff("BEACON_LIGHTS_ON", "BEACON_LIGHTS_OFF")}
	fs2020Actions[fs.LightsNavLights.ID] = fs2020Action{id: fs.LightsNavLights, set: fs2020SetOnOff("NAV_LIGHTS_ON", "NAV_LIGHTS_OFF")}

	// autopilot
	fs2020Actions[fs.AutopilotMaster.ID] = fs2020Action{id: fs.AutopilotMaster, set: fs2020SetOnOff("AP_MASTER", "AP_MASTER")}
	fs2020Actions[fs.AutopilotHeadingHold.ID] = fs2020Action{id: fs.AutopilotHeadingHold, set: fs2020SetOnOff("AP_PANEL_HEADING_HOLD", "AP_PANEL_HEADING_HOLD")}
	fs2020Actions[fs.AutopilotAltitudeHold.ID] = fs2020Action{id: fs.AutopilotAltitudeHold, set: fs2020SetOnOff("AP_ALT_HOLD", "AP_ALT_HOLD")}
	fs2020Actions[fs.AutopilotVerticalSpeedHold.ID] = fs2020Action{id: fs.AutopilotVerticalSpeedHold, set: fs2020SetOnOff("AP_VS_HOLD", "AP_VS_HOLD")}
	fs2020Actions[fs.AutopilotNavHold.ID] = fs2020Action{id: fs.AutopilotNavHold, set: fs2020SetOnOff("AP_NAV1_HOLD", "AP_NAV1_HOLD")}
	fs2020Actions[fs.AutopilotFlightDir.ID] = fs2020Action{id: fs.AutopilotFlightDir, set: fs2020SetOnOff("TOGGLE_FLIGHT_DIRECTOR", "TOGGLE_FLIGHT_DIRECTOR")}
	fs2020Actions[fs.AutopilotApproachHold.ID] = fs2020Action{id: fs.AutopilotApproachHold, set: fs2020SetOnOff("AP_APR_HOLD", "AP_APR_HOLD")}
	fs2020Actions[fs.AutopilotFLC.ID] = fs2020Action{id: fs.AutopilotFLC, set: fs2020SetOnOff("FLIGHT_LEVEL_CHANGE", "FLIGHT_LEVEL_CHANGE")}
	// SIM_SET of the references used to be ignored (inc only): a live run on
	// 2026-11-26 set AP_ALTITUDE 2500 and the reference stayed at 0
	fs2020Actions[fs.AutopilotVerticalSpeed.ID] = fs2020Action{id: fs.AutopilotVerticalSpeed, set: fs2020SetSigned("AP_VS_VAR_SET_ENGLISH"), inc: fs2020Inc("AP_VS_VAR_INC", "AP_VS_VAR_DEC")}
	fs2020Actions[fs.AutopilotAltitude.ID] = fs2020Action{id: fs.AutopilotAltitude, set: fs2020SetSigned("AP_ALT_VAR_SET_ENGLISH"), inc: fs2020Inc("AP_ALT_VAR_INC", "AP_ALT_VAR_DEC")}
	fs2020Actions[fs.AutopilotAirspeed.ID] = fs2020Action{id: fs.AutopilotAirspeed, set: fs2020SetAirspeed, inc: fs2020Inc("AP_SPD_VAR_INC", "AP_SPD_VAR_DEC")}

	// controls
	fs2020Actions[fs.ControlFlaps.ID] = fs2020Action{id: fs.ControlFlaps, set: fs2020SetFlaps}
	fs2020Actions[fs.ControlSpoilers.ID] = fs2020Action{id: fs.ControlSpoilers, set: fs2020Percentage("SPOILERS_SET")}
	fs2020Actions[fs.ControlElevatorTrim.ID] = fs2020Action{id: fs.ControlElevatorTrim, inc: fs2020Inc("ELEV_TRIM_UP", "ELEV_TRIM_DN")}
	fs2020Actions[fs.ControlPitotHeat.ID] = fs2020Action{id: fs.ControlPitotHeat, set: fs2020SetOnOff("PITOT_HEAT_ON", "PITOT_HEAT_OFF")}
	fs2020Actions[fs.ControlParkingBrake.ID] = fs2020Action{id: fs.ControlParkingBrake, set: fs2020SetOnOff("PARKING_BRAKE_SET", "PARKING_BRAKE_SET")}
	fs2020Actions[fs.ControlLandingGearDown.ID] = fs2020Action{id: fs.ControlLandingGearDown, set: fs2020SetOnOff("GEAR_DOWN", "GEAR_UP")}

	// fuel
	fs2020Actions[fs.FuelPump.ID] = fs2020Action{id: fs.FuelPump, set: ms2020SetFuelPump}
	fs2020Actions[fs.FuelShutoffValve.ID] = fs2020Action{id: fs.FuelShutoffValve, set: fs2020SetOnOff("SHUTOFF_VALVE_TOGGLE", "SHUTOFF_VALVE_TOGGLE")}
	fs2020Actions[fs.FuelTankSelector.ID] = fs2020Action{id: fs.FuelTankSelector, set: fs2020FuelTanks}

	// engine
	fs2020Actions[fs.EngineThrottle.ID] = fs2020Action{id: fs.EngineThrottle, set: ms2020SetThrotle}
	fs2020Actions[fs.EngineMixture.ID] = fs2020Action{id: fs.EngineMixture, set: fs2020SetMixture}
	fs2020Actions[fs.EnginePropellerPitch.ID] = fs2020Action{id: fs.EnginePropellerPitch, set: fs2020SetPropellerPitch}
	fs2020Actions[fs.EngineReverseThrust.ID] = fs2020Action{id: fs.EngineReverseThrust, set: fs2020SetReverseTrust}
	fs2020Actions[fs.EngineCarbHeat.ID] = fs2020Action{id: fs.EngineCarbHeat, set: fs2020SetOnOff("ANTI_ICE_ON", "ANTI_ICE_OFF")}
	fs2020Actions[fs.EngineMagnetoBoth.ID] = fs2020Action{id: fs.EngineMagnetoBoth, set: fs2020SetMagneto(magnetoBoth)}
	fs2020Actions[fs.EngineMagnetoRight.ID] = fs2020Action{id: fs.EngineMagnetoRight, set: fs2020SetMagneto(magnetoRight)}
	fs2020Actions[fs.EngineMagnetoLeft.ID] = fs2020Action{id: fs.EngineMagnetoLeft, set: fs2020SetMagneto(magnetoLeft)}

	//radio
	fs2020Actions[fs.ComRadioActiveToggle.ID] = fs2020Action{id: fs.ComRadioActiveToggle, set: fs2020Com1Com2Toggle}
	fs2020Actions[fs.ComRadioStandbySwap.ID] = fs2020Action{id: fs.ComRadioStandbySwap, set: fs2020ComRadioSwap}
	fs2020Actions[fs.ComRadioFreqWhole.ID] = fs2020Action{id: fs.ComRadioFreqWhole, inc: fs2020IncComRadioWhole}
	fs2020Actions[fs.ComRadioFreqFract.ID] = fs2020Action{id: fs.ComRadioFreqFract, inc: fs2020IncComRadioFract}
	fs2020Actions[fs.ComRadioStandbySet.ID] = fs2020Action{id: fs.ComRadioStandbySet, set: fs2020SetComStandby}
	fs2020Actions[fs.NavRadioActiveToggle.ID] = fs2020Action{id: fs.NavRadioActiveToggle, set: fs2020Nav1Nav2Toggle}
	fs2020Actions[fs.NavRadioStandbySwap.ID] = fs2020Action{id: fs.NavRadioStandbySwap, set: fs2020NavRadioSwap}
	fs2020Actions[fs.NavRadioFreqWhole.ID] = fs2020Action{id: fs.NavRadioFreqWhole, inc: fs2020IncNavRadioWhole}
	fs2020Actions[fs.NavRadioFreqFract.ID] = fs2020Action{id: fs.NavRadioFreqFract, inc: fs2020IncNavRadioFract}
	fs2020Actions[fs.NavRadioStandbySet.ID] = fs2020Action{id: fs.NavRadioStandbySet, set: fs2020SetNavStandby}
	fs2020Actions[fs.TransponderDigit1.ID] = fs2020Action{id: fs.TransponderDigit1, inc: fs2020Inc("XPNDR_1_INC", "XPNDR_1_DEC")}
	fs2020Actions[fs.TransponderDigit2.ID] = fs2020Action{id: fs.TransponderDigit2, inc: fs2020Inc("XPNDR_10_INC", "XPNDR_10_DEC")}
	fs2020Actions[fs.TransponderDigit3.ID] = fs2020Action{id: fs.TransponderDigit3, inc: fs2020Inc("XPNDR_100_INC", "XPNDR_100_DEC")}
	fs2020Actions[fs.TransponderDigit4.ID] = fs2020Action{id: fs.TransponderDigit4, inc: fs2020Inc("XPNDR_1000_INC", "XPNDR_1000_DEC")}
	fs2020Actions[fs.Transponder.ID] = fs2020Action{id: fs.Transponder, set: fs2020SetTransponder}
	fs2020Actions[fs.TransponderIdent.ID] = fs2020Action{id: fs.TransponderIdent, set: fs2020SetOnOff("XPNDR_IDENT_ON", "XPNDR_IDENT_OFF")}
	fs2020Actions[fs.TransponderState.ID] = fs2020Action{id: fs.TransponderState, setString: fs2020SetTransponderState}
}

// Supports returns what the MSFS link can do with a variable.
func Supports(v fs.Variable) fs.Support {
	a := fs2020Actions[v.ID]
	return fs.Support{Set: a.set != nil, Inc: a.inc != nil, SetString: a.setString != nil}
}

// fs2020SetIndexed switches battery or alternator index on or off. The
// events take the number of the battery.N or alternator.N of the aircraft
// (SDK, Aircraft Electrical Events); index 0 is the first.
func fs2020SetIndexed(on, off string) func(h *FS2020, index uint32, value float32) error {
	return func(h *FS2020, index uint32, value float32) error {
		ev := off
		if value > 0 {
			ev = on
		}
		return h.transmitClientEvent(h.simEvents[ev], max(index, 1))
	}
}

// The positions of a magneto switch, as MAGNETO1_SET takes them
// (Engine_ParametersFn.xml in the SDK's ModelBehaviorDefs).
const (
	magnetoRight = 1
	magnetoLeft  = 2
	magnetoBoth  = 3
)

// fs2020SetMagneto turns a magneto switch to a position (value > 0) or to
// off (0), for engine index 1 to 4, or every engine for 0. OFF and BOTH have
// their own events. LEFT and RIGHT go through MAGNETO1_SET, as the
// simulator's own cockpits send it: MAGNETO1_LEFT and MAGNETO1_RIGHT toggle
// one magneto, so the result depends on where the switch was. Not yet
// checked against a running simulator.
func fs2020SetMagneto(position uint32) func(h *FS2020, index uint32, value float32) error {
	return func(h *FS2020, index uint32, value float32) error {
		if index > maxEngines {
			return fs.ErrUnsupported
		}
		first, last := index, index
		if index == 0 {
			first, last = 1, maxEngines
		}
		for n := first; n <= last; n++ {
			ev, param := magnetoEvent(n, position, value > 0)
			if err := h.transmitClientEvent(h.simEvents[ev], param); err != nil {
				return err
			}
		}
		return nil
	}
}

// magnetoEvent is the event, with its parameter, that turns engine n's
// magneto switch to position, or to off.
func magnetoEvent(n, position uint32, on bool) (string, uint32) {
	switch {
	case !on:
		return fmt.Sprintf("MAGNETO%d_OFF", n), 0
	case position == magnetoBoth:
		return fmt.Sprintf("MAGNETO%d_BOTH", n), 0
	}
	return fmt.Sprintf("MAGNETO%d_SET", n), position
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

// fs2020SetSigned sends a set event whose parameter is a signed whole
// number (AP_VS_VAR_SET_ENGLISH takes negative rates as two's complement).
func fs2020SetSigned(event string) func(h *FS2020, index uint32, value float32) error {
	return func(h *FS2020, index uint32, value float32) error {
		return h.transmitClientEvent(h.simEvents[event], uint32(int32(math.Round(float64(value)))))
	}
}

func fs2020Percentage(s string) func(h *FS2020, index uint32, value float32) error {
	return func(h *FS2020, index uint32, value float32) error {
		return h.transmitClientEvent(h.simEvents[s], pToAxis(value))
	}
}

func fs2020SetHeadingBug(h *FS2020, index uint32, value float32) error {
	return h.transmitClientEvent(h.simEvents["HEADING_BUG_SET"], uint32(value))
}

// fs2020SetAirspeed sets the autopilot airspeed reference in knots.
func fs2020SetAirspeed(h *FS2020, index uint32, value float32) error {
	if value < 0 {
		value = 0
	}
	return h.transmitClientEvent(h.simEvents["AP_SPD_VAR_SET"], uint32(value))
}

func fs2020SetBaroMB(h *FS2020, index uint32, value float32) error {
	return h.transmitClientEvent(h.simEvents["KOHLSMAN_SET"], uint32(value*16))
}

// fs2020SetNavObs sets a course: VOR1_SET / VOR2_SET for NAV1 and NAV2
// (MSFS 2024 ignores VOR1_OBS_SET, found in a live run on 2026-11-26),
// GPS_OBS_SET for index 0.
func fs2020SetNavObs(h *FS2020, index uint32, value float32) error {
	switch index {
	case 2:
		return h.transmitClientEvent(h.simEvents["VOR2_SET"], uint32(value))
	case 1:
		return h.transmitClientEvent(h.simEvents["VOR1_SET"], uint32(value))
	default:
		return h.transmitClientEvent(h.simEvents["GPS_OBS_SET"], uint32(value))
	}
}

// fs2020SetNavSource sets whether the GPS drives NAV1 (value > 0) or the
// NAV1 radio does. Aircraft with their own CDI logic ignore it (the MSFS
// 2024 Dakota, 2026-11-26).
func fs2020SetNavSource(h *FS2020, index uint32, value float32) error {
	_ = index
	return h.setGPSDrivesNav1(value > 0)
}

// setGPSDrivesNav1 sets the GPS/NAV switch. MSFS has only a toggle event
// (TOGGLE_GPS_DRIVES_NAV1; a live run on 2026-11-26 rejected GPS_DRIVES_NAV1
// as an unknown event name), so it toggles when the GPS DRIVES NAV1
// variable differs from on.
func (h *FS2020) setGPSDrivesNav1(on bool) error {
	if h.gpsDrivesNav1.Load() == on {
		return nil
	}
	if err := h.transmitClientEvent(h.simEvents["TOGGLE_GPS_DRIVES_NAV1"], 0); err != nil {
		return err
	}
	h.gpsDrivesNav1.Store(on) // until the next navigation update says otherwise
	return nil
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
		if h.aircraft.NewFuelSystem {
			// tested on Corvalis 400 & C172 G1000 -(FS2024)
			h.transmitClientEventEx1(h.simEvents["FUELSYSTEM_JUNCTION_SET"], 1, 2, 0, 0, 0) // left = 2
		}
		return h.transmitClientEvent(h.simEvents["FUEL_SELECTOR_LEFT"], 1)
	case 2:
		if h.aircraft.NewFuelSystem {
			h.transmitClientEventEx1(h.simEvents["FUELSYSTEM_JUNCTION_SET"], 1, 3, 0, 0, 0) // right = 3
		}
		return h.transmitClientEvent(h.simEvents["FUEL_SELECTOR_RIGHT"], 1)
	default:
		if h.aircraft.NewFuelSystem {
			h.transmitClientEventEx1(h.simEvents["FUELSYSTEM_JUNCTION_SET"], 1, 1, 0, 0, 0) // both = 1
		}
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

// fs2020Com1Com2Toggle moves the pilot's transmitter to the other COM radio.
// The selection follows when the simulator reports it (audioData); if it
// never reports one, it is kept here.
func fs2020Com1Com2Toggle(h *FS2020, index uint32, value float32) error {
	name, com := "COM2", 2
	if h.radioComSelected.Name != "COM1" {
		name, com = "COM1", 1
	}
	if _, ok := h.Audio(); !ok {
		h.SetComRadio(name)
	}
	return h.SetTransmitter(com)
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

// fs2020SetComStandby sets a COM standby frequency directly (value in kHz,
// index 2 for COM2), whatever the radio's channel spacing.
func fs2020SetComStandby(h *FS2020, index uint32, value float32) error {
	ev := "COM_STBY_RADIO_SET_HZ"
	if index == 2 {
		ev = "COM2_STBY_RADIO_SET_HZ"
	}
	return h.transmitClientEvent(h.simEvents[ev], uint32(value+0.5)*1000)
}

// AircraftSystems implements fs.SystemsReporter: the radios MSFS's events
// reach (COM1 and COM2, NAV1 and NAV2) and its one transponder. An aircraft
// with a single COM ignores the COM2 events.
func (h *FS2020) AircraftSystems() fs.AircraftSystems {
	return fs.AircraftSystems{COM: 2, NAV: 2, XPDR: 1}
}

// fs2020SetNavStandby sets a NAV standby frequency directly (value in kHz,
// index 2 for NAV2). Not yet checked against a running simulator.
func fs2020SetNavStandby(h *FS2020, index uint32, value float32) error {
	ev := "NAV1_STBY_SET_HZ"
	if index == 2 {
		ev = "NAV2_STBY_SET_HZ"
	}
	return h.transmitClientEvent(h.simEvents[ev], uint32(value+0.5)*1000)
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

func fs2020SetTransponderState(h *FS2020, index uint32, value string) error {
	return h.setClientData(h.transponderStateVarID, toTransponderState(value))
}
