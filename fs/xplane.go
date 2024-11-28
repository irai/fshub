package fs

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"log/slog"
	"math"
	"net"
	"os"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/irai/fshub/simconnect"
)

const localUDPPort = 49002
const xplaneUDPPort = 49000

var udp49000BroadcastAddr = net.UDPAddr{IP: net.IPv4(255, 255, 255, 255), Port: xplaneUDPPort}
var udp49002BroadcastAddr = net.UDPAddr{IP: net.IPv4(255, 255, 255, 255), Port: 49002}

var (
	varNumEngines               = dataRef{id: newDataRefID(), freq: 1, name: "sim/aircraft/engine/acf_num_engines"}
	varAircraftTitle            = dataRef{id: newDataRefID(), freq: 1, name: "sim/aircraft/view/acf_ui_name"}          // 250 bytes
	varAircraftFlapsPos         = dataRef{id: newDataRefID(), freq: 1, name: "sim/aircraft/controls/acf_flap_detents"} // 250 bytes
	varAircraftRadioCom1        = dataRef{id: newDataRefID(), freq: 4, name: "sim/cockpit/radios/com1_freq_hz"}        // 250 bytes
	varAircraftRadioCom2        = dataRef{id: newDataRefID(), freq: 4, name: "sim/cockpit/radios/com2_freq_hz"}        // 250 bytes
	varAircraftRadioNav1        = dataRef{id: newDataRefID(), freq: 4, name: "sim/cockpit/radios/nav1_freq_hz"}        // 250 bytes
	varAircraftRadioNav2        = dataRef{id: newDataRefID(), freq: 4, name: "sim/cockpit/radios/nav2_freq_hz"}        // 250 bytes
	varAircraftRadioCom1Standby = dataRef{id: newDataRefID(), freq: 16, name: "sim/cockpit/radios/com1_stdby_freq_hz"} // 250 bytes
	varAircraftRadioCom2Standby = dataRef{id: newDataRefID(), freq: 16, name: "sim/cockpit/radios/com2_stdby_freq_hz"} // 250 bytes
	varAircraftRadioNav1Standby = dataRef{id: newDataRefID(), freq: 16, name: "sim/cockpit/radios/nav1_stdby_freq_hz"} // 250 bytes
	varAircraftRadioNav2Standby = dataRef{id: newDataRefID(), freq: 16, name: "sim/cockpit/radios/nav2_stdby_freq_hz"} // 250 bytes
)

var aircraftDataRefs = []dataRef{
	varNumEngines,
	varAircraftTitle,
	varAircraftFlapsPos,
	varAircraftRadioCom1,
	varAircraftRadioCom2,
	varAircraftRadioNav1,
	varAircraftRadioNav2,
	varAircraftRadioCom1Standby,
	varAircraftRadioCom2Standby,
	varAircraftRadioNav1Standby,
	varAircraftRadioNav2Standby,
}

var (
	xplaneCMND = []byte{'C', 'M', 'N', 'D', 0x00}
	xplaneRREF = []byte{'R', 'R', 'E', 'F', 0x00}
	xplaneDREF = []byte{'D', 'R', 'E', 'F', 0x00}
	xplaneDATA = []byte{'D', 'A', 'T', 'A', 0x00}
	xplaneDSEL = []byte{'D', 'S', 'E', 'L', 0x00}
	xplaneISE4 = []byte{'I', 'S', 'E', '4', 0x00}
)

var nextDataRef int32

func newDataRefID() int32 {
	return atomic.AddInt32(&nextDataRef, 1)
}

type dataRef struct {
	id   int32
	freq int32
	name string
}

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

func (h *XPlane12) sendCMND(command string) error {
	b := append(xplaneCMND, command...)
	b = append(b, 0x00)
	if _, err := h.conn.WriteTo(b, &udp49000BroadcastAddr); err != nil {
		return err
	}
	return nil
}

func (h *XPlane12) sendRREF(freq int32, id int32, dataref string) error {
	b := newXPlaneUDPPacket(xplaneRREF, 4+4+400)
	binary.LittleEndian.PutUint32(b[5:9], uint32(freq))
	binary.LittleEndian.PutUint32(b[9:13], uint32(id))
	copy(b[13:], dataref)
	if _, err := h.conn.WriteTo(b, &udp49000BroadcastAddr); err != nil {
		return err
	}
	return nil
}

func (h *XPlane12) sendDREF(dataref string, value float32) error {
	b := newXPlaneUDPPacket(xplaneDREF, 4+500)
	binary.LittleEndian.PutUint32(b[5:9], math.Float32bits(value))
	copy(b[9:], dataref)
	if _, err := h.conn.WriteTo(b, &udp49000BroadcastAddr); err != nil {
		return err
	}
	return nil
}

