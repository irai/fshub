package xplane

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"log/slog"
	"math"
	"net"
	"strconv"
	"time"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/simconnect"
)

const localUDPPort = 49002
const xplaneUDPPort = 49000

var udp49000BroadcastAddr = net.UDPAddr{IP: net.IPv4(255, 255, 255, 255), Port: xplaneUDPPort}
var udp49002BroadcastAddr = net.UDPAddr{IP: net.IPv4(255, 255, 255, 255), Port: 49002}

var (
	xplaneCMND = []byte{'C', 'M', 'N', 'D', 0x00}
	xplaneRREF = []byte{'R', 'R', 'E', 'F', 0x00}
	xplaneDREF = []byte{'D', 'R', 'E', 'F', 0x00}
	xplaneDATA = []byte{'D', 'A', 'T', 'A', 0x00}
	xplaneDSEL = []byte{'D', 'S', 'E', 'L', 0x00}
	xplaneISE4 = []byte{'I', 'S', 'E', '4', 0x00}
)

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

type dataPacket []byte

func (c dataPacket) String() string {
	return fmt.Sprintf("type %d, f1 %f, f2 %f, f3 %f, f4 %f, f5 %f, f6 %f, f7 %f, f8 %f", c.Type(), c.Float32_1(), c.Float32_2(), c.Float32_3(), c.Float32_4(), c.Float32_5(), c.Float32_6(), c.Float32_7(), c.Float32_8())
}

func (c dataPacket) Type() uint32 { return simconnect.ToUint32(c[0 : 0+4]) }
func (c dataPacket) Float32_1() float32 {
	return math.Float32frombits(simconnect.ToUint32(c[4 : 4+4]))
}
func (c dataPacket) Float32_2() float32 {
	return math.Float32frombits(simconnect.ToUint32(c[8 : 8+4]))
}
func (c dataPacket) Float32_3() float32 {
	return math.Float32frombits(simconnect.ToUint32(c[12 : 12+4]))
}
func (c dataPacket) Float32_4() float32 {
	return math.Float32frombits(simconnect.ToUint32(c[16 : 16+4]))
}
func (c dataPacket) Float32_5() float32 {
	return math.Float32frombits(simconnect.ToUint32(c[20 : 20+4]))
}
func (c dataPacket) Float32_6() float32 {
	return math.Float32frombits(simconnect.ToUint32(c[24 : 24+4]))
}
func (c dataPacket) Float32_7() float32 {
	return math.Float32frombits(simconnect.ToUint32(c[28 : 28+4]))
}
func (c dataPacket) Float32_8() float32 {
	return math.Float32frombits(simconnect.ToUint32(c[32 : 32+4]))
}

// probeDataref is the dataref XplaneIsRunning asks for. Only X-Plane
// itself reports a version above zero: fshub's X-Plane UDP facade
// (panels/adapters/xplaneudp) answers RREF too, with 0 for datarefs it
// doesn't serve. Taking any RREF reply as X-Plane made the gateway find its
// own facade every few seconds and restart the demo aircraft (2026-11-28).
const probeDataref = "sim/version/xplane_internal_version"

// probeID is the RREF index of the probe. It is far from the ids a
// connection uses, so a stale stream from an earlier run can't pass for it.
const probeID = int32(0x7e570001)

// XplaneIsRunning reports whether X-Plane answers on UDP 49000 with its
// version.
func XplaneIsRunning() bool {
	var err error

	h := &XPlane12{}
	h.notification = fs.NewNotification()

	h.conn, err = net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(0, 0, 0, 0), Port: localUDPPort})
	if err != nil {
		return false
	}
	defer h.conn.Close()

	id := probeID
	h.sendRREF(20, id, probeDataref)

	defer func() {
		h.sendRREF(0, id, probeDataref) // force stop sending
		h.sendRREF(0, id, probeDataref) // force stop sending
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
		if n > 0 && bytes.Equal(buffer[:4], xplaneRREF[:4]) && probeVersion(buffer[:n], id) > 0 {
			return true
		}
	}
	return false
}

// probeVersion returns the value for index id in an RREF reply ("RREF,"
// then index and float32 pairs), or 0 if the reply doesn't carry it.
func probeVersion(b []byte, id int32) float32 {
	for i := 5; i+8 <= len(b); i += 8 {
		if int32(binary.LittleEndian.Uint32(b[i:])) == id {
			return math.Float32frombits(binary.LittleEndian.Uint32(b[i+4:]))
		}
	}
	return 0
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
