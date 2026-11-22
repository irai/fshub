package unit

import (
	"image"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
)

// ---- Active flight plan (FPL key) ----

type fplPage struct {
	sel int
	top int
	ed  identEdit
}

func (p *fplPage) title() string { return "FPL" }

func (p *fplPage) wpts(u *Unit) []*navdb.Waypoint {
	if fp := u.Nav.Plan(); fp != nil {
		return fp.Waypoints
	}
	return nil
}

func (p *fplPage) cursorOn(u *Unit) bool {
	p.ed = identEdit{}
	p.sel = 0
	if i := u.Nav.ActiveIndex(); i >= 0 {
		p.sel = i
	}
	return true
}

func (p *fplPage) turn(u *Unit, k Knob, n int) {
	if p.ed.editing {
		if k == RightInner {
			p.ed.turnChar(u, n)
		} else {
			p.ed.move(n)
		}
		return
	}
	if k == RightInner {
		// start entering a waypoint to insert before the highlighted row
		p.ed.begin("")
		p.ed.turnChar(u, n)
		return
	}
	p.sel = clamp(p.sel+n, 0, len(p.wpts(u)))
}

func (p *fplPage) selected(u *Unit) *navdb.Waypoint {
	w := p.wpts(u)
	if u.cursor && !p.ed.editing && p.sel < len(w) {
		return w[p.sel]
	}
	return nil
}

func (p *fplPage) key(u *Unit, k Key) bool {
	switch k {
	case KeyRightPush:
		p.ed.cancel()
		return true
	case KeyENT:
		if !p.ed.editing {
			return true
		}
		w := p.ed.resolve(u)
		p.ed = identEdit{} // next row starts blank
		if w == nil {
			u.msgs = append(u.msgs, "Waypoint not found")
			return true
		}
		u.Nav.InsertWaypoint(p.sel, w)
		p.sel++
		return true
	case KeyCLR:
		if p.ed.editing {
			p.ed.cancel()
			return true
		}
		w := p.wpts(u)
		if u.cursor && p.sel < len(w) {
			i := p.sel
			u.openMenu("Remove "+w[i].Ident+"?", confirmItems(func() { u.Nav.RemoveWaypoint(i) })...)
			return true
		}
		return false
	case KeyMENU:
		var items []menuItem
		w := p.wpts(u)
		if u.cursor && p.sel >= 1 && p.sel < len(w) {
			i := p.sel
			items = append(items, menuItem{label: "Activate Leg?", fn: func() { u.Nav.ActivateLeg(i) }})
		}
		if len(w) >= 2 {
			items = append(items, menuItem{label: "Invert Flight Plan?", fn: func() { u.Nav.InvertPlan() }})
		}
		if len(w) > 0 {
			items = append(items, menuItem{label: "Delete Flight Plan?", fn: func() {
				u.openMenu("Delete flight plan?", confirmItems(func() { u.Nav.DeletePlan(); p.sel = 0 })...)
			}})
		}
		if len(items) > 0 {
			u.openMenu("ACTIVE FLIGHT PLAN MENU", items...)
		}
		return true
	}
	return false
}

func (p *fplPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	x := r.Min.X + 4
	y := r.Min.Y + 2
	fp := u.Nav.Plan()
	c.TextC(r.Min.X+r.Dx()/2, y, "ACTIVE FLIGHT PLAN", gfx.White, 1)
	y += gfx.CharH + 1
	name := "_____ / _____"
	if fp != nil {
		name = fp.Name()
	}
	c.TextC(r.Min.X+r.Dx()/2, y, name, gfx.Cyan, 1)
	y += gfx.CharH + 3
	colDTK, colDIS := x+90, r.Max.X-4
	c.Text(x+14, y, "WAYPOINT", gfx.Cyan, 1)
	c.Text(colDTK, y, "DTK", gfx.Cyan, 1)
	c.TextR(colDIS, y, "DIS", gfx.Cyan, 1)
	y += gfx.CharH + 1
	c.HLine(r.Min.X, r.Max.X, y, gfx.Cyan)
	y += 3

	w := p.wpts(u)
	rowH := gfx.CharH + 3
	rows := (r.Max.Y - y) / rowH
	total := len(w) + 1
	if p.sel < p.top {
		p.top = p.sel
	}
	if p.sel >= p.top+rows {
		p.top = p.sel - rows + 1
	}
	active := u.Nav.ActiveIndex()
	for i := p.top; i < total && i < p.top+rows; i++ {
		ry := y + (i-p.top)*rowH
		sel := u.cursor && i == p.sel
		if sel && p.ed.editing {
			// the new waypoint is entered in place of the highlighted row;
			// it is inserted before that row on ENT
			drawIdent(c, x+14, ry, &p.ed, true)
			continue
		}
		if i == len(w) {
			field(c, x+14, ry, "_____", sel)
			continue
		}
		field(c, x+14, ry, w[i].Ident, sel)
		if i > 0 {
			dtk := geo.Bearing(w[i-1].Pos, w[i].Pos) - u.state.MagVar
			c.Text(colDTK, ry, fmtDeg(dtk), gfx.Green, 1)
			c.TextR(colDIS, ry, fmtNM(geo.Distance(w[i-1].Pos, w[i].Pos)), gfx.Green, 1)
		}
		// active leg: magenta arrow from the FROM row to the TO row
		if i == active && u.Nav.DirectTarget() == nil && i > 0 {
			ax := x + 4
			top := ry - rowH + gfx.CharH/2
			bot := ry + gfx.CharH/2
			c.VLine(ax, top, bot, gfx.Magenta)
			c.VLine(ax+1, top, bot, gfx.Magenta)
			c.HLine(ax, ax+7, top, gfx.Magenta)
			c.HLine(ax, ax+7, bot, gfx.Magenta)
			c.Line(ax+5, bot-3, ax+8, bot, gfx.Magenta)
			c.Line(ax+5, bot+3, ax+8, bot, gfx.Magenta)
		} else if i == active && u.Nav.DirectTarget() != nil {
			c.Text(x, ry, "D", gfx.Magenta, 1)
		}
	}
}

