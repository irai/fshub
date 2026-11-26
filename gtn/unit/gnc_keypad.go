package unit

import (
	"image"
	"strings"

	"github.com/irai/fshub/gns/gfx"
)

// ---- GNC 355 alphanumeric keypad ----
//
// The GNC's keypad has three keysets, A-M, N-Z and 123, chosen with keys
// or a sideways swipe; A-M is active by default and dots in the bar show
// which set is active (PG 1-10). The top row holds the entry field, the
// match, BKSP and the A-M and N-Z keys; the 123 key ends the first key row
// and Enter the second (trainer).

// gncKeySets are the keysets' rows, in order.
var gncKeySets = [3][2]string{
	{"ABCDEFG", "HIJKLM"},
	{"NOPQRST", "UVWXYZ"},
	{"12345", "67890"},
}

// GNC keypad geometry (trainer, scaled): eight key columns.
var (
	gkEntry = image.Rect(76, 5, 264, 34)
	gkMatch = image.Rect(270, 3, 396, 56)
	gkBksp  = image.Rect(400, 3, 461, 56)
	gkSetAM = image.Rect(465, 3, 526, 56)
	gkSetNZ = image.Rect(530, 3, 591, 56)
	gkRowY  = [2]int{60, 119}
)

const gkKeyH, gkKeyW, gkPitch = 54, 61, 65

// gncKey is the key in column col (0-7) of key row row (0-1).
func gncKey(row, col int) image.Rectangle {
	x := 75 + col*gkPitch
	return image.Rect(x, gkRowY[row], x+gkKeyW, gkRowY[row]+gkKeyH)
}

// gncEnterKey is Enter: the last two columns of the second row.
var gncEnterKey = image.Rect(gncKey(1, 6).Min.X, gkRowY[1], gncKey(1, 7).Max.X, gkRowY[1]+gkKeyH)

// gncSpaceKey is Space, for free text: two free columns of the 123 set.
var gncSpaceKey = image.Rect(gncKey(0, 5).Min.X, gkRowY[0], gncKey(0, 6).Max.X, gkRowY[0]+gkKeyH)

// pagerDots is a page that shows dots in the bar instead of its title: n
// pages, cur active.
type pagerDots interface{ dots() (n, cur int) }

func (p *keypadPage) dots() (int, int) { return len(gncKeySets), p.set }

// drag: a sideways swipe changes the keyset (PG 1-10).
func (p *keypadPage) drag(u *Unit, x, y, dx, dy int) {
	if u.model != GNC355 {
		return
	}
	if n := p.swipe.add(dx, 80); n != 0 {
		p.set = clamp(p.set-n, 0, len(gncKeySets)-1)
	}
}

