package gi275

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/garmin/efis"
)

// Data entry (GI 275 PG 1.3, figure "Data Entry"): a menu item that takes
// a number opens a keypad over the screen. Its title is the item's name;
// the Entered Data field is at the top with BKSP beside it; the keys 1 to
// 9, +/- and 0 are in the middle; Back is on the left and Enter on the
// right.
//
// The field has a fixed number of digits. It opens on the value, all
// highlighted: the first digit typed clears it. Each digit typed comes in
// at the right and the others move left, so 7 5 on a three-digit field is
// 075. BKSP takes the last digit back off. The knobs enter digits too:
// the Large knob moves the cursor along the field and the Small knob
// turns the digit under it. A push of the Small knob or Enter sets the
// value and goes back to the menu; a value out of range leaves the keypad
// open with the field in red. Back, or the BACK key, goes back without a
// change.

// entry is how a value is entered on the keypad.
type entry struct {
	digits   int  // the field's width
	point    int  // digits after the decimal point: 2 for 29.92 in
	signed   bool // +/- works
	min, max float64
	get      func(st state) float64
	set      func(p *Panel, st state, v float64)
}

// keypad is the open keypad, in menuState.
type keypad struct {
	on    bool
	field string           // the ADI field it was opened from (a knob function), or "" for the menu's item
	in    efis.KeypadEntry // what is typed, without the leading zeros
	width int              // entry.digits
	cur   int              // the knobs' cursor
	bad   bool             // the last Enter was out of range
	point int              // entry.point
}

// digits is the field: what is typed, with leading zeros to its width.
func (k keypad) digits() string {
	d := strings.TrimPrefix(k.in.Text, "-")
	return strings.Repeat("0", max(0, k.width-len(d))) + d
}

// neg is whether the field is negative.
func (k keypad) neg() bool { return strings.HasPrefix(k.in.Text, "-") }

// keypadPage is the menu page under a keypad opened from an ADI field:
// it has no items, and closing the keypad closes the menu.
const keypadPage = "keypad"

// fieldEntry is the keypad of an ADI field: the altimeter setting, the
// selected altitude, the airspeed reference and the heading bug. Its
// title is the field's name.
func fieldEntry(st state, f string) (string, *entry) {
	switch f {
	case knobBaro:
		set := func(p *Panel, st state, mb float64) {
			p.edit(func(s *settings) { s.std = false })
			p.setBaro(st, mb)
		}
		if st.hPa {
			return "BARO", &entry{digits: 4, min: 946, max: 1084, get: func(st state) float64 { return st.baroMB }, set: set}
		}
		return "BARO", &entry{digits: 4, point: 2, min: 27.94, max: 32.01,
			get: func(st state) float64 { return st.baroMB * 0.0295300 },
			set: func(p *Panel, st state, in float64) { set(p, st, in/0.0295300) }}
	case knobAlt:
		return "ALT", &entry{digits: 5, min: 0, max: 50000,
			get: func(st state) float64 { return float64(st.ap.AltitudeTarget) },
			set: func(p *Panel, _ state, v float64) { p.ctl().Set("AP_ALTITUDE", 0, float32(v)) }}
	case knobIAS:
		return "IAS", &entry{digits: 3, min: 20, max: 400,
			get: func(st state) float64 {
				if st.selIAS <= 0 {
					return float64(st.air.IAS)
				}
				return st.selIAS
			},
			set: func(p *Panel, _ state, v float64) { p.ctl().Set("AP_AIRSPEED", 0, float32(v)) }}
	case knobHdg:
		return "HDG", &entry{digits: 3, min: 1, max: 360,
			get: func(st state) float64 { return float64(st.ap.HeadingLock) },
			set: func(p *Panel, _ state, v float64) { p.ctl().Set("HEADING_BUG", 0, float32(geo.Norm360(v))) }}
	}
	return "", nil
}

// Keypad geometry (the figure).
var (
	kpField = image.Rect(144, 44, 240, 112)
	kpBksp  = image.Rect(246, 44, 330, 112)
	kpBack  = image.Rect(14, 162, 104, 286)
	kpEnter = image.Rect(380, 162, 466, 286)
	kpKeyX  = [3]int{112, 201, 290}
	kpKeyY  = [4]int{128, 196, 264, 332}
	kpKeyW  = 84
	kpKeyH  = 64
)

// kpKeys are the keys by row and column; "" is no key.
var kpKeys = [4][3]string{{"1", "2", "3"}, {"4", "5", "6"}, {"7", "8", "9"}, {"+/-", "0", ""}}

