package airspace

import (
	"math"
	"strings"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
)

func load(t *testing.T) *Set {
	t.Helper()
	s, err := LoadFile("testdata/sample.txt")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func byName(t *testing.T, s *Set, name string) *Airspace {
	t.Helper()
	for _, a := range s.All {
		if a.Name == name {
			return a
		}
	}
	t.Fatalf("airspace %q not loaded", name)
	return nil
}

func ll(lat, lon float64) geo.LatLon { return geo.LatLon{Lat: lat, Lon: lon} }

// AGL and surface limits sit above the terrain when its elevation is known.
func TestAGLOverGround(t *testing.T) {
	a := &Airspace{Floor: Limit{Ref: RefSurface}, Ceiling: Limit{Ref: RefAGL, Ft: 1500}}
	if !a.InVertical(1400, 0) || a.InVertical(1600, 0) {
		t.Fatal("no terrain: AGL limit should be taken as MSL")
	}
	g := Ground{Ft: 2000, OK: true}
	if a.InVerticalOver(1600, 0, g) {
		t.Fatal("1600 ft MSL is below the surface at 2000 ft")
	}
	if !a.InVerticalOver(3400, 0, g) || a.InVerticalOver(3600, 0, g) {
		t.Fatal("1500 ft AGL over 2000 ft terrain is 3500 ft MSL")
	}
	if got := (Limit{Ref: RefMSL, Ft: 4500}).FeetOver(true, g); got != 4500 {
		t.Fatalf("MSL limit moved by terrain: %v", got)
	}
}

func TestParseSample(t *testing.T) {
	s := load(t)
	if s.Len() != 5 {
		t.Fatalf("loaded %d airspaces, want 5", s.Len())
	}
	w := strings.Join(s.Warnings, "|")
	if !strings.Contains(w, "line") || !strings.Contains(w, "ZZ") || !strings.Contains(w, "TEST BROKEN") {
		t.Fatalf("warnings %q", w)
	}
	ctr := byName(t, s, "TEST CTR")
	if ctr.Class != ClassCTR || ctr.Floor.Ref != RefSurface || ctr.Ceiling != (Limit{RefMSL, 2500}) ||
		ctr.Freq != "120.500" || ctr.Station != "TEST TOWER" || len(ctr.Points) != 4 {
		t.Fatalf("CTR %+v", ctr)
	}
	r := byName(t, s, "TEST R100")
	if r.Class != ClassRestricted || r.Floor != (Limit{RefMSL, 3000}) || r.Ceiling != (Limit{RefFL, 12500}) {
		t.Fatalf("R100 limits %v / %v", r.Floor, r.Ceiling)
	}
	q := byName(t, s, "TEST D200")
	if q.Class != ClassDanger || q.Floor.Ref != RefSurface || q.Ceiling.Ref != RefAGL || q.Ceiling.Ft != 4921 {
		t.Fatalf("D200 limits %+v / %+v", q.Floor, q.Ceiling)
	}
	if got := q.Points[1]; math.Abs(got.Lat - -34.3333333) > 1e-6 || math.Abs(got.Lon-150.6666667) > 1e-6 {
		t.Fatalf("decimal minutes parsed as %v", got)
	}
	if byName(t, s, "TEST CTA C1").Floor.String() != "4500ft msl" || r.Ceiling.String() != "FL125" || q.Ceiling.String() != "4921ft agl" {
		t.Fatal("limit formatting")
	}
}

func TestParseLimit(t *testing.T) {
	for in, want := range map[string]Limit{
		"SFC": {RefSurface, 0}, "GND": {RefSurface, 0}, "UNL": {RefUnlimited, 0},
		"FL95": {RefFL, 9500}, "FL 245": {RefFL, 24500}, "3500ft": {RefMSL, 3500},
		"3500 MSL": {RefMSL, 3500}, "3500ft AMSL": {RefMSL, 3500}, "1500ft AGL": {RefAGL, 1500},
		"1000 GND": {RefAGL, 1000}, "1000m": {RefMSL, 3281}, "MSL": {RefMSL, 0},
	} {
		got, err := parseLimit(in)
		if err != nil || got != want {
			t.Errorf("%q: got %+v %v, want %+v", in, got, err, want)
		}
	}
	if _, err := parseLimit("banana"); err == nil {
		t.Error("expected an error")
	}
}

func TestCircleAndArcs(t *testing.T) {
	s := load(t)
	r := byName(t, s, "TEST R100")
	centre := ll(-(33 + 40.0/60), 150+40.0/60)
	for _, brg := range []float64{0, 45, 135, 270} {
		if !r.ContainsLatLon(geo.Destination(centre, brg, 4.9)) || r.ContainsLatLon(geo.Destination(centre, brg, 5.2)) {
			t.Fatalf("circle boundary wrong at %v°", brg)
		}
	}
	if d := r.BoundaryNM(geo.Destination(centre, 200, 8)); math.Abs(d-3) > 0.05 {
		t.Fatalf("distance to circle %.3f, want 3", d)
	}
	// quarter disc NE of its centre (DA 10,0,90 clockwise)
	c1 := byName(t, s, "TEST CTA C1")
	cc := ll(-(33 + 56.0/60), 151+10.0/60)
	if !c1.ContainsLatLon(geo.Destination(cc, 45, 9.5)) || c1.ContainsLatLon(geo.Destination(cc, 45, 10.5)) ||
		c1.ContainsLatLon(geo.Destination(cc, 135, 5)) || c1.ContainsLatLon(geo.Destination(cc, 315, 5)) {
		t.Fatal("DA quarter disc wrong")
	}
	// half disc west of its centre (DB anticlockwise north -> south)
	d := byName(t, s, "TEST D HALF")
	dc := ll(-(34 + 15.0/60), 151+10.0/60)
	if !d.ContainsLatLon(geo.Destination(dc, 270, 4.5)) || d.ContainsLatLon(geo.Destination(dc, 90, 2)) ||
		d.ContainsLatLon(geo.Destination(dc, 270, 5.5)) {
		t.Fatal("DB half disc wrong")
	}
}

func TestContainsVertical(t *testing.T) {
	s := load(t)
	ctr := byName(t, s, "TEST CTR")
	in := ll(-34.08, 150.92)
	if !ctr.Contains(in, 2000, 0) || ctr.Contains(in, 2800, 0) || !ctr.Contains(in, 2800, 500) {
		t.Fatal("vertical limits / buffer")
	}
	if ctr.Contains(ll(-34.2, 150.92), 1000, 0) {
		t.Fatal("outside laterally")
	}
	if got := s.At(in); len(got) != 1 || got[0] != ctr {
		t.Fatalf("At: %v", got)
	}
}

func TestEntryNM(t *testing.T) {
	s := load(t)
	ctr := byName(t, s, "TEST CTR")
	// 6 NM north of the north edge (34:00 S), heading south
	p := geo.Destination(ll(-34, 150.92), 0, 6)
	d, ok := ctr.EntryNM(p, 180, 20)
	if !ok || math.Abs(d-6) > 0.05 {
		t.Fatalf("entry %.3f %v", d, ok)
	}
	if _, ok := ctr.EntryNM(p, 0, 20); ok {
		t.Fatal("entry while heading away")
	}
	if _, ok := ctr.EntryNM(p, 180, 5); ok {
		t.Fatal("entry beyond look-ahead")
	}
}

func TestAssess(t *testing.T) {
	s := load(t)
	edge := ll(-34, 150.92) // on the CTR's north edge
	cases := []struct {
		name   string
		ac     Aircraft
		buffer float64
		want   Status
	}{
		{"inside", Aircraft{Pos: ll(-34.05, 150.92), AltFt: 1500}, 0, StatusInside},
		{"ahead 5 min", Aircraft{Pos: geo.Destination(edge, 0, 10), TrackTrue: 180, GSKt: 120, AltFt: 1500}, 0, StatusAhead},
		{"near and ahead", Aircraft{Pos: geo.Destination(edge, 0, 1.5), TrackTrue: 180, GSKt: 120, AltFt: 1500}, 0, StatusAheadNear},
		{"near, not ahead", Aircraft{Pos: geo.Destination(edge, 0, 1.5), TrackTrue: 90, GSKt: 120, AltFt: 1500}, 0, StatusNear},
		{"near, stationary", Aircraft{Pos: geo.Destination(edge, 0, 1.5), AltFt: 1500}, 0, StatusNear},
		{"over the top", Aircraft{Pos: geo.Destination(edge, 0, 10), TrackTrue: 180, GSKt: 120, AltFt: 3000}, 0, StatusNone},
		{"over the top within buffer", Aircraft{Pos: geo.Destination(edge, 0, 10), TrackTrue: 180, GSKt: 120, AltFt: 2600}, 200, StatusAhead},
		{"too far (25 NM at 120 kt)", Aircraft{Pos: geo.Destination(edge, 0, 25), TrackTrue: 180, GSKt: 120, AltFt: 1500}, 0, StatusNone},
	}
	for _, c := range cases {
		got := StatusNone
		var al Alert
		for _, a := range s.Assess(c.ac, c.buffer) {
			if a.A.Name == "TEST CTR" {
				got, al = a.Status, a
			}
		}
		if got != c.want {
			t.Errorf("%s: status %v, want %v", c.name, got, c.want)
		}
		if c.name == "ahead 5 min" && (al.ToEntry < 4*time.Minute+50*time.Second || al.ToEntry > 5*time.Minute+10*time.Second) {
			t.Errorf("time to entry %v, want ~5 min", al.ToEntry)
		}
	}
	if StatusAhead.Message() != "Airspace ahead -- less than 10 minutes" || StatusInside.String() != "Inside of airspace" {
		t.Fatal("guide wording")
	}
}

func TestAlarmGroups(t *testing.T) {
	if ClassTMA.AlarmGroup() != AlarmClassB || ClassCTA.AlarmGroup() != AlarmClassC || ClassCTR.AlarmGroup() != AlarmClassD ||
		ClassRestricted.AlarmGroup() != AlarmRestricted || ClassProhibited.AlarmGroup() != AlarmProhibited || ClassDanger.AlarmGroup() != AlarmMOAOther {
		t.Fatal("alarm groups")
	}
}
