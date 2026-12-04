package unit

import (
	"fmt"
	"github.com/irai/fshub/gns/geo"
	"image"
	"strings"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
)

// selector is implemented by pages whose cursor can rest on a waypoint; the
// Direct-To key then offers that waypoint.
type selector interface {
	selected(u *Unit) *navdb.Waypoint
}

// wptHeader is the identifier field at the top of the WPT pages.
type wptHeader struct {
	kind navdb.Kind
	ed   identEdit
	sel  int // 0 = ident field, 1.. = page specific rows
}

func (h *wptHeader) wp(u *Unit) *navdb.Waypoint {
	if w := u.wptSel[h.kind]; w != nil {
		return w
	}
	if t := u.sol.ToWaypoint; t != nil && t.Kind == h.kind {
		return t
	}
	if n := u.nearest.List(h.kind); len(n) > 0 {
		return n[0].W
	}
	return nil
}

func (h *wptHeader) on(u *Unit) bool {
	h.sel = 0
	h.ed = identEdit{kinds: []navdb.Kind{h.kind}}
	if w := h.wp(u); w != nil {
		h.ed.text = w.Ident
	}
	return true
}

// turn handles knob input; rows is the number of selectable rows below the header.
func (h *wptHeader) turn(u *Unit, k Knob, n, rows int) {
	if h.sel == 0 && h.ed.editing {
		if k == RightInner {
			h.ed.turnChar(u, n)
			if h.ed.match != nil {
				u.wptSel[h.kind] = h.ed.match
			}
		} else {
			h.ed.move(n)
		}
		return
	}
	if h.sel == 0 && k == RightInner {
		h.ed.turnChar(u, n)
		if h.ed.match != nil {
			u.wptSel[h.kind] = h.ed.match
		}
		return
	}
	h.sel = clamp(h.sel+n, 0, rows)
}

func (h *wptHeader) key(u *Unit, k Key) bool {
	if h.sel != 0 || !h.ed.editing {
		if k == KeyRightPush {
			h.ed.cancel()
		}
		return false
	}
	switch k {
	case KeyENT:
		if w := h.ed.resolve(u); w != nil {
			u.wptSel[h.kind] = w
			h.ed.text = w.Ident
		}
		h.ed.cancel()
		return true
	case KeyCLR, KeyRightPush:
		h.ed.cancel()
		if w := h.wp(u); w != nil {
			h.ed.text = w.Ident
		}
		return k == KeyCLR
	}
	return false
}

func (h *wptHeader) selected(u *Unit) *navdb.Waypoint { return h.wp(u) }

// drawHeader draws the ident line and the name/city lines; returns next y.
func (h *wptHeader) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) int {
	x := r.Min.X + 4
	y := r.Min.Y + 2
	w := h.wp(u)
	if !u.cursor || !h.ed.editing {
		h.ed.text = ""
		if w != nil {
			h.ed.text = w.Ident
		}
	}
	drawIdent(c, x, y, &h.ed, u.cursor && h.sel == 0)
	if w == nil {
		return y + gfx.CharH + 2
	}
	if w.Region != "" {
		c.TextR(r.Max.X-4, y, w.Region, gfx.Green, 1)
	}
	y += gfx.CharH + 2
	if w.Name != "" {
		c.Text(x, y, trunc(w.Name, 32), gfx.Green, 1)
		y += gfx.CharH + 1
	}
	if w.City != "" {
		c.Text(x, y, trunc(w.City, 32), gfx.Green, 1)
		y += gfx.CharH + 1
	}
	c.HLine(r.Min.X, r.Max.X, y+1, gfx.Cyan)
	return y + 4
}

