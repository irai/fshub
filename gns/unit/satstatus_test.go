package unit

import (
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
)

func feedIntegrity(u *Unit, in nav.Integrity) {
	u.Update(nav.State{Valid: true, Pos: geo.LatLon{Lat: -33.93, Lon: 151.0}, GSKt: 110, TrackTrue: 180, MagVar: 12.8, AltFt: 2500, Time: time.Unix(0, 0).UTC(), Integrity: in})
}

// openPage turns to a page of the NAV or AUX group as a pilot would.
func openPage(t *testing.T, u *Unit, group, title string) {
	t.Helper()
	u.Hold(KeyCLR)
	u.Turn(RightOuter, -10)
	for i := 0; i < int(groupCount); i++ {
		if g, _ := u.Page(); g == group {
			break
		}
		u.Turn(RightOuter, 1)
	}
	u.Turn(RightInner, -20)
	for i := 0; i < 12; i++ {
		if g, p := u.Page(); g == group && p == title {
			return
		}
		u.Turn(RightInner, 1)
	}
	t.Fatalf("no page %s / %s", group, title)
}

func saveShot(t *testing.T, u *Unit, name string) {
	dir := os.Getenv("GNS_SCREENSHOTS")
	if dir == "" {
		u.Draw()
		return
	}
	f, err := os.Create(filepath.Join(dir, name+".png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	png.Encode(f, u.DrawScaled(2))
}

// TestSatelliteStatusShowsFailures: the Satellite Status page (500W PG
// section 3) shows the receiver's report, so the instructor's GPS failures
// are seen there. The values are those the gateway's GPS sensor panel
// sends (panels/sim/sensors.go).
func TestSatelliteStatusShowsFailures(t *testing.T) {
	for _, c := range []struct {
		name string
		in   nav.Integrity
		want satFix
	}{
		{"not reported", nav.Integrity{}, satFix{"3D NAV", "__.__nm", "____ft", "____ft", ""}},
		{"healthy", nav.Integrity{Known: true, SBAS: true, HPLm: 8, VPLm: 12}, satFix{"3D DIFF NAV", "0.01nm", "9ft", "13ft", ""}},
		{"sbas", nav.Integrity{Known: true, HPLm: 250, VPLm: 99999}, satFix{"3D NAV", "0.04nm", "273ft", "____ft", "SBAS NOT AVAILABLE"}},
		{"integrity", nav.Integrity{Known: true, HPLm: 99999, VPLm: 99999}, satFix{"3D NAV", "__.__nm", "____ft", "____ft", "GPS INTEGRITY LOST"}},
	} {
		u := newTestUnit(t)
		feedIntegrity(u, c.in)
		if got := u.satFix(); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
		openPage(t, u, "NAV", "SATELLITE STATUS")
		saveShot(t, u, "gns-satellite-"+strings.ReplaceAll(c.name, " ", "-"))
	}
	u := New(newTestUnit(t).DB)
	if got := u.satFix(); got.status != "ACQUIRING" || got.note != "" {
		t.Errorf("no position: %+v", got)
	}
}

// TestSBASSelection: AUX Setup 2 turns the SBAS providers off with the
// cursor and the small knob. With every provider off the unit navigates
// without SBAS, which is what downgrades an LPV (gns/nav integrity.go);
// with one still on, or no report from the receiver, nothing changes.
func TestSBASSelection(t *testing.T) {
	u := newTestUnit(t)
	healthy := nav.Integrity{Known: true, SBAS: true, HPLm: 8, VPLm: 12}
	feedIntegrity(u, healthy)
	openPage(t, u, "AUX", "SETUP 2")
	u.Press(KeyRightPush)               // cursor on
	u.Turn(RightOuter, setup2FieldSBAS) // to WAAS
	for i := range sbasNames {
		if i == len(sbasNames)-1 {
			feedIntegrity(u, healthy)
			if !u.state.Integrity.SBAS {
				t.Fatal("SBAS lost with one provider still on")
			}
		}
		u.Turn(RightInner, 1) // off
		u.Turn(RightOuter, 1)
	}
	if u.setup.sbasOff != [4]bool{true, true, true, true} {
		t.Fatalf("providers off: %v", u.setup.sbasOff)
	}
	saveShot(t, u, "gns-setup2-sbas-off")
	feedIntegrity(u, healthy)
	in, f := u.state.Integrity, u.satFix()
	if in.SBAS || in.VPLm < nav.NoBoundM || in.HPLm != 8 {
		t.Fatalf("all providers off: %+v", in)
	}
	if f.status != "3D NAV" || f.vfom != "____ft" || f.note != "SBAS OFF (SETUP 2)" {
		t.Fatalf("all providers off: %+v", f)
	}
	feedIntegrity(u, nav.Integrity{})
	if u.state.Integrity.Known {
		t.Fatal("an integrity report invented from the SBAS setting")
	}
}
