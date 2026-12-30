package unit

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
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

// TestKeypadDuplicateNoPosition: with no position the match is not the
// duplicate nearest latitude 0, longitude 0. The user's own VFR waypoint
// comes first; once there has been a position, the nearest to the last one.
func TestKeypadDuplicateNoPosition(t *testing.T) {
	u := New(navdb.Demo())
	farVOR(t, u.DB)
	name := func(s string) string {
		p := newKeypad(nil, nil)
		p.text = []byte(s)
		if m := p.match(u); m != nil {
			return m.Name
		}
		return ""
	}
	for _, s := range []string{"XMPV", "XMP"} {
		if n := name(s); n != "EXAMPLE TANK" {
			t.Errorf("no position: %s matches %q", s, n)
		}
	}
	for _, c := range []struct {
		pos  geo.LatLon
		want string
	}{{geo.LatLon{Lat: 34, Lon: -118}, "FAR"}, {geo.LatLon{Lat: -33.92, Lon: 150.99}, "EXAMPLE TANK"}} {
		u.Update(nav.State{Valid: true, Pos: c.pos, Time: time.Now().UTC()})
		if n := name("XMPV"); n != c.want {
			t.Errorf("at %v: %q", c.pos, n)
		}
		u.Update(nav.State{Time: time.Now().UTC()}) // the position is lost
		if n := name("XMPV"); n != c.want {
			t.Errorf("last at %v: %q", c.pos, n)
		}
	}
}