func (u *Unit) drawPosition(c *gfx.Canvas, x, y int, w *navdb.Waypoint) int {
	c.Text(x, y, "POSITION", gfx.Cyan, 1)
	c.Text(x+70, y, geo.FormatLat(w.Pos.Lat), gfx.Green, 1)
	y += gfx.CharH + 1
	c.Text(x+70, y, geo.FormatLon(w.Pos.Lon), gfx.Green, 1)
	y += gfx.CharH + 3
	brg, dis := u.brgDis(w.Pos)
	c.Text(x, y, "BRG", gfx.Cyan, 1)
	c.Text(x+28, y, brg, gfx.Green, 1)
	c.Text(x+90, y, "DIS", gfx.Cyan, 1)
	c.Text(x+118, y, dis, gfx.Green, 1)
	return y + gfx.CharH + 3
}

// ---- WPT: airport location ----

// aptInfoPage: ident (sel 0), facility name (sel 1) and city (sel 2) are
// all searchable (quick reference: "Turn the large right knob to highlight
// the facility name (second line) or the city (third line) field").
type aptInfoPage struct {
	h      wptHeader
	search textSearch
}

func (p *aptInfoPage) title() string { return "APT INFO" }
func (p *aptInfoPage) cursorOn(u *Unit) bool {
	p.search = textSearch{}
	p.h.kind = navdb.Airport
	return p.h.on(u)
}
func (p *aptInfoPage) selected(u *Unit) *navdb.Waypoint { return p.h.selected(u) }

func (p *aptInfoPage) turn(u *Unit, k Knob, n int) {
	if p.h.sel > 0 && (p.search.editing || k == RightInner) {
		if k == RightInner {
			if !p.search.editing {
				p.search.begin(p.h.sel == 2)
			}
			p.search.turnChar(u, n)
			if p.search.match != nil {
				u.wptSel[navdb.Airport] = p.search.match
			}
		} else {
			p.search.move(n)
		}
		return
	}
	p.h.turn(u, k, n, 2)
}

func (p *aptInfoPage) key(u *Unit, k Key) bool {
	if p.search.editing {
		switch k {
		case KeyENT, KeyRightPush:
			p.search = textSearch{}
			return k == KeyENT
		case KeyCLR:
			p.search = textSearch{}
			return true
		}
	}
	return p.h.key(u, k)
}

func (p *aptInfoPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	p.h.kind = navdb.Airport
	y := p.h.draw(u, c, r)
	w := p.h.wp(u)
	if w == nil {
		return
	}
	x := r.Min.X + 4
	// highlight the facility name / city line being searched
	if u.cursor && (p.h.sel == 1 || p.h.sel == 2) {
		ly := r.Min.Y + 2 + gfx.CharH + 2
		txt := w.Name
		if p.h.sel == 2 {
			ly += gfx.CharH + 1
			txt = w.City
		}
		if p.search.editing {
			txt = string(p.search.text)
		}
		c.Fill(image.Rect(x-1, ly, r.Max.X-4, ly+gfx.CharH), gfx.Black)
		c.TextInv(x, ly, trunc(txt, 30)+"_", gfx.Green, gfx.Normal)
	}
	y = u.drawPosition(c, x, y, w)
	c.Text(x, y, "ELEV", gfx.Cyan, 1)
	c.Text(x+70, y, fmt.Sprintf("%.0fft", w.ElevFt), gfx.Green, 1)
	y += gfx.CharH + 1
	c.Text(x, y, "TYPE", gfx.Cyan, 1)
	c.Text(x+70, y, strings.ToUpper(strings.ReplaceAll(w.SubType, "_", " ")), gfx.Green, 1)
}

// ---- WPT: airport runways ----

type aptRunwayPage struct {
	h   wptHeader
	rwy int
}

func (p *aptRunwayPage) title() string                    { return "APT RUNWAY" }
func (p *aptRunwayPage) cursorOn(u *Unit) bool            { p.h.kind = navdb.Airport; return p.h.on(u) }
func (p *aptRunwayPage) key(u *Unit, k Key) bool          { return p.h.key(u, k) }
func (p *aptRunwayPage) selected(u *Unit) *navdb.Waypoint { return p.h.selected(u) }

