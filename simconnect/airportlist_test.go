package simconnect

import (
	"encoding/binary"
	"math"
	"testing"
)

// airportListMsg builds a RECV_AIRPORT_LIST packet with identLen-character
// idents and extra empty entry slots at the end.
func airportListMsg(identLen, extra int, ids ...string) Message {
	return facilityListMsg(identLen, 0, extra, ids...)
}

// facilityListMsg is airportListMsg with tail bytes after each entry (4 for
// a waypoint's magnetic variation).
func facilityListMsg(identLen, tail, extra int, ids ...string) Message {
	size := identLen + 3 + 24 + tail
	m := make([]byte, 28+(len(ids)+extra)*size)
	binary.LittleEndian.PutUint32(m[0:], uint32(len(m)))
	binary.LittleEndian.PutUint32(m[8:], uint32(RECV_AIRPORT_LIST))
	binary.LittleEndian.PutUint32(m[12:], 7) // request id
	binary.LittleEndian.PutUint32(m[16:], uint32(len(ids)))
	binary.LittleEndian.PutUint32(m[20:], 1) // entry number
	binary.LittleEndian.PutUint32(m[24:], 3) // out of
	for i, id := range ids {
		e := m[28+i*size:]
		copy(e, id)
		copy(e[identLen:], "YM")
		binary.LittleEndian.PutUint64(e[identLen+3:], math.Float64bits(-33.40944))
		binary.LittleEndian.PutUint64(e[identLen+11:], math.Float64bits(149.65194))
		binary.LittleEndian.PutUint64(e[identLen+19:], math.Float64bits(735.7))
	}
	return m
}

// TestToRecvAirportList: MSFS 2024 (SunRise) entries are 36 bytes with a
// 9-character ident, and it was seen sending room for one entry more than
// the count; older protocols use 33 bytes.
func TestToRecvAirportList(t *testing.T) {
	for _, tc := range []struct {
		name            string
		identLen, extra int
	}{{"SunRise", 9, 1}, {"SunRise exact", 9, 0}, {"KittyHawk", 6, 0}} {
		l, err := airportListMsg(tc.identLen, tc.extra, "YBTH", "YSSY").ToRecvAirportList()
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if l.RequestID != 7 || l.EntryNumber != 1 || l.OutOf != 3 || len(l.Airports) != 2 {
			t.Fatalf("%s: %+v", tc.name, l)
		}
		a := l.Airports[0]
		if a.Ident != "YBTH" || a.Region != "YM" || a.Lat != -33.40944 || a.Lon != 149.65194 || a.AltitudeM != 735.7 || l.Airports[1].Ident != "YSSY" {
			t.Fatalf("%s: %+v", tc.name, l.Airports)
		}
	}
	short := airportListMsg(9, 0, "YBTH")
	binary.LittleEndian.PutUint32(short[16:], 5)
	if _, err := short.ToRecvAirportList(); err == nil {
		t.Fatal("a count larger than the packet was accepted")
	}
}

// TestToRecvWaypointList: waypoint entries are airport entries with a
// 4-byte magnetic variation after them.
func TestToRecvWaypointList(t *testing.T) {
	for _, tc := range []struct {
		name            string
		identLen, extra int
	}{{"SunRise", 9, 1}, {"SunRise exact", 9, 0}, {"KittyHawk", 6, 0}} {
		m := facilityListMsg(tc.identLen, 4, tc.extra, "GORPU", "DAMID")
		l, err := m.ToRecvWaypointList()
		if err != nil {
			t.Fatalf("%s: %v", tc.name, err)
		}
		if len(l.Airports) != 2 || l.Airports[0].Ident != "GORPU" || l.Airports[1].Ident != "DAMID" ||
			l.Airports[0].Region != "YM" || l.Airports[1].Lat != -33.40944 || l.Airports[1].Lon != 149.65194 {
			t.Fatalf("%s: %+v", tc.name, l.Airports)
		}
	}
}

// TestToRecvNavaidLists: NDB entries are waypoint entries with a frequency,
// VOR entries NDB entries with flags and an ILS's parts after them.
func TestToRecvNavaidLists(t *testing.T) {
	for _, tc := range []struct {
		name            string
		identLen, extra int
	}{{"SunRise", 9, 1}, {"SunRise exact", 9, 0}, {"KittyHawk", 6, 0}} {
		for _, vor := range []bool{false, true} {
			tail, decode := 8, Message.ToRecvNDBList
			if vor {
				tail, decode = 44, Message.ToRecvVORList
			}
			m := facilityListMsg(tc.identLen, tail, tc.extra, "XAA", "XBB")
			size := tc.identLen + 27 + tail
			for i := range 2 {
				e := m[28+i*size+tc.identLen+27:]
				binary.LittleEndian.PutUint32(e[4:], uint32(112300000+i))
				if vor {
					binary.LittleEndian.PutUint32(e[8:], VOR_LIST_HAS_NAV_SIGNAL|VOR_LIST_HAS_DME)
				}
			}
			l, err := decode(m)
			if err != nil || len(l.Airports) != 2 {
				t.Fatalf("%s vor %v: %v %+v", tc.name, vor, err, l)
			}
			b := l.Airports[1]
			if b.Ident != "XBB" || b.Lat != -33.40944 || b.AltitudeM != 735.7 || b.FreqHz != 112300001 || vor != (b.Flags == 9) {
				t.Errorf("%s vor %v: %+v", tc.name, vor, b)
			}
		}
	}
}
