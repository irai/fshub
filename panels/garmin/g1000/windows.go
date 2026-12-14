package g1000

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/garmin/efis"
)

// winKind is a window: on the PFD the windows open in the lower right
// corner (PG 5.1); on the MFD Direct-To and the procedures open over the
// page.
type winKind int

// The windows.
const (
	winNone winKind = iota
	winDirect
	winFPL
	winProc
	winProcLoad
	winNrst
	winTmrRef
	winAlerts
	winPage // an MFD page's own cursor
)

// Procedure kinds, as the softkeys name them.
const (
	procDep = navdb.Departure
	procArr = navdb.Arrival
	procApr = navdb.Approach
)

// window is an open window's state, or an MFD page's cursor.
type window struct {
	kind   winKind
	cursor bool
	row    int
	top    int // first row shown

	ent     *entry            // an identifier being spelled
	list    []*navdb.Waypoint // the waypoint submenu (small knob turned left)
	listSel int

	// Direct-To
	wpt    *navdb.Waypoint
	crs    float64 // magnetic
	crsSet bool

	pl *procLoad
}

// is reports whether w is a window of kind k.
func (w *window) is(k winKind) bool { return w != nil && w.kind == k }

// toggleWindow opens a window, or closes it when it is open (the softkeys
// and bezel keys that open windows close them too, PG 1.6). Called with
// the lock held.
func (u *Unit) toggleWindow(k winKind) {
	if u.win.is(k) {
		u.win = nil
		return
	}
	u.openWindow(k)
}

// openWindow opens window k. Called with the lock held.
func (u *Unit) openWindow(k winKind) {
	w := &window{kind: k, cursor: true}
	switch k {
	case winDirect:
		w.wpt = u.dctDefault()
		w.crs = u.dctCourse(w.wpt)
	case winFPL:
		w.row = u.activeRow()
	case winProc:
		w.row = 3 // SELECT APPROACH
		if u.Nav.ApproachLoaded() && !u.Nav.ApproachActive() {
			w.row = 1 // ACTIVATE APPROACH (PG 5.8)
		}
	case winAlerts:
		u.alertNew = false
	}
	u.win = w
}

// winRect is where window k is drawn.
func (u *Unit) winRect(k winKind) image.Rectangle {
	if u.role == PFD {
		if k == winProcLoad {
			return image.Rect(pfdWin.Min.X, pfdWin.Min.Y-150, pfdWin.Max.X, pfdWin.Max.Y)
		}
		return pfdWin
	}
	switch k {
	case winProcLoad:
		return image.Rect(mfdArea.Min.X+8, mfdArea.Min.Y+30, mfdArea.Min.X+380, mfdArea.Max.Y-52)
	case winProc:
		return image.Rect(mfdArea.Max.X-380, mfdArea.Min.Y+40, mfdArea.Max.X-8, mfdArea.Min.Y+330)
	}
	return image.Rect(mfdArea.Max.X-300, mfdArea.Max.Y-340, mfdArea.Max.X-8, mfdArea.Max.Y-52)
}

// winKnob turns an FMS knob in window w. Called with the lock held.
func (u *Unit) winKnob(w *window, inner bool, n int) {
	if w.list != nil {
		w.listSel = max(0, min(len(w.list)-1, w.listSel+n))
		return
	}
	if w.ent != nil {
		if inner {
			w.ent.small(n)
		} else {
			w.ent.large(n)
		}
		return
	}
	switch w.kind {
	case winDirect:
		u.dctKnob(w, inner, n)
	case winFPL:
		u.fplKnob(w, inner, n)
	case winProc:
		w.row = max(0, min(5, w.row+n))
	case winProcLoad:
		u.plKnob(w, inner, n)
	case winNrst:
		w.row = max(0, min(len(u.nearest.List(navdb.Airport))-1, w.row+n))
	case winTmrRef:
		u.tmrKnob(w, inner, n)
	case winAlerts:
		w.top = max(0, min(len(u.alerts)-1, w.top+n))
	case winPage:
		u.pageKnob(w, inner, n)
	}
}

// winKey handles ENT, CLR, FMS_PUSH and MENU in window w. Called with the
// lock held.
func (u *Unit) winKey(w *window, name string) {
	if w.list != nil || w.ent != nil {
		switch name {
		case "ENT":
			var pick *navdb.Waypoint
			if w.list != nil {
				pick = w.list[w.listSel]
			} else {
				pick = w.ent.find(u.DB, u.state.Pos)
			}
			w.list, w.ent = nil, nil
			if pick != nil {
				u.accept(w, pick)
			}
		case "CLR", "FMS_PUSH":
			w.list, w.ent = nil, nil // the entry is cancelled; the field is as before
		case "MENU":
			u.openMenu("", nil)
		}
		return
	}
	switch w.kind {
	case winDirect:
		u.dctKey(w, name)
	case winFPL:
		u.fplKey(w, name)
	case winProc:
		u.procKey(w, name)
	case winProcLoad:
		u.plKey(w, name)
	case winNrst:
		u.nrstKey(w, name)
	case winTmrRef:
		u.tmrKey(w, name)
	case winAlerts:
		if name == "CLR" {
			u.win = nil
		} else if name == "MENU" {
			u.openMenu("", nil)
		}
	case winPage:
		u.pageKey(w, name)
	}
}

// accept takes a waypoint spelled or picked from the submenu.
func (u *Unit) accept(w *window, pick *navdb.Waypoint) {
	switch w.kind {
	case winDirect:
		w.wpt, w.crsSet = pick, false
		w.crs = u.dctCourse(pick)
		w.row = 2 // ACTIVATE? (PG 5.5)
	case winFPL:
		u.fplInsert(w, pick)
	case winProcLoad:
		u.plAirport(w, pick)
	case winPage:
		u.pageAccept(w, pick)
	}
}

