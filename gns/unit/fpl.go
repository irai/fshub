package unit

import (
	"fmt"
	"github.com/irai/fshub/gns/geo"
	"image"
	"strings"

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
	g.idx = clamp(g.idx+n, 0, 1) // stops at either page, like the main groups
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
	sel    int // waypoint row; -1 is the comment line
	top    int
	ed     identEdit
	cmt    commentEdit
	fields *fieldEdit      // Change Fields? mode
	stored *nav.FlightPlan // nil: the active flight plan
	num    int             // catalog number when stored
	done   bool            // stored editor asked to return to the catalog
}

// commentChars are the characters of the plan comment line.
const commentChars = "ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789 /-"

// commentEdit edits the flight plan comment line: the trainer clears the
// line on the first turn of the small knob and spells it like an ident.
type commentEdit struct {
	text    []byte
	pos     int
	editing bool
}

func (e *commentEdit) turn(n int) {
	if !e.editing {
		e.text, e.pos, e.editing = nil, 0, true
	}
	i := -1 // a new position: the first clockwise click gives "A"
	if e.pos < len(e.text) {
		i = strings.IndexByte(commentChars, e.text[e.pos])
	} else {
		e.text = append(e.text, ' ')
		if n < 0 {
			i = len(commentChars)
		}
	}
	i = ((i+n)%len(commentChars) + len(commentChars)) % len(commentChars)
	e.text[e.pos] = commentChars[i]
}

func (e *commentEdit) move(n int) {
	e.pos = clamp(e.pos+n, 0, min(len(e.text), 19))
}

func (e *commentEdit) value() string { return strings.TrimSpace(string(e.text)) }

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

// cursorOn places the cursor as the trainer does: on the comment line of an
// empty plan, the first empty row of a one-waypoint plan, else the first
// waypoint.
func (p *fplPage) cursorOn(u *Unit) bool {
	p.ed = identEdit{}
	p.cmt = commentEdit{}
	switch n := len(p.wpts(u)); {
	case n == 0:
		p.sel = -1
	case n == 1:
		p.sel = 1
	default:
		p.sel = 0
	}
	return true
}

func (p *fplPage) turn(u *Unit, k Knob, n int) {
	if p.fields != nil {
		p.fieldTurn(u, k, n)
		return
	}
	if p.cmt.editing || (p.sel == -1 && k == RightInner) {
		if k == RightInner {
			p.cmt.turn(n)
		} else {
			p.cmt.move(n)
		}
		return
	}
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
	p.sel = clamp(p.sel+n, -1, len(p.wpts(u)))
}

func (p *fplPage) selected(u *Unit) *navdb.Waypoint {
	w := p.wpts(u)
	if u.cursor && !p.ed.editing && p.sel >= 0 && p.sel < len(w) {
		return w[p.sel]
	}
	return nil
}

func (p *fplPage) key(u *Unit, k Key) bool {
	if p.fields != nil {
		return p.fieldKey(u, k)
	}
	if p.cmt.editing {
		switch k {
		case KeyENT:
			fp := p.plan(u)
			if fp == nil {
				fp = &nav.FlightPlan{}
				u.Nav.SetPlan(fp)
			}
			fp.Comment = p.cmt.value()
			if p.stored != nil {
				u.saveCatalog()
			}
			p.cmt = commentEdit{}
		case KeyCLR:
			p.cmt = commentEdit{}
		case KeyRightPush:
			p.cmt = commentEdit{}
			return false
		}
		return true
	}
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
		if u.cursor && p.sel >= 0 && p.sel < len(w) {
			i := p.sel
			u.openConfirm("REMOVE WAYPOINT", []string{w[i].Ident}, func() { p.remove(u, i) })
			return true
		}
		return false
	case KeyMENU:
		u.openMenu(pageMenu, p.menu(u)...)
		return true
	}
	return false
}

// activateLeg asks "Fly Leg FROM -> TO" for plan waypoint i and, on
// Activate, makes that leg active and returns to the page under the FPL
// page (trainer).
func activateLeg(u *Unit, i int) {
	w := u.Nav.Plan().Waypoints
	u.openActivateLeg(w[i-1].Ident, w[i].Ident, func() {
		u.Nav.ActivateLeg(i)
		u.recompute()
		u.closeOverlay()
	})
}

