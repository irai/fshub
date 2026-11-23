package unit

import (
	"image"

	"github.com/irai/fshub/gns/geo"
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

func (p *fplPage) keys(u *Unit) frameKeys {
	n := p.rows(u)
	return frameKeys{
		menu: &softKey{label: "Menu", icon: iconMenu, fn: func() { p.menu, p.sel = !p.menu, -1 }},
		right: []*softKey{
			{label: "Up", icon: iconUp, disabled: p.top == 0, fn: func() { p.top-- }},
			{label: "Down", icon: iconDown, disabled: p.top+fplRows >= n, fn: func() { p.top++ }},
		},
	}
}

func (p *fplPage) knob(u *Unit, k Knob, n int) {
	p.top = clamp(p.top+n, 0, max(0, p.rows(u)-fplRows))
}

func (p *fplPage) drag(u *Unit, x, y, dx, dy int) {
	p.top = clamp(p.top-p.scroll.add(dy, fplPitch), 0, max(0, p.rows(u)-fplRows))
}

// geometry (trainer, scaled)
const (
	fplRows  = 3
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
		if it.add && (r < p.top || r >= p.top+fplRows) {
			p.top = max(0, r-fplRows+1)
		}
	}
}

func (p *fplPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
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
	c.TextC(fplCol[0], r.Min.Y+8, "DTK", label, gfx.Label)
	c.TextC(fplCol[1], r.Min.Y+8, "DIS", label, gfx.Label)

	items := p.items(u)
	p.top = clamp(p.top, 0, max(0, len(items)-fplRows))
	active := u.Nav.ActiveIndex()
	for row := 0; row < fplRows && p.top+row < len(items); row++ {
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
		c.VLine(fplCol[0]+45, rr.Min.Y+6, rr.Max.Y-7, keyRim)
		if i > 0 {
			dtk := geo.Bearing(ws[i-1].Pos, w.Pos) - magVar(u, w)
			drawValueUnit(c, fplCol[0], rr.Min.Y+18, fmtDeg(dtk), "°", white, gfx.Ident, 1)
			drawValueUnit(c, fplCol[1], rr.Min.Y+18, fmtNM(fp.LegDistance(i)), "NM", white, gfx.Ident, 1)
		}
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
	u.hit(ir, func() { u.push(newWptInfo(u, apt)) })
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
	bw, bh := (wr.Dx()-40)/3, 72
	for k, o := range opts {
		col, row := k%3, k/3
		kr := image.Rect(wr.Min.X+10+col*(bw+10), wr.Min.Y+30+row*(bh+10), wr.Min.X+10+col*(bw+10)+bw, wr.Min.Y+30+row*(bh+10)+bh)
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
	}
	for k, kk := range keys {
		fn := kk.fn
		u.drawKey(c, fplMenuKey(k), &softKey{label: kk.s, disabled: !kk.on, fn: func() { p.menu = false; fn() }})
	}
}

var fplMenuRect = image.Rect(66+60, 30, 481-60, 230)

// fplMenuKey is key k of the Flight Plan menu, two a row.
func fplMenuKey(k int) image.Rectangle {
	wr := fplMenuRect
	bw := (wr.Dx() - 30) / 2
	x, y := wr.Min.X+10+(k%2)*(bw+10), wr.Min.Y+32+(k/2)*(78+8)
	return image.Rect(x, y, x+bw, y+78)
}
