package gdu1210

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/garmin/efis"
)

// PFD control menus and the numeric keypad (PG 3-12 to 3-14, trainer).
//
// Touching a control (HDG, CRS, VS, the selected airspeed and altitude
// boxes, the baro box) gives it the PFD knob and slides up its menu at the
// foot of the PFD: a title, a key on the left (SYNC, STD BARO) and the
// value in the middle. Touching the value opens a keypad; Enter sets the
// value and closes the keypad, leaving the menu open. The Menu key becomes
// Close while a menu is open, and the keypad has Back in its place. The
// knob goes back to heading, and the menu closes, 10 s after the last
// entry (PG 3-12).

// ctlIdle is how long a control stays selected without input (PG 3-12).
const ctlIdle = 10 * time.Second

// ctlTitles are the menus' titles (trainer).
var ctlTitles = map[string]string{
	"HDG": "Heading", "ALT": "Altitude", "IAS": "Airspeed", "VS": "Vertical Speed",
	"BARO": "Barometer", "CRS": "Course",
}

// Geometry, in PFD pane coordinates.
var (
	ctlPanel   = image.Rect(110, 670, 384, 780)
	ctlLeftKey = image.Rect(118, 700, 198, 774)
	ctlMidKey  = image.Rect(207, 700, 287, 774)

	kpRect      = image.Rect(2, 462, 398, 780)
	kpValueBox  = image.Rect(12, 496, 136, 530)
	kpBackspace = image.Rect(12, 548, 136, 604)
	kpBackKey   = image.Rect(6, 704, 82, 776)
	kpEnterKey  = image.Rect(404, 704, 500, 776)
)

const kpDigitR = 30 // the round digit keys' radius

// kpSpec is how a function's keypad enters its value.
type kpSpec struct {
	title, unit string
	maxLen      int
	left, right string // the bottom row's outer keys: "+/-", "00", "." or none
}

var kpSpecs = map[string]kpSpec{
	"HDG":    {"HDG", "°", 3, "", ""},
	"CRS":    {"CRS", "°", 3, "", ""},
	"PRESET": {"PRESET", "°", 3, "", ""}, // the VOR1 course preset on GPS
	"ALT":    {"ALT", "FT", 5, "", ""},
	"IAS":    {"IAS", "KT", 3, "", ""},
	"VS":     {"VS", "FPM", 4, "+/-", "00"}, // trainer
	"BARO":   {"BARO", "IN", 4, "", "."},    // trainer: 29.92, or 2992
	"MINS":   {"MINS", "FT", 5, "+/-", ""},  // trainer
	// PFD menu values (pfdmenu.go)
	"GLIDE":   {"Glide", "KT", 3, "", ""}, // trainer
	"VR":      {"VR", "KT", 3, "", ""},
	"VX":      {"VX", "KT", 3, "", ""},
	"VY":      {"VY", "KT", 3, "", ""},
	"TIMEOUT": {"Menu Timeout", "SEC", 3, "", ""}, // trainer
	"TRANS":   {"Transition ALT", "FT", 5, "", ""},
	"LOCAL":   {"Local Offset", "", 4, "+/-", ""}, // hours and minutes: 1100 is +11:00
}

// menuKeypads are the keypads opened from the PFD menus: Back returns to
// the menu, and they close with the menus (Menu Timeout), not after the
// control timeout.
var menuKeypads = map[string]bool{"GLIDE": true, "VR": true, "VX": true, "VY": true, "TIMEOUT": true, "TRANS": true, "LOCAL": true}

// kpDigit returns the centre of the keypad key in row r (0..3), column k
// (0..2): 1 to 9 in rows 0 to 2, then the bottom row.
func kpDigit(r, k int) (int, int) { return 196 + k*72, 506 + r*70 }

// kpKeyAt returns the keypad key under pt: "0".."9", "+/-", "00", "." or
// "".
func kpKeyAt(spec kpSpec, pt image.Point) string {
	return efis.KeypadKeyAt(pt, kpDigit, kpDigitR, spec.left, spec.right)
}

