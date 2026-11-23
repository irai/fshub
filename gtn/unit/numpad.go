package unit

import (
	"image"
	"strings"
	"time"

	"github.com/irai/fshub/gns/gfx"
)

// ---- numeric keypad ----

// numPage enters a number (trainer "Ground Speed" keypad: the entry with
// its unit, BKSP, round keys 1-5 / 6-0, Enter in the lower right; hint
// "Num Entry / Psh Enter"). A format with '#' slots ("##:##", "##.##")
// fixes the digits and the separators; without one, up to max digits.
// The large knob moves the cursor, the small knob steps the digit, a push
// is Enter.
type numPage struct {
	heading string
	unit    string
	format  string // '#' digit slots; "" = free number of up to max digits
	max     int
	digits  []byte
	pos     int
	typed   bool
	signed  bool // +/- key (temperatures, altitudes)
	neg     bool
	enter   func(digits string, neg bool)
}

// newNumPage starts with the current value's digits shown (not yet typed
// over, as the trainer shows "0 KT").
func newNumPage(heading, unit, format string, max int, current string, enter func(string, bool)) *numPage {
	p := &numPage{heading: heading, unit: unit, format: format, max: max, enter: enter}
	if format != "" {
		p.max = strings.Count(format, "#")
	}
	for i := 0; i < len(current); i++ {
		if c := current[i]; c >= '0' && c <= '9' && len(p.digits) < p.max {
			p.digits = append(p.digits, c)
		}
	}
	return p
}

func (p *numPage) title() string { return p.heading }

func (p *numPage) keys(u *Unit) frameKeys {
	fk := frameKeys{
		right: []*softKey{{label: "Enter", fn: func() { p.accept(u) }, disabled: !p.complete()}},
		hint:  "Num Entry / Psh Enter",
	}
	if p.signed {
		fk.menu = &softKey{label: "+/-", fn: func() { p.neg, p.typed = !p.neg, true }}
	}
	if p.typed {
		fk.back = &softKey{label: "Cancel", icon: iconCancel, fn: u.back}
	}
	return fk
}

// complete: a format needs every slot filled; a free number one digit.
func (p *numPage) complete() bool {
	if p.format != "" {
		return len(p.digits) == p.max
	}
	return len(p.digits) > 0
}

func (p *numPage) accept(u *Unit) {
	if !p.complete() {
		return
	}
	u.back()
	p.enter(string(p.digits), p.neg)
}

func (p *numPage) push(u *Unit) { p.accept(u) }

func (p *numPage) typeDigit(d byte) {
	if !p.typed {
		p.digits, p.pos, p.typed = nil, 0, true
	}
	if p.pos < len(p.digits) {
		p.digits[p.pos] = d
		p.pos++
		return
	}
	if len(p.digits) < p.max {
		p.digits = append(p.digits, d)
		p.pos = len(p.digits)
	}
}

func (p *numPage) backspace() {
	if !p.typed {
		p.digits, p.pos, p.typed = nil, 0, true
		return
	}
	if p.pos > 0 {
		p.digits = append(p.digits[:p.pos-1], p.digits[p.pos:]...)
		p.pos--
	}
}

func (p *numPage) knob(u *Unit, k Knob, n int) {
	if !p.typed {
		p.typed = true
		p.pos = 0
	}
	if k == Large {
		p.pos = clamp(p.pos+n, 0, min(len(p.digits), p.max-1))
		return
	}
	for p.pos >= len(p.digits) {
		p.digits = append(p.digits, '0')
	}
	d := int(p.digits[p.pos]-'0') + n
	p.digits[p.pos] = byte('0' + ((d%10)+10)%10)
}

// text renders the entry with its separators and blanks.
func (p *numPage) text() (string, int) {
	cursor := -1
	if p.format == "" {
		s := string(p.digits)
		if s == "" {
			s = "_"
		}
		if p.typed {
			cursor = p.pos
		}
		return s, cursor
	}
	var b strings.Builder
	slot := 0
	for i := 0; i < len(p.format); i++ {
		if p.format[i] != '#' {
			b.WriteByte(p.format[i])
			continue
		}
		if p.typed && slot == p.pos {
			cursor = b.Len()
		}
		if slot < len(p.digits) {
			b.WriteByte(p.digits[slot])
		} else {
			b.WriteByte('_')
		}
		slot++
	}
	return b.String(), cursor
}

// geometry (trainer, scaled)
var (
	npEntry = image.Rect(155, 33, 386, 71)
	npBksp  = image.Rect(396, 9, 462, 74)
	npX     = [5]int{110, 190, 270, 351, 431}
	npY     = [2]int{123, 203}
)

const npR = 34

// numKeyCentre is the centre of digit key d.
func numKeyCentre(d byte) image.Point {
	i := int(d - '1')
	if d == '0' {
		i = 9
	}
	return image.Pt(npX[i%5], npY[i/5])
}

