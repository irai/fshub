package simnav

import (
	"math"
	"testing"

	"github.com/irai/fshub/fs/facility"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// a fictional airport, as msfs.AirportFacility would return it
func testAirport() *facility.Airport {
	wp := func(typ, fix string, lat, lon float64) facility.Leg {
		return facility.Leg{Type: typ, FixIdent: fix, FixType: 'W', FixLat: lat, FixLon: lon}
	}
	iaf := wp("IF", "ALPHA", -32.8, 151.1)
	iaf.IAF = true
	ifx := wp("IF", "BRAVO", -32.9, 151.05)
	faf := wp("TF", "CHAR", -32.95, 151.02)
	faf.FAF, faf.AltDesc, faf.Alt1Ft = true, '+', 2000
	mapt := facility.Leg{Type: "TF", FixIdent: "RW16R", FixType: 'R', FixLat: -32.99, FixLon: 151.0, MAP: true, FlyOver: true, VertAngle: 357}
	return &facility.Airport{
		Ident: "YXMP", Name: "TEST FIELD", Lat: -33.0, Lon: 151.0, MagVar: 347,
		Runways: []facility.Runway{{Lat: -33.0, Lon: 151.0, HeadingT: 160, LengthFt: 6076.12, Primary: "16R", Secondary: "34L"}},
		Approaches: []*facility.Approach{
			{
				Type: 10, Suffix: 'Y', Runway: "16R", HasLPV: true,
				Transitions: []*facility.Transition{{Name: "ALPHA", Legs: []facility.Leg{iaf, wp("TF", "BRAVO", -32.9, 151.05)}}},
				Final:       []facility.Leg{ifx, faf, mapt},
				Missed: []facility.Leg{
					{Type: "CA", Course: 160, AltDesc: '+', Alt1Ft: 1000},
					{Type: "TF", FixIdent: "GHOST"}, // no position: dropped
					wp("DF", "ECHO", -32.7, 151.0),
				},
			},
			{Type: 2, Suffix: 'A'}, // VOR-A circling
		},
		Departures: []*facility.Procedure{{
			Name:    "XMP1",
			Runways: []*facility.Transition{{Name: "RW34L", Runway: "34L", Legs: []facility.Leg{{Type: "VA", Course: 340, AltDesc: '+', Alt1Ft: 500}}}},
			Common:  []facility.Leg{wp("DF", "ECHO", -32.7, 151.0)},
			Enroute: []*facility.Transition{{Name: "DELTA", Legs: []facility.Leg{wp("TF", "DELTA", -32.5, 151.0)}}},
		}},
	}
}

func TestConvert(t *testing.T) {
	db := navdb.New()
	echo := &navdb.Waypoint{Ident: "ECHO", Name: "ECHO NAMED", Kind: navdb.Intersection, Pos: geo.LatLon{Lat: -32.7001, Lon: 151.0}, MagVar: math.NaN()}
	db.Add(echo)
	ap := Convert(testAirport(), db)

	if ap.Airport.Ident != "YXMP" || ap.Airport.Name != "TEST FIELD" || math.Abs(ap.MagVar-13) > 1e-9 {
		t.Fatalf("airport %+v magvar %v", ap.Airport, ap.MagVar)
	}
	if len(ap.Approaches) != 2 || ap.Approaches[0].Name != "RNAV 16R Y" || ap.Approaches[1].Name != "VOR-A" {
		t.Fatalf("approach names %q", []string{ap.Approaches[0].Name, ap.Approaches[1].Name})
	}
	p := ap.Approaches[0]
	if !p.GPS() || !p.SBAS || p.Ident != "R16RY" || p.Airport != ap.Airport {
		t.Fatalf("approach %+v", p)
	}
	if ap.Approaches[1].GPS() {
		t.Fatal("VOR-A listed as GPS")
	}
	if got := p.TransitionNames(); len(got) != 2 || got[0] != navdb.VectorsOption || got[1] != "ALPHA" {
		t.Fatalf("transitions %v", got)
	}

	legs := p.Legs("ALPHA", "")
	var ids []string
	for _, l := range legs {
		ids = append(ids, l.Type+":"+l.FixIdent)
	}
	// BRAVO's IF is merged with the transition's TF to BRAVO; GHOST dropped
	want := []string{"IF:ALPHA", "TF:BRAVO", "TF:CHAR", "TF:RW16R", "CA:", "DF:ECHO"}
	if len(ids) != len(want) {
		t.Fatalf("legs %v, want %v", ids, want)
	}
	for i := range want {
		if ids[i] != want[i] {
			t.Fatalf("legs %v, want %v", ids, want)
		}
	}
	if !legs[0].IAF() || !legs[2].FAF() || !legs[3].MAP() || !legs[3].Flyover() {
		t.Fatalf("fix roles %q %q %q", legs[0].Desc, legs[2].Desc, legs[3].Desc)
	}
	if legs[3].VertAngle != -3 {
		t.Fatalf("vertical angle %v", legs[3].VertAngle)
	}
	if legs[3].Fix.SubType != "runway" {
		t.Fatalf("runway fix %+v", legs[3].Fix)
	}
	if mi := navdb.MissedIndex(legs); mi != 4 || !legs[4].HasCourse || legs[4].Alt1 != 1000 {
		t.Fatalf("missed index %d leg %+v", mi, legs[4])
	}
	if legs[5].Fix != echo {
		t.Fatalf("ECHO not matched to the database waypoint: %+v", legs[5].Fix)
	}

	d := ap.Departures[0]
	if got := d.RunwayNames(); len(got) != 1 || got[0] != "RW34L" {
		t.Fatalf("departure runways %v", got)
	}
	dl := d.Legs("DELTA", "RW34L")
	if len(dl) != 3 || dl[0].Type != "VA" || dl[1].FixIdent != "ECHO" || dl[2].FixIdent != "DELTA" {
		t.Fatalf("departure legs %+v", dl)
	}
	thr, ok := d.RunwayThreshold("RW34L")
	if !ok || math.Abs(geo.Distance(thr, geo.LatLon{Lat: -33, Lon: 151})-0.5) > 0.001 || math.Abs(geo.Bearing(geo.LatLon{Lat: -33, Lon: 151}, thr)-160) > 0.1 {
		t.Fatalf("RW34L threshold %v ok %v", thr, ok)
	}
}

func TestConvertApproachData(t *testing.T) {
	fa := testAirport()
	// an ILS whose FAF leg names the localizer ISXM; LNAV/VNAV on the RNAV
	faf := facility.Leg{Type: "CF", FixIdent: "CHAR", FixType: 'W', FixLat: -32.95, FixLon: 151.02, FAF: true,
		Origin: "ISXM", OriginType: 'V', OriginLat: -33.0, OriginLon: 151.0}
	fa.Approaches = append(fa.Approaches, &facility.Approach{Type: 4, Runway: "16R", Final: []facility.Leg{faf}})
	fa.Approaches[0].HasLNAVVNAV = true
	ap := ConvertWith(fa, nil, map[string]int{"ISXM": 109900})
	var ils, rnav *navdb.Procedure
	for _, p := range ap.Approaches {
		switch p.Name {
		case "ILS 16R":
			ils = p
		case "RNAV 16R Y":
			rnav = p
		}
	}
	if ils == nil || ils.LocIdent != "ISXM" || ils.LocFreqKHz != 109900 || !ils.Localizer() {
		t.Fatalf("ILS %+v", ils)
	}
	if rnav == nil || !rnav.LNAVVNAV || rnav.LocIdent != "" {
		t.Fatalf("RNAV %+v", rnav)
	}
	// RW16R threshold from the approach's runway fix, not the pavement end
	if thr, ok := ils.RunwayThreshold("RW16R"); !ok || thr.Lat != -32.99 || thr.Lon != 151.0 {
		t.Fatalf("RW16R threshold %v", thr)
	}
}

// TestAirportWaypointFreqs: an airport from the simulator carries its radio
// frequencies, typed with the open data's codes the pages label (YSRI as
// MSFS 2024 gives it).
func TestAirportWaypointFreqs(t *testing.T) {
	fa := &facility.Airport{Ident: "YSRI", Name: "Richmond (Military)", Lat: -33.6006, Lon: 150.7808,
		Freqs: []facility.Frequency{
			{Type: 8, MHz: 135.9, Name: "RICHMOND"}, {Type: 10, MHz: 124.55, Name: "SYDNEY"},
			{Type: 6, MHz: 135.5, Name: "RICHMOND"}, {Type: 5, MHz: 121.65, Name: "RICHMOND"},
			{Type: 1, MHz: 126.3, Name: "YSRI"}, {Type: 99, MHz: 130.0, Name: "NEW TYPE"},
		}}
	w := AirportWaypoint(fa)
	want := []navdb.Frequency{
		{Type: "APP", Desc: "RICHMOND", MHz: 135.9}, {Type: "CTR", Desc: "SYDNEY", MHz: 124.55},
		{Type: "TWR", Desc: "RICHMOND", MHz: 135.5}, {Type: "GND", Desc: "RICHMOND", MHz: 121.65},
		{Type: "ATIS", Desc: "YSRI", MHz: 126.3}, {Type: "", Desc: "NEW TYPE", MHz: 130.0},
	}
	if len(w.Freqs) != len(want) {
		t.Fatalf("freqs %+v", w.Freqs)
	}
	for i := range want {
		if w.Freqs[i] != want[i] {
			t.Errorf("freq %d = %+v, want %+v", i, w.Freqs[i], want[i])
		}
	}
	// an airport the database lacks gets them through Convert too
	if ap := Convert(fa, navdb.Demo()); len(ap.Airport.Freqs) != len(want) {
		t.Fatalf("converted airport freqs %+v", ap.Airport.Freqs)
	}
}

func TestVertAngle(t *testing.T) {
	for in, want := range map[float64]float64{0: 0, 357: -3, -3.1: -3.1, 3: -3} {
		if got := vertAngle(in); math.Abs(got-want) > 1e-9 {
			t.Errorf("vertAngle(%v) = %v, want %v", in, got, want)
		}
	}
}

// A runway fix at the runway's centre, as MSFS 2024 gives them, is not the
// threshold: that is the end of the runway. One near the end is.
func TestRunwayFixAtTheCentre(t *testing.T) {
	c := geo.LatLon{Lat: -33, Lon: 151}
	near := geo.Destination(c, 340, 0.45) // displaced, of a runway 1 NM long
	for _, tt := range []struct {
		name      string
		fix, want geo.LatLon
	}{{"at the centre", c, geo.Destination(c, 340, 0.5)}, {"displaced", near, near}} {
		fa := &facility.Airport{Ident: "XMPA", Lat: c.Lat, Lon: c.Lon,
			Runways:    []facility.Runway{{Lat: c.Lat, Lon: c.Lon, HeadingT: 160, LengthFt: ftPerNM, Primary: "16", Secondary: "34"}},
			Approaches: []*facility.Approach{{Runway: "16", Final: []facility.Leg{{Type: "TF", FixIdent: "RW16", FixType: 'R', FixLat: tt.fix.Lat, FixLon: tt.fix.Lon}}}}}
		if got := runwayThresholds(fa)["RW16"]; geo.Distance(got, tt.want) > 0.001 {
			t.Errorf("%s: %v, want %v", tt.name, got, tt.want)
		}
	}
}
