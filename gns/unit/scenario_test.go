package unit

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// TestTrainerScenarioYSBK reproduces the scenario used for the side-by-side
// check against the trainer (gns/checks): aircraft stationary at YSBK,
// track 347°M, Direct-To YSCN. Writes PNGs to GNS_SCREENSHOTS if set.
func TestTrainerScenarioYSBK(t *testing.T) {
	u := New(navdb.Demo())
	ysbk := u.DB.Find("YSBK", geo.LatLon{})[0]
	st := nav.State{Valid: true, Pos: ysbk.Pos, GSKt: 0, TrackTrue: 347 + 12.8, MagVar: 12.8, Time: time.Unix(0, 0).UTC()}
	u.Update(st)

	dir := os.Getenv("GNS_SCREENSHOTS")
	save := func(name string) {
		img := u.Draw()
		if dir == "" {
			return
		}
		f, err := os.Create(filepath.Join(dir, "ours_"+name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		png.Encode(f, img)
	}

	save("map") // power-up lands on the Map page
	u.Turn(RightInner, -1)
	save("nav_nodest")
	u.Press(KeyDirect)
	save("direct_blank")
	spell(u, "YSCN")
	save("direct_yscn")
	u.Press(KeyENT)
	save("direct_activate")
	u.Press(KeyENT)
	u.Update(st)
	sol := u.Solution()
	if sol.ToIdent != "YSCN" || sol.Mode != nav.ModeTERM {
		t.Fatalf("direct-to: %s %s", sol.ToIdent, sol.Mode)
	}
	save("nav_direct")
	u.Turn(RightOuter, 1)
	save("wpt_apt")
	u.Turn(RightOuter, 2)
	save("nrst_apt")
	u.Hold(KeyCLR)
	u.Press(KeyFPL)
	save("fpl")
}

// TestTrainerObservations pins behaviour observed on the trainer on
// 2026-11-22 (gns/checks/2026-11-22-trainer-comparison.md).
func TestTrainerObservations(t *testing.T) {
	// Number formats seen on the Direct-To, Default NAV and NRST pages.
	for got, want := range map[string]string{
		fmtNM(16.5):              "16.5nm",
		fmtNM(0):                 "0.0nm",
		fmtNM(120.4):             "120nm",
		geo.FormatLat(-34.0403):  "S 34°02.42'",
		geo.FormatLon(150.68717): "E150°41.23'",
		geo.FormatLon(-71.788):   "W071°47.28'",
		geo.FormatLat(36.23499):  "N 36°14.10'",
	} {
		if got != want {
			t.Errorf("format: got %q want %q", got, want)
		}
	}

	u := New(navdb.Demo())
	ysbk := u.DB.Find("YSBK", geo.LatLon{})[0]
	u.Update(nav.State{Valid: true, Pos: ysbk.Pos, TrackTrue: 0, MagVar: 12.8})

	// Bearing to the airport we are parked on shows 000°.
	if b, _ := u.brgDis(ysbk.Pos); b != "000°" {
		t.Errorf("bearing to own position = %s", b)
	}

	// One click on a blank Direct-To ident enters the ICAO region at YSBK
	// ("YM"); the cursor stays on the first character (trainer).
	u.Press(KeyDirect)
	u.Turn(RightInner, 1)
	u.mu.Lock()
	ed := u.overlay.(*directPage).ed
	u.mu.Unlock()
	if ed.text != "YM" || ed.pos != 0 {
		t.Errorf("first click on blank ident = %q at %d, want YM at 0", ed.text, ed.pos)
	}
}
