package lan

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"net"
)

// Xplane type provides an emulation of Xplane UDP messages on the LAN. It is
// useful to enable "live" tracking of flight simulator flights using EFBs such as Avplan.
// see: https://xppython3.readthedocs.io/en/latest/development/udp/index.html
type Xplane struct {
	conn49000 *net.UDPConn
	conn49002 *net.UDPConn //
}

func NewXplane() (*Xplane, error) {
	addr, err := net.ResolveUDPAddr("udp", "255.255.255.255:49000")
	if err != nil {
		return nil, err
	}
	xplane := Xplane{}
	xplane.conn49000, err = net.DialUDP("udp", nil, addr)
	if err != nil {
		return nil, err
	}

	addr, err = net.ResolveUDPAddr("udp", "255.255.255.255:49002")
	if err != nil {
		return nil, err
	}

	xplane.conn49002, err = net.DialUDP("udp", nil, addr)
	if err != nil {
		return nil, err
	}

	return &xplane, nil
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

func (t *Xplane) SendRPOSResponse(latitude, longitude, elevationMSL float64, elevationAGL, pitch, trueHeading, airspeed float32) error {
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
	_, err := t.conn49000.Write(packet)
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

func createDataPacket20(latitude, longitude, altitudeMSL, altitudeAGL float32) []byte {
	packet := make([]byte, 41)
	copy(packet[:4], []byte("DATA"))
	packet[4] = 0x2a                                 // packet marker
	binary.LittleEndian.PutUint32(packet[5:5+4], 20) // packet type - index in Xplane
	binary.LittleEndian.PutUint32(packet[9:9+4], math.Float32bits(latitude))
	binary.LittleEndian.PutUint32(packet[13:13+4], math.Float32bits(longitude))
	binary.LittleEndian.PutUint32(packet[17:17+4], math.Float32bits(altitudeMSL))
	binary.LittleEndian.PutUint32(packet[21:21+4], math.Float32bits(altitudeAGL))
	for i := 25; i < 41; i++ {
		packet[i] = '0'
	}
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
func (t *Xplane) SendDataPacket20(latitude, longitude, altitudeMSL, altitudeAGL float32) error {
	msg := createDataPacket20(latitude, longitude, altitudeMSL, altitudeAGL)
	_, err := t.conn49002.Write(msg)
	if err != nil {
		return err
	}

	return nil
}

// SendDataPacket17 sends a Xplane data packet 17 on the LAN. Data packet 17 contains
// pitch, roll, heading true and heading mag.
func (t *Xplane) SendDataPacket17(pitch, roll, heading, heading2 float32) error {
	msg := createDataPacket17(pitch, roll, heading, heading2)
	_, err := t.conn49002.Write(msg)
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

func (t *Xplane) SendXGPS(latitude, longitude, ias, altitudeMSL float64) error {
	// msg := fmt.Sprintf("XGPS2,%.4f,%.4f,%.1f,%.1f,%.1f", float32(longitude), float32(latitude), float32(ias), float32(altitudeMSL), 0.0)
	msg := createXGPSPacket(latitude, longitude, ias, altitudeMSL)
	_, err := t.conn49002.Write([]byte(msg))
	if err != nil {
		return err
	}

	return nil
}
