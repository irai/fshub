package unit

import (
	"image"
	"math"

	"github.com/irai/fshub/gns/geo"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
)

// ---- Direct-To ----

// Direct-To page fields, in the trainer's large-knob order.
const (
	dIdent = iota
	dFacility
	dCity
	dFPL
	dNRST
	dCRS
	dActivate
	dFields
)

// direct-to list pop-ups (FPL and NRST fields)
const (
	listNone = iota
	listFPL
	listNRST
)

const maxNrstList = 9

type directPage struct {
	ed      identEdit
	search  textSearch // facility name / city Spell'N'Find
	sel     int
	fplIdx  int
	nrstIdx int
	target  *navdb.Waypoint
	picked  bool // target came from the cursor on the page underneath

	list    int // open pop-up
	listIdx int

	crs     float64 // CRS field, magnetic; course to fly into the target
	crsSet  bool    // pilot changed CRS (else it follows the bearing)
	crsEdit bool
}

// newDirectPage preselects the waypoint under the cursor on the current
// page (trainer: the cursor then starts on "Activate?"), else the active
// waypoint (cursor on the ident).
func newDirectPage(u *Unit) *directPage {
	p := &directPage{}
	if s, ok := u.current().(selector); ok && u.cursor {
		p.target = s.selected(u)
		p.picked = p.target != nil
	}
	if p.target == nil {
		p.target = u.sol.ToWaypoint
	}
	if p.target != nil {
		p.ed.text = p.target.Ident
		if i := planIndex(u, p.target); i >= 0 {
			p.fplIdx = i
		}
	}
	return p
}

// planIndex is w's index in the active flight plan, or -1.
func planIndex(u *Unit, w *navdb.Waypoint) int {
	if fp := u.Nav.Plan(); fp != nil {
		for i, x := range fp.Waypoints {
			if x == w {
				return i
			}
		}
	}
	return -1
}

func (p *directPage) title() string { return "DIRECT TO" }

func (p *directPage) cursorOn(u *Unit) bool {
	p.sel = dIdent
	if p.picked {
		p.sel = dActivate
	}
	return true
}

// again handles direct-to pressed on the Direct-To page (trainer): for a
// waypoint of the active plan it offers "Fly Leg" to it (Activate Leg);
// otherwise the cursor returns to the ident.
func (p *directPage) again(u *Unit) {
	if i := planIndex(u, p.target); i >= 1 {
		activateLeg(u, i)
		return
	}
	p.ed.cancel()
	p.search = textSearch{}
	p.list, p.crsEdit = listNone, false
	p.sel = dIdent
	u.cursor = true
}

// course is the CRS field: the pilot's course, else the bearing.
func (p *directPage) course(u *Unit) float64 {
	if p.crsSet {
		return p.crs
	}
	if p.target == nil {
		return 0
	}
	return geo.Norm360(geo.Bearing(u.state.Pos, p.target.Pos) - u.state.MagVar)
}

func (p *directPage) nrst(u *Unit) []navdb.Near {
	l := u.nearest[navdb.Airport]
	if len(l) > maxNrstList {
		l = l[:maxNrstList]
	}
	return l
}

func (p *directPage) turn(u *Unit, k Knob, n int) {
	switch {
	case p.list != listNone:
		m := len(p.fplWpts(u))
		if p.list == listNRST {
			m = len(p.nrst(u))
		}
		if m > 0 {
			p.listIdx = clamp(p.listIdx+n, 0, m-1)
		}
		return
	case p.sel == dIdent && (p.ed.editing || k == RightInner):
		if k == RightInner {
			p.ed.turnChar(u, n)
			p.target = p.ed.match
			p.crsSet = false
		} else {
			p.ed.move(n)
		}
		return
	case (p.sel == dFacility || p.sel == dCity) && (p.search.editing || k == RightInner):
		if k == RightInner {
			if !p.search.editing {
				p.search.begin(p.sel == dCity)
				p.search.any = true
			}
			p.search.turnChar(u, n)
			if p.search.match != nil {
				p.setTarget(u, p.search.match)
			}
		} else {
			p.search.move(n)
		}
		return
	case p.sel == dCRS && (p.crsEdit || k == RightInner):
		// small knob 1°, large knob 10° while editing (as the OBS course)
		if !p.crsEdit {
			p.crs, p.crsEdit = math.Round(p.course(u)), true
		}
		step := 1.0
		if k == RightOuter {
			step = 10
		}
		p.crs = geo.Norm360(p.crs + step*float64(n))
		p.crsSet = true
		return
	}
	if k == RightInner {
		switch p.sel {
		case dFPL:
			if w := p.fplWpts(u); len(w) > 0 {
				p.list, p.listIdx = listFPL, clamp(p.fplIdx, 0, len(w)-1)
			}
		case dNRST:
			if l := p.nrst(u); len(l) > 0 {
				p.list, p.listIdx = listNRST, clamp(p.nrstIdx, 0, len(l)-1)
			}
		}
		return
	}
	p.sel = clamp(p.sel+n, 0, dFields-1)
}