// ctlValue is function f's selected value, and whether it is known. BARO
// is in inches of mercury.
func ctlValue(st state, f string) (float64, bool) {
	switch f {
	case "HDG":
		return float64(st.ap.HeadingLock), st.apOK
	case "ALT":
		return float64(st.ap.AltitudeTarget), st.apOK
	case "IAS":
		return st.selIAS, st.selIAS > 0
	case "VS":
		if st.apOK && st.ap.VsHold {
			return float64(st.ap.VerticalHoldLock), true
		}
		return 0, st.apOK
	case "BARO":
		mb := st.baroMB
		if mb <= 0 {
			mb = float64(st.air.BaroMB)
		}
		return mb * 0.0295300, st.airOK
	case "CRS":
		return st.nav.crs, st.nav.ok
	case "PRESET":
		return st.nav.preset, st.nav.presetOK
	case "MINS":
		return st.minsFt, true
	case "GLIDE", "VR", "VX", "VY":
		for i, f2 := range vsKeypads {
			if f2 == f {
				return vsSpeed(st, i), true
			}
		}
	case "TIMEOUT":
		return float64(st.menuTimeout), true
	case "TRANS":
		return st.transAlt, true
	case "LOCAL":
		return st.localOff, true
	}
	return 0, false
}

// kpText formats a value as the keypad starts with it.
func kpText(f string, v float64) string {
	switch f {
	case "HDG", "CRS", "PRESET":
		return strings.TrimSuffix(efis.Deg3(v), "°")
	case "BARO":
		return strconv.FormatFloat(v, 'f', 2, 64)
	case "LOCAL":
		m := int(math.Round(math.Abs(v) * 60))
		t := strconv.Itoa(m/60*100 + m%60)
		if v < 0 {
			t = "-" + t
		}
		return t
	}
	return strconv.Itoa(int(math.Round(v)))
}

// openCtl opens function f's menu and gives it the knob. It closes the
// PFD menu.
func (p *Panel) openCtl(f string) {
	p.mu.Lock()
	p.knob = f
	p.set.ctl, p.set.kp, p.set.pm = f, "", menuNav{}
	p.mu.Unlock()
}

// openKeypad opens the keypad for f, starting from its value in st. The
// minimums keypad starts empty while no minimums are set (trainer).
func (p *Panel) openKeypad(f string, st state) {
	v, _ := ctlValue(st, f)
	t := kpText(f, v)
	if f == "MINS" && !st.minsOn {
		t = ""
	}
	p.mu.Lock()
	p.set.kp, p.set.kpIn.Text, p.set.kpIn.Fresh = f, t, true
	p.mu.Unlock()
}

// closeCtl closes the keypad, or the menu when no keypad is open.
func (p *Panel) closeCtl() {
	p.mu.Lock()
	if p.set.kp != "" {
		p.set.kp = ""
	} else {
		p.set.ctl = ""
	}
	p.mu.Unlock()
}

// noteInput records the time of a control input (for ctlIdle).
func (p *Panel) noteInput() {
	p.mu.Lock()
	p.lastInput = p.now()
	p.mu.Unlock()
}

// expireCtl hands the knob back to heading and closes the menus after
// ctlIdle without input (PG 3-12).
func (p *Panel) expireCtl() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.set.pm.menu != "" || p.set.pm.list != "" {
		// the PFD menus and their keypads close after the Menu Timeout
		// (PFD Setup)
		if p.menuTimedOut(p.now()) {
			p.set.pm = menuNav{}
			if p.set.ctl == "" {
				p.set.kp = ""
			}
		}
		return
	}
	if p.lastInput.IsZero() || p.now().Sub(p.lastInput) < ctlIdle {
		return
	}
	p.lastInput = time.Time{}
	p.knob = "HDG"
	p.set.ctl, p.set.kp = "", ""
}

// kpPress handles a keypad key.
func (p *Panel) kpPress(k string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	spec := kpSpecs[p.set.kp]
	p.set.kpIn.Press(k, efis.KeypadRules{Digits: spec.maxLen, Signed: spec.left == "+/-"})
}

