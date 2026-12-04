package gdu1210

import (
	"image"
	"image/color"
	"strings"
	"time"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/garmin/efis"
)

// The menu system shared by the PFD menu (Menu key) and the MFD page menus
// (the Menu key at the foot of a page). Layouts follow the TXi trainer
// (v3.85): a dark panel with its title at the top, keys in a grid, and the
// Back key (Close on the PFD's first menu) at the lower left, where the Menu
// key was. A key can show an on/off bar (green when on), a value in cyan
// under its label, or neither, and is grey when not available. Some keys
// open a pick list (a framed box of choices with the current one
// highlighted), a keypad, or a smaller menu drawn over this one.
//
// Geometry is written in trainer screen pixels (its display is 912 x 569
// on the trainer window) and scaled to the GDU's 1280 x 800 by tr.

// tr scales a rectangle in trainer screen pixels to panel pixels.
func tr(x0, y0, x1, y1 int) image.Rectangle {
	const num, den = 1280, 912
	return image.Rect(x0*num/den, y0*num/den, x1*num/den, y1*num/den)
}

// trv scales one trainer screen coordinate to panel pixels.
func trv(v int) int { return v * 1280 / 912 }

// mkey is a key in a menu.
type mkey struct {
	label string          // "\n" splits it over two lines
	r     image.Rectangle // panel pixels
	// on is the key's on/off bar. Touching the key flips it unless tap is
	// set.
	on  func(s *settings) *bool
	lit func(st state) bool   // a bar that shows a choice (tap sets it)
	val func(st state) string // the value under the label, in cyan
	ok  func(st state) bool   // nil: always available
	sel func(st state) bool   // drawn selected (one of a group of choices)
	tap func(p *Panel, st state)
}

func (k mkey) avail(st state) bool { return k.ok == nil || k.ok(st) }

// mframe is a thin outline around a group of keys, with an optional title
// on its top edge.
type mframe struct {
	title string
	r     image.Rectangle
}

// menuDef is a menu: a panel with a title, and keys on one or more pages.
type menuDef struct {
	title  string
	panel  image.Rectangle
	parent string // the menu Back returns to; "" closes
	// overlay menus are drawn over their parent (dimmed) as a framed box
	overlay bool
	frames  []mframe
	pages   [][]mkey
	extra   func(c *gfx.Canvas, st state) // readouts drawn over the keys
	// custom menus (Map Setup) draw and handle their own body
	draw  func(c *gfx.Canvas, st state)
	touch func(p *Panel, pt image.Point, st state) bool
}

// listDef is a pick list: a titled box of choices, the current one
// highlighted. Picking one closes the list.
type listDef struct {
	title   string
	titleOf func(st state) string // a title that depends on the state
	box     image.Rectangle
	opts    func(st state) []string
	cur     func(st state) int
	pick    func(p *Panel, st state, i int)
	ok      func(st state, i int) bool // nil: every choice is available
}

// menuNav is where a pane's menus are: the open menu, its page, and an
// open pick list with its first row.
type menuNav struct {
	menu   string
	page   int
	list   string
	scroll int
	ppage  int // the parent's page, for Back
}

// Pick list layout, in panel pixels: the title strip, the rows and their
// pitch (trainer: 50 px keys every 55 px).
var (
	listTitleH = trv(27)
	listRowH   = trv(50)
	listPitch  = trv(55)
	listInset  = trv(6)
)

// listRows is how many rows fit in a list box.
func listRows(box image.Rectangle) int {
	return max(1, (box.Dy()-listTitleH-listRowH+4)/listPitch+1)
}

// listRow returns row i's key in a list box (i counts from the first
// shown).
func listRow(box image.Rectangle, i int) image.Rectangle {
	y := box.Min.Y + listTitleH + i*listPitch
	return image.Rect(box.Min.X+listInset, y, box.Max.X-listInset, y+listRowH)
}

// Colours of the menus (trainer).
var (
	menuBgTop = color.RGBA{0x1c, 0x1e, 0x22, 0xff} // opaque, as on the trainer
	menuBgBot = color.RGBA{0x02, 0x02, 0x03, 0xff}
	menuRim   = color.RGBA{0x4a, 0x4e, 0x56, 0xff}
	frameCol  = color.RGBA{0x8a, 0x90, 0x98, 0xff}
	barOff    = color.RGBA{0x50, 0x52, 0x58, 0xff}
	selTop    = color.RGBA{0x2c, 0x8c, 0x9a, 0xff} // a selected choice: teal
	selBot    = color.RGBA{0x0c, 0x4c, 0x58, 0xff}
	dimCol    = color.RGBA{0x00, 0x00, 0x00, 0x90}
)

