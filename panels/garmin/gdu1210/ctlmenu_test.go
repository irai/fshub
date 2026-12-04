package gdu1210

import (
	"image"
	"strconv"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/panels/sim/simtest"
)

// onBus runs p on a rig: a gateway with a fake simulator. The function it
// returns waits for the panel's commands to reach the simulator and
// returns the values set since its last call, by variable name, the last
// one winning. Call it inside a synctest bubble.
func onBus(t *testing.T, p *Panel) func() map[string]float64 {
	r := newRig(t)
	r.fake.Update(func(f *simtest.FakeSim) { f.AP = fs.Autopilot{HeadingLock: 100, AltitudeTarget: 3000} })
	r.ins[1].AddPanel("gdu", p)
	waitFor(t, "the display has the autopilot's references", 5*time.Second, func() bool { return apKnown(p) })
	seen := len(r.fake.SetsCopy())
	return func() map[string]float64 {
		time.Sleep(2 * time.Second)
		log := r.fake.SetsCopy()
		out := map[string]float64{}
		for _, w := range log[seen:] {
			if f := strings.Fields(w); len(f) == 4 && f[0] == "set" {
				v, _ := strconv.ParseFloat(f[3], 64)
				out[f[1]] = v
			}
		}
		seen = len(log)
		return out
	}
}

// TestControlMenus drives the PFD controls as a pilot would on the
// trainer (PG 3-12 to 3-14): touch a control, touch its value, type on the
// keypad, Enter.
func TestControlMenus(t *testing.T) { synctest.Test(t, testControlMenus) }

func testControlMenus(t *testing.T) {
	p := New()
	sets := onBus(t, p)
	now := time.Now()
	p.now = func() time.Time { return now }
	tap := func(r image.Rectangle) { p.Touch(r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2) }
	digit := func(k string) {
		for r := 0; r < 4; r++ {
			for c := 0; c < 3; c++ {
				x, y := kpDigit(r, c)
				if kpKeyAt(kpSpecs[p.set.kp], image.Pt(x, y)) == k {
					p.Touch(x, y)
					return
				}
			}
		}
		t.Fatalf("no keypad key %q for %s", k, p.set.kp)
	}
	typeIn := func(keys ...string) {
		for _, k := range keys {
			digit(k)
		}
	}

	// heading: the menu, the keypad, 270, Enter
	tap(hdgCtl)
	if p.set.ctl != "HDG" || p.knob != "HDG" {
		t.Fatalf("HDG touch: menu %q, knob %q", p.set.ctl, p.knob)
	}
	tap(ctlMidKey)
	if p.set.kp != "HDG" || !p.set.kpIn.Fresh {
		t.Fatalf("HDG value key: keypad %q, fresh %v", p.set.kp, p.set.kpIn.Fresh)
	}
	typeIn("2", "7", "0")
	if p.set.kpIn.Text != "270" {
		t.Errorf("typed %q, want 270", p.set.kpIn.Text)
	}
	tap(kpEnterKey)
	if p.set.kp != "" || p.set.ctl != "HDG" {
		t.Errorf("after Enter: keypad %q, menu %q; want closed, HDG open", p.set.kp, p.set.ctl)
	}
	if got := sets()["HEADING_BUG"]; got != 270 {
		t.Errorf("heading bug set to %v, want 270", got)
	}
	// a heading over 360 is refused: the keypad stays open
	tap(ctlMidKey)
	typeIn("4", "0", "0")
	tap(kpEnterKey)
	if p.set.kp != "HDG" {
		t.Error("400° accepted")
	}
	tap(kpBackKey)
	tap(menuKey) // Close
	if p.set.kp != "" || p.set.ctl != "" {
		t.Errorf("Back, Close: keypad %q, menu %q", p.set.kp, p.set.ctl)
	}

	// vertical speed: 500, 00 is not needed, +/- makes it a descent;
	// pushing the knob is Enter
	tap(vsCtl)
	tap(ctlMidKey)
	typeIn("5", "00", "+/-")
	if p.set.kpIn.Text != "-500" {
		t.Errorf("VS typed %q, want -500", p.set.kpIn.Text)
	}
	p.Key("PFD_PUSH", false)
	if got := sets()["AP_VERTICAL_SPEED"]; got != -500 {
		t.Errorf("VS set to %v, want -500", got)
	}

	// altitude and airspeed
	tap(selAltBox)
	tap(ctlMidKey)
	typeIn("8", "5", "0", "0")
	tap(kpEnterKey)
	tap(selSpdBox)
	tap(ctlMidKey)
	typeIn("1", "1", "0")
	tap(kpEnterKey)
	got := sets()
	if got["AP_ALTITUDE"] != 8500 || got["AP_AIRSPEED"] != 110 {
		t.Errorf("ALT %v, IAS %v; want 8500, 110", got["AP_ALTITUDE"], got["AP_AIRSPEED"])
	}

	// baro: 2992 without the point is 29.92 in, 1013 hPa
	tap(baroBox)
	if p.set.ctl != "BARO" {
		t.Fatalf("baro touch: menu %q", p.set.ctl)
	}
	tap(ctlMidKey)
	typeIn("2", "9", "9", "2")
	tap(kpEnterKey)
	if got := sets()["BARO_SETTING_MB"]; got != 1013 {
		t.Errorf("baro set to %v hPa, want 1013", got)
	}

	// 10 s without input: the knob goes back to heading, the menu closes
	tap(selAltBox)
	now = now.Add(11 * time.Second)
	p.expireCtl()
	if p.set.ctl != "" || p.knob != "HDG" {
		t.Errorf("after 11 s: menu %q, knob %q; want closed, HDG", p.set.ctl, p.knob)
	}

	// the lower half of the altitude tape opens the MINS keypad (PG 3-41)
	p.Touch(altTape.Min.X+20, attCY+60)
	if p.set.kp != "MINS" {
		t.Fatalf("altitude tape: keypad %q, want MINS", p.set.kp)
	}
	typeIn("6", "5", "0")
	tap(kpEnterKey)
	if !p.set.minsOn || p.set.minsFt != 650 {
		t.Errorf("minimums %v %v, want on 650", p.set.minsOn, p.set.minsFt)
	}
}

