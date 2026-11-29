package gdu1210

import (
	"image"
	"image/color"
	"math"
	"strconv"

	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// Map ranges, NM from the aircraft to the top of the map (PG section 5).
var mapRanges = []float64{1, 2, 5, 10, 20, 40, 80, 150, 300}

// stepRange moves r by n steps along ranges.
func stepRange(ranges []float64, r float64, n int) float64 {
	i := 0
	for j, v := range ranges {
		if v <= r {
			i = j
		}
	}
	i = max(0, min(len(ranges)-1, i+n))
	return ranges[i]
}

// mapView projects positions onto a map: the aircraft at ac, up the given
// true bearing, pxPerNM. With a clip radius it is round (the HSI map):
// lines are cut at the circle and symbols outside it are not drawn.
type mapView struct {
	c       *gfx.Canvas
	here    geo.LatLon
	ac      image.Point
	up      float64 // true bearing at the top of the map
	pxPerNM float64
	clipR   float64 // 0: the canvas clip only
	clipC   image.Point
}

// xy returns the screen point of p.
func (v mapView) xy(p geo.LatLon) (float64, float64) {
	d := geo.Distance(v.here, p) * v.pxPerNM
	return polar(float64(v.ac.X), float64(v.ac.Y), d, geo.Bearing(v.here, p)-v.up)
}

// inside reports whether a symbol at (x, y) with a margin is drawn.
func (v mapView) inside(x, y, margin float64) bool {
	if v.clipR <= 0 {
		return image.Pt(int(x), int(y)).In(v.c.Bounds())
	}
	return math.Hypot(x-float64(v.clipC.X), y-float64(v.clipC.Y)) <= v.clipR-margin
}

// line draws a segment, cut at the clip circle.
func (v mapView) line(x0, y0, x1, y1 float64, w int, col color.Color) {
	if v.clipR > 0 {
		var ok bool
		x0, y0, x1, y1, ok = clipCircle(x0, y0, x1, y1, float64(v.clipC.X), float64(v.clipC.Y), v.clipR)
		if !ok {
			return
		}
	}
	// keep coordinates in range for the integer line drawer
	const far = 1e5
	if math.Abs(x0) > far || math.Abs(y0) > far || math.Abs(x1) > far || math.Abs(y1) > far {
		return
	}
	v.c.ThickLine(int(math.Round(x0)), int(math.Round(y0)), int(math.Round(x1)), int(math.Round(y1)), w, col)
}

// clipCircle cuts the segment to the circle centred (cx, cy) of radius r.
// ok is false when no part of it is inside.
func clipCircle(x0, y0, x1, y1, cx, cy, r float64) (float64, float64, float64, float64, bool) {
	dx, dy := x1-x0, y1-y0
	fx, fy := x0-cx, y0-cy
	a := dx*dx + dy*dy
	if a == 0 {
		return x0, y0, x1, y1, fx*fx+fy*fy <= r*r
	}
	b := 2 * (fx*dx + fy*dy)
	cc := fx*fx + fy*fy - r*r
	disc := b*b - 4*a*cc
	if disc < 0 {
		return 0, 0, 0, 0, false
	}
	s := math.Sqrt(disc)
	t0, t1 := (-b-s)/(2*a), (-b+s)/(2*a)
	t0, t1 = math.Max(0, t0), math.Min(1, t1)
	if t0 > t1 {
		return 0, 0, 0, 0, false
	}
	return x0 + t0*dx, y0 + t0*dy, x0 + t1*dx, y0 + t1*dy, true
}

// plan draws the flight plan: legs white, the active leg magenta and
// wider, waypoints with their idents (PG section 5). It draws the
// navigator's legs, the procedures' included, so the magenta line is there
// on a departure, an approach and a missed approach; a navigator that
// sends only the en route waypoints gets those.
func (v mapView) plan(st state) {
	if !st.hasPlan {
		return
	}
	sp := st.plan
	wps := planLegs(sp)
	pts := make([][2]float64, len(wps))
	for i, w := range wps {
		x, y := v.xy(geo.LatLon{Lat: w.Lat, Lon: w.Lon})
		pts[i] = [2]float64{x, y}
	}
	active := activeIndex(st)
	first := drawFrom(sp)
	for i := first; i < len(pts); i++ {
		col, w := color.Color(white), 2
		if i == active {
			col, w = magenta, 4
		}
		v.line(pts[i-1][0], pts[i-1][1], pts[i][0], pts[i][1], w, col)
	}
	if d := sp.Direct; d != nil {
		x, y := v.xy(geo.LatLon{Lat: d.Lat, Lon: d.Lon})
		fx, fy := float64(v.ac.X), float64(v.ac.Y)
		if sp.DirectFrom != nil {
			fx, fy = v.xy(geo.LatLon{Lat: sp.DirectFrom.Lat, Lon: sp.DirectFrom.Lon})
		}
		v.line(fx, fy, x, y, 4, magenta)
		v.wpt(x, y, d.Ident, magenta)
	}
	for i, w := range wps {
		if i < first-1 {
			continue // behind the legs drawn
		}
		col := color.Color(white)
		if i == active {
			col = magenta
		}
		v.wpt(pts[i][0], pts[i][1], w.Ident, col)
	}
}

// drawFrom is the index of the first leg the map draws, as the navigators
// draw their own maps (nav.Engine.DrawFrom): the active and upcoming legs,
// not the ones already flown. A navigator that sends no leg list, or is not
// flying its plan, gets every leg.
func drawFrom(sp nav.SharedPlan) int {
	if len(sp.Legs) == 0 || sp.ActiveLeg <= 0 || sp.ActiveLeg >= len(sp.Legs) {
		return 1
	}
	if sp.Direct != nil {
		return sp.ActiveLeg + 1 // the direct-to course replaces the leg to it
	}
	return sp.ActiveLeg
}

// planLegs is what the map draws of a plan: its legs with the procedures
// expanded when the navigator sends them, else the en route waypoints.
func planLegs(sp nav.SharedPlan) []nav.SharedWaypoint {
	if len(sp.Legs) > 0 {
		return sp.Legs
	}
	return sp.Waypoints
}

// activeIndex is the index of the active TO waypoint in planLegs, -1 on a
// direct-to or with no plan.
func activeIndex(st state) int {
	if !st.hasPlan || st.plan.Direct != nil {
		return -1
	}
	if len(st.plan.Legs) > 0 {
		if i := st.plan.ActiveLeg; i > 0 && i < len(st.plan.Legs) {
			return i
		}
		return -1
	}
	for i, w := range st.plan.Waypoints {
		if w.Ident == st.plan.Active {
			return i
		}
	}
	return -1
}

func (v mapView) wpt(x, y float64, ident string, col color.Color) {
	if !v.inside(x, y, 6) {
		return
	}
	v.c.FillPoly([][2]float64{{x, y - 6}, {x + 6, y}, {x, y + 6}, {x - 6, y}}, col)
	if v.inside(x+9+float64(gfx.TextW(ident, body)), y, 0) {
		v.c.Text(int(x)+9, int(y)-gfx.LineH(body)/2, ident, col, body)
	}
}

// navFilter is what the Map Setup Aviation tab lets the map show: each
// kind on or off, and the largest map range NDBs and intersections show
// at (PG 5-21).
type navFilter struct {
	airports, vors, ndbs, ints bool
	ndbNM, intNM               float64
}

// navaids draws airports, VORs, NDBs and intersections from the navigation
// data, with idents, at ranges up to 40 NM (decluttered beyond, as the
// map's default declutter does; PG section 5), as f allows.
func (v mapView) navaids(db *navdb.DB, rangeNM float64, f navFilter) {
	if db == nil || rangeNM > 40 {
		return
	}
	for _, w := range db.InBox(v.here, rangeNM*1.5) {
		x, y := v.xy(w.Pos)
		if !v.inside(x, y, 8) {
			continue
		}
		switch w.Kind {
		case navdb.Intersection:
			if !f.ints || rangeNM > f.intNM {
				continue
			}
			c := color.RGBA{0x30, 0xa8, 0xa0, 0xff}
			tri(v.c, x, y-5, x-5, y+4, x+5, y+4, c)
			v.c.Text(int(x)+7, int(y)-gfx.LineH(small)/2, w.Ident, grey, small)
		case navdb.Airport:
			if w.Partial || !f.airports {
				continue
			}
			c := color.RGBA{0x40, 0xc0, 0xff, 0xff}
			v.c.Ring(int(x), int(y), 6, 2, c)
			v.c.ThickLine(int(x)-8, int(y), int(x)+8, int(y), 2, c)
			v.c.Text(int(x)+9, int(y)-gfx.LineH(small)/2, w.Ident, white, small)
		case navdb.VOR:
			if !f.vors {
				continue
			}
			c := color.RGBA{0x40, 0xa0, 0xff, 0xff}
			outline(v.c, hexagon(x, y, 7), 2, c)
			v.c.Disc(int(x), int(y), 2, c)
			v.c.Text(int(x)+10, int(y)-gfx.LineH(small)/2, w.Ident, white, small)
		case navdb.NDB:
			if !f.ndbs || rangeNM > f.ndbNM {
				continue
			}
			c := color.RGBA{0xc0, 0x80, 0x40, 0xff}
			v.c.Ring(int(x), int(y), 5, 2, c)
			v.c.Text(int(x)+8, int(y)-gfx.LineH(small)/2, w.Ident, grey, small)
		}
	}
}

func hexagon(x, y, r float64) [][2]float64 {
	var p [][2]float64
	for a := 30.0; a < 390; a += 60 {
		px, py := polar(x, y, r, a)
		p = append(p, [2]float64{px, py})
	}
	return p
}

// traffic draws the TRAFFIC targets with their relative altitude in
// hundreds of feet and a climb/descent arrow: a yellow disc for a traffic
// advisory, a filled diamond for proximate traffic, else an open diamond
// (PG section 7; the advisory rule is in alerts.go).
func (v mapView) traffic(st state, ownAlt float64) {
	if !st.trafficOK {
		return
	}
	o, ok := ownshipOf(st)
	if !ok {
		o = own{pos: v.here, altFt: ownAlt}
	}
	for _, t := range st.traffic {
		if t.OnGround {
			continue
		}
		x, y := v.xy(geo.LatLon{Lat: t.Lat, Lon: t.Lon})
		if !v.inside(x, y, 8) {
			continue
		}
		rel := float64(t.AltFt) - ownAlt
		col := color.Color(white)
		switch classify(o, t) {
		case threatTA:
			col = yellow
			v.c.Disc(int(x), int(y), 7, yellow)
		case threatProximate:
			v.c.FillPoly([][2]float64{{x, y - 8}, {x + 7, y}, {x, y + 8}, {x - 7, y}}, white)
		default:
			outline(v.c, [][2]float64{{x, y - 8}, {x + 7, y}, {x, y + 8}, {x - 7, y}}, 2, white)
		}
		h := int(math.Round(rel / 100))
		s := strconv.Itoa(h)
		if h >= 0 {
			s = "+" + s
		}
		ty := int(y) - gfx.LineH(small) - 8
		if h < 0 {
			ty = int(y) + 9
		}
		v.c.TextC(int(x), ty, s, col, small)
		if vs := float64(t.VSFpm); math.Abs(vs) >= trafficVSArrowFt {
			dir := -1.0
			if vs < 0 {
				dir = 1
			}
			v.c.ThickLine(int(x)+12, int(y)-6, int(x)+12, int(y)+6, 2, col)
			tri(v.c, x+12, y+dir*10, x+8, y+dir*4, x+16, y+dir*4, col)
		}
	}
}

// terrain shades the map. The map page uses topographic shading, dark
// green low to brown high (PG section 5, map setup); relative shading, as
// on a terrain display (PG section 8), colours terrain red within 100 ft
// below the aircraft or above it and yellow within 1000 ft below. It
// samples every cell pixels.
func (v mapView) terrain(st state, elev func(geo.LatLon) (float64, bool), relative bool) {
	if elev == nil || (relative && !st.airOK) {
		return
	}
	alt := float64(st.air.AltIndFt)
	const cell = 8
	b := v.c.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y += cell {
		for x := b.Min.X; x < b.Max.X; x += cell {
			cx, cy := float64(x+cell/2), float64(y+cell/2)
			if v.clipR > 0 && math.Hypot(cx-float64(v.clipC.X), cy-float64(v.clipC.Y)) > v.clipR {
				continue // outside a round map (the HSI map)
			}
			dx, dy := cx-float64(v.ac.X), cy-float64(v.ac.Y)
			d := math.Hypot(dx, dy) / v.pxPerNM
			brg := math.Atan2(dx, -dy)*180/math.Pi + v.up
			h, ok := elev(geo.Destination(v.here, brg, d))
			if !ok {
				continue
			}
			if h <= 0 {
				continue // water: the map background
			}
			var col color.Color = topoColour(h)
			if relative {
				switch {
				case h > alt-100:
					col = color.RGBA{0xa0, 0x18, 0x18, 0xff}
				case h > alt-1000:
					col = color.RGBA{0x90, 0x80, 0x10, 0xff}
				default:
					col = color.RGBA{0x10, 0x14, 0x10, 0xff}
				}
			}
			v.c.Fill(image.Rect(x, y, x+cell, y+cell), col)
		}
	}
}

// topoColour is the map's topographic shade for a terrain height: dark
// green near sea level through olive to brown on high ground.
func topoColour(h float64) color.RGBA {
	stops := []struct {
		ft  float64
		col color.RGBA
	}{
		{0, color.RGBA{0x16, 0x3a, 0x18, 0xff}},
		{1500, color.RGBA{0x34, 0x4a, 0x1c, 0xff}},
		{4000, color.RGBA{0x5a, 0x4a, 0x24, 0xff}},
		{9000, color.RGBA{0x6a, 0x50, 0x3a, 0xff}},
	}
	for i := 1; i < len(stops); i++ {
		if h <= stops[i].ft {
			f := (h - stops[i-1].ft) / (stops[i].ft - stops[i-1].ft)
			return lerpRGBA(stops[i-1].col, stops[i].col, f)
		}
	}
	return stops[len(stops)-1].col
}

// altitudeArc draws the range to altitude arc (PG 3-36): where the aircraft
// reaches the selected altitude at the present vertical speed and ground
// speed, as a cyan arc across the track ahead.
func (v mapView) altitudeArc(st state) {
	if !st.apOK || !st.airOK || !st.gpsOK || st.gps.GSKt < 30 {
		return
	}
	vs, alt, sel := float64(st.air.VSFPM), float64(st.air.AltIndFt), float64(st.ap.AltitudeTarget)
	if math.Abs(vs) < 100 || (sel-alt)/vs <= 0 {
		return
	}
	d := float64(st.gps.GSKt) * (sel - alt) / vs / 60 * v.pxPerNM
	trk := float64(st.gps.TrackTrue) - v.up
	for a := -14.0; a < 14; a += 2 {
		x0, y0 := polar(float64(v.ac.X), float64(v.ac.Y), d, trk+a)
		x1, y1 := polar(float64(v.ac.X), float64(v.ac.Y), d, trk+a+2)
		if v.inside(x0, y0, 0) && v.inside(x1, y1, 0) {
			v.c.ThickLine(int(x0), int(y0), int(x1), int(y1), 3, cyan)
		}
	}
}

// trackVector draws the track vector (Map Setup, PG 5-20): a line from
// the aircraft along the ground track as far as it flies in sec seconds at
// the present ground speed.
func (v mapView) trackVector(st state, sec float64) {
	if !st.gpsOK || st.gps.GSKt < 30 {
		return
	}
	d := float64(st.gps.GSKt) * sec / 3600 * v.pxPerNM
	x, y := polar(float64(v.ac.X), float64(v.ac.Y), d, float64(st.gps.TrackTrue)-v.up)
	v.line(float64(v.ac.X), float64(v.ac.Y), x, y, 2, cyan)
}

// drawTerrainLegend draws the terrain page's legend (Terrain Menu >
// Legend): the colours of terrain relative to the aircraft.
func drawTerrainLegend(c *gfx.Canvas) {
	b := c.Bounds()
	r := image.Rect(b.Max.X-150, b.Max.Y-110, b.Max.X-8, b.Max.Y-14)
	c.FillRound(r, 4, color.RGBA{0x00, 0x00, 0x00, 0xd0})
	c.RoundRect(r, 4, 1, fieldRim)
	for i, row := range []struct {
		col   color.Color
		label string
	}{
		{color.RGBA{0xa0, 0x18, 0x18, 0xff}, "Above -100FT"},
		{color.RGBA{0x90, 0x80, 0x10, 0xff}, "-100 to -1000"},
		{color.RGBA{0x10, 0x14, 0x10, 0xff}, "Below -1000FT"},
	} {
		y := r.Min.Y + 8 + i*30
		c.Fill(image.Rect(r.Min.X+8, y, r.Min.X+28, y+20), row.col)
		c.Rect(image.Rect(r.Min.X+8, y, r.Min.X+28, y+20), grey)
		c.Text(r.Min.X+34, y+2, row.label, white, small)
	}
}

// ownship draws the white aircraft symbol pointing up.
func ownship(c *gfx.Canvas, x, y float64) {
	c.FillPoly([][2]float64{{x, y - 16}, {x + 3, y - 6}, {x + 16, y + 2}, {x + 16, y + 5}, {x + 3, y + 2}, {x + 2, y + 11}, {x + 7, y + 15}, {x - 7, y + 15}, {x - 2, y + 11}, {x - 3, y + 2}, {x - 16, y + 5}, {x - 16, y + 2}, {x - 3, y - 6}}, white)
}

// trafficItems decodes TRAFFIC.
func trafficItems(items [][]byte) []labels.TrafficRec {
	var out []labels.TrafficRec
	for _, it := range items {
		out = append(out, labels.DecodeTraffic(it))
	}
	return out
}