func (p *aptRunwayPage) turn(u *Unit, k Knob, n int) {
	if p.h.sel == 1 && k == RightInner {
		if w := p.h.wp(u); w != nil && len(w.Runways) > 0 {
			p.rwy = ((p.rwy+n)%len(w.Runways) + len(w.Runways)) % len(w.Runways)
		}
		return
	}
	p.h.turn(u, k, n, 1)
}

func (p *aptRunwayPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	p.h.kind = navdb.Airport
	y := p.h.draw(u, c, r)
	w := p.h.wp(u)
	if w == nil {
		return
	}
	x := r.Min.X + 4
	if len(w.Runways) == 0 {
		c.Text(x, y, "No runway data", gfx.Cyan, 1)
		return
	}
	if p.rwy >= len(w.Runways) {
		p.rwy = 0
	}
	rw := w.Runways[p.rwy]
	c.Text(x, y, "RUNWAY", gfx.Cyan, 1)
	field(c, x+70, y, rw.Name, u.cursor && p.h.sel == 1)
	c.TextR(r.Max.X-4, y, fmt.Sprintf("%d/%d", p.rwy+1, len(w.Runways)), gfx.Cyan, 1)
	y += gfx.CharH + 3
	c.Text(x, y, "SIZE", gfx.Cyan, 1)
	c.Text(x+70, y, fmt.Sprintf("%dft x %dft", rw.LengthFt, rw.WidthFt), gfx.Green, 1)
	y += gfx.CharH + 1
	c.Text(x, y, "SURFACE", gfx.Cyan, 1)
	c.Text(x+70, y, rw.Surface, gfx.Green, 1)
	y += gfx.CharH + 1
	light := "None"
	if rw.Lighted {
		light = "Lighted"
	}
	c.Text(x, y, "LIGHTING", gfx.Cyan, 1)
	c.Text(x+70, y, light, gfx.Green, 1)
}

// ---- WPT: airport frequencies ----

type aptFreqPage struct{ h wptHeader }

func (p *aptFreqPage) title() string                    { return "APT FREQ" }
func (p *aptFreqPage) cursorOn(u *Unit) bool            { p.h.kind = navdb.Airport; return p.h.on(u) }
func (p *aptFreqPage) selected(u *Unit) *navdb.Waypoint { return p.h.selected(u) }

func (p *aptFreqPage) turn(u *Unit, k Knob, n int) {
	rows := 0
	if w := p.h.wp(u); w != nil {
		rows = len(w.Freqs)
	}
	p.h.turn(u, k, n, rows)
}

func (p *aptFreqPage) key(u *Unit, k Key) bool {
	if k == KeyENT && u.cursor && p.h.sel > 0 {
		if w := p.h.wp(u); w != nil && p.h.sel <= len(w.Freqs) {
			if u.Radio.SetStandby(w.Freqs[p.h.sel-1].MHz) {
				u.radiosChanged()
			}
		}
		return true
	}
	return p.h.key(u, k)
}

func (p *aptFreqPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	p.h.kind = navdb.Airport
	y := p.h.draw(u, c, r)
	w := p.h.wp(u)
	if w == nil {
		return
	}
	x := r.Min.X + 4
	if len(w.Freqs) == 0 {
		c.Text(x, y, "No frequencies", gfx.Cyan, 1)
	}
	for i, f := range w.Freqs {
		if y > r.Max.Y-gfx.CharH {
			break
		}
		c.Text(x, y, trunc(f.Type, 12), gfx.Green, 1)
		field(c, r.Max.X-4-gfx.TextW("000.000", 1), y, fmt.Sprintf("%.3f", f.MHz), u.cursor && p.h.sel == i+1)
		y += gfx.CharH + 1
	}
}

// ---- WPT: intersection / NDB / VOR ----

type navaidPage struct {
	kind navdb.Kind
	h    wptHeader
}

func (p *navaidPage) title() string {
	return map[navdb.Kind]string{navdb.Intersection: "INTERSECTION", navdb.NDB: "NDB", navdb.VOR: "VOR"}[p.kind]
}
func (p *navaidPage) cursorOn(u *Unit) bool            { p.h.kind = p.kind; return p.h.on(u) }
func (p *navaidPage) selected(u *Unit) *navdb.Waypoint { return p.h.selected(u) }

