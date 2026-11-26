package xplane

import (
	"log/slog"

	"github.com/irai/fshub/fs"
)

type xplaneAction struct {
	id        fs.Variable
	set       func(h *XPlane12, index uint32, value float32) error
	inc       func(h *XPlane12, index uint32, value float32) error
	setString func(h *XPlane12, index uint32, value string) error
}

var xplaneActions [256]xplaneAction // 256 entry is enough for now

func init() {
	// instruments
	xplaneActions[fs.InstrumentHeadingBug.ID] = xplaneAction{id: fs.InstrumentHeadingBug, set: xplaneSetHeadingBug, inc: incCMND("sim/autopilot/heading_up", "sim/autopilot/heading_down")}
	xplaneActions[fs.BaroSettingMB.ID] = xplaneAction{id: fs.BaroSettingMB, set: xplaneSetBaroMB}
	xplaneActions[fs.NavObs.ID] = xplaneAction{id: fs.NavObs, set: xplaneSetNavObs}
	xplaneActions[fs.NavSource.ID] = xplaneAction{id: fs.NavSource, set: xplaneSetNavSource}

	// electrical
	xplaneActions[fs.ElectricalMasterBattery.ID] = xplaneAction{id: fs.ElectricalMasterBattery, set: incCMND("sim/electrical/battery_1_on", "sim/electrical/battery_1_off")} // copilot
	xplaneActions[fs.ElectricalAlternator.ID] = xplaneAction{id: fs.ElectricalAlternator, set: incCMND("sim/electrical/generator_1_on", "sim/electrical/generator_1_off")}   // copilot

	// lights
	xplaneActions[fs.LightsStrobeLights.ID] = xplaneAction{id: fs.LightsStrobeLights, set: incCMND("sim/lights/strobe_lights_on", "sim/lights/strobe_lights_off")}
	xplaneActions[fs.LightsLandingLights.ID] = xplaneAction{id: fs.LightsLandingLights, set: incCMND("sim/lights/landing_lights_on", "sim/lights/landing_lights_off")}
	xplaneActions[fs.LightsTaxiLights.ID] = xplaneAction{id: fs.LightsTaxiLights, set: incCMND("sim/lights/taxi_lights_on", "sim/lights/taxi_lights_off")}
	xplaneActions[fs.LightsBeaconLights.ID] = xplaneAction{id: fs.LightsBeaconLights, set: incCMND("sim/lights/beacon_lights_on", "sim/lights/beacon_lights_off")}
	xplaneActions[fs.LightsNavLights.ID] = xplaneAction{id: fs.LightsNavLights, set: incCMND("sim/lights/nav_lights_on", "sim/lights/nav_lights_off")}

	// autopilot
	xplaneActions[fs.AutopilotMaster.ID] = xplaneAction{id: fs.AutopilotMaster, set: incCMND("sim/autopilot/servos_on", "sim/autopilot/servos_off")}
	xplaneActions[fs.AutopilotHeadingHold.ID] = xplaneAction{id: fs.AutopilotHeadingHold, set: incCMND("sim/autopilot/heading", "sim/autopilot/heading_hold")}
	xplaneActions[fs.AutopilotAltitudeHold.ID] = xplaneAction{id: fs.AutopilotAltitudeHold, set: incCMND("sim/autopilot/altitude_hold", "sim/autopilot/altitude_hold")}
	xplaneActions[fs.AutopilotVerticalSpeedHold.ID] = xplaneAction{id: fs.AutopilotVerticalSpeedHold, set: incCMND("sim/autopilot/vertical_speed", "sim/autopilot/vertical_speed")}
	xplaneActions[fs.AutopilotNavHold.ID] = xplaneAction{id: fs.AutopilotNavHold, set: incCMND("sim/autopilot/nav", "sim/autopilot/nav")}
	xplaneActions[fs.AutopilotFlightDir.ID] = xplaneAction{id: fs.AutopilotFlightDir, set: incCMND("sim/autopilot/fdir_on", "sim/autopilot/fdir_off")}
	xplaneActions[fs.AutopilotApproachHold.ID] = xplaneAction{id: fs.AutopilotApproachHold, set: incCMND("sim/autopilot/approach", "sim/autopilot/approach")}
	xplaneActions[fs.AutopilotFLC.ID] = xplaneAction{id: fs.AutopilotFLC, set: incCMND("sim/autopilot/level_change", "sim/autopilot/level_change")}
	xplaneActions[fs.AutopilotVerticalSpeed.ID] = xplaneAction{id: fs.AutopilotVerticalSpeed, inc: incCMND("sim/autopilot/vertical_speed_up", "sim/autopilot/vertical_speed_down"), set: setDREF("sim/cockpit2/autopilot/vvi_dial_fpm")}
	xplaneActions[fs.AutopilotAltitude.ID] = xplaneAction{id: fs.AutopilotAltitude, inc: incCMND("sim/autopilot/altitude_up", "sim/autopilot/altitude_down"), set: setDREF("sim/cockpit2/autopilot/altitude_dial_ft")}
	xplaneActions[fs.AutopilotAirspeed.ID] = xplaneAction{id: fs.AutopilotAirspeed, set: setDREF("sim/cockpit2/autopilot/airspeed_dial_kts_mach")}

	// controls
	xplaneActions[fs.ControlFlaps.ID] = xplaneAction{id: fs.ControlFlaps, set: xplaneSetFlaps}
	xplaneActions[fs.ControlElevatorTrim.ID] = xplaneAction{id: fs.ControlElevatorTrim, inc: incCMND("sim/flight_controls/pitch_trim_up", "sim/flight_controls/pitch_trim_down")}
	xplaneActions[fs.ControlPitotHeat.ID] = xplaneAction{id: fs.ControlPitotHeat, set: incCMND("sim/ice/pitot_heat0_on", "sim/ice/pitot_heat0_off")}
	xplaneActions[fs.ControlParkingBrake.ID] = xplaneAction{id: fs.ControlParkingBrake, set: setDREF("sim/flightmodel/controls/parkbrake")}
	xplaneActions[fs.ControlLandingGearDown.ID] = xplaneAction{id: fs.ControlLandingGearDown, set: incCMND("sim/flight_controls/landing_gear_down", "sim/flight_controls/landing_gear_up")}

	// fuel
	xplaneActions[fs.FuelPump.ID] = xplaneAction{id: fs.FuelPump, set: xplaneSet(0, "sim/fuel/fuel_pumps_on", "sim/fuel/fuel_pumps_off")}
	xplaneActions[fs.FuelTankSelector.ID] = xplaneAction{id: fs.FuelTankSelector, set: xplaneSetFuelTanks}

	// engine
	xplaneActions[fs.EngineThrottle.ID] = xplaneAction{id: fs.EngineThrottle, set: xplaneSetThrotle}
	xplaneActions[fs.EngineMixture.ID] = xplaneAction{id: fs.EngineMixture, set: xplaneSetMixture}
	xplaneActions[fs.EnginePropellerPitch.ID] = xplaneAction{id: fs.EnginePropellerPitch, set: xplaneSetPropellerPitch}
	xplaneActions[fs.EngineReverseThrust.ID] = xplaneAction{id: fs.EngineReverseThrust, set: xplaneSetReverseTrust}
	xplaneActions[fs.EngineCarbHeat.ID] = xplaneAction{id: fs.EngineCarbHeat, set: incCMND("sim/engines/carb_heat_on", "sim/engines/carb_heat_off")}

	//radio
	xplaneActions[fs.ComRadioActiveToggle.ID] = xplaneAction{id: fs.ComRadioActiveToggle, set: xplaneCom1Com2Toggle}
	xplaneActions[fs.ComRadioStandbySwap.ID] = xplaneAction{id: fs.ComRadioStandbySwap, set: xplaneComRadioSwap}
	xplaneActions[fs.ComRadioFreqWhole.ID] = xplaneAction{id: fs.ComRadioFreqWhole, inc: xplaneComRadioWholeInc}
	xplaneActions[fs.ComRadioFreqFract.ID] = xplaneAction{id: fs.ComRadioFreqFract, inc: xplaneComRadioFractInc}
	xplaneActions[fs.ComRadioStandbySet.ID] = xplaneAction{id: fs.ComRadioStandbySet, set: xplaneComStandbySet}
	xplaneActions[fs.NavRadioActiveToggle.ID] = xplaneAction{id: fs.NavRadioActiveToggle, set: xplaneNav1Nav2Toggle}
	xplaneActions[fs.NavRadioStandbySwap.ID] = xplaneAction{id: fs.NavRadioStandbySwap, set: xplaneNavRadioSwap}
	xplaneActions[fs.NavRadioFreqWhole.ID] = xplaneAction{id: fs.NavRadioFreqWhole, inc: xplaneNavRadioWholeInc}
	xplaneActions[fs.NavRadioFreqFract.ID] = xplaneAction{id: fs.NavRadioFreqFract, inc: xplaneNavRadioFractInc}
	xplaneActions[fs.Transponder.ID] = xplaneAction{id: fs.Transponder, set: xplaneSetTransponder}
	xplaneActions[fs.TransponderIdent.ID] = xplaneAction{id: fs.TransponderIdent, set: xplaneSet(0, "sim/transponder/transponder_ident", "sim/transponder/transponder_ident")}
	xplaneActions[fs.TransponderState.ID] = xplaneAction{id: fs.TransponderState, setString: xplaneSetTransponderState}
	// xplaneActions[FuelPump.ID] = xplaneAction{id: FuelPump, set: xplaneSet(0, "sim/fuel/fuel_pumps_on", "sim/fuel/fuel_pumps_off")}
	// fs2020Actions[TransponderDigit1.ID] = xplaneAction{id: TransponderDigit1, inc: xplaneInc("XPNDR_1_INC", "XPNDR_1_DEC")}
	// fs2020Actions[TransponderDigit2.ID] = xplaneAction{id: TransponderDigit2, inc: xplaneInc("XPNDR_10_INC", "XPNDR_10_DEC")}
	// fs2020Actions[TransponderDigit3.ID] = xplaneAction{id: TransponderDigit3, inc: xplaneInc("XPNDR_100_INC", "XPNDR_100_DEC")}
	// fs2020Actions[TransponderDigit4.ID] = xplaneAction{id: TransponderDigit4, inc: xplaneInc("XPNDR_1000_INC", "XPNDR_1000_DEC")}

	for i := 0; i < len(xplaneActions); i++ {
		if xplaneActions[i].set == nil {
			xplaneActions[i].set = xplaneNoAction
		}
		if xplaneActions[i].inc == nil {
			xplaneActions[i].inc = xplaneNoAction
		}
		if xplaneActions[i].setString == nil {
			xplaneActions[i].setString = xplaneNoActionString
		}
	}
}

