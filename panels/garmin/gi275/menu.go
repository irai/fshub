package gi275

import (
	"github.com/irai/fshub/gns/geo"
	"image"
	"image/color"
	"math"
	"strconv"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/garmin/efis"
)

// The GI 275 has one dual concentric knob in the lower left corner: a
// Large (outer) and a Small (inner) knob; only the Small knob pushes. The
// screen is a touch screen (GI 275 PG 1.3, Controls). Inputs (bus.Input):
//
//	Knob LARGE       the page: clockwise right, counter-clockwise left; a
//	                 rapid counter-clockwise turn goes to the ADI page; in
//	                 the menu, the selection
//	Knob SMALL       the field or button last touched on the page, else
//	                 the page's own: the altimeter setting on the ADI (1
//	                 hPa a detent), the heading bug on the HSI, the course
//	                 on the CDI, the range on the maps (pages.go); in the
//	                 menu, the selected value, else the selection
//	Key  PUSH        sync the Small knob's function: STD BARO, the heading
//	                 bug to the heading, the altitude, the course; in the
//	                 menu, the selected item
//	Key  PUSH (hold) open or close the menu
//	Key  BACK        the menu's Back button
//	Touch            a page's buttons, an ADI field (touch.go), a menu
//	                 item, its arrows, or Back; above the half-screen
//	                 menu, closes it
//	TouchHold        a field or button: its sync; Back: closes the menu
//	Drag             up from the foot of the screen: the menu; on the
//	                 Map page, pans; in the menu, the selection
//
// At an extreme attitude the ADI's menu and touches are unavailable (PG
// p. 65).

// menuState is the open menu page ("" when closed) and its selection.
type menuState struct {
	page string
	sel  int
	// root is the page a touch on its field opened: Back there closes
	// the menu
	root string
	kp   keypad // the keypad, open over the page (keypad.go)
}

// item is a menu row.
type item struct {
	label   string
	labelOf func(st state) string           // or the label now
	value   func(st state) string           // shown at the right; nil for none
	open    string                          // a page this item opens
	opens   func(st state) string           // or the page it opens now
	act     func(p *Panel, st state)        // a push or a touch
	adj     func(p *Panel, st state, n int) // the Small knob or the arrows
	off     func(st state) bool             // greyed out: not available
	lines   func(st state) []string         // a page of text instead of items
	entry   *entry                          // a touch or a push opens the keypad
}

// pages are the menu tree (PG 1-2 to 1-6, 2-10, 2-12, 2-15 to 2-17).
var pages map[string][]item

// titles are the pages' titles.
var titles = map[string]string{"main": "Menu", "nav": "NAV Options", "backlight": "Backlight", "system": "System",
	"units": "Units", "info": "Info", "battery": "Battery", "messages": "Messages", "misc": "Misc. Field"}

// parents are where Back goes from a page.
var parents = map[string]string{"main": "", "nav": optPage(pageADI), "backlight": "main", "system": "main",
	"messages": "main", "units": "system", "info": "system", "battery": "system", "misc": optPage(pageADI)}

// label is the item's label now.
func (it item) labelNow(st state) string {
	if it.labelOf != nil {
		return it.labelOf(st)
	}
	return it.label
}

// optPage is the name of a page's options page in the menu.
func optPage(page string) string { return "opt:" + page }

func onOff(b bool) string {
	if b {
		return "On"
	}
	return "Off"
}

