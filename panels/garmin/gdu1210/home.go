package gdu1210

import (
	"image"
	"image/color"

	"github.com/irai/fshub/gns/gfx"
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
		c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+(r.Dy()-gfx.LineH(body))/2, label, col, body)
		return
	}
	keySymbol(c, label, float64(r.Min.X+r.Dx()/2), float64(r.Min.Y+22))
	c.TextC(r.Min.X+r.Dx()/2, r.Max.Y-gfx.LineH(body)-4, label, col, body)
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
			tri(c, tip, y, tip-s*7*d, y-5, tip-s*7*d, y+5, sym)
		}
		c.ThickLine(xi-8, yi, xi+8, yi, 2, sym)
	case "Back", "Close":
		c.ThickLine(xi-8, yi, xi+12, yi, 3, sym)
		c.ThickLine(xi+12, yi, xi+12, yi+8, 3, sym)
		tri(c, x-16, y, x-6, y-8, x-6, y+8, sym)
	case "Enter":
		c.ThickLine(xi-10, yi+4, xi+14, yi+4, 3, sym)
		c.ThickLine(xi+14, yi+4, xi+14, yi-8, 3, sym)
		tri(c, x-18, y+4, x-8, y-4, x-8, y+12, sym)
	case "Home":
		tri(c, x, y-13, x-15, y, x+15, y, sym)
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
	c.TextC(tx+14, b.Min.Y+10, "Home", white, mid)
	hx, hy := float64(tx-34), float64(b.Min.Y+24)
	tri(c, hx, hy-11, hx-11, hy, hx+11, hy, cyan)
	c.Fill(image.Rect(int(hx)-7, int(hy), int(hx)+8, int(hy)+9), cyan)
	for _, t := range homeTiles {
		c.FillRoundGrad(t.r, 6, tileTop, tileBot)
		c.RoundRect(t.r, 6, 2, color.RGBA{0x05, 0x06, 0x08, 0xff})
		col := color.Color(white)
		if t.page == "" {
			col = grey
		}
		// two-word labels on two lines
		lines := []string{t.label}
		if t.label == "Waypoint Info" {
			lines = []string{"Waypoint", "Info"}
		}
		ly := t.r.Max.Y - 8 - len(lines)*gfx.LineH(body)
		for i, l := range lines {
			c.TextC(t.r.Min.X+t.r.Dx()/2, ly+i*gfx.LineH(body), l, col, body)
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
		c.FillPoly([][2]float64{{x - 14, y - 16}, {x - 4, y - 6}, {x - 14, y + 4}, {x - 24, y - 6}}, white)
		outline(c, [][2]float64{{x + 12, y - 2}, {x + 22, y + 8}, {x + 12, y + 18}, {x + 2, y + 8}}, 2, white)
		c.ThickLine(xi+4, yi-6, xi+4, yi-20, 2, white)
		tri(c, x+4, y-24, x, y-16, x+8, y-16, white)
	case pageTerr:
		c.FillPoly([][2]float64{{x - 26, y + 16}, {x - 4, y - 18}, {x + 6, y - 2}, {x + 12, y - 10}, {x + 28, y + 16}}, color.RGBA{0x9a, 0x70, 0x3c, 0xff})
		c.FillPoly([][2]float64{{x - 10, y - 9}, {x - 4, y - 18}, {x + 2, y - 9}}, white)
	case pageChrt:
		c.Fill(image.Rect(xi-20, yi-16, xi+20, yi+16), white)
		for i := 0; i < 4; i++ {
			c.HLine(xi-14, xi+14, yi-10+i*6, grey)
		}
	case pageFPL:
		c.ThickLine(xi-22, yi+12, xi, yi-8, 3, magenta)
		c.ThickLine(xi, yi-8, xi+20, yi+4, 3, white)
		c.Disc(xi-22, yi+12, 4, white)
		c.Disc(xi+20, yi+4, 4, cyan)
	case pageSxm:
		for _, d := range [][3]int{{-10, 0, 11}, {6, -4, 13}, {16, 4, 9}} {
			c.Disc(xi+d[0], yi+d[1], d[2], color.RGBA{0xb0, 0xb4, 0xbc, 0xff})
		}
		c.FillPoly([][2]float64{{x + 2, y + 6}, {x - 6, y + 20}, {x, y + 18}, {x - 4, y + 30}, {x + 8, y + 14}, {x + 2, y + 15}}, yellow)
	case pageEng:
		c.Fill(image.Rect(xi-22, yi-12, xi+18, yi+14), color.RGBA{0x90, 0x96, 0xa0, 0xff})
		for i := 0; i < 4; i++ {
			c.Fill(image.Rect(xi-20+i*10, yi-20, xi-14+i*10, yi-12), color.RGBA{0x90, 0x96, 0xa0, 0xff})
		}
		c.Fill(image.Rect(xi+18, yi-4, xi+26, yi+6), color.RGBA{0x90, 0x96, 0xa0, 0xff})
	default: // not built: a plain grey ring
		c.Ring(xi, yi, 16, 3, grey)
	}
}

// drawPageKeys draws Back and Home, and the map's Menu key, at the foot of
// every MFD page but Home, with the page's title box at the top right of
// the map pages.
func drawPageKeys(c *gfx.Canvas, st state) {
	c.Fill(keyStrip, color.RGBA{0x10, 0x12, 0x16, 0xff})
	drawKey(c, backKey, "Back", white)
	drawKey(c, homeKey, "Home", white)
	if st.mfdPage == pageMap {
		col := color.Color(white)
		if st.mapMenu {
			col = cyan
		}
		drawKey(c, mapMenuKey, "Menu", col)
	}
}