// submenu is the waypoint submenu (PG 5.5, Figure 5-53): the flight
// plan's waypoints, then the nearest airports.
func (u *Unit) submenu() []*navdb.Waypoint {
	var out []*navdb.Waypoint
	seen := map[*navdb.Waypoint]bool{}
	if fp := u.Nav.Plan(); fp != nil {
		for _, w := range fp.Waypoints {
			if !seen[w] && w.Kind != navdb.User {
				out = append(out, w)
				seen[w] = true
			}
		}
	}
	for _, n := range u.nearest.List(navdb.Airport) {
		if !seen[n.W] {
			out = append(out, n.W)
			seen[n.W] = true
		}
	}
	return out
}

// startEntry starts spelling a waypoint (small knob right) or opens the
// waypoint submenu (small knob left), PG 5.5.
func (u *Unit) startEntry(w *window, n int, kinds ...navdb.Kind) {
	if n < 0 {
		if l := u.submenu(); len(l) > 0 {
			w.list, w.listSel = l, 0
			return
		}
	}
	w.ent = newEntry(n, kinds...)
}

// ---- Direct-To (PG 5.5) ----

// dctDefault is the Direct-To window's waypoint: the one under the cursor
// on a page or in a window, else the active flight plan waypoint (PG
// 5.5). Called with the lock held.
func (u *Unit) dctDefault() *navdb.Waypoint {
	if w := u.win; w != nil {
		switch w.kind {
		case winFPL:
			if r := u.fplRows(); w.cursor && w.row < len(r) && r[w.row].w != nil {
				return r[w.row].w
			}
		case winNrst:
			if l := u.nearest.List(navdb.Airport); w.row < len(l) {
				return l[w.row].W
			}
		}
	}
	if u.role == MFD {
		if w := u.pageWpt(); w != nil {
			return w
		}
	}
	if t := u.Nav.DirectTarget(); t != nil {
		return t
	}
	return u.sol.ToWaypoint
}

// dctCourse is the direct course to w from here, magnetic.
func (u *Unit) dctCourse(w *navdb.Waypoint) float64 {
	if w == nil || !u.state.Valid {
		return 0
	}
	return geo.Norm360(round(geo.Bearing(u.state.Pos, w.Pos) - u.state.MagVar))
}

func (u *Unit) dctKnob(w *window, inner bool, n int) {
	if !inner {
		w.row = max(0, min(2, w.row+n))
		return
	}
	switch w.row {
	case 0:
		u.startEntry(w, n)
	case 1:
		if w.wpt != nil { // a manual course (PG 5.5)
			w.crs, w.crsSet = geo.Norm360(round(w.crs)+float64(n)), true
		}
	}
}

func (u *Unit) dctKey(w *window, name string) {
	switch name {
	case "ENT":
		if w.wpt == nil {
			return
		}
		if w.row < 2 {
			w.row = 2
			return
		}
		u.directTo(w.wpt, w.crs, w.crsSet)
		u.win = nil
	case "CLR":
		u.win = nil
	case "FMS_PUSH":
		w.cursor = !w.cursor
	case "MENU":
		u.openMenu("", []menuItem{
			{label: "Cancel Direct-To NAV", off: u.Nav.DirectTarget() == nil, act: func(u *Unit) {
				u.Nav.CancelDirect()
				u.win = nil
			}},
			{label: "Clear Vertical Constraints", off: true},
		})
	}
}

// directTo activates a direct-to (PG 5.5), on a manual course when the
// pilot set one.
func (u *Unit) directTo(w *navdb.Waypoint, crsMag float64, manual bool) {
	if manual {
		u.Nav.DirectToCourse(w, geo.Norm360(crsMag+u.state.MagVar))
	} else {
		u.Nav.DirectTo(w)
	}
	if u.set.obsActive {
		u.set.obsActive = false
	}
	u.recompute()
}

func (u *Unit) drawDirect(c *gfx.Canvas, w *window, r image.Rectangle) {
	box(c, r, "DIRECT TO")
	x, y := r.Min.X+12, r.Min.Y+26
	lh := gfx.LineH(fMid) + 4
	var shown *navdb.Waypoint
	switch {
	case w.ent != nil:
		shown = w.ent.find(u.DB, u.state.Pos)
		w.ent.draw(c, x, y, shown, fMid)
	case w.wpt != nil:
		shown = w.wpt
		field(c, x, y, w.wpt.Ident, efis.Cyan, fMid, w.cursor && w.row == 0)
	default:
		field(c, x, y, "_____", efis.Cyan, fMid, w.cursor && w.row == 0)
	}
	if shown != nil {
		c.TextR(r.Max.X-10, y+4, kindName(shown.Kind), efis.White, fSmall)
		y += lh
		c.Text(x, y, trunc(shown.Name, 26), efis.White, fBody)
		y += gfx.LineH(fBody) + 2
		c.Text(x, y, trunc(shown.City, 26), efis.White, fBody)
	} else {
		y += lh + gfx.LineH(fBody) + 2
	}
	y += gfx.LineH(fBody) + 8
	brg, dis := "___°", "__._NM"
	if shown != nil && u.state.Valid {
		brg = efis.Deg3(geo.Bearing(u.state.Pos, shown.Pos) - u.state.MagVar)
		dis = fmtNM(geo.Distance(u.state.Pos, shown.Pos))
	}
	c.Text(x, y, "BRG", efis.White, fBody)
	c.Text(x+40, y, brg, efis.Cyan, fBody)
	c.Text(x+120, y, "DIS", efis.White, fBody)
	c.Text(x+160, y, dis, efis.Cyan, fBody)
	y += gfx.LineH(fBody) + 6
	c.Text(x, y, "CRS", efis.White, fBody)
	crs := "___°"
	if shown != nil {
		crs = efis.Deg3(w.crs)
		if w.ent != nil {
			crs = efis.Deg3(u.dctCourse(shown))
		}
	}
	field(c, x+40, y, crs, efis.Cyan, fBody, w.cursor && w.row == 1 && w.ent == nil)
	y += gfx.LineH(fBody) + 6
	c.Text(x, y, "VNV", efis.White, fBody)
	c.Text(x+40, y, "_____FT", greyText, fBody)
	y = r.Max.Y - gfx.LineH(fMid) - 10
	act := "ACTIVATE?"
	field(c, r.Min.X+(r.Dx()-gfx.TextW(act, fMid))/2, y, act, efis.White, fMid, w.cursor && w.row == 2 && w.ent == nil && w.list == nil)
	if w.list != nil {
		drawList(c, w, r)
	}
}

