package gdu1210

import (
	"image"
	"image/color"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/garmin/efis"
)

// The MFD's Home page and page keys (PG section 1, trainer). In the split
// layout the MFD opens on Home: a grid of keys, one per page. Every other
// page has Back and Home keys at its foot, and the map a Menu key with its
// overlay settings. The Full key on the PFD takes the PFD across the MFD;
// there an MFD key brings the split layout back.

const pageHome = "HOME"

// homeTile is a key on the Home page.
type homeTile struct {
	label string
	page  string // "" when fshub has no such page (greyed)
	r     image.Rectangle
}

// homeTiles follow the trainer's Home page: three columns, Engine alone in
// the middle of the last row. Waypoint Info, Music and System are not
// built.
var homeTiles = func() []homeTile {
	const w, h, gap = 118, 112, 16
	x0, y0 := mfdRect.Min.X+(mfdRect.Dx()-3*w-2*gap)/2, 84
	at := func(col, row int) image.Rectangle {
		x, y := x0+col*(w+gap), y0+row*(h+gap)
		return image.Rect(x, y, x+w, y+h)
	}
	return []homeTile{
		{"Map", pageMap, at(0, 0)}, {"Traffic", pageTrfc, at(1, 0)}, {"Terrain", pageTerr, at(2, 0)},
		{"Charts", pageChrt, at(0, 1)}, {"Flight Plan", pageFPL, at(1, 1)}, {"Weather", pageSxm, at(2, 1)},
		{"Waypoint Info", "", at(0, 2)}, {"Music", "", at(1, 2)}, {"System", "", at(2, 2)},
		{"Engine", pageEng, at(1, 3)},
	}
}()

// pageTitles name the pages in their title box.
var pageTitles = map[string]string{pageMap: "Map", pageTrfc: "Traffic", pageTerr: "Terrain", pageChrt: "Charts",
	pageFPL: "Flight Plan", pageSxm: "Weather", pageEng: "Engine"}

// Page keys along the foot of the MFD, and the MFD key of the full layout.
var (
	backKey    = image.Rect(mfdRect.Min.X+2, 706, mfdRect.Min.X+76, 780)
	homeKey    = image.Rect(mfdRect.Min.X+90, 706, mfdRect.Min.X+164, 780)
	mapMenuKey = image.Rect(mfdRect.Min.X+266, 706, mfdRect.Min.X+340, 780)
	// mfdKey replaces the Full key in the full layout, at the right of the
	// wide PFD (trainer).
	mfdKey   = image.Rect(mfdRect.Max.X-80, 706, mfdRect.Max.X-2, 780)
	keyStrip = image.Rect(mfdRect.Min.X, 700, mfdRect.Max.X, mfdRect.Max.Y)
)

var (
	tileTop = color.RGBA{0x16, 0x1c, 0x24, 0xff} // trainer: dark blue-grey to black
	tileBot = color.RGBA{0x00, 0x00, 0x00, 0xff}
	homeBg  = color.RGBA{0x38, 0x39, 0x3e, 0xff}
)

// drawKey draws an on-screen key as on the trainer: slate shading to
// black inside a slate rim (keyBox), a symbol of our own and the label at the foot. Keys
// too short for a symbol (CDI) have the label in the middle.
func drawKey(c *gfx.Canvas, r image.Rectangle, label string, col color.Color) {
	keyBox(c, r)
	if r.Dy() < 50 {
		c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+(r.Dy()-gfx.LineH(efis.Body))/2, label, col, efis.Body)
		return
	}
	keySymbol(c, label, float64(r.Min.X+r.Dx()/2), float64(r.Min.Y+22))
	c.TextC(r.Min.X+r.Dx()/2, r.Max.Y-gfx.LineH(efis.Body)-4, label, col, efis.Body)
}

