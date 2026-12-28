package unit

import (
	"fmt"
	"image"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gns/terrain"
)

// ---- GNC 355 Active Flight Plan ----
//
// The GNC's flight plan rows show the waypoint key and three data columns
// the pilot chooses with Menu > Edit Data Fields: DTK, DIS and CUM by
// default, or ESA, ETA and ETE (PG 3-30, 3-39). Rows are shorter than the
// GTN's so three fit (trainer).

// fplField is a flight plan data column.
type fplField int

const (
	fplCUM fplField = iota
	fplDIS
	fplDTK
	fplESA
	fplETA
	fplETE
	fplALT // GTN only: the altitude constraint
	fplFPA // GTN only: the flight path angle
	fplFieldCount
)

// gncFPLFields is how many fields the GNC's Edit Data Fields list offers.
const gncFPLFields = fplETE + 1

var fplFieldNames = [...]string{"CUM", "DIS", "DTK", "ESA", "ETA", "ETE", "ALT", "FPA"}

// fplFieldLong are the names on the GNC's Edit Data Fields list (PG 3-39).
var fplFieldLong = [...]string{"Cumulative Distance", "Distance", "Desired Track", "En Route Safe Altitude",
	"Est. Time of Arrival", "Est. Time En Route"}

// defaultFPLCols is the default column order (PG 3-39).
var defaultFPLCols = [3]fplField{fplDTK, fplDIS, fplCUM}

// GNC flight plan geometry (trainer, scaled)
const (
	gncFPLPitch = 58
	gncFPLRowH  = 54
	gncFPLIdent = 162 // width of the waypoint key
)

var gncFPLCol = [3]int{304, 370, 436} // column centres

// fplValue is the text of column f for plan waypoint i: value and unit.
// dist is the distance along the route from the aircraft (distancesAhead)
// to each waypoint ahead, and active the active waypoint. A stored plan
// (static) counts from its first waypoint and has no times.
func (u *Unit) fplValue(f fplField, fp *nav.FlightPlan, i int, dist map[int]float64, active int, static bool) (string, string) {
	w := fp.Waypoints[i]
	d, ahead := dist[i]
	gs := u.state.GSKt
	if static {
		gs = 0
	}
	switch f {
	case fplDTK:
		if i == 0 {
			return "___", u.angleU()
		}
		if l := fp.Leg(w); l.IsUserHold() {
			return u.fmtAngle(l.Course, magVar(u, w)), u.angleU()
		}
		prev := fp.Waypoints[i-1]
		return u.fmtAngle(geo.Bearing(prev.Pos, w.Pos), magVar(u, prev)), u.angleU()
	case fplDIS:
		// the active leg counts from the aircraft, later legs are leg lengths
		if !ahead {
			return "___", u.distU()
		}
		if i == active {
			return u.fmtDist(d), u.distU()
		}
		if static {
			return u.fmtDist(fp.LegDistance(i)), u.distU()
		}
		return u.fmtDist(u.legNM(fp, i)), u.distU()
	case fplCUM:
		if !ahead {
			return "___", u.distU()
		}
		return u.fmtDist(d), u.distU()
	case fplETE:
		if !ahead || gs < 35 {
			return "__:__", ""
		}
		t := time.Duration(d / gs * float64(time.Hour))
		return fmt.Sprintf("%d:%02d", int(t.Hours()), int(t.Minutes())%60), ""
	case fplETA:
		if !ahead || gs < 35 {
			return "__:__", ""
		}
		return u.clock(u.now().Add(time.Duration(d / gs * float64(time.Hour))))
	case fplESA:
		if u.terrain == nil || i == 0 {
			return "_____", "FT"
		}
		h, ok := u.terrain.MaxAlong([]geo.LatLon{fp.Waypoints[i-1].Pos, w.Pos}, 10)
		if !ok {
			return "_____", "FT"
		}
		return fmt.Sprintf("%.0f", terrain.SafeAltitude(h)), "FT"
	case fplALT:
		if a, _, ok := u.consAt(fp, i); ok {
			return a.String(), "FT"
		}
		return "_____", "FT"
	case fplFPA:
		// VNAV's descent angle to a designated constraint
		if _, use, ok := u.consAt(fp, i); ok && use && u.vnav.on {
			return fmt.Sprintf("-%.1f", u.vnav.fpaDeg), "°"
		}
		return "__._", "°"
	}
	return "", ""
}