func (p *directPage) setTarget(u *Unit, w *navdb.Waypoint) {
	p.target = w
	p.ed.text = w.Ident
	p.ed.cancel()
	p.crsSet = false
	if i := planIndex(u, w); i >= 0 {
		p.fplIdx = i
	}
}

func (p *directPage) fplWpts(u *Unit) []*navdb.Waypoint {
	if fp := u.Nav.Plan(); fp != nil {
		return fp.Waypoints
	}
	return nil
}

func (p *directPage) key(u *Unit, k Key) bool {
	switch k {
	case KeyENT:
		switch {
		case p.list != listNone:
			// pick from the pop-up; the cursor goes to Activate?
			if p.list == listFPL {
				p.fplIdx = p.listIdx
				p.setTarget(u, p.fplWpts(u)[p.listIdx])
			} else {
				p.nrstIdx = p.listIdx
				p.setTarget(u, p.nrst(u)[p.listIdx].W)
			}
			p.list, p.sel = listNone, dActivate
			return true
		case p.sel == dIdent && p.ed.editing:
			p.target = p.ed.resolve(u)
			p.ed.cancel()
			if p.target == nil {
				return true
			}
			p.ed.text = p.target.Ident
		case p.search.editing:
			p.search = textSearch{}
		case p.crsEdit:
			p.crsEdit = false
		}
		if p.sel != dActivate {
			if p.target != nil {
				p.sel = dActivate // "Activate?" highlighted; ENT again activates
			}
			return true
		}
		if p.target != nil {
			if p.crsSet {
				u.Nav.DirectToCourse(p.target, geo.Norm360(p.crs+u.state.MagVar))
			} else {
				u.Nav.DirectTo(p.target)
			}
			u.sol = u.Nav.Update(u.state)
		}
		u.closeOverlay()
		return true
	case KeyCLR:
		switch {
		case p.list != listNone:
			p.list = listNone
			return true
		case p.ed.editing:
			p.ed.cancel()
			if p.target != nil {
				p.ed.text = p.target.Ident
			}
			return true
		case p.search.editing:
			p.search = textSearch{}
			return true
		case p.crsEdit:
			p.crsEdit, p.crsSet = false, false
			return true
		}
		u.closeOverlay()
		return true
	case KeyMENU:
		if u.Nav.DirectTarget() != nil {
			u.openMenu(pageMenu, menuItem{label: "Cancel Direct-To NAV?", fn: func() {
				u.Nav.CancelDirect()
				u.closeOverlay()
			}})
		}
		return true
	case KeyRightPush:
		u.closeOverlay()
		return true
	}
	return false
}

