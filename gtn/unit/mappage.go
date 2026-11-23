package unit

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
)

// Map ranges: the distance to the range ring. The steps follow the guide's
// Map Setup range tables (1000 ft, 1500 ft, 2500 ft, 0.5, 0.75, 1, 1.5,
// 2.5, 4, 5, 7.5, 10, 15, 25, 40, 50, 75, 100, 150 NM ...).
var mapRanges = []float64{500.0 / 6076, 1000.0 / 6076, 1500.0 / 6076, 2500.0 / 6076, 0.5, 0.75, 1, 1.5, 2.5, 4, 5, 7.5,
	10, 15, 25, 40, 50, 75, 100, 150, 250, 400, 500, 750, 1000}

// defaultMapRange: 5 NM.
const defaultMapRange = 10

// Feature ranges (largest map range each is drawn at). The guide lists the
// choices; these defaults are a reasonable set, not read from the trainer.
var mapKindRange = map[navdb.Kind]float64{
	navdb.Airport: 50, navdb.VOR: 50, navdb.NDB: 7.5, navdb.Intersection: 5, navdb.User: 25,
}

// fmtRange formats a map range as on the trainer's ring label ("1500FT", "5NM").
func fmtRange(nm float64) (string, string) {
	if nm < 0.45 {
		return fmt.Sprintf("%.0f", math.Round(nm*6076/100)*100), "FT"
	}
	if nm < 1 || nm != math.Trunc(nm) {
		return fmt.Sprintf("%g", nm), "NM"
	}
	return fmt.Sprintf("%.0f", nm), "NM"
}

// mapView projects positions onto the screen.
type mapView struct {
	r        image.Rectangle
	centre   image.Point // pixel of pos
	pxPerNM  float64
	rotation float64 // degrees true at the top
	pos      geo.LatLon
}

func (v mapView) project(p geo.LatLon) image.Point {
	d := geo.Distance(v.pos, p)
	a := (geo.Bearing(v.pos, p) - v.rotation) * math.Pi / 180
	return image.Pt(v.centre.X+int(math.Round(d*math.Sin(a)*v.pxPerNM)), v.centre.Y-int(math.Round(d*math.Cos(a)*v.pxPerNM)))
}

// unproject is the position under screen pixel pt.
func (v mapView) unproject(pt image.Point) geo.LatLon {
	dx, dy := float64(pt.X-v.centre.X), float64(v.centre.Y-pt.Y)
	d := math.Hypot(dx, dy) / v.pxPerNM
	if d == 0 {
		return v.pos
	}
	brg := math.Atan2(dx, dy)*180/math.Pi + v.rotation
	return geo.Destination(v.pos, geo.Norm360(brg), d)
}

// ---- Map page ----

// map orientation (Map Setup)
const (
	orientTrackUp = iota
	orientNorthUp
)

type mapPage struct {
	panned bool       // pan mode: map centred on pan, not the aircraft
	pan    geo.LatLon // pan centre
	menu   bool       // Map Menu shown
}

// map geometry, measured from the trainer
var (
	mapCentre = image.Pt(273, 135)
	mapRingR  = 100
)

func (p *mapPage) title() string { return "Map" }

func (p *mapPage) keys(u *Unit) frameKeys {
	fk := frameKeys{
		menu: &softKey{label: "Menu", icon: iconMenu, fn: func() { p.menu = !p.menu }},
		right: []*softKey{
			{label: "In", icon: iconZoomIn, disabled: u.mapRange == 0, fn: func() { u.zoom(-1) }},
			{label: "Out", icon: iconZoomOut, disabled: u.mapRange == len(mapRanges)-1, fn: func() { u.zoom(1) }},
		},
	}
	if p.panned {
		// guide: "To leave Pan Mode, touch the Back key"
		fk.back = &softKey{label: "Back", icon: iconBack, fn: func() { p.panned = false }}
	}
	return fk
}

func (u *Unit) zoom(d int) { u.mapRange = clamp(u.mapRange+d, 0, len(mapRanges)-1) }

// knob: the small knob changes the range (not confirmed on the trainer,
// whose knob could not be turned from outside).
func (p *mapPage) knob(u *Unit, k Knob, n int) {
	if k == Small {
		u.zoom(-n)
	}
}

func (u *Unit) mapRotation() (float64, string) {
	if u.mapOrient == orientNorthUp || !u.state.Valid {
		return 0, "NORTH UP"
	}
	return u.state.TrackTrue, "TRK UP"
}

func (p *mapPage) view(u *Unit, r image.Rectangle) mapView {
	rot, _ := u.mapRotation()
	v := mapView{r: r, centre: mapCentre, pxPerNM: float64(mapRingR) / mapRanges[u.mapRange], rotation: rot, pos: u.state.Pos}
	if p.panned {
		v.pos = p.pan
	}
	return v
}