// menu is the trainer's Active Flight Plan PAGE MENU: the full list in its
// order, with options that do not apply (or that this unit does not model)
// greyed rather than hidden.
func (p *fplPage) menu(u *Unit) []menuItem {
	w := p.wpts(u)
	if p.stored != nil {
		return []menuItem{{label: "Activate Flight Plan?", disabled: len(w) < 2, fn: func() {
			u.Nav.ActivatePlan(p.stored.Clone())
		}}}
	}
	fp := u.Nav.Plan()
	i := p.sel
	items := []menuItem{
		{label: "Activate Leg?", disabled: !u.cursor || i < 1 || i >= len(w), fn: func() { activateLeg(u, i) }},
		{label: "Crossfill?", disabled: true},
	}
	items = append(items, u.efbMenuItems()...)
	items = append(items, []menuItem{
		{label: "Copy Flight Plan?", disabled: len(w) == 0, fn: func() {
			n := u.freeSlot()
			if n == 0 {
				u.msgs = append(u.msgs, "Flight plan catalog full")
				return
			}
			u.openConfirm("COPY FLIGHT PLAN", []string{fmt.Sprintf("Copy to flight plan %02d", n)}, func() {
				u.storePlan(fp.WithoutProcedures().WithoutUserLegs())
			})
		}},
		{label: "Invert Flight Plan?", disabled: len(w) == 0, fn: func() { u.Nav.InvertPlan() }},
		{label: "Delete Flight Plan?", disabled: len(w) == 0, fn: func() {
			u.openConfirm("DELETE FLIGHT PLAN", []string{"Delete all waypoints in", "flight plan."}, func() {
				u.Nav.DeletePlan()
				p.sel = 0
				u.cursor = false
			})
		}},
	}...)
	kinds := []navdb.ProcKind{navdb.Approach, navdb.Arrival, navdb.Departure}
	for _, k := range kinds {
		k := k
		items = append(items, menuItem{label: "Select " + k.String() + "?", fn: func() {
			u.setOverlay(newProcPage(u, k, true))
		}})
	}
	for _, k := range kinds {
		k := k
		ref := fp.Procedure(k)
		items = append(items, menuItem{label: "Remove " + k.String() + "?", disabled: ref == nil, fn: func() {
			u.openConfirm("REMOVE "+strings.ToUpper(k.String()), []string{ref.Name()}, func() { u.Nav.RemoveProcedure(k) })
		}})
	}
	items = append(items,
		menuItem{label: "Closest Point of FPL?", disabled: len(w) < 2, fn: func() {
			u.setOverlay(newClosestPage())
		}},
		menuItem{label: "Parallel Track?", disabled: !u.Nav.PTKAllowed() && u.Nav.ParallelTrack() == 0, fn: func() {
			u.setOverlay(newPTKPage(u))
		}},
	)
	items = append(items,
		menuItem{label: "Change Fields?", fn: func() {
			p.fields = &fieldEdit{}
			u.cursor = true
		}},
		menuItem{label: "Restore Defaults?", fn: func() { u.fplFields = defaultFPLFields }},
	)
	return items
}

