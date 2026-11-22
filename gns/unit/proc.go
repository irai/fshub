package unit

import (
	"image"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// PROC page (pilot guide section 5 and the takeoff tour): options to
// activate the loaded approach or vectors-to-final, and to select an
// approach, arrival or departure through pop-up windows (procedure, then
// transition, then runway for SIDs/STARs, then Load? / Activate?).

type procOption int

const (
	optVTF procOption = iota
	optActivate
	optSelApproach
	optSelArrival
	optSelDeparture
	optCount
)

var procOptionLabels = [...]string{
	"Activate Vectors-To-Final?", "Activate Approach?",
	"Select Approach?", "Select Arrival?", "Select Departure?",
}

// procedure selection stages (pop-up windows)
const (
	stMain = iota
	stProc
	stTrans
	stRunway
	stLoad
)

type procPage struct {
	sel   procOption
	stage int

	kind  navdb.ProcKind
	apt   *navdb.Waypoint
	procs []*navdb.Procedure
	trans []string
	rwys  []string
	pi    int // highlighted procedure / transition / runway / action
	ti    int
	ri    int
	ai    int
}

func (p *procPage) title() string         { return "PROC" }
func (p *procPage) cursorOn(u *Unit) bool { return true }

// newProcPage opens on the selection list for kind when start is true (FPL
// page options), else on the main options.
func newProcPage(u *Unit, kind navdb.ProcKind, start bool) *procPage {
	p := &procPage{sel: optSelApproach}
	if p.enabled(u, optActivate) {
		p.sel = optActivate
	}
	if start {
		p.open(u, kind)
	}
	return p
}

func (p *procPage) enabled(u *Unit, o procOption) bool {
	switch o {
	case optVTF, optActivate:
		// Trainer: greyed while parked (approach loaded, ground speed 0),
		// available in flight.
		return u.Nav.ApproachLoaded() && u.state.Valid && u.state.GSKt >= minActivateGS
	}
	return true
}

// minActivateGS is the ground speed above which the unit treats the
// aircraft as flying for Activate Approach / Vectors-To-Final.
const minActivateGS = 30

// procAirport chooses the airport whose procedures are offered: the
// destination (direct-to airport, else the last airport of the plan) for
// approaches and arrivals; the departure airport, or the nearest airport
// when navigating direct-to, for departures.
func (u *Unit) procAirport(k navdb.ProcKind) *navdb.Waypoint {
	fp := u.Nav.Plan()
	if k == navdb.Departure {
		if r := fp.Procedure(navdb.Departure); r != nil {
			return r.Proc.Airport
		}
		if fp != nil && len(fp.Waypoints) > 0 && fp.Waypoints[0].Kind == navdb.Airport && u.Nav.DirectTarget() == nil {
			return fp.Waypoints[0]
		}
		if l := u.nearest[navdb.Airport]; len(l) > 0 {
			return l[0].W
		}
		return nil
	}
	if r := fp.Procedure(navdb.Approach); r != nil {
		return r.Proc.Airport
	}
	if r := fp.Procedure(navdb.Arrival); r != nil {
		return r.Proc.Airport
	}
	if d := u.Nav.DirectTarget(); d != nil && d.Kind == navdb.Airport {
		return d
	}
	if fp != nil {
		for i := len(fp.Waypoints) - 1; i >= 1; i-- {
			if w := fp.Waypoints[i]; w.Kind == navdb.Airport && fp.Leg(w) == nil {
				return w
			}
		}
	}
	return nil
}

func (p *procPage) open(u *Unit, k navdb.ProcKind) {
	p.kind = k
	p.apt = u.procAirport(k)
	p.procs = nil
	if p.apt != nil {
		p.procs = u.Procs.Airport(p.apt.Ident).List(k)
	}
	p.pi, p.ti, p.ri, p.ai = 0, 0, 0, 0
	p.stage = stProc
}

func (p *procPage) listLen() int {
	switch p.stage {
	case stProc:
		return len(p.procs)
	case stTrans:
		return len(p.trans)
	case stRunway:
		return len(p.rwys)
	case stLoad:
		if p.kind == navdb.Approach {
			return 2
		}
		return 1
	}
	return int(optCount)
}

func (p *procPage) index() *int {
	switch p.stage {
	case stProc:
		return &p.pi
	case stTrans:
		return &p.ti
	case stRunway:
		return &p.ri
	case stLoad:
		return &p.ai
	}
	return nil
}

func (p *procPage) turn(u *Unit, k Knob, n int) {
	if p.stage == stMain {
		// greyed options are skipped
		step := 1
		if n < 0 {
			step, n = -1, -n
		}
		for ; n > 0; n-- {
			for o := int(p.sel) + step; o >= 0 && o < int(optCount); o += step {
				if p.enabled(u, procOption(o)) {
					p.sel = procOption(o)
					break
				}
			}
		}
		return
	}
	if i := p.index(); i != nil && p.listLen() > 0 {
		*i = clamp(*i+n, 0, p.listLen()-1)
	}
}

func (p *procPage) key(u *Unit, k Key) bool {
	switch k {
	case KeyCLR:
		if p.stage == stMain {
			u.closeOverlay()
		} else {
			p.stage = stMain
		}
		return true
	case KeyRightPush:
		return true // the PROC page keeps its cursor
	case KeyENT:
		p.enter(u)
		return true
	}
	return false
}

func (p *procPage) enter(u *Unit) {
	switch p.stage {
	case stMain:
		if !p.enabled(u, p.sel) {
			return
		}
		switch p.sel {
		case optVTF:
			u.Nav.ActivateVTF()
			u.sol = u.Nav.Update(u.state)
			u.closeOverlay()
		case optActivate:
			activate := func() {
				u.Nav.ActivateApproach()
				u.sol = u.Nav.Update(u.state)
				u.closeOverlay()
			}
			// Re-activating the approach being flown, before the MAP, asks first.
			if u.Nav.ApproachActive() && !u.Nav.PastMAP() {
				u.openMenu("Restart Approach?", confirmItems(activate)...)
				return
			}
			activate()
		case optSelApproach:
			p.open(u, navdb.Approach)
		case optSelArrival:
			p.open(u, navdb.Arrival)
		case optSelDeparture:
			p.open(u, navdb.Departure)
		}
	case stProc:
		if len(p.procs) == 0 {
			p.stage = stMain
			return
		}
		pr := p.procs[p.pi]
		p.trans, p.rwys = pr.TransitionNames(), pr.RunwayNames()
		p.ti, p.ri, p.ai = 0, 0, 0
		p.stage = stTrans
		if len(p.trans) == 0 {
			p.next(u)
		}
	case stTrans, stRunway:
		p.next(u)
	case stLoad:
		p.load(u, p.kind == navdb.Approach && p.ai == 1)
	}
}

// next moves on from the transition or runway window.
func (p *procPage) next(u *Unit) {
	if p.stage == stTrans && len(p.rwys) > 0 {
		p.stage = stRunway
		return
	}
	p.stage = stLoad
}

func (p *procPage) ref() nav.ProcRef {
	r := nav.ProcRef{Proc: p.procs[p.pi]}
	if p.ti < len(p.trans) {
		r.Trans = p.trans[p.ti]
	}
	if p.ri < len(p.rwys) {
		r.Runway = p.rwys[p.ri]
	}
	return r
}

func (p *procPage) load(u *Unit, activate bool) {
	ref := p.ref()
	do := func() {
		if err := u.Nav.LoadProcedure(ref); err != nil {
			u.msgs = append(u.msgs, "Procedure not loaded")
			return
		}
		if activate {
			if ref.Trans == navdb.VectorsOption {
				u.Nav.ActivateVTF()
			} else {
				u.Nav.ActivateApproach()
			}
		}
		u.sol = u.Nav.Update(u.state)
		// The active flight plan page appears after "Load?" as well as
		// "Activate?" (trainer).
		u.setOverlay(newFPLGroup())
	}
	if !ref.Proc.GPS() {
		// Reminder: GPS guidance on this approach is for monitoring only.
		u.openMenu("GPS for monitoring only - use VLOC", confirmItems(do)...)
		return
	}
	do()
}

func (p *procPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	x := r.Min.X + 4
	y := r.Min.Y + 2
	c.TextC(r.Min.X+r.Dx()/2, y, "PROCEDURES", gfx.White, 1)
	y += gfx.CharH + 8
	for o := optVTF; o < optCount; o++ {
		label := procOptionLabels[o]
		switch {
		case !p.enabled(u, o):
			c.Text(x+8, y, label, gfx.Grey, 1)
		default:
			field(c, x+8, y, label, p.stage == stMain && p.sel == o)
		}
		y += gfx.CharH + 4
	}
	y += 4
	c.HLine(r.Min.X, r.Max.X, y, gfx.Cyan)
	y += 4
	fp := u.Nav.Plan()
	for _, k := range []navdb.ProcKind{navdb.Departure, navdb.Arrival, navdb.Approach} {
		label := [...]string{"Departure", "Arrival", "Approach"}[k]
		c.Text(x, y, label, gfx.Cyan, 1)
		name := "____________"
		if ref := fp.Procedure(k); ref != nil {
			name = ref.Name()
		}
		c.Text(x+80, y, trunc(name, 24), gfx.Green, 1)
		y += gfx.CharH + 2
	}

	switch p.stage {
	case stProc:
		title := [...]string{"DEPARTURES", "ARRIVALS", "APPROACHES"}[p.kind]
		if p.apt != nil {
			title = p.apt.Ident + " " + title
		}
		var rows []procRow
		for _, pr := range p.procs {
			row := procRow{text: pr.Name}
			if pr.Kind == navdb.Approach && pr.GPS() {
				row.right = "GPS"
			}
			rows = append(rows, row)
		}
		drawProcWindow(c, r, title, rows, p.pi)
	case stTrans:
		drawProcWindow(c, r, "TRANSITIONS", p.transRows(), p.ti)
	case stRunway:
		drawProcWindow(c, r, "RUNWAYS", textRows(p.rwys), p.ri)
	case stLoad:
		acts := []string{"Load?"}
		if p.kind == navdb.Approach {
			acts = append(acts, "Activate?")
		}
		ref := p.ref()
		drawProcWindow(c, r, ref.Name(), textRows(acts), p.ai)
	}
}

type procRow struct{ text, right, tag string }

// transRows lists the transitions; an approach transition starting at an
// IAF is tagged "IA" in small magenta, as on the trainer ("SBKWB IA").
func (p *procPage) transRows() []procRow {
	rows := textRows(p.trans)
	if p.kind != navdb.Approach || p.pi >= len(p.procs) {
		return rows
	}
	for i := range rows {
		for _, tr := range p.procs[p.pi].Transitions {
			if tr.Name == rows[i].text && len(tr.Legs) > 0 && tr.Legs[0].IAF() {
				rows[i].tag = "IA"
			}
		}
	}
	return rows
}

func textRows(l []string) []procRow {
	out := make([]procRow, len(l))
	for i, s := range l {
		out[i] = procRow{text: s}
	}
	return out
}

// drawProcWindow draws a boxed pop-up list ("NONE" when empty) with the
// highlighted row kept in view.
func drawProcWindow(c *gfx.Canvas, r image.Rectangle, title string, rows []procRow, sel int) {
	box := image.Rect(r.Min.X+16, r.Min.Y+20, r.Max.X-16, r.Max.Y-8)
	c.Fill(box, gfx.Black)
	c.Rect(box, gfx.White)
	c.TextC(box.Min.X+box.Dx()/2, box.Min.Y+4, trunc(title, 30), gfx.White, 1)
	y := box.Min.Y + 8 + gfx.CharH
	if len(rows) == 0 {
		c.Text(box.Min.X+8, y, "NONE", gfx.Green, 1)
		return
	}
	rowH := gfx.CharH + 3
	n := (box.Max.Y - y - 4) / rowH
	top := 0
	if sel >= n {
		top = sel - n + 1
	}
	for i := top; i < len(rows) && i < top+n; i++ {
		field(c, box.Min.X+8, y, rows[i].text, i == sel)
		if rows[i].tag != "" {
			c.Text(box.Min.X+10+gfx.TextW(rows[i].text, 1), y+2, rows[i].tag, gfx.Magenta, gfx.Tiny)
		}
		if rows[i].right != "" {
			c.TextR(box.Max.X-8, y, rows[i].right, gfx.Green, 1)
		}
		y += rowH
	}
}
