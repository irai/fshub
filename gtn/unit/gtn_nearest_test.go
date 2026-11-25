package unit

import (
	"image"
	"testing"
)

// TestGTNNearestLists opens every Nearest list in the trainer's order and
// loads a frequency from Nearest WX FREQ (trainer).
func TestGTNNearestLists(t *testing.T) {
	u := newGTN635(t)
	tapTile(u, 1, 3) // Nearest
	if len(nearestTiles) != 10 {
		t.Fatalf("%d Nearest tiles, want 10", len(nearestTiles))
	}
	want := []string{"Nearest Airport", "Nearest Intersection", "Nearest VOR", "Nearest VRP",
		"Nearest NDB", "Nearest User Waypoint", "Nearest Airspace", "Nearest ARTCC", "Nearest FSS", "Nearest WX FREQ"}
	names := []string{"apt", "int", "vor", "vrp", "ndb", "user", "airspace", "artcc", "fss", "wx"}
	for i, w := range want {
		if i == 8 {
			u.Touch(rightKeys.Max.X-20, rightKeys.Min.Y+20) // Down: the third row
		}
		row, col := i/4, i%4
		if i >= 8 {
			row = 1
		}
		tapTile(u, row, col)
		if u.Page() != w {
			t.Fatalf("tile %d opened %q, want %q", i, u.Page(), w)
		}
		shot(t, u, "gnrst-"+names[i])
		if i == 9 {
			break
		}
		u.Touch(centre(slotBack))
	}
	// WX FREQ: the YSBK ATIS key loads COM standby
	u.Draw() // the rows are found as the page is drawn
	p := u.top().(*nearestFreqPage)
	if len(p.rows) == 0 {
		t.Fatal("no weather frequencies near YSBK")
	}
	u.Touch(centre(nfFreqKey(nrstRow.Add(image.Pt(0, 0)))))
	if _, s := u.COM(); s != freqKHz(p.rows[0].freqs[0]) {
		t.Fatalf("standby %d, want %d", s, freqKHz(p.rows[0].freqs[0]))
	}
}

// TestBestApproach: the APPR column is the most precise approach type, and
// blank for an airport the procedure data does not cover.
func TestBestApproach(t *testing.T) {
	u := procUnit(t)
	kxmp := u.Procs.Airport("KXMP").Airport
	if got := u.bestApproach(kxmp); got != "RNAV" {
		t.Fatalf("KXMP %q, want RNAV", got)
	}
	ysbk := u.DB.Find("YSBK", kxmp.Pos)
	if len(ysbk) > 0 {
		if got := u.bestApproach(ysbk[0]); got != "" {
			t.Fatalf("YSBK (not in the CIFP) %q, want blank", got)
		}
	}
}
