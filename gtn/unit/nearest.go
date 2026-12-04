package unit

import (
	"fmt"
	"image"
	"strings"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
)

// ---- Nearest ----

// Nearest page tiles in the trainer's order (GTN 6.72).
var nearestTiles = []tile{
	{"Airport", iconAirport, func(*Unit) page { return &nearestList{kind: navdb.Airport} }, false},
	{"INT", iconInt, func(*Unit) page { return &nearestList{kind: navdb.Intersection} }, false},
	{"VOR", iconVOR, func(*Unit) page { return &nearestList{kind: navdb.VOR} }, false},
	// fshub has no VRP data: the list is always empty
	{"VRP", iconUser, func(*Unit) page { return &nearestNone{name: "VRP", ic: iconUser} }, false},
	{"NDB", iconNDB, func(*Unit) page { return &nearestList{kind: navdb.NDB} }, false},
	{"User WPT", iconUser, func(*Unit) page { return &nearestList{kind: navdb.User} }, false},
	{"Airspace", iconAirspace, func(*Unit) page { return &nearestAirspace{} }, false},
	{"ARTCC", iconFreq, func(*Unit) page { return &nearestFreqPage{kind: freqARTCC, pick: -1, gtn: true} }, false},
	{"FSS", iconFreq, func(*Unit) page { return &nearestFreqPage{kind: freqFSS, pick: -1, gtn: true} }, false},
	{"WX FREQ", iconFreq, func(*Unit) page { return &nearestFreqPage{kind: freqWX, pick: -1, gtn: true} }, false},
}

type nearestMenu struct{ tilePage }

func (p *nearestMenu) title() string { return "Nearest" }

func (p *nearestMenu) keys(u *Unit) frameKeys {
	return frameKeys{right: p.upDown(u, len(nearestTiles))}
}

func (p *nearestMenu) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	drawTitle(c, r, iconNearest, "Nearest")
	p.drawTiles(u, c, r, nearestTiles)
}

func (p *nearestMenu) knob(u *Unit, k Knob, n int)    { p.scroll(n, len(nearestTiles)) }
func (p *nearestMenu) drag(u *Unit, x, y, dx, dy int) { p.dragTiles(dy, len(nearestTiles)) }

// nearestList is the list of the nearest waypoints of one kind: three rows
// with ident and name, distance and bearing (with a relative bearing
// arrow) and, for airports, the best approach over the longest runway, for
// VORs and NDBs the frequency (trainer layout).
type nearestList struct {
	kind   navdb.Kind
	top    int
	scroll dragScroll
}

var kindNames = map[navdb.Kind]string{navdb.Airport: "Airport", navdb.Intersection: "Intersection",
	navdb.VOR: "VOR", navdb.NDB: "NDB", navdb.User: "User Waypoint"}

func (p *nearestList) title() string { return "Nearest " + kindNames[p.kind] }

const nrstRows, nrstPitch = 3, 71

var (
	nrstRow   = image.Rect(79, 29, 467, 95)
	nrstIdent = 178
	nrstDivX  = 367 // left edge of the right-hand column
)

func (p *nearestList) list(u *Unit) []navdb.Near { return u.nearest.List(p.kind) }

// nrstRows is how many rows the list shows: two on the GNC 355.
func (u *Unit) nrstRows() int {
	if u.model == GNC355 {
		return 2
	}
	return nrstRows
}

func (p *nearestList) keys(u *Unit) frameKeys {
	n := len(p.list(u))
	return frameKeys{right: []*softKey{
		{label: "Up", icon: iconUp, disabled: p.top == 0, fn: func() { p.top-- }},
		{label: "Down", icon: iconDown, disabled: p.top+u.nrstRows() >= n, fn: func() { p.top++ }},
	}}
}

func (p *nearestList) knob(u *Unit, k Knob, n int) {
	p.top = clamp(p.top+n, 0, max(0, len(p.list(u))-u.nrstRows()))
}

func (p *nearestList) drag(u *Unit, x, y, dx, dy int) {
	p.top = clamp(p.top-p.scroll.add(dy, nrstPitch), 0, max(0, len(p.list(u))-u.nrstRows()))
}

// hasColumn reports whether the kind's rows have a right-hand column:
// intersections and user waypoints have none, and a wider identifier key
// (trainer).
func hasColumn(k navdb.Kind) bool { return k == navdb.Airport || k == navdb.VOR || k == navdb.NDB }

// drawNearestTitle draws a nearest list's title row: symbol, title and the
// column headings.
func drawNearestTitle(c *gfx.Canvas, r image.Rectangle, ic icon, title, dis, col string, disX int) {
	drawIcon(c, ic, image.Rect(r.Min.X+10, r.Min.Y+4, r.Min.X+28, r.Min.Y+22), false)
	c.Text(r.Min.X+34, r.Min.Y+4, title, white, gfx.Body)
	if dis != "" {
		c.TextC(disX, r.Min.Y+7, dis, label, gfx.Label)
	}
	if col != "" {
		c.TextC((nrstDivX+nrstRow.Max.X)/2, r.Min.Y+7, col, label, gfx.Label)
	}
}