// kpEnter sets the keypad's value and closes the keypad. A value out of
// range leaves the keypad open.
func (p *Panel) kpEnter() {
	p.mu.Lock()
	f, t := p.set.kp, p.set.kpIn.Text
	p.mu.Unlock()
	v, err := strconv.ParseFloat(t, 64)
	if t == "" || err != nil {
		return
	}
	switch f {
	case "HDG", "CRS", "PRESET":
		if v < 0 || v > 360 {
			return
		}
		if v == 0 {
			v = 360
		}
		if f == "HDG" {
			p.ctl().Set("HEADING_BUG", 0, float32(v))
		} else { // the course on VLOC, the preset on GPS: NAV 1's OBS either way
			p.setPending("CRS", v)
			p.ctl().Set("NAV_OBS", 1, float32(v))
		}
	case "ALT":
		if v > 50000 {
			return
		}
		p.ctl().Set("AP_ALTITUDE", 0, float32(v))
	case "IAS":
		if v < 20 {
			return
		}
		p.ctl().Set("AP_AIRSPEED", 0, float32(v))
	case "VS":
		p.ctl().Set("AP_VERTICAL_SPEED", 0, float32(v))
	case "BARO":
		if !strings.Contains(t, ".") && v >= 1000 {
			v /= 100 // 2992 is 29.92
		}
		mb := math.Round(v / 0.0295300)
		if mb < 946 || mb > 1084 {
			return
		}
		p.setPending("BARO", mb)
		p.ctl().Set("BARO_SETTING_MB", 0, float32(mb))
	case "MINS":
		p.toggle(func(s *settings) {
			if s.minsSrc == minsOff {
				s.minsSrc = minsBaro
			}
			s.minsOn, s.minsFt = true, math.Max(-1000, math.Min(20000, v))
		})
	case "GLIDE", "VR", "VX", "VY":
		if v < 20 || v > 999 {
			return
		}
		for i, f2 := range vsKeypads {
			if f2 == f {
				p.toggle(func(s *settings) { s.vsKt[i] = v })
			}
		}
	case "TIMEOUT":
		if v < 5 || v > 999 {
			return
		}
		p.toggle(func(s *settings) { s.menuTimeout = int(v) })
	case "TRANS":
		if v < 1000 || v > 60000 {
			return
		}
		p.toggle(func(s *settings) { s.transAlt = math.Round(v) })
	case "LOCAL":
		n := int(math.Abs(v))
		h := float64(n/100) + float64(n%100)/60
		if n%100 >= 60 || h > 14 {
			return
		}
		if v < 0 {
			h = -h
		}
		p.toggle(func(s *settings) { s.localOff = h })
	}
	p.mu.Lock()
	p.set.kp = ""
	if f == "MINS" { // the minimums keypad has no menu
		p.knob = "MINS"
	}
	p.mu.Unlock()
}

// touchCtl handles a touch while a control menu or the keypad is open. It
// reports whether the touch was used. A touch elsewhere closes the
// keypad, as on the trainer.
func (p *Panel) touchCtl(pt image.Point, st state) bool {
	if st.kp != "" {
		switch {
		case st.kp == "MINS" && pt.In(minsSrcKey):
			p.openList(false, "minsrc", st)
		case pt.In(kpBackKey):
			p.closeCtl()
		case pt.In(kpEnterKey):
			p.kpEnter()
		case pt.In(kpBackspace):
			p.kpPress("BKSP")
		case pt.In(kpRect):
			if k := kpKeyAt(kpSpecs[st.kp], pt); k != "" {
				p.kpPress(k)
			}
		default:
			p.closeCtl()
			return false
		}
		return true
	}
	if st.ctl == "" {
		return false
	}
	switch {
	case pt.In(menuKey): // Close
		p.closeCtl()
	case pt.In(ctlLeftKey):
		switch st.ctl {
		case "BARO":
			p.sync("BARO") // STD BARO
		case "CRS":
			if st.nav.vloc {
				p.sync("CRS") // Direct CRS
			}
		case "ALT":
			if minsSyncOK(st) {
				// MINS SYNC: the altitude bug to the minimums (PG 3-40)
				p.ctl().Set("AP_ALTITUDE", 0, float32(math.Round(st.minsFt)))
			}
		default:
			p.sync(st.ctl)
		}
	case pt.In(ctlMidKey):
		switch {
		case st.ctl != "CRS" || st.nav.vloc:
			p.openKeypad(st.ctl, st)
		case st.nav.presetOK: // GPS course is automatic: the key is VOR1 PRESET (PG 3-62)
			p.openKeypad("PRESET", st)
		}
	case pt.In(ctlPanel):
	default:
		return false
	}
	return true
}

