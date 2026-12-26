package navdb

import (
	"math"
	"strings"
	"testing"

	"github.com/irai/fshub/gns/geo"
)

// The navaids of an X-Plane file, without the parts of its ILSs, the DME of
// a VOR and the DME of an NDB. testdata/earth_nav.dat is made up.
func TestLoadXPlaneNavaids(t *testing.T) {
	db := New()
	n, err := LoadXPlaneNavFile(db, "testdata/earth_nav.dat")
	if err != nil || n != 3 || db.Len() != 3 {
		t.Fatalf("%d navaids of %d: %v", n, db.Len(), err)
	}
	one := func(ident string) *Waypoint {
		l := db.Find(ident, geo.LatLon{})
		if len(l) != 1 {
			t.Fatalf("%d of %s", len(l), ident)
		}
		return l[0]
	}
	if w := one("XVD"); w.Kind != VOR || w.SubType != "VOR-DME" || w.FreqKHz != 112300 || w.MagVar != 12.5 || w.ElevFt != 120 ||
		w.Name != "EXAMPLE HILL" || w.Region != "YX" || w.Pos != (geo.LatLon{Lat: -34.2, Lon: 151.2}) || w.Source != SourceXPlaneFix {
		t.Errorf("%+v", w)
	}
	if w := one("XNB"); w.Kind != NDB || w.FreqKHz != 362 || w.HasMagVar() {
		t.Errorf("%+v", w)
	}
	if w := one("XDM"); w.Kind != VOR || w.SubType != "DME" || w.FreqKHz != 108600 || w.HasMagVar() {
		t.Errorf("%+v", w)
	}
	if _, err := LoadXPlaneNavaids(New(), strings.NewReader("something else\n")); err == nil {
		t.Error("read a file of something else")
	}
	if _, err := LoadXPlaneNavFile(New(), "testdata/none.dat"); err == nil {
		t.Error("read no file")
	}
}

// A station of several sources is one waypoint: the simulator's, then
// X-Plane's, then the open data's, in whatever order they come. What the one
// used does not say comes from the others.
func TestAddNavaids(t *testing.T) {
	at := func(lat float64) geo.LatLon { return geo.LatLon{Lat: lat, Lon: 151} }
	mk := func(s Source, freq float64, name string, mv float64) *Waypoint {
		return &Waypoint{Ident: "XVD", Kind: VOR, Source: s, FreqKHz: freq, Name: name, MagVar: mv, Pos: at(-34 + float64(s)/1000)}
	}
	lists := []func() *Waypoint{
		func() *Waypoint { return mk(SourceSimulator, 112300, "", math.NaN()) },
		func() *Waypoint { return mk(SourceXPlaneFix, 112400, "", 12) },
		func() *Waypoint { return mk(SourceOpenData, 112500, "Example Hill", 11) },
	}
	for _, order := range [][]int{{0, 1, 2}, {2, 1, 0}, {1, 2, 0}, {2, 0, 1}} {
		db := New()
		for _, i := range order {
			db.AddNavaids([]*Waypoint{lists[i]()})
		}
		l := db.Find("XVD", at(-34))
		if len(l) != 1 || l[0].Source != SourceSimulator || l[0].FreqKHz != 112300 {
			t.Fatalf("%v: %v", order, l)
		}
		if db.Len() != 1 || len(db.Nearest(at(-34), VOR, 9, 50, nil)) != 1 {
			t.Fatalf("%v: left behind in a list", order)
		}
	}
	db := New()
	old := lists[2]()
	db.AddNavaids([]*Waypoint{old})
	sim := lists[0]()
	db.AddNavaids([]*Waypoint{sim})
	if w := db.Find("XVD", at(-34))[0]; w.Name != "Example Hill" || w.MagVar != 11 {
		t.Errorf("not filled in: %+v", w)
	}
	if sim.Name != "" || old.Source != SourceOpenData {
		t.Error("a waypoint of a list was changed")
	}

	// another station of the ident, far away, stays; so do an airport and a
	// user waypoint at the station. A fix there goes.
	db = New()
	db.AddFixes([]*Waypoint{{Ident: "XVD", Source: SourceSimulator, Pos: at(-34)}})
	db.AddAirport(&Waypoint{Ident: "XVD", Source: SourceOpenData, Pos: at(-34)})
	db.Add(NewUserWaypoint("XVD", "", at(-34)))
	db.AddNavaids([]*Waypoint{{Ident: "XVD", Kind: VOR, Source: SourceOpenData, Pos: at(20)}})
	db.AddNavaids([]*Waypoint{lists[0]()})
	c := db.Counts()
	if db.Len() != 4 || c[KindSource{VOR, SourceSimulator}] != 1 || c[KindSource{VOR, SourceOpenData}] != 1 || c[KindSource{Intersection, SourceSimulator}] != 0 {
		t.Errorf("%v", c)
	}
	// and the list's fix does not come back
	if n := db.AddFixes([]*Waypoint{{Ident: "XVD", Source: SourceSimulator, Pos: at(-34)}}); n != 0 {
		t.Error("the fix at the station is back")
	}
}

