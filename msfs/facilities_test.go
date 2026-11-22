package msfs

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/irai/fshub/simconnect"
)

// encodeFac packs values (by field name) in table order, as the simulator
// sends them.
func encodeFac(fields []facField, v map[string]any) []byte {
	var b []byte
	for _, f := range fields {
		buf := make([]byte, f.kind.size())
		switch f.kind {
		case fF64:
			x, _ := v[f.name].(float64)
			binary.LittleEndian.PutUint64(buf, math.Float64bits(x))
		case fF32:
			x, _ := v[f.name].(float64)
			binary.LittleEndian.PutUint32(buf, math.Float32bits(float32(x)))
		case fI32:
			x, _ := v[f.name].(int)
			binary.LittleEndian.PutUint32(buf, uint32(int32(x)))
		case fS8, fS32:
			s, _ := v[f.name].(string)
			copy(buf[:len(buf)-1], s)
		}
		b = append(b, buf...)
	}
	return b
}

// facMsg builds a RECV_FACILITY_DATA message.
func facMsg(req, id, parent uint32, typ simconnect.FacilityDataType, data []byte) simconnect.Message {
	m := make([]byte, 40+len(data))
	binary.LittleEndian.PutUint32(m[0:], uint32(len(m)))
	binary.LittleEndian.PutUint32(m[8:], uint32(simconnect.RECV_FACILITY_DATA))
	binary.LittleEndian.PutUint32(m[12:], req)
	binary.LittleEndian.PutUint32(m[16:], id)
	binary.LittleEndian.PutUint32(m[20:], parent)
	binary.LittleEndian.PutUint32(m[24:], uint32(typ))
	copy(m[40:], data)
	return m
}

func legData(typ int, fix string, lat, lon float64, extra map[string]any) []byte {
	v := map[string]any{"TYPE": typ, "FIX_ICAO": fix, "FIX_TYPE": int('W'), "FIX_LATITUDE": lat, "FIX_LONGITUDE": lon}
	for k, x := range extra {
		v[k] = x
	}
	return encodeFac(facLegFields, v)
}

