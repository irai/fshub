package unit

import (
	"image"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
)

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
