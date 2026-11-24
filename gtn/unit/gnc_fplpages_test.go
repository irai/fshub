package unit

import (
	"image"
	"testing"
)

// gncFPLRow is row k of the GNC flight plan list.
func gncFPLRow(k int) image.Rectangle {
	y := 3 + k*gncFPLPitch
	return image.Rect(76, y+14, 236, y+gncFPLRowH)
}

// gncPlan makes an active plan of the given idents and opens the flight plan.
func gncPlan(t *testing.T, u *Unit, ids ...string) {
	t.Helper()
	for _, id := range ids {
		u.Nav.InsertWaypoint(len(planIdents(u)), u.DB.Find(id, u.state.Pos)[0])
	}
	flyGNC(u, 120, 3000)
	u.Press(KeyHome)
	tapGNCTile(t, u, "Flight\nPlan")
}

func wantPage(t *testing.T, u *Unit, want string) {
	t.Helper()
	if got := u.Page(); got != want {
		t.Fatalf("page %q, want %q", got, want)
	}
}

// TestGNCKeypadSets: A-M by default; the keys and a sideways swipe change
// the keyset, and dots in the bar show which (PG 1-10, trainer).
func TestGNCKeypadSets(t *testing.T) {
	u := newGNC(t)
	tapGNCTile(t, u, "Flight\nPlan")
	touchIn(u, gncFPLRow(0)) // Add Waypoint
	wantPage(t, u, "Waypoint Identifier")
	kp := u.top().(*keypadPage)
	if n, cur := kp.dots(); n != 3 || cur != 0 {
		t.Fatalf("dots %d/%d, want A-M of 3", cur, n)
	}
	shot(t, u, "gnc-kp-am")
	touchIn(u, gkSetNZ)
	if kp.set != 1 {
		t.Fatalf("N-Z key: set %d", kp.set)
	}
	shot(t, u, "gnc-kp-nz")
	u.Drag(300, 100, -100, 0)
	if kp.set != 2 {
		t.Fatalf("swipe left: set %d, want 123", kp.set)
	}
	shot(t, u, "gnc-kp-123")
	u.Drag(300, 100, 200, 0)
	if kp.set != 0 {
		t.Fatalf("swipe right: set %d, want A-M", kp.set)
	}
	typeGNC(t, u, "YSCN")
	touchIn(u, gncEnterKey)
	if got := planIdents(u); len(got) != 1 || got[0] != "YSCN" {
		t.Fatalf("plan %v", got)
	}
	wantPage(t, u, "Active Flight Plan")
}

// TestGNCFPLMenu: Menu is a page of its own; Store, Invert and Delete (with
// its question) act and return to the flight plan (PG 3-39 to 3-41).
func TestGNCFPLMenu(t *testing.T) {
	u := newGNC(t)
	gncPlan(t, u, "YSBK", "YSCN", "YWOL")
	touchIn(u, gncGeom.slotMenu)
	wantPage(t, u, "FPL Menu")
	shot(t, u, "gnc-fpl-menu")
	touchIn(u, gmStore)
	wantPage(t, u, "Active Flight Plan")
	if len(u.catalog) != 1 {
		t.Fatalf("catalog %d plans after Store", len(u.catalog))
	}
	touchIn(u, gncGeom.slotMenu)
	touchIn(u, gmInvert)
	if got := planIdents(u); got[0] != "YWOL" || got[2] != "YSBK" {
		t.Fatalf("inverted plan %v", got)
	}
	touchIn(u, gncGeom.slotMenu)
	touchIn(u, gmDelete)
	wantPage(t, u, "FPL Menu") // the question keeps the menu's title, dimmed
	if _, ok := u.top().(*gncConfirm); !ok {
		t.Fatalf("Delete opened %T", u.top())
	}
	shot(t, u, "gnc-fpl-delete")
	touchIn(u, gncGeom.slotBack) // Cancel
	if _, ok := u.top().(*gncFPLMenu); !ok || len(planIdents(u)) != 3 {
		t.Fatalf("Cancel: %T, plan %v", u.top(), planIdents(u))
	}
	touchIn(u, gmDelete)
	u.Press(KeyPush) // Push OK
	wantPage(t, u, "Active Flight Plan")
	if len(planIdents(u)) != 0 {
		t.Fatalf("plan %v after Delete", planIdents(u))
	}
	// Data Field CFG
	touchIn(u, gncGeom.slotMenu)
	touchIn(u, gmFields)
	wantPage(t, u, "Data Field CFG")
	shot(t, u, "gnc-fpl-fields-cfg")
	touchIn(u, gncGeom.slotBack)
	wantPage(t, u, "Active Flight Plan")
}