// drawCtlMenu draws the open control menu at the foot of the PFD.
func drawCtlMenu(c *gfx.Canvas, st state) {
	f := st.ctl
	r := ctlPanel
	c.FillRoundGrad(r, 8, color.RGBA{0x24, 0x26, 0x2a, 0xff}, efis.Black)
	c.RoundRect(r, 8, 1, keyRim)
	c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+4, ctlTitles[f], efis.White, efis.Body)
	v, ok := ctlValue(st, f)
	val := "- - -"
	if ok {
		switch f {
		case "HDG", "CRS":
			val = efis.Deg3(v)
		case "BARO":
			val = strconv.FormatFloat(v, 'f', 2, 64) + "IN"
		default:
			val = kpText(f, v)
		}
	}
	if f == "CRS" && !st.nav.vloc {
		// GPS course: automatic, with no key, where the left key would be;
		// the middle key is VOR1 PRESET (PG 3-62)
		x := ctlLeftKey.Min.X + ctlLeftKey.Dx()/2
		y := ctlLeftKey.Min.Y + 4
		c.TextC(x, y, st.nav.name, efis.White, efis.Small)
		c.TextC(x, y+gfx.LineH(efis.Small), "AUTO", efis.White, efis.Small)
		c.TextC(x, y+2*gfx.LineH(efis.Small), val, efis.Magenta, efis.Mid)
		keyBox(c, ctlMidKey)
		cx := ctlMidKey.Min.X + ctlMidKey.Dx()/2
		c.TextC(cx, ctlMidKey.Min.Y+4, "VOR1", efis.White, efis.Small)
		c.TextC(cx, ctlMidKey.Min.Y+4+gfx.LineH(efis.Small), "PRESET", efis.White, efis.Small)
		pv := "- - -"
		if v, ok := ctlValue(st, "PRESET"); ok {
			pv = efis.Deg3(v)
		}
		c.TextC(cx, ctlMidKey.Max.Y-gfx.LineH(efis.Mid)-8, pv, efis.Green, efis.Mid)
		return
	}
	left := [2]string{f, "SYNC"}
	leftOn := true
	switch f {
	case "ALT":
		left, leftOn = [2]string{"MINS", "SYNC"}, minsSyncOK(st)
	case "BARO":
		left = [2]string{"STD", "BARO"}
	case "CRS":
		left = [2]string{"Direct", "CRS"}
	}
	ctlKey(c, ctlLeftKey, left[0], left[1], leftOn)
	if f == "BARO" { // STD BARO's on/off bar
		b := ctlLeftKey
		col := color.Color(efis.DarkGrey)
		if v, _ := ctlValue(st, "BARO"); math.Abs(v-29.92) < 0.005 {
			col = efis.Green
		}
		c.Fill(image.Rect(b.Min.X+16, b.Max.Y-7, b.Max.X-16, b.Max.Y-4), col)
	}
	keyBox(c, ctlMidKey)
	cx := ctlMidKey.Min.X + ctlMidKey.Dx()/2
	c.TextC(cx, ctlMidKey.Min.Y+6, f, efis.White, efis.Body)
	vc := color.Color(efis.Cyan)
	if f == "CRS" {
		vc = efis.Green
	}
	c.TextC(cx, ctlMidKey.Max.Y-gfx.LineH(efis.Mid)-8, val, vc, efis.Mid)
}

// minsSyncOK reports whether MINS SYNC is available: it needs a minimums
// altitude (PG 3-40). fshub's minimums are always barometric.
func minsSyncOK(st state) bool { return st.minsOn && st.minsFt > 0 }

// ctlKey draws a key with two lines of text, grey when not available.
func ctlKey(c *gfx.Canvas, r image.Rectangle, l1, l2 string, on bool) {
	keyBox(c, r)
	col := color.Color(efis.White)
	if !on {
		col = efis.Grey
	}
	cx := r.Min.X + r.Dx()/2
	h := gfx.LineH(efis.Body)
	y := r.Min.Y + (r.Dy()-2*h)/2
	c.TextC(cx, y, l1, col, efis.Body)
	c.TextC(cx, y+h, l2, col, efis.Body)
}