func init() {
	pages = map[string][]item{
		"main": {
			// the page's own options: the page-specific Options button of
			// the full-screen menu ("ADI Options"), or the generic Options
			// button of a primary unit's half-screen menu (GI 275 PG p. 39)
			{labelOf: func(st state) string {
				if st.halfMenu() {
					return "Options"
				}
				return st.shown() + " Options"
			}, opens: func(st state) string {
				if _, ok := pages[optPage(st.shown())]; ok {
					return optPage(st.shown())
				}
				return ""
			}, off: func(st state) bool { _, ok := pages[optPage(st.shown())]; return !ok }},
			{label: "Backlight", open: "backlight"},
			{label: "System", open: "system"},
			{label: "Messages", open: "messages", value: func(st state) string {
				if len(st.msgs) == 0 {
					return ""
				}
				return strconv.Itoa(len(st.msgs))
			}},
		},
		"nav": {
			{label: "CRS", value: func(st state) string {
				if !st.navOK {
					return "---°"
				}
				return efis.Deg3(st.nav.Crs)
			}, adj: func(p *Panel, st state, n int) { p.turnCourse(st, n) }, off: func(st state) bool { return !st.navOK },
				entry: &entry{digits: 3, min: 1, max: 360, get: func(st state) float64 { return st.nav.Crs },
					set: func(p *Panel, _ state, v float64) {
						v = geo.Norm360(v)
						p.setPending("CRS", v)
						p.ctl().Set("NAV_OBS", 1, float32(v))
					}}},
			// the unit's CDI source, the one every page shows: each
			// navigator's GPS, then VOR1/LOC1 (PG 2-16); fshub reads one NAV
			// receiver, so there is no VOR2
			{label: "CDI Source", value: func(st state) string {
				switch {
				case st.cdi.OK:
					return st.cdi.Name
				case st.nav.LOC:
					return "LOC1"
				}
				return "VOR1"
			}, act: func(p *Panel, st state) { p.stepCDI(st, 1) },
				adj: func(p *Panel, st state, n int) { p.stepCDI(st, n) }},
			{label: "CRS DEVS", value: func(st state) string { return onOff(st.crsDevs) },
				act: func(p *Panel, _ state) { p.edit(func(s *settings) { s.crsDevs = !s.crsDevs }) }},
			{label: "CRS Select", value: func(st state) string { return onOff(st.crsSelect) },
				act: func(p *Panel, _ state) { p.edit(func(s *settings) { s.crsSelect = !s.crsSelect }) }},
			{label: "Mode", value: func(st state) string {
				if st.backCrs {
					return "BC"
				}
				return "ILS"
			}, act: func(p *Panel, _ state) { p.edit(func(s *settings) { s.backCrs = !s.backCrs }) }},
		},
		"backlight": {
			{label: "Offset", value: func(st state) string {
				if st.backlight > 0 {
					return "+" + strconv.Itoa(st.backlight)
				}
				return strconv.Itoa(st.backlight)
			}, adj: func(p *Panel, _ state, n int) {
				p.edit(func(s *settings) { s.backlight = max(-5, min(5, s.backlight+n)) })
			}, entry: &entry{digits: 1, signed: true, min: -5, max: 5, get: func(st state) float64 { return float64(st.backlight) },
				set: func(p *Panel, _ state, v float64) { p.edit(func(s *settings) { s.backlight = int(v) }) }}},
		},
		"system": {
			{label: "Units", open: "units"},
			{label: "Info", open: "info"},
			{label: "Battery", open: "battery"},
		},
		"units": {
			{label: "BARO", value: func(st state) string {
				if st.hPa {
					return "hPa"
				}
				return "inHg"
			}, act: func(p *Panel, _ state) { p.edit(func(s *settings) { s.hPa = !s.hPa }) }},
			{label: "ALT/VS", value: func(st state) string {
				if st.metres {
					return "Meters"
				}
				return "Feet"
			}, act: func(p *Panel, _ state) { p.edit(func(s *settings) { s.metres = !s.metres }) }},
		},
		"info": {{lines: func(state) []string {
			return []string{"GI 275", "fshub simulation", "Not for flight"}
		}}},
		"battery": {{lines: func(state) []string {
			return []string{"No backup battery", "in this simulation"}
		}}},
		"messages": {{lines: func(st state) []string {
			if len(st.msgs) == 0 {
				return []string{"No messages"}
			}
			return st.msgs
		}}},
		"misc": miscItems(),
	}
	optionPages()
	adiOptionPages()
	syncPages()
	pages["system"] = append(pages["system"], item{label: "Crew Profile", open: "crew"})
	titles["crew"], parents["crew"] = "Crew Profile", "system"
	pages["crew"] = []item{{lines: func(state) []string {
		return []string{"Default (active)", "Changes are saved", "to the active profile"}
	}}}
	dataPages()
}

