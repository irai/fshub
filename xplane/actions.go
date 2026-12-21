package xplane

import (
	"fmt"
	"math"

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
	xplaneActions[fs.PressureAltitude.ID] = xplaneAction{id: fs.PressureAltitude, inc: incCMND("sim/instruments/barometer_up", "sim/instruments/barometer_down")}
	xplaneActions[fs.BaroSettingMB.ID] = xplaneAction{id: fs.BaroSettingMB, set: xplaneSetBaroMB}
	xplaneActions[fs.NavObs.ID] = xplaneAction{id: fs.NavObs, set: xplaneSetNavObs}
	xplaneActions[fs.NavSource.ID] = xplaneAction{id: fs.NavSource, set: xplaneSetNavSource}

	// electrical
	xplaneActions[fs.ElectricalMasterBattery.ID] = xplaneAction{id: fs.ElectricalMasterBattery, set: numberedCMND(2, "sim/electrical/battery_%d_on", "sim/electrical/battery_%d_off")}
	xplaneActions[fs.ElectricalAlternator.ID] = xplaneAction{id: fs.ElectricalAlternator, set: numberedCMND(8, "sim/electrical/generator_%d_on", "sim/electrical/generator_%d_off")}

	// lights
	xplaneActions[fs.LightsStrobeLights.ID] = xplaneAction{id: fs.LightsStrobeLights, set: incCMND("sim/lights/strobe_lights_on", "sim/lights/strobe_lights_off")}
	xplaneActions[fs.LightsLandingLights.ID] = xplaneAction{id: fs.LightsLandingLights, set: incCMND("sim/lights/landing_lights_on", "sim/lights/landing_lights_off")}
	xplaneActions[fs.LightsTaxiLights.ID] = xplaneAction{id: fs.LightsTaxiLights, set: incCMND("sim/lights/taxi_lights_on", "sim/lights/taxi_lights_off")}
	xplaneActions[fs.LightsBeaconLights.ID] = xplaneAction{id: fs.LightsBeaconLights, set: incCMND("sim/lights/beacon_lights_on", "sim/lights/beacon_lights_off")}
	xplaneActions[fs.LightsNavLights.ID] = xplaneAction{id: fs.LightsNavLights, set: incCMND("sim/lights/nav_lights_on", "sim/lights/nav_lights_off")}

	// autopilot. The mode buttons are presses, as the MSFS events are
	// (AP_MASTER, AP_PANEL_HEADING_HOLD ... toggle): X-Plane's mode commands
	// toggle too, so a set sends the same command whatever the value. There
	// is no servos_off or fdir_off command in X-Plane (Commands.txt).
	xplaneActions[fs.AutopilotMaster.ID] = xplaneAction{id: fs.AutopilotMaster, set: pressCMND("sim/autopilot/servos_toggle")}
	xplaneActions[fs.AutopilotHeadingHold.ID] = xplaneAction{id: fs.AutopilotHeadingHold, set: pressCMND("sim/autopilot/heading")}
	xplaneActions[fs.AutopilotAltitudeHold.ID] = xplaneAction{id: fs.AutopilotAltitudeHold, set: pressCMND("sim/autopilot/altitude_hold")}
	xplaneActions[fs.AutopilotVerticalSpeedHold.ID] = xplaneAction{id: fs.AutopilotVerticalSpeedHold, set: pressCMND("sim/autopilot/vertical_speed")}
	xplaneActions[fs.AutopilotNavHold.ID] = xplaneAction{id: fs.AutopilotNavHold, set: pressCMND("sim/autopilot/NAV")}
	xplaneActions[fs.AutopilotFlightDir.ID] = xplaneAction{id: fs.AutopilotFlightDir, set: pressCMND("sim/autopilot/fdir_toggle")}
	xplaneActions[fs.AutopilotApproachHold.ID] = xplaneAction{id: fs.AutopilotApproachHold, set: pressCMND("sim/autopilot/approach")}
	xplaneActions[fs.AutopilotFLC.ID] = xplaneAction{id: fs.AutopilotFLC, set: pressCMND("sim/autopilot/level_change")}
	xplaneActions[fs.AutopilotVerticalSpeed.ID] = xplaneAction{id: fs.AutopilotVerticalSpeed, set: setDREF("sim/cockpit2/autopilot/vvi_dial_fpm"), inc: incCMND("sim/autopilot/vertical_speed_up", "sim/autopilot/vertical_speed_down")}
	xplaneActions[fs.AutopilotAltitude.ID] = xplaneAction{id: fs.AutopilotAltitude, set: setDREF("sim/cockpit2/autopilot/altitude_dial_ft"), inc: incCMND("sim/autopilot/altitude_up", "sim/autopilot/altitude_down")}
	xplaneActions[fs.AutopilotAirspeed.ID] = xplaneAction{id: fs.AutopilotAirspeed, set: setDREF("sim/cockpit2/autopilot/airspeed_dial_kts_mach"), inc: incCMND("sim/autopilot/airspeed_up", "sim/autopilot/airspeed_down")}

	// controls
	xplaneActions[fs.ControlFlaps.ID] = xplaneAction{id: fs.ControlFlaps, set: xplaneSetFlaps}
	xplaneActions[fs.ControlSpoilers.ID] = xplaneAction{id: fs.ControlSpoilers, set: setPercentDREF("sim/cockpit2/controls/speedbrake_ratio")}
	xplaneActions[fs.ControlElevatorTrim.ID] = xplaneAction{id: fs.ControlElevatorTrim, inc: incCMND("sim/flight_controls/pitch_trim_up", "sim/flight_controls/pitch_trim_down")}
	xplaneActions[fs.ControlPitotHeat.ID] = xplaneAction{id: fs.ControlPitotHeat, set: incCMND("sim/ice/pitot_heat0_on", "sim/ice/pitot_heat0_off")}
	xplaneActions[fs.ControlParkingBrake.ID] = xplaneAction{id: fs.ControlParkingBrake, set: setDREF("sim/cockpit2/controls/parking_brake_ratio")}
	xplaneActions[fs.ControlLandingGearDown.ID] = xplaneAction{id: fs.ControlLandingGearDown, set: incCMND("sim/flight_controls/landing_gear_down", "sim/flight_controls/landing_gear_up")}

	// fuel
	xplaneActions[fs.FuelPump.ID] = xplaneAction{id: fs.FuelPump, set: xplaneSet(0, "sim/fuel/fuel_pumps_on", "sim/fuel/fuel_pumps_off")}
	xplaneActions[fs.FuelShutoffValve.ID] = xplaneAction{id: fs.FuelShutoffValve, set: xplaneSetFirewallValve}
	xplaneActions[fs.FuelTankSelector.ID] = xplaneAction{id: fs.FuelTankSelector, set: xplaneSetFuelTanks}

	// engine
	xplaneActions[fs.EngineThrottle.ID] = xplaneAction{id: fs.EngineThrottle, set: xplaneSetThrotle}
	xplaneActions[fs.EngineMixture.ID] = xplaneAction{id: fs.EngineMixture, set: xplaneSetMixture}
	xplaneActions[fs.EnginePropellerPitch.ID] = xplaneAction{id: fs.EnginePropellerPitch, set: xplaneSetPropellerPitch}
	xplaneActions[fs.EngineReverseThrust.ID] = xplaneAction{id: fs.EngineReverseThrust, set: xplaneSetReverseTrust}
	xplaneActions[fs.EngineCarbHeat.ID] = xplaneAction{id: fs.EngineCarbHeat, set: incCMND("sim/engines/carb_heat_on", "sim/engines/carb_heat_off")}
	xplaneActions[fs.EngineMagnetoBoth.ID] = xplaneAction{id: fs.EngineMagnetoBoth, set: xplaneSetMagneto("sim/magnetos/magnetos_both_%d")}
	xplaneActions[fs.EngineMagnetoRight.ID] = xplaneAction{id: fs.EngineMagnetoRight, set: xplaneSetMagneto("sim/magnetos/magnetos_right_%d")}
	xplaneActions[fs.EngineMagnetoLeft.ID] = xplaneAction{id: fs.EngineMagnetoLeft, set: xplaneSetMagneto("sim/magnetos/magnetos_left_%d")}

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
	xplaneActions[fs.NavRadioStandbySet.ID] = xplaneAction{id: fs.NavRadioStandbySet, set: xplaneNavStandbySet}
	xplaneActions[fs.Transponder.ID] = xplaneAction{id: fs.Transponder, set: xplaneSetTransponder}
	xplaneActions[fs.TransponderIdent.ID] = xplaneAction{id: fs.TransponderIdent, set: xplaneSet(0, "sim/transponder/transponder_ident", "sim/transponder/transponder_ident")}
	xplaneActions[fs.TransponderState.ID] = xplaneAction{id: fs.TransponderState, setString: xplaneSetTransponderState}
	// digit 1 is the ones, as MSFS XPNDR_1_INC
	xplaneActions[fs.TransponderDigit1.ID] = xplaneAction{id: fs.TransponderDigit1, inc: incCMND("sim/transponder/transponder_ones_up", "sim/transponder/transponder_ones_down")}
	xplaneActions[fs.TransponderDigit2.ID] = xplaneAction{id: fs.TransponderDigit2, inc: incCMND("sim/transponder/transponder_tens_up", "sim/transponder/transponder_tens_down")}
	xplaneActions[fs.TransponderDigit3.ID] = xplaneAction{id: fs.TransponderDigit3, inc: incCMND("sim/transponder/transponder_hundreds_up", "sim/transponder/transponder_hundreds_down")}
	xplaneActions[fs.TransponderDigit4.ID] = xplaneAction{id: fs.TransponderDigit4, inc: incCMND("sim/transponder/transponder_thousands_up", "sim/transponder/transponder_thousands_down")}

}

