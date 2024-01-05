package fs

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"net"
	"os"
	"strconv"
)

// XPlane12 type provides an emulation of XPlane12 UDP messages on the LAN. It is
// useful to enable "live" tracking of flight simulator flights using EFBs such as Avplan.
// see: https://xppython3.readthedocs.io/en/latest/development/udp/index.html

var xplaneCMND = []byte{'C', 'M', 'N', 'D', 0x00}
var xplaneRREF = []byte{'R', 'R', 'E', 'F', 0x00}
var xplaneDATA = []byte{'D', 'A', 'T', 'A', 0x00}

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

func (c cmdDataPacket) Type() uint32 { return binary.LittleEndian.Uint32(c[0 : 0+4]) }
func (c cmdDataPacket) Float32_1() float32 {
	return math.Float32frombits(binary.LittleEndian.Uint32(c[4 : 4+4]))
}
func (c cmdDataPacket) Float32_2() float32 {
	return math.Float32frombits(binary.LittleEndian.Uint32(c[8 : 8+4]))
}
func (c cmdDataPacket) Float32_3() float32 {
	return math.Float32frombits(binary.LittleEndian.Uint32(c[12 : 12+4]))
}
func (c cmdDataPacket) Float32_4() float32 {
	return math.Float32frombits(binary.LittleEndian.Uint32(c[16 : 16+4]))
}
func (c cmdDataPacket) Float32_5() float32 {
	return math.Float32frombits(binary.LittleEndian.Uint32(c[20 : 20+4]))
}
func (c cmdDataPacket) Float32_6() float32 {
	return math.Float32frombits(binary.LittleEndian.Uint32(c[24 : 24+4]))
}
func (c cmdDataPacket) Float32_7() float32 {
	return math.Float32frombits(binary.LittleEndian.Uint32(c[28 : 28+4]))
}
func (c cmdDataPacket) Float32_8() float32 {
	return math.Float32frombits(binary.LittleEndian.Uint32(c[32 : 32+4]))
}

func (c cmdDataPacket) SetType(f uint32) {
	binary.LittleEndian.PutUint32(c[:4], f)
}

func (c cmdDataPacket) SetFloat32_1(f float32) {
	binary.LittleEndian.PutUint32(c[4:4+4], math.Float32bits(f))
}
func (c cmdDataPacket) SetFloat32_2(f float32) {
	binary.LittleEndian.PutUint32(c[8:8+4], math.Float32bits(f))
}
func (c cmdDataPacket) SetFloat32_3(f float32) {
	binary.LittleEndian.PutUint32(c[12:12+4], math.Float32bits(f))
}
func (c cmdDataPacket) SetFloat32_4(f float32) {
	binary.LittleEndian.PutUint32(c[16:16+4], math.Float32bits(f))
}
func (c cmdDataPacket) SetFloat32_5(f float32) {
	binary.LittleEndian.PutUint32(c[20:20+4], math.Float32bits(f))
}
func (c cmdDataPacket) SetFloat32_6(f float32) {
	binary.LittleEndian.PutUint32(c[24:24+4], math.Float32bits(f))
}
func (c cmdDataPacket) SetFloat32_7(f float32) {
	binary.LittleEndian.PutUint32(c[28:28+4], math.Float32bits(f))
}
func (c cmdDataPacket) SetFloat32_8(f float32) {
	binary.LittleEndian.PutUint32(c[32:32+4], math.Float32bits(f))
}

// XplaneRPOSResponse is holds an Xplane Request Aircraft Position response (RPOS).
type XplaneRPOSResponse struct {
	Latitude      float64
	Longitude     float64
	ElevMSLMeters float64
	ElevAGLMeters float32
	PitchDegrees  float32
	TrueHeading   float32
	RollDegrees   float32
	SpeedX        float32
	SpeedY        float32
	SpeedZ        float32
	RollRate      float32
	PitchRate     float32
	YawRate       float32
}

