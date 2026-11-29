package navdb

import (
	"math"
	"testing"

	"github.com/irai/fshub/gns/geo"
)

// TestAddFixes: the simulator's world waypoint list adds the fixes the
// database lacks as intersections, and skips the ones it has (a fix of the
// X-Plane data, or a navaid the simulator also lists as a waypoint). The
// positions are made up.
func TestAddFixes(t *testing.T) {
	db := Demo()
	sy := db.FindKind("SY", VOR, geo.LatLon{})[0]
	prosp := db.FindKind("PROSP", Intersection, geo.LatLon{})[0]
	gorpu := geo.LatLon{Lat: -33.5, Lon: 150.5}
	n := db.AddFixes([]*Waypoint{
		{Ident: "gorpu", Region: "YM", Pos: gorpu, MagVar: math.NaN(), Source: SourceSimulator},
		{Ident: "DAMID", Region: "YM", Pos: geo.LatLon{Lat: -34.2, Lon: 150.1}, MagVar: math.NaN(), Source: SourceSimulator},
		{Ident: "SY", Region: "YM", Pos: sy.Pos, MagVar: math.NaN(), Source: SourceSimulator},       // the VOR
		{Ident: "PROSP", Region: "YM", Pos: prosp.Pos, MagVar: math.NaN(), Source: SourceSimulator}, // already there
		{Ident: "YSSY", Region: "YM", Pos: geo.LatLon{Lat: -33.9461, Lon: 151.1772}, MagVar: math.NaN()},
		{Ident: " ", Pos: gorpu},
	})
	// YSSY is added as a fix: a waypoint may share an airport's ident
	if n != 3 {
		t.Fatalf("added %d, want 3", n)
	}
	l := db.FindKind("GORPU", Intersection, gorpu)
	if len(l) != 1 || l[0].Source != SourceSimulator || l[0].Region != "YM" {
		t.Fatalf("GORPU: %+v", l)
	}
	if w := db.SpellNFind("DAM", Intersection); w == nil || w.Ident != "DAMID" {
		t.Fatalf("spelling DAM: %+v", w)
	}
	if l := db.Find("SY", sy.Pos); len(l) != 1 || l[0] != sy {
		t.Fatalf("SY shows %d times: %+v", len(l), l)
	}
	if l := db.FindKind("PROSP", Intersection, prosp.Pos); len(l) != 1 || l[0] != prosp {
		t.Fatalf("PROSP: %+v", l)
	}
	found := false
	for _, x := range db.Nearest(gorpu, Intersection, 5, 20, nil) {
		found = found || x.W.Ident == "GORPU"
	}
	if !found {
		t.Fatal("GORPU is not in the nearest intersections")
	}
}