func TestFacBuild(t *testing.T) {
	const req = 7
	msgs := []simconnect.Message{
		facMsg(req, 1, 0, simconnect.FACILITY_DATA_AIRPORT, encodeFac(facAirportFields, map[string]any{
			"LATITUDE": -33.0, "LONGITUDE": 151.0, "ALTITUDE": 30.48, "MAGVAR": 347.0, "NAME": "TEST FIELD", "ICAO": "YXMP"})),
		facMsg(req, 2, 1, simconnect.FACILITY_DATA_RUNWAY, encodeFac(facRunwayFields, map[string]any{
			"LATITUDE": -33.0, "LONGITUDE": 151.0, "HEADING": 160.0, "LENGTH": 2000.0,
			"PRIMARY_NUMBER": 16, "PRIMARY_DESIGNATOR": 2, "SECONDARY_NUMBER": 34, "SECONDARY_DESIGNATOR": 1})),
		facMsg(req, 3, 1, simconnect.FACILITY_DATA_APPROACH, encodeFac(facApproachFields, map[string]any{
			"TYPE": 10, "SUFFIX": int('Y'), "RUNWAY_NUMBER": 16, "RUNWAY_DESIGNATOR": 2, "HAS_LPV": 1})),
		facMsg(req, 4, 3, simconnect.FACILITY_DATA_APPROACH_TRANSITION, encodeFac(facNameFields, map[string]any{"NAME": "ALPHA"})),
		facMsg(req, 5, 4, simconnect.FACILITY_DATA_APPROACH_LEG, legData(15, "ALPHA", -32.8, 151.1, map[string]any{"IS_IAF": 1})),
		facMsg(req, 6, 4, simconnect.FACILITY_DATA_APPROACH_LEG, legData(18, "BRAVO", -32.9, 151.05, nil)),
		facMsg(req, 7, 3, simconnect.FACILITY_DATA_FINAL_APPROACH_LEG, legData(15, "BRAVO", -32.9, 151.05, map[string]any{"IS_IF": 1})),
		facMsg(req, 8, 3, simconnect.FACILITY_DATA_FINAL_APPROACH_LEG, legData(18, "CHAR", -32.95, 151.02, map[string]any{
			"IS_FAF": 1, "APPROACH_ALT_DESC": 2, "ALTITUDE1": 609.6})),
		facMsg(req, 9, 3, simconnect.FACILITY_DATA_MISSED_APPROACH_LEG, legData(2, "", 0, 0, map[string]any{
			"COURSE": 160.0, "APPROACH_ALT_DESC": 2, "ALTITUDE1": 304.8})),
		facMsg(req, 10, 1, simconnect.FACILITY_DATA_DEPARTURE, encodeFac(facNameFields, map[string]any{"NAME": "XMP1"})),
		facMsg(req, 11, 10, simconnect.FACILITY_DATA_RUNWAY_TRANSITION, encodeFac(facRwyTransFields, map[string]any{"RUNWAY_NUMBER": 34, "RUNWAY_DESIGNATOR": 1})),
		facMsg(req, 12, 11, simconnect.FACILITY_DATA_APPROACH_LEG, legData(19, "", 0, 0, map[string]any{"COURSE": 340.0, "APPROACH_ALT_DESC": 2, "ALTITUDE1": 152.4})),
		facMsg(req, 13, 10, simconnect.FACILITY_DATA_ENROUTE_TRANSITION, encodeFac(facNameFields, map[string]any{"NAME": "DELTA"})),
		facMsg(req, 14, 13, simconnect.FACILITY_DATA_APPROACH_LEG, legData(18, "DELTA", -32.5, 151.0, nil)),
		facMsg(req, 15, 10, simconnect.FACILITY_DATA_APPROACH_LEG, legData(7, "ECHO", -32.7, 151.0, map[string]any{"ROUTE_DISTANCE": 3704.0})),
	}
	b := newFacBuild()
	for _, m := range msgs {
		d, err := m.ToRecvFacilityData()
		if err != nil {
			t.Fatal(err)
		}
		if err := b.add(d); err != nil {
			t.Fatal(err)
		}
	}
	a := b.apt
	if a == nil || a.Ident != "YXMP" || a.Name != "TEST FIELD" || math.Abs(a.ElevFt-100) > 0.01 || a.MagVar != 347 {
		t.Fatalf("airport %+v", a)
	}
	if len(a.Runways) != 1 || a.Runways[0].Primary != "16R" || a.Runways[0].Secondary != "34L" {
		t.Fatalf("runways %+v", a.Runways)
	}
	if len(a.Approaches) != 1 {
		t.Fatalf("approaches %d", len(a.Approaches))
	}
	ap := a.Approaches[0]
	if ap.Type != 10 || ap.Suffix != 'Y' || ap.Runway != "16R" || !ap.HasLPV {
		t.Fatalf("approach %+v", ap)
	}
	if len(ap.Transitions) != 1 || ap.Transitions[0].Name != "ALPHA" || len(ap.Transitions[0].Legs) != 2 {
		t.Fatalf("transitions %+v", ap.Transitions)
	}
	if l := ap.Transitions[0].Legs[0]; l.Type != "IF" || l.FixIdent != "ALPHA" || !l.IAF || l.FixType != 'W' || l.FixLat != -32.8 {
		t.Fatalf("IAF leg %+v", l)
	}
	if len(ap.Final) != 2 || !ap.Final[1].FAF || ap.Final[1].AltDesc != '+' || ap.Final[1].Alt1Ft != 2000 {
		t.Fatalf("final %+v", ap.Final)
	}
	if len(ap.Missed) != 1 || ap.Missed[0].Type != "CA" || ap.Missed[0].Alt1Ft != 1000 {
		t.Fatalf("missed %+v", ap.Missed)
	}
	if len(a.Departures) != 1 {
		t.Fatalf("departures %d", len(a.Departures))
	}
	d := a.Departures[0]
	if d.Name != "XMP1" || len(d.Runways) != 1 || d.Runways[0].Name != "RW34L" || len(d.Runways[0].Legs) != 1 || d.Runways[0].Legs[0].Type != "VA" {
		t.Fatalf("departure runways %+v", d.Runways)
	}
	if len(d.Enroute) != 1 || d.Enroute[0].Name != "DELTA" || len(d.Enroute[0].Legs) != 1 {
		t.Fatalf("departure enroute %+v", d.Enroute)
	}
	if len(d.Common) != 1 || d.Common[0].Type != "DF" || math.Abs(d.Common[0].DistNM-2) > 1e-9 {
		t.Fatalf("departure common %+v", d.Common)
	}
}

func TestDecodeFacShort(t *testing.T) {
	if _, err := decodeFac(facLegFields, make([]byte, 10)); err == nil {
		t.Fatal("short leg data decoded without error")
	}
}

func TestRunwayName(t *testing.T) {
	for _, c := range []struct {
		n, d int
		want string
	}{{4, 0, "04"}, {22, 1, "22L"}, {16, 2, "16R"}, {9, 3, "09C"}, {0, 0, ""}, {37, 0, "N"}, {36, 6, "36B"}} {
		if got := RunwayName(c.n, c.d); got != c.want {
			t.Errorf("RunwayName(%d,%d) = %q, want %q", c.n, c.d, got, c.want)
		}
	}
}
