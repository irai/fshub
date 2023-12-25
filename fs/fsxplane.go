package fs

import (
	"encoding/binary"
	"fmt"
	"log/slog"
	"math"
	"net"
	"time"
)

// XPlane12 is a dummy implementation of the FlightSimulatorInterface used for testing whitout a flight simulator instance running.
type XPlane12 struct {
	conn *net.UDPConn
}

var _ FlightSimulatorInterface = &XPlane12{}

func NewXplane12Handler() (h *XPlane12, err error) {
	const xPlaneAddress = "127.0.0.1:49000" // Replace with your X-Plane's IP address and port
	h = &XPlane12{}

	udpAddr, err := net.ResolveUDPAddr("udp", xPlaneAddress)
	if err != nil {
		return nil, err
	}
	h.conn, err = net.DialUDP("udp", nil, udpAddr)
	if err != nil {
		return nil, err
	}

	setDefaultHandler(h)
	return h, nil
}

func (h *XPlane12) Close() error {
	h.conn.Close()
	return nil
}

func (h *XPlane12) GetCoreInstruments() CoreInstruments {
	return CoreInstruments{}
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
	return Radio{}
}

func (h *XPlane12) RegisterNotification(id string, notification string, f func() error) error {
	return nil
}
func (h *XPlane12) IsFlying() bool {
	return false
}

// ListenAndServe is a blocking function that will wait for a connection to the flight simulator.
func (h *XPlane12) ListenAndServe() error {
	for {
		time.Sleep(time.Second * 3)
	}
}

func (h *XPlane12) FSCom1Com2Toggle() error {
	return nil
}

func (h *XPlane12) FSComRadioSwap() error {
	return nil
}

func (h *XPlane12) FSComRadioWholeDec() error {
	return nil
}

func (h *XPlane12) FSComRadioWholeInc() error {
	return nil
}

func (h *XPlane12) FSComRadioFractDec() error {
	return nil
}

