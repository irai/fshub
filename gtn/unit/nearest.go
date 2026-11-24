package unit

import (
	"fmt"
	"image"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
)

// ---- Nearest ----

// Nearest page tiles in the trainer's order.
var nearestTiles = []tile{
	{"Airport", iconAirport, func(*Unit) page { return &nearestList{kind: navdb.Airport} }},
	{"INT", iconInt, func(*Unit) page { return &nearestList{kind: navdb.Intersection} }},
	{"VOR", iconVOR, func(*Unit) page { return &nearestList{kind: navdb.VOR} }},
	{"VRP", iconUser, nil},
	{"NDB", iconNDB, func(*Unit) page { return &nearestList{kind: navdb.NDB} }},
	{"User WPT", iconUser, func(*Unit) page { return &nearestList{kind: navdb.User} }},
	{"Airspace", iconAirspace, func(*Unit) page { return &nearestAirspace{} }},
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
// arrow) and, for airports, the longest runway (trainer layout).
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
)

func (p *nearestList) list(u *Unit) []navdb.Near { return u.nearest[p.kind] }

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

func (p *nearestList) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	drawIcon(c, kindIcon(p.kind), image.Rect(r.Min.X+10, r.Min.Y+4, r.Min.X+28, r.Min.Y+22), false)
	c.Text(r.Min.X+34, r.Min.Y+5, p.title(), white, gfx.Body)
	c.TextC(nrstRow.Min.X+nrstIdent+60, r.Min.Y+8, "DIS / BRG", label, gfx.Label)
	switch p.kind {
	case navdb.Airport:
		c.TextC(nrstRow.Max.X-50, r.Min.Y+8, "RWY", label, gfx.Label)
	case navdb.VOR, navdb.NDB:
		c.TextC(nrstRow.Max.X-50, r.Min.Y+8, "FREQ", label, gfx.Label)
	}
	list := p.list(u)
	if len(list) == 0 {
		drawCaption(c, r, "None within 200 NM", label, gfx.Body)
		return
	}
	p.top = clamp(p.top, 0, max(0, len(list)-u.nrstRows()))
	for row := 0; row < u.nrstRows() && p.top+row < len(list); row++ {
		n := list[p.top+row]
		w := n.W
		rr := nrstRow.Add(image.Pt(0, row*nrstPitch))
		c.FillRound(rr, 6, black)
		c.RoundRect(rr, 6, 1, keyRim)
		kr := image.Rect(rr.Min.X, rr.Min.Y, rr.Min.X+nrstIdent, rr.Max.Y)
		drawKeyFace(c, kr, false)
		c.Text(kr.Min.X+7, kr.Min.Y+5, w.Ident, white, gfx.Ident)
		c.Text(kr.Min.X+7, kr.Min.Y+38, truncate(w.Name, gfx.Label, nrstIdent-12), white, gfx.Label)
		drawIcon(c, kindIcon(w.Kind), image.Rect(kr.Max.X-26, kr.Min.Y+8, kr.Max.X-8, kr.Min.Y+26), false)
		u.hit(kr, func() { u.push(u.wptInfoPage(w)) })

		mx := kr.Max.X + 60
		drawValueUnit(c, mx, rr.Min.Y+6, u.fmtDist(n.DistNM), u.distU(), white, gfx.Ident, 1)
		brg := u.fmtAngle(n.BrgTrue, magVar(u, w))
		if n.DistNM < 0.05 {
			brg = "360" // trainer: the airport you are at reads 360°
		}
		drawValueUnit(c, mx+10, rr.Min.Y+34, brg, "°", white, gfx.Ident, 1)
		if u.state.Valid {
			drawBearingArrow(c, mx-34, rr.Min.Y+46, n.BrgTrue-u.state.TrackTrue, cyan)
		}
		c.VLine(rr.Max.X-100, rr.Min.Y+6, rr.Max.Y-7, keyRim)
		v1, v2, u2 := extraFor(w)
		c.TextR(rr.Max.X-8, rr.Min.Y+6, v1, white, gfx.Ident)
		if v2 != "" {
			drawValueUnit(c, rr.Max.X-8, rr.Min.Y+34, v2, u2, white, gfx.Ident, 2)
		}
	}
}

// extraFor is the right-hand column of a nearest row.
func extraFor(w *navdb.Waypoint) (string, string, string) {
	switch w.Kind {
	case navdb.Airport:
		best := navdb.Runway{}
		for _, r := range w.Runways {
			if r.LengthFt > best.LengthFt {
				best = r
			}
		}
		if best.LengthFt == 0 {
			return "", "", ""
		}
		surf := "SOFT"
		if best.Hard {
			surf = "HARD"
		}
		return surf, fmt.Sprintf("%d", best.LengthFt), "FT"
	case navdb.VOR:
		if w.FreqKHz > 0 {
			return fmt.Sprintf("%.2f", w.FreqKHz/1000), "", ""
		}
	case navdb.NDB:
		if w.FreqKHz > 0 {
			return fmt.Sprintf("%.0f", w.FreqKHz), "", ""
		}
	}
	return "", "", ""
}
