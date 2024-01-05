package fs

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"log/slog"
	"math"
	"net"
	"os"
	"sync/atomic"
)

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
	ActiveRadio      string
	com1Radio        Radio
	com2Radio        Radio
	aircraftDataRefs []dataRef
}
type dataRef struct {
	id   int32
	freq int32
	name string
}

var ErrInvalidPacket = fmt.Errorf("invalid packet")
var ErrInvalidPacketLen = fmt.Errorf("invalid packet len")

var _ FlightSimulatorInterface = &XPlane12{}

const localUDPPort = 49002

func lookupHostIPAddress() (net.IP, error) {
	host, err := os.Hostname()
	if err != nil {
		return nil, err
	}

	addresses, err := net.LookupIP(host)
	if err != nil {
		return nil, err
	}

	for _, addr := range addresses {
		if addr.To4() != nil {
			return addr, nil
		}
	}
	return nil, fmt.Errorf("no IP addresses found for host %s", host)
}

func (h *XPlane12) sendCMND(command string) error {
	b := append(xplaneCMND, command...)
	b = append(b, 0x00)
	if _, err := h.conn.WriteTo(b, &udp49000BroadcastAddr); err != nil {
		return err
	}
	return nil
}

func (h *XPlane12) sendRREF(freq int32, id int32, dataref string) error {
	b := make([]byte, 5+4+4+400)
	copy(b[:5], xplaneRREF)
	binary.LittleEndian.PutUint32(b[5:9], uint32(freq))
	binary.LittleEndian.PutUint32(b[9:13], uint32(id))
	copy(b[13:], dataref)
	if _, err := h.conn.WriteTo(b, &udp49000BroadcastAddr); err != nil {
		return err
	}
	return nil
}

var udp49000BroadcastAddr = net.UDPAddr{IP: net.IPv4(255, 255, 255, 255), Port: 49000}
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

func NewXplane12Handler() (h *XPlane12, err error) {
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
	packet := createISE4Packet(h.hostAddr)
	if _, err := h.conn.WriteTo(packet[:], &udp49000BroadcastAddr); err != nil {
		return err
	}
	packet = createDSELPacket([]int{3, 17, 20})
	if _, err := h.conn.WriteTo(packet[:], &udp49000BroadcastAddr); err != nil {
		return err
	}

	// request data packets
	// TODO: this is not very efficient, should change to datarefs
	for _, dataref := range aircraftDataRefs {
		if err := h.sendRREF(dataref.freq, dataref.id, dataref.name); err != nil {
			return err
		}
	}

	h.aircraft.NumberFlapPositions = 3 // hack while we don't capture this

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
			h.coreInstruments.HeadingIndicator = float64(packet.Float32_3()) // heading true
			// h.coreInstruments.HeadingIndicator = float64(packet.Float32_4()) // heading magnetic
			// h.coreInstruments.MagneticVariation = float64(packet.Float32_5()) // magnetic variation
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
		id := int32(binary.LittleEndian.Uint32(b[i*8:]))
		value := math.Float32frombits(binary.LittleEndian.Uint32(b[i*8+4:]))

		switch id {
		case varNumEngines.id:
			// slog.Info("received number of engines ", "id", id, "value", value, "b", b)
			h.aircraft.NumberofEngines = int(value)

		case varAircraftFlapsPos.id:
			// slog.Info("received number of flaps pos", "id", id, "value", value, "b", b)
			h.aircraft.NumberFlapPositions = int(value)
		case varAircraftTitle.id:
			h.aircraft.Title = cstringToString(b[i*8 : i*8+250])
			// slog.Info("received aircraft title", "id", id, "title", h.aircraft.Title, "b", b)
		default:
			slog.Error("received unknown RREF packet", "id", id, "value", value)
		}
	}
}