// edit changes the pilot's settings.
func (p *Panel) edit(fn func(*settings)) {
	p.mu.Lock()
	fn(&p.set)
	p.saveLocked()
	p.mu.Unlock()
}

// setMenu opens a page with its first item selected, or closes the menu.
func (p *Panel) setMenu(page string) {
	p.mu.Lock()
	p.menu = menuState{page: page}
	p.mu.Unlock()
}

// back is the Back button: the page above, or the menu closed. From the
// page a touch on its field opened it goes back to the instruments.
func (p *Panel) back() {
	p.mu.Lock()
	m := p.menu
	p.mu.Unlock()
	switch {
	case m.page == m.root:
		p.setMenu("")
	default:
		up := parents[m.page]
		p.setMenu(up)
		p.mu.Lock()
		p.menu.root = m.root
		// the row that opened the page stays selected
		for i, it := range pages[up] {
			if it.open == m.page {
				p.menu.sel = i
			}
		}
		p.mu.Unlock()
	}
}

// moveSel moves the menu's selection by n rows, within the page.
func (p *Panel) moveSel(n int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	items := pages[p.menu.page]
	if len(items) == 0 {
		return
	}
	p.menu.sel = max(0, min(len(items)-1, p.menu.sel+n))
}

// selected returns the selected item, if the page has items.
func (st state) selected() (item, bool) {
	items := pages[st.menu.page]
	if st.menu.sel < 0 || st.menu.sel >= len(items) || items[st.menu.sel].lines != nil {
		return item{}, false
	}
	return items[st.menu.sel], true
}

// activate does what a push or a touch on an item does.
func (p *Panel) activate(it item, st state) {
	switch {
	case it.off != nil && it.off(st):
	case it.open != "":
		p.setMenu(it.open)
	case it.opens != nil:
		if pg := it.opens(st); pg != "" {
			p.setMenu(pg)
		}
	case it.entry != nil:
		p.openKeypad(it.entry, st)
	case it.act != nil:
		it.act(p, st)
	}
}

// Key implements bus.Input.
func (p *Panel) Key(name string, hold bool) {
	st := p.snapshot()
	if st.shown() == pageADI && st.unusual() {
		return // button interactions are unavailable (PG 2-20)
	}
	if st.menu.kp.on {
		switch {
		case name == "PUSH" && hold:
			p.setMenu("")
		case name == "PUSH":
			p.kpEnter()
		case name == "BACK":
			p.closeKeypad()
		}
		return
	}
	switch {
	case name == "PUSH" && hold:
		if st.menu.page != "" {
			p.setMenu("")
		} else {
			p.setMenu("main")
		}
	case name == "PUSH" && st.menu.page != "":
		if it, ok := st.selected(); ok {
			p.activate(it, st)
		} else {
			p.back() // a page of text
		}
	case name == "PUSH":
		p.push(st)
	case name == "BACK" && st.menu.page != "":
		p.back()
	}
}

// Knob implements bus.Input.
func (p *Panel) Knob(name string, n int) {
	if n == 0 {
		return
	}
	st := p.snapshot()
	if st.shown() == pageADI && st.unusual() {
		return
	}
	switch {
	case st.menu.kp.on:
		p.kpKnob(name, n)
		return
	case st.menu.page == "" && name == "LARGE":
		p.stepPage(st, n)
		return
	case st.menu.page == "" && name == "SMALL":
		p.turn(st, n)
		return
	}
	if name == "SMALL" {
		if it, ok := st.selected(); ok && it.adj != nil && (it.off == nil || !it.off(st)) {
			it.adj(p, st, n)
			return
		}
	}
	p.moveSel(n)
}