// keySymbol draws a key's symbol centred on (x, y).
func keySymbol(c *gfx.Canvas, label string, x, y float64) {
	sym := color.RGBA{0x9c, 0xd8, 0xf4, 0xff}
	xi, yi := int(x), int(y)
	switch label {
	case "Menu":
		for i := -1; i <= 1; i++ {
			c.ThickLine(xi-13, yi+i*7, xi+13, yi+i*7, 3, sym)
		}
	case "Full", "MFD":
		// a screen with arrows out (Full) or in (MFD)
		c.RoundRect(image.Rect(xi-17, yi-11, xi+17, yi+11), 2, 2, sym)
		d := 1.0
		if label == "MFD" {
			d = -1
		}
		for _, s := range []float64{-1, 1} {
			tip := x + s*(9+3*d)
			efis.Tri(c, tip, y, tip-s*7*d, y-5, tip-s*7*d, y+5, sym)
		}
		c.ThickLine(xi-8, yi, xi+8, yi, 2, sym)
	case "Back", "Close":
		c.ThickLine(xi-8, yi, xi+12, yi, 3, sym)
		c.ThickLine(xi+12, yi, xi+12, yi+8, 3, sym)
		efis.Tri(c, x-16, y, x-6, y-8, x-6, y+8, sym)
	case "Enter":
		c.ThickLine(xi-10, yi+4, xi+14, yi+4, 3, sym)
		c.ThickLine(xi+14, yi+4, xi+14, yi-8, 3, sym)
		efis.Tri(c, x-18, y+4, x-8, y-4, x-8, y+12, sym)
	case "Cancel": // a cross
		c.ThickLine(xi-10, yi-10, xi+10, yi+10, 3, sym)
		c.ThickLine(xi-10, yi+10, xi+10, yi-10, 3, sym)
	case "Setup": // a spanner of our own
		c.ThickLine(xi-10, yi+10, xi+5, yi-5, 4, sym)
		c.Ring(xi+7, yi-7, 6, 3, sym)
	case "Up", "Down":
		d := 1.0
		if label == "Down" {
			d = -1
		}
		efis.Tri(c, x, y-12*d, x-13, y+10*d, x+13, y+10*d, sym)
		efis.Tri(c, x, y+3*d, x-13, y+10*d, x+13, y+10*d, keyMid) // the arrowhead's notch
	case "Home":
		efis.Tri(c, x, y-13, x-15, y, x+15, y, sym)
		c.Fill(image.Rect(xi-10, yi, xi+11, yi+11), sym)
		c.Fill(image.Rect(xi-3, yi+3, xi+4, yi+11), keyMid)
	}
}

// drawHomePage draws the Home page's keys, each with a simple symbol of our
// own (the unit's artwork may not be used).
func drawHomePage(c *gfx.Canvas, st state) {
	b := c.Bounds()
	c.Fill(b, homeBg)
	// title with a house symbol
	tx := b.Min.X + b.Dx()/2
	c.TextC(tx+14, b.Min.Y+10, "Home", efis.White, efis.Mid)
	hx, hy := float64(tx-34), float64(b.Min.Y+24)
	efis.Tri(c, hx, hy-11, hx-11, hy, hx+11, hy, efis.Cyan)
	c.Fill(image.Rect(int(hx)-7, int(hy), int(hx)+8, int(hy)+9), efis.Cyan)
	for _, t := range homeTiles {
		c.FillRoundGrad(t.r, 6, tileTop, tileBot)
		c.RoundRect(t.r, 6, 2, color.RGBA{0x05, 0x06, 0x08, 0xff})
		col := color.Color(efis.White)
		if t.page == "" {
			col = efis.Grey
		}
		// two-word labels on two lines
		lines := []string{t.label}
		if t.label == "Waypoint Info" {
			lines = []string{"Waypoint", "Info"}
		}
		ly := t.r.Max.Y - 8 - len(lines)*gfx.LineH(efis.Body)
		for i, l := range lines {
			c.TextC(t.r.Min.X+t.r.Dx()/2, ly+i*gfx.LineH(efis.Body), l, col, efis.Body)
		}
		tileSymbol(c, t, float64(t.r.Min.X+t.r.Dx()/2), float64(t.r.Min.Y+38))
	}
}