func kpKeyRect(row, col int) image.Rectangle {
	return image.Rect(kpKeyX[col], kpKeyY[row], kpKeyX[col]+kpKeyW, kpKeyY[row]+kpKeyH)
}

// entryNow is what the open keypad enters: an ADI field, or the menu's
// item (its label is the keypad's title).
func (st state) entryNow() (item, *entry, bool) {
	if !st.menu.kp.on {
		return item{}, nil, false
	}
	if f := st.menu.kp.field; f != "" {
		title, e := fieldEntry(st, f)
		return item{label: title}, e, e != nil
	}
	items := pages[st.menu.page]
	if st.menu.sel < 0 || st.menu.sel >= len(items) || items[st.menu.sel].entry == nil {
		return item{}, nil, false
	}
	it := items[st.menu.sel]
	return it, it.entry, true
}

// openKeypad opens the keypad on the selected item's value.
func (p *Panel) openKeypad(e *entry, st state) {
	k := newKeypad(e, st)
	p.mu.Lock()
	p.menu.kp = k
	p.mu.Unlock()
}

// openFieldKeypad opens the keypad of an ADI field, over the page.
func (p *Panel) openFieldKeypad(st state, f string) {
	_, e := fieldEntry(st, f)
	if e == nil {
		return
	}
	k := newKeypad(e, st)
	k.field = f
	p.mu.Lock()
	p.menu = menuState{page: keypadPage, root: keypadPage, kp: k}
	p.mu.Unlock()
}

// newKeypad is a keypad on e's value now.
func newKeypad(e *entry, st state) keypad {
	v := math.Round(e.get(st) * math.Pow10(e.point))
	s := strconv.Itoa(int(math.Abs(v)))
	if len(s) > e.digits {
		s = s[len(s)-e.digits:]
	}
	if v < 0 && e.signed {
		s = "-" + s
	}
	return keypad{on: true, in: efis.NewKeypadEntry(s), width: e.digits, point: e.point}
}

// closeKeypad goes back to the menu page, or to the instruments from an
// ADI field.
func (p *Panel) closeKeypad() {
	p.mu.Lock()
	if p.menu.kp.field != "" {
		p.menu = menuState{}
	} else {
		p.menu.kp = keypad{}
	}
	p.mu.Unlock()
}

// editKeypad changes the open keypad.
func (p *Panel) editKeypad(fn func(k *keypad, e *entry)) {
	st := p.snapshot()
	_, e, ok := st.entryNow()
	if !ok {
		return
	}
	p.mu.Lock()
	fn(&p.menu.kp, e)
	p.mu.Unlock()
}

// kpPress is a touch on a keypad key: a digit, "+/-" or "BKSP". A digit
// typed into a full field pushes the first one out.
func (p *Panel) kpPress(key string) {
	p.editKeypad(func(k *keypad, e *entry) {
		if key == "+/-" && !e.signed {
			return
		}
		k.in.Press(key, efis.KeypadRules{Digits: k.width, Signed: e.signed, Roll: true})
		k.bad = false
	})
}

// kpKnob is a turn of a knob on the keypad: the Large knob moves the
// cursor, the Small knob turns the digit under it.
func (p *Panel) kpKnob(name string, n int) {
	p.editKeypad(func(k *keypad, _ *entry) {
		if name == "LARGE" {
			k.cur = max(0, min(k.width-1, k.cur+n))
		} else {
			ds := k.digits()
			d := (int(ds[k.cur]-'0')+n)%10 + 10
			sign := ""
			if k.neg() {
				sign = "-"
			}
			k.in.Text = sign + ds[:k.cur] + string(rune('0'+d%10)) + ds[k.cur+1:]
		}
		k.in.Fresh, k.bad = false, false
	})
}

// value is the number in the field.
func (k keypad) value() float64 {
	v, _ := k.in.Value()
	return v / math.Pow10(k.point)
}

// kpEnter sets the value and goes back to the menu, or marks the field
// when the value is out of range.
func (p *Panel) kpEnter() {
	st := p.snapshot()
	_, e, ok := st.entryNow()
	if !ok {
		return
	}
	v := st.menu.kp.value()
	if v < e.min || v > e.max {
		p.mu.Lock()
		p.menu.kp.bad = true
		p.mu.Unlock()
		return
	}
	e.set(p, st, v)
	p.closeKeypad()
}