func (t *XPlane12) sendDATA(index uint32, f1, f2, f3, f4, f5, f6, f7, f8 float32) error {
	p := newXPlaneUDPPacket(xplaneDATA, cmdDataPacketLen)
	binary.LittleEndian.PutUint32(p[5:5+4], index) // packet type - index in xplane
	binary.LittleEndian.PutUint32(p[9:9+4], math.Float32bits(f1))
	binary.LittleEndian.PutUint32(p[13:13+4], math.Float32bits(f2))
	binary.LittleEndian.PutUint32(p[17:17+4], math.Float32bits(f3))
	binary.LittleEndian.PutUint32(p[21:21+4], math.Float32bits(f4))
	binary.LittleEndian.PutUint32(p[25:25+4], math.Float32bits(f5))
	binary.LittleEndian.PutUint32(p[29:29+4], math.Float32bits(f6))
	binary.LittleEndian.PutUint32(p[33:33+4], math.Float32bits(f7))
	binary.LittleEndian.PutUint32(p[37:37+4], math.Float32bits(f8))
	if _, err := t.conn.WriteTo(p, &udp49000BroadcastAddr); err != nil {
		return err
	}
	return nil
}

func (t *XPlane12) sendISE4(addr net.UDPAddr) error {
	p := newXPlaneUDPPacket(xplaneISE4, 32)
	binary.LittleEndian.PutUint32(p[5:5+4], 64) // udp data
	copy(p[9:9+16], addr.IP.To4().String())
	copy(p[25:25+8], strconv.Itoa(int(addr.Port)))
	binary.LittleEndian.PutUint32(p[33:33+4], 1) // 1 - enable IP, 0 - disable IP
	if _, err := t.conn.WriteTo(p[:], &udp49000BroadcastAddr); err != nil {
		return err
	}
	return nil
}

func (t *XPlane12) sendDSEL(values []int) error {
	packet := newXPlaneUDPPacket(xplaneDSEL, len(values)*4)
	dst := packet[5:]
	for i := 0; i < len(values); i++ {
		binary.LittleEndian.PutUint32(dst[i*4:i*4+4], uint32(values[i]))
	}
	if _, err := t.conn.WriteTo(packet[:], &udp49000BroadcastAddr); err != nil {
		return err
	}
	return nil
}

type xplaneUDPPacket []byte

func newXPlaneUDPPacket(p []byte, n int) xplaneUDPPacket {
	packet := make([]byte, 5+n)
	copy(packet[:5], p[:5])
	return xplaneUDPPacket(packet)
}

func (p xplaneUDPPacket) String() string {
	return fmt.Sprintf("header %s, data %x", p[:5], p[5:])
}
func (p xplaneUDPPacket) Data() []byte { return p[5:] }

const cmdDataPacketLen = 36

type cmdDataPacket []byte

func (c cmdDataPacket) String() string {
	return fmt.Sprintf("type %d, f1 %f, f2 %f, f3 %f, f4 %f, f5 %f, f6 %f, f7 %f, f8 %f", c.Type(), c.Float32_1(), c.Float32_2(), c.Float32_3(), c.Float32_4(), c.Float32_5(), c.Float32_6(), c.Float32_7(), c.Float32_8())
}

func (c cmdDataPacket) Type() uint32 { return simconnect.ToUint32(c[0 : 0+4]) }
func (c cmdDataPacket) Float32_1() float32 {
	return math.Float32frombits(simconnect.ToUint32(c[4 : 4+4]))
}
func (c cmdDataPacket) Float32_2() float32 {
	return math.Float32frombits(simconnect.ToUint32(c[8 : 8+4]))
}
func (c cmdDataPacket) Float32_3() float32 {
	return math.Float32frombits(simconnect.ToUint32(c[12 : 12+4]))
}
func (c cmdDataPacket) Float32_4() float32 {
	return math.Float32frombits(simconnect.ToUint32(c[16 : 16+4]))
}
func (c cmdDataPacket) Float32_5() float32 {
	return math.Float32frombits(simconnect.ToUint32(c[20 : 20+4]))
}
func (c cmdDataPacket) Float32_6() float32 {
	return math.Float32frombits(simconnect.ToUint32(c[24 : 24+4]))
}
func (c cmdDataPacket) Float32_7() float32 {
	return math.Float32frombits(simconnect.ToUint32(c[28 : 28+4]))
}
func (c cmdDataPacket) Float32_8() float32 {
	return math.Float32frombits(simconnect.ToUint32(c[32 : 32+4]))
}

