package unit

import (
	"fmt"
	"image"
	"math"
	"strings"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// ---- Procedures (pilot's guide section 6) ----
//
// The Procedures page has a key per procedure kind showing what is loaded,
// and Activate Approach, Activate Vectors To Final and Activate Missed
// Approach. Each kind opens its PROC page: Airport, the procedure, its
// transition and runway (each picked from a list), Preview, and Load (plus
// Load APPR & Activate for approaches). Loading shows the Active Flight Plan
// page, as on the trainer.

var procKindNames = [...]string{"Departure", "Arrival", "Approach"}

// procMainPage is the Procedures page.
type procMainPage struct{}

func (p *procMainPage) title() string        { return "Procedures" }
func (p *procMainPage) keys(*Unit) frameKeys { return frameKeys{} }

// geometry (trainer, scaled)
var (
	procKindKeys = [3]image.Rectangle{ // departure, arrival, approach
		image.Rect(82, 33, 350, 97), image.Rect(82, 104, 350, 169), image.Rect(82, 178, 350, 243)}
	procActKeys = [3]image.Rectangle{
		image.Rect(362, 33, 469, 97), image.Rect(362, 104, 469, 169), image.Rect(362, 178, 469, 243)}
	// GNC 355 (trainer): three shorter rows; page coordinates, the title
	// hidden above the screen (gncTitled)
	gncProcKindKeys = [3]image.Rectangle{
		image.Rect(78, 30, 360, 84), image.Rect(78, 88, 360, 142), image.Rect(78, 146, 360, 200)}
	gncProcActKeys = [3]image.Rectangle{
		image.Rect(366, 30, 474, 84), image.Rect(366, 88, 474, 142), image.Rect(366, 146, 474, 200)}
)

func (p *procMainPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	drawTitle(c, r, iconProc, "Procedures")
	fp := u.Nav.Plan()
	kindKeys, actKeys := procKindKeys, procActKeys
	if u.model == GNC355 {
		kindKeys, actKeys = gncProcKindKeys, gncProcActKeys
	}
	for k := navdb.Departure; k <= navdb.Approach; k++ {
		kr := kindKeys[k]
		drawKeyFace(c, kr, false)
		c.TextC(kr.Min.X+kr.Dx()/2, kr.Min.Y+5, procKindNames[k], label, gfx.Body)
		if ref := fp.Procedure(k); ref != nil {
			drawProcName(c, kr.Min.X+kr.Dx()/2, kr.Min.Y+30, ref.Proc, true, cyan, gfx.Ident, kr.Dx()-10)
		} else {
			c.TextC(kr.Min.X+kr.Dx()/2, kr.Min.Y+28, "________________", cyan, gfx.Body)
		}
		k := k
		u.hit(kr, func() { u.push(newProcSel(u, k)) })
	}

	loaded := u.Nav.ApproachLoaded()
	faf := false
	if loaded {
		_, faf = u.Nav.FinalApproach(u.state.Pos)
	}
	acts := []struct {
		s  string
		on bool
		fn func()
	}{
		// trainer: available as soon as an approach is loaded, also parked
		{"Activate\nApproach", loaded, func() { u.Nav.ActivateApproach() }},
		{"Activate\nVectors\nTo Final", loaded && faf, func() { u.Nav.ActivateVTF() }},
		// at the MAP the unit suspends sequencing; this continues into the
		// missed approach (guide 6.6)
		{"Activate\nMissed\nApproach", u.Nav.PastMAP() && u.sol.OBSAnnun == "SUSP", func() { u.Nav.PressOBS() }},
	}
	for i, a := range acts {
		kr := actKeys[i]
		drawKeyFace(c, kr, false)
		col := white
		if !a.on {
			col = dim
		}
		size := gfx.Body
		if u.model == GNC355 {
			size = gfx.Label // three lines in the GNC's shorter keys
		}
		drawCaption(c, kr, a.s, col, size)
		if a.on {
			fn := a.fn
			u.hit(kr, func() {
				fn()
				u.sol = u.Nav.Update(u.state)
				u.showFromHome(&mapPage{})
			})
		}
	}
}

// drawProcName draws a procedure as the trainer lists it: the name, then
// for GPS approaches a small "GPS" and the best minima ("RNAV 36 GPS LNAV"),
// centred on x. withApt puts the airport first when it fits.
func drawProcName(c *gfx.Canvas, x, y int, pr *navdb.Procedure, withApt bool, col colorT, size, maxW int) {
	name := pr.Name
	if withApt && pr.Airport != nil {
		name = pr.Airport.Ident + " " + name
	}
	tag, mins := procMinima(pr)
	small := gfx.Label
	w := gfx.TextW(name, size)
	if tag != "" {
		w += 4 + gfx.TextW(tag, small) + 4 + gfx.TextW(mins, size)
	}
	if w > maxW && withApt {
		drawProcName(c, x, y, pr, false, col, size, maxW)
		return
	}
	px := x - w/2
	c.Text(px, y, name, col, size)
	if tag == "" {
		return
	}
	px += gfx.TextW(name, size) + 4
	c.Text(px, y+gfx.Ascent(size)-gfx.Ascent(small), tag, col, small)
	px += gfx.TextW(tag, small) + 4
	c.Text(px, y, mins, col, size)
}

// procMinima is the "GPS" tag and the best minima of a GPS approach.
func procMinima(pr *navdb.Procedure) (string, string) {
	if pr.Kind != navdb.Approach || !pr.GPS() {
		return "", ""
	}
	switch {
	case pr.SBAS:
		return "GPS", "LPV"
	case pr.LNAVVNAV:
		return "GPS", "L/VNAV"
	case pr.LP:
		return "GPS", "LP"
	}
	return "GPS", "LNAV"
}

// transLabel is a transition as shown ("Vectors" for vectors-to-final).
func transLabel(s string) string {
	if s == navdb.VectorsOption {
		return "Vectors"
	}
	return s
}

// procAirport chooses the airport whose procedures are offered: the
// departure airport (or the nearest when flying direct) for departures; the
// destination (the direct-to airport, else the last airport of the plan) for
// arrivals and approaches. The trainer offered YSBK departures and YSCN
// approaches while parked at YSBK going direct to YSCN.
func (u *Unit) procAirport(k navdb.ProcKind) *navdb.Waypoint {
	fp := u.Nav.Plan()
	if r := fp.Procedure(k); r != nil {
		return r.Proc.Airport
	}
	if k == navdb.Departure {
		if fp != nil && len(fp.Waypoints) > 0 && fp.Waypoints[0].Kind == navdb.Airport && u.Nav.DirectTarget() == nil {
			return fp.Waypoints[0]
		}
		if l := u.nearest[navdb.Airport]; len(l) > 0 {
			return l[0].W
		}
		return nil
	}
	for _, other := range []navdb.ProcKind{navdb.Approach, navdb.Arrival} {
		if r := fp.Procedure(other); r != nil {
			return r.Proc.Airport
		}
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
	if l := u.nearest[navdb.Airport]; len(l) > 0 {
		return l[0].W
	}
	return nil
}

// ---- PROC - Departure / Arrival / Approach ----

type procSelPage struct {
	kind  navdb.ProcKind
	apt   *navdb.Waypoint
	proc  *navdb.Procedure
	trans string
	rwy   string
}

// newProcSel opens on what is loaded, else on the airport's procedures
// (the only one already chosen, as the trainer did for a single SID).
func newProcSel(u *Unit, k navdb.ProcKind) *procSelPage {
	p := &procSelPage{kind: k}
	if ref := u.Nav.Plan().Procedure(k); ref != nil {
		p.apt, p.proc, p.trans, p.rwy = ref.Proc.Airport, ref.Proc, ref.Trans, ref.Runway
		return p
	}
	p.setAirport(u, u.procAirport(k))
	return p
}

func (p *procSelPage) setAirport(u *Unit, apt *navdb.Waypoint) {
	p.apt, p.proc, p.trans, p.rwy = apt, nil, "", ""
	if l := p.procs(u); len(l) == 1 {
		p.choose(l[0])
	}
}

func (p *procSelPage) procs(u *Unit) []*navdb.Procedure {
	if p.apt == nil {
		return nil
	}
	return u.Procs.Airport(p.apt.Ident).List(p.kind)
}

// choose selects a procedure with the default transition and runway:
// Vectors for an approach (trainer), the only one otherwise.
func (p *procSelPage) choose(pr *navdb.Procedure) {
	p.proc, p.trans, p.rwy = pr, "", ""
	if t := pr.TransitionNames(); len(t) == 1 || (len(t) > 0 && pr.Kind == navdb.Approach) {
		p.trans = t[0]
	}
	if r := pr.RunwayNames(); len(r) == 1 {
		p.rwy = r[0]
	}
}

func (p *procSelPage) title() string { return "PROC - " + procKindNames[p.kind] }

func (p *procSelPage) keys(u *Unit) frameKeys {
	return frameKeys{back: &softKey{label: "Cancel", icon: iconCancel, fn: u.back}}
}

// ready: a procedure with its transition and runway chosen.
func (p *procSelPage) ready() bool {
	return p.proc != nil && (len(p.proc.TransitionNames()) == 0 || p.trans != "") &&
		(len(p.proc.RunwayNames()) == 0 || p.rwy != "")
}

func (p *procSelPage) ref() nav.ProcRef {
	return nav.ProcRef{Proc: p.proc, Trans: p.trans, Runway: p.rwy}
}

func (p *procSelPage) load(u *Unit, activate bool) {
	ref := p.ref()
	if err := u.Nav.LoadProcedure(ref); err != nil {
		u.msgs = append(u.msgs, procKindNames[p.kind]+" not loaded: no usable legs")
		return
	}
	if activate {
		u.Nav.ActivateApproach() // vectors-to-final when loaded with Vectors
	}
	u.sol = u.Nav.Update(u.state)
	u.showFromHome(newFPLPage()) // trainer: Load shows the Active Flight Plan
}

// PROC page field geometry (trainer, scaled)
var (
	procApprFields = [4]image.Rectangle{ // airport, approach, transition, channel
		image.Rect(77, 33, 225, 97), image.Rect(242, 33, 468, 97), image.Rect(77, 104, 225, 169), image.Rect(242, 104, 468, 169)}
	procDepFields = [4]image.Rectangle{ // airport, procedure, then runway/transition
		image.Rect(80, 33, 263, 97), image.Rect(281, 33, 465, 97), image.Rect(80, 104, 263, 169), image.Rect(281, 104, 465, 169)}
	procApprBottom = [3]image.Rectangle{image.Rect(77, 180, 197, 243), image.Rect(208, 180, 329, 243), image.Rect(340, 180, 468, 243)}
	procDepBottom  = [2]image.Rectangle{image.Rect(80, 180, 198, 243), image.Rect(220, 180, 339, 243)}
	// GNC 355: the same fields in three shorter rows (page coordinates, the
	// title hidden above the screen, see gncTitled)
	gncProcApprFields = [4]image.Rectangle{
		image.Rect(77, 28, 225, 82), image.Rect(242, 28, 474, 82), image.Rect(77, 86, 225, 140), image.Rect(242, 86, 474, 140)}
	gncProcDepFields = [4]image.Rectangle{
		image.Rect(80, 28, 263, 82), image.Rect(281, 28, 474, 82), image.Rect(80, 86, 263, 140), image.Rect(281, 86, 474, 140)}
	gncProcApprBottom = [3]image.Rectangle{image.Rect(77, 144, 197, 200), image.Rect(208, 144, 329, 200), image.Rect(340, 144, 474, 200)}
	gncProcDepBottom  = [2]image.Rectangle{image.Rect(80, 144, 198, 200), image.Rect(220, 144, 339, 200)}
)

func (p *procSelPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	drawTitle(c, r, iconProc, "PROC - "+procKindNames[p.kind])

	fields, apprBottom, depBottom := procDepFields, procApprBottom, procDepBottom
	if p.kind == navdb.Approach {
		fields = procApprFields
	}
	if u.model == GNC355 {
		fields, apprBottom, depBottom = gncProcDepFields, gncProcApprBottom, gncProcDepBottom
		if p.kind == navdb.Approach {
			fields = gncProcApprFields
		}
	}
	box := func(fr image.Rectangle, lbl string, enabled bool, draw func(x, y, w int, col colorT), fn func()) {
		drawKeyFace(c, fr, false)
		lc, vc := label, colorT(cyan)
		if !enabled {
			lc, vc = dim, dim
		}
		c.TextC(fr.Min.X+fr.Dx()/2, fr.Min.Y+5, lbl, lc, gfx.Body)
		draw(fr.Min.X+fr.Dx()/2, fr.Min.Y+min(30, fr.Dy()-26), fr.Dx()-10, vc)
		if enabled && fn != nil {
			u.hit(fr, fn)
		}
	}
	text := func(s string) func(x, y, w int, col colorT) {
		return func(x, y, w int, col colorT) {
			c.TextC(x, y, truncate(s, gfx.Ident, w), col, gfx.Ident)
		}
	}
	dashes := "_____"

	// airport
	apt := dashes
	if p.apt != nil {
		apt = p.apt.Ident
	}
	box(fields[0], "Airport", true, text(apt), func() {
		u.push(newKeypad(p.apt, func(w *navdb.Waypoint) {
			if w.Kind == navdb.Airport {
				p.setAirport(u, w)
			}
		}))
	})

	// procedure
	procs := p.procs(u)
	box(fields[1], procKindNames[p.kind], true, func(x, y, w int, col colorT) {
		switch {
		case p.proc != nil:
			drawProcName(c, x, y, p.proc, false, col, gfx.Ident, w)
		case p.apt != nil && len(procs) == 0:
			c.TextC(x, y, "None Available", col, gfx.Body)
		default:
			c.TextC(x, y, "____________", col, gfx.Ident)
		}
	}, func() {
		if len(procs) > 0 {
			u.push(p.procList(u, procs))
		}
	})

	// transition, runway (approach: transition, channel)
	var trans, rwys []string
	if p.proc != nil {
		trans, rwys = p.proc.TransitionNames(), p.proc.RunwayNames()
	}
	transBox := func(fr image.Rectangle) {
		v := dashes
		switch {
		case p.trans != "":
			v = transLabel(p.trans)
		case p.proc != nil && len(trans) == 0:
			v = "None Available"
		}
		box(fr, "Transition", len(trans) > 0, text(v), func() { u.push(p.stringList(u, "Transition", trans, &p.trans)) })
	}
	if p.kind == navdb.Approach {
		transBox(fields[2])
		// SBAS channel numbers are not in the open data
		box(fields[3], "Channel / ID", false, text(dashes+"   "+dashes), nil)
	} else {
		rf, tf := fields[2], fields[3]
		if p.kind == navdb.Arrival {
			rf, tf = fields[3], fields[2] // guide figure 6-12: Transition, then Runway
		}
		v := dashes
		switch {
		case p.rwy != "":
			v = p.rwy
		case p.proc != nil && len(rwys) == 0:
			v = "None Available"
		}
		box(rf, "Runway", p.proc == nil || len(rwys) > 0, text(v), func() {
			if p.proc != nil {
				u.push(p.stringList(u, "Runway", rwys, &p.rwy))
			}
		})
		transBox(tf)
	}

	// Preview, Load (& Activate)
	ok := p.ready()
	key := func(kr image.Rectangle, s string, ic icon, fn func()) {
		u.drawKey(c, kr, &softKey{label: s, icon: ic, disabled: !ok, fn: fn})
	}
	if p.kind == navdb.Approach {
		key(apprBottom[0], "Preview", iconMap, func() { u.push(&procPreview{sel: p}) })
		key(apprBottom[1], "Load\nApproach", iconNone, func() { p.load(u, false) })
		key(apprBottom[2], "Load APPR\n& Activate", iconNone, func() { p.load(u, true) })
		return
	}
	key(depBottom[0], "Preview", iconMap, func() { u.push(&procPreview{sel: p}) })
	key(depBottom[1], "Load\n"+procKindNames[p.kind], iconNone, func() { p.load(u, false) })
}

func (p *procSelPage) procList(u *Unit, procs []*navdb.Procedure) *listPage {
	l := &listPage{heading: "Select " + procKindNames[p.kind] + " - " + p.apt.Ident}
	for i, pr := range procs {
		pr := pr
		l.items = append(l.items, listItem{proc: pr, fn: func() { p.choose(pr) }})
		if pr == p.proc {
			l.sel, l.top = i, max(0, i-1)
		}
	}
	if l.sel == 0 && p.proc == nil {
		l.sel = -1
	}
	return l
}

func (p *procSelPage) stringList(u *Unit, what string, names []string, target *string) *listPage {
	h := "Select " + what + " - "
	if p.apt != nil {
		h += p.apt.Ident + " "
	}
	h += p.proc.Name
	l := &listPage{heading: h, sel: -1}
	for i, s := range names {
		s := s
		l.items = append(l.items, listItem{text: transLabel(s), fn: func() { *target = s }})
		if s == *target {
			l.sel, l.top = i, max(0, i-1)
		}
	}
	return l
}

// ---- selection list ----

// listPage is a full-height list of keys, three visible, the current
// choice highlighted (trainer "Select Approach - YSCN" windows). Touching a
// key chooses it and returns.
type listPage struct {
	heading string
	items   []listItem
	sel     int // highlighted item, -1 none
	top     int
	scroll  dragScroll
}

type listItem struct {
	text string
	proc *navdb.Procedure // drawn with drawProcName instead of text
	fn   func()
	off  bool // shown grey, cannot be chosen
}

const listRows, listPitch = 3, 69

var listRow = image.Rect(86, 31, 457, 95)

// GNC 355: three shorter rows under the heading
var gncListRow = image.Rect(86, 26, 457, 72)

const gncListPitch = 50

// listGeom is the first row and the row pitch for the unit's model.
func (u *Unit) listGeom() (image.Rectangle, int) {
	if u.model == GNC355 {
		return gncListRow, gncListPitch
	}
	return listRow, listPitch
}

func (p *listPage) title() string { return p.heading }

func (p *listPage) keys(u *Unit) frameKeys {
	return frameKeys{right: []*softKey{
		{label: "Up", icon: iconUp, disabled: p.top == 0, fn: func() { p.top-- }},
		{label: "Down", icon: iconDown, disabled: p.top+listRows >= len(p.items), fn: func() { p.top++ }},
	}}
}

func (p *listPage) knob(u *Unit, k Knob, n int) {
	p.top = clamp(p.top+n, 0, max(0, len(p.items)-listRows))
}

func (p *listPage) drag(u *Unit, x, y, dx, dy int) {
	_, pitch := u.listGeom()
	p.top = clamp(p.top-p.scroll.add(dy, pitch), 0, max(0, len(p.items)-listRows))
}

var selTeal = colorRGBA(20, 110, 130)

func (p *listPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	frame := image.Rect(r.Min.X+10, r.Min.Y+2, r.Max.X-8, r.Max.Y-2)
	c.RoundRect(frame, 8, 1, keyRim)
	c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+6, truncate(p.heading, gfx.Body, frame.Dx()-12), white, gfx.Body)
	if len(p.items) == 0 {
		drawCaption(c, r, "None Available", label, gfx.Body)
		return
	}
	p.top = clamp(p.top, 0, max(0, len(p.items)-listRows))
	listRow, listPitch := u.listGeom()
	for row := 0; row < listRows && p.top+row < len(p.items); row++ {
		i := p.top + row
		it := p.items[i]
		kr := listRow.Add(image.Pt(0, row*listPitch))
		if i == p.sel {
			c.FillRoundGrad(kr, 5, colorRGBA(30, 140, 160), selTeal)
			c.RoundRect(kr, 5, 1, keyRim)
		} else {
			drawKeyFace(c, kr, false)
		}
		y := kr.Min.Y + (kr.Dy()-gfx.LineH(gfx.Ident))/2
		col := colorT(white)
		if it.off {
			col = dim
		}
		if it.proc != nil {
			drawProcName(c, kr.Min.X+kr.Dx()/2, y, it.proc, false, col, gfx.Ident, kr.Dx()-10)
		} else {
			drawValueText(c, kr.Min.X+kr.Dx()/2, y, it.text, col)
		}
		if it.off {
			continue
		}
		fn := it.fn
		u.hit(kr, func() { u.back(); fn() })
	}
	if len(p.items) > listRows {
		track := image.Rect(listRow.Max.X+4, listRow.Min.Y, listRow.Max.X+6, listRow.Min.Y+listRows*listPitch-6)
		c.Fill(track, colorRGBA(60, 70, 80))
		h := track.Dy() * listRows / len(p.items)
		y := track.Min.Y + (track.Dy()-h)*p.top/max(1, len(p.items)-listRows)
		c.Fill(image.Rect(track.Min.X, y, track.Max.X, y+h), label)
	}
}

// ---- Preview ----

// procPreview draws the selected procedure on a map with its waypoint
// sequence beside it; the right key loads it.
type procPreview struct{ sel *procSelPage }

func (p *procPreview) title() string { return "Preview" }

// heading is the GTN preview's title: "KSLE – LOC 31 Y – GLORR" (trainer).
func (p *procPreview) heading() string {
	ref := p.sel.ref()
	s := ref.Proc.Name
	if ref.Proc.Airport != nil {
		s = ref.Proc.Airport.Ident + " – " + s
	}
	if ref.Trans != "" {
		s += " – " + ref.Trans
	}
	return s
}

func (p *procPreview) keys(u *Unit) frameKeys {
	s := p.sel
	if s.kind == navdb.Approach && u.model != GNC355 {
		// trainer: the approach preview offers only Activate Approach
		return frameKeys{right: []*softKey{{label: "Activate\nApproach", fn: func() { s.load(u, true) }}}}
	}
	if s.kind == navdb.Approach {
		return frameKeys{right: []*softKey{
			{label: "Load", fn: func() { s.load(u, false) }},
			{label: "Activate", fn: func() { s.load(u, true) }},
		}}
	}
	return frameKeys{right: []*softKey{{label: "Load " + procKindNames[s.kind], fn: func() { s.load(u, false) }}}}
}

func (p *procPreview) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	ref := p.sel.ref()
	var start geo.LatLon
	has := false
	if ref.Proc.Kind == navdb.Departure {
		start, has = ref.Proc.RunwayThreshold(ref.Runway)
		if !has && ref.Proc.Airport != nil {
			start, has = ref.Proc.Airport.Pos, true
		}
	}
	wps, legs := nav.BuildProcedure(ref, start, has)
	gtn := u.model != GNC355

	// sequence list on the left
	list := image.Rect(r.Min.X+4, r.Min.Y+4, r.Min.X+120, r.Max.Y-4)
	mr := image.Rect(list.Max.X+4, r.Min.Y, r.Max.X, r.Max.Y)
	if gtn {
		// trainer: the title across the top, "Sequence" over the list, the
		// fix symbols and role letters beside each identifier
		c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+2, truncate(p.heading(), gfx.Ident, r.Dx()-10), white, gfx.Ident)
		list = image.Rect(r.Min.X+4, r.Min.Y+24, r.Min.X+134, r.Max.Y-2)
		mr = image.Rect(list.Max.X+2, r.Min.Y+24, r.Max.X-2, r.Max.Y-2)
	}
	c.FillRound(list, 6, slateDk)
	c.RoundRect(list, 6, 1, keyRim)
	y := list.Min.Y + 4
	if gtn {
		c.TextC(list.Min.X+list.Dx()/2, y, "Sequence", label, gfx.Body)
		y += gfx.LineH(gfx.Body) + 2
	}
	for i, w := range wps {
		if y > list.Max.Y-gfx.LineH(gfx.Body) {
			break
		}
		if !gtn {
			c.Text(list.Min.X+8, y, w.Ident, cyan, gfx.Body)
			y += gfx.LineH(gfx.Body) + 2
			continue
		}
		var l *nav.PlanLeg
		if i < len(legs) {
			l = legs[i]
		}
		id := w.Ident
		if l != nil && strings.HasPrefix(l.Src.Type, "H") {
			id = "Hold"
		}
		c.Text(list.Min.X+6, y, id, white, gfx.Body)
		if id != "Hold" {
			drawIcon(c, kindIcon(w.Kind), image.Rect(list.Max.X-46, y+3, list.Max.X-30, y+19), false)
		}
		if role := procRole(legs, i); role != "" {
			cx, cy := list.Max.X-15, y+11
			c.Disc(cx, cy, 8, magenta)
			c.TextC(cx, cy-gfx.LineH(gfx.Label)/2, role, white, gfx.Label)
		}
		y += 24
	}
	pts := []geo.LatLon{}
	if has {
		pts = append(pts, start)
	}
	for _, w := range wps {
		pts = append(pts, w.Pos)
	}
	if len(pts) == 0 {
		drawCaption(c, mr, "No legs to show", label, gfx.Body)
		return
	}
	centre, span := fitBox(pts)
	v := mapView{r: mr, centre: image.Pt(mr.Min.X+mr.Dx()/2, mr.Min.Y+mr.Dy()/2), rotation: 0, pos: centre}
	v.pxPerNM = math.Min(float64(mr.Dx()-40)/math.Max(span[0], 0.5), float64(mr.Dy()-40)/math.Max(span[1], 0.5))
	sub := c.Sub(mr)
	prev := image.Point{}
	if has {
		prev = v.project(start)
	}
	for i, w := range wps {
		pt := v.project(w.Pos)
		if i > 0 || has {
			sub.ThickLine(prev.X, prev.Y, pt.X, pt.Y, 2, white)
		}
		prev = pt
	}
	for i, w := range wps {
		pt := v.project(w.Pos)
		sub.Disc(pt.X, pt.Y, 3, cyan)
		sub.Text(pt.X+6, pt.Y-14, w.Ident, white, gfx.Label)
		if gtn && i < len(legs) && legs[i].Src.Alt1 > 0 {
			// trainer: the altitude in a box beside the fix
			s := fmt.Sprintf("%.0fFT", legs[i].Src.Alt1)
			bw := gfx.TextW(s, gfx.Label) + 8
			br := image.Rect(pt.X-bw-6, pt.Y+4, pt.X-6, pt.Y+4+gfx.LineH(gfx.Label)+2)
			sub.FillRound(br, 3, black)
			sub.RoundRect(br, 3, 1, white)
			sub.Text(br.Min.X+4, br.Min.Y+1, s, white, gfx.Label)
		}
	}
	if gtn {
		// north arrow, top left (trainer)
		nx, ny := float64(mr.Min.X+18), float64(mr.Min.Y+8)
		c.FillPoly([][2]float64{{nx, ny}, {nx + 9, ny + 22}, {nx - 9, ny + 22}}, white)
		c.TextC(int(nx), int(ny)+9, "N", black, gfx.Label)
		return
	}
	c.TextR(mr.Max.X-6, mr.Min.Y+4, "NORTH UP", label, gfx.Label)
}

