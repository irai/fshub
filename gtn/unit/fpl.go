package unit

import (
	"fmt"
	"image"
	"time"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// ---- Active Flight Plan page ----

// fplPage lists the active flight plan, three rows at a time (CRG "Creating
// a Flight Plan"). Each loaded procedure starts with a header row ("Approach
// - YSCN" and its name, with an APT Info key, as on the trainer) that opens
// its PROC page. "Add Waypoint" follows the en route waypoints, before any
// arrival or approach. Touching a waypoint opens its options; the Menu has
// Delete and Invert.
type fplPage struct {
	top    int  // first row shown
	sel    int  // waypoint whose options are shown, -1 none
	menu   bool // Flight Plan menu shown
	scroll dragScroll
}

func newFPLPage() *fplPage { return &fplPage{sel: -1} }

func (p *fplPage) title() string { return "Active Flight Plan" }

// fplRow is one row of the page: a waypoint, a procedure header or Add Waypoint.
type fplRowItem struct {
	wpt    int            // waypoint index, or -1
	header navdb.ProcKind // procedure header when wpt < 0 && !add
	add    bool           // Add Waypoint, inserting at wpt index addAt
	addAt  int
}

// segKind is the procedure kind a plan waypoint belongs to, or -1 en route.
func segKind(fp *nav.FlightPlan, w *navdb.Waypoint) navdb.ProcKind {
	l := fp.Leg(w)
	if l == nil {
		return -1
	}
	switch l.Seg {
	case nav.SegDeparture:
		return navdb.Departure
	case nav.SegArrival:
		return navdb.Arrival
	case nav.SegApproach, nav.SegMissed:
		return navdb.Approach
	}
	return -1
}

func (p *fplPage) items(u *Unit) []fplRowItem {
	fp := u.Nav.Plan()
	var out []fplRowItem
	added := false
	prev := navdb.ProcKind(-1)
	if fp != nil {
		for i, w := range fp.Waypoints {
			k := segKind(fp, w)
			if !added && (k == navdb.Arrival || k == navdb.Approach) {
				out = append(out, fplRowItem{wpt: -1, add: true, addAt: i})
				added = true
			}
			if k >= 0 && k != prev {
				out = append(out, fplRowItem{wpt: -1, header: k})
			}
			prev = k
			out = append(out, fplRowItem{wpt: i})
		}
	}
	if !added {
		n := 0
		if fp != nil {
			n = len(fp.Waypoints)
		}
		out = append(out, fplRowItem{wpt: -1, add: true, addAt: n})
	}
	return out
}

func (p *fplPage) rows(u *Unit) int { return len(p.items(u)) }

// fplRows is how many rows the page shows: three shorter rows on the GNC
// 355 (trainer).
func (u *Unit) fplRows() int {
	if u.model == GNC355 {
		return 3
	}
	return fplRows
}

func (p *fplPage) keys(u *Unit) frameKeys {
	n := p.rows(u)
	return frameKeys{
		menu: &softKey{label: "Menu", icon: iconMenu, fn: func() { p.menu, p.sel = !p.menu, -1 }},
		right: []*softKey{
			{label: "Up", icon: iconUp, disabled: p.top == 0, fn: func() { p.top-- }},
			{label: "Down", icon: iconDown, disabled: p.top+u.fplRows() >= n, fn: func() { p.top++ }},
		},
	}
}

func (p *fplPage) knob(u *Unit, k Knob, n int) {
	p.top = clamp(p.top+n, 0, max(0, p.rows(u)-u.fplRows()))
}

func (p *fplPage) drag(u *Unit, x, y, dx, dy int) {
	p.top = clamp(p.top-p.scroll.add(dy, fplPitch), 0, max(0, p.rows(u)-u.fplRows()))
}

// geometry (trainer, scaled)
const (
	fplRows  = 3 // GTN; the GNC 355 shows 2 (fplRows method)
	fplPitch = 68
)

var (
	fplRow   = image.Rect(82, 33, 466, 96) // first row
	fplIdent = 200                         // width of the waypoint key
	fplCol   = [2]int{327, 418}            // centres of the two data columns
)

// insert adds w to the plan before index i and keeps it on screen.
func (p *fplPage) insert(u *Unit, i int, w *navdb.Waypoint) {
	u.Nav.InsertWaypoint(i, w)
	u.sol = u.Nav.Update(u.state)
	// keep the Add Waypoint row on screen, as the last row
	for r, it := range p.items(u) {
		if it.add && (r < p.top || r >= p.top+u.fplRows()) {
			p.top = max(0, r-u.fplRows()+1)
		}
	}
}

func (p *fplPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	if u.model == GNC355 {
		p.drawGNC(u, c, r)
		return
	}
	c.Fill(r, black)
	fp := u.Nav.Plan()
	name := "_____ / _____"
	var ws []*navdb.Waypoint
	if fp != nil {
		name, ws = fp.Name(), fp.Waypoints
	}
	drawIcon(c, iconFPL, image.Rect(r.Min.X+8, r.Min.Y+3, r.Min.X+30, r.Min.Y+25), false)
	if d := u.Nav.DirectTarget(); d != nil && u.Nav.ActiveIndex() < 0 {
		// trainer: a direct-to off the plan heads the page as "D-> YSCN"
		drawDirectSymbol(c, r.Min.X+48, r.Min.Y+14, 9, magenta)
		c.Text(r.Min.X+62, r.Min.Y+5, d.Ident, white, gfx.Body)
	} else {
		c.Text(r.Min.X+34, r.Min.Y+5, truncate(fplName(fp, name), gfx.Body, 190), white, gfx.Body)
	}
	c.TextC(fplCol[0], r.Min.Y+8, "ALT", label, gfx.Label)
	c.TextC(fplCol[1], r.Min.Y+8, "DIS / ETA", label, gfx.Label)
	dist := u.distancesAhead(fp)

	items := p.items(u)
	p.top = clamp(p.top, 0, max(0, len(items)-u.fplRows()))
	active := u.Nav.ActiveIndex()
	for row := 0; row < u.fplRows() && p.top+row < len(items); row++ {
		it := items[p.top+row]
		rr := fplRow.Add(image.Pt(0, row*fplPitch))
		if it.add {
			kr := image.Rect(rr.Min.X, rr.Min.Y, rr.Max.X-6, rr.Max.Y)
			drawKeyFace(c, kr, false)
			drawCaption(c, kr, "Add Waypoint", label, gfx.Body)
			at := it.addAt
			u.hit(kr, func() {
				u.push(newKeypad(nil, func(w *navdb.Waypoint) { p.insert(u, at, w) }))
			})
			continue
		}
		if it.wpt < 0 {
			p.drawHeader(u, c, rr, it.header)
			continue
		}
		i := it.wpt
		w := ws[i]
		c.FillRound(rr, 6, black)
		c.RoundRect(rr, 6, 1, keyRim)
		kr := image.Rect(rr.Min.X, rr.Min.Y, rr.Min.X+fplIdent, rr.Max.Y)
		drawKeyFace(c, kr, p.sel == i)
		idc, nc := cyan, white
		if p.sel == i {
			idc, nc = black, black
		}
		c.Text(kr.Min.X+8, kr.Min.Y+5, w.Ident, idc, gfx.Ident)
		c.Text(kr.Min.X+8, kr.Min.Y+36, truncate(w.Name, gfx.Body, fplIdent-16), nc, gfx.Body)
		drawIcon(c, kindIcon(w.Kind), image.Rect(kr.Max.X-26, kr.Min.Y+7, kr.Max.X-8, kr.Min.Y+25), false)
		// procedure fix role, small, left of the symbol (trainer "iaf")
		if tag := fixTag(fp, w); tag != "" {
			c.TextR(kr.Max.X-30, kr.Min.Y+8, tag, nc, gfx.Label)
		}
		c.VLine(fplCol[0]+45, rr.Min.Y+6, rr.Max.Y-7, keyRim)
		// ALT: the altitude constraint; touch for the VNAV options
		ar := image.Rect(kr.Max.X+4, rr.Min.Y+4, fplCol[0]+42, rr.Max.Y-4)
		u.drawAltCell(c, ar, fp, i)
		wi := w
		u.hit(ar, func() { u.push(&altOptions{w: wi, i: i}) })
		// DIS / ETA from the aircraft along the route (blank once passed)
		disS, etaS, zone := "____", "__:__", u.zone()
		if d, ok := dist[i]; ok {
			disS = fmtNM(d)
			if gs := u.state.GSKt; gs > 35 {
				etaS, zone = u.clock(u.now().Add(time.Duration(d / gs * float64(time.Hour))))
			}
		}
		drawValueUnit(c, fplCol[1]+35, rr.Min.Y+8, disS, "NM", white, gfx.Body, 2)
		drawValueUnit(c, fplCol[1]+35, rr.Min.Y+34, etaS, zone, white, gfx.Body, 2)
		if i == active {
			// active leg: magenta arrow from the previous waypoint
			x := rr.Min.X - 9
			c.ThickLine(x, rr.Min.Y+rr.Dy()/2-fplPitch+4, x, rr.Min.Y+rr.Dy()/2, 2, magenta)
			c.FillPoly([][2]float64{{float64(x - 1), float64(rr.Min.Y + rr.Dy()/2 - 6)}, {float64(x + 8), float64(rr.Min.Y + rr.Dy()/2)}, {float64(x - 1), float64(rr.Min.Y + rr.Dy()/2 + 6)}}, magenta)
		}
		u.hit(kr, func() {
			if p.sel == i {
				p.sel = -1
			} else {
				p.sel, p.menu = i, false
			}
		})
	}
	if p.sel >= len(ws) {
		p.sel = -1
	}
	if p.sel >= 0 {
		p.drawOptions(u, c, r, ws[p.sel], p.sel)
	}
	if p.menu {
		p.drawMenu(u, c, r)
	}
}

// drawHeader is a procedure's header row: "Approach - YSCN" over its name,
// opening the PROC page, and an APT Info key for the airport.
func (p *fplPage) drawHeader(u *Unit, c *gfx.Canvas, rr image.Rectangle, k navdb.ProcKind) {
	ref := u.Nav.Plan().Procedure(k)
	if ref == nil {
		return
	}
	kr := image.Rect(rr.Min.X, rr.Min.Y, rr.Max.X-90, rr.Max.Y)
	drawKeyFace(c, kr, false)
	c.TextC(kr.Min.X+kr.Dx()/2, kr.Min.Y+6, procKindNames[k]+" - "+ref.Proc.Airport.Ident, label, gfx.Body)
	name := ref.Proc.Name
	if ref.Trans != "" && k != navdb.Approach {
		name += "." + ref.Trans
	}
	tmp := *ref.Proc
	tmp.Name = name
	drawProcName(c, kr.Min.X+kr.Dx()/2, kr.Min.Y+32, &tmp, false, label, gfx.Body, kr.Dx()-10)
	u.hit(kr, func() { u.push(newProcSel(u, k)) })
	ir := image.Rect(kr.Max.X+4, rr.Min.Y, rr.Max.X, rr.Max.Y)
	drawKeyFace(c, ir, false)
	drawCaption(c, ir, "APT\nInfo", label, gfx.Body)
	apt := ref.Proc.Airport
	u.hit(ir, func() { u.push(u.wptInfoPage(apt)) })
}

// distancesAhead is the distance along the route from the aircraft to each
// plan waypoint from the active one on.
func (u *Unit) distancesAhead(fp *nav.FlightPlan) map[int]float64 {
	out := map[int]float64{}
	a := u.Nav.ActiveIndex()
	if fp == nil || a < 0 || !u.sol.Active || !u.state.Valid {
		return out
	}
	d := u.sol.DISNM
	out[a] = d
	for i := a + 1; i < len(fp.Waypoints); i++ {
		d += fp.LegDistance(i)
		out[i] = d
	}
	return out
}

// fixTag is a procedure waypoint's role: "iaf", "faf" or "map".
func fixTag(fp *nav.FlightPlan, w *navdb.Waypoint) string {
	l := fp.Leg(w)
	switch {
	case l == nil:
		return ""
	case l.FAF:
		return "faf"
	case l.MAP:
		return "map"
	case l.Src.IAF():
		return "iaf"
	}
	return ""
}

// drawAltCell draws a waypoint's altitude constraint (guide figure 4-48):
// a bar below for at-or-above, above for at-or-below, both for at, two
// values for between; cyan when VNAV uses it (a pencil when the pilot set
// it), white for reference only.
func (u *Unit) drawAltCell(c *gfx.Canvas, r image.Rectangle, fp *nav.FlightPlan, i int) {
	a, use, ok := u.consAt(fp, i)
	if !ok {
		c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2-8, "_____", dim, gfx.Body)
		return
	}
	col := colorT(white)
	if use {
		col = cyan
	}
	cx, cy := r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2
	if a.kind == 'B' {
		drawValueUnit(c, cx, cy-24, fmt.Sprintf("%.0f", a.ft2), "FT", col, gfx.Body, 1)
		c.HLine(cx-30, cx+30, cy-2, col)
		c.HLine(cx-30, cx+30, cy+1, col)
		drawValueUnit(c, cx, cy+4, fmt.Sprintf("%.0f", a.ft), "FT", col, gfx.Body, 1)
	} else {
		y := cy - gfx.LineH(gfx.Body)/2
		drawValueUnit(c, cx, y, fmt.Sprintf("%.0f", a.ft), "FT", col, gfx.Body, 1)
		if a.kind == '+' || a.kind == '@' {
			c.Fill(image.Rect(cx-30, y+gfx.LineH(gfx.Body)+1, cx+30, y+gfx.LineH(gfx.Body)+3), col)
		}
		if a.kind == '-' || a.kind == '@' {
			c.Fill(image.Rect(cx-30, y-4, cx+30, y-2), col)
		}
	}
	if a.user {
		// pencil: modified by the pilot
		px, py := r.Max.X-10, r.Min.Y+8
		c.ThickLine(px-6, py+6, px+2, py-2, 2, col)
	}
}