func (p *navaidPage) turn(u *Unit, k Knob, n int) {
	rows := 0
	if p.kind == navdb.VOR {
		rows = 1 // frequency field
	}
	p.h.turn(u, k, n, rows)
}

func (p *navaidPage) key(u *Unit, k Key) bool {
	if k == KeyENT && u.cursor && p.kind == navdb.VOR && p.h.sel == 1 {
		if w := p.h.wp(u); w != nil && u.Radio.SetStandby(w.FreqKHz/1000) {
			u.radiosChanged()
		}
		return true
	}
	return p.h.key(u, k)
}

func (p *navaidPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	p.h.kind = p.kind
	y := p.h.draw(u, c, r)
	w := p.h.wp(u)
	if w == nil {
		c.Text(r.Min.X+4, y, "No waypoint", gfx.Cyan, 1)
		return
	}
	x := r.Min.X + 4
	y = u.drawPosition(c, x, y, w)
	switch p.kind {
	case navdb.VOR:
		c.Text(x, y, "FREQ", gfx.Cyan, 1)
		field(c, x+70, y, FmtNav(int(w.FreqKHz+0.5)), u.cursor && p.h.sel == 1)
		c.TextR(r.Max.X-4, y, w.SubType, gfx.Green, 1)
		y += gfx.CharH + 1
	case navdb.NDB:
		c.Text(x, y, "FREQ", gfx.Cyan, 1)
		c.Text(x+70, y, fmt.Sprintf("%.0f", w.FreqKHz), gfx.Green, 1)
		y += gfx.CharH + 1
	}
	if w.HasMagVar() {
		dir := "E"
		mv := w.MagVar
		if mv < 0 {
			dir, mv = "W", -mv
		}
		c.Text(x, y, "VAR", gfx.Cyan, 1)
		c.Text(x+70, y, fmt.Sprintf("%.0f°%s", mv, dir), gfx.Green, 1)
		y += gfx.CharH + 1
	}
	if p.kind != navdb.Airport {
		if n := u.DB.Nearest(w.Pos, navdb.Airport, 1, 100, nil); len(n) > 0 {
			c.Text(x, y, "NRST APT", gfx.Cyan, 1)
			c.Text(x+70, y, fmt.Sprintf("%s %s %s", n[0].W.Ident, fmtDeg(n[0].BrgTrue-u.state.MagVar), fmtNM(n[0].DistNM)), gfx.Green, 1)
		}
	}
}

// ---- NRST pages ----

type nearestPage struct {
	kind navdb.Kind
	sel  int
	top  int
}

func (p *nearestPage) title() string {
	return map[navdb.Kind]string{navdb.Airport: "NRST APT", navdb.Intersection: "NRST INT", navdb.NDB: "NRST NDB", navdb.VOR: "NRST VOR", navdb.User: "NRST USER"}[p.kind]
}

func (p *nearestPage) list(u *Unit) []navdb.Near {
	l := u.nearest.List(p.kind)
	if len(l) > 9 && p.kind == navdb.Airport {
		l = l[:9] // guide: nine nearest airports
	}
	return l
}

func (p *nearestPage) cursorOn(u *Unit) bool {
	p.sel = 0
	return len(p.list(u)) > 0
}

func (p *nearestPage) turn(u *Unit, k Knob, n int) {
	p.sel = clamp(p.sel+n, 0, len(p.list(u))-1)
}

func (p *nearestPage) selected(u *Unit) *navdb.Waypoint {
	l := p.list(u)
	if u.cursor && p.sel < len(l) {
		return l[p.sel].W
	}
	return nil
}

func (p *nearestPage) key(u *Unit, k Key) bool {
	if k != KeyENT || !u.cursor {
		return false
	}
	w := p.selected(u)
	if w == nil {
		return true
	}
	switch p.kind {
	case navdb.VOR:
		if u.Radio.SetStandby(w.FreqKHz / 1000) {
			u.radiosChanged()
		}
	case navdb.Airport:
		u.wptSel[navdb.Airport] = w
		u.cursor = false
		u.grp = GroupWPT
		u.pageIdx[GroupWPT] = 0
	}
	return true
}