// procRole is a procedure fix's role letter in the preview's sequence: i
// (IAF), f (FAF), m (MAP), h (missed approach holding fix) (trainer).
func procRole(legs []*nav.PlanLeg, i int) string {
	if i >= len(legs) {
		return ""
	}
	l := legs[i]
	switch {
	case strings.HasPrefix(l.Src.Type, "H"):
		return "" // the hold itself is its own row
	case l.FAF:
		return "f"
	case l.MAP:
		return "m"
	case l.Src.IAF():
		return "i"
	case i+1 < len(legs) && strings.HasPrefix(legs[i+1].Src.Type, "H"):
		return "h"
	}
	return ""
}

// fitBox returns the middle of the points and their east-west and
// north-south extent in NM.
func fitBox(pts []geo.LatLon) (geo.LatLon, [2]float64) {
	minLat, maxLat := pts[0].Lat, pts[0].Lat
	minLon, maxLon := pts[0].Lon, pts[0].Lon
	for _, p := range pts[1:] {
		minLat, maxLat = math.Min(minLat, p.Lat), math.Max(maxLat, p.Lat)
		minLon, maxLon = math.Min(minLon, p.Lon), math.Max(maxLon, p.Lon)
	}
	mid := geo.LatLon{Lat: (minLat + maxLat) / 2, Lon: (minLon + maxLon) / 2}
	ew := (maxLon - minLon) * 60 * math.Cos(mid.Lat*math.Pi/180)
	ns := (maxLat - minLat) * 60
	return mid, [2]float64{ew, ns}
}