// fplName is "FIRST / DESTINATION": procedure waypoints (a missed approach
// hold, say) are not the destination; the procedure's airport is.
func fplName(fp *nav.FlightPlan, def string) string {
	if fp == nil || len(fp.Waypoints) == 0 || fp.Comment != "" {
		return def
	}
	first, last := fp.Waypoints[0], fp.Waypoints[len(fp.Waypoints)-1]
	if l := fp.Leg(first); l != nil && l.Proc != nil && l.Proc.Airport != nil {
		first = l.Proc.Airport
	}
	if l := fp.Leg(last); l != nil && l.Proc != nil && l.Proc.Airport != nil {
		last = l.Proc.Airport
	}
	return first.Ident + " / " + last.Ident
}

// magVar is the variation used to show magnetic courses.
func magVar(u *Unit, w *navdb.Waypoint) float64 {
	if w.HasMagVar() {
		return w.MagVar
	}
	return u.state.MagVar
}

// drawOptions is the waypoint options window.
func (p *fplPage) drawOptions(u *Unit, c *gfx.Canvas, r image.Rectangle, w *navdb.Waypoint, i int) {
	wr := image.Rect(r.Min.X+40, r.Min.Y+24, r.Max.X-40, r.Max.Y-8)
	if u.model == GNC355 {
		wr = image.Rect(r.Min.X+20, r.Min.Y+3, r.Max.X-20, r.Max.Y-3)
	}
	c.FillRound(wr, 8, slateDk)
	c.RoundRect(wr, 8, 1, keyRim)
	u.block(wr)
	c.TextC(wr.Min.X+wr.Dx()/2, wr.Min.Y+5, w.Ident+" Options", white, gfx.Body)
	type opt struct {
		s        string
		disabled bool
		fn       func()
	}
	n := len(u.Nav.Plan().Waypoints)
	opts := []opt{
		{"Insert\nBefore", false, func() {
			u.push(newKeypad(nil, func(nw *navdb.Waypoint) { p.insert(u, i, nw) }))
		}},
		{"Insert\nAfter", false, func() {
			u.push(newKeypad(nil, func(nw *navdb.Waypoint) { p.insert(u, i+1, nw) }))
		}},
		{"Activate\nLeg To", i == 0 || n < 2, func() {
			u.Nav.ActivateLeg(i)
			u.sol = u.Nav.Update(u.state)
		}},
		{"Direct To", false, func() {
			u.Nav.DirectTo(w)
			u.sol = u.Nav.Update(u.state)
		}},
		{"Remove", false, func() {
			u.Nav.RemoveWaypoint(i)
			if len(u.Nav.Plan().Waypoints) == 0 {
				u.Nav.DeletePlan()
			}
			u.sol = u.Nav.Update(u.state)
		}},
		{"Close", false, func() {}},
	}
	bw, bh, gap := (wr.Dx()-40)/3, 72, 10
	if u.model == GNC355 {
		bh, gap = (wr.Dy()-40)/2, 6
	}
	for k, o := range opts {
		col, row := k%3, k/3
		kr := image.Rect(wr.Min.X+10+col*(bw+10), wr.Min.Y+30+row*(bh+gap), wr.Min.X+10+col*(bw+10)+bw, wr.Min.Y+30+row*(bh+gap)+bh)
		drawKeyFace(c, kr, false)
		tc := white
		if o.disabled {
			tc = dim
		}
		drawCaption(c, kr, o.s, tc, gfx.Body)
		if !o.disabled {
			fn := o.fn
			u.hit(kr, func() { p.sel = -1; fn() })
		}
	}
}

