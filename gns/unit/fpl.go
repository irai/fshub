package unit

import (
	"fmt"
	"image"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// catalogSize is the number of stored flight plans (01..19; 00 is the active plan).
const catalogSize = 19

// pager is implemented by overlays with several pages (FPL group): the small
// right knob, with the cursor off, steps between them.
type pager interface {
	page(u *Unit, n int)
}

// ---- FPL group: active flight plan + catalog ----

type fplGroup struct {
	active  *fplPage
	catalog *catalogPage
	idx     int
}

func newFPLGroup() *fplGroup {
	return &fplGroup{active: &fplPage{}, catalog: &catalogPage{}}
}

func (g *fplGroup) cur() page {
	if g.idx == 1 {
		return g.catalog
	}
	return g.active
}

func (g *fplGroup) page(u *Unit, n int) {
	if g.catalog.edit != nil {
		return
	}
	g.idx = ((g.idx+n)%2 + 2) % 2
}

func (g *fplGroup) title() string               { return "FPL" }
func (g *fplGroup) key(u *Unit, k Key) bool     { return g.cur().key(u, k) }
func (g *fplGroup) turn(u *Unit, k Knob, n int) { g.cur().turn(u, k, n) }
func (g *fplGroup) cursorOn(u *Unit) bool       { return g.cur().cursorOn(u) }
func (g *fplGroup) selected(u *Unit) *navdb.Waypoint {
	if s, ok := g.cur().(selector); ok {
		return s.selected(u)
	}
	return nil
}
func (g *fplGroup) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) { g.cur().draw(u, c, r) }

// pageDots reports the FPL group page indicator.
func (g *fplGroup) pageDots() (int, int) { return 2, g.idx }

// ---- flight plan editor (active plan, or a stored plan) ----

type fplPage struct {
	sel    int
	top    int
	ed     identEdit
	stored *nav.FlightPlan // nil: the active flight plan
	num    int             // catalog number when stored
	done   bool            // stored editor asked to return to the catalog
}

func (p *fplPage) title() string { return "FPL" }

func (p *fplPage) plan(u *Unit) *nav.FlightPlan {
	if p.stored != nil {
		return p.stored
	}
	return u.Nav.Plan()
}

func (p *fplPage) wpts(u *Unit) []*navdb.Waypoint {
	if fp := p.plan(u); fp != nil {
		return fp.Waypoints
	}
	return nil
}

func (p *fplPage) insert(u *Unit, i int, w *navdb.Waypoint) {
	if p.stored != nil {
		p.stored.Insert(i, w)
		u.saveCatalog()
		return
	}
	u.Nav.InsertWaypoint(i, w)
}

func (p *fplPage) remove(u *Unit, i int) {
	if p.stored != nil {
		p.stored.Remove(i)
		u.saveCatalog()
		return
	}
	u.Nav.RemoveWaypoint(i)
}

// cursorOn puts the cursor on the first empty row, as the trainer does.
func (p *fplPage) cursorOn(u *Unit) bool {
	p.ed = identEdit{}
	p.sel = len(p.wpts(u))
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
		// open the WAYPOINT INFORMATION pop-up to insert before the highlighted row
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
		if p.stored != nil {
			p.done = true // small right knob returns to the catalog
		}
		return true
	case KeyENT:
		if !p.ed.editing {
			return true
		}
		w := p.ed.resolve(u)
		p.ed = identEdit{}
		if w == nil {
			u.msgs = append(u.msgs, "Waypoint not found")
			return true
		}
		p.insert(u, p.sel, w)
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
			u.openMenu("Remove "+w[i].Ident+"?", confirmItems(func() { p.remove(u, i) })...)
			return true
		}
		return false
	case KeyMENU:
		u.openMenu(p.menuTitle(), p.menu(u)...)
		return true
	}
	return false
}

func (p *fplPage) menuTitle() string {
	if p.stored != nil {
		return fmt.Sprintf("FLIGHT PLAN %02d MENU", p.num)
	}
	return "ACTIVE FLIGHT PLAN MENU"
}

