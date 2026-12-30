package unit

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// farVOR adds a VOR on the other side of the world with the ident of a VFR
// waypoint near Sydney, as PSP is both Palm Springs and Prospect Reservoir.
func farVOR(t *testing.T, db *navdb.DB) {
	t.Helper()
	db.Add(&navdb.Waypoint{Ident: "XMPV", Name: "FAR", Pos: geo.LatLon{Lat: 33.9, Lon: -116.4}, Kind: navdb.VOR, MagVar: math.NaN()})
	path := filepath.Join(t.TempDir(), navdb.VFRFileName)
	if err := os.WriteFile(path, []byte("code,name,lat,lon\nXMPV,EXAMPLE TANK,-33.82,150.92\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := navdb.LoadVFRFile(db, path); err != nil {
		t.Fatal(err)
	}
}

// TestSpellDuplicate: Spell'N'Find gives the nearest of the waypoints with
// one ident, and the user's own VFR waypoint when there is no position.
func TestSpellDuplicate(t *testing.T) {
	for name, u := range map[string]*Unit{"at Bankstown": newTestUnit(t), "no position": New(navdb.Demo())} {
		farVOR(t, u.DB)
		var e identEdit
		e.begin("")
		e.complete(u, "XMPV")
		if w := e.resolve(u); w == nil || w.Name != "EXAMPLE TANK" {
			t.Errorf("%s: %+v", name, w)
		}
	}
}