// Menu geometry, inside the round screen. The full-screen menu has the
// page's title at the top, large rows down the middle that scroll up and
// down, Back on the left and the scroll arrows on the right, all sized
// for a finger (GI 275 PG p. 9, 10, figure of the System menu). The
// half-screen menu of a primary ADI or HSI has tiles that scroll side to
// side in the lower half (PG p. 10).
var (
	menuRow0 = 50 // the first row's top
	menuRowH = 90
	menuX0   = 112
	menuX1   = 372
	backKey  = image.Rect(14, 176, 104, 300)
	menuUp   = image.Rect(380, 152, 460, 236)
	menuDown = image.Rect(380, 244, 460, 328)
	arrowW   = 40 // the adjust arrows at the ends of a row with a value to turn

	halfTop    = 236 // the half-screen menu's top
	halfTile0  = 74  // the first tile's left
	halfTileW  = 108
	halfTileY  = image.Rect(0, 276, 0, 340) // the tiles' top and bottom
	halfLeft   = image.Rect(30, 286, 70, 330)
	halfRight  = image.Rect(410, 286, 450, 330)
	halfBack   = image.Rect(cx-60, 352, cx+60, 392)
	halfArrowW = 26 // the adjust arrows inside a tile
)

// halfCols is how many tiles the half-screen menu shows.
const halfCols = 3

// halfMenu reports whether the unit has the half-screen menu: a primary
// ADI or HSI (PG p. 39).
func (st state) halfMenu() bool {
	return st.in.unit == unitPrimaryADI || st.in.unit == unitPrimaryHSI
}

func rowRect(i int) image.Rectangle {
	y := menuRow0 + i*menuRowH
	return image.Rect(menuX0, y, menuX1, y+menuRowH-4)
}

func tileRect(i int) image.Rectangle {
	x := halfTile0 + i*halfTileW
	return image.Rect(x, halfTileY.Min.Y, x+halfTileW-6, halfTileY.Max.Y)
}

// menuRows is how many rows the full-screen menu shows at once.
const menuRows = 4

// shownRows is how many items the menu shows at once.
func (st state) shownRows() int {
	if st.halfMenu() {
		return halfCols
	}
	return menuRows
}

// firstRow is the first item shown: a long page scrolls with its
// selection.
func (st state) firstRow() int {
	n, rows := len(pages[st.menu.page]), st.shownRows()
	return max(0, min(st.menu.sel-rows+1, n-rows))
}

// itemRect is where the item shown in place i is.
func (st state) itemRect(i int) image.Rectangle {
	if st.halfMenu() {
		return tileRect(i)
	}
	return rowRect(i)
}

// backRect is the menu's Back button.
func (st state) backRect() image.Rectangle {
	if st.halfMenu() {
		return halfBack
	}
	return backKey
}

// Touch implements bus.Input.
func (p *Panel) Touch(x, y int) {
	st := p.snapshot()
	if st.shown() == pageADI && st.unusual() {
		return // touches are unavailable at extreme attitudes (PG p. 65)
	}
	pt := image.Pt(x, y)
	if st.menu.page == "" {
		p.touchPage(st, pt)
		return
	}
	if st.menu.kp.on {
		p.kpTouch(pt)
		return
	}
	switch {
	case st.halfMenu() && y < halfTop:
		p.setMenu("") // a touch off the half-screen menu closes it (PG p. 9)
		return
	case pt.In(st.backRect()):
		p.back()
		return
	case st.halfMenu() && pt.In(halfLeft):
		p.moveSel(-1)
		return
	case st.halfMenu() && pt.In(halfRight):
		p.moveSel(1)
		return
	case !st.halfMenu() && pt.In(menuUp):
		p.moveSel(-1)
		return
	case !st.halfMenu() && pt.In(menuDown):
		p.moveSel(1)
		return
	}
	first, rows := st.firstRow(), st.shownRows()
	for i, it := range pages[st.menu.page] {
		r := st.itemRect(i - first)
		if it.lines != nil || i < first || i >= first+rows || !pt.In(r) {
			continue
		}
		p.mu.Lock()
		p.menu.sel = i
		p.mu.Unlock()
		if it.adj != nil {
			aw := arrowW
			if st.halfMenu() {
				aw = halfArrowW
			}
			lo, hi := r.Min.X, r.Max.X-aw
			switch {
			case it.off != nil && it.off(st):
				return
			case x >= lo && x < lo+aw:
				it.adj(p, st, -1)
				return
			case x >= hi:
				it.adj(p, st, 1)
				return
			}
			// off the arrows: what a touch on the row does, if anything
		}
		p.activate(it, st)
		return
	}
}

