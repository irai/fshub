package navdb

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/irai/fshub/gns/geo"
)

func vfrFile(t *testing.T, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), VFRFileName)
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

// The waypoints of the file are found by code, with their names. One takes
// the place of the same fix of another source, but not of a navaid or of a
// fix far away.
func TestLoadVFRFile(t *testing.T) {
	db := New()
	at := func(lat float64) geo.LatLon { return geo.LatLon{Lat: lat, Lon: 151} }
	db.Add(&Waypoint{Ident: "XMPA", Kind: Intersection, Source: SourceXPlaneFix, Pos: at(-34.001)})
	db.Add(&Waypoint{Ident: "XMPA", Kind: Intersection, Source: SourceXPlaneFix, Pos: at(10)})
	db.Add(&Waypoint{Ident: "XMN", Kind: NDB, Source: SourceOpenData, Pos: at(-34)})

	n, skipped, err := LoadVFRFile(db, vfrFile(t, "\ufeffcode,name,state,lat_dms,lat,lon\n"+
		"xmpa,EXAMPLE BRIDGE,NSW,340000S,-34.0,151.0\n"+
		"XMN,EXAMPLE MAST,NSW,340000S,-34.0,151.0\n"+
		"XMPB,\"EXAMPLE, TANK\",NSW,341200S,-34.2,151.0\n"+
		",NO CODE,NSW,,-34.2,151.0\n"+
		"XMPC,NO POSITION,NSW,,,\n"+
		"XMPD,NOT ON EARTH,NSW,,-94,151\n"+
		"XMPE,NOT A NUMBER,NSW,,NaN,151\n"))
	if err != nil || n != 2 || skipped != 4 {
		t.Fatalf("added %d, skipped %d, %v", n, skipped, err)
	}
	l := db.Find("XMPA", at(-34))
	if len(l) != 2 || l[0].Source != SourceVFR || l[0].Name != "EXAMPLE BRIDGE" || l[0].Kind != Intersection || l[0].HasMagVar() {
		t.Fatalf("XMPA: %+v", l)
	}
	if l := db.Find("XMN", at(-34)); len(l) != 1 || l[0].Kind != NDB {
		t.Fatalf("XMN: %+v", l)
	}
	if l := db.Find("XMPB", at(-34)); len(l) != 1 || l[0].Name != "EXAMPLE, TANK" {
		t.Fatalf("XMPB: %+v", l)
	}

	// the simulator's list, which comes later, adds no second one
	db.AddFixes([]*Waypoint{{Ident: "XMPA", Source: SourceSimulator, Pos: at(-34)}})
	if l := db.Find("XMPA", at(-34)); len(l) != 2 {
		t.Fatalf("after the simulator's list: %+v", l)
	}
}

// A file with nothing to use says so.
func TestLoadVFRFileBad(t *testing.T) {
	for name, path := range map[string]string{
		"missing":       filepath.Join(t.TempDir(), "none.csv"),
		"empty":         vfrFile(t, ""),
		"other columns": vfrFile(t, "ident,latitude\nXMPA,-34\n"),
	} {
		if n, _, err := LoadVFRFile(New(), path); err == nil || n != 0 {
			t.Errorf("%s: %d, %v", name, n, err)
		}
	}
}