func (p *keypadPage) drawGNC(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	m := p.match(u)
	// entry field: the characters with the cursor block, the field name below
	c.FillRound(gkEntry, 3, entryBg)
	tx, ty := gkEntry.Min.X+4, gkEntry.Min.Y+(gkEntry.Dy()-gfx.LineH(gfx.Ident))/2
	shown := string(p.text)
	cw := gfx.TextW("W", gfx.Ident)
	n := p.limit()
	if p.textEnter != nil {
		// free text: what fits before the cursor, then the rest
		head := shown[:p.pos]
		for gfx.TextW(head, gfx.Body) > gkEntry.Dx()-14 {
			head = head[1:]
		}
		ty = gkEntry.Min.Y + (gkEntry.Dy()-gfx.LineH(gfx.Body))/2
		c.Text(tx, ty, head, cyan, gfx.Body)
		cx := tx + gfx.TextW(head, gfx.Body)
		c.Fill(image.Rect(cx, ty+2, cx+2, ty+gfx.LineH(gfx.Body)-1), cyan)
		c.Text(cx+3, ty, truncate(shown[p.pos:], gfx.Body, gkEntry.Max.X-cx-6), cyan, gfx.Body)
		n = 0
	}
	for i := 0; i < n && i <= len(shown); i++ {
		ch := "_"
		if i < len(shown) {
			ch = shown[i : i+1]
		}
		if i == p.pos {
			c.Fill(image.Rect(tx-1, ty+2, tx+cw-1, ty+gfx.LineH(gfx.Ident)-1), cyan)
			c.Text(tx, ty, ch, black, gfx.Ident)
		} else {
			c.Text(tx, ty, ch, cyan, gfx.Ident)
		}
		tx += cw
	}
	sub := p.title()
	if p.typed && m != nil {
		sub = m.Name
	}
	c.Text(gkEntry.Min.X+2, gkEntry.Max.Y+2, truncate(sub, gfx.Body, gkMatch.Min.X-gkEntry.Min.X-6), white, gfx.Body)

	// the match: touch to take it; "No suggestion" when there is none
	drawKeyFace(c, gkMatch, false)
	switch {
	case p.textEnter != nil:
		lines := wrapText(shown, gfx.Label, gkMatch.Dx()-10)
		for i, l := range lines {
			if i == 3 {
				break
			}
			c.Text(gkMatch.Min.X+5, gkMatch.Min.Y+4+i*gfx.LineH(gfx.Label), l, white, gfx.Label)
		}
	case m == nil:
		c.Text(gkMatch.Min.X+6, gkMatch.Min.Y+4, "______", dim, gfx.Ident)
		c.Text(gkMatch.Min.X+4, gkMatch.Max.Y-gfx.LineH(gfx.Body)-2, truncate("No suggestion", gfx.Body, gkMatch.Dx()-6), dim, gfx.Body)
	default:
		c.Text(gkMatch.Min.X+6, gkMatch.Min.Y+3, m.Ident, white, gfx.Ident)
		c.Text(gkMatch.Min.X+6, gkMatch.Max.Y-gfx.LineH(gfx.Label)-3, truncate(m.Name, gfx.Label, gkMatch.Dx()-10), white, gfx.Label)
		drawIcon(c, kindIcon(m.Kind), image.Rect(gkMatch.Max.X-22, gkMatch.Min.Y+6, gkMatch.Max.X-6, gkMatch.Min.Y+22), false)
		u.hit(gkMatch, func() { u.back(); p.enter(u.DB.Complete(m, u.Procs)) })
	}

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
	// BKSP: the caption over a left arrow
	drawKeyFace(c, gkBksp, false)
	c.TextC(gkBksp.Min.X+gkBksp.Dx()/2, gkBksp.Min.Y+6, "BKSP", white, gfx.Label)
	ax, ay := gkBksp.Min.X+gkBksp.Dx()/2, gkBksp.Min.Y+36
	c.ThickLine(ax-14, ay, ax+16, ay, 2, white)
	c.FillPoly([][2]float64{{float64(ax - 20), float64(ay)}, {float64(ax - 12), float64(ay - 5)}, {float64(ax - 12), float64(ay + 5)}}, white)
	u.hit(gkBksp, p.backspace)

	key(gkSetAM, "A–M", gfx.Ident, p.set == 0, func() { p.set = 0 })
	key(gkSetNZ, "N–Z", gfx.Ident, p.set == 1, func() { p.set = 1 })
	key(gncKey(0, 7), "123", gfx.Ident, p.set == 2, func() { p.set = 2 })
	for row, chars := range gncKeySets[p.set] {
		for col := 0; col < len(chars); col++ {
			ch := chars[col]
			key(gncKey(row, col), chars[col:col+1], gfx.Value, false, func() { p.typeChar(ch) })
		}
	}
	if p.textEnter != nil && p.set == 2 {
		key(gncSpaceKey, "Space", gfx.Body, false, func() { p.typeChar(' ') })
	}

	// Enter: the caption over a return arrow
	noEnter := !p.typed || m == nil && !p.mayFetch(u)
	if p.textEnter != nil {
		noEnter = strings.TrimSpace(string(p.text)) == ""
	}
	col := colorT(white)
	if noEnter {
		col = dim
	}
	e := gncEnterKey
	drawKeyFace(c, e, false)
	c.TextC(e.Min.X+e.Dx()/2, e.Min.Y+6, "Enter", col, gfx.Body)
	ex, ey := e.Min.X+e.Dx()/2+22, e.Min.Y+28
	c.ThickLine(ex, ey, ex, ey+10, 2, col)
	c.ThickLine(ex, ey+10, ex-38, ey+10, 2, col)
	c.FillPoly([][2]float64{{float64(ex - 44), float64(ey + 10)}, {float64(ex - 36), float64(ey + 5)}, {float64(ex - 36), float64(ey + 15)}}, col)
	if !noEnter {
		u.hit(e, func() { p.accept(u) })
	}
}

// drawDots draws n page dots centred on x, the current one cyan (trainer
// keypad: the keyset indicator in the bar).
func drawDots(c *gfx.Canvas, x, y, n, cur int) {
	const pitch, r = 12, 3
	x0 := x - (n-1)*pitch/2
	for i := 0; i < n; i++ {
		col := colorT(white)
		if i == cur {
			col = cyan
		}
		c.Disc(x0+i*pitch, y, r, col)
	}
}