// touchPage is a touch with the menu closed: an alert, a page's button,
// or what the page does with a touch.
func (p *Panel) touchPage(st state, pt image.Point) {
	if _, _, page, ok := st.alert(); ok && pt.In(alertBanner) {
		p.goPage(page)
		return
	}
	if p.touchButtons(st, pt) {
		return
	}
	switch st.shown() {
	case pageADI:
		// a field takes the Small knob and opens its keypad (PG 1.3, Data
		// Entry): after Enter or Back the knob still sets it
		if f := adiField(st, pt); f != "" {
			p.pick(f)
			p.openFieldKeypad(p.snapshot(), f)
		}
	case pageData:
		for i := range st.dataFields {
			if pt.In(dataRect(i)) {
				p.mu.Lock()
				p.menu = menuState{page: dataPage(i), sel: max(0, indexOf(dataChoices, st.dataFields[i])), root: dataPage(i)}
				p.mu.Unlock()
			}
		}
	case pageEIS, pageFuel:
		p.touchEngine(st, pt)
	}
}

// swipeFoot is how near the foot of the screen a swipe up starts to open
// the menu.
const swipeFoot = 80

// Drag implements bus.Input: a swipe up from the foot of the screen
// opens the menu; on the Map page a drag pans; in the menu an up or down
// swipe moves the selection.
func (p *Panel) Drag(x, y, dx, dy int) {
	st := p.snapshot()
	if st.menu.page == "" {
		switch {
		case st.shown() == pageADI && st.unusual():
		case y >= H-swipeFoot && dy <= -40 && math.Abs(float64(dy)) > math.Abs(float64(dx)):
			p.setMenu("main")
		case st.shown() == pageMap && st.gpsOK:
			p.pan(st, dx, dy)
		}
		return
	}
	if st.menu.kp.on {
		return
	}
	if st.halfMenu() {
		// the half-screen menu scrolls side to side (PG p. 10)
		if math.Abs(float64(dx)) >= 30 && math.Abs(float64(dx)) > math.Abs(float64(dy)) {
			if dx > 0 {
				p.moveSel(-1)
			} else {
				p.moveSel(1)
			}
		}
		return
	}
	if math.Abs(float64(dy)) < 30 || math.Abs(float64(dy)) < math.Abs(float64(dx)) {
		return
	}
	if dy > 0 {
		p.moveSel(-1)
	} else {
		p.moveSel(1)
	}
}

// turnBaro steps the altimeter setting, 1 hPa a detent: the bus carries
// it in whole hectopascals. Turning leaves STD BARO.
func (p *Panel) turnBaro(st state, n int) {
	if !st.airOK || st.gsl() {
		return // the setting is disabled on GSL altitude (PG 2-19)
	}
	v := math.Max(946, math.Min(1084, math.Round(st.baroMB)+float64(n)))
	p.edit(func(s *settings) { s.std = false })
	p.setBaro(st, v)
}

// pushBaro is a push of the Small knob: STD BARO, and back to the setting
// before it, or 29.92 with that installation (PG 2-13).
func (p *Panel) pushBaro(st state) {
	if !st.airOK || st.gsl() {
		return
	}
	p.mu.Lock()
	var v float64
	if st.std && isStd(st.baroMB) {
		v = 1013.25
		if p.in.stdPrev {
			v = p.set.prevBaro
		}
		p.set.std = false
	} else {
		p.set.prevBaro, p.set.std, v = st.baroMB, true, 1013.25
	}
	p.mu.Unlock()
	p.setBaro(st, v)
}

// turnCourse steps NAV 1's selected course (NAV > CRS, PG 2-16).
func (p *Panel) turnCourse(st state, n int) {
	if !st.navOK {
		return
	}
	v := geo.Norm360(math.Round(st.nav.Crs) + float64(n))
	p.setPending("CRS", v)
	p.ctl().Set("NAV_OBS", 1, float32(v))
}