// TestMinsSyncAndPreset checks MINS SYNC (PG 3-40) and the VOR1 course
// preset on GPS (PG 3-62).
func TestMinsSyncAndPreset(t *testing.T) { synctest.Test(t, testMinsSyncAndPreset) }

func testMinsSyncAndPreset(t *testing.T) {
	p := New()
	sets := onBus(t, p)
	mid := func(r image.Rectangle) image.Point { return image.Pt(r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2) }

	// MINS SYNC does nothing without minimums, and sets the altitude bug
	// to them with
	st := cruise()
	st.ctl = "ALT"
	p.touchCtl(mid(ctlLeftKey), st)
	if got := sets(); len(got) != 0 {
		t.Errorf("MINS SYNC without minimums sent %v", got)
	}
	st.minsOn, st.minsFt = true, 1240
	p.touchCtl(mid(ctlLeftKey), st)
	if got := sets()["AP_ALTITUDE"]; got != 1240 {
		t.Errorf("MINS SYNC set the altitude to %v, want 1240", got)
	}

	// on GPS the middle key is VOR1 PRESET: it opens the keypad at NAV 1's
	// OBS, and Enter sets NAV 1's OBS
	st = cruise()
	st.ctl = "CRS"
	p.touchCtl(mid(ctlMidKey), st)
	if p.set.kp != "" {
		t.Errorf("preset key with no NAV 1 opened keypad %q", p.set.kp)
	}
	st.nav.preset, st.nav.presetOK = 95, true
	p.touchCtl(mid(ctlMidKey), st)
	if p.set.kp != "PRESET" || p.set.kpIn.Text != "095" {
		t.Fatalf("preset key: keypad %q at %q, want PRESET at 095", p.set.kp, p.set.kpIn.Text)
	}
	for _, k := range []string{"2", "7", "5"} {
		p.kpPress(k)
	}
	p.kpEnter()
	if got := sets()["NAV_OBS"]; got != 275 || p.set.kp != "" {
		t.Errorf("preset: NAV_OBS %v, keypad %q; want 275, closed", got, p.set.kp)
	}
}

// TestControlScreens renders each control menu and a keypad, saving them
// when GDU_SCREENSHOTS is set.
func TestControlScreens(t *testing.T) {
	for _, tc := range []struct{ name, ctl, kp, text string }{
		{"ctl-hdg", "HDG", "", ""},
		{"ctl-alt", "ALT", "", ""},
		{"ctl-baro", "BARO", "", ""},
		{"ctl-crs-gps", "CRS", "", ""},
		{"kp-vs", "VS", "VS", "-500"},
		{"kp-baro", "BARO", "BARO", "29.92"},
		{"ctl-alt-mins", "ALT", "", ""},
		{"kp-preset", "CRS", "PRESET", "095"},
	} {
		st := cruise()
		st.nav.preset, st.nav.presetOK = 95, true
		if tc.name == "ctl-alt-mins" {
			st.minsOn, st.minsFt = true, 1240
		}
		st.ctl, st.kp, st.kpIn.Text, st.kpIn.Fresh = tc.ctl, tc.kp, tc.text, tc.text == "29.92"
		savePNG(t, "gdu1210-"+tc.name+".png", draw(st))
	}
}