func (p *mapPage) drag(u *Unit, x, y, dx, dy int) {
	if !u.state.Valid || p.menu {
		return
	}
	v := p.view(u, mainRect)
	if !p.panned {
		p.panned, p.pan = true, u.state.Pos
		v.pos = p.pan
	}
	// the map follows the finger: the new centre is what was at centre - delta
	p.pan = v.unproject(image.Pt(v.centre.X-dx, v.centre.Y-dy))
}

func (p *mapPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	if !u.state.Valid {
		drawCaption(c, r, "No GPS Position", yellow, gfx.Body)
		return
	}
	v := p.view(u, r)
	u.drawMap(c, v, mapRanges[u.mapRange])
	acft := v.project(u.state.Pos)
	if !p.panned {
		acft = v.centre
	}
	// range ring with compass marks around the aircraft
	c.Ring(acft.X, acft.Y, mapRingR, 1, white)
	for _, m := range []struct {
		brg float64
		s   string
	}{{0, "N"}, {90, "E"}, {180, "S"}, {270, "W"}} {
		a := (m.brg - v.rotation) * math.Pi / 180
		x := acft.X + int(float64(mapRingR-10)*math.Sin(a))
		y := acft.Y - int(float64(mapRingR-10)*math.Cos(a))
		c.TextC(x, y-gfx.LineH(gfx.Label)/2, m.s, white, gfx.Label)
	}
	num, unit := fmtRange(mapRanges[u.mapRange])
	lx, ly := acft.X+int(float64(mapRingR)*0.71), acft.Y+int(float64(mapRingR)*0.71)
	c.Fill(image.Rect(lx-26, ly-9, lx+36, ly+9), black)
	drawValueUnit(c, lx+5, ly-8, num, unit, white, gfx.Label, 1)
	drawAircraft(c, acft, geo.Norm180(u.state.TrackTrue-v.rotation))

	// orientation
	_, orient := u.mapRotation()
	ox, oy := r.Min.X+30, r.Min.Y+122
	na := -v.rotation * math.Pi / 180
	tip := [2]float64{float64(ox) + 14*math.Sin(na), float64(oy) - 14*math.Cos(na)}
	left := [2]float64{float64(ox) + 9*math.Sin(na-2.4), float64(oy) - 9*math.Cos(na-2.4)}
	right := [2]float64{float64(ox) + 9*math.Sin(na+2.4), float64(oy) - 9*math.Cos(na+2.4)}
	c.FillPoly([][2]float64{tip, right, left}, white)
	c.TextC(ox, oy+14, orient, white, gfx.Label)

	// corner fields
	corner := []image.Point{{r.Min.X + 55, r.Min.Y + 6}, {r.Max.X - 58, r.Min.Y + 6},
		{r.Min.X + 55, r.Max.Y - 58}, {r.Max.X - 58, r.Max.Y - 58}}
	for i, pt := range corner {
		f := u.mapFields[i]
		c.TextC(pt.X, pt.Y, f.label(), white, gfx.Label)
		num, unit := f.value(u)
		drawValueUnit(c, pt.X, pt.Y+17, num, unit, white, gfx.Value, 1)
		i := i
		u.hit(image.Rect(pt.X-55, pt.Y-4, pt.X+55, pt.Y+50), func() {
			u.push(&fieldPage{target: &u.mapFields[i], def: defaultMapFields[i]})
		})
	}
	if p.panned {
		d := geo.Distance(u.state.Pos, p.pan)
		brg := geo.Norm360(geo.Bearing(u.state.Pos, p.pan) - u.state.MagVar)
		txt := fmt.Sprintf("%s°  %s NM", fmtDeg(brg), fmtNM(d))
		c.FillRound(image.Rect(r.Min.X+120, r.Max.Y-24, r.Max.X-120, r.Max.Y-3), 4, color.RGBA{0, 0, 0, 255})
		c.TextC(r.Min.X+r.Dx()/2, r.Max.Y-22, txt, cyan, gfx.Body)
		c.Ring(v.centre.X, v.centre.Y, 6, 1, cyan)
	}
	if p.menu {
		p.drawMenu(u, c, r)
	}
}

