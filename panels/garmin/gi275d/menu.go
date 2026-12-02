package gi275d

import (
	"image"
	"image/color"
	"math"
	"strconv"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/garmin/efis"
)

// The GI 275D has one dual concentric knob in the lower left corner: a
// Large (outer) and a Small (inner) knob; only the Small knob pushes (PG
// 1-2, 1-3). The screen is a touch screen: the menu's items and its Back
// button are touched. Inputs (bus.Input):
//
//	Knob SMALL       the altimeter setting, 1 hPa a detent (PG 2-13); in the
//	                 menu, the selected value, else the selection
//	Knob LARGE       in the menu, the selection
//	Key  PUSH        STD BARO on and off (PG 2-13); in the menu, the
//	                 selected item
//	Key  PUSH (hold) open or close the menu (PG 1-2)
//	Key  BACK        the menu's Back button
//	Touch            a menu item, its arrows, or Back; on a field of the
//	                 flight instruments, the page that sets it (touch.go);
//	                 elsewhere, opens the menu
//	Drag             up or down: the menu's selection
//
// At an extreme attitude the menu and touches are unavailable (PG 2-20).

// menuState is the open menu page ("" when closed) and its selection.
type menuState struct {
	page string
	sel  int
	// root is the page a touch on its field opened: Back there closes
	// the menu
	root string
	// entry is the digits typed on the BARO page
	entry string
}

// item is a menu row.
type item struct {
	label string
	value func(st state) string           // shown at the right; nil for none
	open  string                          // a page this item opens
	act   func(p *Panel, st state)        // a push or a touch
	adj   func(p *Panel, st state, n int) // the Small knob or the arrows
	off   func(st state) bool             // greyed out: not available
	lines func(st state) []string         // a page of text instead of items
}

// pages are the menu tree (PG 1-2 to 1-6, 2-10, 2-12, 2-15 to 2-17).
var pages map[string][]item

// titles are the pages' titles.
var titles = map[string]string{"main": "Menu", "nav": "NAV", "backlight": "Backlight", "system": "System",
	"units": "Units", "info": "Info", "battery": "Battery", "messages": "Messages", "misc": "Misc. Field", "baro": "BARO"}

// parents are where Back goes from a page.
var parents = map[string]string{"main": "", "nav": "main", "backlight": "main", "system": "main",
	"messages": "main", "units": "system", "info": "system", "battery": "system", "misc": "main", "baro": ""}

func onOff(b bool) string {
	if b {
		return "On"
	}
	return "Off"
}

func init() {
	pages = map[string][]item{
		"main": {
			{label: "Misc. Field", value: func(st state) string {
				if st.misc == "" {
					return "Off"
				}
				return st.misc
			}, open: "misc"},
			{label: "NAV", open: "nav"},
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
			}, adj: func(p *Panel, st state, n int) { p.turnCourse(st, n) }, off: func(st state) bool { return !st.navOK }},
			// fshub reads one NAV receiver: VOR1/LOC1 only
			{label: "CDI Source", value: func(st state) string {
				if st.nav.LOC {
					return "LOC1"
				}
				return "VOR1"
			}, off: func(state) bool { return true }},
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
			}},
		},
		"system": {
			{label: "Units", open: "units"},
			{label: "Symbol", value: func(st state) string {
				if st.standard {
					return "Standard"
				}
				return "Chevron"
			}, act: func(p *Panel, _ state) { p.edit(func(s *settings) { s.standard = !s.standard }) }},
			// the overlay is in the unit the altimeter is not (PG 1-5)
			{label: "Overlay", value: func(st state) string {
				switch {
				case !st.overlay:
					return "Off"
				case st.metres:
					return "Feet"
				}
				return "Meters"
			}, act: func(p *Panel, _ state) { p.edit(func(s *settings) { s.overlay = !s.overlay }) }},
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
			return []string{"GI 275D", "fshub simulation", "Not for flight"}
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
}

// edit changes the pilot's settings.
func (p *Panel) edit(fn func(*settings)) {
	p.mu.Lock()
	fn(&p.set)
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
	case it.act != nil:
		it.act(p, st)
	}
}

