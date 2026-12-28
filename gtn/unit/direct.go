package unit

import (
	"image"
	"image/color"
	"math"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// ---- Direct-To page ----

// directPage: Waypoint, FPL and NRST APT tabs (CRG "Direct-To Navigation").
// A waypoint is chosen with the keypad (touch the identifier or turn the
// knobs), from the flight plan or from the nearest airports; Activate (or a
// knob push) starts direct navigation and shows the Map page, as the
// trainer does.
type directPage struct {
	tab    int // 0 Waypoint, 1 FPL, 2 NRST APT
	wpt    *navdb.Waypoint
	hold   *nav.UserHold // hold there (PG 5.8), nil none
	list   int           // first row shown in the FPL / NRST APT lists
	scroll dragScroll
}

func newDirectPage(u *Unit) *directPage {
	p := &directPage{}
	if d := u.Nav.DirectTarget(); d != nil {
		p.wpt = d
	}
	return p
}

func (p *directPage) title() string { return "Direct To" }

// choose makes w the waypoint; a hold set for another goes.
func (p *directPage) choose(w *navdb.Waypoint) {
	if w != p.wpt {
		p.hold = nil
	}
	p.wpt = w
}

func (p *directPage) keys(u *Unit) frameKeys {
	act := "Activate"
	if p.hold != nil {
		act = "Hold\nActivate" // trainer
	}
	return frameKeys{
		menu: &softKey{label: "Remove", icon: iconRemove, disabled: u.Nav.DirectTarget() == nil, fn: func() {
			u.Nav.CancelDirect()
			u.recompute()
			u.back()
		}},
		back:  &softKey{label: "Cancel", icon: iconCancel, fn: u.back},
		right: []*softKey{{label: act, icon: iconDirect, disabled: p.wpt == nil, fn: func() { p.activate(u) }}},
		hint:  "Edit Wpt / Psh Activate",
	}
}

func (p *directPage) activate(u *Unit) {
	if p.wpt == nil {
		return
	}
	if p.hold != nil {
		u.Nav.DirectToHold(p.wpt, *p.hold)
	} else {
		u.Nav.DirectTo(p.wpt)
	}
	u.vnav.on = true // guide 4.3.3.3: VNAV re-enables on a Direct-To
	u.recompute()
	u.showFromHome(&mapPage{})
}

func (p *directPage) push(u *Unit) { p.activate(u) }

func (p *directPage) knob(u *Unit, k Knob, n int) {
	kp := p.keypad(u)
	u.push(kp)
	kp.knob(u, k, n)
}

func (p *directPage) keypad(u *Unit) *keypadPage {
	return newKeypad(p.wpt, func(w *navdb.Waypoint) { p.choose(w); p.tab = 0 })
}

// dtGeometry is the Direct-To page layout (trainer, scaled).
type dtGeometry struct {
	panel, content, wpt image.Rectangle
	tabs, side          [3]image.Rectangle
	sides               int  // side keys shown
	lines               bool // city and region under the waypoint key
	brgY, valX          int  // first BRG / DIS line, right edge of the values
	listRows, listRowH  int
}

var (
	dtGTN = dtGeometry{
		panel:   image.Rect(81, 5, 477, 242),
		tabs:    [3]image.Rectangle{image.Rect(92, 34, 180, 96), image.Rect(92, 103, 180, 165), image.Rect(92, 172, 180, 236)},
		content: image.Rect(196, 10, 473, 239),
		wpt:     image.Rect(205, 20, 375, 84),
		side:    [3]image.Rectangle{image.Rect(380, 20, 465, 84), image.Rect(380, 91, 465, 152), image.Rect(380, 161, 465, 227)},
		sides:   3, lines: true, brgY: 160, valX: 360, listRows: 4, listRowH: 52,
	}
	// GNC 355 trainer: three tabs down the left, Course To and Hold, and
	// Bearing and Distance under the waypoint key
	dtGNC = dtGeometry{
		panel:   image.Rect(70, 2, 479, 174),
		tabs:    [3]image.Rectangle{image.Rect(76, 6, 150, 60), image.Rect(76, 63, 150, 117), image.Rect(76, 120, 150, 170)},
		content: image.Rect(156, 4, 475, 172),
		wpt:     image.Rect(164, 10, 384, 60),
		side:    [3]image.Rectangle{image.Rect(390, 10, 468, 60), image.Rect(390, 66, 468, 116)},
		sides:   2, brgY: 104, valX: 362, listRows: 3, listRowH: 50,
	}
)

func (u *Unit) dtGeom() *dtGeometry {
	if u.model == GNC355 {
		return &dtGNC
	}
	return &dtGTN
}

func (p *directPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	g := u.dtGeom()
	c.Fill(r, black)
	c.FillRound(g.panel, 8, slateDk)
	c.RoundRect(g.panel, 8, 1, keyRim)
	if u.model != GNC355 {
		drawDirectSymbol(c, g.panel.Min.X+26, g.panel.Min.Y+14, 11, white)
	}
	for i, tr := range g.tabs {
		sel := i == p.tab
		drawKeyFace(c, tr, sel)
		col := white
		if sel {
			col = black
		}
		ic := []icon{iconWptInfo, iconFPL, iconNearest}[i]
		drawIcon(c, ic, image.Rect(tr.Min.X+20, tr.Min.Y+4, tr.Max.X-20, tr.Max.Y-22), false)
		c.TextC(tr.Min.X+tr.Dx()/2, tr.Max.Y-gfx.LineH(gfx.Body)-3, []string{"Waypoint", "FPL", "NRST APT"}[i], col, gfx.Body)
		i := i
		u.hit(tr, func() { p.tab, p.list = i, 0 })
	}
	c.FillRound(g.content, 8, black)
	c.RoundRect(g.content, 8, 2, color.RGBA{200, 230, 250, 255})
	switch p.tab {
	case 0:
		p.drawWaypoint(u, c)
	case 1:
		var ws []*navdb.Waypoint
		if fp := u.Nav.Plan(); fp != nil {
			for _, w := range fp.Waypoints {
				if !fp.Leg(w).IsUserHold() {
					ws = append(ws, w)
				}
			}
		}
		p.drawList(u, c, ws, "No flight plan")
	case 2:
		var ws []*navdb.Waypoint
		for _, n := range u.nearest.List(navdb.Airport) {
			ws = append(ws, n.W)
		}
		p.drawList(u, c, ws, "No nearest airports")
	}
}

func (p *directPage) drawWaypoint(u *Unit, c *gfx.Canvas) {
	g := u.dtGeom()
	dtWpt := g.wpt
	drawKeyFace(c, dtWpt, false)
	if w := p.wpt; w != nil {
		c.Text(dtWpt.Min.X+6, dtWpt.Min.Y+6, w.Ident, cyan, gfx.Ident)
		c.Text(dtWpt.Min.X+6, dtWpt.Min.Y+36, truncate(w.Name, gfx.Body, dtWpt.Dx()-12), white, gfx.Body)
		drawIcon(c, kindIcon(w.Kind), image.Rect(dtWpt.Max.X-26, dtWpt.Min.Y+8, dtWpt.Max.X-8, dtWpt.Min.Y+26), false)
	} else {
		drawCaption(c, dtWpt, "Select Waypoint", white, gfx.Ident)
	}
	u.hit(dtWpt, func() { u.push(p.keypad(u)) })

	// Course To shows the course the direct-to will fly; Hold opens Hold At
	// Waypoint; SAR is not modelled
	crs := "___"
	if p.wpt != nil && u.state.Valid {
		crs = u.fmtAngle(geo.Bearing(u.state.Pos, p.wpt.Pos), u.state.MagVar)
	}
	for i, sr := range g.side[:g.sides] {
		drawKeyFace(c, sr, false)
		c.TextC(sr.Min.X+sr.Dx()/2, sr.Min.Y+4, []string{"Course To", "Hold", "SAR"}[i], dim, gfx.Label)
		holdCrs := "___"
		if p.hold != nil {
			holdCrs = u.fmtAngle(p.hold.Course, magVar(u, p.wpt))
		}
		v := []string{crs + "°", holdCrs + "°", "___"}[i]
		col := dim
		if i < 2 && p.wpt != nil {
			col = cyan
		}
		if i == 1 && p.wpt != nil {
			u.hit(sr, func() { p.openHold(u) })
		}
		c.TextC(sr.Min.X+sr.Dx()/2, sr.Min.Y+26, v, col, gfx.Ident)
	}

	x := dtWpt.Min.X + 6
	if w := p.wpt; w != nil && g.lines {
		line1 := w.City
		if line1 == "" {
			line1 = w.Name
		}
		c.Text(x, dtWpt.Max.Y+12, truncate(line1, gfx.Ident, 165), white, gfx.Ident)
		c.Text(x, dtWpt.Max.Y+38, truncate(w.Region, gfx.Ident, 165), white, gfx.Ident)
	}
	brg, dis := "___", "__._"
	rel := math.NaN()
	if w := p.wpt; w != nil && u.state.Valid {
		b := geo.Bearing(u.state.Pos, w.Pos)
		brg = u.fmtAngle(b, u.state.MagVar)
		dis = u.fmtDist(geo.Distance(u.state.Pos, w.Pos))
		rel = b - u.state.TrackTrue
	}
	y := g.brgY
	c.Text(x, y+6, "BRG:", label, gfx.Body)
	if !math.IsNaN(rel) {
		drawBearingArrow(c, x+68, y+15, rel, cyan)
	}
	drawValueUnit(c, g.valX, y, brg, "°", white, gfx.Ident, 2)
	y += 34
	c.Text(x, y+6, "DIS:", label, gfx.Body)
	drawValueUnit(c, g.valX+10, y, dis, u.distU(), white, gfx.Ident, 2)
}

// openHold shows Hold At Waypoint for the direct-to's waypoint; Load Hold
// returns here (trainer). It starts inbound on the course to the waypoint.
func (p *directPage) openHold(u *Unit) {
	w := p.wpt
	crs := 0.0
	if u.state.Valid && geo.Distance(u.state.Pos, w.Pos) > 0.05 {
		crs = geo.Norm360(geo.Bearing(w.Pos, u.state.Pos) + 180)
	}
	u.push(newHoldPage(u, w, u.Nav.Plan(), crs, p.hold, func(h nav.UserHold) { p.hold = &h }))
}

// drawList shows waypoints to pick from (FPL and NRST APT tabs).
func (p *directPage) drawList(u *Unit, c *gfx.Canvas, ws []*navdb.Waypoint, empty string) {
	g := u.dtGeom()
	dtContent := g.content
	if len(ws) == 0 {
		drawCaption(c, dtContent, empty, label, gfx.Body)
		return
	}
	rowH, rows := g.listRowH, g.listRows
	p.list = clamp(p.list, 0, max(0, len(ws)-rows))
	for i := 0; i < rows && p.list+i < len(ws); i++ {
		w := ws[p.list+i]
		rr := image.Rect(dtContent.Min.X+8, dtContent.Min.Y+6+i*(rowH+4), dtContent.Max.X-36, dtContent.Min.Y+6+i*(rowH+4)+rowH)
		sel := w == p.wpt
		drawKeyFace(c, rr, sel)
		col, sub := cyan, white
		if sel {
			col, sub = black, black
		}
		c.Text(rr.Min.X+6, rr.Min.Y+4, w.Ident, col, gfx.Ident)
		c.Text(rr.Min.X+6, rr.Min.Y+30, truncate(w.Name, gfx.Label, rr.Dx()-80), sub, gfx.Label)
		if u.state.Valid {
			c.TextR(rr.Max.X-6, rr.Min.Y+8, u.fmtDist(geo.Distance(u.state.Pos, w.Pos))+" "+u.distU(), sub, gfx.Label)
		}
		u.hit(rr, func() { p.choose(w) })
	}
	// scroll arrows
	up := image.Rect(dtContent.Max.X-32, dtContent.Min.Y+6, dtContent.Max.X-6, dtContent.Min.Y+60)
	dn := image.Rect(dtContent.Max.X-32, dtContent.Max.Y-60, dtContent.Max.X-6, dtContent.Max.Y-6)
	drawIcon(c, iconUp, up, p.list == 0)
	drawIcon(c, iconDown, dn, p.list+rows >= len(ws))
	u.hit(up, func() { p.list-- })
	u.hit(dn, func() { p.list++ })
}

func (p *directPage) drag(u *Unit, x, y, dx, dy int) {
	p.list -= p.scroll.add(dy, 56)
}

// dragScroll turns finger movement into whole list rows.
type dragScroll struct{ acc int }

// add accumulates dy pixels and returns the rows moved (positive: finger down).
func (d *dragScroll) add(dy, rowH int) int {
	d.acc += dy
	n := d.acc / rowH
	d.acc -= n * rowH
	return n
}

// drawBearingArrow draws an arrow pointing rel degrees from straight up.
func drawBearingArrow(c *gfx.Canvas, x, y int, rel float64, col colorT) {
	a := geo.Rad(rel)
	pt := func(dx, dy float64) [2]float64 {
		return [2]float64{float64(x) + dx*math.Cos(a) - dy*math.Sin(a), float64(y) + dx*math.Sin(a) + dy*math.Cos(a)}
	}
	tail, head := pt(0, 11), pt(0, -5)
	c.ThickLine(int(tail[0]), int(tail[1]), int(head[0]), int(head[1]), 2, col)
	c.FillPoly([][2]float64{pt(0, -12), pt(5, -3), pt(-5, -3)}, col)
}
