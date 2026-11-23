package unit

import (
	"image"
	"strings"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
)

// ---- waypoint identifier keypad ----

// keypadPage enters a waypoint identifier with the on-screen keys (QWERTY
// or digits) or the knobs: the large knob moves the cursor, the small knob
// steps the character, a push is Enter (trainer hint "Wpt Ident / Psh
// Enter"). The best match is shown beside the entry; Enter takes it.
type keypadPage struct {
	text    []byte
	pos     int // cursor, 0..len(text)
	digits  bool
	typed   bool // something entered: Back becomes Cancel
	initial *navdb.Waypoint
	enter   func(w *navdb.Waypoint)
}

const identMax = 6

func newKeypad(initial *navdb.Waypoint, enter func(w *navdb.Waypoint)) *keypadPage {
	return &keypadPage{initial: initial, enter: enter}
}

func (p *keypadPage) title() string { return "Waypoint Identifier" }
func (p *keypadPage) wide() bool    { return true }

func (p *keypadPage) keys(u *Unit) frameKeys {
	fk := frameKeys{
		menu: &softKey{label: "Find", icon: iconFind, disabled: true},
		hint: "Wpt Ident",
	}
	if p.typed {
		fk.back = &softKey{label: "Cancel", icon: iconCancel, fn: u.back}
		fk.hint = "Wpt Ident / Psh Enter"
	}
	return fk
}

// match is the waypoint the entry names: an exact ident (nearest of
// duplicates), else the first in order starting with the entry.
func (p *keypadPage) match(u *Unit) *navdb.Waypoint {
	s := strings.TrimSpace(string(p.text))
	if s == "" {
		return p.initial
	}
	if ws := u.DB.Find(s, u.state.Pos); len(ws) > 0 {
		return ws[0]
	}
	return u.DB.SpellNFind(s)
}

func (p *keypadPage) typeChar(ch byte) {
	p.typed = true
	if p.pos < len(p.text) {
		p.text[p.pos] = ch
	} else if len(p.text) < identMax {
		p.text = append(p.text, ch)
	} else {
		return
	}
	p.pos = min(p.pos+1, identMax)
	// a character typed into the middle ends the entry there (spell'n'find)
	if p.pos < len(p.text) {
		p.text = p.text[:p.pos]
	}
}

func (p *keypadPage) backspace() {
	p.typed = true
	if p.pos > 0 {
		p.text = append(p.text[:p.pos-1], p.text[p.pos:]...)
		p.pos--
	}
}

func (p *keypadPage) accept(u *Unit) {
	w := p.match(u)
	if w == nil {
		return
	}
	u.back()
	p.enter(w)
}

const identChars = " ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

func (p *keypadPage) knob(u *Unit, k Knob, n int) {
	p.typed = true
	if k == Large {
		p.pos = clamp(p.pos+n, 0, min(len(p.text), identMax-1))
		return
	}
	// small knob: step the character under the cursor, starting from "A"
	cur := byte(' ')
	if p.pos < len(p.text) {
		cur = p.text[p.pos]
	}
	i := strings.IndexByte(identChars, cur)
	if i < 0 {
		i = 0
	}
	i = ((i+n)%len(identChars) + len(identChars)) % len(identChars)
	ch := identChars[i]
	if p.pos < len(p.text) {
		p.text[p.pos] = ch
	} else {
		p.text = append(p.text, ch)
	}
	p.text = p.text[:p.pos+1]
}

func (p *keypadPage) push(u *Unit) { p.accept(u) }

// keypad geometry (trainer, scaled)
var (
	kpEntry = image.Rect(76, 7, 234, 44)
	kpBksp  = image.Rect(239, 7, 305, 69)
	kpMatch = image.Rect(311, 5, 460, 72)
	kpABC   = image.Rect(466, 5, 530, 70)
	kp123   = image.Rect(533, 5, 597, 70)
)

const kpPitch, kpKeyW, kpKeyH = 53, 49, 46

