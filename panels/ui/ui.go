// Package ui is the look of fshub's own screens: the main window
// (app/sysui) and the instructor panel (panels/instructor). It holds the
// colours, the small drawing helpers and the failure cards, so the same
// thing looks and reads the same on both. Screens that copy a real unit do
// not use it.
package ui

import (
	"fmt"
	"image"
	"image/color"
	"strings"

	xdraw "golang.org/x/image/draw"

	"github.com/irai/fshub/gns/gfx"
)

// Colours.
var (
	Ground  = color.RGBA{0x10, 0x12, 0x14, 0xff}
	Footer  = color.RGBA{0x16, 0x19, 0x1c, 0xff}
	Card    = color.RGBA{0x1c, 0x20, 0x24, 0xff}
	Raised  = color.RGBA{0x2a, 0x2f, 0x35, 0xff}
	Pressed = color.RGBA{0x3a, 0x41, 0x49, 0xff}
	Row     = color.RGBA{0x14, 0x17, 0x1a, 0xff}
	RowUsed = color.RGBA{0x26, 0x30, 0x3a, 0xff}
	Line    = color.RGBA{0x2d, 0x33, 0x3a, 0xff}
	Edge    = color.RGBA{0x4a, 0x51, 0x5a, 0xff}
	Text    = color.RGBA{0xf3, 0xf4, 0xf2, 0xff}
	Soft    = color.RGBA{0xc9, 0xce, 0xd3, 0xff}
	Muted   = color.RGBA{0xa9, 0xb0, 0xb7, 0xff}
	Dead    = color.RGBA{0x69, 0x72, 0x7c, 0xff}
	OK      = color.RGBA{0x5f, 0xd3, 0x8d, 0xff}
	Bus     = color.RGBA{0x8a, 0xb4, 0xd8, 0xff}
	Fault   = color.RGBA{0xff, 0xb4, 0x54, 0xff}
	Urgent  = color.RGBA{0xff, 0x6b, 0x5e, 0xff}
	Dark    = color.RGBA{0x10, 0x12, 0x14, 0xff}
	Band    = color.RGBA{0x1f, 0x43, 0x2b, 0xff} // within the tolerance
)

// Clip shortens t to fit w pixels.
func Clip(t string, size, w int) string {
	if gfx.TextW(t, size) <= w {
		return t
	}
	r := []rune(t)
	for len(r) > 0 {
		r = r[:len(r)-1]
		if c := strings.TrimRight(string(r), " ") + "…"; gfx.TextW(c, size) <= w {
			return c
		}
	}
	return ""
}

// Mid draws one line of text centred on the height of r, from x, and
// returns where it ends.
func Mid(c *gfx.Canvas, x int, r image.Rectangle, t string, col color.Color, size int) int {
	c.Text(x, r.Min.Y+(r.Dy()-gfx.LineH(size))/2, t, col, size)
	return x + gfx.TextW(t, size)
}

// Centre draws one line of text in the middle of r.
func Centre(c *gfx.Canvas, r image.Rectangle, t string, col color.Color, size int) {
	Mid(c, r.Min.X+(r.Dx()-gfx.TextW(t, size))/2, r, t, col, size)
}

// Right draws one line of text centred on the height of r, ending at x,
// and returns where it starts.
func Right(c *gfx.Canvas, x int, r image.Rectangle, t string, col color.Color, size int) int {
	x -= gfx.TextW(t, size)
	Mid(c, x, r, t, col, size)
	return x
}

// Wrap breaks t into lines of at most w pixels. A line break in t stays
// one.
func Wrap(t string, size, w int) []string {
	var out []string
	for _, para := range strings.Split(t, "\n") {
		line := ""
		for _, word := range strings.Fields(para) {
			next := word
			if line != "" {
				next = line + " " + word
			}
			if line != "" && gfx.TextW(next, size) > w {
				out = append(out, line)
				next = word
			}
			line = Clip(next, size, w)
		}
		if line != "" {
			out = append(out, line)
		}
	}
	return out
}

// Plural is a count in words: "1 panel", "3 panels".
func Plural(n int, what string) string {
	if n != 1 {
		what += "s"
	}
	return fmt.Sprintf("%d %s", n, what)
}

