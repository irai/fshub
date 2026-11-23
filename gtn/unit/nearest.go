package unit

import (
	"fmt"
	"image"
	"strings"

	"github.com/irai/fshub/gns/geo"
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
	{"Airspace", iconAirspace, nil},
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

func (p *nearestList) keys(u *Unit) frameKeys {
	n := len(p.list(u))
	return frameKeys{right: []*softKey{
		{label: "Up", icon: iconUp, disabled: p.top == 0, fn: func() { p.top-- }},
		{label: "Down", icon: iconDown, disabled: p.top+nrstRows >= n, fn: func() { p.top++ }},
	}}
}

func (p *nearestList) knob(u *Unit, k Knob, n int) {
	p.top = clamp(p.top+n, 0, max(0, len(p.list(u))-nrstRows))
}

func (p *nearestList) drag(u *Unit, x, y, dx, dy int) {
	p.top = clamp(p.top-p.scroll.add(dy, nrstPitch), 0, max(0, len(p.list(u))-nrstRows))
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
	p.top = clamp(p.top, 0, max(0, len(list)-nrstRows))
	for row := 0; row < nrstRows && p.top+row < len(list); row++ {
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
		u.hit(kr, func() { u.push(newWptInfo(u, w)) })

		mx := kr.Max.X + 60
		drawValueUnit(c, mx, rr.Min.Y+6, fmtNM(n.DistNM), "NM", white, gfx.Ident, 1)
		brg := fmtDeg(n.BrgTrue - magVar(u, w))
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

// ---- Waypoint Info ----

// wptInfoPage shows a waypoint: identifier (touch to change), name,
// location, position, elevation, runways and frequencies, with a key to go
// Direct-To it.
type wptInfoPage struct {
	w *navdb.Waypoint
}

func newWptInfo(u *Unit, w *navdb.Waypoint) *wptInfoPage {
	if w == nil {
		if d := u.Nav.DirectTarget(); d != nil {
			w = d
		} else if u.sol.ToWaypoint != nil {
			w = u.sol.ToWaypoint
		} else if n := u.nearest[navdb.Airport]; len(n) > 0 {
			w = n[0].W
		}
	}
	return &wptInfoPage{w: w}
}

func (p *wptInfoPage) title() string { return "Waypoint Info" }

func (p *wptInfoPage) keys(u *Unit) frameKeys {
	return frameKeys{right: []*softKey{{label: "Direct To", icon: iconDirect, disabled: p.w == nil, fn: func() {
		d := newDirectPage(u)
		d.wpt = p.w
		u.push(d)
	}}}}
}

func (p *wptInfoPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	kr := image.Rect(r.Min.X+8, r.Min.Y+6, r.Min.X+200, r.Min.Y+70)
	drawKeyFace(c, kr, false)
	u.hit(kr, func() { u.push(newKeypad(p.w, func(w *navdb.Waypoint) { p.w = w })) })
	w := p.w
	if w == nil {
		drawCaption(c, kr, "Select Waypoint", white, gfx.Ident)
		return
	}
	c.Text(kr.Min.X+8, kr.Min.Y+5, w.Ident, cyan, gfx.Ident)
	c.Text(kr.Min.X+8, kr.Min.Y+36, truncate(w.Name, gfx.Body, kr.Dx()-40), white, gfx.Body)
	drawIcon(c, kindIcon(w.Kind), image.Rect(kr.Max.X-26, kr.Min.Y+8, kr.Max.X-8, kr.Min.Y+26), false)

	x := kr.Max.X + 12
	y := r.Min.Y + 8
	line := func(lbl, val string) {
		c.Text(x, y, lbl, label, gfx.Label)
		c.Text(x+70, y-2, val, white, gfx.Body)
		y += gfx.LineH(gfx.Body) + 4
	}
	loc := strings.Trim(strings.Join([]string{w.City, w.Region}, ", "), ", ")
	if loc != "" {
		line("CITY", truncate(loc, gfx.Body, r.Max.X-x-80))
	}
	line("LAT", fmtLat(w.Pos.Lat))
	line("LON", fmtLon(w.Pos.Lon))
	if w.Kind == navdb.Airport {
		line("ELEV", fmt.Sprintf("%.0f FT", w.ElevFt))
	}
	if u.state.Valid {
		d := geo.Distance(u.state.Pos, w.Pos)
		line("DIS/BRG", fmt.Sprintf("%s NM  %s°", fmtNM(d), fmtDeg(geo.Bearing(u.state.Pos, w.Pos)-magVar(u, w))))
	}
	if v, _, _ := extraFor(w); v != "" && w.Kind != navdb.Airport {
		line("FREQ", v)
	}

	// runways and frequencies below the identifier
	y2 := kr.Max.Y + 10
	for i, rw := range w.Runways {
		if i == 5 || y2 > r.Max.Y-gfx.LineH(gfx.Label) {
			break
		}
		c.Text(kr.Min.X+4, y2, fmt.Sprintf("%-8s %d x %d FT", rw.Name, rw.LengthFt, rw.WidthFt), white, gfx.Label)
		y2 += gfx.LineH(gfx.Label) + 3
	}
	y = max(y, r.Min.Y+120)
	for i, f := range w.Freqs {
		if i == 5 || y > r.Max.Y-gfx.LineH(gfx.Label) {
			break
		}
		c.Text(x, y, fmt.Sprintf("%-6s %.3f", f.Type, f.MHz), white, gfx.Label)
		y += gfx.LineH(gfx.Label) + 3
	}
}

// fmtLat formats latitude as "S 34°02.42'".
func fmtLat(v float64) string {
	h := "N"
	if v < 0 {
		h, v = "S", -v
	}
	d := int(v)
	return fmt.Sprintf("%s %02d°%05.2f'", h, d, (v-float64(d))*60)
}

// fmtLon formats longitude as "E150°41.23'".
func fmtLon(v float64) string {
	h := "E"
	if v < 0 {
		h, v = "W", -v
	}
	d := int(v)
	return fmt.Sprintf("%s%03d°%05.2f'", h, d, (v-float64(d))*60)
}
