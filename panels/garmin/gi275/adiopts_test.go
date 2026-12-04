package gi275

import (
	"image"
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/irai/fshub/panels/garmin/efis"
)

func isWhite(c color.RGBA) bool { return c.R > 0xe0 && c.G > 0xe0 && c.B > 0xe0 }

// The trend vectors: magenta along the rim, beside the speed strip and on
// the altitude scale, absent while the value holds; the airspeed turns yellow when its
// trend crosses Vne (PG pp. 41, 45).
func TestTrendVectors(t *testing.T) {
	l := layoutFor(defaultInstall)
	st := cruise()
	img := draw(st)
	spd := func(dy int) image.Point { return image.Pt(int(rimX(float64(l.cy+dy), -1))+10, l.cy+dy) }
	alt := func(dy int) image.Point { return image.Pt(int(rimX(float64(l.cy+dy), 1))-3, l.cy+dy) }
	if near(img, spd(-20), 2, isMagenta) || near(img, alt(-40), 1, isMagenta) {
		t.Error("trend vectors in steady flight")
	}
	st.iasTrend, st.altTrend = 10, 100
	img = draw(st)
	savePNG(t, "gi275-trends.png", img)
	if !near(img, spd(-30), 1, isMagenta) {
		t.Error("no airspeed trend vector")
	}
	if !near(img, alt(-35), 1, isMagenta) {
		t.Error("no altitude trend vector")
	}
	st.air.IAS, st.iasTrend = 200, 6 // VNE 203
	if c := iasColour(st, 200); c != yellow {
		t.Errorf("airspeed trending past Vne: %v, want yellow", c)
	}
	st.iasTrend = 2
	if c := iasColour(st, 200); c != white {
		t.Errorf("airspeed short of Vne: %v, want white", c)
	}
}

// Altitude alerting on the Selected Altitude field and bug (PG p. 60).
func TestAltitudeAlertField(t *testing.T) {
	l := layoutFor(defaultInstall)
	st := cruise()
	st.apOK = true
	st.ap.AltitudeTarget = 6000
	fieldBg := func(img *image.RGBA) color.RGBA { return img.RGBAAt(l.selAlt.Min.X+4, l.selAlt.Min.Y+l.selAlt.Dy()/2) }
	if c := fieldBg(draw(st)); isWhite(c) {
		t.Error("white box with no alert")
	}
	st.altAlert = efis.Alert1000
	img := draw(st)
	savePNG(t, "gi275-alert-1000.png", img)
	if c := fieldBg(img); !isWhite(c) {
		t.Errorf("within 1000 ft: field %v, want a white box", c)
	}
	st.altAlert = efis.AlertDeviate
	st.ap.AltitudeTarget = 5300 + 300
	img = draw(st)
	savePNG(t, "gi275-alert-deviate.png", img)
	if !near(img, image.Pt(l.selAlt.Min.X+l.selAlt.Dx()/2, l.selAlt.Min.Y+l.selAlt.Dy()/2), 8, isYellow) {
		t.Error("deviating: no yellow selected altitude")
	}
	// 300 ft above is off the scale: the bug parks at its end, on the rim
	by := l.alt.Min.Y + 8
	if !near(img, image.Pt(int(rimX(float64(by), 1))-5, by), 3, isYellow) {
		t.Error("deviating: the altitude bug is not yellow")
	}
	// flashing: the text goes in the off half of each second
	st.altFlash, st.now = true, time.Unix(0, 600e6)
	if near(draw(st), image.Pt(l.selAlt.Min.X+l.selAlt.Dx()/2, l.selAlt.Min.Y+l.selAlt.Dy()/2), 8, isYellow) {
		t.Error("flashing: text in the off phase")
	}
}

// The alerting runs from the bus's altitude and selection.
func TestAltitudeAlerting(t *testing.T) {
	var a efis.AltAlert
	t0 := time.Unix(0, 0)
	a.Update(t0, 4000, 6000)
	a.Update(t0.Add(time.Second), 5100, 6000)
	if a.State != efis.Alert1000 || a.Active(t0.Add(2*time.Second)) != efis.Alert1000 {
		t.Fatalf("within 1000 ft: %d", a.State)
	}
	if a.Active(t0.Add(7*time.Second)) != efis.AlertNone {
		t.Error("the flash lasts more than five seconds")
	}
}