// drawKeypad draws the numeric keypad (trainer): the function, the value
// being entered (highlighted until the first key replaces it), Backspace,
// the digits, Back and Enter.
func drawKeypad(c *gfx.Canvas, st state) {
	spec := kpSpecs[st.kp]
	c.FillRound(kpRect, 8, color.RGBA{0x08, 0x09, 0x0b, 0xff})
	c.RoundRect(kpRect, 8, 1, keyRim)
	c.TextC(kpValueBox.Min.X+kpValueBox.Dx()/2, kpRect.Min.Y+8, spec.title, efis.White, efis.Body)
	// the value, right-aligned before its unit
	vb := kpValueBox
	c.FillRound(vb, 3, color.RGBA{0x50, 0x54, 0x5a, 0xff})
	uw := gfx.TextW(spec.unit, efis.Small)
	tw := gfx.TextW(st.kpIn.Text, efis.Mid)
	tx := vb.Max.X - 6 - uw - 2 - tw
	ty := vb.Min.Y + (vb.Dy()-gfx.LineH(efis.Mid))/2
	if st.kpIn.Text == "" && st.kpIn.Fresh {
		// nothing set yet: underscores on the highlight (trainer: MINS)
		c.Fill(image.Rect(vb.Min.X+4, vb.Min.Y+3, vb.Max.X-4, vb.Max.Y-3), efis.Cyan)
		ph := "_____"
		c.Text(vb.Max.X-6-uw-2-gfx.TextW(ph, efis.Mid), ty, ph, efis.Black, efis.Mid)
		c.Text(vb.Max.X-6-uw, ty+gfx.LineH(efis.Mid)-gfx.LineH(efis.Small)-2, spec.unit, efis.Black, efis.Small)
	} else if st.kpIn.Fresh && st.kpIn.Text != "" {
		c.Fill(image.Rect(tx-3, vb.Min.Y+3, vb.Max.X-4, vb.Max.Y-3), efis.Cyan)
		c.Text(tx, ty, st.kpIn.Text, efis.Black, efis.Mid)
		c.Text(vb.Max.X-6-uw, ty+gfx.LineH(efis.Mid)-gfx.LineH(efis.Small)-2, spec.unit, efis.Black, efis.Small)
	} else {
		c.Text(tx, ty, st.kpIn.Text, efis.Cyan, efis.Mid)
		c.Text(vb.Max.X-6-uw, ty+gfx.LineH(efis.Mid)-gfx.LineH(efis.Small)-2, spec.unit, efis.Cyan, efis.Small)
	}
	// Backspace
	keyBox(c, kpBackspace)
	bx := kpBackspace.Min.X + kpBackspace.Dx()/2
	c.TextC(bx, kpBackspace.Min.Y+6, "Backspace", efis.White, efis.Body)
	by := float64(kpBackspace.Max.Y - 14)
	c.ThickLine(bx-12, int(by), bx+18, int(by), 2, efis.White)
	efis.Tri(c, float64(bx-20), by, float64(bx-11), by-5, float64(bx-11), by+5, efis.White)
	// digits
	for r := 0; r < 4; r++ {
		for k := 0; k < 3; k++ {
			label := ""
			if r < 3 {
				label = strconv.Itoa(r*3 + k + 1)
			} else {
				label = [3]string{spec.left, "0", spec.right}[k]
			}
			if label == "" {
				continue
			}
			x, y := kpDigit(r, k)
			d := image.Rect(x-kpDigitR, y-kpDigitR, x+kpDigitR, y+kpDigitR)
			c.FillRound(d, kpDigitR, keyRim)
			c.FillRoundGrad(d.Inset(1), kpDigitR-1, keyTop, efis.Black)
			size := efis.Big
			if len(label) > 1 {
				size = efis.Body
			}
			c.TextC(x, y-gfx.LineH(size)/2, label, efis.White, size)
		}
	}
	if st.kp == "MINS" { // the minimums source (trainer)
		drawMKey(c, mkey{label: "Minimums", r: minsSrcKey, val: func(st state) string { return minsSrcNames[st.minsSrc] }}, st)
	}
	drawKey(c, kpBackKey, "Back", efis.White)
	drawKey(c, kpEnterKey, "Enter", efis.White)
}