// drawList draws the waypoint submenu over a window.
func drawList(c *gfx.Canvas, w *window, r image.Rectangle) {
	lr := image.Rect(r.Min.X+20, r.Min.Y+50, r.Max.X-20, r.Max.Y-20)
	box(c, lr, "WAYPOINTS")
	lh := gfx.LineH(fBody) + 3
	n := (lr.Dy() - 30) / lh
	top := max(0, w.listSel-n+1)
	for i := top; i < len(w.list) && i < top+n; i++ {
		field(c, lr.Min.X+10, lr.Min.Y+24+(i-top)*lh, w.list[i].Ident, efis.Cyan, fBody, i == w.listSel)
	}
}

// ---- Flight plan (PG 5.6) ----

// fplRow is a line of the active flight plan: a procedure header, a
// waypoint, or the empty line where waypoints are added.
type fplRow struct {
	hdr  string
	kind navdb.ProcKind
	idx  int // plan index; for the empty line, where a waypoint goes
	w    *navdb.Waypoint
}

// fplRows lists the active flight plan as the window and page show it.
// Called with the lock held.
func (u *Unit) fplRows() []fplRow {
	fp := u.Nav.Plan()
	if fp == nil {
		return []fplRow{{idx: 0}}
	}
	var rows []fplRow
	var last *navdb.Procedure
	blank := -1
	for i, w := range fp.Waypoints {
		var p *navdb.Procedure
		if l := fp.Leg(w); l != nil {
			p = l.Proc
		}
		if p != nil && (p.Kind == navdb.Arrival || p.Kind == navdb.Approach) && blank < 0 {
			blank = i
			rows = append(rows, fplRow{idx: i})
		}
		if p != nil && p != last {
			name := p.Name
			if ref := fp.Procedure(p.Kind); ref != nil {
				name = ref.Name()
			}
			rows = append(rows, fplRow{hdr: procTitle(p.Kind) + " - " + name, kind: p.Kind, idx: -1})
		}
		last = p
		rows = append(rows, fplRow{idx: i, w: w})
	}
	if blank < 0 {
		rows = append(rows, fplRow{idx: len(fp.Waypoints)})
	}
	return rows
}

// procTitle is a procedure header's first word (PG 5.8).
func procTitle(k navdb.ProcKind) string {
	switch k {
	case navdb.Departure:
		return "Departure"
	case navdb.Arrival:
		return "Arrival"
	}
	return "Approach"
}

// activeRow is the row of the active TO waypoint, else 0.
func (u *Unit) activeRow() int {
	ai := u.Nav.ActiveIndex()
	for i, r := range u.fplRows() {
		if r.w != nil && r.idx == ai {
			return i
		}
	}
	return 0
}

func (u *Unit) fplKnob(w *window, inner bool, n int) {
	if !w.cursor {
		if u.role == MFD {
			u.pageSelect(inner, n)
		}
		return
	}
	rows := u.fplRows()
	if !inner {
		w.row = max(0, min(len(rows)-1, w.row+n))
		return
	}
	if w.row < len(rows) && rows[w.row].hdr == "" {
		u.startEntry(w, n)
	}
}

// fplInsert adds w before the waypoint under the cursor, or at the end of
// the en route part on the empty line (PG 5.6).
func (u *Unit) fplInsert(win *window, w *navdb.Waypoint) {
	rows := u.fplRows()
	if win.row >= len(rows) {
		return
	}
	if fp := u.Nav.Plan(); fp != nil && len(fp.Waypoints) >= 99 {
		u.addAlert("Flight plan is full. Remove unnecessary waypoints.")
		return
	}
	at := rows[win.row].idx
	if at < 0 {
		return
	}
	first := u.Nav.Plan() == nil || len(u.Nav.Plan().Waypoints) < 2
	u.Nav.InsertWaypoint(at, w)
	if first && len(u.Nav.Plan().Waypoints) == 2 {
		u.Nav.ActivatePlan(u.Nav.Plan()) // a new plan is the active plan (PG 5.6)
	}
	win.row++ // the cursor stays on the line it was on
	u.recompute()
}

func (u *Unit) fplKey(w *window, name string) {
	rows := u.fplRows()
	var cur fplRow
	if w.row < len(rows) {
		cur = rows[w.row]
	}
	switch name {
	case "FMS_PUSH":
		w.cursor = !w.cursor
		if w.cursor {
			w.row = u.activeRow()
		}
	case "CLR":
		switch {
		case !w.cursor && u.role == PFD:
			u.win = nil
		case cur.w != nil:
			idx := cur.idx
			u.confirm("", []string{"Remove " + cur.w.Ident + "?"}, func() { u.Nav.RemoveWaypoint(idx) })
		case cur.hdr != "":
			k := cur.kind
			u.confirm("", []string{"Remove " + cur.hdr + "?"}, func() { u.Nav.RemoveProcedure(k) })
		case u.role == PFD:
			u.win = nil
		}
	case "ENT":
		if w.cursor && cur.w != nil && w.row+1 < len(rows) {
			w.row++
		}
	case "MENU":
		u.fplMenu(w, cur)
	}
}