// TestGNCWptOptions: a waypoint opens WPT Options; Insert After adds a
// waypoint, WPT Info shows it, Remove takes it out (PG 3-43).
func TestGNCWptOptions(t *testing.T) {
	u := newGNC(t)
	gncPlan(t, u, "YSBK", "YWOL")
	touchIn(u, gncFPLRow(0))
	wantPage(t, u, "WPT Options")
	shot(t, u, "gnc-wpt-options")
	touchIn(u, gwoAfter)
	wantPage(t, u, "Waypoint Identifier")
	typeGNC(t, u, "YSCN")
	touchIn(u, gncEnterKey)
	if got := planIdents(u); len(got) != 3 || got[1] != "YSCN" {
		t.Fatalf("plan %v after Insert After", got)
	}
	wantPage(t, u, "Active Flight Plan")
	u.top().(*fplPage).top = 0 // Add Waypoint kept the list scrolled to its end
	touchIn(u, gncFPLRow(1))
	touchIn(u, gwoInfo)
	if p, ok := u.top().(*gncWpt); !ok || p.w.Ident != "YSCN" {
		t.Fatalf("WPT Info opened %T", u.top())
	}
	touchIn(u, gncGeom.slotBack)
	wantPage(t, u, "Active Flight Plan")
	touchIn(u, gncFPLRow(1))
	touchIn(u, gwoRemove)
	if got := planIdents(u); len(got) != 2 || got[1] != "YWOL" {
		t.Fatalf("plan %v after Remove", got)
	}
}

// TestGNCCatalog: the catalog lists stored routes and Create New Catalog
// Route; Route Options edit, preview and activate a route (PG 3-39 to
// 3-42).
func TestGNCCatalog(t *testing.T) {
	u := newGNC(t)
	gncPlan(t, u, "YSBK", "YSCN")
	touchIn(u, gncGeom.slotMenu)
	touchIn(u, gmStore)
	u.Nav.DeletePlan()
	touchIn(u, gncGeom.slotMenu)
	touchIn(u, gmCatalog)
	wantPage(t, u, "Flight Plan Catalog")
	shot(t, u, "gnc-catalog")

	// Route Options > Edit: add YWOL to the stored route
	touchIn(u, gncCatKey(0))
	wantPage(t, u, "Route Options")
	shot(t, u, "gnc-route-options")
	touchIn(u, groEdit)
	wantPage(t, u, "Edit CTLG FPL")
	touchIn(u, gncFPLRow(2)) // Add Waypoint
	typeGNC(t, u, "YWOL")
	touchIn(u, gncEnterKey)
	if n := len(u.catalog[0].Waypoints); n != 3 {
		t.Fatalf("stored route has %d waypoints", n)
	}
	if len(planIdents(u)) != 0 {
		t.Fatal("editing the catalog changed the active plan")
	}
	shot(t, u, "gnc-catalog-edit")
	touchIn(u, gncGeom.slotMenu)
	wantPage(t, u, "CTLG FPL Menu")
	shot(t, u, "gnc-catalog-edit-menu")
	touchIn(u, gncGeom.slotBack)
	touchIn(u, gncGeom.slotBack)
	wantPage(t, u, "Flight Plan Catalog")

	// Copy, then Preview > ACTV
	touchIn(u, gncCatKey(0))
	touchIn(u, groCopy)
	if len(u.catalog) != 2 || u.catalog[1].Comment != "YSBK / YWOL 2" {
		t.Fatalf("copy: %d plans, comment %q", len(u.catalog), u.catalog[len(u.catalog)-1].Comment)
	}
	touchIn(u, gncCatKey(0))
	touchIn(u, groPreview)
	wantPage(t, u, "RTE Preview")
	shot(t, u, "gnc-rte-preview")
	touchIn(u, rpACTV)
	wantPage(t, u, "Active Flight Plan")
	if got := planIdents(u); len(got) != 3 || got[2] != "YWOL" {
		t.Fatalf("activated plan %v", got)
	}

	// Create New Catalog Route: kept once it has a waypoint
	touchIn(u, gncGeom.slotMenu)
	touchIn(u, gmCatalog)
	touchIn(u, gncCatRow(2))
	wantPage(t, u, "Edit CTLG FPL")
	touchIn(u, gncGeom.slotBack)
	if len(u.catalog) != 2 {
		t.Fatalf("an empty new route was stored: %d plans", len(u.catalog))
	}
	touchIn(u, gncCatRow(2))
	touchIn(u, gncFPLRow(0))
	typeGNC(t, u, "YSSY")
	touchIn(u, gncEnterKey)
	if len(u.catalog) != 3 || u.catalog[2].Waypoints[0].Ident != "YSSY" {
		t.Fatalf("new route not stored: %d plans", len(u.catalog))
	}
}

// TestGNCParallelTrack: Menu > Parallel Track, an offset, Activate; the
// menu key then turns it off (PG 3-37, 3-38).
func TestGNCParallelTrack(t *testing.T) {
	u := newGNC(t)
	gncPlan(t, u, "YSBK", "YSCN", "YWOL")
	if !u.Nav.PTKAllowed() {
		t.Fatalf("no parallel track on the active leg %d", u.Nav.ActiveIndex())
	}
	touchIn(u, gncGeom.slotMenu)
	touchIn(u, gmPTK)
	wantPage(t, u, "Parallel Track")
	shot(t, u, "gnc-ptk")
	touchIn(u, ptkOffset)
	typeNum(u, "5")
	u.Press(KeyPush)
	wantPage(t, u, "Parallel Track")
	touchIn(u, gncGeom.comKey) // Activate
	if got := u.Nav.ParallelTrack(); got != 5 {
		t.Fatalf("parallel track %v, want 5 NM right", got)
	}
	wantPage(t, u, "Active Flight Plan")
	shot(t, u, "gnc-ptk-fpl")
	touchIn(u, gncGeom.slotMenu)
	touchIn(u, gmPTK) // Deactivate PTK
	if u.Nav.ParallelTrack() != 0 {
		t.Fatal("Deactivate PTK left the offset")
	}
}