func (p *mapPage) drawMenu(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	mr := image.Rect(r.Min.X+90, r.Min.Y+30, r.Max.X-90, r.Max.Y-30)
	c.FillRound(mr, 6, slateDk)
	c.RoundRect(mr, 6, 1, keyRim)
	u.block(mr)
	c.TextC(mr.Min.X+mr.Dx()/2, mr.Min.Y+5, "Map Menu", white, gfx.Body)
	_, orient := u.mapRotation()
	k1 := image.Rect(mr.Min.X+10, mr.Min.Y+30, mr.Max.X-10, mr.Min.Y+30+60)
	drawKeyFace(c, k1, false)
	c.TextC(k1.Min.X+k1.Dx()/2, k1.Min.Y+8, "Orientation", white, gfx.Body)
	c.TextC(k1.Min.X+k1.Dx()/2, k1.Min.Y+30, map[bool]string{true: "North Up", false: "Track Up"}[orient == "NORTH UP"], cyan, gfx.Body)
	u.hit(k1, func() { u.mapOrient = 1 - u.mapOrient })
	k2 := image.Rect(mr.Min.X+10, k1.Max.Y+8, mr.Max.X-10, mr.Max.Y-10)
	drawKeyFace(c, k2, false)
	drawCaption(c, k2, "Restore User Fields", white, gfx.Body)
	u.hit(k2, func() { u.mapFields = defaultMapFields; p.menu = false })
}

// drawMap draws waypoints, the flight plan / direct-to course and labels.
// ring is the map range, which decides the waypoint types shown.
func (u *Unit) drawMap(c *gfx.Canvas, v mapView, ring float64) {
	rangeNM := float64(v.r.Dx()) / v.pxPerNM
	for _, k := range []navdb.Kind{navdb.Airport, navdb.VOR, navdb.NDB, navdb.Intersection, navdb.User} {
		if ring > mapKindRange[k] {
			continue
		}
		for _, n := range u.DB.Nearest(v.pos, k, 400, rangeNM, nil) {
			pt := v.project(n.W.Pos)
			if !pt.In(v.r) {
				continue
			}
			drawWaypointSymbol(c, pt, n.W)
			c.Text(pt.X+8, pt.Y-14, n.W.Ident, white, gfx.Label)
		}
	}
	// flight plan legs: the active leg magenta, others white
	if fp := u.Nav.Plan(); fp != nil && len(fp.Waypoints) > 1 {
		active := u.Nav.ActiveIndex()
		for i := 1; i < len(fp.Waypoints); i++ {
			col := white
			if i == active && u.Nav.DirectTarget() == nil {
				col = magenta
			}
			a, b := v.project(fp.Waypoints[i-1].Pos), v.project(fp.Waypoints[i].Pos)
			c.ThickLine(a.X, a.Y, b.X, b.Y, 3, col)
		}
	}
	if d := u.Nav.DirectTarget(); d != nil {
		a, b := v.project(u.Nav.DirectOrigin()), v.project(d.Pos)
		c.ThickLine(a.X, a.Y, b.X, b.Y, 3, magenta)
	}
}

// drawWaypointSymbol draws the map symbol for w at pt.
func drawWaypointSymbol(c *gfx.Canvas, pt image.Point, w *navdb.Waypoint) {
	sz := map[navdb.Kind]int{navdb.Airport: 8, navdb.VOR: 7, navdb.NDB: 7, navdb.Intersection: 5, navdb.User: 4}[w.Kind]
	ic := map[navdb.Kind]icon{navdb.Airport: iconAirport, navdb.VOR: iconVOR, navdb.NDB: iconNDB, navdb.Intersection: iconInt, navdb.User: iconUser}[w.Kind]
	drawIcon(c, ic, image.Rect(pt.X-sz, pt.Y-sz, pt.X+sz, pt.Y+sz), false)
}

// drawAircraft draws the ownship symbol pointing hdg degrees (screen).
func drawAircraft(c *gfx.Canvas, p image.Point, hdg float64) {
	drawPlane(c, p.X, p.Y, 18, hdg, color.RGBA{0, 0, 0, 255})
	drawPlane(c, p.X, p.Y, 16, hdg, white)
}

// ---- data field selection ----

// fieldPage chooses the data shown in a user field (guide: "Select User
// Fields" page; a grid of field types).
type fieldPage struct {
	target *field
	def    field
	top    int
}

func (p *fieldPage) title() string { return "Select Field Type" }

func (p *fieldPage) keys(u *Unit) frameKeys {
	return frameKeys{back: &softKey{label: "Cancel", icon: iconCancel, fn: u.back}}
}

func (p *fieldPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	drawTitle(c, r, iconNone, "Select Field Type")
	const cols = 4
	w, h := 96, 46
	for i := 0; i < int(fieldCount); i++ {
		col, row := i%cols, i/cols
		kr := image.Rect(r.Min.X+12+col*(w+6), r.Min.Y+28+row*(h+6), r.Min.X+12+col*(w+6)+w, r.Min.Y+28+row*(h+6)+h)
		f := field(i)
		sel := f == *p.target
		drawKeyFace(c, kr, sel)
		col2 := white
		if sel {
			col2 = black
		}
		drawCaption(c, kr, f.label(), col2, gfx.Body)
		u.hit(kr, func() { *p.target = f; u.back() })
	}
}