// fplMenu is the active flight plan's page menu (PG 5.6, 5.8).
func (u *Unit) fplMenu(w *window, cur fplRow) {
	fp := u.Nav.Plan()
	has := fp != nil && len(fp.Waypoints) > 0
	items := []menuItem{
		{label: "Activate Leg", off: cur.w == nil || cur.idx < 1, act: func(u *Unit) { u.activateLeg(cur.idx) }},
		{label: "Load Airway", off: true},
		{label: "Invert Flight Plan", off: !has, act: func(u *Unit) {
			u.confirm("", []string{"Invert flight plan?"}, func() { u.Nav.InvertPlan() })
		}},
		{label: "Delete Flight Plan", off: !has, act: func(u *Unit) {
			u.confirm("", []string{"Delete all waypoints in flight plan?"}, func() { u.Nav.DeletePlan() })
		}},
		{label: "Store Flight Plan", off: !has, act: func(u *Unit) { u.storeActive() }},
	}
	for _, k := range []navdb.ProcKind{navdb.Departure, navdb.Arrival, navdb.Approach} {
		k := k
		items = append(items, menuItem{label: "Remove " + procTitle(k), off: !has || fp.Procedure(k) == nil, act: func(u *Unit) {
			u.confirm("", []string{"Remove " + procTitle(k) + "?"}, func() { u.Nav.RemoveProcedure(k) })
		}})
	}
	items = append(items, menuItem{label: "Parallel Track", off: true}, menuItem{label: "Closest Point of FPL", off: true})
	u.openMenu("", items)
}

// activateLeg asks, then makes the leg to plan waypoint i active (PG 5.6,
// Activating a Flight Plan Leg).
func (u *Unit) activateLeg(i int) {
	fp := u.Nav.Plan()
	if fp == nil || i < 1 || i >= len(fp.Waypoints) {
		return
	}
	from, to := fp.Waypoints[i-1].Ident, fp.Waypoints[i].Ident
	u.confirm("", []string{"Activate " + from + " -> " + to + "?"}, func() {
		u.Nav.ActivateLeg(i)
	})
}

// fplActivateLeg is the ACT LEG softkey: the leg to the waypoint under the
// cursor of the active flight plan page.
func (u *Unit) fplActivateLeg() {
	w := u.pageWindow()
	if w == nil || !w.cursor {
		return
	}
	if rows := u.fplRows(); w.row < len(rows) && rows[w.row].w != nil {
		u.activateLeg(rows[w.row].idx)
	}
}

// drawFPL draws the active flight plan as a list in r: the window on the
// PFD, the page's list on the MFD.
func (u *Unit) drawFPL(c *gfx.Canvas, w *window, r image.Rectangle, wide bool) {
	fp := u.Nav.Plan()
	title := "ACTIVE FLIGHT PLAN"
	box(c, r, title)
	x, y := r.Min.X+8, r.Min.Y+24
	name := ""
	if fp != nil && len(fp.Waypoints) > 0 {
		name = fp.Name()
	}
	c.Text(x, y, trunc(name, 30), efis.White, fBody)
	y += gfx.LineH(fBody) + 4
	colDTK, colDIS, colALT := r.Max.X-150, r.Max.X-70, r.Max.X-10
	if !wide {
		colALT = 0
	} else {
		colDTK, colDIS, colALT = r.Max.X-240, r.Max.X-150, r.Max.X-10
	}
	c.Text(x, y, "", efis.White, fSmall)
	c.TextR(colDTK, y, "DTK", efis.White, fSmall)
	c.TextR(colDIS, y, "DIS", efis.White, fSmall)
	if colALT > 0 {
		c.TextR(colALT, y, "CUM", efis.White, fSmall)
	}
	y += gfx.LineH(fSmall) + 2
	c.HLine(r.Min.X+4, r.Max.X-4, y, barLine)
	y += 3
	rows := u.fplRows()
	lh := gfx.LineH(fBody) + 4
	n := max(1, (r.Max.Y-y-6)/lh)
	if w.row < w.top {
		w.top = w.row
	}
	if w.row >= w.top+n {
		w.top = w.row - n + 1
	}
	ai := u.Nav.ActiveIndex()
	direct := u.Nav.DirectTarget()
	cum := 0.0
	for i, row := range rows {
		if row.w != nil && row.idx > 0 && fp != nil {
			cum += fp.LegDistance(row.idx)
		}
		if i < w.top || i >= w.top+n {
			continue
		}
		cursor := w.cursor && i == w.row
		switch {
		case row.hdr != "":
			field(c, x, y, trunc(row.hdr, 34), efis.White, fBody, cursor)
		case row.w == nil:
			if w.ent != nil && cursor {
				w.ent.draw(c, x+14, y, w.ent.find(u.DB, u.state.Pos), fBody)
			} else {
				field(c, x+14, y, "_____", efis.Cyan, fBody, cursor)
			}
		default:
			col := color.Color(efis.White)
			active := direct == nil && row.idx == ai && ai > 0
			if active || (direct != nil && row.w == direct) {
				col = efis.Magenta
			}
			if w.ent != nil && cursor {
				w.ent.draw(c, x+14, y, w.ent.find(u.DB, u.state.Pos), fBody)
			} else {
				field(c, x+14, y, row.w.Ident, col, fBody, cursor)
			}
			if active {
				drawActiveArrow(c, x+2, y, rows, i, ai, fp)
			}
			if row.idx > 0 && fp != nil {
				prev := fp.Waypoints[row.idx-1]
				dtk := geo.Bearing(prev.Pos, row.w.Pos) - magVarOf(row.w, u.state.MagVar)
				c.TextR(colDTK, y, efis.Deg3(dtk), col, fBody)
				c.TextR(colDIS, y, fmtNM(fp.LegDistance(row.idx)), col, fBody)
				if colALT > 0 {
					c.TextR(colALT, y, fmtNM(cum), col, fBody)
				}
			}
		}
		y += lh
	}
	if w.list != nil {
		drawList(c, w, r)
	}
}

