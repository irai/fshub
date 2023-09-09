package lan

import (
	"net"
)

type ADSB struct {
	conn *net.UDPConn
}

type ADSBMessage struct {
	ICAO24    string
	CallSign  string
	Latitude  float64
	Longitude float64
	Heading   int
	Altitude  int
	IAS       int
}

func (m ADSBMessage) IsComplete() bool {
	switch {
	case
		m.Latitude == 0,
		m.Longitude == 0,
		m.Altitude == 0,
		m.Heading == 0:
		return false
	}
	return true
}

func NewADSB() (*ADSB, error) {
	addr, err := net.ResolveUDPAddr("udp", "255.255.255.255:49002")
	if err != nil {
		return nil, err
	}

	conn, err := net.DialUDP("udp", nil, addr)
	if err != nil {
		return nil, err
	}

	return &ADSB{
		conn: conn,
	}, nil
}

// SendADSBMessage broadcast a ADS-B message on the LAN.
// The message format is:
//
// MSG,1,1,,<ICAO24>,<CALLSIGN>,,<LATITUDE>,<LONGITUDE>,,<ALTITUDE>,,,,,,,,,
//
//	MSG: Message identifier indicating a position report message.
//	1,1: Message subtype and format code (typically set to 1 for ADS-B position reports).
//	ICAO24: 24-bit ICAO aircraft address (hexadecimal representation).
//	CALLSIGN: Aircraft call sign.
//	LATITUDE: Aircraft latitude (decimal degrees).
//	LONGITUDE: Aircraft longitude (decimal degrees).
//	ALTITUDE: Aircraft altitude (feet).
//	The other fields in the message format, represented by the comma-separated empty values (,),
//	are optional and can be used for additional information such as velocity, heading, and time.
func (t *ADSB) SendADSBMessage(icao24, callSign string, latitude, longitude float64, altitude int) error {

	panic("not implemented")

}

func (t *ADSB) Close() error {
	return t.conn.Close()
}