// drawPanel draws a menu's background and title.
func drawPanel(c *gfx.Canvas, r image.Rectangle, title string) {
	c.FillRoundGrad(r, 8, menuBgTop, menuBgBot)
	c.RoundRect(r, 8, 1, menuRim)
	if title != "" {
		c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+4, title, efis.White, efis.Body)
	}
}

// drawFrame draws a group outline with its title on the top edge.
func drawFrame(c *gfx.Canvas, f mframe) {
	c.RoundRect(f.r, 6, 1, frameCol)
	if f.title == "" {
		return
	}
	w := gfx.TextW(f.title, efis.Small) + 8
	x := f.r.Min.X + 12
	c.Fill(image.Rect(x, f.r.Min.Y-1, x+w, f.r.Min.Y+2), efis.Black)
	c.Text(x+4, f.r.Min.Y-gfx.LineH(efis.Small)/2, f.title, efis.White, efis.Small)
}

// drawMKey draws a menu key: label, then its bar or value.
func drawMKey(c *gfx.Canvas, k mkey, st state) {
	ok := k.avail(st)
	selected := k.sel != nil && k.sel(st)
	if selected {
		c.FillRound(k.r, fieldRad, color.RGBA{0x7a, 0xc8, 0xd4, 0xff})
		c.FillRoundGrad(k.r.Inset(1), fieldRad-1, selTop, selBot)
	} else {
		keyBox(c, k.r)
	}
	col := color.Color(efis.White)
	if !ok {
		col = efis.Grey
	}
	lines := strings.Split(k.label, "\n")
	val := ""
	if k.val != nil {
		val = k.val(st)
	}
	hasBar := k.on != nil || k.lit != nil
	cx := k.r.Min.X + k.r.Dx()/2
	lh := gfx.LineH(efis.Body)
	switch {
	case val != "" && k.label == "":
		// a value alone (the Airspeeds speed keys), in the middle
		vc := color.Color(efis.Cyan)
		if !ok {
			vc = efis.Grey
		}
		drawValue(c, cx, k.r.Min.Y+(k.r.Dy()-gfx.LineH(efis.Mid))/2, val, vc, efis.Mid)
	case val != "":
		size := efis.Body
		if len(lines) > 1 || gfx.TextW(lines[0], efis.Body) > k.r.Dx()-6 {
			size = efis.Small
			lh = gfx.LineH(efis.Small)
		}
		y := k.r.Min.Y + 4
		for i, l := range lines {
			c.TextC(cx, y+i*lh, l, col, size)
		}
		vc := color.Color(efis.Cyan)
		if !ok {
			vc = efis.Grey
		}
		// numbers in the large size, words in the label's (trainer)
		vs := efis.Body
		if numeric(val) && gfx.TextW(val, efis.Mid) < k.r.Dx()-8 && len(lines) == 1 {
			vs = efis.Mid
		}
		drawValue(c, cx, k.r.Max.Y-gfx.LineH(vs)-5, val, vc, vs)
	case hasBar:
		y := k.r.Min.Y + (k.r.Dy()-10-len(lines)*lh)/2
		for i, l := range lines {
			c.TextC(cx, y+i*lh, l, col, efis.Body)
		}
	default:
		y := k.r.Min.Y + (k.r.Dy()-len(lines)*lh)/2
		for i, l := range lines {
			c.TextC(cx, y+i*lh, l, col, efis.Body)
		}
	}
	if hasBar {
		s := st.settings
		lit := false
		if k.on != nil {
			lit = *k.on(&s)
		} else {
			lit = k.lit(st)
		}
		bc := color.Color(barOff)
		if ok && lit {
			bc = efis.Green
		}
		w := min(k.r.Dx()*6/10, 90)
		c.FillRound(image.Rect(cx-w/2, k.r.Max.Y-11, cx+w/2, k.r.Max.Y-6), 2, bc)
	}
}

// drawValue draws a value, with a trailing unit (KT, FT, SEC, NM, IN...)
// in the small size, as the trainer does.
func drawValue(c *gfx.Canvas, cx, y int, v string, col color.Color, size int) {
	num, unit := v, ""
	if i := strings.LastIndexByte(v, ' '); i > 0 && isUnit(v[i+1:]) {
		num, unit = v[:i], v[i+1:]
	}
	if unit == "" {
		c.TextC(cx, y, num, col, size)
		return
	}
	us := efis.Small
	w := gfx.TextW(num, size) + 2 + gfx.TextW(unit, us)
	x := cx - w/2
	c.Text(x, y, num, col, size)
	c.Text(x+gfx.TextW(num, size)+2, y+gfx.LineH(size)-gfx.LineH(us)-1, unit, col, us)
}