func xplaneNoAction(h *XPlane12, index uint32, value float32) error {
	slog.Error("invalid xplane action", "index", index, "value", value)
	return nil
}

func xplaneNoActionString(h *XPlane12, index uint32, value string) error {
	slog.Error("invalid xplane action", "index", index, "value", value)
	return nil
}

func xplaneSet(index uint32, on, off string) func(h *XPlane12, index uint32, value float32) error {
	return func(h *XPlane12, index uint32, value float32) error {
		if value > 0 {
			return h.sendCMND(on)
		}
		return h.sendCMND(off)
	}
}

func incCMND(inc, dec string) func(h *XPlane12, index uint32, value float32) error {
	return func(h *XPlane12, index uint32, value float32) error {
		if value > 0 {
			return h.sendCMND(inc)
		}
		return h.sendCMND(dec)
	}
}

func setDREF(dref string) func(h *XPlane12, index uint32, value float32) error {
	return func(h *XPlane12, index uint32, value float32) error {
		dref := dref
		slog.Info("setDREF", "dref", dref, "value", value)
		return h.sendDREF(dref, value)
	}
}

func xplaneSetFlaps(h *XPlane12, index uint32, pos float32) error {
	switch pos {
	case 0:
		h.sendCMND("sim/flight_controls/flaps_up_full")
		return nil
	case 1:
		h.sendCMND("sim/flight_controls/flaps_detent_1")
		return nil
	case 2:
		h.sendCMND("sim/flight_controls/flaps_detent_2")
		return nil
	case 3:
		h.sendCMND("sim/flight_controls/flaps_down_full")
		return nil
	}
	return h.sendDATA(13, -999, -999, -999, pos/100, pos/100, -999, -999, -999)
}

