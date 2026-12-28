package unit

import (
	"fmt"
	"image"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// ---- Active Flight Plan page ----

// fplPage lists the active flight plan, three rows at a time (CRG "Creating
// a Flight Plan"). Each loaded procedure starts with a header row ("Approach
// - YSCN" and its name, with an APT Info key, as on the trainer) that opens
// its PROC page. "Add Waypoint" follows the en route waypoints, before any
// arrival or approach. Touching a waypoint opens its Waypoint Options page;
// Menu opens the Active Flight Plan Menu page (gtn_fpl.go, trainer).
type fplPage struct {
	top    int // first row shown
	sel    int // GNC 355: the waypoint drawn selected under its options, -1 none
	scroll dragScroll

	// cat is a catalog plan being edited (Edit CTLG FPL, PG 3-40), nil for
	// the active plan.
	cat *nav.FlightPlan
}

func newFPLPage() *fplPage { return &fplPage{sel: -1} }

func (p *fplPage) title() string {
	if p.cat != nil {
		return "Edit CTLG FPL"
	}
	return "Active Flight Plan"
}

// plan is the plan the page shows: the catalog plan being edited, else the
// active plan.
func (p *fplPage) plan(u *Unit) *nav.FlightPlan {
	if p.cat != nil {
		return p.cat
	}
	return u.Nav.Plan()
}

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
	fp := p.plan(u)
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
	// the menu is a page of its own on both models (trainer)
	menu := func() { u.push(&gtnFPLMenu{fpl: p}) }
	if u.model == GNC355 {
		menu = func() { u.push(&gncFPLMenu{fpl: p}) }
	}
	return frameKeys{
		menu: &softKey{label: "Menu", icon: iconMenu, fn: menu},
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
	if p.cat != nil {
		p.cat.Insert(i, w)
		u.keepCatalogPlan(p.cat)
	} else {
		u.Nav.InsertWaypoint(i, w)
		u.recompute()
	}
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
	fp := p.plan(u)
	static := p.cat != nil // a catalog plan being edited
	name := "_____ / _____"
	var ws []*navdb.Waypoint
	if fp != nil {
		name, ws = fp.Name(), fp.Waypoints
	}
	drawIcon(c, iconFPL, image.Rect(r.Min.X+8, r.Min.Y+3, r.Min.X+30, r.Min.Y+25), false)
	if d := u.Nav.DirectTarget(); d != nil && u.Nav.ActiveIndex() < 0 && !static {
		// trainer: a direct-to off the plan heads the page as "D-> YSCN"
		drawDirectSymbol(c, r.Min.X+48, r.Min.Y+14, 9, magenta)
		c.Text(r.Min.X+62, r.Min.Y+5, d.Ident, white, gfx.Body)
	} else {
		c.Text(r.Min.X+34, r.Min.Y+5, truncate(fplName(fp, name), gfx.Body, 190), white, gfx.Body)
	}
	c.TextC(fplCol[0], r.Min.Y+5, "ALT", label, gfx.Body)
	c.TextC(fplCol[1]+2, r.Min.Y+5, fplFieldNames[u.fplCols[0]]+" / "+fplFieldNames[u.fplCols[1]], label, gfx.Body)
	dist, active := u.distancesAhead(fp), u.Nav.ActiveIndex()
	if static {
		dist, active = cumulative(fp), -1
	}

	items := p.items(u)
	p.top = clamp(p.top, 0, max(0, len(items)-u.fplRows()))
	activeRow := -1 // where the active waypoint's row is, for the leg bracket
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
		// the active waypoint and its data are magenta, the others cyan
		// (trainer)
		idc, dc := colorT(cyan), colorT(white)
		leg := fp.Leg(w)
		hold := leg.IsUserHold()
		if hold {
			// under its waypoint, joined to it (trainer)
			kr.Min.X += 37
			c.Fill(image.Rect(rr.Min.X-1, rr.Min.Y, kr.Min.X, rr.Max.Y), black)
		}
		if i == active {
			idc, dc = magenta, magenta
			activeRow = row
		}
		if p.sel == i {
			c.FillRoundGrad(kr, 5, colorRGBA(30, 140, 160), selTeal) // under Hold Options
			c.RoundRect(kr, 5, 1, keyRim)
		} else {
			drawKeyFace(c, kr, false)
		}
		if hold {
			drawHoldLink(c, kr)
			c.Text(kr.Min.X+8, kr.Min.Y+6, u.holdLabel(fp, i, i == active), white, gfx.Body)
			c.Text(kr.Min.X+8, kr.Min.Y+33, w.Ident, idc, gfx.Ident)
			drawIcon(c, kindIcon(w.Kind), image.Rect(kr.Max.X-26, kr.Min.Y+38, kr.Max.X-8, kr.Min.Y+56), false)
		} else {
			c.Text(kr.Min.X+8, kr.Min.Y+5, w.Ident, idc, gfx.Ident)
			c.Text(kr.Min.X+8, kr.Min.Y+36, truncate(w.Name, gfx.Body, fplIdent-16), white, gfx.Body)
			if fp.ATK(w) == nil { // trainer: an ATK waypoint has no symbol here
				drawIcon(c, kindIcon(w.Kind), image.Rect(kr.Max.X-26, kr.Min.Y+7, kr.Max.X-8, kr.Min.Y+25), false)
			}
		}
		// procedure fix role, small, left of the symbol (trainer "iaf")
		tag := fixTag(fp, w)
		if !static && u.Nav.PTKLeg(i) {
			tag = "-p" // a parallel track leg
		}
		if tag != "" {
			c.TextR(kr.Max.X-30, kr.Min.Y+8, tag, white, gfx.Label)
		}
		c.VLine(fplCol[0]+45, rr.Min.Y+6, rr.Max.Y-7, keyRim)
		if i > 0 {
			// ALT: a key with the altitude constraint, opening the VNAV
			// options; the first waypoint has neither it nor data (trainer)
			ar := image.Rect(kr.Max.X+3, rr.Min.Y+2, fplCol[0]+44, rr.Max.Y-2)
			drawKeyFace(c, ar, false)
			u.drawAltCell(c, ar, fp, i)
			wi := w
			u.hit(ar, func() { u.push(&altOptions{w: wi, i: i}) })
			for k, f := range u.fplCols {
				v, un := u.fplValue(f, fp, i, dist, active, static)
				drawValueUnit(c, fplCol[1]+40, rr.Min.Y+6+k*28, v, un, dc, gfx.Body, 2)
			}
		}
		u.hit(kr, func() {
			if hold {
				u.push(&holdOptions{fpl: p, i: i})
				return
			}
			u.push(&gtnWptOptions{fpl: p, i: i, ident: w.Ident})
		})
	}
	if activeRow >= 0 && (u.Nav.DirectTarget() != nil || fp.Leg(ws[active]).IsUserHold()) {
		// direct to it, or holding at it: an arrow at the row, from nowhere
		// (trainer)
		x, y := fplRow.Min.X-8, fplRow.Min.Y+activeRow*fplPitch+20
		if fp.Leg(ws[active]).IsUserHold() {
			x += 14
		}
		drawArrow(c, x+2, y, magenta)
	} else if activeRow >= 0 && active > 0 {
		// active leg: a magenta bracket from the FROM waypoint to the TO
		// waypoint (trainer)
		x := fplRow.Min.X - 8
		y1 := fplRow.Min.Y + (activeRow-1)*fplPitch + 20
		y2 := fplRow.Min.Y + activeRow*fplPitch + 20
		if activeRow > 0 {
			c.ThickLine(x+8, y1, x+3, y1, 2, magenta)
			c.ThickLine(x+3, y1, x, y1+3, 2, magenta)
		} else {
			y1 = r.Min.Y + 24 // from a waypoint scrolled off the top (trainer)
		}
		c.ThickLine(x, y1+3, x, y2-3, 2, magenta)
		c.ThickLine(x, y2-3, x+3, y2, 2, magenta)
		c.FillPoly([][2]float64{{float64(x + 2), float64(y2 - 6)}, {float64(x + 10), float64(y2)}, {float64(x + 2), float64(y2 + 6)}}, magenta)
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
		d += u.legNM(fp, i)
		out[i] = d
	}
	return out
}

// legNM is the length of the leg ending at plan waypoint i; of a hold of the
// pilot's, once round it (trainer).
func (u *Unit) legNM(fp *nav.FlightPlan, i int) float64 {
	if l := fp.Leg(fp.Waypoints[i]); l.IsUserHold() {
		return nav.HoldLapNM(l, u.holdKt(), u.state.AltFt)
	}
	return fp.LegDistance(i)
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
		// trainer: cyan dashes, the field can be set
		drawValueUnit(c, r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2-gfx.LineH(gfx.Body)/2, "_____", "FT", cyan, gfx.Body, 1)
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
	n := len(fp.Waypoints)
	if n > 1 && fp.HoldAt(n-2) >= 0 {
		n-- // a hold at the destination
	}
	first, last := fp.Waypoints[0], fp.Waypoints[n-1]
	if l := fp.Leg(first); l != nil && l.Proc != nil && l.Proc.Airport != nil {
		first = l.Proc.Airport
	}
	if l := fp.Leg(last); l != nil && l.Proc != nil && l.Proc.Airport != nil {
		last = l.Proc.Airport
	}
	if n == 1 {
		// trainer: one waypoint is the destination, "______ / KSLE"
		return "______ / " + last.Ident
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