// ScrollBar shows where the view is when there is more than fits.
func ScrollBar(c *gfx.Canvas, r image.Rectangle, at, most int) {
	if most <= 0 {
		return
	}
	hgt := max(24, r.Dy()*r.Dy()/(r.Dy()+most))
	y := r.Min.Y + (r.Dy()-hgt)*at/most
	c.FillRound(image.Rect(r.Min.X, y, r.Max.X, y+hgt), 2, Edge)
}

// FailItem is one thing on a failure card.
type FailItem struct {
	ID, Name string
	Failed   bool
	// Waiting is when a failure set to come later comes: "At 1500 ft".
	// "": none is set.
	Waiting string
	// Used: what is selected on the screen reads it.
	Used bool
}

// FailCard is a card of things that fail: its name, "Fail all", and a row
// for each with its state. A click on a row fails or restores it.
type FailCard struct {
	Name  string
	Items []FailItem
	RowH  int    // FailRowH, or more for fingers
	Press string // the id of what is pressed
	// Add makes a part of the card clickable. Item and Group are what a
	// click does: on one thing, and on all of them.
	Add   func(id string, r image.Rectangle, fn func())
	Item  func(it FailItem)
	Group func(fail bool)
	// Link is text at the right of the head in place of "Fail all", with
	// what a click on it does.
	Link   string
	OnLink func()
}

// FailRowH is the height of a row with the mouse in mind.
const FailRowH = 28

// failHeadH is the height of a card's name.
const failHeadH = 28

// FailCardH is the height of a card of n rows.
func FailCardH(n, rowH int) int { return failHeadH + n*(rowH+2) + 6 }

// Draw draws the card with its top left at r's.
func (f FailCard) Draw(c *gfx.Canvas, r image.Rectangle) {
	head := image.Rect(r.Min.X, r.Min.Y, r.Max.X, r.Min.Y+failHeadH)
	all := true
	for _, it := range f.Items {
		all = all && it.Failed
	}
	right := r.Max.X - 4
	link, fn := f.Link, f.OnLink
	if link == "" && len(f.Items) > 1 {
		link = "Fail all"
		if all {
			link = "Restore"
		}
		fn = func() { f.Group(!all) }
	}
	if link != "" {
		id := "group:" + f.Name
		col := Bus
		if f.Press == id {
			col = Text
		}
		x := right
		right = Right(c, right, head, link, col, gfx.UISmall)
		f.Add(id, image.Rect(right-6, head.Min.Y, x+6, head.Max.Y), fn)
	}
	Mid(c, r.Min.X+4, head, Clip(f.Name, gfx.UISmall, right-r.Min.X-12), Muted, gfx.UISmall)
	for i, it := range f.Items {
		id := "item:" + it.ID
		y := head.Max.Y + i*(f.RowH+2)
		row := image.Rect(r.Min.X, y, r.Max.X, y+f.RowH)
		bg := Row
		if it.Used {
			bg = RowUsed
		}
		if f.Press == id {
			bg = Pressed
		}
		c.FillRound(row, 5, bg)
		col, t := OK, "OK"
		switch {
		case it.Failed:
			col, t = Fault, "Failed"
			c.RoundRect(row, 5, 1, Fault)
		case it.Waiting != "":
			col, t = Bus, it.Waiting
			c.RoundRect(row, 5, 1, Bus)
		}
		c.Disc(row.Min.X+12, row.Min.Y+f.RowH/2, 3, col)
		x := Right(c, row.Max.X-10, row, t, col, gfx.UISmall)
		Mid(c, row.Min.X+24, row, Clip(it.Name, gfx.UISmall, x-row.Min.X-32), Text, gfx.UISmall)
		f.Add(id, row, func() { f.Item(it) })
	}
}

// Size of a unit's tile.
const (
	TileW = 112
	TileH = 80
)

// UnitTile is a panel that is on: its screen, its name and how it is.
type UnitTile struct {
	Name   string
	Failed bool
	Reason string      // what is wrong with what it reads, or ""
	Img    image.Image // its screen, or nil
	// Glyph draws a small sign of the panel in place of its screen.
	Glyph    func(c *gfx.Canvas, r image.Rectangle)
	Hardware bool // a physical panel: knobs, no screen
	Selected bool
	Pressed  bool
}

