package unit

import (
	"image"
	"testing"
)

// fplUnit is a GTN 635 with the plan YSBK -> YSCN, showing the flight plan.
func fplUnit(t *testing.T) *Unit {
	t.Helper()
	u := newGTN635(t)
	for _, id := range []string{"YSBK", "YSCN"} {
		u.Nav.InsertWaypoint(len(planIdents(u)), u.DB.Find(id, u.state.Pos)[0])
	}
	u.sol = u.Nav.Update(u.state)
	tapTile(u, 1, 1)
	return u
}

// TestGTNFPLPage: the first waypoint has no ALT key or data; DTK over DIS
// by default; the active waypoint opens its options page (trainer).
func TestGTNFPLPage(t *testing.T) {
	u := fplUnit(t)
	shot(t, u, "gfpl-page")
	if u.fplCols != [2]fplField{fplDTK, fplDIS} {
		t.Fatalf("fields %v", u.fplCols)
	}
	// the first row's ALT area is not a key
	u.Touch(fplRow.Min.X+fplIdent+40, fplRow.Min.Y+30)
	if u.Page() != "Active Flight Plan" {
		t.Fatalf("first row ALT opened %q", u.Page())
	}
	u.Touch(fplRow.Min.X+40, fplRow.Min.Y+fplPitch+20) // YSCN
	if u.Page() != "YSCN – Waypoint Options" {
		t.Fatalf("waypoint opened %q", u.Page())
	}
	shot(t, u, "gfpl-options")

	// Activate Leg asks first; Cancel returns to the options
	u.Touch(centre(gwoLegG))
	if u.Page() != "Activate Leg?" {
		t.Fatalf("Activate Leg opened %q", u.Page())
	}
	shot(t, u, "gfpl-activate")
	u.Touch(centre(slotBack))
	if u.Page() != "YSCN – Waypoint Options" {
		t.Fatalf("Cancel returned to %q", u.Page())
	}
	// Remove asks, OK removes and shows the plan
	u.Touch(centre(gwoRemoveG))
	if u.Page() != "Remove YSCN?" {
		t.Fatalf("Remove opened %q", u.Page())
	}
	shot(t, u, "gfpl-remove")
	u.Touch(centre(gtnConfirmOK))
	if got := planIdents(u); len(got) != 1 || u.Page() != "Active Flight Plan" {
		t.Fatalf("after Remove: %v on %q", got, u.Page())
	}
	// the first waypoint cannot be the leg to activate
	u.Touch(fplRow.Min.X+40, fplRow.Min.Y+20)
	u.Touch(centre(gwoLegG))
	if u.Page() != "YSBK – Waypoint Options" {
		t.Fatal("Activate Leg on the first waypoint")
	}
}

// TestGTNCatalogNewRoute: Create New Catalog Route edits an empty plan; its
// first waypoint stores it (trainer).
func TestGTNCatalogNewRoute(t *testing.T) {
	u := fplUnit(t)
	u.Touch(centre(slotMenu))
	u.Touch(centre(gfmCatalog))
	u.Touch(centre(catalogRow(0))) // Create New Catalog Route
	p, ok := u.top().(*fplPage)
	if !ok || p.cat == nil {
		t.Fatalf("Create New opened %q", u.Page())
	}
	u.Touch(fplRow.Min.X+50, fplRow.Min.Y+20) // Add Waypoint
	typeIdent(t, u, "YSCN")
	u.Press(KeyPush)
	if len(u.catalog) != 1 || u.catalog[0].Waypoints[0].Ident != "YSCN" {
		t.Fatalf("catalog %v", u.catalog)
	}
	if got := planIdents(u); len(got) != 2 {
		t.Fatalf("the active plan changed: %v", got)
	}
	shot(t, u, "gfpl-catalog-new")
}

// TestGTNFPLMenu: the menu is a page; its keys open pages that return to
// the flight plan (trainer).
func TestGTNFPLMenu(t *testing.T) {
	u := fplUnit(t)
	u.Touch(centre(slotMenu))
	if u.Page() != "Active Flight Plan Menu" {
		t.Fatalf("Menu opened %q", u.Page())
	}
	shot(t, u, "gfpl-menu")

	// Data Fields: Select Field Type, ETA for the bottom field
	u.Touch(centre(gfmFields))
	if u.Page() != "Configure Flight Plan Data Fields" {
		t.Fatalf("Data Fields opened %q", u.Page())
	}
	shot(t, u, "gfpl-fields")
	u.Touch(centre(gffKeys[1]))
	l, ok := u.top().(*listPage)
	if !ok || l.heading != "Select Field Type" || l.sel != 2 || l.top != 1 {
		t.Fatalf("field list %q", u.Page())
	}
	shot(t, u, "gfpl-field-list")
	u.Touch(centre(listRow.Add(image.Pt(0, 2*listPitch)))) // CUM, DIS, [DTK]
	if u.fplCols[1] != fplDTK {
		t.Fatalf("bottom field %v", u.fplCols[1])
	}
	u.Touch(centre(rightKeys)) // Restore Defaults
	if u.fplCols != defaultGTNFPLCols {
		t.Fatal("Restore Defaults")
	}
	u.Touch(centre(slotBack))
	if u.Page() != "Active Flight Plan" {
		t.Fatalf("Back from Data Fields to %q", u.Page())
	}

	// Preview
	u.Touch(centre(slotMenu))
	u.Touch(centre(gfmPreview))
	if u.Page() != "Flight Plan Preview" {
		t.Fatalf("Preview opened %q", u.Page())
	}
	shot(t, u, "gfpl-preview")
	u.Touch(centre(slotBack))

	// Parallel Track
	u.Touch(centre(slotMenu))
	u.Touch(centre(gfmPTK))
	if u.Page() != "Parallel Track" {
		t.Fatalf("Parallel Track opened %q", u.Page())
	}
	shot(t, u, "gfpl-ptk")
	u.Touch(centre(slotBack))

	// Delete: Cancel returns to the menu, OK empties the plan
	u.Touch(centre(slotMenu))
	u.Touch(centre(gfmDelete))
	shot(t, u, "gfpl-delete")
	u.Touch(centre(slotBack))
	if u.Page() != "Active Flight Plan Menu" {
		t.Fatalf("Cancel returned to %q", u.Page())
	}
	u.Touch(centre(gfmDelete))
	u.Touch(centre(gtnConfirmOK))
	if u.Nav.Plan() != nil && len(u.Nav.Plan().Waypoints) > 0 || u.Page() != "Active Flight Plan" {
		t.Fatalf("after Delete: %v on %q", planIdents(u), u.Page())
	}
}