// drawPageTitle draws the title box at the top right of a map page.
func drawPageTitle(c *gfx.Canvas, top int, title string) {
	w := gfx.TextW(title, mid) + 24
	r := image.Rect(mfdRect.Max.X-2-w, top+4, mfdRect.Max.X-2, top+4+gfx.LineH(mid)+8)
	c.FillRound(r, 4, black)
	c.RoundRect(r, 4, 1, fieldRim)
	c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+4, title, white, mid)
}

// Map menu (trainer): the map's orientation and its overlays, each key
// with a green bar when on. Airways, Radar and NEXRAD need data fshub does
// not have: greyed.
type overlayKey struct {
	label string
	get   func(*settings) *bool // nil: not available
	r     image.Rectangle
}

var mapMenuRect = image.Rect(mfdRect.Min.X+2, 452, mfdRect.Max.X-2, 700)

var mapMenuOrient = image.Rect(mapMenuRect.Min.X+10, mapMenuRect.Min.Y+44, mapMenuRect.Min.X+148, mapMenuRect.Min.Y+114)

var overlayKeys = func() []overlayKey {
	x0, y0 := mapMenuRect.Min.X+164, mapMenuRect.Min.Y+44
	const w, h, gx, gy = 160, 44, 10, 8
	at := func(col, row int) image.Rectangle {
		x, y := x0+col*(w+gx), y0+row*(h+gy)
		return image.Rect(x, y, x+w, y+h)
	}
	return []overlayKey{
		{"TOPO", func(s *settings) *bool { return &s.mapTopo }, at(0, 0)},
		{"Terrain", func(s *settings) *bool { return &s.mapTerrain }, at(1, 0)},
		{"Airways", nil, at(0, 1)},
		{"Airspaces", func(s *settings) *bool { return &s.mapAirspace }, at(1, 1)},
		{"Runways", func(s *settings) *bool { return &s.mapRunways }, at(0, 2)},
		{"Traffic", func(s *settings) *bool { return &s.mapTraffic }, at(1, 2)},
		{"Radar", nil, at(0, 3)},
		{"NEXRAD", nil, at(1, 3)},
	}
}()

func drawMapMenu(c *gfx.Canvas, st state) {
	r := mapMenuRect
	c.FillRound(r, 8, color.RGBA{0x18, 0x1a, 0x1e, 0xf0})
	c.RoundRect(r, 8, 2, fieldRim)
	c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+8, "Map Menu", white, mid)
	c.Text(overlayKeys[0].r.Min.X, r.Min.Y+30, "Overlays", white, small)
	k := mapMenuOrient
	c.FillRoundGrad(k, 5, tileTop, tileBot)
	c.TextC(k.Min.X+k.Dx()/2, k.Min.Y+6, "Orientation", white, body)
	_, orient := mapUp(st)
	c.TextC(k.Min.X+k.Dx()/2, k.Min.Y+34, orient, cyan, body)
	s := st.settings
	for _, o := range overlayKeys {
		c.FillRoundGrad(o.r, 5, tileTop, tileBot)
		col := color.Color(white)
		bar := color.Color(darkGrey)
		if o.get == nil {
			col = grey
		} else if *o.get(&s) {
			bar = green
		}
		c.TextC(o.r.Min.X+o.r.Dx()/2, o.r.Min.Y+6, o.label, col, body)
		c.Fill(image.Rect(o.r.Min.X+30, o.r.Max.Y-9, o.r.Max.X-30, o.r.Max.Y-5), bar)
	}
}

// touchMFD handles touches on the MFD pane in the split layout. It reports
// whether the touch was used.
func (p *Panel) touchMFD(pt image.Point) bool {
	p.mu.Lock()
	page, menu := p.set.mfdPage, p.set.mapMenu
	p.mu.Unlock()
	if !pt.In(mfdRect) {
		return false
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
	case pt.In(backKey):
		p.back()
		return true
	case pt.In(homeKey):
		p.setPage(pageHome)
		return true
	case page == pageMap && pt.In(mapMenuKey):
		p.toggle(func(s *settings) { s.mapMenu = !s.mapMenu })
		return true
	}
	if page == pageMap && menu && pt.In(mapMenuRect) {
		if pt.In(mapMenuOrient) {
			p.toggle(func(s *settings) { s.northUp = !s.northUp })
		}
		for _, o := range overlayKeys {
			if pt.In(o.r) && o.get != nil {
				p.toggle(func(s *settings) { b := o.get(s); *b = !*b })
			}
		}
		return true
	}
	return false
}

// setPage shows an MFD page, remembering the one it replaces for Back.
func (p *Panel) setPage(page string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.set.mfdPage != page {
		p.set.prevPage, p.set.mfdPage = p.set.mfdPage, page
	}
	p.set.mapMenu = false
}

// back returns to the page shown before, or Home.
func (p *Panel) back() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.set.mapMenu {
		p.set.mapMenu = false
		return
	}
	prev := p.set.prevPage
	if prev == "" || prev == p.set.mfdPage {
		prev = pageHome
	}
	p.set.prevPage, p.set.mfdPage = p.set.mfdPage, prev
}