func (p *numPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	c.TextC(npEntry.Min.X+npEntry.Dx()/2, r.Min.Y+7, p.heading, white, gfx.Body)
	c.FillRound(npEntry, 3, entryBg)
	s, cursor := p.text()
	if p.neg {
		s = "-" + s
		if cursor >= 0 {
			cursor++
		}
	}
	size := gfx.Ident
	w := gfx.TextW(s, size)
	uw := 0
	if p.unit != "" {
		uw = 4 + gfx.TextW(p.unit, gfx.Body)
	}
	x := npEntry.Min.X + (npEntry.Dx()-w-uw)/2
	y := npEntry.Min.Y + (npEntry.Dy()-gfx.LineH(size))/2
	col := cyan
	for i := 0; i < len(s); i++ {
		ch := s[i : i+1]
		cw := gfx.TextW(ch, size)
		if i == cursor || (!p.typed && p.format == "") {
			c.Fill(image.Rect(x, y+2, x+cw+1, y+gfx.LineH(size)-1), cyan)
			c.Text(x, y, ch, black, size)
		} else {
			c.Text(x, y, ch, col, size)
		}
		x += cw
	}
	if cursor >= len(s) {
		cw := gfx.TextW("0", size)
		c.Fill(image.Rect(x, y+2, x+cw, y+gfx.LineH(size)-1), cyan)
		x += cw
	}
	if p.unit != "" {
		c.Text(x+4, y+gfx.Ascent(size)-gfx.Ascent(gfx.Body), p.unit, cyan, gfx.Body)
	}

	drawKeyFace(c, npBksp, false)
	drawCaption(c, npBksp, "BKSP\n<-", white, gfx.Body)
	u.hit(npBksp, p.backspace)
	for _, d := range []byte("1234567890") {
		ctr := numKeyCentre(d)
		kr := image.Rect(ctr.X-npR, ctr.Y-npR, ctr.X+npR, ctr.Y+npR)
		c.FillRoundGrad(kr, npR, keyTop, keyBot)
		c.RoundRect(kr, npR, 1, keyRim)
		c.TextC(ctr.X, ctr.Y-gfx.LineH(gfx.Value)/2, string(d), white, gfx.Value)
		d := d
		u.hit(kr, func() { p.typeDigit(d) })
	}
}

// ---- date entry ----

// datePage chooses a date with Year, Month and Day keys stepped by arrows
// (guide figure 14-19).
type datePage struct {
	heading string
	y, m, d int
	enter   func(y, m, d int)
}

var monthNames = [...]string{"JAN", "FEB", "MAR", "APR", "MAY", "JUN", "JUL", "AUG", "SEP", "OCT", "NOV", "DEC"}

func (p *datePage) title() string { return p.heading }

func (p *datePage) keys(u *Unit) frameKeys {
	return frameKeys{
		back:  &softKey{label: "Cancel", icon: iconCancel, fn: u.back},
		right: []*softKey{{label: "Enter", fn: func() { u.back(); p.enter(p.y, p.m, p.d) }}},
	}
}

func daysIn(y, m int) int {
	return time.Date(y, time.Month(m)+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

func (p *datePage) step(field, n int) {
	switch field {
	case 0:
		p.y = clamp(p.y+n, 2000, 2099)
	case 1:
		p.m = (p.m-1+n+12)%12 + 1
	case 2:
		dm := daysIn(p.y, p.m)
		p.d = (p.d-1+n+dm)%dm + 1
	}
	p.d = min(p.d, daysIn(p.y, p.m))
}

func (p *datePage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	drawTitle(c, r, iconNone, p.heading)
	vals := []string{
		itoa(p.y), monthNames[p.m-1], itoa2(p.d),
	}
	for i, lbl := range []string{"Year", "Month", "Day"} {
		x := r.Min.X + 30 + i*125
		kr := image.Rect(x, r.Min.Y+80, x+100, r.Min.Y+150)
		drawKeyFace(c, kr, false)
		c.TextC(kr.Min.X+kr.Dx()/2, kr.Min.Y+5, lbl, label, gfx.Body)
		c.TextC(kr.Min.X+kr.Dx()/2, kr.Min.Y+30, vals[i], cyan, gfx.Ident)
		up := image.Rect(x+25, r.Min.Y+30, x+75, r.Min.Y+74)
		dn := image.Rect(x+25, r.Min.Y+156, x+75, r.Min.Y+200)
		drawIcon(c, iconUp, up, false)
		drawIcon(c, iconDown, dn, false)
		f := i
		u.hit(up, func() { p.step(f, 1) })
		u.hit(dn, func() { p.step(f, -1) })
	}
}

func itoa(v int) string {
	if v < 0 {
		return "-" + itoa(-v)
	}
	if v < 10 {
		return string(rune('0' + v))
	}
	return itoa(v/10) + string(rune('0'+v%10))
}

func itoa2(v int) string {
	if v < 10 {
		return "0" + itoa(v)
	}
	return itoa(v)
}