func decodeXplaneRPOSResponse(packet []byte) XplaneRPOSResponse {
	if len(packet) != 69 {
		fmt.Println("Invalid packet size. Expected 69 bytes.")
		return XplaneRPOSResponse{}
	}

	header := string(packet[:4])
	if header != "RPOS" {
		fmt.Println("Invalid packet header. Expected 'RPOS'.")
		return XplaneRPOSResponse{}
	}

	rpos := XplaneRPOSResponse{
		// note longitude and latitude are reversed in the packet
		Longitude:     math.Float64frombits(binary.LittleEndian.Uint64(packet[5:13])),
		Latitude:      math.Float64frombits(binary.LittleEndian.Uint64(packet[13:21])),
		ElevMSLMeters: math.Float64frombits(binary.LittleEndian.Uint64(packet[21:29])),
		ElevAGLMeters: math.Float32frombits(binary.LittleEndian.Uint32(packet[29:33])),
		PitchDegrees:  math.Float32frombits(binary.LittleEndian.Uint32(packet[33:37])),
		TrueHeading:   math.Float32frombits(binary.LittleEndian.Uint32(packet[37:41])),
		RollDegrees:   math.Float32frombits(binary.LittleEndian.Uint32(packet[41:45])),
		SpeedX:        math.Float32frombits(binary.LittleEndian.Uint32(packet[45:49])),
		SpeedY:        math.Float32frombits(binary.LittleEndian.Uint32(packet[49:53])),
		SpeedZ:        math.Float32frombits(binary.LittleEndian.Uint32(packet[53:57])),
		RollRate:      math.Float32frombits(binary.LittleEndian.Uint32(packet[57:61])),
		PitchRate:     math.Float32frombits(binary.LittleEndian.Uint32(packet[61:65])),
		YawRate:       math.Float32frombits(binary.LittleEndian.Uint32(packet[65:69])),
	}

	return rpos
}

// createRPOSPacket returns a XPlane RPOS packet in legacy format.
// TODO: Fix me - not working for IoS
// 69 bytes:
// see: https://forums.x-plane.org/index.php?/forums/topic/234122-udp-formatting-rpos/
//
//	https://xppython3.readthedocs.io/en/beta/development/udp/rpos.html
func createRPOSPacket(rpos XplaneRPOSResponse) []byte {
	packet := make([]byte, 69)
	copy(packet[:4], []byte("RPOS"))
	packet[4] = '4'

	// Write double values (8 bytes) in little-endian format
	binary.LittleEndian.PutUint64(packet[5:13], math.Float64bits(rpos.Longitude))
	binary.LittleEndian.PutUint64(packet[13:21], math.Float64bits(rpos.Latitude))
	binary.LittleEndian.PutUint64(packet[21:29], math.Float64bits(rpos.ElevMSLMeters))

	// Write float values (4 bytes) in little-endian format
	binary.LittleEndian.PutUint32(packet[29:33], math.Float32bits(rpos.ElevAGLMeters))
	binary.LittleEndian.PutUint32(packet[33:37], math.Float32bits(rpos.PitchDegrees))
	binary.LittleEndian.PutUint32(packet[37:41], math.Float32bits(rpos.TrueHeading))
	binary.LittleEndian.PutUint32(packet[41:45], math.Float32bits(rpos.RollDegrees))
	binary.LittleEndian.PutUint32(packet[45:49], math.Float32bits(rpos.SpeedX))
	binary.LittleEndian.PutUint32(packet[49:53], math.Float32bits(rpos.SpeedY))
	binary.LittleEndian.PutUint32(packet[53:57], math.Float32bits(rpos.SpeedZ))
	binary.LittleEndian.PutUint32(packet[57:61], math.Float32bits(rpos.RollRate))
	binary.LittleEndian.PutUint32(packet[61:65], math.Float32bits(rpos.PitchRate))
	binary.LittleEndian.PutUint32(packet[65:69], math.Float32bits(rpos.YawRate))

	return packet
}

func (t *XPlane12) SendRPOSResponse(latitude, longitude, elevationMSL float64, elevationAGL, pitch, trueHeading, airspeed float32) error {
	msg := XplaneRPOSResponse{
		Latitude:      latitude,
		Longitude:     longitude,
		ElevMSLMeters: elevationMSL,
		ElevAGLMeters: elevationAGL,
		PitchDegrees:  pitch,
		TrueHeading:   trueHeading,
		RollDegrees:   airspeed,
	}
	packet := createRPOSPacket(msg)
	_, err := t.conn.WriteTo(packet, &udp49002BroadcastAddr)
	if err != nil {
		return err
	}
	return nil
}

