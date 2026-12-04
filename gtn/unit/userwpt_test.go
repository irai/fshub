package unit

import (
	"path/filepath"
	"testing"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

func TestMapTouchInfoAndUserWaypoint(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plans.json")
	u := newTestUnit(t)
	u.LoadCatalog(path)
	tapTile(u, 0, 0) // Map
	u.Draw()         // the symbols on screen
	var yshw *drawnWpt
	for i := range u.mapDrawn {
		if u.mapDrawn[i].w.Ident == "YSHW" {
			yshw = &u.mapDrawn[i]
		}
	}
	if yshw == nil {
		t.Fatal("YSHW not on the 5 NM map")
	}
	// touch just beside the symbol: the cursor snaps to it
	u.Touch(yshw.pt.X+4, yshw.pt.Y+3)
	p := u.top().(*mapPage)
	if !p.panned || p.sel == nil || p.sel.Ident != "YSHW" {
		t.Fatalf("selected %v", p.sel)
	}
	shot(t, u, "190-map-select")
	u.Touch(centre(slotMenu)) // Info
	if u.Page() != "Waypoint Info YSHW" {
		t.Fatalf("Info opened %q", u.Page())
	}
	u.Touch(centre(slotBack))

	// open map 2 NM south-south-west of the aircraft: Create Wpt there
	p.panned, p.pan = false, u.state.Pos
	v := p.view(u, mainRect)
	target := geo.Destination(u.state.Pos, 200, 2)
	spot := v.project(target)
	u.Touch(spot.X, spot.Y)
	if p.sel != nil {
		t.Fatalf("open map selected %s", p.sel.Ident)
	}
	shot(t, u, "191-map-cursor")
	u.Touch(centre(slotMenu)) // Create Wpt
	cw, ok := u.top().(*userWptPage)
	if !ok || cw.name != "USR000" {
		t.Fatalf("Create Wpt opened %q", u.Page())
	}
	if geo.Distance(cw.pos, target) > 0.1 {
		t.Fatalf("waypoint position %.2f NM from the touch", geo.Distance(cw.pos, target))
	}
	shot(t, u, "192-create-wpt")
	u.Touch(centre(rightKeys)) // Create
	if u.Page() != "Waypoint Info USR000" {
		t.Fatalf("after Create: %q", u.Page())
	}
	if len(u.DB.FindKind("USR000", navdb.User, geo.LatLon{})) != 1 {
		t.Fatal("not in the database")
	}
	// saved, and read back by a new unit
	u2 := newTestUnit(t)
	u2.LoadCatalog(path)
	if u2.userWpts.Len() != 1 || u2.userWpts.All()[0].Ident != "USR000" {
		t.Fatalf("saved user waypoints %v", u2.userWpts.All())
	}
	// delete it from its Waypoint Info page
	shot(t, u, "193-user-wpt")
	u.Touch(centre(slotMenu))
	if len(u.DB.FindKind("USR000", navdb.User, geo.LatLon{})) != 0 || u.userWpts.Len() != 0 {
		t.Fatal("Delete did not remove it")
	}
}
