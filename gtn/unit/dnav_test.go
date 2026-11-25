package unit

import (
	"image"
	"testing"
)

// TestDNavConfigure follows the trainer: Menu > Configure User Fields, touch
// a field, choose from Select User Field, Back; then Restore Defaults
// (PG 1.11.1).
func TestDNavConfigure(t *testing.T) {
	u := newGTN635(t)
	tapTile(u, 1, 0)
	if u.Page() != "Default Navigation" {
		t.Fatalf("on %q", u.Page())
	}
	p := u.top().(*dnavPage)
	// outside configuring, touching a data field does nothing (trainer)
	u.Touch(dnavX[0], dnavY[0]+20)
	if u.Page() != "Default Navigation" {
		t.Fatalf("touching DIS opened %q", u.Page())
	}
	u.Touch(centre(slotMenu))
	if !p.menu {
		t.Fatal("Menu did not open the Default Navigation Menu")
	}
	shot(t, u, "dnav-menu")
	u.Touch(centre(dnavCfgKey))
	if !p.config {
		t.Fatal("Configure User Fields")
	}
	shot(t, u, "dnav-config")

	// bottom row (GS): data only, the list opens on GS
	u.Touch(centre(dnavFieldKey(3, true)))
	sp, ok := u.top().(*userFieldPage)
	if !ok || u.Page() != "Select User Field" {
		t.Fatalf("field key opened %q", u.Page())
	}
	if sp.allowFP {
		t.Fatal("bottom row allows functions and pages")
	}
	shot(t, u, "dnav-select-gs")
	u.Touch(centre(ufTabs[2])) // Page: greyed out
	if sp.tab != ufData {
		t.Fatal("Page tab opened for a bottom field")
	}
	u.Touch(centre(ufRow)) // the row above GS: Fuel Flow
	if f := u.dnavFields[3]; f.kind != ufData || f.f != fFuelFlow {
		t.Fatalf("GS field became %+v", f)
	}
	if u.Page() != "Default Navigation" || !p.config {
		t.Fatal("choosing should return to configuring")
	}

	// top left: Function > Generic Timer Controls
	u.Touch(centre(dnavFieldKey(0, true)))
	u.Touch(centre(ufTabs[1]))
	shot(t, u, "dnav-select-function")
	u.Touch(centre(ufRow))
	// top middle: Page > Flight Plan (the second row; DFLT NAV is grey)
	u.Touch(centre(dnavFieldKey(1, true)))
	u.Touch(centre(ufTabs[2]))
	shot(t, u, "dnav-select-page")
	u.Touch(centre(ufRow)) // DFLT NAV: not allowed
	if u.Page() != "Select User Field" {
		t.Fatal("DFLT NAV was accepted")
	}
	u.Touch(centre(ufRow.Add(image.Pt(0, listPitch))))
	// top right: Function > OBS
	u.Touch(centre(dnavFieldKey(2, true)))
	u.Touch(centre(ufTabs[1]))
	u.Touch(centre(ufRow.Add(image.Pt(0, listPitch))))
	shot(t, u, "dnav-config-keys")
	u.Touch(centre(slotBack))
	if p.config {
		t.Fatal("Back did not leave configuring")
	}
	shot(t, u, "dnav-keys")

	// GEN Timer key opens Generic Timer Controls
	u.Touch(centre(dnavFieldKey(0, false)))
	if !p.timer {
		t.Fatal("GEN Timer key")
	}
	shot(t, u, "dnav-timer")
	u.Touch(centre(dnavTimeKey[0])) // Start
	if !u.timers.genRunning {
		t.Fatal("Start")
	}
	u.Touch(centre(slotBack))
	// Flight Plan key opens the flight plan
	u.Touch(centre(dnavFieldKey(1, false)))
	if u.Page() != "Active Flight Plan" {
		t.Fatalf("Flight Plan key opened %q", u.Page())
	}
	u.back()

	// Restore Defaults
	u.Touch(centre(slotMenu))
	u.Touch(centre(dnavDefKey))
	if u.dnavFields != defaultDNavFields || p.menu {
		t.Fatalf("Restore Defaults: %+v", u.dnavFields)
	}
}

// TestDNavDataList: the Data list is the trainer's, with OFF last.
func TestDNavDataList(t *testing.T) {
	f := userField{kind: ufData, f: fDIS}
	p := newUserFieldPage(&f, true)
	items := p.items()
	if len(items) != 27 || items[0].text != "ACTV WPT – Active Waypoint" || items[26].text != "OFF – Do Not Display Data Field" {
		t.Fatalf("%d items: first %q, last %q", len(items), items[0].text, items[len(items)-1].text)
	}
	if p.top != 2 { // DIS centred
		t.Fatalf("list starts at %d", p.top)
	}
	p.tab = ufPage
	if n := len(p.items()); n != 26 {
		t.Fatalf("%d pages", n)
	}
}

// TestDNavMapBack: Map from Default Navigation, then Back, returns to
// Default Navigation (trainer).
func TestDNavMapBack(t *testing.T) {
	u := newGTN635(t)
	tapTile(u, 1, 0)
	u.Touch(centre(rightKeys)) // Map
	if u.Page() != "Map" {
		t.Fatalf("Map key opened %q", u.Page())
	}
	u.Touch(centre(slotBack))
	if u.Page() != "Default Navigation" {
		t.Fatalf("Back from the map went to %q", u.Page())
	}
}
