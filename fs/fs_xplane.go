package fs

import (
	"bytes"
	"fmt"
	"log/slog"
	"math"
	"net"
	"sync/atomic"
	"time"

	"github.com/irai/fshub/simconnect"
)

const (
	HeadingBugID = iota
	AltitudeID
	ParkingBrakeID
	PitotHeatID
	StrobeLightsID
	NavLightsID
	TaxiLightsID
	LandingLightsID
	BeaconLightsID
	AutopiloMasterID
	AutopilotHeadingHoldID
	AutopilotAltitudeHoldID
	AutopilotVerticalSpeedHoldID
	AutopilotNavHoldID
	AutopilotFlightDirHoldID
	AutopilotApproachHoldID
	AutopilotVerticalSpeedID
	LandingGearDownID
	CarbyHeatID
	FuelPumpID
	// flighcontrol
	ThrottleID
	MixtureID
	PropellerPitchID
	ReverseThrustID
	ElevatorTrimID
	FlapsID
	SpoilersID
	// engine
	MagnetoRightID
	MagnetoLeftID
	MagnetoBothID
	// electrical
	MasterBatteryID
	AlternatorID
	AvionicsID
	// radio
	Com1Com2ToggleID
	ComRadioSwapID
	ComRadioWholeID
	ComRadioFractID
	ComRadioActiveToggleID
	AtcID
	// Fueld
	FuelTankID
	FuelShutoffValveID
)

// XPlane12 implements the FlightSimulatorInterface for Xplane 12.
// All available commands are listed in the <installation_dir>\Resources\plugins\Commands.txt
type XPlane12 struct {
	hostAddr        net.UDPAddr
	conn            *net.UDPConn //
	conn49707       net.Conn     //
	aircraft        AircraftDefinition
	coreInstruments CoreInstruments
	flight          Flight
	notification    *Notification
	ActiveRadio     string
	com1Radio       Radio
	com2Radio       Radio
}

var ErrInvalidPacket = fmt.Errorf("invalid packet")
var ErrInvalidPacketLen = fmt.Errorf("invalid packet len")
var ErrInvalidVariable = fmt.Errorf("invalid variable id")
var ErrNotRunning = fmt.Errorf("not running")

var _ FlightSimulatorInterface = &XPlane12{}

const localUDPPort = 49002
const xplaneUDPPort = 49000

var udp49000BroadcastAddr = net.UDPAddr{IP: net.IPv4(255, 255, 255, 255), Port: xplaneUDPPort}
var udp49002BroadcastAddr = net.UDPAddr{IP: net.IPv4(255, 255, 255, 255), Port: 49002}

var (
	varNumEngines       = dataRef{id: newDataRefID(), freq: 1, name: "sim/aircraft/engine/acf_num_engines"}
	varAircraftTitle    = dataRef{id: newDataRefID(), freq: 1, name: "sim/aircraft/view/acf_ui_name"}          // 250 bytes
	varAircraftFlapsPos = dataRef{id: newDataRefID(), freq: 1, name: "sim/aircraft/controls/acf_flap_detents"} // 250 bytes
)

var aircraftDataRefs = []dataRef{
	varNumEngines,
	varAircraftTitle,
	varAircraftFlapsPos,
}

func xplaneIsRunning() bool {
	var err error

	h := &XPlane12{}
	h.conn, err = net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(0, 0, 0, 0), Port: localUDPPort})
	if err != nil {
		return false
	}
	defer h.conn.Close()

	id := int32(1)
	h.sendRREF(20, id, "sim/network/dataout/network_data_rate")

	defer func() {
		h.sendRREF(0, id, "sim/network/dataout/network_data_rate") // force stop sending
		h.sendRREF(0, id, "sim/network/dataout/network_data_rate") // force stop sending
		h.conn.Close()
	}()

	buffer := make([]byte, 1024)
	for i := 0; i < 5; i++ {
		h.conn.SetReadDeadline(time.Now().Add(time.Millisecond * 100))
		n, _, err := h.conn.ReadFrom(buffer)
		if err != nil {
			if netErr, ok := err.(net.Error); ok && netErr.Timeout() {
				continue
			}
			slog.Error("error reading from xplane", "err", err)
			return false
		}
		if n > 0 {
			switch {
			case bytes.Equal(buffer[:4], xplaneRREF[:4]):
				h.processRREF(buffer[:n])
				return true
			}
		}
	}
	return false
}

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
	h.com1Radio.Name = "COM1"
	h.com2Radio.Name = "COM2"

	return h, nil
}

