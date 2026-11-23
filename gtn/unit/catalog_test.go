package unit

import (
	"path/filepath"
	"testing"

	"github.com/irai/fshub/gns/navdb"
)

func TestFlightPlanCatalog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plans.json")
	u := newTestUnit(t)
	if err := u.LoadCatalog(path); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"YSBK", "YSCN"} {
		u.Nav.InsertWaypoint(len(planIdents(u)), u.DB.Find(id, u.state.Pos)[0])
	}
	tapTile(u, 1, 1) // Flight Plan
	u.Touch(centre(slotMenu))
	shot(t, u, "140-fpl-menu")
	u.Touch(centre(fplMenuKey(0))) // Store
	if len(u.catalog) != 1 || u.catalog[0].Name() != "YSBK / YSCN" {
		t.Fatalf("catalog %v", u.catalog)
	}

	// a new unit reads it back
	u2 := newTestUnit(t)
	if err := u2.LoadCatalog(path); err != nil {
		t.Fatal(err)
	}
	if len(u2.catalog) != 1 || len(u2.catalog[0].Waypoints) != 2 || u2.catalog[0].Waypoints[1].Kind != navdb.Airport {
		t.Fatalf("reloaded catalog %v", u2.catalog)
	}

	// Catalog > the plan > Invert & Activate
	u.Nav.DeletePlan()
	u.Touch(centre(slotMenu))
	u.Touch(centre(fplMenuKey(1))) // Catalog
	if _, ok := u.top().(*catalogPage); !ok {
		t.Fatalf("Catalog key opened %q", u.Page())
	}
	shot(t, u, "141-catalog")
	u.Touch(centre(catalogRow(0)))
	shot(t, u, "142-catalog-options")
	u.Touch(centre(catalogOption(1))) // Invert & Activate
	if got := planIdents(u); len(got) != 2 || got[0] != "YSCN" || got[1] != "YSBK" {
		t.Fatalf("active plan %v, want YSCN YSBK", got)
	}
	if u.Page() != "Active Flight Plan" {
		t.Fatalf("activating shows %q", u.Page())
	}
	if u.catalog[0].Waypoints[0].Ident != "YSBK" {
		t.Fatal("inverting must not change the stored plan")
	}

	// Preview, Copy, Delete
	u.Touch(centre(slotMenu))
	u.Touch(centre(fplMenuKey(1)))
	u.Touch(centre(catalogRow(0)))
	u.Touch(centre(catalogOption(2))) // Preview
	if _, ok := u.top().(*planPreview); !ok {
		t.Fatalf("Preview opened %q", u.Page())
	}
	shot(t, u, "143-catalog-preview")
	u.Touch(centre(slotBack))
	u.Touch(centre(catalogRow(0)))
	u.Touch(centre(catalogOption(3))) // Copy
	if len(u.catalog) != 2 {
		t.Fatalf("after Copy: %d plans", len(u.catalog))
	}
	u.Touch(centre(catalogRow(1)))
	u.Touch(centre(catalogOption(4))) // Delete
	if len(u.catalog) != 1 {
		t.Fatalf("after Delete: %d plans", len(u.catalog))
	}
	u3 := newTestUnit(t)
	u3.LoadCatalog(path)
	if len(u3.catalog) != 1 {
		t.Fatalf("saved catalog has %d plans", len(u3.catalog))
	}
}