// Key implements bus.Input.
func (p *Panel) Key(name string, hold bool) {
	st := p.snapshot()
	if st.unusual() {
		return // button interactions are unavailable (PG 2-20)
	}
	switch {
	case name == "PUSH" && hold:
		if st.menu.page != "" {
			p.setMenu("")
		} else {
			p.setMenu("main")
		}
	case name == "PUSH" && st.menu.page == "baro":
		p.enterBaro(st)
	case name == "PUSH" && st.menu.page != "":
		if it, ok := st.selected(); ok {
			p.activate(it, st)
		} else {
			p.back() // a page of text
		}
	case name == "PUSH":
		p.pushBaro(st)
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
	if st.unusual() {
		return
	}
	if st.menu.page == "" || st.menu.page == "baro" {
		if name == "SMALL" {
			p.turnBaro(st, n)
			p.mu.Lock()
			p.menu.entry = "" // the knob's setting replaces what was typed
			p.mu.Unlock()
		}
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

// Menu geometry, inside the round screen.
var (
	menuRow0  = 82 // the first row's top
	menuRowH  = 46
	menuX0    = 70
	menuX1    = 410
	backKey   = image.Rect(cx-70, 398, cx+70, 440)
	arrowLeft = 300 // the adjust arrows of a row with a value to turn
	arrowW    = 34
)

func rowRect(i int) image.Rectangle {
	y := menuRow0 + i*menuRowH
	return image.Rect(menuX0, y, menuX1, y+menuRowH-6)
}

// Touch implements bus.Input.
func (p *Panel) Touch(x, y int) {
	st := p.snapshot()
	if st.unusual() {
		return // touches are unavailable at extreme attitudes (PG 2-20)
	}
	pt := image.Pt(x, y)
	if st.menu.page == "" {
		// the menu opens from the knob (PG 1-2); fshub also opens it, or
		// the page of the field touched, on a touch of the screen
		page, field := fieldPage(st, pt)
		switch {
		case !field:
			p.setMenu("main")
		case page != "":
			p.openField(page, st)
		}
		return
	}
	if st.menu.page == "baro" {
		p.touchBaro(st, pt)
		return
	}
	if pt.In(backKey) {
		p.back()
		return
	}
	for i, it := range pages[st.menu.page] {
		if it.lines != nil || !pt.In(rowRect(i)) {
			continue
		}
		p.mu.Lock()
		p.menu.sel = i
		p.mu.Unlock()
		if it.adj != nil {
			switch {
			case it.off != nil && it.off(st):
			case x >= arrowLeft && x < arrowLeft+arrowW:
				it.adj(p, st, -1)
			case x >= menuX1-arrowW:
				it.adj(p, st, 1)
			}
			return
		}
		p.activate(it, st)
		return
	}
}

// Drag implements bus.Input: an up or down swipe moves the menu's
// selection.
func (p *Panel) Drag(x, y, dx, dy int) {
	if math.Abs(float64(dy)) < 30 || math.Abs(float64(dy)) < math.Abs(float64(dx)) {
		return
	}
	if dy > 0 {
		p.moveSel(-1)
	} else {
		p.moveSel(1)
	}
}

// turnBaro steps the altimeter setting, 1 hPa a detent: the simulators
// report it in whole hectopascals. Turning leaves STD BARO.
func (p *Panel) turnBaro(st state, n int) {
	if !st.airOK || st.gsl() {
		return // the setting is disabled on GSL altitude (PG 2-19)
	}
	v := math.Max(946, math.Min(1084, math.Round(st.baroMB)+float64(n)))
	p.edit(func(s *settings) { s.std = false })
	p.setPending("BARO", v)
	p.simSet("BARO_SETTING_MB", 0, v)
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
	p.setPending("BARO", v)
	p.simSet("BARO_SETTING_MB", 0, v)
}

// turnCourse steps NAV 1's selected course (NAV > CRS, PG 2-16).
func (p *Panel) turnCourse(st state, n int) {
	if !st.navOK {
		return
	}
	v := efis.NormDeg(math.Round(st.nav.Crs) + float64(n))
	p.setPending("CRS", v)
	p.simSet("NAV_OBS", 1, v)
}

// drawMenu draws the open menu page over the display: its title, its rows
// with their values, and the Back button.
func drawMenu(c *gfx.Canvas, st state) {
	if st.menu.page == "baro" {
		drawBaroPage(c, st)
		return
	}
	c.Shade(c.Bounds(), color.RGBA{0, 0, 0, 0xe0})
	c.TextC(cx, 40, titles[st.menu.page], white, efis.Mid)
	items := pages[st.menu.page]
	for i, it := range items {
		if it.lines != nil {
			for j, s := range it.lines(st) {
				c.TextC(cx, menuRow0+20+j*34, s, white, efis.Body)
			}
			continue
		}
		r := rowRect(i)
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
		ty := r.Min.Y + (r.Dy()-gfx.LineH(efis.Body))/2
		c.Text(r.Min.X+12, ty, it.label, fg, efis.Body)
		v := ""
		if it.value != nil {
			v = it.value(st)
		}
		switch {
		case it.adj != nil:
			// ◀ value ▶: the arrows turn it, as the Small knob does (PG 1-6)
			my := float64(r.Min.Y + r.Dy()/2)
			lx, rx := float64(arrowLeft+arrowW/2), float64(menuX1-arrowW/2)
			efis.Tri(c, lx-7, my, lx+6, my-8, lx+6, my+8, fg)
			efis.Tri(c, rx+7, my, rx-6, my-8, rx-6, my+8, fg)
			c.TextC((arrowLeft+arrowW+menuX1-arrowW)/2, ty, v, vc, efis.Body)
		case it.open != "":
			c.TextR(r.Max.X-28, ty, v, vc, efis.Body)
			my := float64(r.Min.Y + r.Dy()/2)
			x := float64(r.Max.X - 14)
			efis.Tri(c, x+5, my, x-4, my-7, x-4, my+7, fg)
		default:
			c.TextR(r.Max.X-12, ty, v, vc, efis.Body)
		}
	}
	c.FillRoundGrad(backKey, 6, color.RGBA{0x34, 0x44, 0x56, 0xff}, color.RGBA{0x0d, 0x11, 0x15, 0xff})
	c.RoundRect(backKey, 6, 1, color.RGBA{0x62, 0x6f, 0x7b, 0xff})
	c.TextC(cx, backKey.Min.Y+(backKey.Dy()-gfx.LineH(efis.Body))/2, "Back", white, efis.Body)
}