// tileSymbol draws a plain symbol for a Home key, centred on (x, y).
func tileSymbol(c *gfx.Canvas, t homeTile, x, y float64) {
	xi, yi := int(x), int(y)
	switch t.page {
	case pageMap:
		c.Disc(xi, yi, 22, color.RGBA{0x2a, 0x80, 0xc0, 0xff})
		c.Disc(xi-6, yi-4, 9, color.RGBA{0x40, 0xa8, 0x40, 0xff})
		c.Disc(xi+9, yi+7, 7, color.RGBA{0x40, 0xa8, 0x40, 0xff})
	case pageTrfc:
		c.FillPoly([][2]float64{{x - 14, y - 16}, {x - 4, y - 6}, {x - 14, y + 4}, {x - 24, y - 6}}, efis.White)
		efis.Outline(c, [][2]float64{{x + 12, y - 2}, {x + 22, y + 8}, {x + 12, y + 18}, {x + 2, y + 8}}, 2, efis.White)
		c.ThickLine(xi+4, yi-6, xi+4, yi-20, 2, efis.White)
		efis.Tri(c, x+4, y-24, x, y-16, x+8, y-16, efis.White)
	case pageTerr:
		c.FillPoly([][2]float64{{x - 26, y + 16}, {x - 4, y - 18}, {x + 6, y - 2}, {x + 12, y - 10}, {x + 28, y + 16}}, color.RGBA{0x9a, 0x70, 0x3c, 0xff})
		c.FillPoly([][2]float64{{x - 10, y - 9}, {x - 4, y - 18}, {x + 2, y - 9}}, efis.White)
	case pageChrt:
		c.Fill(image.Rect(xi-20, yi-16, xi+20, yi+16), efis.White)
		for i := 0; i < 4; i++ {
			c.HLine(xi-14, xi+14, yi-10+i*6, efis.Grey)
		}
	case pageFPL:
		c.ThickLine(xi-22, yi+12, xi, yi-8, 3, efis.Magenta)
		c.ThickLine(xi, yi-8, xi+20, yi+4, 3, efis.White)
		c.Disc(xi-22, yi+12, 4, efis.White)
		c.Disc(xi+20, yi+4, 4, efis.Cyan)
	case pageSxm:
		for _, d := range [][3]int{{-10, 0, 11}, {6, -4, 13}, {16, 4, 9}} {
			c.Disc(xi+d[0], yi+d[1], d[2], color.RGBA{0xb0, 0xb4, 0xbc, 0xff})
		}
		c.FillPoly([][2]float64{{x + 2, y + 6}, {x - 6, y + 20}, {x, y + 18}, {x - 4, y + 30}, {x + 8, y + 14}, {x + 2, y + 15}}, efis.Yellow)
	case pageEng:
		c.Fill(image.Rect(xi-22, yi-12, xi+18, yi+14), color.RGBA{0x90, 0x96, 0xa0, 0xff})
		for i := 0; i < 4; i++ {
			c.Fill(image.Rect(xi-20+i*10, yi-20, xi-14+i*10, yi-12), color.RGBA{0x90, 0x96, 0xa0, 0xff})
		}
		c.Fill(image.Rect(xi+18, yi-4, xi+26, yi+6), color.RGBA{0x90, 0x96, 0xa0, 0xff})
	default: // not built: a plain grey ring
		c.Ring(xi, yi, 16, 3, efis.Grey)
	}
}