// numeric reports whether a value starts with a number.
func numeric(s string) bool {
	return s != "" && (s[0] >= '0' && s[0] <= '9' || s[0] == '+' || s[0] == '-')
}

func isUnit(s string) bool {
	switch s {
	case "KT", "FT", "SEC", "NM", "IN", "MIN", "LB", "GAL", "°F", "V", "°F/MIN", "NM/GAL":
		return true
	}
	return false
}

// drawMenuDef draws menu id, and under an overlay menu its parent, dimmed.
func drawMenuDef(c *gfx.Canvas, defs map[string]*menuDef, id string, page int, st state) {
	d := defs[id]
	if d == nil {
		return
	}
	if d.overlay {
		if pd := defs[d.parent]; pd != nil {
			drawMenuDef(c, defs, d.parent, 0, st)
			c.FillRound(pd.panel, 8, dimCol)
		}
		c.FillRound(d.panel, 8, efis.Black)
		c.RoundRect(d.panel, 8, 2, frameCol)
		c.TextC(d.panel.Min.X+d.panel.Dx()/2, d.panel.Min.Y+6, d.title, efis.White, efis.Body)
	} else {
		drawPanel(c, d.panel, d.title)
		if len(d.pages) > 1 {
			// "(1 of 2)" after the title, and the page dots
			t := d.title + " (" + itoaInt(page+1) + " of " + itoaInt(len(d.pages)) + ")"
			c.Fill(image.Rect(d.panel.Min.X+90, d.panel.Min.Y+2, d.panel.Max.X-8, d.panel.Min.Y+4+gfx.LineH(efis.Body)), menuBgTop)
			c.TextC(d.panel.Min.X+d.panel.Dx()/2, d.panel.Min.Y+4, t, efis.White, efis.Body)
			dx := d.panel.Min.X + d.panel.Dx()/2 - (len(d.pages)-1)*7
			for i := range d.pages {
				col := color.Color(efis.White)
				if i == page {
					col = efis.Cyan
				}
				c.Disc(dx+i*14, d.panel.Max.Y-10, 3, col)
			}
		}
	}
	for _, f := range d.frames {
		drawFrame(c, f)
	}
	if d.draw != nil {
		d.draw(c, st)
	}
	if page < len(d.pages) {
		for _, k := range d.pages[page] {
			drawMKey(c, k, st)
		}
	}
	if d.extra != nil {
		d.extra(c, st)
	}
}

// drawList draws an open pick list.
func drawList(c *gfx.Canvas, l *listDef, scroll int, st state) {
	b := l.box
	c.FillRound(b, 8, color.RGBA{0x06, 0x07, 0x08, 0xff})
	c.RoundRect(b, 8, 2, frameCol)
	title := l.title
	if l.titleOf != nil {
		title = l.titleOf(st)
	}
	c.TextC(b.Min.X+b.Dx()/2, b.Min.Y+(listTitleH-gfx.LineH(efis.Body))/2, title, efis.White, efis.Body)
	opts, cur := l.opts(st), l.cur(st)
	for i := 0; i < listRows(b) && scroll+i < len(opts); i++ {
		n := scroll + i
		k := mkey{label: opts[n], r: listRow(b, i), sel: func(state) bool { return n == cur }}
		if l.ok != nil && !l.ok(st, n) {
			k.ok = never
		}
		drawMKey(c, k, st)
	}
}

func itoaInt(n int) string {
	if n < 10 && n >= 0 {
		return string(rune('0' + n))
	}
	s := ""
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		s = string(rune('0'+n%10)) + s
		n /= 10
	}
	if neg {
		s = "-" + s
	}
	return s
}

// navOf returns a pane's menu state.
func navOf(s *settings, mfd bool) *menuNav {
	if mfd {
		return &s.mm
	}
	return &s.pm
}

// openMenu opens menu id on a pane, closing any pick list.
func (p *Panel) openMenu(mfd bool, id string) {
	p.toggle(func(s *settings) {
		n := navOf(s, mfd)
		ppage := 0
		if n.menu != "" {
			ppage = n.page
		}
		*n = menuNav{menu: id, ppage: ppage}
		if mfd { // a table opens at its top (trainer)
			s.fcScroll, s.advScroll = 0, 0
		}
	})
}

