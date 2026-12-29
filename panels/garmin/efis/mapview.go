package efis

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"

	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/airspace"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gns/terrain/relief"
)

// The moving map the Garmin flight displays share: the GDU 1210's MFD map,
// HSI map and traffic page, and the GI 275's map pages. The layers follow
// the TXi and GI 275 pilot's guides' map sections; the colours are our own.

// MapRanges are the map ranges, NM from the aircraft to the top of the map.
var MapRanges = []float64{1, 2, 5, 10, 20, 40, 80, 150, 300}

// StepRange moves r by n steps along ranges.
func StepRange(ranges []float64, r float64, n int) float64 {
	i := 0
	for j, v := range ranges {
		if v <= r {
			i = j
		}
	}
	i = max(0, min(len(ranges)-1, i+n))
	return ranges[i]
}

// RangeText is a map range as the maps label it: "10NM".
func RangeText(nm float64) string { return strconv.FormatFloat(nm, 'f', -1, 64) + "NM" }

// MapView projects positions onto a map: the aircraft at AC, up the given
// true bearing, PxPerNM. With a clip radius it is round (an HSI map, a
// round screen): lines are cut at the circle and symbols outside it are
// not drawn.
type MapView struct {
	C       *gfx.Canvas
	Here    geo.LatLon
	AC      image.Point
	Up      float64 // true bearing at the top of the map
	PxPerNM float64
	ClipR   float64 // 0: the canvas clip only
	ClipC   image.Point
	// Cache, when set, keeps the terrain between frames (the display's
	// own; relief.Cache).
	Cache *relief.Cache
}

// XY returns the screen point of p.
func (v MapView) XY(p geo.LatLon) (float64, float64) {
	d := geo.Distance(v.Here, p) * v.PxPerNM
	return Polar(float64(v.AC.X), float64(v.AC.Y), d, geo.Bearing(v.Here, p)-v.Up)
}

// Inside reports whether a symbol at (x, y) with a margin is drawn.
func (v MapView) Inside(x, y, margin float64) bool {
	if v.ClipR <= 0 {
		return image.Pt(int(x), int(y)).In(v.C.Bounds())
	}
	return math.Hypot(x-float64(v.ClipC.X), y-float64(v.ClipC.Y)) <= v.ClipR-margin
}

// Line draws a segment, cut at the clip circle.
func (v MapView) Line(x0, y0, x1, y1 float64, w int, col color.Color) {
	if v.ClipR > 0 {
		var ok bool
		x0, y0, x1, y1, ok = ClipCircle(x0, y0, x1, y1, float64(v.ClipC.X), float64(v.ClipC.Y), v.ClipR)
		if !ok {
			return
		}
	}
	// keep coordinates in range for the integer line drawer
	const far = 1e5
	if math.Abs(x0) > far || math.Abs(y0) > far || math.Abs(x1) > far || math.Abs(y1) > far {
		return
	}
	v.C.ThickLine(int(math.Round(x0)), int(math.Round(y0)), int(math.Round(x1)), int(math.Round(y1)), w, col)
}

// edge is the thin dark edge round what is drawn on a map, so it stays
// clear over bright terrain.
var edge = color.RGBA{0x08, 0x08, 0x0c, 0xff}

// EdgeText draws text with a dark edge, for writing on a map.
func EdgeText(c *gfx.Canvas, x, y int, s string, col color.Color, size int) {
	for _, d := range [4]image.Point{{X: -1}, {X: 1}, {Y: -1}, {Y: 1}} {
		c.Text(x+d.X, y+d.Y, s, edge, size)
	}
	c.Text(x, y, s, col, size)
}