// drawGNC draws the GNC's Active Flight Plan.
func (p *fplPage) drawGNC(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	fp := p.plan(u)
	for k, f := range u.gnc.fplCols {
		c.TextC(gncFPLCol[k], r.Min.Y+2, fplFieldNames[f], label, gfx.Label)
	}
	static := p.cat != nil
	dist, active := u.distancesAhead(fp), u.Nav.ActiveIndex()
	if static {
		dist, active = cumulative(fp), -1
	}
	items := p.items(u)
	rows := u.fplRows()
	p.top = clamp(p.top, 0, max(0, len(items)-rows))
	for row := 0; row < rows && p.top+row < len(items); row++ {
		it := items[p.top+row]
		y := r.Min.Y + 3 + row*gncFPLPitch
		rr := image.Rect(r.Min.X+10, y, r.Max.X-6, y+gncFPLRowH)
		if it.add {
			kr := image.Rect(rr.Min.X, rr.Min.Y+12, rr.Max.X, rr.Max.Y)
			drawKeyFace(c, kr, false)
			drawCaption(c, kr, "Add Waypoint", label, gfx.Body)
			at := it.addAt
			u.hit(kr, func() {
				u.push(newKeypad(nil, func(w *navdb.Waypoint) { p.insert(u, at, w) }))
			})
			continue
		}
		if it.wpt < 0 {
			p.drawHeader(u, c, image.Rect(rr.Min.X, rr.Min.Y+12, rr.Max.X, rr.Max.Y), it.header)
			continue
		}
		i := it.wpt
		w := fp.Waypoints[i]
		kr := image.Rect(rr.Min.X, rr.Min.Y, rr.Min.X+gncFPLIdent, rr.Max.Y)
		drawKeyFace(c, kr, p.sel == i)
		idc, nc := white, white
		switch {
		case p.sel == i:
			idc, nc = black, black
		case i == active:
			idc = magenta // the active waypoint (PG 3-31)
		}
		c.Text(kr.Min.X+7, kr.Min.Y+3, w.Ident, idc, gfx.Ident)
		name := w.Name
		if l := fp.Leg(w); l.IsUserHold() {
			name = u.holdLabel(fp, i, i == active)
			drawHoldIcon(c, kr.Max.X-17, kr.Min.Y+38, 18, nc)
		}
		c.Text(kr.Min.X+7, kr.Min.Y+30, truncate(name, gfx.Label, gncFPLIdent-14), nc, gfx.Label)
		drawIcon(c, kindIcon(w.Kind), image.Rect(kr.Max.X-24, kr.Min.Y+6, kr.Max.X-8, kr.Min.Y+22), false)
		tag := fixTag(fp, w)
		if !static && u.Nav.PTKLeg(i) {
			tag = "-p" // PG 3-32: a parallel track leg
		}
		if tag != "" {
			c.TextR(kr.Max.X-26, kr.Min.Y+6, tag, nc, gfx.Label)
		}
		for k, f := range u.gnc.fplCols {
			if k > 0 {
				x := (gncFPLCol[k-1] + gncFPLCol[k]) / 2
				c.VLine(x, rr.Min.Y+14, rr.Max.Y-6, keyRim)
			}
			v, un := u.fplValue(f, fp, i, dist, active, static)
			drawValueUnit(c, gncFPLCol[k], rr.Min.Y+22, v, un, white, gfx.Body, 1)
		}
		if i == active {
			x := rr.Min.X - 7
			cy := rr.Min.Y + rr.Dy()/2
			c.ThickLine(x, cy-gncFPLPitch+4, x, cy, 2, magenta)
			c.FillPoly([][2]float64{{float64(x - 1), float64(cy - 5)}, {float64(x + 6), float64(cy)}, {float64(x - 1), float64(cy + 5)}}, magenta)
		}
		// PG 3-43: a waypoint opens its options, a page of their own (trainer)
		u.hit(kr, func() { u.push(&gncWptOptions{fpl: p, i: i}) })
	}
}

// cumulative is the distance along a stored plan from its first waypoint
// to each later one.
func cumulative(fp *nav.FlightPlan) map[int]float64 {
	out := map[int]float64{}
	if fp == nil {
		return out
	}
	d := 0.0
	for i := 1; i < len(fp.Waypoints); i++ {
		d += fp.LegDistance(i)
		out[i] = d
	}
	return out
}

// fplFieldsPage is Edit Data Fields: a key per column, each opening the
// list of fields, and Restore Defaults (PG 3-39). The trainer titles it
// "Data Field CFG".
type fplFieldsPage struct{}

func (p *fplFieldsPage) title() string        { return "Data Field CFG" }
func (p *fplFieldsPage) keys(*Unit) frameKeys { return frameKeys{} }

// Data Field CFG geometry (trainer, scaled)
var gncFieldReset = image.Rect(218, 94, 332, 159)

// gncFieldKeyFor is the key of column k.
func gncFieldKeyFor(k int) image.Rectangle {
	return image.Rect(91+k*127, 16, 205+k*127, 81)
}

func (p *fplFieldsPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	for k := range u.gnc.fplCols {
		kr := gncFieldKeyFor(k)
		k := k
		u.valueKey(c, kr, fmt.Sprintf("Column %d", k+1), fplFieldNames[u.gnc.fplCols[k]], "", true, func() {
			l := &listPage{heading: fmt.Sprintf("Column %d", k+1), sel: int(u.gnc.fplCols[k])}
			for f := fplField(0); f < gncFPLFields; f++ {
				f := f
				l.items = append(l.items, listItem{text: fplFieldNames[f] + "  " + fplFieldLong[f], fn: func() { u.gnc.fplCols[k] = f }})
			}
			u.push(l)
		})
	}
	u.drawKey(c, gncFieldReset, &softKey{label: "Restore\nDefaults", fn: func() { u.gnc.fplCols = defaultFPLCols }})
}