// Vspeed bugs right of the airspeed tape, at their speeds (PG p. 42).
func TestVspeedBugs(t *testing.T) {
	l := layoutFor(defaultInstall)
	st := cruise()
	st.air.IAS = 95
	for i, v := range vspeeds {
		st.vs[i] = v.of(st.profile)
	}
	kp := tapeSpan / 60.0
	yAt := func(kt float64) int { return l.cy - int(math.Round((kt-95)*kp)) }
	img := draw(st)
	savePNG(t, "gi275-vspeeds.png", img)
	for _, kt := range []float64{st.profile.VX, st.profile.VY, st.profile.Glide} {
		if !near(img, image.Pt(l.spd.Max.X+20, yAt(kt)), 4, isWhite) {
			t.Errorf("no bug at %v kt", kt)
		}
	}
	st.vsOn = [nVspeeds]bool{}
	if near(draw(st), image.Pt(l.spd.Max.X+20, yAt(st.profile.VX)), 4, isWhite) {
		t.Error("bug shown with All Off")
	}
}

// The minimum altitude bug: cyan, white within 100 ft, yellow at or below
// (PG p. 61).
func TestMinimumsBug(t *testing.T) {
	l := layoutFor(defaultInstall)
	st := cruise()
	st.minOn = true
	px := tapeSpan / 500.0
	for _, tt := range []struct {
		min float64
		is  func(color.RGBA) bool
	}{{5300 - 110, isCyan}, {5300 - 60, isWhite}, {5300 + 150, isYellow}} {
		st.minFt = tt.min
		img := draw(st)
		y := l.cy - int(math.Round((tt.min-5300)*px))
		if !near(img, image.Pt(l.alt.Min.X+9, y), 2, tt.is) {
			t.Errorf("minimums %v: wrong colour at the bug", tt.min)
		}
	}
	savePNG(t, "gi275-minimums.png", draw(st))
}

// The standard rate turn pointers sit on the roll scale at the bank for a
// 3°/s turn (PG p. 40); none below 60 kt TAS.
func TestStandardRatePointers(t *testing.T) {
	l := layoutFor(defaultInstall)
	st := cruise()
	bank, ok := efis.StandardRateBank(true, st.tasKt, float64(st.air.IAS))
	if !ok || bank < 19 || bank > 22 {
		t.Fatalf("bank %v at 140 kt TAS", bank)
	}
	x, y := efis.Polar(l.adi.CX, l.adi.CY, l.adi.RollR-5, bank)
	if !near(draw(st), image.Pt(int(x), int(y)), 2, isWhite) {
		t.Error("no standard rate pointer")
	}
	st.tasKt = 50
	if near(draw(st), image.Pt(int(x), int(y)), 2, isWhite) {
		t.Error("standard rate pointer below 60 kt")
	}
}

// ADI Options > Airspeeds and Minimums (PG pp. 42, 61).
func TestAirspeedsMenu(t *testing.T) {
	p := New()
	p.setMenu("airspeeds")
	p.Key("PUSH", false) // All On
	p.Knob("LARGE", 1)
	p.Key("PUSH", false) // All Off
	if p.set.vsOn != [nVspeeds]bool{} {
		t.Fatalf("All Off: %v", p.set.vsOn)
	}
	p.Knob("LARGE", 1) // Glide: its page
	p.Key("PUSH", false)
	if p.menu.page != "vspeed:Glide" {
		t.Fatalf("Glide: page %q", p.menu.page)
	}
	p.Key("PUSH", false) // Glide Bug
	if !p.set.vsOn[0] {
		t.Error("Glide not on")
	}
	p.Knob("LARGE", 1) // Glide Speed: the Small knob adjusts
	p.Knob("SMALL", 3)
	if got := p.snapshot().vs[0]; got != efis.DefaultProfile.Glide+3 {
		t.Errorf("Glide %v, want %v", got, efis.DefaultProfile.Glide+3)
	}
	// a touch on the row's right arrow adjusts; on the middle, the keypad
	r := rowRect(1)
	p.Touch(r.Max.X-5, r.Max.Y-20)
	if got := p.snapshot().vs[0]; got != efis.DefaultProfile.Glide+4 {
		t.Errorf("Glide %v, want %v", got, efis.DefaultProfile.Glide+4)
	}
	p.Touch(r.Min.X+r.Dx()/2, r.Min.Y+20)
	if !p.menu.kp.on {
		t.Fatal("a touch on Glide Speed did not open the keypad")
	}
	kpTouchKeys(p, "8", "5")
	p.Touch(kpEnter.Min.X+10, kpEnter.Min.Y+10)
	if got := p.snapshot().vs[0]; got != 85 || p.menu.kp.on || p.menu.page != "vspeed:Glide" {
		t.Errorf("keypad 85: Glide %v, keypad %v, page %q", got, p.menu.kp.on, p.menu.page)
	}
	p.Key("BACK", false)
	if p.menu.page != "airspeeds" || p.menu.sel != 2 {
		t.Errorf("Back: page %q selection %d, want airspeeds, Glide", p.menu.page, p.menu.sel)
	}
	p.Knob("LARGE", 10) // Restore Defaults
	p.Key("PUSH", false)
	if p.set.vsKt != [nVspeeds]float64{} {
		t.Errorf("Restore Defaults: %v", p.set.vsKt)
	}
	savePNG(t, "gi275-menu-airspeeds-set.png", draw(p.snapshot()))

	p.setMenu("minimums")
	p.Key("PUSH", false)
	if !p.set.minOn {
		t.Error("Alt Min Bug not on")
	}
	p.Knob("LARGE", 2)
	p.Knob("SMALL", 5)
	if p.set.minFt != 550 {
		t.Errorf("minimums %v, want 550", p.set.minFt)
	}
}

