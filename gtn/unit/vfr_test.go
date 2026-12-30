package unit

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// TestKeypadVFRWaypoint: a VFR waypoint of the user's file shows as the match
// with its name, before a longer ident, and Enter puts it in the flight plan.
func TestKeypadVFRWaypoint(t *testing.T) {
	path := filepath.Join(t.TempDir(), navdb.VFRFileName)
	if err := os.WriteFile(path, []byte("code,name,lat,lon\nXMPV,EXAMPLE TANK,-33.93,150.86\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, u := range []*Unit{newTestUnit(t), newGTN635(t)} {
		u.DB.Add(&navdb.Waypoint{Ident: "XMPVA", Pos: geo.LatLon{Lat: 46, Lon: 2}, Kind: navdb.Intersection, MagVar: math.NaN()})
		if _, _, err := navdb.LoadVFRFile(u.DB, path); err != nil {
			t.Fatal(err)
		}
		tapTile(u, 1, 1)
		u.Touch(fplRow.Min.X+50, fplRow.Min.Y+20)
		typeIdent(t, u, "XMPV")
		u.Draw()
		u.mu.Lock()
		m := u.top().(*keypadPage).match(u)
		u.mu.Unlock()
		if m == nil || m.Ident != "XMPV" || m.Name != "EXAMPLE TANK" {
			t.Fatalf("match beside the entry: %+v", m)
		}
		u.Touch(555, 180+kpGTN.keyH/2) // Enter
		if fp := u.Nav.Plan(); fp == nil || len(fp.Waypoints) != 1 || fp.Waypoints[0].Ident != "XMPV" {
			t.Fatalf("plan %v", planIdents(u))
		}
	}
}