// func createDataPacket20(latitude, longitude, altitudeMSL, altitudeAGL, originLatitude, originLongitude float32) []byte {
// 	packet := newXPlaneUDPPacket(xplaneDATA, 5+cmdDataPacketLen)
// 	copy(packet[:4], []byte("DATA"))
// 	// packet[4] = 0x2a                                 // packet marker
// 	p := cmdDataPacket(packet.Data())
// 	p.SetType(20)                   // packet type - index in Xplane
// 	p.SetFloat32_1(latitude)        // latitude
// 	p.SetFloat32_2(longitude)       // longitude
// 	p.SetFloat32_3(altitudeMSL)     // altitude MSL
// 	p.SetFloat32_4(altitudeAGL)     // altitude AGL
// 	p.SetFloat32_5(-999)            // terrain elevation
// 	p.SetFloat32_6(-999)            // pressure altitude
// 	p.SetFloat32_7(originLatitude)  // origin latitude
// 	p.SetFloat32_8(originLongitude) // origin longitude
// 	return packet
// }

// SendDataPacket20 sends a broadcast Xplane data packet 20 on port 49002 on the LAN. Data packet 20 contains
// latitude, longitude, altitude MSL and altitude AGL.
// AVPlan on the iOS listens for this packet.
func (t *XPlane12) SendDataPacket20(latitude, longitude, altitudeMSL, altitudeAGL, originLatitude, originLongitude float32) error {
	p := newXPlaneUDPPacket(xplaneDATA, 5+cmdDataPacketLen)
	binary.LittleEndian.PutUint32(p[5:5+4], 20) // packet type - index in xplane
	binary.LittleEndian.PutUint32(p[9:9+4], math.Float32bits(latitude))
	binary.LittleEndian.PutUint32(p[13:13+4], math.Float32bits(longitude))
	binary.LittleEndian.PutUint32(p[17:17+4], math.Float32bits(altitudeMSL))
	binary.LittleEndian.PutUint32(p[21:21+4], math.Float32bits(altitudeAGL))
	binary.LittleEndian.PutUint32(p[25:25+4], math.Float32bits(-999)) // terrain elevation
	binary.LittleEndian.PutUint32(p[29:29+4], math.Float32bits(-999)) // pressure altitude
	binary.LittleEndian.PutUint32(p[33:33+4], math.Float32bits(originLatitude))
	binary.LittleEndian.PutUint32(p[37:37+4], math.Float32bits(originLongitude))
	if _, err := t.conn.WriteTo(p, &udp49002BroadcastAddr); err != nil {
		return err
	}
	return nil
}

// createBECNPacket creates a Xplane BECN packet. This is used to announce the presence of Xplane on the LAN.
// It is required for the AvPlan on the iOS to capture our position.
//
// The BEACON message uses IP multicast.
// In order to subscribe to X-Plane's BEACON, you must join the multicast
// group 239.255.1.1 and listen on port 49707.
// Once you are receiving the BEACON messages from X-Plane,
// the struct must be interpreted as follows:
//
// 5-character MESSAGE PROLOGUE which indicates the
// type of the following struct as BECN\0
// struct becn_struct
//
//	{
//	 	uchar beacon_major_version;	// 1 at the time of X-Plane 10.40
//	 	uchar beacon_minor_version;	// 1 at the time of X-Plane 10.40
//	 	xint application_host_id;		// 1 for X-Plane, 2 for PlaneMaker
//	 	xint version_number;		// 104103 for X-Plane 10.41r3
//	 	uint role;					// 1 for master, 2 for extern visual, 3 for IOS
//	 	ushort port;				// port number X-Plane is listening on, 49000 by default
//	 	xchr	computer_name[500];	// the hostname of the computer, e.g. “Joe’s Macbook”
//	};
func createBECNPacket(hostname string, port uint16) []byte {
	packet := make([]byte, 21+2+1+len(hostname))
	copy(packet[:4], []byte("BECN"))                       // packet id
	packet[4] = 0x00                                       // null byte
	packet[5] = 1                                          // beacon_major_version - 1 at the time of X-Plane 10.40
	packet[6] = 2                                          // beacon_minor_version - 1 at the time of X-Plane 10.40
	binary.LittleEndian.PutUint32(packet[7:7+4], 1)        // application host id - 1 for xplane
	binary.LittleEndian.PutUint32(packet[11:11+4], 114100) // version_number - 11.41r0
	binary.LittleEndian.PutUint32(packet[15:15+4], 1)      // role - 1 for master, 2 for extern visual, 3 for IOS
	binary.LittleEndian.PutUint16(packet[19:19+2], port)
	n := 21
	n += copy(packet[n:len(packet)-3], []byte(hostname))
	packet[n] = 0x00 // null byte
	n++
	binary.LittleEndian.PutUint16(packet[n:n+2], 49010) // port number??? not sure what this is for
	return packet
}