func (p *fplPage) drawMenu(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	wr := fplMenuRect
	keyRect := fplMenuKey
	if u.model == GNC355 {
		wr, keyRect = gncFPLMenuRect, gncFPLMenuKey
	}
	c.FillRound(wr, 8, slateDk)
	c.RoundRect(wr, 8, 1, keyRim)
	u.block(wr)
	c.TextC(wr.Min.X+wr.Dx()/2, wr.Min.Y+5, "Flight Plan Menu", white, gfx.Body)
	fp := u.Nav.Plan()
	has := fp != nil && len(fp.Waypoints) > 0
	keys := []struct {
		s  string
		on bool
		fn func()
	}{
		// CRG "Flight Plan Menu": store the plan, view stored plans
		{"Store", has, func() { u.storePlan(fp) }},
		{"Catalog", true, func() { u.push(&catalogPage{sel: -1}) }},
		{"Invert", has, func() { u.Nav.InvertPlan(); u.sol = u.Nav.Update(u.state) }},
		{"Delete", has, func() { u.Nav.DeletePlan(); u.sol = u.Nav.Update(u.state); p.top = 0 }},
		{"VNAV", true, func() { u.push(&vnavPage{}) }},
	}
	if u.efb.connected {
		// EFB sync (MSFS 2024 bridge): activate the EFB's route, answer its request
		keys = append(keys, struct {
			s  string
			on bool
			fn func()
		}{"Activate\nEFB FPL", u.efb.offer != nil, func() { u.activateEFBOffer() }})
	}
	if u.model == GNC355 {
		// PG 3-39: the GNC's columns are chosen here
		keys = append(keys, struct {
			s  string
			on bool
			fn func()
		}{"Edit Data\nFields", true, func() { u.push(&fplFieldsPage{}) }})
	}
	for k, kk := range keys {
		fn := kk.fn
		u.drawKey(c, keyRect(k), &softKey{label: kk.s, disabled: !kk.on, fn: func() { p.menu = false; fn() }})
	}
}

var (
	fplMenuRect    = image.Rect(66+20, 30, 481-20, 230)
	gncFPLMenuRect = image.Rect(66+12, 3, 481-12, 173)
)

// gncFPLMenuKey is key k of the GNC's Flight Plan menu: three rows of three.
func gncFPLMenuKey(k int) image.Rectangle {
	wr := gncFPLMenuRect
	bw, bh := (wr.Dx()-40)/3, 42
	x, y := wr.Min.X+10+(k%3)*(bw+10), wr.Min.Y+26+(k/3)*(bh+5)
	return image.Rect(x, y, x+bw, y+bh)
}

// fplMenuKey is key k of the Flight Plan menu, three a row.
func fplMenuKey(k int) image.Rectangle {
	wr := fplMenuRect
	bw := (wr.Dx() - 40) / 3
	x, y := wr.Min.X+10+(k%3)*(bw+10), wr.Min.Y+32+(k/3)*(78+8)
	return image.Rect(x, y, x+bw, y+78)
}