func xplaneSetFuelTanks(h *XPlane12, index uint32, value float32) error {
	switch value {
	case 1:
		return h.sendCMND("sim/fuel/fuel_selector_lft")
	case 2:
		return h.sendCMND("sim/fuel/fuel_selector_rgt")
	default:
		return h.sendCMND("sim/fuel/fuel_selector_all")
	}
}

func xplaneSetThrotle(h *XPlane12, index uint32, percentage float32) error {
	var throttle1, throttle2, throttle3, throttle4 float32
	throttle1 = -999
	throttle2 = throttle1
	throttle3 = throttle1
	throttle4 = throttle1
	switch index {
	case 1:
		throttle1 = percentage / 100
	case 2:
		throttle2 = percentage / 100
	case 3:
		throttle3 = percentage / 100
	case 4:
		throttle4 = percentage / 100
	default:
		throttle1 = percentage / 100
		throttle2 = throttle1
		throttle3 = throttle1
		throttle4 = throttle1
	}
	return h.sendDATA(25, throttle1, throttle2, throttle3, throttle4, -999, -999, -999, -999)
}

func xplaneSetHeadingBug(h *XPlane12, index uint32, value float32) error {
	return h.sendDREF("sim/cockpit2/autopilot/heading_dial_deg_mag_pilot", value)
}