func (h *XPlane12) FSComRadioFractInc() error {
	return nil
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

func (h *XPlane12) FSSetHeadingBug() error {
	return nil
}

func (h *XPlane12) FSIncHeadingBug() error {
	return nil
}

func (h *XPlane12) FSDecHeadingBug() error {
	return nil
}

func (h *XPlane12) FSDecAltitude() error {
	return nil
}

func (h *XPlane12) FSIncAltitude() error {
	return nil
}

var cmdData = []byte{'D', 'A', 'T', 'A', 0x00}

type cmdDataPacket struct {
	buffer [41]byte
}

func (c *cmdDataPacket) SetType(f uint32) {
	binary.LittleEndian.PutUint32(c.buffer[5:5+4], f)
}

func (c *cmdDataPacket) SetFloat32_1(f float32) {
	binary.LittleEndian.PutUint32(c.buffer[9:9+4], math.Float32bits(f))
}
func (c *cmdDataPacket) SetFloat32_2(f float32) {
	binary.LittleEndian.PutUint32(c.buffer[13:13+4], math.Float32bits(f))
}
func (c *cmdDataPacket) SetFloat32_3(f float32) {
	binary.LittleEndian.PutUint32(c.buffer[17:17+4], math.Float32bits(f))
}
func (c *cmdDataPacket) SetFloat32_4(f float32) {
	binary.LittleEndian.PutUint32(c.buffer[21:21+4], math.Float32bits(f))
}
func (c *cmdDataPacket) SetFloat32_5(f float32) {
	binary.LittleEndian.PutUint32(c.buffer[25:25+4], math.Float32bits(f))
}
func (c *cmdDataPacket) SetFloat32_6(f float32) {
	binary.LittleEndian.PutUint32(c.buffer[29:29+4], math.Float32bits(f))
}
func (c *cmdDataPacket) SetFloat32_7(f float32) {
	binary.LittleEndian.PutUint32(c.buffer[33:33+4], math.Float32bits(f))
}
func (c *cmdDataPacket) SetFloat32_8(f float32) {
	binary.LittleEndian.PutUint32(c.buffer[37:37+4], math.Float32bits(f))
}

func (h *XPlane12) FSFlapsFull() error {
	packet := cmdDataPacket{}
	copy(packet.buffer[:], cmdData)
	packet.SetType(13)
	packet.SetFloat32_1(-999)
	packet.SetFloat32_2(-999)
	packet.SetFloat32_3(-999)
	packet.SetFloat32_4(1.00) // flaps handle
	packet.SetFloat32_5(1.00) // flaps position
	packet.SetFloat32_6(-999) // speed brakes handle
	packet.SetFloat32_7(-999)
	packet.SetFloat32_8(-999)
	slog.Info("flaps full", "packet", packet, "len", len(packet.buffer))
	if _, err := h.conn.Write(packet.buffer[:]); err != nil {
		return err
	}
	return nil
}

var cmnd = []byte{'C', 'M', 'N', 'D', 0x00}

func (h *XPlane12) FSFlaps1() error {
	// c := append([]byte("sim/flight_controls/flaps_down"), 0x00)
	// cmd := append(cmnd, c...)
	// if _, err := h.conn.Write(cmd); err != nil {
	// 	return err
	// }
	// return nil
	packet := cmdDataPacket{}
	copy(packet.buffer[:], cmdData)
	packet.SetType(13)
	packet.SetFloat32_1(-999)
	packet.SetFloat32_2(-999)
	packet.SetFloat32_3(-999)
	packet.SetFloat32_4(0.33) // flaps handle
	packet.SetFloat32_5(0.33) // flaps position
	packet.SetFloat32_6(-999) // speed brakes handle
	packet.SetFloat32_7(-999)
	packet.SetFloat32_8(-999)
	if _, err := h.conn.Write(packet.buffer[:]); err != nil {
		return err
	}
	return nil
}

func (h *XPlane12) FSFlaps2() error {
	// c := append([]byte("sim/flight_controls/flaps_down"), 0x00)
	// cmd := append(cmnd, c...)
	// if _, err := h.conn.Write(cmd); err != nil {
	// 	return err
	// }
	// return nil
	packet := cmdDataPacket{}
	copy(packet.buffer[:], cmdData)
	packet.SetType(13)
	packet.SetFloat32_1(-999)
	packet.SetFloat32_2(-999)
	packet.SetFloat32_3(-999)
	packet.SetFloat32_4(0.66) // flaps handle
	packet.SetFloat32_5(0.66) // flaps position
	packet.SetFloat32_6(-999) // speed brakes handle
	packet.SetFloat32_7(-999)
	packet.SetFloat32_8(-999)
	if _, err := h.conn.Write(packet.buffer[:]); err != nil {
		return err
	}
	return nil
}

func (h *XPlane12) FSFlapsRetract() error {
	packet := cmdDataPacket{}
	copy(packet.buffer[:], cmdData)
	packet.SetType(13)
	packet.SetFloat32_1(-999)
	packet.SetFloat32_2(-999)
	packet.SetFloat32_3(-999)
	packet.SetFloat32_4(0)    // flaps handle
	packet.SetFloat32_5(0)    // flaps position
	packet.SetFloat32_6(-999) // speed brakes handle
	packet.SetFloat32_7(-999)
	packet.SetFloat32_8(-999)
	if _, err := h.conn.Write(packet.buffer[:]); err != nil {
		return err
	}
	return nil
}

func (h *XPlane12) FSSetSpoiler(value int) error {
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

func (h *XPlane12) FSParkBrakeOn() error {
	return nil
}

func (h *XPlane12) FSParkBrakeOff() error {
	return nil
}

func (h *XPlane12) FSFuelBothTanks() error {
	return nil
}

func (h *XPlane12) FSFuelOff() error {
	return nil
}

func (h *XPlane12) FSFuelOn() error {
	return nil
}

func (h *XPlane12) FSFuelLeftTank() error {
	return nil
}

func (h *XPlane12) FSFuelRightTank() error {
	return nil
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

func (h *XPlane12) FSPitotHeatOn() error {
	return nil
}

func (h *XPlane12) FSPitotHeatOff() error {
	return nil
}

func (h *XPlane12) FSFuelPumpOn() error {
	return nil
}

func (h *XPlane12) FSFuelPumpOff() error {
	return nil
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

func (h *XPlane12) FSGearUp() error {
	return nil
}

func (h *XPlane12) FSGearDown() error {
	return nil
}

func (h *XPlane12) FSCarbyHeatOn() error {
	return nil
}

func (h *XPlane12) FSCarbyHeatOff() error {
	return nil
}

func (h *XPlane12) FSAtcOn() error {
	return nil
}

func (h *XPlane12) FSAtcOff() error {
	return nil
}

func (h *XPlane12) FSSetThrottleFull() error {
	packet := cmdDataPacket{}
	copy(packet.buffer[:], cmdData)
	packet.SetType(25)
	packet.SetFloat32_1(100)
	packet.SetFloat32_2(100)
	packet.SetFloat32_3(100)
	packet.SetFloat32_4(100)
	packet.SetFloat32_5(-999)
	packet.SetFloat32_6(-999)
	packet.SetFloat32_7(-999)
	packet.SetFloat32_8(-999)
	if _, err := h.conn.Write(packet.buffer[:]); err != nil {
		return err
	}
	return nil
	// c := fmt.Sprintf("sim/cockpit/engine/throttle_request_ratio=1.00")
	// cmd := append(cmnd, c...)
	// cmd = append(cmd, 0x00)
	// if _, err := h.conn.Write(cmd); err != nil {
	// 	return err
	// }
	// return nil
}

func (h *XPlane12) FSSetThrottleCut() error {
	packet := cmdDataPacket{}
	copy(packet.buffer[:], cmdData)
	packet.SetType(25)
	packet.SetFloat32_1(0)
	packet.SetFloat32_2(0)
	packet.SetFloat32_3(0)
	packet.SetFloat32_4(0)
	packet.SetFloat32_5(-999)
	packet.SetFloat32_6(-999)
	packet.SetFloat32_7(-999)
	packet.SetFloat32_8(-999)
	if _, err := h.conn.Write(packet.buffer[:]); err != nil {
		return err
	}
	return nil
	// c := fmt.Sprintf("sim/cockpit/engine/throttle_request_ratio=0.00")
	// cmd := append(cmnd, c...)
	// cmd = append(cmd, 0x00)
	// if _, err := h.conn.Write(cmd); err != nil {
	// 	return err
	// }
	// return nil
}

func (h *XPlane12) FSSetThrotle(value int) error {
	value = validateAxisValue(value)
	packet := cmdDataPacket{}
	copy(packet.buffer[:], cmdData)
	packet.SetType(25)
	packet.SetFloat32_1(float32(value) / AXIS_RESOLUTION)
	packet.SetFloat32_2(float32(value) / AXIS_RESOLUTION)
	packet.SetFloat32_3(float32(value) / AXIS_RESOLUTION)
	packet.SetFloat32_4(float32(value) / AXIS_RESOLUTION)
	packet.SetFloat32_5(-999)
	packet.SetFloat32_6(-999)
	packet.SetFloat32_7(-999)
	packet.SetFloat32_8(-999)
	if _, err := h.conn.Write(packet.buffer[:]); err != nil {
		return err
	}
	return nil
	// c := fmt.Sprintf("sim/cockpit/engine/throttle_request_ratio=%.2f", float32(AXIS_RESOLUTION)/float32(value))
	// cmd := append(cmnd, c...)
	// cmd = append(cmd, 0x00)
	// if _, err := h.conn.Write(cmd); err != nil {
	// 	return err
	// }
	// return nil
}

func (h *XPlane12) FSSetReverseTrust(value int) error {
	return nil
}

func (h *XPlane12) FSSetMixtureRich() error {
	packet := cmdDataPacket{}
	copy(packet.buffer[:], cmdData)
	packet.SetType(29)
	packet.SetFloat32_1(100)
	packet.SetFloat32_1(100)
	packet.SetFloat32_1(100)
	packet.SetFloat32_1(100)
	packet.SetFloat32_5(-999)
	packet.SetFloat32_6(-999)
	packet.SetFloat32_7(-999)
	packet.SetFloat32_8(-999)
	if _, err := h.conn.Write(packet.buffer[:]); err != nil {
		return err
	}
	return nil
	return nil
}

func (h *XPlane12) FSSetMixtureLean() error {
	packet := cmdDataPacket{}
	copy(packet.buffer[:], cmdData)
	packet.SetType(29)
	packet.SetFloat32_1(0)
	packet.SetFloat32_1(0)
	packet.SetFloat32_1(0)
	packet.SetFloat32_1(0)
	packet.SetFloat32_5(-999)
	packet.SetFloat32_6(-999)
	packet.SetFloat32_7(-999)
	packet.SetFloat32_8(-999)
	if _, err := h.conn.Write(packet.buffer[:]); err != nil {
		return err
	}
	return nil
}

func (h *XPlane12) FSSetMixture(value int) error {
	packet := cmdDataPacket{}
	copy(packet.buffer[:], cmdData)
	packet.SetType(29)
	packet.SetFloat32_1(float32(value) / AXIS_RESOLUTION)
	packet.SetFloat32_1(float32(value) / AXIS_RESOLUTION)
	packet.SetFloat32_1(float32(value) / AXIS_RESOLUTION)
	packet.SetFloat32_1(float32(value) / AXIS_RESOLUTION)
	packet.SetFloat32_5(-999)
	packet.SetFloat32_6(-999)
	packet.SetFloat32_7(-999)
	packet.SetFloat32_8(-999)
	if _, err := h.conn.Write(packet.buffer[:]); err != nil {
		return err
	}
	return nil
}

func (h *XPlane12) FSSetPropellerPitchMax() error {
	return nil
}

func (h *XPlane12) FSSetPropellerPitchMin() error {
	return nil
}

func (h *XPlane12) FSSetPropellerPitch(value int) error {
	return nil
}

func (h *XPlane12) FSElevatorTrimUp() error {
	// X-Plane trim command format: "sim/flight_controls/trim_{ailerons, elevators}_set"
	trimCommand := "sim/flight_controls/trim_up_set"
	c := append(cmnd, trimCommand...)
	c = append(c, 0x00)
	if _, err := h.conn.Write([]byte(c)); err != nil {
		return err
	}
	return nil
}

func (h *XPlane12) ElevatorTrimDown() error {
	trimCommand := fmt.Sprintf("sim/flight_controls/trim_down_set")
	c := append(cmnd, trimCommand...)
	c = append(c, 0x00)
	if _, err := h.conn.Write([]byte(c)); err != nil {
		return err
	}
	return nil
}

func (h *XPlane12) FSAutoPilotOn() error {
	return nil
}

func (h *XPlane12) FSAutoPilotOff() error {
	return nil
}

func (h *XPlane12) FSAPHeadingHoldOn() error {

	return nil
}

func (h *XPlane12) FSAPHeadingHoldOff() error {
	return nil
}

func (h *XPlane12) FSAPAltitudeHoldOn() error {
	return nil
}

func (h *XPlane12) FSAPAltitudeHoldOff() error {
	return nil
}

func (h *XPlane12) FSVerticalSpeedHoldOn() error {
	return nil
}

func (h *XPlane12) FSVerticalSpeedHoldOff() error {
	return nil
}

func (h *XPlane12) FSAPApproachHoldOn() error {
	return nil
}

func (h *XPlane12) FSAPApproachHoldOff() error {
	return nil
}

func (h *XPlane12) FSAPNavHoldOn() error {
	return nil
}

func (h *XPlane12) FSAPNavHoldOff() error {
	return nil
}

func (h *XPlane12) FSFlightDirectorOn() error {

	return nil
}

func (h *XPlane12) FSFlightDirectorOff() error {

	return nil
}

func (h *XPlane12) FSVerticalSpeedInc() error {

	return nil
}

func (h *XPlane12) FSVerticalSpeedDec() error {

	return nil
}