// decodeDataMessage returns the fields for a Xplane data message
// The values will always be 8 floats 32bits.
// see https://www.x-plane.com/kb/data-set-output-table/
func decodeXplaneDataPacket(data []byte) map[string]float32 {
	if !bytes.Equal(data[:4], []byte("DATA")) {
		fmt.Println("Packet type not implemented.")
		fmt.Println("  Header:", data[:4])
		fmt.Println("  Data:", data[5:])
		return nil
	}

	message := data[5:]
	values := make(map[string]float32)
	const typelen = 4
	messageType := binary.LittleEndian.Uint32(message[0:typelen])
	message = message[typelen:]

	dataFLOATS := make([]float32, 8)
	for i := 0; i < 8; i++ {
		dataFLOATS[i] = math.Float32frombits(binary.LittleEndian.Uint32(message[i*typelen : (i+1)*typelen]))
	}

	switch messageType {
	case 3:
		values["speed"] = dataFLOATS[0]
	case 17:
		values["pitch"] = dataFLOATS[0]
		values["roll"] = dataFLOATS[1]
		values["heading true"] = dataFLOATS[2]
		values["heading mag"] = dataFLOATS[3]
	case 20:
		values["latitude"] = dataFLOATS[0]
		values["longitude"] = dataFLOATS[1]
		values["altitude MSL"] = dataFLOATS[2]
		values["altitude AGL"] = dataFLOATS[3]
		values["altitude 2"] = dataFLOATS[4]
		values["altitude 3"] = dataFLOATS[5]
	default:
		fmt.Println("Type", messageType, "not implemented:", dataFLOATS)
	}

	return values
}

func createDataPacket20(latitude, longitude, altitudeMSL, altitudeAGL, originLatitude, originLongitude float32) []byte {
	packet := newXPlaneUDPPacket(xplaneDATA, 5+cmdDataPacketLen)
	copy(packet[:4], []byte("DATA"))
	// packet[4] = 0x2a                                 // packet marker
	p := cmdDataPacket(packet.Data())
	p.SetType(20)                   // packet type - index in Xplane
	p.SetFloat32_1(latitude)        // latitude
	p.SetFloat32_2(longitude)       // longitude
	p.SetFloat32_3(altitudeMSL)     // altitude MSL
	p.SetFloat32_4(altitudeAGL)     // altitude AGL
	p.SetFloat32_5(-999)            // terrain elevation
	p.SetFloat32_6(-999)            // pressure altitude
	p.SetFloat32_7(originLatitude)  // origin latitude
	p.SetFloat32_8(originLongitude) // origin longitude
	return packet
}

func createDataPacket17(pitch, roll, headingTrue, headingMag float32) []byte {
	packet := make([]byte, 41)
	copy(packet[:4], []byte("DATA"))
	packet[4] = 0x2a                                 // packet marker
	binary.LittleEndian.PutUint32(packet[5:5+4], 17) // packet type - index in Xplane
	binary.LittleEndian.PutUint32(packet[9:9+4], math.Float32bits(pitch))
	binary.LittleEndian.PutUint32(packet[13:13+4], math.Float32bits(roll))
	binary.LittleEndian.PutUint32(packet[17:17+4], math.Float32bits(headingTrue))
	binary.LittleEndian.PutUint32(packet[21:21+4], math.Float32bits(headingMag))
	for i := 25; i < 41; i++ {
		packet[i] = '0'
	}
	return packet
}

// SendDataPacket20 sends a Xplane data packet 20 on the LAN. Data packet 20 contains
// latitude, longitude, altitude MSL and altitude AGL.
func (t *XPlane12) SendDataPacket20(latitude, longitude, altitudeMSL, altitudeAGL, originLatitude, originLongitude float32) error {
	msg := createDataPacket20(latitude, longitude, altitudeMSL, altitudeAGL, originLatitude, originLongitude)
	_, err := t.conn.Write(msg)
	if err != nil {
		return err
	}

	return nil
}

// SendDataPacket17 sends a Xplane data packet 17 on the LAN. Data packet 17 contains
// pitch, roll, heading true and heading mag.
func (t *XPlane12) SendDataPacket17(pitch, roll, heading, heading2 float32) error {
	msg := createDataPacket17(pitch, roll, heading, heading2)
	_, err := t.conn.Write(msg)
	if err != nil {
		return err
	}

	return nil
}

func decodeXGPSPacket(b []byte) (latitude, longitude, ias, altitudeMSL float64, err error) {
	var discard float64
	n, err := fmt.Sscanf(string(b), "XGPS2,%f,%f,%f,%f,%f", &longitude, &latitude, &ias, &altitudeMSL, &discard)
	if n != 5 {
		err = fmt.Errorf("invalid parameter %d", n)
	}
	fmt.Println("msg", string(b), latitude, longitude, ias, altitudeMSL)
	return
}