// drawMenu draws the open menu page over the display: its title, its rows
// with their values, and the Back button.
func drawMenu(c *gfx.Canvas, st state) {
	if st.halfMenu() {
		drawHalfMenu(c, st)
		return
	}
	c.Shade(c.Bounds(), color.RGBA{0, 0, 0, 0xe8})
	c.TextC(cx, 16, titles[st.menu.page], titleBlue, efis.Mid)
	items := pages[st.menu.page]
	first := st.firstRow()
	for i, it := range items {
		if it.lines != nil {
			for j, s := range it.lines(st) {
				c.TextC(cx, menuRow0+30+j*36, s, white, efis.Mid)
			}
			continue
		}
		if i < first || i >= first+menuRows {
			continue
		}
		r := rowRect(i - first)
		off := it.off != nil && it.off(st)
		drawKeyFace(c, r, i == st.menu.sel)
		fg, vc := color.Color(white), color.Color(cyan)
		if off {
			fg, vc = grey, grey
		}
		v := ""
		if it.value != nil {
			v = it.value(st)
		}
		mx := r.Min.X + r.Dx()/2
		if v == "" {
			c.TextC(mx, r.Min.Y+(r.Dy()-gfx.LineH(efis.Mid))/2, it.labelNow(st), fg, efis.Mid)
		} else {
			// the name above, the value below it (PG p. 10)
			c.TextC(mx, r.Min.Y+10, it.labelNow(st), fg, efis.Mid)
			c.TextC(mx, r.Max.Y-gfx.LineH(efis.Mid)-10, v, vc, efis.Mid)
		}
		if it.adj != nil {
			// ◀ ▶ at the row's ends turn the value, as the Small knob does
			// (PG 1-6)
			my := float64(r.Max.Y - gfx.LineH(efis.Mid)/2 - 10)
			lx, rx := float64(r.Min.X+arrowW/2), float64(r.Max.X-arrowW/2)
			efis.Tri(c, lx-8, my, lx+7, my-10, lx+7, my+10, fg)
			efis.Tri(c, rx+8, my, rx-7, my-10, rx-7, my+10, fg)
		}
	}
	// the scroll bar, while the page is longer than the screen
	if n := len(items); n > menuRows && items[0].lines == nil {
		top, h := menuRow0, menuRows*menuRowH-4
		c.ThickLine(376, top, 376, top+h, 1, grey)
		c.ThickLine(376, top+first*h/n, 376, top+(first+menuRows)*h/n, 3, white)
	}
	drawBack(c, backKey, false)
	// the knob's functions, under Back
	c.TextC(backKey.Min.X+backKey.Dx()/2+6, backKey.Max.Y+8, "Scroll", white, efis.Small)
	c.TextC(backKey.Min.X+backKey.Dx()/2+6, backKey.Max.Y+8+gfx.LineH(efis.Small), "PSH SEL", white, efis.Small)
	drawScrollKey(c, menuUp, -1)
	drawScrollKey(c, menuDown, 1)
}

// titleBlue is the colour of a menu page's title.
var titleBlue = color.RGBA{0x9c, 0xc8, 0xf0, 0xff}

// drawKeyFace draws a button's face: dark, with a light rim, cyan while
// selected.
func drawKeyFace(c *gfx.Canvas, r image.Rectangle, sel bool) {
	c.FillRoundGrad(r, 8, color.RGBA{0x2c, 0x36, 0x40, 0xff}, color.RGBA{0x0b, 0x0e, 0x11, 0xff})
	if sel {
		c.RoundRect(r, 8, 3, cyan)
	} else {
		c.RoundRect(r, 8, 1, color.RGBA{0x8a, 0x96, 0xa2, 0xff})
	}
}

// drawKey draws a menu button with a name.
func drawKey(c *gfx.Canvas, r image.Rectangle, s string) {
	drawKeyFace(c, r, false)
	c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+(r.Dy()-gfx.LineH(efis.Mid))/2, s, white, efis.Mid)
}