// openList opens pick list id on a pane, with the current choice shown.
func (p *Panel) openList(mfd bool, id string, st state) {
	defs := pfdLists
	if mfd {
		defs = mfdLists
	}
	l := defs[id]
	if l == nil {
		return
	}
	scroll := 0
	if cur, rows := l.cur(st), listRows(l.box); cur >= rows {
		scroll = min(cur, max(0, len(l.opts(st))-rows))
	}
	p.toggle(func(s *settings) { n := navOf(s, mfd); n.list, n.scroll = id, scroll })
}

// menuBack closes a pane's pick list, or goes to the menu's parent.
func (p *Panel) menuBack(mfd bool) {
	defs := pfdMenus
	if mfd {
		defs = mfdMenus
	}
	p.toggle(func(s *settings) {
		n := navOf(s, mfd)
		if n.list != "" {
			n.list = ""
			return
		}
		parent := ""
		if d := defs[n.menu]; d != nil {
			parent = d.parent
		}
		// back to the parent's page that holds the key just used (trainer)
		*n = menuNav{menu: parent, page: n.ppage}
	})
}

// scrollList moves an open pick list n rows.
func (p *Panel) scrollList(mfd bool, n int, st state) {
	nav := st.pm
	defs := pfdLists
	if mfd {
		nav, defs = st.mm, mfdLists
	}
	l := defs[nav.list]
	if l == nil {
		return
	}
	last := max(0, len(l.opts(st))-listRows(l.box))
	p.toggle(func(s *settings) { m := navOf(s, mfd); m.scroll = max(0, min(last, m.scroll+n)) })
}

// touchList handles a touch while a pick list is open: a choice picks it;
// anywhere else closes the list. It reports true: the list takes every
// touch on its pane.
func (p *Panel) touchList(mfd bool, pt image.Point, st state) {
	nav := st.pm
	defs := pfdLists
	if mfd {
		nav, defs = st.mm, mfdLists
	}
	l := defs[nav.list]
	if l == nil {
		return
	}
	opts := l.opts(st)
	for i := 0; i < listRows(l.box) && nav.scroll+i < len(opts); i++ {
		if pt.In(listRow(l.box, i)) {
			l.pick(p, st, nav.scroll+i)
			break
		}
	}
	p.toggle(func(s *settings) { navOf(s, mfd).list = "" })
}

// touchMenuKeys handles a touch on an open menu's keys. It reports whether
// the touch was inside the menu.
func (p *Panel) touchMenuKeys(defs map[string]*menuDef, nav menuNav, pt image.Point, st state, mfd bool) bool {
	d := defs[nav.menu]
	if d == nil {
		return false
	}
	if d.touch != nil && d.touch(p, pt, st) {
		return true
	}
	if nav.page < len(d.pages) {
		for _, k := range d.pages[nav.page] {
			if !pt.In(k.r) || !k.avail(st) {
				continue
			}
			switch {
			case k.tap != nil:
				k.tap(p, st)
			case k.on != nil:
				on := k.on
				p.toggle(func(s *settings) { b := on(s); *b = !*b })
			}
			return true
		}
	}
	// the page dots: touch to turn the page (a swipe does it too)
	if len(d.pages) > 1 && pt.In(image.Rect(d.panel.Min.X+d.panel.Dx()/2-40, d.panel.Max.Y-24, d.panel.Min.X+d.panel.Dx()/2+40, d.panel.Max.Y)) {
		p.turnPage(mfd, 1)
		return true
	}
	in := pt.In(d.panel)
	if d.overlay {
		if pd := defs[d.parent]; pd != nil && pt.In(pd.panel) {
			in = true
		}
	}
	return in
}

// turnPage moves an open menu n pages, round the end.
func (p *Panel) turnPage(mfd bool, n int) {
	defs := pfdMenus
	if mfd {
		defs = mfdMenus
	}
	p.toggle(func(s *settings) {
		m := navOf(s, mfd)
		d := defs[m.menu]
		if d == nil || len(d.pages) < 2 {
			return
		}
		m.page = ((m.page+n)%len(d.pages) + len(d.pages)) % len(d.pages)
	})
}

// menuTimedOut reports whether the PFD menus have had no input for the
// pilot's Menu Timeout (PFD Setup).
func (p *Panel) menuTimedOut(now time.Time) bool {
	sec := p.set.menuTimeout
	if sec <= 0 {
		return false
	}
	return !p.lastInput.IsZero() && now.Sub(p.lastInput) >= time.Duration(sec)*time.Second
}