func (p *fplPage) menu(u *Unit) []menuItem {
	var items []menuItem
	w := p.wpts(u)
	if p.stored == nil {
		if u.cursor && p.sel >= 1 && p.sel < len(w) {
			i := p.sel
			items = append(items, menuItem{label: "Activate Leg?", fn: func() { u.Nav.ActivateLeg(i) }})
		}
		if len(w) >= 2 {
			items = append(items, menuItem{label: "Invert Flight Plan?", fn: func() { u.Nav.InvertPlan() }})
			items = append(items, menuItem{label: "Store Flight Plan?", fn: func() {
				if n := u.storePlan(u.Nav.Plan().WithoutProcedures()); n > 0 {
					u.msgs = append(u.msgs, fmt.Sprintf("Stored as flight plan %02d", n))
				} else {
					u.msgs = append(u.msgs, "Flight plan catalog full")
				}
			}})
		}
		// Procedures (pilot guide section 4: Select/Remove Approach, Arrival,
		// Departure).
		for _, k := range []navdb.ProcKind{navdb.Approach, navdb.Arrival, navdb.Departure} {
			k := k
			items = append(items, menuItem{label: "Select " + k.String() + "?", fn: func() {
				u.setOverlay(newProcPage(u, k, true))
			}})
		}
		fp := u.Nav.Plan()
		for _, k := range []navdb.ProcKind{navdb.Approach, navdb.Arrival, navdb.Departure} {
			k := k
			if ref := fp.Procedure(k); ref != nil {
				items = append(items, menuItem{label: "Remove " + k.String() + "?", fn: func() {
					u.openMenu("Remove "+ref.Name()+"?", confirmItems(func() { u.Nav.RemoveProcedure(k) })...)
				}})
			}
		}
		if len(w) > 0 {
			items = append(items, menuItem{label: "Delete Flight Plan?", fn: func() {
				u.openMenu("Delete flight plan?", confirmItems(func() { u.Nav.DeletePlan(); p.sel = 0 })...)
			}})
		}
		return items
	}
	if len(w) >= 2 {
		items = append(items, menuItem{label: "Activate Flight Plan?", fn: func() {
			u.Nav.ActivatePlan(p.stored.Clone())
		}})
	}
	return items
}

