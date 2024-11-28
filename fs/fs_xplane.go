package fs

import (
	"fmt"
	"log/slog"
	"net"
)

var ErrNotRunning = fmt.Errorf("not running")

// XPlane12 implements the FlightSimulatorInterface for Xplane 12.
// All available commands are listed in the <installation_dir>\Resources\plugins\Commands.txt
type XPlane12 struct {
	hostAddr         net.UDPAddr
	conn             *net.UDPConn //
	conn49707        net.Conn     //
	aircraft         AircraftDefinition
	coreInstruments  CoreInstruments
	flight           Flight
	notification     *Notification
	ActiveRadio      xplaneRadio
	com1Radio        xplaneRadio
	com2Radio        xplaneRadio
	radioNavSelected xplaneRadio // G1000 digital selection of nav1 or nav2
	radioNav1        xplaneRadio
	radioNav2        xplaneRadio
	aircraftRadio    Radio
	shutdown         bool
}

type xplaneRadio struct {
	Name     string
	wholeInc string
	wholeDec string
	fracInc  string
	fracDec  string
	swap     string
}

var _ FlightSimulatorInterface = &XPlane12{}

func NewXplane12Handler() (h *XPlane12, err error) {
	if !xplaneIsRunning() {
		return nil, fmt.Errorf("xplane %w", ErrNotRunning)
	}
	return NewXplane12Client()
}

func NewXplane12Client() (h *XPlane12, err error) {
	h = &XPlane12{}
	if h.hostAddr.IP, err = lookupHostIPAddress(); err != nil {
		return nil, err
	}
	h.hostAddr.Port = localUDPPort

	h.conn, err = net.ListenUDP("udp", &h.hostAddr)
	if err != nil {
		return nil, err
	}

	multicastAddr := "239.255.1.1:49707"

	h.conn49707, err = net.Dial("udp", multicastAddr)
	if err != nil {
		return nil, err
	}

	h.notification = NewNotification()
	h.com1Radio = xplaneRadio{
		Name:     "COM1",
		wholeInc: "sim/radios/stby_com1_coarse_up",
		wholeDec: "sim/radios/stby_com1_coarse_down",
		fracInc:  "sim/radios/stby_com1_fine_up",
		fracDec:  "sim/radios/stby_com1_fine_down",
		swap:     "sim/radios/com1_standy_flip",
	}
	h.com2Radio = xplaneRadio{
		Name:     "COM2",
		wholeInc: "sim/radios/stby_com2_coarse_up",
		wholeDec: "sim/radios/stby_com2_coarse_down",
		fracInc:  "sim/radios/stby_com2_fine_up",
		fracDec:  "sim/radios/stby_com2_fine_down",
		swap:     "sim/radios/com2_standy_flip",
	}
	h.ActiveRadio = h.com1Radio

	h.radioNav1 = xplaneRadio{
		Name:     "NAV1",
		wholeInc: "sim/radios/stby_nav1_coarse_up",
		wholeDec: "sim/radios/stby_nav1_coarse_down",
		fracInc:  "sim/radios/stby_nav1_fine_up",
		fracDec:  "sim/radios/stby_nav1_fine_down",
		swap:     "sim/radios/nav1_standy_flip",
	}

	h.radioNav2 = xplaneRadio{
		Name:     "NAV2",
		wholeInc: "sim/radios/stby_nav2_coarse_up",
		wholeDec: "sim/radios/stby_nav2_coarse_down",
		fracInc:  "sim/radios/stby_nav2_fine_up",
		fracDec:  "sim/radios/stby_nav2_fine_down",
		swap:     "sim/radios/nav2_standy_flip",
	}
	h.radioNavSelected = h.radioNav1

	h.aircraftRadio = Radio{Transponder: "1200", TransponderState: 0, NavName: "NAV1", ComName: "COM1"}

	return h, nil
}

func (h *XPlane12) Close() error {
	if !h.shutdown {
		h.shutdown = true
		h.conn.Close()
		h.conn49707.Close()
	}
	return nil
}

func (h *XPlane12) Name() string {
	return "xplane"
}

func (h *XPlane12) GetCoreInstruments() CoreInstruments {
	return h.coreInstruments
}

func (h *XPlane12) GetFlight() Flight {
	return Flight{}
}

func (h *XPlane12) GetLandingGear() LandingGear {
	return LandingGear{}
}

func (h *XPlane12) GetEngines() []Engine {
	return []Engine{}
}

func (h *XPlane12) GetAutopilot() Autopilot {
	return Autopilot{}
}

func (h *XPlane12) GetWeather() Weather {
	return Weather{}
}

func (h *XPlane12) GetRadio() Radio {
	return h.aircraftRadio
}

func (h *XPlane12) RegisterNotification(id string, notification string, f func() error) error {
	return h.notification.register(id, notification, f)
}