func xplaneSetBaroMB(h *XPlane12, index uint32, value float32) error {
	_ = index
	return h.sendDREF("sim/cockpit2/gauges/actuators/barometer_setting_in_hg_pilot", value/33.8638866667)
}

func xplaneSetNavObs(h *XPlane12, index uint32, value float32) error {
	switch index {
	case 2:
		return h.sendDREF("sim/cockpit2/radios/actuators/nav2_course_deg_mag_pilot", value)
	case 1:
		return h.sendDREF("sim/cockpit2/radios/actuators/nav1_course_deg_mag_pilot", value)
	default:
		return h.sendDREF("sim/cockpit/radios/gps_course_degtm", value)
	}
}

// xplaneSetNavSource selects what drives the pilot HSI, as GPS_DRIVES_NAV1
// does in MSFS: value > 0 the GPS, else the NAV radio index (1 or 2).
func xplaneSetNavSource(h *XPlane12, index uint32, value float32) error {
	return h.sendDREF("sim/cockpit/switches/HSI_selector", xplaneHSISelector(index, value))
}

// xplaneHSISelector is the HSI_selector value: 0 NAV1, 1 NAV2, 2 GPS.
func xplaneHSISelector(index uint32, value float32) float32 {
	switch {
	case value > 0:
		return 2
	case index == 2:
		return 1
	default:
		return 0
	}
}

func xplaneSetReverseTrust(h *XPlane12, index uint32, value float32) error {
	return nil
}

func xplaneSetMixture(h *XPlane12, index uint32, percentage float32) error {
	var mix1, mix2, mix3, mix4 float32
	mix1 = -999
	mix2 = mix1
	mix3 = mix1
	mix4 = mix1
	switch index {
	case 1:
		mix1 = percentage / 100
	case 2:
		mix2 = percentage / 100
	case 3:
		mix3 = percentage / 100
	case 4:
		mix4 = percentage / 100
	default:
		mix1 = percentage / 100
		mix2 = mix1
		mix3 = mix1
		mix4 = mix1
	}
	return h.sendDATA(29, mix1, mix2, mix3, mix4, -999, -999, -999, -999)
}

func xplaneSetPropellerPitch(h *XPlane12, index uint32, percentage float32) error {
	// propeller value in the kingair is
	const minPro = 699
	const maxPro = 2699

	value := minPro + (maxPro-minPro)*percentage/100

	var mix1, mix2, mix3, mix4 float32
	mix1 = -999
	mix2 = mix1
	mix3 = mix1
	mix4 = mix1
	switch index {
	case 1:
		mix1 = value
	case 2:
		mix2 = value
	case 3:
		mix3 = value
	case 4:
		mix4 = value
	default:
		mix1 = value
		mix2 = mix1
		mix3 = mix1
		mix4 = mix1
	}
	return h.sendDATA(28, mix1, mix2, mix3, mix4, -999, -999, -999, -999)
}