// Supports returns what the X-Plane link can do with a variable.
func Supports(v fs.Variable) fs.Support {
	a := xplaneActions[v.ID]
	return fs.Support{Set: a.set != nil, Inc: a.inc != nil, SetString: a.setString != nil}
}

// numberedCMND sends the on or off command of device index, of which
// X-Plane has count; the commands are formats with its number. Index 0 is
// the first.
func numberedCMND(count uint32, on, off string) func(h *XPlane12, index uint32, value float32) error {
	return func(h *XPlane12, index uint32, value float32) error {
		if index > count {
			return fs.ErrUnsupported
		}
		cmd := off
		if value > 0 {
			cmd = on
		}
		return h.sendCMND(fmt.Sprintf(cmd, max(index, 1)))
	}
}

// xplaneSetMagneto turns a magneto switch to a position (value > 0) or to
// off (0), for engine index, or every engine for 0.
func xplaneSetMagneto(position string) func(h *XPlane12, index uint32, value float32) error {
	return func(h *XPlane12, index uint32, value float32) error {
		if index > xpEngines {
			return fs.ErrUnsupported
		}
		cmd := "sim/magnetos/magnetos_off_%d"
		if value > 0 {
			cmd = position
		}
		first, last := index, index
		if index == 0 {
			first, last = 1, xpEngines
		}
		for n := first; n <= last; n++ {
			if err := h.sendCMND(fmt.Sprintf(cmd, n)); err != nil {
				return err
			}
		}
		return nil
	}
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

// pressCMND sends one command whatever the value: a button press.
func pressCMND(cmd string) func(h *XPlane12, index uint32, value float32) error {
	return func(h *XPlane12, index uint32, value float32) error {
		return h.sendCMND(cmd)
	}
}

func setDREF(dref string) func(h *XPlane12, index uint32, value float32) error {
	return func(h *XPlane12, index uint32, value float32) error {
		return h.sendDREF(dref, value)
	}
}

// setPercentDREF writes a percentage (0 to 100) to a ratio dataref.
func setPercentDREF(dref string) func(h *XPlane12, index uint32, value float32) error {
	return func(h *XPlane12, index uint32, value float32) error {
		return h.sendDREF(dref, clampRatio(value/100))
	}
}

func clampRatio(r float32) float32 {
	return float32(math.Max(0, math.Min(1, float64(r))))
}

// engineDREF writes v to engine index's element of an array dataref (index
// 1 to 4), or to the dataref's _all form for index 0 (every engine).
func engineDREF(h *XPlane12, array string, index uint32, v float32) error {
	if index >= 1 && index <= 16 {
		return h.sendDREF(fmt.Sprintf("%s[%d]", array, index-1), v)
	}
	return h.sendDREF(array+"_all", v)
}

// xplaneSetFlaps sets the flap handle as MSFS does (fs2020SetFlaps): pos is
// a detent number when it is within the aircraft's detents, else a
// percentage. The handle ratio dataref takes the place of the detent
// commands, which only reach the first two detents, and of DATA set 13.
func xplaneSetFlaps(h *XPlane12, index uint32, pos float32) error {
	n := h.aircraft.NumberFlapPositions
	ratio := pos / 100
	if n > 0 && int(pos) <= n && pos == float32(int(pos)) {
		ratio = pos / float32(n)
	}
	return h.sendDREF("sim/cockpit2/controls/flap_handle_request_ratio", clampRatio(ratio))
}

// xplaneSetFirewallValve opens (value > 0) or closes both firewall fuel
// valves.
func xplaneSetFirewallValve(h *XPlane12, index uint32, value float32) error {
	if value > 0 {
		h.sendCMND("sim/fuel/fuel_firewall_valve_lft_open")
		return h.sendCMND("sim/fuel/fuel_firewall_valve_rgt_open")
	}
	h.sendCMND("sim/fuel/fuel_firewall_valve_lft_closed")
	return h.sendCMND("sim/fuel/fuel_firewall_valve_rgt_closed")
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

// xplaneSetThrotle sets a throttle handle (index 1 to 4, 0 all) in percent.
func xplaneSetThrotle(h *XPlane12, index uint32, percentage float32) error {
	return engineDREF(h, "sim/cockpit2/engine/actuators/throttle_ratio", index, clampRatio(percentage/100))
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
	return h.sendDREF("sim/cockpit2/radios/actuators/HSI_source_select_pilot", xplaneHSISelector(index, value))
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

// xplaneSetReverseTrust moves the throttle into reverse, as MSFS does with
// a negative throttle (fs2020SetReverseTrust): 0 to 100 percent of reverse.
// throttle_beta_rev_ratio runs -2 (full reverse) to -1 (reverse idle).
func xplaneSetReverseTrust(h *XPlane12, index uint32, percentage float32) error {
	return engineDREF(h, "sim/cockpit2/engine/actuators/throttle_beta_rev_ratio", index, -1-clampRatio(percentage/100))
}

// xplaneSetMixture sets a mixture handle (index 1 to 4, 0 all) in percent.
func xplaneSetMixture(h *XPlane12, index uint32, percentage float32) error {
	return engineDREF(h, "sim/cockpit2/engine/actuators/mixture_ratio", index, clampRatio(percentage/100))
}

// xplaneSetPropellerPitch sets a prop handle (index 1 to 4, 0 all) in
// percent of its travel. The ratio dataref works for every aircraft; the
// RPM values of DATA set 28 were the King Air's.
func xplaneSetPropellerPitch(h *XPlane12, index uint32, percentage float32) error {
	return engineDREF(h, "sim/cockpit2/engine/actuators/prop_ratio", index, clampRatio(percentage/100))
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

// xplaneCom1Com2Toggle moves the pilot's transmitter to the other COM radio,
// and the G1000's tuning box with it.
func xplaneCom1Com2Toggle(h *XPlane12, index uint32, value float32) error {
	com := 2
	if h.ActiveRadio.Name != "COM1" {
		com = 1
	}
	if err := h.SetTransmitter(com); err != nil {
		return err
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

// AircraftSystems implements fs.SystemsReporter: the radios X-Plane's
// datarefs and commands reach (COM1 and COM2, NAV1 and NAV2) and its one
// transponder.
func (h *XPlane12) AircraftSystems() fs.AircraftSystems {
	return fs.AircraftSystems{COM: 2, NAV: 2, XPDR: 1}
}

// xplaneNavStandbySet writes a NAV standby frequency (value in kHz). The
// dataref holds the frequency in units of 10 kHz (11030 is 110.30 MHz), as
// it is read. Not yet checked against a running simulator.
func xplaneNavStandbySet(h *XPlane12, index uint32, value float32) error {
	ref := "sim/cockpit2/radios/actuators/nav1_standby_frequency_hz"
	if index == 2 || index == 0 && h.radioNavSelected.Name == "NAV2" {
		ref = "sim/cockpit2/radios/actuators/nav2_standby_frequency_hz"
	}
	return h.sendDREF(ref, float32(int(value+0.5)/10))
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
		return h.sendCMND("sim/transponder/transponder_test")
	}
	return h.sendCMND("sim/transponder/transponder_off")
}

func xplaneSetTransponder(h *XPlane12, index uint32, value float32) error {
	return h.sendDREF("sim/cockpit2/radios/actuators/transponder_code", value)
}
