package nav

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

func TestUserWaypoints(t *testing.T) {
	db := navdb.Demo()
	s := UserWaypoints{Name: UserWaypointName}
	here := geo.LatLon{Lat: -37.5, Lon: 145.1}

	if got := NextUserIdent(db, 0); got != "USR000" {
		t.Fatalf("first GTN name %q", got)
	}
	if got := NextUserIdent(db, 1); got != "USR001" {
		t.Fatalf("first GNS name %q", got)
	}
	w := s.Add(db, "USR000", here)
	if w.Kind != navdb.User || w.HasMagVar() || w.Name != UserWaypointName {
		t.Fatalf("user waypoint %+v", w)
	}
	if got := NextUserIdent(db, 0); got != "USR001" {
		t.Fatalf("next name %q, want USR001", got)
	}
	if len(db.Find("USR000", here)) != 1 || s.Len() != 1 {
		t.Fatal("added waypoint not in the database")
	}

	// in use in the active plan: refused
	fp := &FlightPlan{Waypoints: []*navdb.Waypoint{w}}
	if err := s.Delete(db, w, fp); !errors.Is(err, ErrWaypointInUse) {
		t.Fatalf("delete in-use: %v", err)
	}
	if s.Len() != 1 {
		t.Fatal("in-use waypoint removed")
	}

	// stored and read back into another database
	saved := s.Saved()
	if len(saved) != 1 || saved[0] != (SharedWaypoint{Ident: "USR000", Kind: navdb.User.String(), Lat: here.Lat, Lon: here.Lon}) {
		t.Fatalf("saved %+v", saved)
	}
	db2 := navdb.Demo()
	var s2 UserWaypoints
	s2.Load(db2, saved)
	if r := ResolveWaypoint(db2, saved[0]); r != s2.All()[0] {
		t.Fatalf("stored plan waypoint resolved to %+v, not the loaded user waypoint", r)
	}

	if err := s.Delete(db, w, nil); err != nil {
		t.Fatal(err)
	}
	if len(db.Find("USR000", here)) != 0 || s.Len() != 0 {
		t.Fatal("deleted waypoint still there")
	}
}

func TestResolveWaypointMissing(t *testing.T) {
	db := navdb.Demo()
	s := SharedWaypoint{Ident: "NOWHR", Kind: "VOR", Lat: 1, Lon: 2}
	w := ResolveWaypoint(db, s)
	if w.Kind != navdb.User || w.Ident != "NOWHR" || w.Pos != (geo.LatLon{Lat: 1, Lon: 2}) {
		t.Fatalf("missing waypoint became %+v", w)
	}
}

func TestWriteJSON(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "plans.json")
	if err := WriteJSON(path, []SharedWaypoint{{Ident: "A"}}); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got []SharedWaypoint
	if err := json.Unmarshal(b, &got); err != nil || len(got) != 1 || got[0].Ident != "A" {
		t.Fatalf("read back %v %v", got, err)
	}
}
