package g1000

import (
	"image"
	"image/color"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/garmin/efis"
)

// menu is a page menu (MENU key, PG 1.7) or a confirmation window ("Delete
// all waypoints in flight plan? OK / CANCEL", PG 5.6). The FMS knob moves
// the highlight, ENT selects, CLR or the FMS knob push removes it.
type menu struct {
	title string
	lines []string // text above the items (confirmations)
	items []menuItem
	sel   int
}

// menuItem is one line of a menu. An item that is off is shown grey and
// cannot be selected.
type menuItem struct {
	label string
	act   func(u *Unit)
	off   bool
}

// openMenu shows a page menu; with no items it shows "NO OPTIONS" (PG
// 1.7). Called with the lock held.
func (u *Unit) openMenu(title string, items []menuItem) {
	m := &menu{title: title, items: items}
	m.sel = -1
	m.move(1)
	u.menu = m
}

// confirm asks OK or CANCEL; OK runs ok. Called with the lock held.
func (u *Unit) confirm(title string, lines []string, ok func()) {
	u.menu = &menu{title: title, lines: lines, items: []menuItem{
		{label: "OK", act: func(u *Unit) { ok() }},
		{label: "CANCEL"},
	}}
}

// move moves the highlight n items, past items that are off.
func (m *menu) move(n int) {
	if len(m.items) == 0 {
		return
	}
	step := 1
	if n < 0 {
		step, n = -1, -n
	}
	for ; n > 0; n-- {
		for i := 1; i <= len(m.items); i++ {
			j := m.sel + step*i
			if j < 0 || j >= len(m.items) {
				break
			}
			if !m.items[j].off {
				m.sel = j
				break
			}
		}
	}
	if m.sel < 0 {
		m.sel = 0
	}
}

// menuKey handles a key while a menu is open. Called with the lock held.
func (u *Unit) menuKey(name string) {
	m := u.menu
	switch name {
	case "ENT":
		u.menu = nil
		if m.sel >= 0 && m.sel < len(m.items) && !m.items[m.sel].off && m.items[m.sel].act != nil {
			m.items[m.sel].act(u)
			u.recompute()
		}
	case "CLR", "FMS_PUSH", "MENU":
		u.menu = nil
	}
}

// drawMenu draws the open menu in r's lower right part.
func drawMenu(c *gfx.Canvas, m *menu, area image.Rectangle) {
	lh := gfx.LineH(fBody) + 4
	w := 240
	for _, it := range m.items {
		w = max(w, gfx.TextW(it.label, fBody)+40)
	}
	for _, l := range m.lines {
		w = max(w, gfx.TextW(l, fBody)+40)
	}
	n := max(1, len(m.items)) + len(m.lines)
	h := n*lh + 34
	r := image.Rect(area.Max.X-w-6, area.Max.Y-h-6, area.Max.X-6, area.Max.Y-6)
	if len(m.lines) > 0 { // confirmations sit in the middle
		r = image.Rect(area.Min.X+(area.Dx()-w)/2, area.Min.Y+(area.Dy()-h)/2, 0, 0)
		r.Max = r.Min.Add(image.Pt(w, h))
	}
	title := m.title
	if title == "" {
		title = "PAGE MENU"
	}
	box(c, r, title)
	y := r.Min.Y + 26
	for _, l := range m.lines {
		c.TextC(r.Min.X+r.Dx()/2, y, l, efis.White, fBody)
		y += lh
	}
	if len(m.items) == 0 {
		c.TextC(r.Min.X+r.Dx()/2, y, "NO OPTIONS", efis.White, fBody)
		return
	}
	for i, it := range m.items {
		col := color.Color(efis.White)
		if it.off {
			col = greyText
		}
		x := r.Min.X + 14
		if len(m.lines) > 0 {
			x = r.Min.X + (r.Dx()-gfx.TextW(it.label, fBody))/2
		}
		field(c, x, y, it.label, col, fBody, i == m.sel)
		y += lh
	}
}