// kpTouch is a touch on the keypad.
func (p *Panel) kpTouch(pt image.Point) {
	switch {
	case pt.In(kpBack):
		p.closeKeypad()
		return
	case pt.In(kpEnter):
		p.kpEnter()
		return
	case pt.In(kpBksp):
		p.kpPress("BKSP")
		return
	}
	for r, row := range kpKeys {
		for c, k := range row {
			if k != "" && pt.In(kpKeyRect(r, c)) {
				p.kpPress(k)
				return
			}
		}
	}
}

// drawKeypad draws the keypad over the screen.
func drawKeypad(c *gfx.Canvas, st state) {
	it, e, ok := st.entryNow()
	if !ok {
		return
	}
	k := st.menu.kp
	c.Shade(c.Bounds(), color.RGBA{0, 0, 0, 0xe0})
	c.TextC(cx, 14, it.labelNow(st), titleBlue, efis.Mid)

	// the Entered Data field: highlighted whole when just opened, else
	// the cursor's digit
	cw := gfx.TextW("0", efis.Big) + 2 // a slot for each character
	f := kpField
	if w := (k.width+2)*cw + 16; w > f.Dx() {
		f.Min.X = f.Max.X - w // a long field grows to the left
	}
	c.FillRound(f, 6, color.RGBA{0x30, 0x36, 0x3c, 0xff})
	rim := color.Color(color.RGBA{0x8a, 0x96, 0xa2, 0xff})
	if k.bad {
		rim = red
	}
	c.RoundRect(f, 6, 2, rim)
	// the characters, each with its digit's index (-1 for the sign and the
	// decimal point)
	type char struct {
		s string
		d int
	}
	var text []char
	if k.neg() {
		text = append(text, char{"-", -1})
	}
	ds := k.digits()
	for i := range len(ds) {
		if k.point > 0 && i == len(ds)-k.point {
			text = append(text, char{".", -1})
		}
		text = append(text, char{ds[i : i+1], i})
	}
	x0 := f.Min.X + (f.Dx()-cw*len(text))/2
	ty := f.Min.Y + (f.Dy()-gfx.LineH(efis.Big))/2
	for i, ch := range text {
		fg := color.Color(white)
		x := x0 + i*cw
		if k.in.Fresh || (ch.d >= 0 && ch.d == k.cur) {
			c.Fill(image.Rect(x-1, ty, x+cw+1, ty+gfx.LineH(efis.Big)), color.RGBA{0xa8, 0xe6, 0xf0, 0xff})
			fg = black
		}
		c.TextC(x+cw/2, ty, ch.s, fg, efis.Big)
	}

	drawKeyFace(c, kpBksp, false)
	c.TextC(kpBksp.Min.X+kpBksp.Dx()/2, kpBksp.Min.Y+8, "BKSP", white, efis.Body)
	ay := kpBksp.Max.Y - 22
	c.ThickLine(kpBksp.Min.X+28, ay, kpBksp.Max.X-16, ay, 3, color.RGBA{0x3a, 0xa8, 0xe0, 0xff})
	efis.Tri(c, float64(kpBksp.Min.X+16), float64(ay), float64(kpBksp.Min.X+30), float64(ay-8), float64(kpBksp.Min.X+30), float64(ay+8),
		color.RGBA{0x3a, 0xa8, 0xe0, 0xff})

	for r, row := range kpKeys {
		for col, key := range row {
			if key == "" {
				continue
			}
			kr := kpKeyRect(r, col)
			drawKeyFace(c, kr, false)
			fg, font := color.Color(white), efis.Big
			if key == "+/-" {
				font = efis.Mid
				if !e.signed {
					fg = grey
				}
			}
			c.TextC(kr.Min.X+kr.Dx()/2, kr.Min.Y+(kr.Dy()-gfx.LineH(font))/2, key, fg, font)
		}
	}
	drawBack(c, kpBack, false)
	drawKeyFace(c, kpEnter, false)
	ex := kpEnter.Min.X + kpEnter.Dx()/2
	c.TextC(ex, kpEnter.Min.Y+20, "Enter", white, efis.Mid)
	ey := kpEnter.Max.Y - 40
	blue := color.RGBA{0x3a, 0xa8, 0xe0, 0xff}
	c.ThickLine(ex+22, ey-14, ex+22, ey, 3, blue)
	c.ThickLine(ex-12, ey, ex+22, ey, 3, blue)
	efis.Tri(c, float64(ex-24), float64(ey), float64(ex-10), float64(ey-8), float64(ex-10), float64(ey+8), blue)
}
