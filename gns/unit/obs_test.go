package unit

import (
	"math"
	"testing"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
)

func TestOBSPageSetsCourse(t *testing.T) {
	u := newTestUnit(t)
	u.Press(KeyDirect)
	spell(u, "YSCN")
	u.Press(KeyENT)
	u.Press(KeyENT)
	u.Hold(KeyCLR) // Default NAV
	u.Press(KeyOBS)
	u.Press(KeyMENU)
	u.mu.Lock()
	first := u.menu.items[0].label
	u.mu.Unlock()
	if first != "Set OBS Course?" {
		t.Fatalf("menu starts with %q", first)
	}
	u.Press(KeyENT)
	if _, p := u.Page(); p != "OBS" {
		t.Fatalf("page %s", p)
	}
	_, before := u.Nav.OBS()
	u.Turn(RightOuter, 2) // +20°
	u.Turn(RightInner, -3)
	_, after := u.Nav.OBS()
	if math.Abs(geo.Norm180(after-before-17)) > 0.01 {
		t.Fatalf("course %0.f -> %.0f, want +17", before, after)
	}
	u.Draw()
	u.Press(KeyENT)
	u.Update(nav.State{Valid: true, Pos: geo.LatLon{Lat: -33.93, Lon: 151.0}, GSKt: 110, TrackTrue: 180, MagVar: 12.8})
	if sol := u.Solution(); math.Abs(geo.Norm180(sol.DTKMag-after)) > 0.5 {
		t.Fatalf("DTK %.0f, OBS course %.0f", sol.DTKMag, after)
	}
}