// drawActiveArrow draws the magenta active leg arrow left of the list
// (PG 5.6, Figure 5-56): from the FROM waypoint down to the TO.
func drawActiveArrow(c *gfx.Canvas, x, y int, rows []fplRow, i, ai int, fp *nav.FlightPlan) {
	lh := gfx.LineH(fBody) + 4
	up := 0
	for j := i - 1; j >= 0; j-- {
		up++
		if rows[j].w != nil {
			break
		}
	}
	top := y - up*lh + lh/2
	mid := y + lh/2 - 2
	c.ThickLine(x+6, top, x, top, 2, efis.Magenta)
	c.ThickLine(x, top, x, mid, 2, efis.Magenta)
	c.ThickLine(x, mid, x+8, mid, 2, efis.Magenta)
	efis.Tri(c, float64(x+12), float64(mid), float64(x+6), float64(mid-5), float64(x+6), float64(mid+5), efis.Magenta)
}

// ---- Procedures (PG 5.8) ----

// procItems are the Procedures window's lines (PG 5.8).
var procItems = []string{"ACTIVATE VECTOR-TO-FINAL", "ACTIVATE APPROACH", "ACTIVATE MISSED APPROACH",
	"SELECT APPROACH", "SELECT ARRIVAL", "SELECT DEPARTURE"}

// procItemOff reports a Procedures window line that does nothing now.
func (u *Unit) procItemOff(i int) bool {
	switch i {
	case 0:
		return !u.Nav.ApproachLoaded() || u.Nav.VTF()
	case 1:
		return !u.Nav.ApproachLoaded() || u.Nav.ApproachActive()
	case 2:
		return !u.Nav.ApproachActive() || u.missedIndex() < 0
	}
	return false
}

// missedIndex is the plan index of the missed approach's first waypoint,
// or -1.
func (u *Unit) missedIndex() int {
	fp := u.Nav.Plan()
	if fp == nil {
		return -1
	}
	for i, w := range fp.Waypoints {
		if l := fp.Leg(w); l != nil && l.Seg == nav.SegMissed {
			return i
		}
	}
	return -1
}

func (u *Unit) procKey(w *window, name string) {
	switch name {
	case "ENT":
		if u.procItemOff(w.row) {
			return
		}
		switch w.row {
		case 0:
			u.Nav.ActivateVTF()
			u.win = nil
		case 1:
			u.Nav.ActivateApproach()
			u.win = nil
		case 2:
			if i := u.missedIndex(); i > 0 {
				u.Nav.ActivateLeg(i) // sequences to the missed approach (PG 5.8)
			}
			u.win = nil
		case 3:
			u.openProcLoad(navdb.Approach, nil)
		case 4:
			u.openProcLoad(navdb.Arrival, nil)
		case 5:
			u.openProcLoad(navdb.Departure, nil)
		}
		u.recompute()
	case "CLR", "FMS_PUSH":
		u.win = nil
	case "MENU":
		u.openMenu("", nil)
	}
}

func (u *Unit) drawProc(c *gfx.Canvas, w *window, r image.Rectangle) {
	box(c, r, "PROCEDURES")
	x, y := r.Min.X+10, r.Min.Y+26
	lh := gfx.LineH(fBody) + 6
	for i, s := range procItems {
		col := color.Color(efis.White)
		if u.procItemOff(i) {
			col = greyText
		}
		if r.Dx() < 300 {
			s = shortProc(s)
		}
		field(c, x, y, s, col, fBody, w.cursor && i == w.row)
		y += lh
	}
	y += 4
	c.Text(x, y, "LOADED PROCEDURES", titleCol, fSmall)
	y += gfx.LineH(fSmall) + 2
	if fp := u.Nav.Plan(); fp != nil {
		for _, k := range []navdb.ProcKind{navdb.Departure, navdb.Arrival, navdb.Approach} {
			if ref := fp.Procedure(k); ref != nil && y < r.Max.Y-gfx.LineH(fSmall) {
				c.Text(x, y, trunc(ref.Name(), 32), efis.Cyan, fSmall)
				y += gfx.LineH(fSmall) + 2
			}
		}
	}
}

// shortProc shortens a Procedures window line for the PFD's window.
func shortProc(s string) string {
	switch s {
	case "ACTIVATE VECTOR-TO-FINAL":
		return "ACTV VECTOR-TO-FINAL"
	case "ACTIVATE MISSED APPROACH":
		return "ACTV MISSED APPR"
	}
	return s
}

// procLoad is the procedure loading page (PG 5.8, Figure 5-98): the
// airport, the procedure, its transition and runway, the minimums, then
// LOAD? or ACTIVATE?.
type procLoad struct {
	kind  navdb.ProcKind
	apt   *navdb.Waypoint
	procs []*navdb.Procedure
	pi    int
	trans []string
	ti    int
	rwys  []string
	ri    int
	field int // index into fields()
	act   int // 0 LOAD?, 1 ACTIVATE?
	minOn bool
	minFt float64
}

// Procedure loading fields.
const (
	plAirport = "APT"
	plProc    = "PROC"
	plTrans   = "TRANS"
	plRunway  = "RWY"
	plMins    = "MINS"
	plMinFt   = "MINFT"
	plAction  = "ACT"
)