// Draw draws the tile in r, TileW by TileH.
func (u UnitTile) Draw(c *gfx.Canvas, r image.Rectangle) {
	bg := Card
	if u.Pressed {
		bg = Pressed
	}
	c.FillRound(r, 8, bg)
	state, col := "OK", OK
	switch {
	case u.Failed:
		state, col = "Failed", Fault
	case u.Reason != "":
		state, col = u.Reason, Fault
	}
	switch {
	case u.Selected:
		c.RoundRect(r, 8, 2, Bus)
	case col == Fault:
		c.RoundRect(r, 8, 1, Fault)
	default:
		c.RoundRect(r, 8, 1, Line)
	}
	pic := image.Rect(r.Min.X+8, r.Min.Y+7, r.Max.X-8, r.Min.Y+41)
	dark := image.Rect(pic.Min.X+18, pic.Min.Y, pic.Max.X-18, pic.Max.Y)
	switch {
	case u.Hardware: // knobs
		for _, dx := range []int{-22, 0, 22} {
			c.Ring((pic.Min.X+pic.Max.X)/2+dx, (pic.Min.Y+pic.Max.Y)/2, 7, 2, Muted)
		}
	case u.Img != nil && !u.Failed:
		Picture(c, pic, u.Img)
	case u.Glyph != nil && !u.Failed:
		u.Glyph(c, dark)
	default:
		c.FillRound(dark, 3, Dark)
	}
	w := r.Dx() - 16
	c.Text(r.Min.X+8, r.Min.Y+44, Clip(u.Name, gfx.UISmall, w), Text, gfx.UISmall)
	c.Text(r.Min.X+8, r.Min.Y+60, Clip(state, gfx.UISmall, w), col, gfx.UISmall)
}

// Picture draws img in r, keeping its shape, at the canvas's resolution.
func Picture(c *gfx.Canvas, r image.Rectangle, img image.Image) {
	b := img.Bounds()
	if b.Empty() || r.Intersect(c.Bounds()).Empty() {
		return
	}
	dw, dh := r.Dx(), b.Dy()*r.Dx()/b.Dx()
	if dh > r.Dy() {
		dw, dh = b.Dx()*r.Dy()/b.Dy(), r.Dy()
	}
	x, y := r.Min.X+(r.Dx()-dw)/2, r.Min.Y+(r.Dy()-dh)/2
	cb := c.Bounds()
	S := c.S
	// a view of the canvas's pixels that ends at its clip
	sub, ok := c.Img.SubImage(image.Rect(cb.Min.X*S, cb.Min.Y*S, cb.Max.X*S, cb.Max.Y*S)).(*image.RGBA)
	if !ok {
		return
	}
	xdraw.BiLinear.Scale(sub, image.Rect(x*S, y*S, (x+dw)*S, (y+dh)*S), img, b, xdraw.Src, nil)
}

// Style is how a button looks.
type Style int

// The styles.
const (
	Plain   Style = iota
	Primary       // the one to press
	Chosen        // the choice that is in effect
	Off           // can't be pressed now
)

// Button draws a button that fills r.
func Button(c *gfx.Canvas, r image.Rectangle, t string, st Style, pressed bool) {
	bg, fg, edge := Raised, Text, Edge
	switch {
	case st == Off:
		bg, fg, edge = Card, Dead, Line
	case st == Primary && pressed:
		bg, fg, edge = Soft, Dark, Soft
	case st == Primary:
		bg, fg, edge = Text, Dark, Text
	case pressed:
		bg = Pressed
	case st == Chosen:
		bg, edge = RowUsed, Bus
	}
	c.FillRound(r, 6, bg)
	if st != Primary {
		c.RoundRect(r, 6, 1, edge)
	}
	lines := Wrap(t, gfx.UIText, r.Dx()-12)
	h := gfx.LineH(gfx.UIText) - 1
	y := r.Min.Y + (r.Dy()-h*len(lines))/2
	for _, l := range lines {
		Centre(c, image.Rect(r.Min.X, y, r.Max.X, y+h), l, fg, gfx.UIText)
		y += h
	}
}