func xplaneSelectComRadio(h *XPlane12, index uint32) xplaneRadio {
	switch index {
	case 1:
		return h.com1Radio
	case 2:
		return h.com2Radio
	}
	switch h.ActiveRadio.Name {
	case "COM1":
		return h.com1Radio
	case "COM2":
		return h.com2Radio
	}
	return h.com1Radio
}

func xplaneCom1Com2Toggle(h *XPlane12, index uint32, value float32) error {
	if h.ActiveRadio.Name == "COM1" {
		h.SetComRadio("COM2")
	} else {
		h.SetComRadio("COM1")
	}
	return h.sendCMND("sim/GPS/g1000n1_com12")
}

// xplaneComStandbySet writes a COM standby frequency (value in kHz) to the
// 8.33 kHz dataref, which holds kHz despite its name (it is read the same
// way, xplaneComFreq).
func xplaneComStandbySet(h *XPlane12, index uint32, value float32) error {
	ref := "sim/cockpit2/radios/actuators/com1_standby_frequency_hz_833"
	if index == 2 || index == 0 && h.ActiveRadio.Name == "COM2" {
		ref = "sim/cockpit2/radios/actuators/com2_standby_frequency_hz_833"
	}
	return h.sendDREF(ref, value)
}

func xplaneComRadioSwap(h *XPlane12, index uint32, value float32) error {
	r := xplaneSelectComRadio(h, index)
	return h.sendCMND(r.swap)
}

func xplaneComRadioWholeInc(h *XPlane12, index uint32, value float32) error {
	r := xplaneSelectComRadio(h, index)
	if value > 0 {
		return h.sendCMND(r.wholeInc)
	}
	return h.sendCMND(r.wholeDec)
}

func xplaneComRadioFractInc(h *XPlane12, index uint32, value float32) error {
	r := xplaneSelectComRadio(h, index)
	if value > 0 {
		return h.sendCMND(r.fracInc)
	}
	return h.sendCMND(r.fracDec)
}

func xplaneSelectNavRadio(h *XPlane12, index uint32) xplaneRadio {
	switch index {
	case 1:
		return h.radioNav1
	case 2:
		return h.radioNav2
	}
	switch h.radioNavSelected.Name {
	case "NAV1":
		return h.radioNav1
	case "NAV2":
		return h.radioNav2
	}
	return h.radioNav1
}

func xplaneNav1Nav2Toggle(h *XPlane12, index uint32, value float32) error {
	if h.radioNavSelected.Name == "NAV1" {
		h.SetNavRadio("NAV2")
	} else {
		h.SetNavRadio("NAV1")
	}
	return h.sendCMND("sim/GPS/g1000n1_nav12")
}

func xplaneNavRadioSwap(h *XPlane12, index uint32, value float32) error {
	r := xplaneSelectNavRadio(h, index)
	return h.sendCMND(r.swap)
}

func xplaneNavRadioWholeInc(h *XPlane12, index uint32, value float32) error {
	r := xplaneSelectNavRadio(h, index)
	if value > 0 {
		return h.sendCMND(r.wholeInc)
	}
	return h.sendCMND(r.wholeDec)
}

func xplaneNavRadioFractInc(h *XPlane12, index uint32, value float32) error {
	r := xplaneSelectNavRadio(h, index)
	if value > 0 {
		return h.sendCMND(r.fracInc)
	}
	return h.sendCMND(r.fracDec)
}

func xplaneSetTransponderState(h *XPlane12, index uint32, value string) error {
	switch value {
	case fs.TransponderStateAlt:
		return h.sendCMND("sim/transponder/transponder_alt")
	case fs.TransponderStateOn:
		return h.sendCMND("sim/transponder/transponder_on")
	case fs.TransponderStateStby:
		return h.sendCMND("sim/transponder/transponder_standby")
	case fs.TransponderStateTst:
		return h.sendCMND("sim/transponder/transponder_ground")
	}
	return h.sendCMND("sim/transponder/transponder_off")
}

func xplaneSetTransponder(h *XPlane12, index uint32, value float32) error {
	return h.sendDREF("sim/cockpit/radios/transponder_code", value)
}