// freeSlot is the first empty catalog number (1..19), or 0.
func (u *Unit) freeSlot() int {
	for i := range u.catalog {
		if u.catalog[i] == nil {
			return i + 1
		}
	}
	return 0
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
	// the header shows the plan comment, except during a direct-to a
	// waypoint that is not in the plan ("D> YHOX", trainer)
	offPlan := p.stored == nil && u.Nav.DirectTarget() != nil && u.Nav.ActiveIndex() < 0
	switch {
	case p.cmt.editing:
		s := string(p.cmt.text)
		c.Text(x+30, y, s, gfx.Green, 1)
		cx := x + 30 + gfx.TextW(s[:min(p.cmt.pos, len(s))], 1)
		ch := " "
		if p.cmt.pos < len(s) {
			ch = s[p.cmt.pos : p.cmt.pos+1]
		}
		c.TextOn(cx, y, ch, gfx.Black, gfx.Green, 1)
	case offPlan:
		c.Text(x+30, y, "D> "+u.Nav.DirectTarget().Ident, gfx.Magenta, 1)
	default:
		field(c, x+30, y, planName(fp), u.cursor && p.sel == -1 && p.fields == nil)
	}
	y += gfx.CharH + 3
	// three data columns, right-aligned (Change Fields?)
	cols := [3]int{r.Min.X + 150, r.Min.X + 202, r.Max.X - 4}
	c.Text(x+14, y, "WAYPOINT", gfx.Cyan, 1)
	for ci, f := range u.fplFields {
		if p.fields != nil && p.fields.col == ci {
			tw := gfx.TextW(f.String(), 1)
			c.TextOn(cols[ci]-tw, y, f.String(), gfx.Black, gfx.Green, 1)
			continue
		}
		c.TextR(cols[ci], y, f.String(), gfx.Cyan, 1)
	}
	y += gfx.CharH + 1
	c.HLine(r.Min.X, r.Max.X, y, gfx.Cyan)
	y += 3

	w := p.wpts(u)
	rowH := gfx.CharH + 3
	rows := (r.Max.Y - y) / rowH
	list := fplRows(fp, len(w))
	selRow := 0
	for ri, row := range list {
		if row.wi == p.sel {
			selRow = ri
		}
	}
	if selRow < p.top {
		p.top = selRow
	}
	if selRow >= p.top+rows {
		p.top = selRow - rows + 1
	}
	active := -1
	if p.stored == nil {
		active = u.Nav.ActiveIndex()
	}
	data := u.fplData(fp, p.stored != nil)
	for ri := p.top; ri < len(list) && ri < p.top+rows; ri++ {
		row := list[ri]
		i := row.wi
		ry := y + (ri-p.top)*rowH
		if row.hdr != "" {
			c.Text(x+4, ry, row.hdr, gfx.Cyan, 1)
			continue
		}
		sel := u.cursor && i == p.sel && !p.ed.editing && p.fields == nil
		if i == len(w) {
			field(c, x+14, ry, "_____", sel)
			continue
		}
		label := w[i].Ident
		if p.stored == nil && u.Nav.PTKLeg(i) {
			label += "-P" // guide: "-P" for each leg while a parallel track is active
		}
		field(c, x+14, ry, label, sel)
		if tag := fixTag(fp.Leg(w[i])); tag != "" {
			c.Text(x+16+gfx.TextW(label, 1), ry+2, tag, gfx.Magenta, gfx.Tiny)
		}
		// Trainer: legs already flown (and every row during a direct-to off
		// the plan) show blanks; the active row shows the course being flown
		// and the distance from the aircraft; later rows the legs (fplData).
		for ci, f := range u.fplFields {
			if v := u.fplValue(f, fp, data, i); v != "" {
				c.TextR(cols[ci], ry, v, gfx.Green, 1)
			}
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
	if p.fields != nil && p.fields.list {
		drawFieldList(c, r, p.fields)
	}
}

// planName is the FPL page comment line as the trainer shows it: first and
// last waypoint, the first blank while the plan has one waypoint, and the
// approach airport as the last once an approach is loaded.
func planName(fp *nav.FlightPlan) string {
	if fp != nil && fp.Comment != "" {
		return fp.Comment
	}
	if fp == nil || len(fp.Waypoints) == 0 {
		return "_____ / _____"
	}
	w := fp.Waypoints
	first, last := w[0].Ident, ""
	if len(w) == 1 {
		first = "_____"
	}
	if ref := fp.Procedure(navdb.Approach); ref != nil && ref.Proc != nil && ref.Proc.Airport != nil {
		last = ref.Proc.Airport.Ident
	} else {
		for i := len(w) - 1; i >= 0; i-- {
			if fp.Leg(w[i]) == nil {
				last = w[i].Ident
				break
			}
		}
		if last == "" {
			last = w[len(w)-1].Ident
		}
	}
	return first + " / " + last
}

// fplRow is one line of the flight plan list: a section title ("Enroute",
// "Approach RNAV 11C") or waypoint wi (len(waypoints) is the empty row).
type fplRow struct {
	hdr string
	wi  int
}

// fplRows lays out the plan as the trainer does: once a procedure is loaded
// each part gets a cyan title row; the missed approach stays under its
// approach.
func fplRows(fp *nav.FlightPlan, n int) []fplRow {
	var w []*navdb.Waypoint
	if fp != nil {
		w = fp.Waypoints
	}
	titled := false
	for _, x := range w {
		if l := fp.Leg(x); l != nil && l.Proc != nil {
			titled = true
			break
		}
	}
	var rows []fplRow
	last := ""
	for i, x := range w {
		if titled {
			hdr := "Enroute"
			if l := fp.Leg(x); l != nil && l.Proc != nil {
				switch l.Seg {
				case nav.SegDeparture:
					hdr = "Departure " + l.Proc.Name
				case nav.SegArrival:
					hdr = "Arrival " + l.Proc.Name
				default:
					hdr = "Approach " + l.Proc.Name
				}
			}
			if hdr != last {
				rows = append(rows, fplRow{hdr: hdr, wi: -1})
				last = hdr
			}
		}
		rows = append(rows, fplRow{wi: i})
	}
	return append(rows, fplRow{wi: n})
}

// fixTag is the small magenta role tag after an approach fix: IA, FA, MA.
func fixTag(l *nav.PlanLeg) string {
	if l == nil || (l.Seg != nav.SegApproach) {
		return ""
	}
	switch {
	case l.FAF || l.Src.FAF():
		return "FA"
	case l.MAP || l.Src.MAP():
		return "MA"
	case l.Src.IAF():
		return "IA"
	}
	return ""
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
		if found := u.DB.Find(ed.text, u.Nav.LookupRef()); len(found) > 0 {
			w = found[0]
		}
	}
	// a partial airport shows its name once the simulator has answered
	if full := u.DB.CompleteKnown(w, u.Procs); full != w {
		if ed.match == w {
			ed.match = full
		}
		w = full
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
		c.Text(x, y, geo.FormatLat(w.Pos.Lat), gfx.Green, 1)
		y += gfx.CharH + 1
		c.Text(x, y, geo.FormatLon(w.Pos.Lon), gfx.Green, 1)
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
	if p.edit.sel < 0 {
		p.edit.sel = 0 // a new plan starts on the departure waypoint (pilot guide)
	}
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
		u.openMenu(pageMenu, p.menu(u)...)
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