// fields lists the loading page's fields in cursor order.
func (p *procLoad) fields() []string {
	f := []string{plAirport, plProc}
	switch p.kind {
	case navdb.Departure:
		f = append(f, plRunway, plTrans)
	case navdb.Arrival:
		f = append(f, plTrans, plRunway)
	default:
		f = append(f, plTrans, plMins)
		if p.minOn {
			f = append(f, plMinFt)
		}
	}
	return append(f, plAction)
}

func (p *procLoad) cur() string {
	f := p.fields()
	return f[max(0, min(len(f)-1, p.field))]
}

func (p *procLoad) proc() *navdb.Procedure {
	if p.pi < len(p.procs) {
		return p.procs[p.pi]
	}
	return nil
}

// openProcLoad opens the loading page for kind at apt, or at the airport
// the flight plan suggests (nav.Engine.ProcAirport). Called with the lock
// held.
func (u *Unit) openProcLoad(kind navdb.ProcKind, apt *navdb.Waypoint) {
	if apt == nil {
		apt = u.Nav.ProcAirport(kind, u.nearest.First(navdb.Airport))
	}
	w := &window{kind: winProcLoad, cursor: true, pl: &procLoad{kind: kind, minFt: u.set.minFt}}
	u.win = w
	u.plAirport(w, apt)
}

// procFromPage is the DP, STAR and APR softkeys: the loading page for the
// airport on the page.
func (u *Unit) procFromPage(kind navdb.ProcKind) {
	apt := u.pageWpt()
	if apt == nil || apt.Kind != navdb.Airport {
		apt = nil
	}
	u.openProcLoad(kind, apt)
}

// plAirport sets the loading page's airport and lists its procedures.
func (u *Unit) plAirport(w *window, apt *navdb.Waypoint) {
	p := w.pl
	p.apt, p.procs, p.pi = apt, nil, 0
	if apt != nil && u.Procs != nil {
		if a := u.Procs.Airport(apt.Ident); a != nil {
			p.procs = a.List(p.kind)
		}
	}
	u.plProcChanged(p)
	p.field = 1
	if apt == nil {
		p.field = 0
	}
}

func (u *Unit) plProcChanged(p *procLoad) {
	p.trans, p.rwys, p.ti, p.ri = nil, nil, 0, 0
	if pr := p.proc(); pr != nil {
		p.trans = pr.TransitionNames()
		p.rwys = pr.RunwayNames()
	}
}

func (u *Unit) plKnob(w *window, inner bool, n int) {
	p := w.pl
	if !inner {
		p.field = max(0, min(len(p.fields())-1, p.field+n))
		return
	}
	switch p.cur() {
	case plAirport:
		w.ent = newEntry(n, navdb.Airport)
	case plProc:
		if len(p.procs) > 0 {
			p.pi = (p.pi + n%len(p.procs) + len(p.procs)) % len(p.procs)
			u.plProcChanged(p)
		}
	case plTrans:
		if len(p.trans) > 0 {
			p.ti = (p.ti + n%len(p.trans) + len(p.trans)) % len(p.trans)
		}
	case plRunway:
		if len(p.rwys) > 0 {
			p.ri = (p.ri + n%len(p.rwys) + len(p.rwys)) % len(p.rwys)
		}
	case plMins:
		p.minOn = !p.minOn
	case plMinFt:
		p.minFt = max(0, min(16000, p.minFt+10*float64(n)))
	case plAction:
		if p.kind == navdb.Approach {
			p.act = (p.act + 1) % 2
		}
	}
}

func (u *Unit) plKey(w *window, name string) {
	p := w.pl
	switch name {
	case "ENT":
		if p.cur() != plAction {
			if p.cur() == plProc && p.proc() == nil {
				return
			}
			p.field++
			return
		}
		u.plLoad(p, p.act == 1)
	case "CLR":
		u.win = nil
	case "FMS_PUSH":
		w.cursor = !w.cursor
	case "MENU":
		u.openMenu("", []menuItem{
			{label: "Load & Activate Approach", off: p.kind != navdb.Approach || p.proc() == nil, act: func(u *Unit) { u.plLoad(p, true) }},
		})
	}
}

// plLoad loads the procedure into the active flight plan, and activates
// an approach when asked (PG 5.8). A transition of VECTORS activates
// vectors to final.
func (u *Unit) plLoad(p *procLoad, activate bool) {
	pr := p.proc()
	if pr == nil {
		return
	}
	ref := nav.ProcRef{Proc: pr}
	if p.ti < len(p.trans) {
		ref.Trans = p.trans[p.ti]
	}
	if p.ri < len(p.rwys) {
		ref.Runway = p.rwys[p.ri]
	}
	if err := u.Nav.LoadProcedure(ref); err != nil {
		u.addAlert("Unable to load " + procTitle(p.kind) + ": " + err.Error())
		return
	}
	if p.kind == navdb.Approach {
		if !pr.GPS() {
			u.addAlert("NOT APPROVED FOR GPS")
		}
		u.set.minOn, u.set.minFt = p.minOn, p.minFt
		if activate {
			if ref.Trans == navdb.VectorsOption {
				u.Nav.ActivateVTF()
			} else {
				u.Nav.ActivateApproach()
			}
		}
	}
	u.win = nil
	u.recompute()
}