// ---- Direct-To ----

type directPage struct {
	ed      identEdit
	sel     int // 0 ident, 1 FPL list, 2 NRST list, 3 Activate?
	fplIdx  int
	nrstIdx int
	target  *navdb.Waypoint
}

// newDirectPage preselects the waypoint under the cursor on the current
// page, else the active waypoint.
func newDirectPage(u *Unit) *directPage {
	p := &directPage{}
	if s, ok := u.current().(selector); ok && u.cursor {
		p.target = s.selected(u)
	}
	if p.target == nil {
		p.target = u.sol.ToWaypoint
	}
	if p.target != nil {
		p.ed.text = p.target.Ident
	}
	return p
}

func (p *directPage) title() string { return "DIRECT TO" }

func (p *directPage) cursorOn(u *Unit) bool {
	p.sel = 0
	return true
}

func (p *directPage) turn(u *Unit, k Knob, n int) {
	if p.sel == 0 && (p.ed.editing || k == RightInner) {
		if k == RightInner {
			p.ed.turnChar(u, n)
			p.target = p.ed.match
		} else {
			p.ed.move(n)
		}
		return
	}
	if k == RightInner {
		switch p.sel {
		case 1:
			if w := p.fplWpts(u); len(w) > 0 {
				p.fplIdx = ((p.fplIdx+n)%len(w) + len(w)) % len(w)
				p.setTarget(w[p.fplIdx])
			}
		case 2:
			if l := u.nearest[navdb.Airport]; len(l) > 0 {
				m := len(l)
				if m > 9 {
					m = 9
				}
				p.nrstIdx = ((p.nrstIdx+n)%m + m) % m
				p.setTarget(l[p.nrstIdx].W)
			}
		}
		return
	}
	p.sel = clamp(p.sel+n, 0, 3)
}

func (p *directPage) setTarget(w *navdb.Waypoint) {
	p.target = w
	p.ed.text = w.Ident
	p.ed.cancel()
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
		if p.sel == 0 && p.ed.editing {
			p.target = p.ed.resolve(u)
			p.ed.cancel()
			if p.target == nil {
				return true
			}
			p.ed.text = p.target.Ident
		}
		if p.sel != 3 {
			if p.target != nil {
				p.sel = 3 // "Activate?" highlighted; ENT again activates
			}
			return true
		}
		if p.target != nil {
			u.Nav.DirectTo(p.target)
			u.sol = u.Nav.Update(u.state)
		}
		u.closeOverlay()
		return true
	case KeyCLR:
		if p.ed.editing {
			p.ed.cancel()
			if p.target != nil {
				p.ed.text = p.target.Ident
			}
			return true
		}
		u.closeOverlay()
		return true
	case KeyMENU:
		if u.Nav.DirectTarget() != nil {
			u.openMenu("DIRECT TO MENU", menuItem{label: "Cancel Direct-To NAV?", fn: func() {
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
	drawIdent(c, x, y, &p.ed, p.sel == 0)
	if t := p.target; t != nil {
		c.Text(x+50, y, t.Kind.String(), gfx.Cyan, 1)
		if t.Region != "" {
			c.TextR(r.Max.X-4, y, t.Region, gfx.Green, 1)
		}
		y += gfx.CharH + 2
		c.Text(x, y, trunc(t.Name, 32), gfx.Green, 1)
		y += gfx.CharH + 1
		c.Text(x, y, trunc(t.City, 32), gfx.Green, 1)
		y += gfx.CharH + 4
		c.Text(x, y, fmtLat(t.Pos.Lat), gfx.Green, 1)
		y += gfx.CharH + 1
		c.Text(x, y, fmtLon(t.Pos.Lon), gfx.Green, 1)
		brg, dis := u.brgDis(t.Pos)
		c.TextR(r.Max.X-4, y-gfx.CharH-1, "CRS "+brg, gfx.Green, 1)
		c.TextR(r.Max.X-4, y, "DIS "+dis, gfx.Green, 1)
	} else {
		y += 3*gfx.CharH + 6
		y += gfx.CharH + 1
	}
	y += gfx.CharH + 6
	c.Text(x, y, "FPL", gfx.Cyan, 1)
	fpl := "_____"
	if w := p.fplWpts(u); len(w) > 0 && p.fplIdx < len(w) {
		fpl = w[p.fplIdx].Ident
	}
	field(c, x+40, y, fpl, p.sel == 1)
	c.Text(x+110, y, "NRST", gfx.Cyan, 1)
	nrst := "_____"
	if l := u.nearest[navdb.Airport]; len(l) > p.nrstIdx {
		nrst = l[p.nrstIdx].W.Ident
	}
	field(c, x+150, y, nrst, p.sel == 2)
	y += gfx.CharH + 8
	field(c, r.Min.X+r.Dx()/2-gfx.TextW("Activate?", 1)/2, y, "Activate?", p.sel == 3)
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

// ---- not yet implemented ----

type todoPage struct{ name string }

func (p *todoPage) title() string               { return p.name }
func (p *todoPage) cursorOn(u *Unit) bool       { return false }
func (p *todoPage) turn(u *Unit, k Knob, n int) {}
func (p *todoPage) key(u *Unit, k Key) bool     { return false }
func (p *todoPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2-gfx.CharH, p.name, gfx.White, 1)
	c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2+4, "not implemented yet", gfx.Cyan, 1)
}
