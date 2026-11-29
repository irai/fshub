package unit

import (
	"image"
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
		touchIn(g, gncGeom.slotMenu) // SBAS
		if g.Page() != "SBAS Providers" {
			t.Fatalf("GNC SBAS key opened %q", g.Page())
		}
		shot(t, g, "gnc-sbas-"+safeName(c.name))

		// the GTN 625 has the 635's pages
		k := newTestUnit(t)
		feedIntegrity(t, k, c.in)
		if got := k.fix(); got != c.want {
			t.Errorf("GTN 625 %s: %+v, want %+v", c.name, got, c.want)
		}
		k.push(&gtnGPSStatusPage{})
		shot(t, k, "gtn625-gps-status-"+safeName(c.name))
		k.Touch(centre(slotMenu))
		if k.Page() != "SBAS Providers" {
			t.Fatalf("GTN 625 SBAS key opened %q", k.Page())
		}
		shot(t, k, "gtn625-sbas-"+safeName(c.name))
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
	if in.SBAS || in.VPLm < nav.NoBoundM || in.HPLm != 8 {
		t.Fatalf("all providers off: %+v", in)
	}
	if f.solution != "3D Nav" || f.sbas != "SBAS off: all providers disabled" || f.vfom != "___ FT" {
		t.Fatalf("all providers off: %+v", f)
	}
	// the GNC's SBAS page turns the same providers off
	g := newGNC(t)
	feedIntegrity(t, g, healthy)
	g.push(&gncSBASPage{})
	for _, pt := range []image.Point{{185, 36}, {371, 36}, {185, 100}, {371, 100}} {
		g.DrawScaled(1) // lays out the keys
		g.Touch(pt.X, pt.Y)
	}
	feedIntegrity(t, g, healthy)
	if g.gsys.sbasOff != [4]bool{true, true, true, true} || g.state.Integrity.SBAS {
		t.Fatalf("GNC providers off: %v, SBAS %v", g.gsys.sbasOff, g.state.Integrity.SBAS)
	}
	// with no report from the receiver the setting changes nothing
	feedIntegrity(t, u, nav.Integrity{})
	if u.state.Integrity.Known {
		t.Fatal("an integrity report invented from the SBAS setting")
	}
}

// TestRAIMPredictionFollowsReceiver: Compute RAIM takes the receiver's
// state. RAIM does not need SBAS, so SBAS lost still predicts it
// available; with no horizontal bound it is not. The result is the one
// computed: a failure set afterwards needs a new Compute RAIM.
func TestRAIMPredictionFollowsReceiver(t *testing.T) {
	healthy := nav.Integrity{Known: true, SBAS: true, HPLm: 8, VPLm: 12}
	lost := nav.Integrity{Known: true, HPLm: 99999, VPLm: 99999}
	for _, c := range []struct {
		name string
		in   nav.Integrity
		want string
		warn bool
	}{
		{"not reported", nav.Integrity{}, "RAIM Available", false},
		{"healthy", healthy, "RAIM Available", false},
		{"sbas", nav.Integrity{Known: true, HPLm: 250, VPLm: 99999}, "RAIM Available", false},
		{"integrity", lost, "RAIM Not Available", true},
	} {
		for _, model := range []string{"gnc", "gtn635", "gtn625"} {
			u := map[string]func(*testing.T) *Unit{"gnc": newGNC, "gtn635": newGTN635, "gtn625": newTestUnit}[model](t)
			now := time.Now()
			u.now = func() time.Time { return now }
			feedIntegrity(t, u, c.in)
			p := newRAIMPage(u)
			p.wpt = u.DB.Find("YSSY", geo.LatLon{})[0]
			if model == "gnc" {
				u.push(p)
			} else {
				u.push(gtnRAIMPage{p})
			}
			if st, _ := p.status(u); st != "____" {
				t.Fatalf("%s %s before computing: %q", model, c.name, st)
			}
			p.compute(u)
			if st, _ := p.status(u); st != "Computing" {
				t.Fatalf("%s %s: %q, want Computing", model, c.name, st)
			}
			now = now.Add(3 * time.Second)
			if st, warn := p.status(u); st != c.want || warn != c.warn {
				t.Errorf("%s %s: %q warn %v, want %q %v", model, c.name, st, warn, c.want, c.warn)
			}
			shot(t, u, model+"-raim-"+safeName(c.name))
			// a later failure does not change a computed result
			feedIntegrity(t, u, lost)
			if st, _ := p.status(u); st != c.want {
				t.Errorf("%s %s after a later failure: %q", model, c.name, st)
			}
		}
	}
}