// The DME of an NDB is left out, whichever comes first.
func TestAddNavaidsDME(t *testing.T) {
	pos := geo.LatLon{Lat: -34, Lon: 151}
	dme := func() *Waypoint {
		return &Waypoint{Ident: "XNB", Kind: VOR, SubType: "DME", Source: SourceSimulator, Pos: pos}
	}
	ndb := func() *Waypoint { return &Waypoint{Ident: "XNB", Kind: NDB, Source: SourceSimulator, Pos: pos} }
	for i, ws := range [][]*Waypoint{{dme(), ndb()}, {ndb(), dme()}} {
		db := New()
		if n := db.AddNavaids(ws); n != 1 || db.Len() != 1 || db.Find("XNB", pos)[0].Kind != NDB {
			t.Errorf("%d: %d added, %v", i, n, db.Find("XNB", pos))
		}
	}
}

// The sources put a few stations far apart: the frequency tells they are one.
func TestAddNavaidsFarApart(t *testing.T) {
	mk := func(s Source, lat, freq float64) *Waypoint {
		return &Waypoint{Ident: "XVD", Kind: VOR, Source: s, FreqKHz: freq, Pos: geo.LatLon{Lat: lat, Lon: 151}}
	}
	for _, c := range []struct {
		name      string
		lat, freq float64
		src       Source
		want      int
	}{
		{"10 NM, same frequency", -34 + 10.0/60, 112300, SourceSimulator, 1},
		{"10 NM, another frequency", -34 + 10.0/60, 113900, SourceSimulator, 2},
		{"40 NM, same frequency", -34 + 40.0/60, 112300, SourceSimulator, 2},
		{"10 NM, one source", -34 + 10.0/60, 112300, SourceOpenData, 2},
	} {
		db := New()
		db.AddNavaids([]*Waypoint{mk(SourceOpenData, -34, 112300)})
		db.AddNavaids([]*Waypoint{mk(c.src, c.lat, c.freq)})
		if db.Len() != c.want {
			t.Errorf("%s: %d stations, want %d", c.name, db.Len(), c.want)
		}
	}
}

// Reading the files again keeps the simulator's navaids in their place.
func TestReplaceKeepsNavaids(t *testing.T) {
	ref := geo.LatLon{Lat: -34, Lon: 151}
	db := Demo()
	sy := db.FindKind("SY", VOR, ref)[0]
	db.AddNavaids([]*Waypoint{{Ident: "SY", Kind: VOR, Source: SourceSimulator, Pos: sy.Pos, MagVar: math.NaN()},
		{Ident: "XVD", Kind: VOR, Source: SourceSimulator, Pos: ref, MagVar: math.NaN()}})
	db.Replace(Demo())
	if l := db.FindKind("SY", VOR, ref); len(l) != 1 || l[0].Source != SourceSimulator || l[0].Name != sy.Name {
		t.Errorf("SY: %v", l)
	}
	if len(db.FindKind("XVD", VOR, ref)) != 1 {
		t.Error("XVD went")
	}
}
