package unit

import (
	"testing"
	"time"

	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

func openSystem(t *testing.T, u *Unit) {
	t.Helper()
	u.Press(KeyHome)
	u.Touch(rightKeys.Max.X-20, rightKeys.Min.Y+20) // Down
	tapTile(u, 1, 3)
	if u.Page() != "System" {
		t.Fatalf("System tile opened %q", u.Page())
	}
}

// tapChoice touches choice i of a choicePage.
func tapChoice(t *testing.T, u *Unit, i int) {
	t.Helper()
	if _, ok := u.top().(*choicePage); !ok {
		t.Fatalf("not a choice page: %q", u.Page())
	}
	col, row := i%2, i/2
	u.Touch(mainRect.Min.X+120+col*175, mainRect.Min.Y+65+row*72)
}

func TestSystemSetup(t *testing.T) {
	u := newTestUnit(t)
	openSystem(t, u)
	shot(t, u, "110-system")
	tapTile(u, 0, 3) // Setup
	if u.Page() != "System - Setup" {
		t.Fatalf("Setup tile opened %q", u.Page())
	}
	shot(t, u, "111-setup")

	// CDI scale 1.0 NM: en route full scale is 1.0 instead of 2.0
	u.Touch(centre(setupTiles[0]))
	u.Touch(277, 96) // CDI Scale key
	tapChoice(t, u, 2)
	if u.Nav.CDIScale != nav.CDI1_0 {
		t.Fatalf("CDI scale %v", u.Nav.CDIScale)
	}
	shot(t, u, "112-setup-cdi")
	u.Touch(centre(slotBack))

	// local offset +11:00 and the 24 hour clock
	fakeClock(u, time.Date(2026, 11, 23, 1, 0, 0, 0, time.UTC))
	u.Touch(centre(setupTiles[1]))
	u.Touch(277, 128) // Local Offset
	typeNum(u, "1100")
	u.Press(KeyPush)
	if u.setup.localOffset != 11*time.Hour {
		t.Fatalf("offset %v", u.setup.localOffset)
	}
	if s, z := u.clock(u.now()); s != "12:00" || z != "LCL" {
		t.Fatalf("clock %s %s, want 12:00 LCL", s, z)
	}
	shot(t, u, "113-setup-time")
	u.Touch(277, 202) // Time Format
	tapChoice(t, u, 2)
	if s, z := u.clock(u.now()); s != "01:00" || z != "UTC" {
		t.Fatalf("clock %s %s, want 01:00 UTC", s, z)
	}
	u.Touch(centre(slotBack))

	// keyboard ABC
	u.Touch(centre(setupRow2[1]))
	if !u.setup.abcKeys {
		t.Fatal("Keyboard key did not switch to ABC")
	}
}

func TestNearestAirportCriteria(t *testing.T) {
	u := newTestUnit(t)
	has := func(id string) bool {
		for _, n := range u.nearest[navdb.Airport] {
			if n.W.Ident == id {
				return true
			}
		}
		return false
	}
	if !has("YSBK") {
		t.Fatal("YSBK should be listed by default")
	}
	u.setup.rwySurface, u.setup.minRwyFt = surfaceHard, 5000
	u.nearestAt = time.Time{}
	u.Update(u.state)
	if has("YSBK") || !has("YSSY") {
		t.Fatal("hard runways of 5000 ft: YSBK (4669 ft) out, YSSY in")
	}
	openSystem(t, u)
	tapTile(u, 0, 3)
	u.Touch(centre(setupTiles[2]))
	shot(t, u, "114-setup-nearest")
}

func TestUserFields(t *testing.T) {
	u := newTestUnit(t)
	openSystem(t, u)
	tapTile(u, 1, 1) // User Fields
	if _, ok := u.top().(*userFieldsPage); !ok {
		t.Fatalf("User Fields tile opened %q", u.Page())
	}
	u.Touch(277, 96) // Upper Field
	if _, ok := u.top().(*fieldPage); !ok {
		t.Fatalf("Upper Field opened %q", u.Page())
	}
	// GS is the fifth field type: column 0 of the second row
	u.Touch(mainRect.Min.X+12+48, mainRect.Min.Y+28+52+23)
	if u.barFields[0] != fGS {
		t.Fatalf("upper field %v, want GS", u.barFields[0].label())
	}
	shot(t, u, "115-user-fields")
}
