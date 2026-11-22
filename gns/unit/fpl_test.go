package unit

import (
	"path/filepath"
	"testing"

	"github.com/irai/fshub/gns/navdb"
)

func TestFPLCursorStartsOnEmptyRow(t *testing.T) {
	u := newTestUnit(t)
	u.Press(KeyFPL)
	u.Press(KeyRightPush) // empty plan: cursor on the comment line (trainer)
	u.mu.Lock()
	sel0 := u.overlay.(*fplGroup).active.sel
	u.mu.Unlock()
	if sel0 != -1 {
		t.Fatalf("empty plan cursor row %d, want the comment line", sel0)
	}
	u.Turn(RightOuter, 1)
	spell(u, "YSBK")
	u.Press(KeyENT)
	u.Press(KeyRightPush) // cursor off
	u.Press(KeyRightPush) // cursor on again: first empty row (trainer)
	u.mu.Lock()
	sel := u.overlay.(*fplGroup).active.sel
	u.mu.Unlock()
	if sel != 1 {
		t.Fatalf("cursor row %d, want 1 (first empty row)", sel)
	}
}

func TestCatalogStoreEditActivatePersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "catalog.json")
	u := newTestUnit(t)
	if err := u.LoadCatalog(path); err != nil {
		t.Fatal(err)
	}

	// FPL, small knob to the catalog page, MENU > Create New Flight Plan?
	u.Press(KeyFPL)
	u.Turn(RightInner, 1)
	if _, title := u.Page(); title != "FPL" {
		t.Fatalf("page %s", title)
	}
	u.Press(KeyMENU)
	u.Press(KeyENT) // first item without a cursor: Create New Flight Plan?
	for _, id := range []string{"YSBK", "YWOL", "YSCB"} {
		spell(u, id)
		u.Press(KeyENT)
	}
	u.Press(KeyRightPush) // back to the catalog
	u.mu.Lock()
	fp := u.catalog[0]
	editing := u.overlay.(*fplGroup).catalog.edit != nil
	u.mu.Unlock()
	if fp == nil || len(fp.Waypoints) != 3 || fp.Name() != "YSBK / YSCB" || editing {
		t.Fatalf("catalog[0] = %v (editing %v)", fp, editing)
	}

	// cursor on plan 01, MENU > Invert & Activate FPL?
	u.Press(KeyRightPush)
	u.Press(KeyMENU)
	// the menu reopens on Create New Flight Plan? (last used on this page);
	// one up is Invert & Activate FPL?
	u.Turn(RightOuter, -1)
	u.Press(KeyENT)
	if p := u.Nav.Plan(); p == nil || p.Name() != "YSCB / YSBK" {
		t.Fatalf("active plan %v", p)
	}
	if fp.Name() != "YSBK / YSCB" {
		t.Fatal("stored plan changed by invert & activate")
	}

	// a fresh unit loads the saved catalog
	u2 := New(navdb.Demo())
	if err := u2.LoadCatalog(path); err != nil {
		t.Fatal(err)
	}
	if got := u2.catalog[0]; got == nil || got.Name() != "YSBK / YSCB" || got.Waypoints[1] != u2.DB.Find("YWOL", got.Waypoints[1].Pos)[0] {
		t.Fatalf("reloaded catalog %v", got)
	}
}