// drawBack draws the Back button: a cyan arrow turning back to the left
// above "Back". small is the half-screen menu's, with the name only.
func drawBack(c *gfx.Canvas, r image.Rectangle, small bool) {
	if small {
		drawKey(c, r, "Back")
		return
	}
	drawKeyFace(c, r, false)
	mx, ay := float64(r.Min.X+r.Dx()/2), float64(r.Min.Y+r.Dy()/3)
	arc := color.RGBA{0x3a, 0xa8, 0xe0, 0xff}
	// a hook from the right, over the top and back to the left
	c.ThickLine(int(mx+18), int(ay+8), int(mx+18), int(ay-4), 4, arc)
	c.ThickLine(int(mx+18), int(ay-4), int(mx+8), int(ay-10), 4, arc)
	c.ThickLine(int(mx+8), int(ay-10), int(mx-10), int(ay-10), 4, arc)
	efis.Tri(c, mx-22, ay-10, mx-8, ay-20, mx-8, ay, arc)
	c.TextC(int(mx), r.Max.Y-gfx.LineH(efis.Mid)-14, "Back", white, efis.Mid)
}

// drawScrollKey draws a scroll button: a cyan triangle up (dir -1) or
// down.
func drawScrollKey(c *gfx.Canvas, r image.Rectangle, dir int) {
	drawKeyFace(c, r, false)
	mx, my := float64(r.Min.X+r.Dx()/2), float64(r.Min.Y+r.Dy()/2)
	d := float64(dir) * 18
	efis.Tri(c, mx, my+d, mx-22, my-d, mx+22, my-d, color.RGBA{0x3a, 0xa8, 0xe0, 0xff})
}

// drawHalfMenu draws the half-screen menu of a primary ADI or HSI over
// the lower half of the display: the page's title, its items as tiles
// that scroll side to side, the scroll arrows and Back (PG p. 9, 10).
// The instruments stay in view above it.
func drawHalfMenu(c *gfx.Canvas, st state) {
	c.Shade(image.Rect(0, halfTop, W, H), color.RGBA{0, 0, 0, 0xf0})
	c.ThickLine(0, halfTop, W, halfTop, 1, grey)
	c.TextC(cx, halfTop+8, titles[st.menu.page], white, efis.Body)
	items := pages[st.menu.page]
	first := st.firstRow()
	for i, it := range items {
		if it.lines != nil {
			for j, s := range it.lines(st) {
				c.TextC(cx, halfTileY.Min.Y+j*24, s, white, efis.Body)
			}
			continue
		}
		if i < first || i >= first+halfCols {
			continue
		}
		r := tileRect(i - first)
		off := it.off != nil && it.off(st)
		c.FillRoundGrad(r, 6, color.RGBA{0x34, 0x44, 0x56, 0xff}, color.RGBA{0x0d, 0x11, 0x15, 0xff})
		if i == st.menu.sel {
			c.RoundRect(r, 6, 2, cyan)
		} else {
			c.RoundRect(r, 6, 1, color.RGBA{0x62, 0x6f, 0x7b, 0xff})
		}
		fg, vc := color.Color(white), color.Color(cyan)
		if off {
			fg, vc = grey, grey
		}
		mx := r.Min.X + r.Dx()/2
		c.TextC(mx, r.Min.Y+6, it.labelNow(st), fg, small)
		v := ""
		if it.value != nil {
			v = it.value(st)
		}
		c.TextC(mx, r.Max.Y-gfx.LineH(efis.Body)-6, v, vc, efis.Body)
		if it.adj != nil {
			my := float64(r.Max.Y - 16)
			lx, rx := float64(r.Min.X+10), float64(r.Max.X-10)
			efis.Tri(c, lx-5, my, lx+4, my-6, lx+4, my+6, fg)
			efis.Tri(c, rx+5, my, rx-4, my-6, rx-4, my+6, fg)
		}
	}
	// the scroll arrows, while there is more to either side
	my := float64(halfLeft.Min.Y + halfLeft.Dy()/2)
	if first > 0 {
		x := float64(halfLeft.Min.X + halfLeft.Dx()/2)
		efis.Tri(c, x-9, my, x+7, my-12, x+7, my+12, white)
	}
	if first+halfCols < len(items) {
		x := float64(halfRight.Min.X + halfRight.Dx()/2)
		efis.Tri(c, x+9, my, x-7, my-12, x-7, my+12, white)
	}
	drawBack(c, halfBack, true)
}
