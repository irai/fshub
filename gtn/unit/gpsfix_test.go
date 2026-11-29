package unit

import (
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
)

// feedIntegrity gives the unit a position at Bankstown with the receiver's
// integrity report.
func feedIntegrity(t *testing.T, u *Unit, in nav.Integrity) {
	t.Helper()
	ysbk := u.DB.Find("YSBK", geo.LatLon{})
	if len(ysbk) == 0 {
		t.Fatal("demo data has no YSBK")
	}
	u.Update(nav.State{Valid: true, Pos: ysbk[0].Pos, TrackTrue: 284, MagVar: 12.5, AltFt: 30, Time: time.Now().UTC(), Integrity: in})
}

// TestGPSStatusShowsFailures: the GPS Status and SBAS Providers pages show
// the receiver's report, so the instructor's GPS failures are seen there.
// The values are those the gateway's GPS sensor panel sends
// (panels/sim/sensors.go).
func TestGPSStatusShowsFailures(t *testing.T) {
	for _, c := range []struct {
		name string
		in   nav.Integrity
		want gpsFix
	}{
		{"not reported", nav.Integrity{},
			gpsFix{"3D Nav", "__.__ NM", "___ FT", "___ FT", "", "No SBAS data", false}},
		{"healthy", nav.Integrity{Known: true, SBAS: true, HPLm: 8, VPLm: 12},
			gpsFix{"3D Diff Nav", "0.01 NM", "9 FT", "13 FT", "", "SBAS in use", true}},
		{"sbas", nav.Integrity{Known: true, HPLm: 250, VPLm: 99999},
			gpsFix{"3D Nav", "0.04 NM", "273 FT", "___ FT", "SBAS not available", "SBAS not available", false}},
		{"integrity", nav.Integrity{Known: true, HPLm: 99999, VPLm: 99999},
			gpsFix{"3D Nav", "__.__ NM", "___ FT", "___ FT", "GPS integrity lost", "SBAS not available", false}},
	} {
		u := newGTN635(t)
		feedIntegrity(t, u, c.in)
		if got := u.fix(); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.name, got, c.want)
		}
		openTile(u, 2, 3)
		tapTile(u, 0, 1)
		if u.Page() != "System - GPS Status" {
			t.Fatalf("opened %q", u.Page())
		}
		shot(t, u, "gtn635-gps-status-"+safeName(c.name))
		u.Touch(centre(slotMenu))
		shot(t, u, "gtn635-sbas-"+safeName(c.name))

		g := newGNC(t)
		feedIntegrity(t, g, c.in)
		tapGNCTile(t, g, "System")
		tapGNCTile(t, g, "GPS\nStatus")
		if got := g.fix(); got != c.want {
			t.Errorf("GNC %s: %+v, want %+v", c.name, got, c.want)
		}
		shot(t, g, "gnc-gps-status-"+safeName(c.name))
	}

	// no position: acquiring
	u := New(newGTN635(t).DB)
	if got := u.fix(); got.solution != "Acquiring" || got.note != "" {
		t.Errorf("no position: %+v", got)
	}
}

// TestSBASProvidersOff: with every SBAS provider turned off the unit
// navigates without SBAS (PG 15.2.2), which is what downgrades an LPV
// (gns/nav integrity.go). Turning off only some changes nothing: fshub
// does not know which provider covers the aircraft.
func TestSBASProvidersOff(t *testing.T) {
	u := newGTN635(t)
	healthy := nav.Integrity{Known: true, SBAS: true, HPLm: 8, VPLm: 12}
	u.gsys.sbasOff = [4]bool{true, true, true, false}
	feedIntegrity(t, u, healthy)
	if !u.state.Integrity.SBAS || !u.fix().sbasOK {
		t.Fatal("SBAS lost with one provider still on")
	}
	u.gsys.sbasOff = [4]bool{true, true, true, true}
	feedIntegrity(t, u, healthy)
	in, f := u.state.Integrity, u.fix()
	if in.SBAS || in.VPLm < fixNoBound || in.HPLm != 8 {
		t.Fatalf("all providers off: %+v", in)
	}
	if f.solution != "3D Nav" || f.sbas != "SBAS off: all providers disabled" || f.vfom != "___ FT" {
		t.Fatalf("all providers off: %+v", f)
	}
	// with no report from the receiver the setting changes nothing
	feedIntegrity(t, u, nav.Integrity{})
	if u.state.Integrity.Known {
		t.Fatal("an integrity report invented from the SBAS setting")
	}
}
