package fs

import (
	"bytes"
	"fmt"
	"log/slog"
	"net"
	"os"
)

// XPlane12 implements the FlightSimulatorInterface for Xplane 12.
type XPlane12 struct {
	hostIP          net.IP
	conn49000       *net.UDPConn
	conn49002       *net.UDPConn //
	conn49002Listen *net.UDPConn //
	conn49707       net.Conn     //
	coreInstruments CoreInstruments
	notification    *Notification
	originLatitude  float64
	originLongitude float64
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

func NewXplane12Handler() (h *XPlane12, err error) {
	// const xPlaneAddress = "127.0.0.1:49000" // Replace with your X-Plane's IP address and port
	// const xPlaneAddress = "192.168.1.108:49000" // Replace with your X-Plane's IP address and port
	h = &XPlane12{}

	if h.hostIP, err = lookupHostIPAddress(); err != nil {
		return nil, err
	}

	const xPlaneAddress = "255.255.255.255:49000"
	dstAddr, err := net.ResolveUDPAddr("udp", xPlaneAddress)
	if err != nil {
		return nil, err
	}

	// srcAddr, err := net.ResolveUDPAddr("udp", "255.255.255.255:49002")
	// srcAddr, err := net.ResolveUDPAddr("udp", host.String()+":49002")
	// if err != nil {
	// 	return nil, err
	// }
	h.conn49000, err = net.DialUDP("udp", nil, dstAddr)
	if err != nil {
		return nil, err
	}

	dstAddr, err = net.ResolveUDPAddr("udp", "255.255.255.255:49002")
	h.conn49002, err = net.DialUDP("udp", nil, dstAddr)
	if err != nil {
		return nil, err
	}

	dstAddr, err = net.ResolveUDPAddr("udp", ":49002")
	h.conn49002Listen, err = net.ListenUDP("udp", dstAddr)
	if err != nil {
		return nil, err
	}

	multicastAddr := "239.255.1.1:49707"

	h.conn49707, err = net.Dial("udp", multicastAddr)
	if err != nil {
		return nil, err
	}

	h.notification = NewNotification()
	return h, nil
}

func (h *XPlane12) Close() error {
	h.conn49000.Close()
	h.conn49002.Close()
	h.conn49002Listen.Close()
	h.conn49707.Close()
	return nil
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
	return Radio{}
}

func (h *XPlane12) RegisterNotification(id string, notification string, f func() error) error {
	return h.notification.register(id, notification, f)
}

func (h *XPlane12) IsFlying() bool {
	return false
}

func (h *XPlane12) ListenAndServe() error {
	// request data packets
	packet := createISE4Packet(h.hostIP, localUDPPort)
	if _, err := h.conn49000.Write(packet[:]); err != nil {
		return err
	}
	packet = createDSELPacket([]int{3, 17, 20})
	if _, err := h.conn49000.Write(packet[:]); err != nil {
		return err
	}

	for {
		buffer := make([]byte, 1024)
		n, _, err := h.conn49002Listen.ReadFromUDP(buffer)
		if err != nil {
			return err
		}
		if n < 5 {
			slog.Info("received invalid packet", "packet", buffer)
			continue
		}

		switch {
		case bytes.Equal(buffer[:4], cmdDATA[:4]):
			previous := h.coreInstruments
			// read all data packets
			for i := 5; i < n; {
				packet := cmdDataPacket(buffer[i:n])
				i += cmdDataPacketLen
				if len(packet) < cmdDataPacketLen {
					slog.Info("received invalid cmdData packet", "packet", buffer, "len", len(packet))
					err = ErrInvalidPacketLen
					break
				}
				// slog.Info("received cmdData packet", "len", n, "type", packet.Type(), "packet", buffer)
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
					h.originLatitude = float64(packet.Float32_7())
					h.originLongitude = float64(packet.Float32_8())
					// h.coreInstruments.IndicatedAltitute = float64(packet.Float32_6()) //p-alt,ftMSL
				default:
					slog.Info("received unknown data packet", "len", len(packet), "type", packet.Type(), "packet", packet.String())
				}
			}
			if *(&previous) != *(&h.coreInstruments) {
				// slog.Info("core instruments changed", "previous", previous, "current", h.coreInstruments)
				h.notification.notify("CORE_INSTRUMENTS")
			}
		default:
			slog.Info("received unknown packet", "packet", buffer)
		}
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

func (h *XPlane12) FSFlapsFull() error {
	packet := newXPlaneUDPPacket(cmdDATA, cmdDataPacketLen)
	p := cmdDataPacket(packet.Data())
	p.SetType(13)
	p.SetFloat32_1(-999)
	p.SetFloat32_2(-999)
	p.SetFloat32_3(-999)
	p.SetFloat32_4(1.00) // flaps handle
	p.SetFloat32_5(1.00) // flaps position
	p.SetFloat32_6(-999) // speed brakes handle
	p.SetFloat32_7(-999)
	p.SetFloat32_8(-999)
	slog.Info("flaps full", "packet", packet, "len", len(packet))
	if _, err := h.conn49000.Write(packet[:]); err != nil {
		return err
	}
	return nil
}

var cmnd = []byte{'C', 'M', 'N', 'D', 0x00}

func (h *XPlane12) FSFlaps1() error {
	packet := newXPlaneUDPPacket(cmdDATA, cmdDataPacketLen)
	p := cmdDataPacket(packet.Data())
	p.SetType(13)
	p.SetFloat32_1(-999)
	p.SetFloat32_2(-999)
	p.SetFloat32_3(-999)
	p.SetFloat32_4(0.33) // flaps handle
	p.SetFloat32_5(0.33) // flaps position
	p.SetFloat32_6(-999) // speed brakes handle
	p.SetFloat32_7(-999)
	p.SetFloat32_8(-999)
	if _, err := h.conn49000.Write(packet[:]); err != nil {
		return err
	}
	return nil
}

func (h *XPlane12) FSFlaps2() error {
	packet := newXPlaneUDPPacket(cmdDATA, cmdDataPacketLen)
	p := cmdDataPacket(packet.Data())
	p.SetType(13)
	p.SetFloat32_1(-999)
	p.SetFloat32_2(-999)
	p.SetFloat32_3(-999)
	p.SetFloat32_4(0.66) // flaps handle
	p.SetFloat32_5(0.66) // flaps position
	p.SetFloat32_6(-999) // speed brakes handle
	p.SetFloat32_7(-999)
	p.SetFloat32_8(-999)
	if _, err := h.conn49000.Write(packet[:]); err != nil {
		return err
	}
	return nil
}

func (h *XPlane12) FSFlapsRetract() error {
	packet := newXPlaneUDPPacket(cmdDATA, cmdDataPacketLen)
	p := cmdDataPacket(packet.Data())
	p.SetType(13)
	p.SetFloat32_1(-999)
	p.SetFloat32_2(-999)
	p.SetFloat32_3(-999)
	p.SetFloat32_4(0)    // flaps handle
	p.SetFloat32_5(0)    // flaps position
	p.SetFloat32_6(-999) // speed brakes handle
	p.SetFloat32_7(-999)
	p.SetFloat32_8(-999)
	if _, err := h.conn49000.Write(packet[:]); err != nil {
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
	packet := newXPlaneUDPPacket(cmdDATA, cmdDataPacketLen)
	p := cmdDataPacket(packet.Data())
	p.SetType(25)
	p.SetFloat32_1(100)
	p.SetFloat32_2(100)
	p.SetFloat32_3(100)
	p.SetFloat32_4(100)
	p.SetFloat32_5(-999)
	p.SetFloat32_6(-999)
	p.SetFloat32_7(-999)
	p.SetFloat32_8(-999)
	if _, err := h.conn49000.Write(packet[:]); err != nil {
		return err
	}
	return nil
}

func (h *XPlane12) FSSetThrottleCut() error {
	packet := newXPlaneUDPPacket(cmdDATA, cmdDataPacketLen)
	p := cmdDataPacket(packet.Data())
	p.SetType(25)
	p.SetFloat32_1(0)
	p.SetFloat32_2(0)
	p.SetFloat32_3(0)
	p.SetFloat32_4(0)
	p.SetFloat32_5(-999)
	p.SetFloat32_6(-999)
	p.SetFloat32_7(-999)
	p.SetFloat32_8(-999)
	if _, err := h.conn49000.Write(packet[:]); err != nil {
		return err
	}
	return nil
}

func (h *XPlane12) FSSetThrotle(value int) error {
	value = validateAxisValue(value)
	packet := newXPlaneUDPPacket(cmdDATA, cmdDataPacketLen)
	p := cmdDataPacket(packet.Data())
	p.SetType(25)
	p.SetFloat32_1(float32(value) / AXIS_RESOLUTION)
	p.SetFloat32_2(float32(value) / AXIS_RESOLUTION)
	p.SetFloat32_3(float32(value) / AXIS_RESOLUTION)
	p.SetFloat32_4(float32(value) / AXIS_RESOLUTION)
	p.SetFloat32_5(-999)
	p.SetFloat32_6(-999)
	p.SetFloat32_7(-999)
	p.SetFloat32_8(-999)
	if _, err := h.conn49000.Write(packet[:]); err != nil {
		return err
	}
	return nil
}

func (h *XPlane12) FSSetReverseTrust(value int) error {
	return nil
}

func (h *XPlane12) FSSetMixtureRich() error {
	packet := newXPlaneUDPPacket(cmdDATA, cmdDataPacketLen)
	p := cmdDataPacket(packet.Data())
	p.SetType(29)
	p.SetFloat32_1(100)
	p.SetFloat32_1(100)
	p.SetFloat32_1(100)
	p.SetFloat32_1(100)
	p.SetFloat32_5(-999)
	p.SetFloat32_6(-999)
	p.SetFloat32_7(-999)
	p.SetFloat32_8(-999)
	if _, err := h.conn49000.Write(packet[:]); err != nil {
		return err
	}
	return nil
}

func (h *XPlane12) FSSetMixtureLean() error {
	packet := newXPlaneUDPPacket(cmdDATA, cmdDataPacketLen)
	p := cmdDataPacket(packet.Data())
	p.SetType(29)
	p.SetFloat32_1(0)
	p.SetFloat32_1(0)
	p.SetFloat32_1(0)
	p.SetFloat32_1(0)
	p.SetFloat32_5(-999)
	p.SetFloat32_6(-999)
	p.SetFloat32_7(-999)
	p.SetFloat32_8(-999)
	if _, err := h.conn49000.Write(packet[:]); err != nil {
		return err
	}
	return nil
}

func (h *XPlane12) FSSetMixture(value int) error {
	packet := newXPlaneUDPPacket(cmdDATA, cmdDataPacketLen)
	p := cmdDataPacket(packet.Data())
	p.SetType(29)
	p.SetFloat32_1(float32(value) / AXIS_RESOLUTION)
	p.SetFloat32_1(float32(value) / AXIS_RESOLUTION)
	p.SetFloat32_1(float32(value) / AXIS_RESOLUTION)
	p.SetFloat32_1(float32(value) / AXIS_RESOLUTION)
	p.SetFloat32_5(-999)
	p.SetFloat32_6(-999)
	p.SetFloat32_7(-999)
	p.SetFloat32_8(-999)
	if _, err := h.conn49000.Write(packet[:]); err != nil {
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
	if _, err := h.conn49000.Write([]byte(c)); err != nil {
		return err
	}
	return nil
}

func (h *XPlane12) ElevatorTrimDown() error {
	trimCommand := fmt.Sprintf("sim/flight_controls/trim_down_set")
	c := append(cmnd, trimCommand...)
	c = append(c, 0x00)
	if _, err := h.conn49000.Write([]byte(c)); err != nil {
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