// kpTouchKeys touches keypad keys by name.
func kpTouchKeys(p *Panel, keys ...string) {
	for _, k := range keys {
		for r, row := range kpKeys {
			for c, kk := range row {
				if kk == k {
					kr := kpKeyRect(r, c)
					p.Touch(kr.Min.X+10, kr.Min.Y+10)
				}
			}
		}
	}
}

// Data entry (GI 275 PG 1.3): the keypad's digits come in from the right,
// BKSP takes one back, +/- only on a signed value, the knobs move the
// cursor and turn a digit, a push enters, a value out of range keeps the
// keypad open, Back leaves the value.
func TestKeypad(t *testing.T) {
	p := New()
	p.setMenu("minimums")
	p.Knob("LARGE", 2) // Alt Min Value
	p.Key("PUSH", false)
	if k := p.menu.kp; !k.on || k.digits() != "00500" || !k.in.Fresh {
		t.Fatalf("opened: %+v", k)
	}
	savePNG(t, "gi275-keypad.png", draw(p.snapshot()))
	kpTouchKeys(p, "1", "2", "3", "4")
	p.Touch(kpBksp.Min.X+10, kpBksp.Min.Y+10)
	if k := p.menu.kp; k.digits() != "00123" || k.in.Fresh {
		t.Errorf("1 2 3 4 BKSP: %q", k.digits())
	}
	kpTouchKeys(p, "+/-")
	p.Key("PUSH", false)
	if p.set.minFt != -123 || p.menu.kp.on {
		t.Errorf("-123: minimums %v, keypad %v", p.set.minFt, p.menu.kp.on)
	}

	// out of range: the keypad stays, the value stays
	p.Key("PUSH", false)
	kpTouchKeys(p, "9", "9", "9", "9", "9")
	p.Touch(kpEnter.Min.X+10, kpEnter.Min.Y+10)
	if !p.menu.kp.on || !p.menu.kp.bad || p.set.minFt != -123 {
		t.Errorf("99999: keypad %+v, minimums %v", p.menu.kp, p.set.minFt)
	}
	savePNG(t, "gi275-keypad-bad.png", draw(p.snapshot()))
	p.Touch(kpBack.Min.X+10, kpBack.Min.Y+10)
	if p.menu.kp.on || p.menu.page != "minimums" || p.set.minFt != -123 {
		t.Errorf("Back: keypad %v, page %q, minimums %v", p.menu.kp.on, p.menu.page, p.set.minFt)
	}

	// the knobs: Large to the hundreds, Small up 4, Large back, Small down 1
	p.Key("PUSH", false) // -00123
	p.Knob("LARGE", 2)
	p.Knob("SMALL", 4)
	p.Knob("LARGE", -5)
	p.Knob("SMALL", -1)
	if k := p.menu.kp; k.digits() != "90523" {
		t.Fatalf("knobs: %q", k.digits())
	}
	kpTouchKeys(p, "+/-")
	p.Key("PUSH", false) // 90523: out of range
	p.Knob("LARGE", -10)
	p.Knob("SMALL", 1) // 00523
	p.Key("PUSH", false)
	if p.set.minFt != 523 {
		t.Errorf("knob entry: minimums %v, want 523", p.set.minFt)
	}

	// +/- does nothing on an unsigned value
	p.setMenu("vspeed:Vx")
	p.Knob("LARGE", 1)
	p.Key("PUSH", false)
	kpTouchKeys(p, "+/-", "9", "0")
	if k := p.menu.kp; k.neg() || k.digits() != "090" {
		t.Errorf("Vx keypad %+v", k)
	}
}