func createXGPSPacket(latitude, longitude, ias, altitudeMSL float64) []byte {
	return []byte(fmt.Sprintf("XGPS2,%.4f,%.4f,%.1f,%.1f,%.1f", float32(longitude), float32(latitude), float32(ias), float32(altitudeMSL), 0.0))
}

func (t *XPlane12) SendXGPS(latitude, longitude, ias, altitudeMSL float64) error {
	// msg := fmt.Sprintf("XGPS2,%.4f,%.4f,%.1f,%.1f,%.1f", float32(longitude), float32(latitude), float32(ias), float32(altitudeMSL), 0.0)
	msg := createXGPSPacket(latitude, longitude, ias, altitudeMSL)
	_, err := t.conn.Write([]byte(msg))
	if err != nil {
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

func decodeBECNPacket(data []byte) (hostname string, port uint16, err error) {
	// uchar[5]	BECN0x00
	// uchar beacon_major_version;	// 1 at the time of X-Plane 10.40
	// uchar beacon_minor_version;	// 1 at the time of X-Plane 10.40
	// xint application_host_id;		// 1 for X-Plane, 2 for PlaneMaker
	// xint version_number;		// 104103 for X-Plane 10.41r3
	// uint role;					// 1 for master, 2 for extern visual, 3 for IOS
	// ushort port;				// port number X-Plane is listening on, 49000 by default
	// xchr	computer_name[500];	// the hostname of the computer, e.g. “Joe’s Macbook”
	if len(data) < 21+2+1+1+1 {
		return "", 0, ErrInvalidPacketLen
	}

	if !bytes.Equal(data[:4], []byte("BECN")) || data[4] != 0x00 {
		fmt.Println("Packet type not implemented.")
		fmt.Printf("  Header: %s\n", data[:4])
		fmt.Printf("  Data: %x\n", data[4:])
		return "", 0, ErrInvalidPacket
	}

	port = binary.LittleEndian.Uint16(data[19 : 19+2])

	endName := len(data) - 2 - 1
	if endName < 21 || data[endName] != 0 {
		return "", 0, ErrInvalidPacket
	}
	hostname = string(data[21:endName])
	return hostname, port, nil
}

func (t *XPlane12) SendPacketBECN(hostname string) error {
	msg := createBECNPacket(hostname, 49000) // hard coded port number
	_, err := t.conn49707.Write(msg)
	return err
}

const cmdISE4PacketLen = 32

var cmdISE4 = []byte{'I', 'S', 'E', '4', 0x00}

type cmdISE4Packet []byte

func (c cmdISE4Packet) SetIndex(index uint32)    { binary.LittleEndian.PutUint32(c[:4], index) }
func (c cmdISE4Packet) SetIP(ip net.IP)          { copy(c[4:4+16], ip.To4().String()) }
func (c cmdISE4Packet) SetPort(port uint16)      { copy(c[20:20+8], strconv.Itoa(int(port))) }
func (c cmdISE4Packet) SetEnableIP(value uint32) { binary.LittleEndian.PutUint32(c[28:28+4], value) }

func createISE4Packet(addr net.UDPAddr) xplaneUDPPacket {
	packet := newXPlaneUDPPacket(cmdISE4, cmdISE4PacketLen)
	p := cmdISE4Packet(packet.Data())
	p.SetIndex(64) // udp data
	p.SetIP(addr.IP)
	p.SetPort(uint16(addr.Port))
	p.SetEnableIP(1) // 1 - enable, 0 - disable
	return packet
}

// const cmdISE6PacketLen = 80

// type cmdISE6Packet []byte

var cmdDSEL = []byte{'D', 'S', 'E', 'L', 0x00}

// func (c cmdISE6Packet) SetIndex(index uint32) { binary.LittleEndian.PutUint32(c[:4], index) }
// func (c cmdISE6Packet) SetIP(ip net.IP)       { copy(c[4:4+65], ip.To16().String()) }
// func (c cmdISE6Packet) SetPort(port uint16)   { copy(c[69:69+6], strconv.Itoa(int(port))) }
// func (c cmdISE6Packet) SetUseIP(value uint32) { binary.LittleEndian.PutUint32(c[76:76+4], value) }

func createDSELPacket(values []int) xplaneUDPPacket {
	packet := newXPlaneUDPPacket(cmdDSEL, len(values)*4)
	dst := packet[5:]
	for i := 0; i < len(values); i++ {
		binary.LittleEndian.PutUint32(dst[i*4:i*4+4], uint32(values[i]))
	}
	return packet
}