func (h *XPlane12) Close() error {
	h.conn.Close()
	h.conn49707.Close()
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

func (h *XPlane12) GetEngine(number int) Engine {
	return Engine{}
}

func (h *XPlane12) GetAutopilot() Autopilot {
	return Autopilot{}
}
func (h *XPlane12) GetRadio() Radio {
	if h.ActiveRadio == "COM1" {
		return h.com1Radio
	}
	return h.com2Radio
}

func (h *XPlane12) RegisterNotification(id string, notification string, f func() error) error {
	return h.notification.register(id, notification, f)
}

func (h *XPlane12) IsFlying() bool {
	return false
}

var nextDataRef int32

func newDataRefID() int32 {
	return atomic.AddInt32(&nextDataRef, 1)
}

func (h *XPlane12) ListenAndServe() error {

	// request data packets
	if err := h.sendISE4(h.hostAddr); err != nil {
		return err
	}
	if err := h.sendDSEL([]int{3, 17, 20}); err != nil {
		return err
	}

	// request data refs
	go func() {
		time.Sleep(time.Millisecond * 100) // wait for reader to start
		for _, dataref := range aircraftDataRefs {
			if err := h.sendRREF(dataref.freq, dataref.id, dataref.name); err != nil {
				slog.Error("error sending RREF", "dataref", dataref, "err", err)
			}
		}
	}()

	for {
		buffer := make([]byte, 1024)
		n, addr, err := h.conn.ReadFrom(buffer)
		if err != nil {
			return err
		}
		if n < 5 {
			slog.Info("received invalid packet", "from", addr, "packet", buffer)
			continue
		}
		switch {
		case bytes.Equal(buffer[:4], xplaneDATA[:4]):
			h.processDATA(buffer[:n])
		case bytes.Equal(buffer[:4], xplaneRREF[:4]):
			h.processRREF(buffer[:n])
		default:
			slog.Info("received unknown packet", "from", addr, "len", n, "packet", buffer[:n])
		}
	}
}

func (h *XPlane12) processDATA(b []byte) {
	previous := h.coreInstruments
	b = b[5:] // remove DATA0x00
	n := len(b) / cmdDataPacketLen
	for i := 0; i < n; i++ {
		packet := cmdDataPacket(b[i*cmdDataPacketLen:])
		if len(packet) < cmdDataPacketLen {
			slog.Info("received invalid cmdData packet", "packet", b, "len", len(packet))
			break
		}
		// slog.Info("received cmdData packet", "len", n, "type", packet.Type(), "packet", b)
		switch packet.Type() {
		case 3:
			h.coreInstruments.IAS = float64(packet.Float32_1())
		case 17:
			h.coreInstruments.PitchDegrees = float64(packet.Float32_1())
			h.coreInstruments.RollDegrees = float64(packet.Float32_2())
			h.coreInstruments.HeadingIndicatorTrue = float64(packet.Float32_3()) // heading true
			h.coreInstruments.HeadingIndicator = float64(packet.Float32_5())     // heading magnetic
			h.coreInstruments.MagneticVariation = float64(packet.Float32_6())    // magnetic variation
			// h.coreInstruments.MagneticCompass = float64(packet.Float32_6()) // magnetic compass
		case 20:
			h.coreInstruments.Latitude = float64(packet.Float32_1())
			h.coreInstruments.Longitude = float64(packet.Float32_2())
			h.coreInstruments.IndicatedAltitute = float64(packet.Float32_3())
			h.flight.OriginLatitude = float64(packet.Float32_7())
			h.flight.OriginLongitude = float64(packet.Float32_8())
			// h.coreInstruments.IndicatedAltitute = float64(packet.Float32_6()) //p-alt,ftMSL
		default:
			slog.Info("received unknown data packet", "len", len(packet), "type", packet.Type(), "packet", packet.String())
		}
	}
	if previous != h.coreInstruments {
		// slog.Info("core instruments changed", "previous", previous, "current", h.coreInstruments)
		h.notification.notify("CORE_INSTRUMENTS")
	}
}

func (h *XPlane12) processRREF(b []byte) {
	b = b[5:]
	n := len(b) / 8
	for i := 0; i < n; i++ {
		id := int32(simconnect.ToUint32(b[i*8:]))
		value := math.Float32frombits(simconnect.ToUint32(b[i*8+4:]))

		switch id {
		case varNumEngines.id:
			// slog.Info("received number of engines ", "id", id, "value", value, "b", b)
			h.aircraft.NumberofEngines = int(value)

		case varAircraftFlapsPos.id:
			// slog.Info("received number of flaps pos", "id", id, "value", value, "b", b)
			h.aircraft.NumberFlapPositions = int(value)
		case varAircraftTitle.id:
			h.aircraft.Title = simconnect.ToString(b[i*8 : i*8+250])
			// slog.Info("received aircraft title", "id", id, "title", h.aircraft.Title, "b", b)
		default:
			slog.Error("received unknown RREF packet", "id", id, "value", value)
		}
	}
}

func (h *XPlane12) FSCom1Com2Toggle() error {
	if h.ActiveRadio == "COM1" {
		h.ActiveRadio = "COM2"
		return h.sendCMND("sim/GPS/g1000n1_com12")
	}
	h.ActiveRadio = "COM1"
	return h.sendCMND("sim/GPS/g1000n1_com12")
}

func (h *XPlane12) FSComRadioSwap() error {
	if h.ActiveRadio == "COM1" {
		return h.sendCMND("sim/radios/com1_standy_flip")
	}
	return h.sendCMND("sim/radios/com2_standy_flip")
}

func (h *XPlane12) FSComRadioWholeDec() error {
	if h.ActiveRadio == "COM1" {
		return h.sendCMND("sim/radios/stby_com1_coarse_down")
	}
	return h.sendCMND("sim/radios/stby_com2_coarse_down")
}

func (h *XPlane12) FSComRadioWholeInc() error {
	if h.ActiveRadio == "COM1" {
		return h.sendCMND("sim/radios/stby_com1_coarse_up")
	}
	return h.sendCMND("sim/radios/stby_com2_coarse_up")
}

func (h *XPlane12) FSComRadioFractDec() error {
	if h.ActiveRadio == "COM1" {
		return h.sendCMND("sim/radios/stby_com1_fine_down")
	}
	return h.sendCMND("sim/radios/stby_com2_fine_down")
}

func (h *XPlane12) FSComRadioFractInc() error {
	if h.ActiveRadio == "COM1" {
		return h.sendCMND("sim/radios/stby_com1_fine_up")
	}
	return h.sendCMND("sim/radios/stby_com2_fine_up")
}

type xplaneActionN struct {
	id int
	f  func(h *XPlane12, index uint32, value float32) error
}

func xplaneSetN(index uint32, on, off string) func(h *XPlane12, index uint32, value float32) error {
	return func(h *XPlane12, index uint32, value float32) error {
		if value > 0 {
			return h.sendCMND(on)
		}
		return h.sendCMND(off)
	}
}

var actionsSetN = []xplaneActionN{
	{id: ThrottleID, f: xplaneSetThrotle},
	{id: ReverseThrustID, f: xplaneSetReverseTrust},
	{id: MixtureID, f: xplaneSetMixture},
	{id: PropellerPitchID, f: xplaneSetPropellerPitch},
	{id: FuelPumpID, f: xplaneSetN(0, "sim/fuel/fuel_pumps_on", "sim/fuel/fuel_pumps_off")},
}

// func (h *XPlane12) FSSetN(variable int, index uint32, value float32) error {
// 	for i := 0; i < len(actionsSetN); i++ {
// 		if variable == actionsSetN[i].id {
// 			return actionsSetN[i].f(h, index, value)
// 		}
// 	}
// 	return fmt.Errorf("%w %d", ErrInvalidVariable, variable)
// }

type xplaneAction struct {
	id int
	f  func(h *XPlane12, value float32) error
}

var actionsSet = []xplaneAction{
	{id: MasterBatteryID, f: incCMND("sim/electrical/battery_1_on", "sim/electrical/battery_1_off")},  // copilot
	{id: AlternatorID, f: incCMND("sim/electrical/generator_1_on", "sim/electrical/generator_1_off")}, // copilot
	{id: FuelTankID, f: xplaneSetFuelTanks},
	{id: PitotHeatID, f: incCMND("sim/ice/pitot_heat0_on", "sim/ice/pitot_heat0_off")},
	{id: ParkingBrakeID, f: setDREF("sim/flightmodel/controls/parkbrake")},
	{id: FlapsID, f: xplaneSetFlaps},
	{id: LandingGearDownID, f: incCMND("sim/flight_controls/landing_gear_down", "sim/flight_controls/landing_gear_up")},
	{id: CarbyHeatID, f: incCMND("sim/engines/carb_heat_on", "sim/engines/carb_heat_off")},
	{id: AutopiloMasterID, f: incCMND("sim/autopilot/servos_on", "sim/autopilot/servos_off")},
	{id: AutopilotHeadingHoldID, f: incCMND("sim/autopilot/heading", "sim/autopilot/heading_hold")},
	{id: AutopilotAltitudeHoldID, f: incCMND("sim/autopilot/altitude_hold", "sim/autopilot/altitude_hold")},
	{id: AutopilotVerticalSpeedHoldID, f: incCMND("sim/autopilot/vertical_speed", "sim/autopilot/vertical_speed")},
	{id: AutopilotNavHoldID, f: incCMND("sim/autopilot/nav", "sim/autopilot/nav")},
	{id: AutopilotFlightDirHoldID, f: incCMND("sim/autopilot/fdir_on", "sim/autopilot/fdir_off")},
	{id: AutopilotApproachHoldID, f: incCMND("sim/autopilot/approach", "sim/autopilot/approach")},
	{id: HeadingBugID, f: xplaneSetHeadingBug},

	{id: LandingLightsID, f: incCMND("sim/lights/landing_lights_on", "sim/lights/landing_lights_off")},
	{id: StrobeLightsID, f: incCMND("sim/lights/strobe_lights_on", "sim/lights/strobe_lights_off")},
	{id: TaxiLightsID, f: incCMND("sim/lights/taxi_lights_on", "sim/lights/taxi_lights_off")},
	{id: BeaconLightsID, f: incCMND("sim/lights/beacon_lights_on", "sim/lights/beacon_lights_off")},
	{id: NavLightsID, f: incCMND("sim/lights/nav_lights_on", "sim/lights/nav_lights_off")},
}

func (h *XPlane12) FSSet(variable Variable, index uint32, value float32) error {
	for i := 0; i < len(actionsSet); i++ {
		if variable.ID == actionsSet[i].id {
			return actionsSet[i].f(h, value)
		}
	}
	return fmt.Errorf("%w %s", ErrInvalidVariable, variable.Name)
}

func incCMND(inc, dec string) func(h *XPlane12, value float32) error {
	return func(h *XPlane12, value float32) error {
		if value > 0 {
			return h.sendCMND(inc)
		}
		return h.sendCMND(dec)
	}
}

func setDREF(dref string) func(h *XPlane12, value float32) error {
	return func(h *XPlane12, value float32) error {
		dref := dref
		slog.Info("setDREF", "dref", dref, "value", value)
		return h.sendDREF(dref, value)
	}
}

var actionsInc = []xplaneAction{
	{id: HeadingBugID, f: incCMND("sim/autopilot/heading_up", "sim/autopilot/heading_down")},
	{id: AltitudeID, f: incCMND("sim/autopilot/altitude_up", "sim/autopilot/altitude_down")},
	{id: AutopilotVerticalSpeedID, f: incCMND("sim/autopilot/vertical_speed_up", "sim/autopilot/vertical_speed_down")},
	{id: ElevatorTrimID, f: incCMND("sim/flight_controls/pitch_trim_up", "sim/flight_controls/pitch_trim_down")},
}

func (h *XPlane12) FSInc(variable Variable, index uint32, value float32) error {
	for i := 0; i < len(actionsInc); i++ {
		if variable.ID == actionsInc[i].id {
			return actionsInc[i].f(h, value)
		}
	}
	return fmt.Errorf("%w %s", ErrInvalidVariable, variable.Name)
}

func xplaneSetFlaps(h *XPlane12, pos float32) error {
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

func xplaneSetFuelTanks(h *XPlane12, value float32) error {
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

func xplaneSetHeadingBug(h *XPlane12, value float32) error {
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