func (h *XPlane12) IsFlying() bool {
	return false
}

func (h *XPlane12) FSSet(variable Variable, index uint32, value float32) error {
	return xplaneActions[variable.ID].set(h, index, value)
}

func (h *XPlane12) FSInc(variable Variable, index uint32, value float32) error {
	return xplaneActions[variable.ID].inc(h, index, value)
}

type xplaneAction struct {
	id  Variable
	set func(h *XPlane12, index uint32, value float32) error
	inc func(h *XPlane12, index uint32, value float32) error
}

var xplaneActions [256]xplaneAction // 256 entry is enough for now

func xplaneNoAction(h *XPlane12, index uint32, value float32) error {
	slog.Error("invalid xplane action", "index", index, "value", value)
	return nil
}

func init() {
	// instruments
	xplaneActions[InstrumentHeadingBug.ID] = xplaneAction{id: InstrumentHeadingBug, set: xplaneSetHeadingBug, inc: incCMND("sim/autopilot/heading_up", "sim/autopilot/heading_down")}

	// electrical
	xplaneActions[ElectricalMasterBattery.ID] = xplaneAction{id: ElectricalMasterBattery, set: incCMND("sim/electrical/battery_1_on", "sim/electrical/battery_1_off")} // copilot
	xplaneActions[ElectricalAlternator.ID] = xplaneAction{id: ElectricalAlternator, set: incCMND("sim/electrical/generator_1_on", "sim/electrical/generator_1_off")}   // copilot

	// lights
	xplaneActions[LightsStrobeLights.ID] = xplaneAction{id: LightsStrobeLights, set: incCMND("sim/lights/strobe_lights_on", "sim/lights/strobe_lights_off")}
	xplaneActions[LightsLandingLights.ID] = xplaneAction{id: LightsLandingLights, set: incCMND("sim/lights/landing_lights_on", "sim/lights/landing_lights_off")}
	xplaneActions[LightsTaxiLights.ID] = xplaneAction{id: LightsTaxiLights, set: incCMND("sim/lights/taxi_lights_on", "sim/lights/taxi_lights_off")}
	xplaneActions[LightsBeaconLights.ID] = xplaneAction{id: LightsBeaconLights, set: incCMND("sim/lights/beacon_lights_on", "sim/lights/beacon_lights_off")}
	xplaneActions[LightsNavLights.ID] = xplaneAction{id: LightsNavLights, set: incCMND("sim/lights/nav_lights_on", "sim/lights/nav_lights_off")}

	// autopilot
	xplaneActions[AutopilotMaster.ID] = xplaneAction{id: AutopilotMaster, set: incCMND("sim/autopilot/servos_on", "sim/autopilot/servos_off")}
	xplaneActions[AutopilotHeadingHold.ID] = xplaneAction{id: AutopilotHeadingHold, set: incCMND("sim/autopilot/heading", "sim/autopilot/heading_hold")}
	xplaneActions[AutopilotAltitudeHold.ID] = xplaneAction{id: AutopilotAltitudeHold, set: incCMND("sim/autopilot/altitude_hold", "sim/autopilot/altitude_hold")}
	xplaneActions[AutopilotVerticalSpeedHold.ID] = xplaneAction{id: AutopilotVerticalSpeedHold, set: incCMND("sim/autopilot/vertical_speed", "sim/autopilot/vertical_speed")}
	xplaneActions[AutopilotNavHold.ID] = xplaneAction{id: AutopilotNavHold, set: incCMND("sim/autopilot/nav", "sim/autopilot/nav")}
	xplaneActions[AutopilotFlightDir.ID] = xplaneAction{id: AutopilotFlightDir, set: incCMND("sim/autopilot/fdir_on", "sim/autopilot/fdir_off")}
	xplaneActions[AutopilotApproachHold.ID] = xplaneAction{id: AutopilotApproachHold, set: incCMND("sim/autopilot/approach", "sim/autopilot/approach")}
	xplaneActions[AutopilotVerticalSpeed.ID] = xplaneAction{id: AutopilotVerticalSpeed, inc: incCMND("sim/autopilot/vertical_speed_up", "sim/autopilot/vertical_speed_down")}
	xplaneActions[AutopilotAltitude.ID] = xplaneAction{id: AutopilotAltitude, inc: incCMND("sim/autopilot/altitude_up", "sim/autopilot/altitude_down")}

	// controls
	xplaneActions[ControlFlaps.ID] = xplaneAction{id: ControlFlaps, set: xplaneSetFlaps}
	xplaneActions[ControlElevatorTrim.ID] = xplaneAction{id: ControlElevatorTrim, inc: incCMND("sim/flight_controls/pitch_trim_up", "sim/flight_controls/pitch_trim_down")}
	xplaneActions[ControlPitotHeat.ID] = xplaneAction{id: ControlPitotHeat, set: incCMND("sim/ice/pitot_heat0_on", "sim/ice/pitot_heat0_off")}
	xplaneActions[ControlParkingBrake.ID] = xplaneAction{id: ControlParkingBrake, set: setDREF("sim/flightmodel/controls/parkbrake")}
	xplaneActions[ControlLandingGearDown.ID] = xplaneAction{id: ControlLandingGearDown, set: incCMND("sim/flight_controls/landing_gear_down", "sim/flight_controls/landing_gear_up")}

	// fuel
	xplaneActions[FuelPump.ID] = xplaneAction{id: FuelPump, set: xplaneSet(0, "sim/fuel/fuel_pumps_on", "sim/fuel/fuel_pumps_off")}
	xplaneActions[FuelTankSelector.ID] = xplaneAction{id: FuelTankSelector, set: xplaneSetFuelTanks}

	// engine
	xplaneActions[EngineThrottle.ID] = xplaneAction{id: EngineThrottle, set: xplaneSetThrotle}
	xplaneActions[EngineMixture.ID] = xplaneAction{id: EngineMixture, set: xplaneSetMixture}
	xplaneActions[EnginePropellerPitch.ID] = xplaneAction{id: EnginePropellerPitch, set: xplaneSetPropellerPitch}
	xplaneActions[EngineReverseThrust.ID] = xplaneAction{id: EngineReverseThrust, set: xplaneSetReverseTrust}
	xplaneActions[EngineCarbHeat.ID] = xplaneAction{id: EngineCarbHeat, set: incCMND("sim/engines/carb_heat_on", "sim/engines/carb_heat_off")}

	//radio
	xplaneActions[ComRadioActiveToggle.ID] = xplaneAction{id: ComRadioActiveToggle, set: xplaneCom1Com2Toggle}
	xplaneActions[ComRadioStandbySwap.ID] = xplaneAction{id: ComRadioStandbySwap, set: xplaneComRadioSwap}
	xplaneActions[ComRadioFreqWhole.ID] = xplaneAction{id: ComRadioFreqWhole, inc: xplaneComRadioWholeInc}
	xplaneActions[ComRadioFreqFract.ID] = xplaneAction{id: ComRadioFreqFract, inc: xplaneComRadioFractInc}
	xplaneActions[NavRadioActiveToggle.ID] = xplaneAction{id: NavRadioActiveToggle, set: xplaneNav1Nav2Toggle}
	xplaneActions[NavRadioStandbySwap.ID] = xplaneAction{id: NavRadioStandbySwap, set: xplaneNavRadioSwap}
	xplaneActions[NavRadioFreqWhole.ID] = xplaneAction{id: NavRadioFreqWhole, inc: xplaneNavRadioWholeInc}
	xplaneActions[NavRadioFreqFract.ID] = xplaneAction{id: NavRadioFreqFract, inc: xplaneNavRadioFractInc}
	xplaneActions[Transponder.ID] = xplaneAction{id: Transponder, set: xplaneSetTransponder}
	xplaneActions[TransponderIdent.ID] = xplaneAction{id: TransponderIdent, set: xplaneSet(0, "sim/transponder/transponder_ident", "sim/transponder/transponder_ident")}
	xplaneActions[TransponderState.ID] = xplaneAction{id: TransponderState, set: xplaneSetTransponderState}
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
	return h.sendDREF("sim/cockpit/autopilot/heading_mag", float32(h.coreInstruments.HeadingIndicator))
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
		h.ActiveRadio = h.com2Radio
		return h.sendCMND("sim/GPS/g1000n1_com12")
	}
	h.ActiveRadio = h.com1Radio
	return h.sendCMND("sim/GPS/g1000n1_com12")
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
	r := xplaneSelectNavRadio(h, index)
	if r.Name == "NAV1" {
		h.radioNavSelected = h.radioNav2
		return h.sendCMND("sim/GPS/g1000n1_nav12")
	}
	h.radioNavSelected = h.radioNav1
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

func xplaneSetTransponderState(h *XPlane12, index uint32, value float32) error {
	// TODO: this should work on string values : ON, OFF, STBY, ALT, TEST
	switch value {
	case 4:
		return h.sendCMND("sim/transponder/transponder_alt")
	case 3:
		return h.sendCMND("sim/transponder/transponder_on")
	case 2:
		return h.sendCMND("sim/transponder/transponder_standby")
	case 1:
		return h.sendCMND("sim/transponder/transponder_ground")
	}
	return h.sendCMND("sim/transponder/transponder_off")
}

func xplaneSetTransponder(h *XPlane12, index uint32, value float32) error {
	return h.sendDREF("sim/cockpit/radios/transponder_code", value)
}