func (p *directPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	x := r.Min.X + 4
	y := r.Min.Y + 2
	c.TextC(r.Min.X+r.Dx()/2, y, "SELECT DIRECT TO WAYPOINT", gfx.White, 1)
	y += gfx.CharH + 6
	drawIdent(c, x, y, &p.ed, p.sel == dIdent)
	t := p.target
	if t != nil {
		c.Text(x+50, y, t.Kind.String(), gfx.Cyan, 1)
		if t.Region != "" {
			c.TextR(r.Max.X-4, y, t.Region, gfx.Green, 1)
		}
	}
	y += gfx.CharH + 2
	// facility name and city: searchable (Spell'N'Find)
	for _, f := range []int{dFacility, dCity} {
		txt := ""
		if t != nil {
			txt = t.Name
			if f == dCity {
				txt = t.City
			}
		}
		if p.search.editing && p.sel == f {
			txt = string(p.search.text) + "_"
		}
		field(c, x, y, trunc(txt, 32), p.sel == f)
		y += gfx.CharH + 1
	}
	y += 3
	if t != nil {
		c.Text(x, y, geo.FormatLat(t.Pos.Lat), gfx.Green, 1)
		c.Text(x, y+gfx.CharH+1, geo.FormatLon(t.Pos.Lon), gfx.Green, 1)
		c.TextR(r.Max.X-60, y, "CRS", gfx.Cyan, 1)
		field(c, r.Max.X-50, y, fmtDeg(p.course(u)), p.sel == dCRS)
		_, dis := u.brgDis(t.Pos)
		c.TextR(r.Max.X-4, y+gfx.CharH+1, "DIS "+dis, gfx.Green, 1)
	}
	y += 2*gfx.CharH + 6
	c.Text(x, y, "FPL", gfx.Cyan, 1)
	fpl := "_____"
	if w := p.fplWpts(u); len(w) > 0 && p.fplIdx < len(w) {
		fpl = w[p.fplIdx].Ident
	}
	fplCol := gfx.Green
	if t != nil && planIndex(u, t) < 0 {
		fplCol = gfx.DimCyan // target off the plan: FPL field greyed (trainer)
	}
	if p.sel == dFPL {
		field(c, x+40, y, fpl, true)
	} else {
		c.Text(x+40, y, fpl, fplCol, 1)
	}
	c.Text(x+110, y, "NRST", gfx.Cyan, 1)
	nrst := "_____"
	if l := p.nrst(u); len(l) > p.nrstIdx {
		nrst = l[p.nrstIdx].W.Ident
	}
	field(c, x+150, y, nrst, p.sel == dNRST)
	y += gfx.CharH + 8
	field(c, r.Min.X+r.Dx()/2-gfx.TextW("Activate?", 1)/2, y, "Activate?", p.sel == dActivate)

	// FPL / NRST pop-up list
	if p.list != listNone {
		var names []string
		title, lx := "FPL", x+40
		if p.list == listFPL {
			for _, w := range p.fplWpts(u) {
				names = append(names, w.Ident)
			}
		} else {
			title, lx = "NEAREST", x+150
			for _, n := range p.nrst(u) {
				names = append(names, n.W.Ident)
			}
		}
		lh := gfx.CharH + 1
		vis := min(len(names), 5)
		top := clamp(p.listIdx-vis+1, 0, max(0, len(names)-vis))
		bw := 64
		box := image.Rect(lx-4, y-vis*lh-lh-4, lx-4+bw, y+2)
		if box.Max.X > r.Max.X-2 {
			box = box.Add(image.Pt(r.Max.X-2-box.Max.X, 0))
		}
		c.Fill(box, gfx.Blue)
		c.Rect(box, gfx.Cyan)
		c.Text(box.Min.X+4, box.Min.Y+2, title, gfx.Cyan, gfx.Small)
		for i := top; i < top+vis; i++ {
			ly := box.Min.Y + 2 + lh + (i-top)*lh
			if i == p.listIdx {
				c.TextOn(box.Min.X+4, ly, names[i], gfx.Blue, gfx.White, 1)
			} else {
				c.Text(box.Min.X+4, ly, names[i], gfx.White, 1)
			}
		}
	}
}

// ---- MSG ----

type msgPage struct{}

func (p *msgPage) title() string               { return "MESSAGES" }
func (p *msgPage) cursorOn(u *Unit) bool       { return false }
func (p *msgPage) turn(u *Unit, k Knob, n int) {}
func (p *msgPage) key(u *Unit, k Key) bool {
	if k == KeyCLR {
		u.msgs = nil
		u.msgSeen = 0
		u.closeOverlay()
		return true
	}
	return false
}

func (p *msgPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	x := r.Min.X + 4
	y := r.Min.Y + 2
	c.TextC(r.Min.X+r.Dx()/2, y, "MESSAGES", gfx.White, 1)
	y += gfx.CharH + 6
	if len(u.msgs) == 0 {
		c.Text(x, y, "No messages", gfx.Cyan, 1)
		return
	}
	for i := len(u.msgs) - 1; i >= 0 && y < r.Max.Y-gfx.CharH; i-- {
		c.Text(x, y, trunc(u.msgs[i], 32), gfx.Green, 1)
		y += gfx.CharH + 2
	}
}
