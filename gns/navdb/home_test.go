package navdb

import (
	"math"
	"testing"

	"github.com/irai/fshub/gns/geo"
)

// Of duplicate idents the nearest comes first: to the position, else to the
// home airport, else the user's own VFR waypoint.
func TestFindHome(t *testing.T) {
	db := New()
	far, near := geo.LatLon{Lat: 34, Lon: -116}, geo.LatLon{Lat: -34, Lon: 151}
	db.Add(&Waypoint{Ident: "XMPA", Name: "FAR", Kind: VOR, Pos: far, MagVar: math.NaN()})
	if _, _, err := LoadVFRFile(db, vfrFile(t, "code,name,lat,lon\nXMPA,NEAR,-34,151\n")); err != nil {
		t.Fatal(err)
	}
	none := geo.LatLon{}
	for _, c := range []struct {
		what      string
		ref, home geo.LatLon
		want      string
	}{
		{"nothing known", none, none, "NEAR"},
		{"home near the far one", none, far, "FAR"},
		{"home", none, near, "NEAR"},
		{"a position before home", far, near, "FAR"},
	} {
		db.SetHome(c.home)
		if w := db.Find("XMPA", c.ref)[0]; w.Name != c.want {
			t.Errorf("%s: %s", c.what, w.Name)
		}
		if w := db.SpellNearest("XMP", c.ref); w.Name != c.want {
			t.Errorf("%s, spelled: %s", c.what, w.Name)
		}
		if w := db.SpellNearest("XMP", c.ref, VOR); w.Name != "FAR" {
			t.Errorf("%s, VORs only: %s", c.what, w.Name)
		}
	}
	// reading the files again keeps it
	db.SetHome(far)
	db.Replace(func() *DB {
		n := New()
		n.Add(&Waypoint{Ident: "XMPB", Name: "NEAR", Kind: VOR, Pos: near, MagVar: math.NaN()})
		n.Add(&Waypoint{Ident: "XMPB", Name: "FAR", Kind: VOR, Pos: far, MagVar: math.NaN()})
		return n
	}())
	if w := db.Find("XMPB", none)[0]; w.Name != "FAR" {
		t.Errorf("after a reload: %s", w.Name)
	}
}