func (u *Unit) drawProcLoad(c *gfx.Canvas, w *window, r image.Rectangle) {
	p := w.pl
	title := map[navdb.ProcKind]string{navdb.Departure: "DEPARTURE LOADING", navdb.Arrival: "ARRIVAL LOADING", navdb.Approach: "APPROACH LOADING"}[p.kind]
	box(c, r, title)
	x, y := r.Min.X+10, r.Min.Y+26
	lh := gfx.LineH(fBody) + 4
	cur := p.cur()
	on := func(f string) bool { return w.cursor && cur == f && w.ent == nil }
	label := func(s string) {
		c.Text(x, y, s, titleCol, fSmall)
		y += gfx.LineH(fSmall) + 1
	}
	label("AIRPORT")
	if w.ent != nil {
		w.ent.draw(c, x+8, y, w.ent.find(u.DB, u.state.Pos), fBody)
	} else {
		id := "_____"
		if p.apt != nil {
			id = p.apt.Ident
		}
		field(c, x+8, y, id, efis.Cyan, fBody, on(plAirport))
		if p.apt != nil {
			c.Text(x+80, y, trunc(p.apt.Name, 22), efis.White, fBody)
		}
	}
	y += lh
	label(map[navdb.ProcKind]string{navdb.Departure: "DEPARTURE", navdb.Arrival: "ARRIVAL", navdb.Approach: "APPROACH"}[p.kind])
	switch pr := p.proc(); {
	case pr != nil:
		s := pr.Name
		if p.kind == navdb.Approach && pr.GPS() {
			s += "  GPS"
		}
		field(c, x+8, y, s, efis.Cyan, fBody, on(plProc))
	case p.apt != nil:
		c.Text(x+8, y, "NONE", efis.White, fBody)
	}
	y += lh
	// the procedure list, as the page shows it under the selection
	if on(plProc) && len(p.procs) > 1 {
		for i, pr := range p.procs {
			if y > r.Max.Y-6*lh {
				break
			}
			col := color.Color(efis.White)
			if i == p.pi {
				col = efis.Cyan
			}
			c.Text(x+20, y, pr.Name, col, fSmall)
			y += gfx.LineH(fSmall) + 1
		}
	}
	for _, f := range p.fields()[2:] {
		switch f {
		case plTrans:
			label("TRANSITION")
			s := "NONE"
			if p.ti < len(p.trans) {
				s = p.trans[p.ti]
			}
			field(c, x+8, y, s, efis.Cyan, fBody, on(plTrans))
			y += lh
		case plRunway:
			label("RUNWAY")
			s := "ALL"
			if p.ri < len(p.rwys) {
				s = p.rwys[p.ri]
			}
			field(c, x+8, y, s, efis.Cyan, fBody, on(plRunway))
			y += lh
		case plMins:
			label("MINIMUMS")
			s := "OFF"
			if p.minOn {
				s = "BARO"
			}
			field(c, x+8, y, s, efis.Cyan, fBody, on(plMins))
			if p.minOn {
				field(c, x+80, y, strconv.Itoa(int(p.minFt))+"FT", efis.Cyan, fBody, on(plMinFt))
			}
			y += lh
		}
	}
	y = max(y+6, r.Max.Y-gfx.LineH(fMid)-12)
	if p.kind == navdb.Approach {
		field(c, x+8, y, "LOAD?", efis.White, fMid, on(plAction) && p.act == 0)
		fieldR(c, r.Max.X-12, y, "ACTIVATE?", efis.White, fMid, on(plAction) && p.act == 1)
	} else {
		field(c, x+8, y, "LOAD?", efis.White, fMid, on(plAction))
	}
}

// ---- Nearest airports (PG 5.3; the PFD's NRST window) ----

func (u *Unit) nrstKey(w *window, name string) {
	l := u.nearest.List(navdb.Airport)
	switch name {
	case "ENT":
		// loads the airport's first frequency into the COM standby
		if w.row < len(l) && len(l[w.row].W.Freqs) > 0 {
			u.tuneStandby(int(math.Round(l[w.row].W.Freqs[0].MHz * 1000)))
		}
	case "CLR":
		u.win = nil
	case "FMS_PUSH":
		w.cursor = !w.cursor
	case "MENU":
		u.openMenu("", nil)
	}
}

func (u *Unit) drawNrst(c *gfx.Canvas, w *window, r image.Rectangle) {
	box(c, r, "NEAREST AIRPORTS")
	x, y := r.Min.X+8, r.Min.Y+26
	l := u.nearest.List(navdb.Airport)
	if len(l) == 0 {
		c.TextC(r.Min.X+r.Dx()/2, y+40, "NONE WITHIN 200NM", efis.White, fBody)
		return
	}
	row := gfx.LineH(fBody) + gfx.LineH(fSmall) + 6
	n := max(1, (r.Max.Y-y-4)/row)
	top := max(0, w.row-n+1)
	for i := top; i < len(l) && i < top+n; i++ {
		a := l[i]
		field(c, x, y, a.W.Ident, efis.Cyan, fBody, w.cursor && i == w.row)
		c.TextR(x+150, y, efis.Deg3(a.BrgTrue-u.state.MagVar), efis.White, fBody)
		c.TextR(r.Max.X-8, y, fmtNM(a.DistNM), efis.White, fBody)
		y += gfx.LineH(fBody) + 1
		f := ""
		if len(a.W.Freqs) > 0 {
			f = a.W.Freqs[0].Type + " " + strconv.FormatFloat(a.W.Freqs[0].MHz, 'f', 3, 64)
		}
		c.Text(x+10, y, f, efis.White, fSmall)
		if rw := longestRunway(a.W); rw > 0 {
			c.TextR(r.Max.X-8, y, strconv.Itoa(rw)+"FT", efis.White, fSmall)
		}
		y += gfx.LineH(fSmall) + 5
	}
}

// longestRunway is an airport's longest runway in feet.
func longestRunway(w *navdb.Waypoint) int {
	m := 0
	for _, r := range w.Runways {
		m = max(m, r.LengthFt)
	}
	return m
}

// ---- Timer and references (PG 2.1) ----

// tmrRows are the TMR/REF window's lines.
const (
	tmrTime = iota
	tmrDir
	tmrStart
	tmrGlide
	tmrVr
	tmrVx
	tmrVy
	tmrMins
	tmrMinFt
	tmrRows
)