// ClipCircle cuts the segment to the circle centred (cx, cy) of radius r.
// ok is false when no part of it is inside.
func ClipCircle(x0, y0, x1, y1, cx, cy, r float64) (float64, float64, float64, float64, bool) {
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

// Plan draws a flight plan: legs white, the active leg magenta and wider,
// waypoints with their idents. It draws the navigator's legs, the
// procedures' included, so the magenta line is there on a departure, an
// approach and a missed approach; a navigator that sends only the en
// route waypoints gets those.
func (v MapView) Plan(sp nav.SharedPlan) {
	wps := PlanLegs(sp)
	pts := make([][2]float64, len(wps))
	for i, w := range wps {
		x, y := v.XY(geo.LatLon{Lat: w.Lat, Lon: w.Lon})
		pts[i] = [2]float64{x, y}
	}
	active := ActiveIndex(sp)
	first := DrawFrom(sp)
	for i := first; i < len(pts); i++ { // the edges first, under every leg
		w := 4
		if i == active {
			w = 6
		}
		v.Line(pts[i-1][0], pts[i-1][1], pts[i][0], pts[i][1], w, edge)
	}
	for i := first; i < len(pts); i++ {
		col, w := color.Color(White), 2
		if i == active {
			col, w = Magenta, 4
		}
		v.Line(pts[i-1][0], pts[i-1][1], pts[i][0], pts[i][1], w, col)
	}
	// the holds the pilot put at waypoints (GTN PG 4.2.3)
	for _, l := range sp.UserLegs {
		i := l.At - 1
		if i < first || i >= len(wps) || len(sp.Legs) == 0 {
			continue
		}
		col := color.Color(White)
		if i == active {
			col = Magenta
		}
		px, py := 0.0, 0.0
		for j, p := range l.Lap(geo.LatLon{Lat: wps[i].Lat, Lon: wps[i].Lon}, 0, 0) {
			x, y := v.XY(p)
			if j > 0 {
				v.Line(px, py, x, y, 2, col)
			}
			px, py = x, y
		}
	}
	if d := sp.Direct; d != nil {
		x, y := v.XY(geo.LatLon{Lat: d.Lat, Lon: d.Lon})
		fx, fy := float64(v.AC.X), float64(v.AC.Y)
		if sp.DirectFrom != nil {
			fx, fy = v.XY(geo.LatLon{Lat: sp.DirectFrom.Lat, Lon: sp.DirectFrom.Lon})
		}
		v.Line(fx, fy, x, y, 6, edge)
		v.Line(fx, fy, x, y, 4, Magenta)
		v.Wpt(x, y, d.Ident, Magenta)
	}
	for i, w := range wps {
		if i < first-1 {
			continue // behind the legs drawn
		}
		col := color.Color(White)
		if i == active {
			col = Magenta
		}
		v.Wpt(pts[i][0], pts[i][1], w.Ident, col)
	}
}

// DrawFrom is the index of the first leg a map draws, as the navigators
// draw their own maps (nav.Engine.DrawFrom): the active and upcoming legs,
// not the ones already flown. A navigator that sends no leg list, or is not
// flying its plan, gets every leg.
func DrawFrom(sp nav.SharedPlan) int {
	if len(sp.Legs) == 0 || sp.ActiveLeg <= 0 || sp.ActiveLeg >= len(sp.Legs) {
		return 1
	}
	if sp.Direct != nil {
		return sp.ActiveLeg + 1 // the direct-to course replaces the leg to it
	}
	return sp.ActiveLeg
}

// PlanLegs is what a map draws of a plan: its legs with the procedures
// expanded when the navigator sends them, else the en route waypoints.
func PlanLegs(sp nav.SharedPlan) []nav.SharedWaypoint {
	if len(sp.Legs) > 0 {
		return sp.Legs
	}
	return sp.Waypoints
}

// ActiveIndex is the index of the active TO waypoint in PlanLegs, -1 on a
// direct-to or when there is none.
func ActiveIndex(sp nav.SharedPlan) int {
	if sp.Direct != nil {
		return -1
	}
	if len(sp.Legs) > 0 {
		if i := sp.ActiveLeg; i > 0 && i < len(sp.Legs) {
			return i
		}
		return -1
	}
	for i, w := range sp.Waypoints {
		if w.Ident == sp.Active {
			return i
		}
	}
	return -1
}

// Wpt draws a waypoint diamond with its ident.
func (v MapView) Wpt(x, y float64, ident string, col color.Color) {
	if !v.Inside(x, y, 6) {
		return
	}
	v.C.FillPoly([][2]float64{{x, y - 6}, {x + 6, y}, {x, y + 6}, {x - 6, y}}, col)
	if v.Inside(x+9+float64(gfx.TextW(ident, Body)), y, 0) {
		EdgeText(v.C, int(x)+9, int(y)-gfx.LineH(Body)/2, ident, col, Body)
	}
}

// NavFilter is what a map shows of the navigation data: each kind on or
// off, and the largest map range NDBs and intersections show at.
type NavFilter struct {
	Airports, VORs, NDBs, Ints bool
	NDBNM, IntNM               float64
}

// Navaids draws airports, VORs, NDBs and intersections from the navigation
// data, with idents, at ranges up to 40 NM (decluttered beyond, as the
// maps' default declutter does), as f allows.
func (v MapView) Navaids(db *navdb.DB, rangeNM float64, f NavFilter) {
	if db == nil || rangeNM > 40 {
		return
	}
	for _, w := range db.InBox(v.Here, rangeNM*1.5) {
		x, y := v.XY(w.Pos)
		if !v.Inside(x, y, 8) {
			continue
		}
		switch w.Kind {
		case navdb.Intersection:
			if !f.Ints || rangeNM > f.IntNM {
				continue
			}
			c := color.RGBA{0x30, 0xa8, 0xa0, 0xff}
			Tri(v.C, x, y-5, x-5, y+4, x+5, y+4, c)
			EdgeText(v.C, int(x)+7, int(y)-gfx.LineH(Small)/2, w.Ident, White, Small)
		case navdb.Airport:
			if w.Partial || !f.Airports {
				continue
			}
			c := color.RGBA{0x40, 0xc0, 0xff, 0xff}
			v.C.Ring(int(x), int(y), 6, 2, c)
			v.C.ThickLine(int(x)-8, int(y), int(x)+8, int(y), 2, c)
			EdgeText(v.C, int(x)+9, int(y)-gfx.LineH(Small)/2, w.Ident, White, Small)
		case navdb.VOR:
			if !f.VORs {
				continue
			}
			c := color.RGBA{0x40, 0xa0, 0xff, 0xff}
			Outline(v.C, Hexagon(x, y, 7), 2, c)
			v.C.Disc(int(x), int(y), 2, c)
			EdgeText(v.C, int(x)+10, int(y)-gfx.LineH(Small)/2, w.Ident, White, Small)
		case navdb.NDB:
			if !f.NDBs || rangeNM > f.NDBNM {
				continue
			}
			c := color.RGBA{0xc0, 0x80, 0x40, 0xff}
			v.C.Ring(int(x), int(y), 5, 2, c)
			EdgeText(v.C, int(x)+8, int(y)-gfx.LineH(Small)/2, w.Ident, White, Small)
		}
	}
}

// Hexagon is the corners of a VOR's hexagon.
func Hexagon(x, y, r float64) [][2]float64 {
	var p [][2]float64
	for a := 30.0; a < 390; a += 60 {
		px, py := Polar(x, y, r, a)
		p = append(p, [2]float64{px, py})
	}
	return p
}

// TrafficVSArrowFt is the climb or descent rate beyond which a target has
// an arrow.
const TrafficVSArrowFt = 500.0

// Traffic draws traffic targets with their relative altitude in hundreds
// of feet and a climb/descent arrow: a yellow disc for a traffic advisory,
// a filled diamond for proximate traffic, else an open diamond. o is the
// aircraft, for the advisories; with ok false every target is other
// traffic, and ownAlt the GPS altitude they are relative to.
func (v MapView) Traffic(ts []labels.TrafficRec, o Own, ok bool, ownAlt float64) {
	if !ok {
		o = Own{Pos: v.Here, AltFt: ownAlt}
	}
	for _, t := range ts {
		if t.OnGround {
			continue
		}
		x, y := v.XY(geo.LatLon{Lat: t.Lat, Lon: t.Lon})
		if !v.Inside(x, y, 8) {
			continue
		}
		rel := float64(t.AltFt) - ownAlt
		col := color.Color(White)
		switch Classify(o, t) {
		case ThreatTA:
			col = Yellow
			v.C.Disc(int(x), int(y), 7, Yellow)
		case ThreatProximate:
			v.C.FillPoly([][2]float64{{x, y - 8}, {x + 7, y}, {x, y + 8}, {x - 7, y}}, White)
		default:
			Outline(v.C, [][2]float64{{x, y - 8}, {x + 7, y}, {x, y + 8}, {x - 7, y}}, 2, White)
		}
		h := int(math.Round(rel / 100))
		s := strconv.Itoa(h)
		if h >= 0 {
			s = "+" + s
		}
		ty := int(y) - gfx.LineH(Small) - 8
		if h < 0 {
			ty = int(y) + 9
		}
		EdgeText(v.C, int(x)-gfx.TextW(s, Small)/2, ty, s, col, Small)
		if vs := float64(t.VSFpm); math.Abs(vs) >= TrafficVSArrowFt {
			dir := -1.0
			if vs < 0 {
				dir = 1
			}
			v.C.ThickLine(int(x)+12, int(y)-6, int(x)+12, int(y)+6, 2, col)
			Tri(v.C, x+12, y+dir*10, x+8, y+dir*4, x+16, y+dir*4, col)
		}
	}
}

// Terrain colours relative to the aircraft, as a terrain display shades
// them.
var (
	TerrainRed    = color.RGBA{0xa0, 0x18, 0x18, 0xff} // within 100 ft below or above
	TerrainYellow = color.RGBA{0x90, 0x80, 0x10, 0xff} // within 1000 ft below
	TerrainBlack  = color.RGBA{0x10, 0x14, 0x10, 0xff}
)

// TerrainLegend draws a terrain display's legend in r (TXi Terrain Menu >
// Legend, GI 275 Terrain Options > Legend): the colours of terrain
// relative to the aircraft, one row each, on a dark box with a rim of
// colour rim, or none when rim is nil.
func TerrainLegend(c *gfx.Canvas, r image.Rectangle, rim color.Color) {
	c.FillRound(r, 4, color.RGBA{0x00, 0x00, 0x00, 0xd0})
	if rim != nil {
		c.RoundRect(r, 4, 1, rim)
	}
	step := (r.Dy() - 8) / 3
	for i, row := range []struct {
		col   color.Color
		label string
	}{{TerrainRed, "Above -100FT"}, {TerrainYellow, "-100 to -1000FT"}, {TerrainBlack, "Below -1000FT"}} {
		y := r.Min.Y + 6 + i*step
		sw := image.Rect(r.Min.X+8, y, r.Min.X+28, y+20)
		c.Fill(sw, row.col)
		c.Rect(sw, Grey)
		c.Text(sw.Max.X+6, y+2, row.label, White, Small)
	}
}

// Terrain shades the map through the shared terrain renderer
// (gns/terrain/relief), smooth and hill shaded. Topographic shading goes
// from green low through tan to brown high, with the sea (0 ft and below)
// navy blue; relative shading, as on a terrain display, colours terrain red
// within 100 ft below the aircraft or above it and yellow within 1000 ft
// below (altFt is the aircraft's altitude), and leaves water the map
// background.
func (v MapView) Terrain(elev func(geo.LatLon) (float64, bool), altFt float64, relative bool) {
	if elev == nil {
		return
	}
	m := relief.Map{Here: v.Here, X: float64(v.AC.X), Y: float64(v.AC.Y), Up: v.Up, PxPerNM: v.PxPerNM,
		Relief: relief.ReliefTopo}
	r := v.C.Bounds()
	if v.ClipR > 0 {
		cx, cy, r2 := float64(v.ClipC.X), float64(v.ClipC.Y), v.ClipR*v.ClipR
		m.In = func(x, y float64) bool { return (x-cx)*(x-cx)+(y-cy)*(y-cy) <= r2 }
		k := int(math.Ceil(v.ClipR))
		r = r.Intersect(image.Rect(v.ClipC.X-k, v.ClipC.Y-k, v.ClipC.X+k, v.ClipC.Y+k))
	}
	col, key := topo, relief.Key{Tag: terrainTag{v.ClipR, v.ClipC, relative}}
	if relative {
		key.AltFt = altFt
		rel := relief.Relative(altFt, TerrainRed, TerrainYellow, TerrainBlack)
		col = func(ft float64) color.RGBA {
			if ft <= 0 {
				return color.RGBA{} // water
			}
			return rel(ft)
		}
		m.Relief, m.Conservative = relief.ReliefRelative, true
	}
	v.Cache.Draw(v.C, r, m, key, elev, col)
}

// terrainTag tells apart the maps a display draws in one place.
type terrainTag struct {
	clipR    float64
	clipC    image.Point
	relative bool
}

// topoLand is land on a topographic map: green near sea level, tan on the
// hills, brown on the mountains, then grey rock and pale summits (the tan,
// the narrow green coast and the navy sea: TXi trainer).
var topoLand = relief.Ramp([]relief.Stop{
	{Ft: 0, Col: color.RGBA{0x4a, 0x6e, 0x34, 0xff}},
	{Ft: 500, Col: color.RGBA{0x66, 0x7c, 0x3a, 0xff}},
	{Ft: 1500, Col: color.RGBA{0x92, 0x8c, 0x48, 0xff}},
	{Ft: 3000, Col: color.RGBA{0xb4, 0x99, 0x55, 0xff}},
	{Ft: 6000, Col: color.RGBA{0xa8, 0x80, 0x4c, 0xff}},
	{Ft: 9000, Col: color.RGBA{0x90, 0x70, 0x50, 0xff}},
	{Ft: 12000, Col: color.RGBA{0x9c, 0x94, 0x8c, 0xff}},
	{Ft: 15000, Col: color.RGBA{0xd4, 0xd4, 0xd6, 0xff}},
})

// topoSea is the sea on a topographic map.
var topoSea = color.RGBA{0x00, 0x00, 0x83, 0xff}

// topo is the map's topographic shading.
func topo(ft float64) color.RGBA {
	if ft <= 0 {
		return topoSea
	}
	return topoLand(ft)
}

// TopoColour is the map's topographic shade for a terrain height, before
// hill shading.
func TopoColour(h float64) color.RGBA { return topo(h) }

// LerpRGBA mixes a and b: f 0 is a, 1 is b.
func LerpRGBA(a, b color.RGBA, f float64) color.RGBA { return relief.Lerp(a, b, f) }

// AltitudeArc draws the range to altitude arc: where the aircraft reaches
// the selected altitude sel at the present vertical speed and ground
// speed, as a cyan arc across the track ahead.
func (v MapView) AltitudeArc(gsKt, trkTrue, vsFPM, altFt, sel float64) {
	if gsKt < 30 || math.Abs(vsFPM) < 100 || (sel-altFt)/vsFPM <= 0 {
		return
	}
	d := gsKt * (sel - altFt) / vsFPM / 60 * v.PxPerNM
	trk := trkTrue - v.Up
	for a := -14.0; a < 14; a += 2 {
		x0, y0 := Polar(float64(v.AC.X), float64(v.AC.Y), d, trk+a)
		x1, y1 := Polar(float64(v.AC.X), float64(v.AC.Y), d, trk+a+2)
		if v.Inside(x0, y0, 0) && v.Inside(x1, y1, 0) {
			v.C.ThickLine(int(x0), int(y0), int(x1), int(y1), 3, Cyan)
		}
	}
}

// TrackVector draws a line from the aircraft along the ground track as far
// as it flies in sec seconds at the present ground speed.
func (v MapView) TrackVector(gsKt, trkTrue, sec float64) {
	if gsKt < 30 {
		return
	}
	d := gsKt * sec / 3600 * v.PxPerNM
	x, y := Polar(float64(v.AC.X), float64(v.AC.Y), d, trkTrue-v.Up)
	v.Line(float64(v.AC.X), float64(v.AC.Y), x, y, 2, Cyan)
}

// RangeRing draws a dashed ring of radius r round the aircraft with its
// label, on bg.
func RangeRing(c *gfx.Canvas, ac image.Point, r, nm float64, bg color.Color) {
	ringCol := color.RGBA{0xc0, 0xc0, 0xc8, 0xff}
	for a := 0; a < 360; a += 6 {
		x0, y0 := Polar(float64(ac.X), float64(ac.Y), r, float64(a))
		x1, y1 := Polar(float64(ac.X), float64(ac.Y), r, float64(a+3))
		c.ThickLine(int(x0), int(y0), int(x1), int(y1), 3, edge)
		c.Line(int(x0), int(y0), int(x1), int(y1), ringCol)
	}
	lx, ly := Polar(float64(ac.X), float64(ac.Y), r, -45)
	c.TextOn(int(lx)-20, int(ly)-10, RangeText(nm), White, bg, Body)
}

// Ownship draws the white aircraft symbol pointing up.
func Ownship(c *gfx.Canvas, x, y float64) {
	c.FillPoly([][2]float64{{x, y - 16}, {x + 3, y - 6}, {x + 16, y + 2}, {x + 16, y + 5}, {x + 3, y + 2}, {x + 2, y + 11}, {x + 7, y + 15}, {x - 7, y + 15}, {x - 2, y + 11}, {x - 3, y + 2}, {x - 16, y + 5}, {x - 16, y + 2}, {x - 3, y - 6}}, White)
}

// OwnshipTurned draws the aircraft as an arrowhead along hdg (true) on a
// map whose top is up: for north up and track up maps.
func OwnshipTurned(c *gfx.Canvas, x, y, hdg, up float64) {
	nx, ny := Polar(x, y, 16, hdg-up)
	lx, ly := Polar(x, y, 12, hdg-up+140)
	rx, ry := Polar(x, y, 12, hdg-up-140)
	c.FillPoly([][2]float64{{nx, ny}, {lx, ly}, {x, y}, {rx, ry}}, White)
}

// TrafficItems decodes TRAFFIC.
func TrafficItems(items [][]byte) []labels.TrafficRec {
	var out []labels.TrafficRec
	for _, it := range items {
		out = append(out, labels.DecodeTraffic(it))
	}
	return out
}

// Map overlays: airspace boundaries and runways. Airspace comes from the
// user's OpenAir file (navbus.Env); the units' own databases also have
// obstacles and airways, which fshub's open data does not, so those are
// not drawn.

// Ranges, NM, up to which each overlay shows.
const (
	AirspaceMaxNM = 40
	RunwayMaxNM   = 10
)

var (
	asBlue    = color.RGBA{0x40, 0x90, 0xff, 0xff}
	asCyan    = color.RGBA{0x00, 0xbe, 0xdc, 0xff}
	RunwayCol = color.RGBA{0xd8, 0xd8, 0xd8, 0xff} // runways on a map
)

// airspaceStyle is the colour and dash of a class: Class B and TMA solid
// blue, Class C and CTA solid cyan, Class D and CTR dashed blue,
// restricted, prohibited and danger areas dotted blue, MOAs dotted cyan.
// Other classes are not drawn. No class is magenta: magenta is the active
// leg and the course, and a magenta boundary hides them (the GNS and GTN
// use the same colours).
func airspaceStyle(c airspace.Class) (col color.Color, dash float64, ok bool) {
	switch c {
	case airspace.ClassB, airspace.ClassTMA:
		return asBlue, 0, true
	case airspace.ClassC, airspace.ClassCTA:
		return asCyan, 0, true
	case airspace.ClassD, airspace.ClassCTR, airspace.ClassA:
		return asBlue, 10, true
	case airspace.ClassRestricted, airspace.ClassProhibited, airspace.ClassDanger:
		return asBlue, 4, true
	case airspace.ClassMOA:
		return asCyan, 4, true
	}
	return nil, 0, false
}

// Airspace draws the boundaries near the map.
func (v MapView) Airspace(set *airspace.Set, rangeNM float64) {
	if set == nil || rangeNM > AirspaceMaxNM {
		return
	}
	for _, a := range set.InBox(v.Here, rangeNM*1.5) {
		col, dash, ok := airspaceStyle(a.Class)
		if !ok || len(a.Points) < 2 {
			continue
		}
		n := len(a.Points)
		px, py := v.XY(a.Points[n-1])
		for _, p := range a.Points {
			x, y := v.XY(p)
			v.Dashed(px, py, x, y, dash, col)
			px, py = x, y
		}
	}
}

// Dashed draws a segment with dashes of length dash pixels (0: solid).
func (v MapView) Dashed(x0, y0, x1, y1, dash float64, col color.Color) {
	if dash <= 0 {
		v.Line(x0, y0, x1, y1, 2, col)
		return
	}
	l := math.Hypot(x1-x0, y1-y0)
	if l > 4000 { // far off the map
		return
	}
	for s := 0.0; s < l; s += 2 * dash {
		e := math.Min(l, s+dash)
		v.Line(x0+(x1-x0)*s/l, y0+(y1-y0)*s/l, x0+(x1-x0)*e/l, y0+(y1-y0)*e/l, 2, col)
	}
}

// RunwayHeading is the magnetic heading of a runway's first end from its
// name ("16R/34L" -> 160), or false.
func RunwayHeading(name string) (float64, bool) {
	end, _, _ := strings.Cut(name, "/")
	end = strings.TrimRight(end, "LRCW ")
	n, err := strconv.Atoi(end)
	if err != nil || n < 1 || n > 36 {
		return 0, false
	}
	return float64(n * 10), true
}

// Runways draws the airports' runways at short ranges. The database has
// each runway's name and length but not its ends, so a runway is drawn
// through the airport's reference point along the heading its name gives:
// close for a single runway, approximate for parallel and crossing ones.
func (v MapView) Runways(db *navdb.DB, rangeNM float64) {
	if db == nil || rangeNM > RunwayMaxNM {
		return
	}
	for _, w := range db.InBox(v.Here, rangeNM*1.5) {
		if w.Kind != navdb.Airport {
			continue
		}
		mv := w.MagVar
		if math.IsNaN(mv) {
			mv = 0
		}
		for _, r := range w.Runways {
			hdg, ok := RunwayHeading(r.Name)
			if !ok || r.LengthFt <= 0 {
				continue
			}
			half := float64(r.LengthFt) / 2 / 6076.12 // NM
			a := geo.Destination(w.Pos, hdg+mv+180, half)
			b := geo.Destination(w.Pos, hdg+mv, half)
			x0, y0 := v.XY(a)
			x1, y1 := v.XY(b)
			wpx := int(math.Max(3, math.Min(10, float64(max(r.WidthFt, 75))/6076.12*v.PxPerNM)))
			v.Line(x0, y0, x1, y1, wpx, RunwayCol)
		}
	}
}