func (p *nearestPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	x := r.Min.X + 4
	y := r.Min.Y + 2
	c.Text(x, y, "IDENT", gfx.Cyan, 1)
	c.Text(x+56, y, "BRG", gfx.Cyan, 1)
	c.Text(x+98, y, "DIS", gfx.Cyan, 1)
	extra := map[navdb.Kind]string{navdb.VOR: "FREQ", navdb.NDB: "FREQ"}[p.kind]
	c.TextR(r.Max.X-4, y, extra, gfx.Cyan, 1)
	y += gfx.CharH + 2
	c.HLine(r.Min.X, r.Max.X, y-1, gfx.Cyan)
	l := p.list(u)
	if len(l) == 0 {
		c.Text(x, y+2, "None within 200nm", gfx.Cyan, 1)
		return
	}
	// Airports take two lines each on the trainer: ident/BRG/DIS, then the
	// best communication frequency and the longest runway.
	rowH := gfx.CharH + 1
	if p.kind == navdb.Airport {
		rowH = 2*gfx.CharH + 4
	}
	rows := (r.Max.Y - y) / rowH
	if p.sel < p.top {
		p.top = p.sel
	}
	if p.sel >= p.top+rows {
		p.top = p.sel - rows + 1
	}
	for i := p.top; i < len(l) && i < p.top+rows; i++ {
		n := l[i]
		field(c, x, y, n.W.Ident, u.cursor && i == p.sel)
		c.Text(x+56, y, u.fmtBrg(n.BrgTrue, n.DistNM), gfx.Green, 1)
		c.Text(x+98, y, fmtNM(n.DistNM), gfx.Green, 1)
		switch p.kind {
		case navdb.Airport:
			y2 := y + gfx.CharH + 1
			if f, ok := bestComm(n.W); ok {
				c.TextR(x+50, y2, strings.ToLower(trunc(f.Type, 4)), gfx.Green, 1)
				c.Text(x+56, y2, fmt.Sprintf("%.3f", f.MHz), gfx.Green, 1)
			} else {
				c.Text(x+56, y2, "___.___", gfx.Green, 1)
			}
			if len(n.W.Runways) > 0 {
				c.Text(x+134, y2, "rwy", gfx.Green, 1)
				c.TextR(r.Max.X-4, y2, fmt.Sprintf("%dft", longest(n.W)), gfx.Green, 1)
			}
			c.HLine(r.Min.X+2, r.Max.X-2, y+rowH-2, gfx.Cyan)
			y += rowH - (gfx.CharH + 1) // the common increment below adds the rest
		case navdb.VOR:
			c.TextR(r.Max.X-4, y, FmtNav(int(n.W.FreqKHz+0.5)), gfx.Green, 1)
		case navdb.NDB:
			c.TextR(r.Max.X-4, y, fmt.Sprintf("%.0f", n.W.FreqKHz), gfx.Green, 1)
		}
		y += gfx.CharH + 1
	}
}

// bestComm picks the frequency to show for an airport in the NRST list,
// preferring tower, then CTAF/UNICOM/multicom, then anything else.
func bestComm(w *navdb.Waypoint) (navdb.Frequency, bool) {
	for _, pref := range []string{"TWR", "CTAF", "UNIC", "MULT", "AFIS"} {
		for _, f := range w.Freqs {
			if strings.HasPrefix(strings.ToUpper(f.Type), pref) {
				return f, true
			}
		}
	}
	if len(w.Freqs) > 0 {
		return w.Freqs[0], true
	}
	return navdb.Frequency{}, false
}

func longest(w *navdb.Waypoint) int {
	m := 0
	for _, r := range w.Runways {
		if r.LengthFt > m {
			m = r.LengthFt
		}
	}
	return m
}