// drawPageKeys draws Back and Home at the foot of every MFD page but
// Home, and the page's Menu key. While a menu is open the Menu key goes,
// and a list that scrolls has Up and Down at the right (trainer).
func drawPageKeys(c *gfx.Canvas, st state) {
	c.Fill(keyStrip, color.RGBA{0x10, 0x12, 0x16, 0xff})
	back := "Back"
	if st.mkp != "" || st.mconfirm != "" {
		back = "Cancel" // a keypad or a confirmation (trainer)
	}
	drawKey(c, backKey, back, efis.White)
	drawKey(c, homeKey, "Home", efis.White)
	if st.mkp != "" {
		if st.mkp == "EST" {
			drawKey(c, setupKey, "Setup", efis.White)
		}
		drawKey(c, enterKey, "Enter", efis.White)
		return
	}
	if st.mconfirm != "" {
		return
	}
	if st.mm.menu == "" {
		if shown, ok := pageHasMenu(st.mfdPage); shown {
			col := color.Color(efis.White)
			if !ok {
				col = efis.Grey
			}
			drawKey(c, mapMenuKey, "Menu", col)
		}
		return
	}
	if st.mm.menu == "fuelcomp" && st.mm.list == "" {
		drawKey(c, setupKey, "Setup", efis.White) // Fuel Computer Setup (trainer)
	}
	if hasScroll(st) {
		for _, k := range []struct {
			r     image.Rectangle
			label string
			n     int
		}{{upKey, "Up", -1}, {downKey, "Down", 1}} {
			col := color.Color(efis.White)
			if !canScroll(st, k.n) {
				col = efis.Grey
			}
			drawKey(c, k.r, k.label, col)
		}
	}
}

// drawPageTitle draws the title box at the top right of a map page.
func drawPageTitle(c *gfx.Canvas, top int, title string) {
	w := gfx.TextW(title, efis.Mid) + 24
	r := image.Rect(mfdRect.Max.X-2-w, top+4, mfdRect.Max.X-2, top+4+gfx.LineH(efis.Mid)+8)
	c.FillRound(r, 4, efis.Black)
	c.RoundRect(r, 4, 1, fieldRim)
	c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+4, title, efis.White, efis.Mid)
}

// touchMFD handles touches on the MFD pane in the split layout. It reports
// whether the touch was used.
func (p *Panel) touchMFD(pt image.Point, st state) bool {
	if !pt.In(mfdRect) {
		return false
	}
	page := st.mfdPage
	if active, _ := anyAdvisory(st); active && pt.In(advKey) {
		p.touchAdvisoryKey(st)
		return true
	}
	if st.advList && pt.In(engPanel) {
		p.toggle(func(s *settings) { s.advList = false })
		return true
	}
	if page == pageHome {
		for _, t := range homeTiles {
			if pt.In(t.r) && t.page != "" {
				p.setPage(t.page)
			}
		}
		return true
	}
	switch {
	case st.mkp != "":
		if pt.In(homeKey) {
			p.setPage(pageHome)
		} else {
			p.touchMKeypad(pt, st)
		}
		return true
	case st.mconfirm != "":
		p.touchConfirm(pt)
		return true
	case pt.In(backKey):
		p.back()
		return true
	case st.mm.menu == "fuelcomp" && pt.In(setupKey):
		p.openMenu(true, "fuelsetup")
		return true
	case pt.In(homeKey):
		p.setPage(pageHome)
		return true
	case st.mm.menu == "" && pt.In(mapMenuKey):
		if shown, ok := pageHasMenu(page); shown && ok {
			p.openMenu(true, page)
		}
		return true
	case st.mm.menu != "" && pt.In(upKey):
		p.mfdScroll(-1, st)
		return true
	case st.mm.menu != "" && pt.In(downKey):
		p.mfdScroll(1, st)
		return true
	}
	if st.mm.menu != "" {
		p.touchMenuKeys(mfdMenus, st.mm, pt, st, true)
		return true
	}
	return false
}

// setPage shows an MFD page, remembering the one it replaces for Back. It
// closes the page's menus.
func (p *Panel) setPage(page string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.set.mfdPage != page {
		p.set.prevPage, p.set.mfdPage = p.set.mfdPage, page
	}
	p.set.mm = menuNav{}
	p.set.mkp, p.set.mconfirm, p.set.advList = "", "", false
}

// back closes an MFD pick list or goes up a menu, else returns to the page
// shown before, or Home.
func (p *Panel) back() {
	p.mu.Lock()
	open := p.set.mm.menu != "" || p.set.mm.list != ""
	p.mu.Unlock()
	if open {
		p.menuBack(true)
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	prev := p.set.prevPage
	if prev == "" || prev == p.set.mfdPage {
		prev = pageHome
	}
	p.set.prevPage, p.set.mfdPage = p.set.mfdPage, prev
}