func (p *keypadPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	// entry with cursor
	c.FillRound(kpEntry, 3, entryBg)
	tx := kpEntry.Min.X + 4
	ty := kpEntry.Min.Y + (kpEntry.Dy()-gfx.LineH(gfx.Ident))/2
	shown := string(p.text)
	for i := 0; i <= len(shown) && i < identMax; i++ {
		ch := "_"
		if i < len(shown) {
			ch = shown[i : i+1]
		}
		w := gfx.TextW("W", gfx.Ident)
		if i == p.pos {
			c.Fill(image.Rect(tx-1, ty+2, tx+w-1, ty+gfx.LineH(gfx.Ident)-1), cyan)
			c.Text(tx, ty, ch, black, gfx.Ident)
		} else {
			c.Text(tx, ty, ch, cyan, gfx.Ident)
		}
		tx += w
	}
	m := p.match(u)
	sub := "Waypoint Identifier"
	if p.typed && m != nil {
		sub = m.Name
	}
	c.Text(kpEntry.Min.X+2, kpEntry.Max.Y+6, sub, white, gfx.Label)

	key := func(kr image.Rectangle, s string, size int, disabled bool, fn func()) {
		drawKeyFace(c, kr, false)
		col := white
		if disabled {
			col = dim
		}
		drawCaption(c, kr, s, col, size)
		if !disabled {
			u.hit(kr, fn)
		}
	}
	key(kpBksp, "BKSP\n<-", gfx.Body, false, p.backspace)
	key(kpABC, "ABC", gfx.Ident, !p.digits, func() { p.digits = false })
	key(kp123, "123", gfx.Ident, p.digits, func() { p.digits = true })

	// best match: touch to take it
	drawKeyFace(c, kpMatch, false)
	if m != nil {
		c.Text(kpMatch.Min.X+8, kpMatch.Min.Y+6, m.Ident, white, gfx.Ident)
		c.Text(kpMatch.Min.X+8, kpMatch.Min.Y+34, truncate(m.Name, gfx.Body, kpMatch.Dx()-14), white, gfx.Body)
		drawIcon(c, kindIcon(m.Kind), image.Rect(kpMatch.Max.X-26, kpMatch.Min.Y+8, kpMatch.Max.X-8, kpMatch.Min.Y+26), false)
		u.hit(kpMatch, func() { u.back(); p.enter(m) })
	}

	rows := []string{"QWERTYUIOP", "ASDFGHJKL", "ZXCVBNM"}
	x0 := []int{68, 86, 140}
	if p.digits {
		rows = []string{"123", "456", "789"}
		x0 = []int{227, 227, 227}
	}
	ys := []int{78, 129, 180}
	for ri, row := range rows {
		for i := 0; i < len(row); i++ {
			kr := image.Rect(x0[ri]+i*kpPitch, ys[ri], x0[ri]+i*kpPitch+kpKeyW, ys[ri]+kpKeyH)
			ch := row[i]
			key(kr, row[i:i+1], gfx.Value, false, func() { p.typeChar(ch) })
		}
	}
	if p.digits {
		key(image.Rect(227+3*kpPitch, 129, 227+3*kpPitch+kpKeyW, 129+kpKeyH), "0", gfx.Value, false, func() { p.typeChar('0') })
	}
	key(image.Rect(68, 180, 136, 180+kpKeyH), "Space", gfx.Body, false, func() { p.typeChar(' ') })
	key(image.Rect(513, 180, 597, 180+kpKeyH), "Enter", gfx.Ident, m == nil || !p.typed, func() { p.accept(u) })
}

// truncate shortens s to fit w pixels.
func truncate(s string, size, w int) string {
	for len(s) > 0 && gfx.TextW(s, size) > w {
		s = s[:len(s)-1]
	}
	return s
}

func kindIcon(k navdb.Kind) icon {
	switch k {
	case navdb.Airport:
		return iconAirport
	case navdb.VOR:
		return iconVOR
	case navdb.NDB:
		return iconNDB
	case navdb.Intersection:
		return iconInt
	}
	return iconUser
}