func (u *Unit) tmrKnob(w *window, inner bool, n int) {
	if !inner {
		w.row = max(0, min(tmrRows-1, w.row+n))
		return
	}
	s := &u.set
	switch w.row {
	case tmrTime:
		if !s.timerOn { // the count-down's start, in minutes
			s.timerSet = max(0, s.timerSet+time.Duration(n)*time.Minute)
			s.timerAcc = 0
		}
	case tmrDir:
		s.timerUp = !s.timerUp
	case tmrGlide, tmrVr, tmrVx, tmrVy:
		i := w.row - tmrGlide
		s.vref[i] = !s.vref[i]
	case tmrMins:
		s.minOn = !s.minOn
	case tmrMinFt:
		s.minFt = max(0, min(16000, s.minFt+10*float64(n)))
	}
}

func (u *Unit) tmrKey(w *window, name string) {
	s := &u.set
	switch name {
	case "ENT":
		if w.row == tmrStart {
			now := u.now()
			switch {
			case s.timerOn: // STOP?
				s.timerAcc += now.Sub(s.timerAt)
				s.timerOn = false
			case s.timerAcc > 0: // RESET?
				s.timerAcc = 0
			default: // START?
				s.timerAt, s.timerOn = now, true
			}
			return
		}
		w.row = min(tmrRows-1, w.row+1)
	case "CLR":
		u.win = nil
	case "FMS_PUSH":
		w.cursor = !w.cursor
	case "MENU":
		u.openMenu("", []menuItem{
			{label: "All References On", act: func(u *Unit) { u.set.vref = [4]bool{true, true, true, true} }},
			{label: "All References Off", act: func(u *Unit) { u.set.vref = [4]bool{} }},
		})
	}
}

// startLabel is the timer command field: START?, STOP? or RESET? (PG
// 2.1).
func (s *settings) startLabel() string {
	switch {
	case s.timerOn:
		return "STOP?"
	case s.timerAcc > 0:
		return "RESET?"
	}
	return "START?"
}

func (u *Unit) drawTmrRef(c *gfx.Canvas, w *window, r image.Rectangle, st *state) {
	box(c, r, "REFERENCES")
	s := &u.set
	x, y := r.Min.X+10, r.Min.Y+26
	lh := gfx.LineH(fBody) + 4
	on := func(i int) bool { return w.cursor && w.row == i }
	c.Text(x, y, "TIMER", efis.White, fBody)
	field(c, x+70, y, fmtTimer(s.timer(u.now())), efis.Cyan, fBody, on(tmrTime))
	dir := "DN"
	if s.timerUp {
		dir = "UP"
	}
	field(c, x+160, y, dir, efis.Cyan, fBody, on(tmrDir))
	y += lh
	field(c, x+70, y, s.startLabel(), efis.White, fBody, on(tmrStart))
	y += lh + 4
	names := []string{"GLIDE", "Vr", "Vx", "Vy"}
	vals := []float64{st.profile.Glide, st.profile.VR, st.profile.VX, st.profile.VY}
	for i := range names {
		c.Text(x, y, names[i], efis.White, fBody)
		c.TextR(x+130, y, efis.Itoa(vals[i], 1)+"KT", efis.Cyan, fBody)
		v := "OFF"
		if s.vref[i] {
			v = "ON"
		}
		field(c, x+160, y, v, efis.Cyan, fBody, on(tmrGlide+i))
		y += lh
	}
	y += 4
	c.Text(x, y, "MINIMUMS", efis.White, fBody)
	m := "OFF"
	if s.minOn {
		m = "BARO"
	}
	field(c, x+110, y, m, efis.Cyan, fBody, on(tmrMins))
	y += lh
	field(c, x+110, y, strconv.Itoa(int(s.minFt))+"FT", efis.Cyan, fBody, on(tmrMinFt))
}

// fmtTimer formats the timer as HH:MM:SS.
func fmtTimer(d time.Duration) string {
	t := int(d / time.Second)
	return two(t/3600) + ":" + two(t/60%60) + ":" + two(t%60)
}

func two(v int) string {
	if v < 10 {
		return "0" + strconv.Itoa(v)
	}
	return strconv.Itoa(v)
}

// ---- Alerts (PG 2.3) ----

func (u *Unit) drawAlerts(c *gfx.Canvas, w *window, r image.Rectangle) {
	box(c, r, "ALERTS")
	x, y := r.Min.X+8, r.Min.Y+26
	if len(u.alerts) == 0 {
		c.TextC(r.Min.X+r.Dx()/2, y+40, "NO ALERTS", efis.White, fBody)
		return
	}
	lh := gfx.LineH(fSmall) + 4
	for i := w.top; i < len(u.alerts) && y < r.Max.Y-lh; i++ {
		for _, l := range wrap(u.alerts[i], 30) {
			c.Text(x, y, l, efis.White, fSmall)
			y += lh
		}
		y += 2
	}
}

// ---- helpers ----

// fmtNM formats a distance as the G1000 does: tenths below 100 NM.
func fmtNM(nm float64) string {
	if nm < 100 {
		return strconv.FormatFloat(nm, 'f', 1, 64) + "NM"
	}
	return strconv.Itoa(int(math.Round(nm))) + "NM"
}

// trunc cuts s to n characters.
func trunc(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// wrap breaks s into lines of at most n characters at spaces.
func wrap(s string, n int) []string {
	var out []string
	for len(s) > n {
		i := n
		for i > 0 && s[i] != ' ' {
			i--
		}
		if i == 0 {
			i = n
		}
		out = append(out, s[:i])
		s = s[min(len(s), i+1):]
	}
	return append(out, s)
}

// magVarOf is a waypoint's variation, or def when it has none.
func magVarOf(w *navdb.Waypoint, def float64) float64 {
	if w == nil || math.IsNaN(w.MagVar) {
		return def
	}
	return w.MagVar
}