func (h *XPlane12) FSCom1Com2Toggle() error {
	if h.ActiveRadio == "COM1" {
		h.ActiveRadio = "COM2"
		return nil
	}
	h.ActiveRadio = "COM1"
	return nil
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

func (h *XPlane12) FSMasterOn() error {
	return nil
}

func (h *XPlane12) FSMasterOff() error {
	return nil
}

func (h *XPlane12) FSAlternatorOn() error {
	return nil
}

func (h *XPlane12) FSAlternatorOff() error {
	return nil
}

func (h *XPlane12) FSSetHeadingBug(value float32) error {
	return nil
}

func (h *XPlane12) FSIncHeadingBug(value float32) error {
	if value > 0 {
		return h.sendCMND("sim/autopilot/heading_up")
	}
	return h.sendCMND("sim/autopilot/heading_down")
}

func (h *XPlane12) FSIncAltitude(value float32) error {
	if value > 0 {
		return h.sendCMND("sim/autopilot/altitude_up")
	}
	return h.sendCMND("sim/autopilot/altitude_down")
}

func (h *XPlane12) FSSetFlaps(pos float32) error {
	if int(pos) <= h.aircraft.NumberFlapPositions {
		pos = pos * 100 / float32(h.aircraft.NumberFlapPositions)
	}
	packet := newXPlaneUDPPacket(xplaneDATA, cmdDataPacketLen)
	p := cmdDataPacket(packet.Data())
	p.SetType(13)
	p.SetFloat32_1(-999)
	p.SetFloat32_2(-999)
	p.SetFloat32_3(-999)
	p.SetFloat32_4(pos / 100) // flaps handle
	p.SetFloat32_5(pos / 100) // flaps position
	p.SetFloat32_6(-999)      // speed brakes handle
	p.SetFloat32_7(-999)
	p.SetFloat32_8(-999)
	if _, err := h.conn.WriteTo(packet[:], &udp49000BroadcastAddr); err != nil {
		return err
	}
	return nil
}

func (h *XPlane12) FSSetSpoilers(percentage float32) error {
	return nil
}

func (h *XPlane12) FSMagsOff() error {
	return nil
}

func (h *XPlane12) FSRightMagON() error {
	return nil
}

func (h *XPlane12) FSLeftMagON() error {
	return nil
}

func (h *XPlane12) FSBothMags() error {
	return nil
}

func (h *XPlane12) FSEngineStart() error {
	return nil
}

func (h *XPlane12) FSSetParkBrake(value float32) error {
	if value > 0 {
		return h.sendCMND("sim/flight_controls/brakes_toggle_max")
	}
	return h.sendCMND("sim/flight_controls/brakes_max")
}

func (h *XPlane12) FSFuelBothTanks() error {
	return h.sendCMND("sim/fuel/fuel_selector_all")
}

func (h *XPlane12) FSFuelOff() error {
	return nil
}

func (h *XPlane12) FSFuelOn() error {
	return nil
}

func (h *XPlane12) FSFuelLeftTank() error {
	return h.sendCMND("sim/fuel/fuel_selector_lft")
}

func (h *XPlane12) FSFuelRightTank() error {
	return h.sendCMND("sim/fuel/fuel_selector_rgt")
}

func (h *XPlane12) FSStrobeLightOn() error {
	return nil
}

func (h *XPlane12) FSStrobeLightOff() error {
	return nil
}

func (h *XPlane12) FSNavLightOn() error {
	return nil
}

func (h *XPlane12) FSNavLightOff() error {
	return nil
}

func (h *XPlane12) FSTaxiLightOn() error {
	return nil
}

func (h *XPlane12) FSTaxiLightOff() error {
	return nil
}

func (h *XPlane12) FSLandingLightOn() error {
	return nil
}

func (h *XPlane12) FSLandingLightOff() error {
	return nil
}

func (h *XPlane12) FSBeaconLightOn() error {
	return nil
}

func (h *XPlane12) FSBeaconLightOff() error {
	return nil
}

func (h *XPlane12) FSSetPitotHeat(value float32) error {
	if value == 0 {
		return h.sendCMND("sim/ice/pitot_heat0_off")
	}
	return h.sendCMND("sim/ice/pitot_heat0_on")
}

func (h *XPlane12) FSSetFuelPump(index uint32, value float32) error {
	if value > 0 {
		return h.sendCMND("sim/fuel/fuel_pumps_on")
	}
	return h.sendCMND("sim/fuel/fuel_pumps_off")
}

func (h *XPlane12) MasterBatteryOn() error {
	return nil
}

func (h *XPlane12) MasterBatteryOff() error {
	return nil
}

func (h *XPlane12) FSAvionicsOn() error {
	return nil
}

func (h *XPlane12) FSAvionicsOff() error {
	return nil
}

func (h *XPlane12) FSSetGear(value float32) error {
	if value > 0 {
		return h.sendCMND("sim/flight_controls/landing_gear_up")
	}
	return h.sendCMND("sim/flight_controls/landing_gear_down")
}
func (h *XPlane12) FSGearUp() error {
	return h.FSSetGear(1)
}

func (h *XPlane12) FSGearDown() error {
	return h.FSSetGear(0)
}

func (h *XPlane12) FSSetCarbyHeat(value float32) error {
	if value > 0 {
		return h.sendCMND("sim/engines/carb_heat_on")
	}
	return h.sendCMND("sim/engines/carb_heat_off")
}

func (h *XPlane12) FSAtcOn() error {
	return nil
}

func (h *XPlane12) FSAtcOff() error {
	return nil
}

func (h *XPlane12) FSSetThrotle(index uint32, percentage float32) error {
	// value = validateAxisValue(value)
	packet := newXPlaneUDPPacket(xplaneDATA, cmdDataPacketLen)
	p := cmdDataPacket(packet.Data())
	p.SetType(25)
	p.SetFloat32_1(-999)
	p.SetFloat32_2(-999)
	p.SetFloat32_3(-999)
	p.SetFloat32_4(-999)
	p.SetFloat32_5(-999)
	p.SetFloat32_6(-999)
	p.SetFloat32_7(-999)
	p.SetFloat32_8(-999)
	switch index {
	case 1:
		p.SetFloat32_1(percentage / 100)
	case 2:
		p.SetFloat32_2(percentage / 100)
	case 3:
		p.SetFloat32_3(percentage / 100)
	case 4:
		p.SetFloat32_4(percentage / 100)
	default:
		p.SetFloat32_1(percentage / 100)
		p.SetFloat32_2(percentage / 100)
		p.SetFloat32_3(percentage / 100)
		p.SetFloat32_4(percentage / 100)
	}
	if _, err := h.conn.WriteTo(packet[:], &udp49000BroadcastAddr); err != nil {
		return err
	}
	return nil
}

func (h *XPlane12) FSSetReverseTrust(index uint32, value float32) error {
	return nil
}

func (h *XPlane12) FSSetMixture(index uint32, percentage float32) error {
	packet := newXPlaneUDPPacket(xplaneDATA, cmdDataPacketLen)
	p := cmdDataPacket(packet.Data())
	p.SetType(29)
	p.SetFloat32_1(-999)
	p.SetFloat32_2(-999)
	p.SetFloat32_3(-999)
	p.SetFloat32_4(-999)
	p.SetFloat32_5(-999)
	p.SetFloat32_6(-999)
	p.SetFloat32_7(-999)
	p.SetFloat32_8(-999)
	switch index {
	case 1:
		p.SetFloat32_1(percentage / 100)
	case 2:
		p.SetFloat32_2(percentage / 100)
	case 3:
		p.SetFloat32_3(percentage / 100)
	case 4:
		p.SetFloat32_4(percentage / 100)
	default:
		p.SetFloat32_1(percentage / 100)
		p.SetFloat32_2(percentage / 100)
		p.SetFloat32_3(percentage / 100)
		p.SetFloat32_4(percentage / 100)
	}
	if _, err := h.conn.WriteTo(packet[:], &udp49000BroadcastAddr); err != nil {
		return err
	}
	return nil
}

func (h *XPlane12) FSSetPropellerPitch(index uint32, percentage float32) error {
	// propeller value in the kingair is
	const minPro = 699
	const maxPro = 2699

	value := minPro + (maxPro-minPro)*percentage/100

	packet := newXPlaneUDPPacket(xplaneDATA, cmdDataPacketLen)
	p := cmdDataPacket(packet.Data())
	p.SetType(28)
	p.SetFloat32_1(-999)
	p.SetFloat32_2(-999)
	p.SetFloat32_3(-999)
	p.SetFloat32_4(-999)
	p.SetFloat32_5(-999)
	p.SetFloat32_6(-999)
	p.SetFloat32_7(-999)
	p.SetFloat32_8(-999)
	switch index {
	case 1:
		p.SetFloat32_1(value)
	case 2:
		p.SetFloat32_2(value)
	case 3:
		p.SetFloat32_3(value)
	case 4:
		p.SetFloat32_4(value)
	default:
		p.SetFloat32_1(value)
		p.SetFloat32_2(value)
		p.SetFloat32_3(value)
		p.SetFloat32_4(value)
	}
	if _, err := h.conn.WriteTo(packet[:], &udp49000BroadcastAddr); err != nil {
		return err
	}
	return nil
}

func (h *XPlane12) FSSetElevatorTrim(value float32) error {
	if value > 0 {
		return h.sendCMND("sim/flight_controls/pitch_trim_up")
	}
	return h.sendCMND("sim/flight_controls/pitch_trim_down")
}

func (h *XPlane12) FSAPSetMaster(value float32) error {
	if value > 0 {
		return h.sendCMND("sim/autopilot/servos_on")
	}
	return h.sendCMND("sim/autopilot/servos_off")
}

func (h *XPlane12) FSAPSetHeadingHold(value float32) error {
	if value > 0 {
		return h.sendCMND("sim/autopilot/heading")
	}
	return h.sendCMND("sim/autopilot/heading_hold")
}

func (h *XPlane12) FSAPSetAltitudeHold(value float32) error {
	if value > 0 {
		return h.sendCMND("sim/autopilot/altitude_hold")
	}
	return h.sendCMND("sim/autopilot/altitude_hold")
}

func (h *XPlane12) FSAPSetVerticalSpeedHold(value float32) error {
	if value > 0 {
		return h.sendCMND("sim/autopilot/vertical_speed")
	}
	return h.sendCMND("sim/autopilot/vertical_speed")
}

func (h *XPlane12) FSAPSetApproachHold(value float32) error {
	return nil
}

func (h *XPlane12) FSAPSetNavHold(value float32) error {
	return nil
}

func (h *XPlane12) FSAPSetFlightDirector(value float32) error {
	if value > 0 {
		return h.sendCMND("sim/autopilot/fdir_on")
	}
	return h.sendCMND("sim/autopilot/fdir_off")
}

func (h *XPlane12) FSAPIncVerticalSpeed(value float32) error {
	if value > 0 {
		return h.sendCMND("sim/autopilot/vertical_speed_up")
	}
	return h.sendCMND("sim/autopilot/vertical_speed_down")
}