func (p *nearestList) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	identW, disX := nrstIdent, nrstRow.Min.X+nrstIdent+56
	if !hasColumn(p.kind) {
		identW, disX = 220, nrstRow.Min.X+220+84
	}
	col := ""
	switch p.kind {
	case navdb.Airport:
		col = "APPR / RWY"
	case navdb.VOR, navdb.NDB:
		col = "Frequency"
	}
	drawNearestTitle(c, r, kindIcon(p.kind), p.title(), "DIS / BRG", col, disX)
	list := p.list(u)
	if len(list) == 0 {
		drawNone(c, r)
		return
	}
	p.top = clamp(p.top, 0, max(0, len(list)-u.nrstRows()))
	for row := 0; row < u.nrstRows() && p.top+row < len(list); row++ {
		n := list[p.top+row]
		w := n.W
		rr := nrstRow.Add(image.Pt(0, row*nrstPitch))
		c.FillRound(rr, 6, black)
		c.RoundRect(rr, 6, 1, keyRim)
		kr := image.Rect(rr.Min.X, rr.Min.Y, rr.Min.X+identW, rr.Max.Y)
		drawKeyFace(c, kr, false)
		c.Text(kr.Min.X+7, kr.Min.Y+5, w.Ident, white, gfx.Ident)
		sub := w.Name
		if p.kind == navdb.Intersection && w.Region != "" {
			sub = w.Region // trainer: "NW USA"
		}
		c.Text(kr.Min.X+7, kr.Min.Y+38, truncate(sub, gfx.Label, identW-12), white, gfx.Label)
		drawIcon(c, kindIcon(w.Kind), image.Rect(kr.Max.X-26, kr.Min.Y+8, kr.Max.X-8, kr.Min.Y+26), false)
		u.hit(kr, func() { u.push(u.wptInfoPage(w)) })

		mx := disX
		drawValueUnit(c, mx, rr.Min.Y+6, u.fmtDist(n.DistNM), u.distU(), white, gfx.Ident, 1)
		brg := u.fmtAngle(n.BrgTrue, magVar(u, w))
		if n.DistNM < 0.05 {
			brg = "360" // trainer: the airport you are at reads 360°
		}
		drawValueUnit(c, mx+10, rr.Min.Y+34, brg, "°", white, gfx.Ident, 1)
		if u.state.Valid {
			drawBearingArrow(c, mx-34, rr.Min.Y+46, n.BrgTrue-u.state.TrackTrue, cyan)
		}
		if !hasColumn(p.kind) {
			continue
		}
		c.VLine(nrstDivX, rr.Min.Y+6, rr.Max.Y-7, keyRim)
		cx := (nrstDivX + rr.Max.X) / 2
		switch p.kind {
		case navdb.Airport:
			c.TextR(rr.Max.X-8, rr.Min.Y+6, u.bestApproach(w), white, gfx.Ident)
			if l := longestRunway(w); l > 0 {
				drawValueUnit(c, rr.Max.X-8, rr.Min.Y+34, fmt.Sprintf("%d", l), "FT", white, gfx.Ident, 2)
			}
		default:
			if f := navFreq(w); f != "" {
				c.TextC(cx, rr.Min.Y+(rr.Dy()-gfx.LineH(gfx.Ident))/2, f, white, gfx.Ident)
			}
		}
	}
}

// drawNone is an empty nearest list (trainer).
func drawNone(c *gfx.Canvas, r image.Rectangle) {
	box := image.Rect(nrstRow.Min.X, nrstRow.Min.Y, nrstRow.Max.X, r.Max.Y-4)
	c.RoundRect(box, 6, 1, keyRim)
	drawValueUnit(c, box.Min.X+box.Dx()/2, box.Min.Y+box.Dy()/2-gfx.LineH(gfx.Ident)/2, "None within 200", "NM", white, gfx.Ident, 1)
}

// longestRunway is an airport's longest runway in feet, 0 unknown.
func longestRunway(w *navdb.Waypoint) int {
	best := 0
	for _, r := range w.Runways {
		best = max(best, r.LengthFt)
	}
	return best
}

// navFreq is a VOR's or NDB's frequency as listed ("115.40", "266.0").
func navFreq(w *navdb.Waypoint) string {
	switch {
	case w.FreqKHz <= 0:
		return ""
	case w.Kind == navdb.VOR:
		return fmt.Sprintf("%.2f", w.FreqKHz/1000)
	}
	return fmt.Sprintf("%.1f", w.FreqKHz)
}

// bestApproach is the airport's most precise approach type, for the
// Nearest Airport APPR column: ILS, LOC, LDA, SDF, RNAV, VOR or NDB, or VFR
// when the procedure data lists the airport without approaches. It is
// blank while the airport's procedures are not known (they come from the
// simulator or a CIFP file, which may not cover it).
func (u *Unit) bestApproach(w *navdb.Waypoint) string {
	ap, ok := u.Procs.Known(w.Ident)
	if !ok {
		return ""
	}
	switch {
	case ap == nil:
		return "" // not in the procedure data: unknown, not VFR
	case len(ap.Approaches) == 0:
		return "VFR"
	}
	order := []struct{ prefix, show string }{
		{"ILS", "ILS"}, {"LOC", "LOC"}, {"LDA", "LDA"}, {"SDF", "SDF"},
		{"RNAV", "RNAV"}, {"GPS", "RNAV"}, {"RNP", "RNAV"}, {"VOR", "VOR"}, {"TACAN", "VOR"}, {"NDB", "NDB"},
	}
	for _, o := range order {
		for _, pr := range ap.Approaches {
			if strings.HasPrefix(strings.ToUpper(pr.Name), o.prefix) {
				return o.show
			}
		}
	}
	return "VFR"
}

// nearestNone is a nearest list fshub has no data for: always empty.
type nearestNone struct {
	name string
	ic   icon
}

func (p *nearestNone) title() string { return "Nearest " + p.name }
func (p *nearestNone) keys(*Unit) frameKeys {
	return frameKeys{right: []*softKey{{label: "Up", icon: iconUp, disabled: true}, {label: "Down", icon: iconDown, disabled: true}}}
}

func (p *nearestNone) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	drawNearestTitle(c, r, p.ic, p.title(), "DIS / BRG", "", nrstRow.Min.X+220+84)
	drawNone(c, r)
}