// func decodeBECNPacket(data []byte) (hostname string, port uint16, err error) {
// 	// uchar[5]	BECN0x00
// 	// uchar beacon_major_version;	// 1 at the time of X-Plane 10.40
// 	// uchar beacon_minor_version;	// 1 at the time of X-Plane 10.40
// 	// xint application_host_id;		// 1 for X-Plane, 2 for PlaneMaker
// 	// xint version_number;		// 104103 for X-Plane 10.41r3
// 	// uint role;					// 1 for master, 2 for extern visual, 3 for IOS
// 	// ushort port;				// port number X-Plane is listening on, 49000 by default
// 	// xchr	computer_name[500];	// the hostname of the computer, e.g. “Joe’s Macbook”
// 	if len(data) < 21+2+1+1+1 {
// 		return "", 0, ErrInvalidPacketLen
// 	}

// 	if !bytes.Equal(data[:4], []byte("BECN")) || data[4] != 0x00 {
// 		fmt.Println("Packet type not implemented.")
// 		fmt.Printf("  Header: %s\n", data[:4])
// 		fmt.Printf("  Data: %x\n", data[4:])
// 		return "", 0, ErrInvalidPacket
// 	}

// 	port = binary.LittleEndian.Uint16(data[19 : 19+2])

// 	endName := len(data) - 2 - 1
// 	if endName < 21 || data[endName] != 0 {
// 		return "", 0, ErrInvalidPacket
// 	}
// 	hostname = string(data[21:endName])
// 	return hostname, port, nil
// }

func (t *XPlane12) SendPacketBECN(hostname string) error {
	msg := createBECNPacket(hostname, 49000) // hard coded port number
	_, err := t.conn49707.Write(msg)
	return err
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
			if h.shutdown {
				return nil
			}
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
		case varAircraftRadioCom1.id:
			previous := h.aircraftRadio.Com1ActiveFreq
			v := strconv.FormatFloat(float64(value)/100, 'f', 2, 32)
			h.aircraftRadio.Com1ActiveFreq = v
			if previous != h.aircraftRadio.Com1ActiveFreq {
				h.notification.notify("RADIO")
			}
		case varAircraftRadioCom2.id:
			previous := h.aircraftRadio.Com2ActiveFreq
			v := strconv.FormatFloat(float64(value)/100, 'f', 2, 32)
			h.aircraftRadio.Com2ActiveFreq = v
			if previous != h.aircraftRadio.Com2ActiveFreq {
				h.notification.notify("RADIO")
			}
		case varAircraftRadioNav1.id:
			previous := h.aircraftRadio.Nav1ActiveFreq
			v := strconv.FormatFloat(float64(value)/100, 'f', 2, 32)
			h.aircraftRadio.Nav1ActiveFreq = v
			if previous != h.aircraftRadio.Nav1ActiveFreq {
				h.notification.notify("RADIO")
			}

		case varAircraftRadioNav2.id:
			previous := h.aircraftRadio.Nav2ActiveFreq
			v := strconv.FormatFloat(float64(value)/100, 'f', 2, 32)
			h.aircraftRadio.Nav2ActiveFreq = v
			if previous != h.aircraftRadio.Nav2ActiveFreq {
				h.notification.notify("RADIO")
			}
		case varAircraftRadioCom1Standby.id:
			previous := h.aircraftRadio.Com1StandbyFreq
			v := strconv.FormatFloat(float64(value)/100, 'f', 2, 32)
			h.aircraftRadio.Com1StandbyFreq = v
			if previous != h.aircraftRadio.Com1StandbyFreq {
				h.notification.notify("RADIO")
			}
		case varAircraftRadioCom2Standby.id:
			previous := h.aircraftRadio.Com2StandbyFreq
			v := strconv.FormatFloat(float64(value)/100, 'f', 2, 32)
			h.aircraftRadio.Com2StandbyFreq = v
			if previous != h.aircraftRadio.Com2StandbyFreq {
				h.notification.notify("RADIO")
			}
		case varAircraftRadioNav1Standby.id:
			previous := h.aircraftRadio.Nav1StandbyFreq
			v := strconv.FormatFloat(float64(value)/100, 'f', 2, 32)
			h.aircraftRadio.Nav1StandbyFreq = v
			if previous != h.aircraftRadio.Nav1StandbyFreq {
				h.notification.notify("RADIO")
			}

		case varAircraftRadioNav2Standby.id:
			previous := h.aircraftRadio.Nav2StandbyFreq
			v := strconv.FormatFloat(float64(value)/100, 'f', 2, 32)
			h.aircraftRadio.Nav2StandbyFreq = v
			if previous != h.aircraftRadio.Nav2StandbyFreq {
				h.notification.notify("RADIO")
			}

		default:
			slog.Error("received unknown RREF packet", "id", id, "value", value)
		}
	}
}
