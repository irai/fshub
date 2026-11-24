package unit

import (
	"image"
	"path/filepath"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// newGTN635 is a GTN 635 at Bankstown with COM 118.00 / 122.75.
func newGTN635(t *testing.T) *Unit {
	t.Helper()
	db := navdb.Demo()
	u := NewModel(db, GTN635)
	ysbk := db.Find("YSBK", geo.LatLon{})[0]
	u.Update(nav.State{Valid: true, Pos: ysbk.Pos, GSKt: 0, TrackTrue: 284, MagVar: 12.5, AltFt: 30, Time: time.Now().UTC()})
	u.SetCOM(118000, 122750)
	return u
}

// hint is the knob hint the frame shows on the current page.
func (u *Unit) hintShown() string {
	u.mu.Lock()
	defer u.mu.Unlock()
	fk := u.top().keys(u)
	if u.model == GTN635 && u.knobOnCOM() {
		return "Com Freq"
	}
	return fk.hint
}

func TestGTN635Screen(t *testing.T) {
	u := newGTN635(t)
	if w, h := u.Size(); w != 600 || h != 266 {
		t.Fatalf("size %dx%d, want 600x266", w, h)
	}
	if u.Page() != "Home" || u.hintShown() != "Com Freq" {
		t.Fatalf("starts on %q with hint %q", u.Page(), u.hintShown())
	}
	shot(t, u, "gtn635-home")
	touchIn(u, image.Rect(tileX[0], tileY[0], tileX[0]+tileW, tileY[0]+tileH)) // Map
	shot(t, u, "gtn635-map")
}

// TestGTN635KnobTunes: on pages without data entry the right knobs tune the
// standby (large MHz, small kHz) and tell the simulator (PG 3.3).
func TestGTN635KnobTunes(t *testing.T) {
	u := newGTN635(t)
	var sent []int
	u.SetCOMControl(COMControl{Standby: func(k int) { sent = append(sent, k) }})
	u.Turn(Large, 1)
	u.Turn(Small, 2)
	if _, s := u.COM(); s != 123800 {
		t.Fatalf("standby %d, want 123800", s)
	}
	if len(sent) != 2 || sent[1] != 123800 {
		t.Fatalf("simulator got %v", sent)
	}
	shot(t, u, "gtn635-tuning")
	// the Map page still gives the knobs to the COM (PG figure 8-1)
	touchIn(u, image.Rect(tileX[0], tileY[0], tileX[0]+tileW, tileY[0]+tileH))
	if u.Page() != "Map" {
		t.Fatalf("on %q", u.Page())
	}
	u.Turn(Small, -1)
	if _, s := u.COM(); s != 123775 {
		t.Fatalf("map page: standby %d", s)
	}
	// Direct-To is data entry: the knobs edit the waypoint, not the COM
	u.Press(KeyDirect)
	u.Turn(Small, 1)
	if _, s := u.COM(); s != 123775 {
		t.Fatal("Direct-To knob tuned the COM")
	}
	if u.hintShown() == "Com Freq" {
		t.Fatal("Direct-To shows the Com Freq hint")
	}
}

// TestGTN635FlipFlop: touching the active window or holding the small knob
// swaps the frequencies (PG 3.3, CRG).
func TestGTN635FlipFlop(t *testing.T) {
	u := newGTN635(t)
	swaps := 0
	u.SetCOMControl(COMControl{Swap: func() { swaps++ }})
	touchIn(u, gtn635Geom.comActive)
	if a, s := u.COM(); a != 122750 || s != 118000 {
		t.Fatalf("touch: %d / %d", a, s)
	}
	u.Hold(KeyPush)
	if a, s := u.COM(); a != 118000 || s != 122750 {
		t.Fatalf("hold: %d / %d", a, s)
	}
	if swaps != 2 {
		t.Fatalf("simulator swaps %d", swaps)
	}
}

// TestGTN635VolumeKnob: turn for volume, push for squelch, hold for 121.50
// (PG 3.1, 3.2, 3.3.4).
func TestGTN635VolumeKnob(t *testing.T) {
	u := newGTN635(t)
	u.Turn(Volume, 5)
	if u.com.vol != 65 {
		t.Fatalf("volume %d", u.com.vol)
	}
	shot(t, u, "gtn635-volume")
	u.Press(KeyVol)
	if !u.com.sq {
		t.Fatal("push did not override the squelch")
	}
	shot(t, u, "gtn635-squelch")
	u.Press(KeyVol)
	if u.com.sq {
		t.Fatal("second push did not restore the squelch")
	}
	var order []string
	u.SetCOMControl(COMControl{Standby: func(k int) { order = append(order, "stby") }, Swap: func() { order = append(order, "swap") }})
	u.Hold(KeyVol)
	if a, s := u.COM(); a != 121500 || s != 118000 {
		t.Fatalf("emergency: %d / %d", a, s)
	}
	if len(order) != 2 || order[0] != "stby" || order[1] != "swap" {
		t.Fatalf("simulator order %v", order)
	}
}

// TestGTN635Keypad: touch STBY, type 2-7-2 (simple entry, PG 3.3.2), Enter.
func TestGTN635Keypad(t *testing.T) {
	u := newGTN635(t)
	touchIn(u, gtn635Geom.comStby)
	if u.Page() != "COM Standby" {
		t.Fatalf("on %q", u.Page())
	}
	shot(t, u, "gtn635-keypad")
	for _, d := range []byte("272") {
		c := numKeyCentre(d)
		u.Touch(c.X, c.Y)
	}
	shot(t, u, "gtn635-keypad-272")
	if u.hintShown() != "Com Freq / Psh Enter" {
		t.Fatalf("keypad hint %q", u.hintShown())
	}
	touchIn(u, rightKeys) // Enter
	if _, s := u.COM(); s != 127200 {
		t.Fatalf("standby %d, want 127200", s)
	}
	if u.Page() != "Home" {
		t.Fatalf("after Enter on %q", u.Page())
	}
	// XFER puts the entry straight into active (PG 3.3 step 4)
	touchIn(u, gtn635Geom.comStby)
	for _, d := range []byte("215") {
		c := numKeyCentre(d)
		u.Touch(c.X, c.Y)
	}
	touchIn(u, gComXfer)
	if a, _ := u.COM(); a != 121500 {
		t.Fatalf("XFER: active %d", a)
	}
}

// TestGTN635Find: Find > Nearest > Multiple FREQ loads a tower frequency
// and returns to the page the keypad was opened from (PG 3.3.1.2).
func TestGTN635Find(t *testing.T) {
	u := newGTN635(t)
	touchIn(u, gtn635Geom.comStby)
	touchIn(u, slotMenu) // Find
	if u.Page() != "Find COM Frequencies" {
		t.Fatalf("on %q", u.Page())
	}
	shot(t, u, "gtn635-find")
	touchIn(u, gtnFindKeys[1]) // Nearest
	shot(t, u, "gtn635-find-nearest")
	// first row is YSBK, with three frequencies
	rr := image.Rect(mainRect.Min.X+6, 26, mainRect.Max.X-10, 26+freqPitch-4)
	touchIn(u, image.Rect(rr.Max.X-112, rr.Min.Y+5, rr.Max.X-5, rr.Max.Y-5))
	shot(t, u, "gtn635-find-multiple")
	wr := image.Rect(mainRect.Min.X+40, 4, mainRect.Max.X-40, mainRect.Max.Y-4)
	row := image.Rect(wr.Min.X+8, wr.Min.Y+26+70, wr.Max.X-8, wr.Min.Y+92+70) // TWR
	touchIn(u, image.Rect(row.Max.X-110, row.Min.Y+5, row.Max.X-5, row.Max.Y-5))
	if _, s := u.COM(); s != 132800 {
		t.Fatalf("standby %d, want 132800 (YSBK TWR)", s)
	}
	if u.Page() != "Home" {
		t.Fatalf("after picking on %q", u.Page())
	}
	// the swap puts 118.00 in the recent list; Find > Recent offers it
	u.Hold(KeyPush)
	touchIn(u, gtn635Geom.comStby)
	touchIn(u, slotMenu)
	touchIn(u, gtnFindKeys[0])
	shot(t, u, "gtn635-find-recent")
	rr = image.Rect(mainRect.Min.X+6, 26, mainRect.Max.X-10, 26+freqPitch-4)
	touchIn(u, rr)
	if _, s := u.COM(); s != 132800 {
		t.Fatalf("recent: standby %d, want 132800", s)
	}
}

// TestGTN635UserFreq adds a user frequency (PG 3.3.3), finds it again, and
// keeps it across a restart.
func TestGTN635UserFreq(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plans.json")
	u := newGTN635(t)
	if err := u.LoadCatalog(path); err != nil {
		t.Fatal(err)
	}
	touchIn(u, gtn635Geom.comStby)
	touchIn(u, slotMenu)
	touchIn(u, gtnFindKeys[3]) // User
	shot(t, u, "gtn635-user-empty")
	touchIn(u, image.Rect(mainRect.Min.X+40, 26, mainRect.Max.X-40, 26+freqPitch-14)) // Add
	if u.Page() != "Add User Frequency" {
		t.Fatalf("on %q", u.Page())
	}
	// Name
	touchIn(u, image.Rect(mainRect.Min.X+20, 40, mainRect.Min.X+200, 100))
	kp, ok := u.top().(*keypadPage)
	if !ok {
		t.Fatalf("name entry is %q", u.Page())
	}
	for _, ch := range []byte("CAMP42") {
		kp.typeChar(ch)
	}
	u.Press(KeyPush)
	// Frequency
	touchIn(u, image.Rect(mainRect.Max.X-200, 40, mainRect.Max.X-20, 100))
	for _, d := range []byte("2345") {
		c := numKeyCentre(d)
		u.Touch(c.X, c.Y)
	}
	u.Press(KeyPush)
	shot(t, u, "gtn635-user-add")
	touchIn(u, rightKeys) // Enter
	if f := u.UserFrequencies(); f["CAMP42"] != 123450 {
		t.Fatalf("user frequencies %v", f)
	}
	shot(t, u, "gtn635-user-list")

	v := newGTN635(t)
	if err := v.LoadCatalog(path); err != nil {
		t.Fatal(err)
	}
	if f := v.UserFrequencies(); f["CAMP42"] != 123450 {
		t.Fatalf("after reload %v", f)
	}
}

// TestGTN625Unchanged: the 625 has no volume knob, and its Home knob still
// scrolls the tiles.
func TestGTN625Unchanged(t *testing.T) {
	u := newTestUnit(t)
	u.Turn(Volume, 3)
	u.Press(KeyVol)
	u.Turn(Small, 1)
	if hp := u.home.(*homePage); hp.row != 1 {
		t.Fatalf("home row %d", hp.row)
	}
}