func (p *fplPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	x := r.Min.X + 4
	y := r.Min.Y + 2
	fp := p.plan(u)
	num := 0
	title := "ACTIVE FLIGHT PLAN"
	if p.stored != nil {
		num, title = p.num, "FLIGHT PLAN"
	}
	c.TextC(r.Min.X+r.Dx()/2, y, title, gfx.White, 1)
	y += gfx.CharH + 1
	c.Rect(image.Rect(x-2, y-1, x+gfx.TextW("00", 1)+3, y+gfx.CharH+1), gfx.Cyan)
	c.Text(x, y, fmt.Sprintf("%02d", num), gfx.Green, 1)
	name := "_____ / _____"
	if fp != nil && len(fp.Waypoints) > 0 {
		name = fp.Name()
	}
	if s := u.sol; p.stored == nil && s.DirectTo {
		name = "D> " + s.ToIdent
	}
	c.Text(x+30, y, name, gfx.Green, 1)
	y += gfx.CharH + 3
	colDTK, colDIS := x+100, r.Max.X-4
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
	active := -1
	if p.stored == nil {
		active = u.Nav.ActiveIndex()
	}
	for i := p.top; i < total && i < p.top+rows; i++ {
		ry := y + (i-p.top)*rowH
		sel := u.cursor && i == p.sel && !p.ed.editing
		if i == len(w) {
			field(c, x+14, ry, "_____", sel)
			continue
		}
		field(c, x+14, ry, w[i].Ident, sel)
		if l := fp.Leg(w[i]); l != nil && l.IsHold() {
			c.Text(colDTK, ry, "hold", gfx.Green, 1)
		} else if i > 0 {
			dtk := geo.Bearing(w[i-1].Pos, w[i].Pos) - u.state.MagVar
			c.Text(colDTK, ry, fmtDeg(dtk), gfx.Green, 1)
			c.TextR(colDIS, ry, fmtNM(geo.Distance(w[i-1].Pos, w[i].Pos)), gfx.Green, 1)
		}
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
	if p.ed.editing {
		u.drawWaypointPopup(c, r, "WAYPOINT INFORMATION", &p.ed, "PRESS ENT TO ACCEPT")
	}
}

// drawWaypointPopup draws the boxed waypoint entry window used by the FPL
// page (trainer: WAYPOINT INFORMATION, IDENT/FACILITY & CITY, POSITION).
func (u *Unit) drawWaypointPopup(c *gfx.Canvas, r image.Rectangle, title string, ed *identEdit, hint string) {
	box := image.Rect(r.Min.X+8, r.Min.Y+24, r.Max.X-8, r.Max.Y-6)
	c.Fill(box, gfx.Black)
	c.Rect(box, gfx.Cyan)
	x := box.Min.X + 6
	y := box.Min.Y + 3
	c.TextC(box.Min.X+box.Dx()/2, y, title, gfx.White, 1)
	y += gfx.CharH + 4
	c.Text(x, y, "IDENT, FACILITY & CITY", gfx.Cyan, 1)
	y += gfx.CharH + 2
	drawIdent(c, x, y, ed, true)
	w := ed.match
	if w == nil || w.Ident != ed.text {
		w = nil
		if found := u.DB.Find(ed.text, u.state.Pos); len(found) > 0 {
			w = found[0]
		}
	}
	if w != nil {
		c.Text(x+50, y, w.Kind.String(), gfx.Cyan, 1)
		c.TextR(box.Max.X-6, y, w.Region, gfx.Green, 1)
		y += gfx.CharH + 1
		c.Text(x, y, trunc(w.Name, 30), gfx.Green, 1)
		y += gfx.CharH + 1
		c.Text(x, y, trunc(w.City, 30), gfx.Green, 1)
		y += gfx.CharH + 4
		c.Text(x, y, "POSITION", gfx.Cyan, 1)
		y += gfx.CharH + 1
		c.Text(x, y, fmtLat(w.Pos.Lat), gfx.Green, 1)
		y += gfx.CharH + 1
		c.Text(x, y, fmtLon(w.Pos.Lon), gfx.Green, 1)
	}
	c.TextR(box.Max.X-6, box.Max.Y-gfx.CharH-3, hint, gfx.Cyan, 1)
}

// ---- flight plan catalog ----

type catalogPage struct {
	sel  int
	top  int
	edit *fplPage
}

func (p *catalogPage) title() string { return "FPL CATALOG" }

func (p *catalogPage) cursorOn(u *Unit) bool {
	if p.edit != nil {
		return p.edit.cursorOn(u)
	}
	return true
}

func (p *catalogPage) turn(u *Unit, k Knob, n int) {
	if p.edit != nil {
		p.edit.turn(u, k, n)
		return
	}
	p.sel = clamp(p.sel+n, 0, catalogSize-1)
}

func (p *catalogPage) selected(u *Unit) *navdb.Waypoint {
	if p.edit != nil {
		return p.edit.selected(u)
	}
	return nil
}

func (p *catalogPage) openEditor(u *Unit, slot int) {
	if u.catalog[slot] == nil {
		u.catalog[slot] = &nav.FlightPlan{}
	}
	p.sel = slot
	p.edit = &fplPage{stored: u.catalog[slot], num: slot + 1}
	u.cursor = p.edit.cursorOn(u)
}

func (p *catalogPage) key(u *Unit, k Key) bool {
	if p.edit != nil {
		handled := p.edit.key(u, k)
		if p.edit.done {
			// drop empty plans when leaving the editor
			if fp := u.catalog[p.edit.num-1]; fp != nil && len(fp.Waypoints) == 0 {
				u.catalog[p.edit.num-1] = nil
			}
			p.edit = nil
			u.saveCatalog()
		}
		return handled
	}
	switch k {
	case KeyENT:
		if u.cursor {
			p.openEditor(u, p.sel)
		}
		return true
	case KeyMENU:
		u.openMenu("FLIGHT PLAN CATALOG MENU", p.menu(u)...)
		return true
	}
	return false
}

func (p *catalogPage) menu(u *Unit) []menuItem {
	var items []menuItem
	slot := p.sel
	fp := u.catalog[slot]
	if u.cursor && fp != nil && len(fp.Waypoints) >= 2 {
		items = append(items,
			menuItem{label: "Activate Flight Plan?", fn: func() { u.Nav.ActivatePlan(fp.Clone()) }},
			menuItem{label: "Invert & Activate FPL?", fn: func() {
				c := fp.Clone()
				c.Invert()
				u.Nav.ActivatePlan(c)
			}},
		)
	}
	items = append(items, menuItem{label: "Create New Flight Plan?", fn: func() {
		for i := range u.catalog {
			if u.catalog[i] == nil {
				p.openEditor(u, i)
				return
			}
		}
		u.msgs = append(u.msgs, "Flight plan catalog full")
	}})
	if u.cursor && fp != nil {
		items = append(items,
			menuItem{label: "Copy Flight Plan?", fn: func() {
				if n := u.storePlan(fp.Clone()); n == 0 {
					u.msgs = append(u.msgs, "Flight plan catalog full")
				}
			}},
			menuItem{label: "Delete Flight Plan?", fn: func() {
				u.openMenu(fmt.Sprintf("Delete flight plan %02d?", slot+1), confirmItems(func() {
					u.catalog[slot] = nil
					u.saveCatalog()
				})...)
			}},
		)
	}
	return items
}

func (p *catalogPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	if p.edit != nil {
		p.edit.draw(u, c, r)
		return
	}
	x := r.Min.X + 4
	y := r.Min.Y + 2
	c.TextC(r.Min.X+r.Dx()/2, y, "FLIGHT PLAN CATALOG", gfx.White, 1)
	y += gfx.CharH + 4
	c.Text(x, y, "ROUTE", gfx.Cyan, 1)
	y += gfx.CharH + 1
	c.HLine(r.Min.X, r.Max.X, y, gfx.Cyan)
	y += 3
	rowH := gfx.CharH + 2
	rows := (r.Max.Y - y) / rowH
	if p.sel < p.top {
		p.top = p.sel
	}
	if p.sel >= p.top+rows {
		p.top = p.sel - rows + 1
	}
	for i := p.top; i < catalogSize && i < p.top+rows; i++ {
		ry := y + (i-p.top)*rowH
		c.Text(x, ry, fmt.Sprintf("%02d", i+1), gfx.Cyan, 1)
		name := "_____ / _____"
		if fp := u.catalog[i]; fp != nil && len(fp.Waypoints) > 0 {
			name = fp.Name()
		}
		field(c, x+24, ry, name, u.cursor && i == p.sel)
	}
}

// storePlan saves fp in the first empty catalog slot; returns its number (1..19) or 0.
func (u *Unit) storePlan(fp *nav.FlightPlan) int {
	for i := range u.catalog {
		if u.catalog[i] == nil {
			u.catalog[i] = fp
			u.saveCatalog()
			return i + 1
		}
	}
	return 0
}
