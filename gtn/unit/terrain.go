package unit

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// ---- Terrain (pilot's guide section 10, Terrain Proximity) ----
//
// Relative terrain from the user's SRTM tiles (gns/terrain): red for
// terrain above or within 100 ft below the aircraft, yellow for 100 to
// 1000 ft below, nothing lower (guide 10.4). The page shows it track-up
// around the aircraft, all round (360°) or ahead (Arc), with two range
// rings; the Map page can show it as an overlay. Alerting is a simple
// look-ahead along the track (see terrainAlert); it is not TAWS.

// Terrain page ranges: the outer ring.
var terrRanges = []float64{1, 2, 5, 10, 20, 50, 100}

type terrAlert int

const (
	terrNone terrAlert = iota
	terrCaution
	terrWarning
)

type terrainSettings struct {
	arc     bool // Arc view (120°) instead of 360°
	showFPL bool
	legend  bool
	inhibit bool
	rng     int // index into terrRanges
	onMap   bool
	alert   terrAlert
}

func defaultTerrain() terrainSettings { return terrainSettings{rng: 2} } // 5 NM (trainer)

// terrainColor is the relative terrain colour, or nil when more than
// 1000 ft below the aircraft.
func terrainColor(elevFt, altFt float64) color.Color {
	switch {
	case elevFt >= altFt-100:
		return colorRGBA(170, 0, 0)
	case elevFt >= altFt-1000:
		return colorRGBA(200, 170, 0)
	}
	return nil
}

func (u *Unit) terrainAvailable() bool {
	return u.terrain != nil && u.state.Valid && u.terrain.Covered(u.state.Pos)
}

// terrainClearance: the clearance for a caution by flight phase.
func terrainClearance(m nav.Mode) float64 {
	switch m {
	case nav.ModeENR:
		return 700
	case nav.ModeTERM, nav.ModeDPRT:
		return 350
	}
	return 150
}

// terrainAlert looks ahead along the track: a warning when terrain within
// 30 s is within 100 ft of the aircraft's height, a caution when terrain
// within 60 s is inside the flight phase clearance. None on the ground,
// near an airport at low height, or while inhibited.
func (u *Unit) terrainAlert() terrAlert {
	s := u.state
	if u.terr.inhibit || !u.terrainAvailable() || s.GSKt < 30 {
		return terrNone
	}
	if elev, ok := u.terrain.Elevation(s.Pos); ok && s.AltFt-elev < 300 {
		if n := u.nearest[navdb.Airport]; len(n) > 0 && n[0].DistNM < 2 {
			return terrNone
		}
	}
	ahead := func(sec float64) float64 {
		end := geo.Destination(s.Pos, s.TrackTrue, s.GSKt*sec/3600)
		h, ok := u.terrain.MaxAlong([]geo.LatLon{s.Pos, end}, 0.25)
		if !ok {
			return math.Inf(-1)
		}
		return h
	}
	if ahead(30) >= s.AltFt-100 {
		return terrWarning
	}
	if ahead(60) >= s.AltFt-terrainClearance(u.sol.Mode) {
		return terrCaution
	}
	return terrNone
}

// updateTerrainAlert runs with each update; a new alert adds a message.
func (u *Unit) updateTerrainAlert() {
	a := u.terrainAlert()
	if a > u.terr.alert {
		u.msgs = append(u.msgs, map[terrAlert]string{terrCaution: "Terrain caution", terrWarning: "Terrain warning: pull up"}[a])
	}
	u.terr.alert = a
}

// shadeTerrain paints relative terrain into r for a map view, in cells of
// cell pixels (inView limits the area).
func (u *Unit) shadeTerrain(c *gfx.Canvas, v mapView, r image.Rectangle, cell int, inView func(x, y int) bool) {
	s := u.state
	cellNM := float64(cell) / v.pxPerNM
	for y := r.Min.Y; y < r.Max.Y; y += cell {
		for x := r.Min.X; x < r.Max.X; x += cell {
			cx, cy := x+cell/2, y+cell/2
			if inView != nil && !inView(cx, cy) {
				continue
			}
			pt := v.unproject(image.Pt(cx, cy))
			var h float64
			var ok bool
			if cellNM > 0.25 {
				h, ok = u.terrain.MaxNear(pt)
			} else {
				h, ok = u.terrain.Elevation(pt)
			}
			if !ok {
				continue
			}
			if col := terrainColor(h, s.AltFt); col != nil {
				c.Fill(image.Rect(x, y, x+cell, y+cell), col)
			}
		}
	}
}

// ---- Terrain page ----

type terrainPage struct{ menu bool }

func (p *terrainPage) title() string { return "Terrain" }

func (p *terrainPage) keys(u *Unit) frameKeys {
	t := &u.terr
	if p.menu {
		// the menu covers the page: no Menu key and no range keys; Back
		// closes it (trainer)
		return frameKeys{back: &softKey{label: "Back", icon: iconBack, fn: func() { p.menu = false }}}
	}
	return frameKeys{
		menu: &softKey{label: "Menu", icon: iconMenu, fn: func() { p.menu = !p.menu }},
		right: []*softKey{
			{label: "In", icon: iconZoomIn, disabled: t.rng == 0, fn: func() { t.rng-- }},
			{label: "Out", icon: iconZoomOut, disabled: t.rng == len(terrRanges)-1, fn: func() { t.rng++ }},
		},
	}
}

func (p *terrainPage) knob(u *Unit, k Knob, n int) {
	if k == Small {
		u.terr.rng = clamp(u.terr.rng-n, 0, len(terrRanges)-1)
	}
}

// terrainGeometry: the aircraft point and outer ring radius (trainer: the
// aircraft in the middle, rings at the range and half of it).
func (u *Unit) terrainGeometry(r image.Rectangle) (image.Point, float64) {
	if u.terr.arc {
		acft := image.Pt(r.Min.X+r.Dx()/2, r.Max.Y-24)
		return acft, float64(acft.Y - r.Min.Y - 16)
	}
	return image.Pt(r.Min.X+r.Dx()/2, r.Min.Y+128), 94
}

func (p *terrainPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	t := &u.terr
	s := u.state
	acft, ring := u.terrainGeometry(r)
	rng := terrRanges[t.rng]
	half := 180.0
	if t.arc {
		half = 60
	}
	v := mapView{r: r, centre: acft, pxPerNM: ring / rng, rotation: s.TrackTrue, pos: s.Pos}
	inView := func(x, y int) bool {
		dx, dy := float64(x-acft.X), float64(y-acft.Y)
		a := math.Atan2(dx, -dy) * 180 / math.Pi
		return math.Abs(a) <= half
	}
	if u.terrainAvailable() {
		u.shadeTerrain(c, v, r, 3, inView)
		if t.showFPL {
			u.drawRoute(c, v)
		}
	}
	// range rings: the range and half of it
	for _, f := range []float64{1, 0.5} {
		rr := ring * f
		if t.arc {
			for deg := -half; deg < half; deg += 2 {
				a1, a2 := deg*math.Pi/180, (deg+2)*math.Pi/180
				c.ThickLine(acft.X+int(rr*math.Sin(a1)), acft.Y-int(rr*math.Cos(a1)), acft.X+int(rr*math.Sin(a2)), acft.Y-int(rr*math.Cos(a2)), 2, white)
			}
		} else {
			c.Ring(acft.X, acft.Y, int(rr), 2, white)
		}
		num, unit := u.mapRangeLabel(rng * f)
		lx, ly := acft.X-int(rr*0.6), acft.Y-int(rr*0.8)-8
		drawValueUnit(c, lx, ly, num, unit, white, gfx.Label, 1)
	}
	if t.arc {
		for _, deg := range []float64{-half, half} {
			a := deg * math.Pi / 180
			c.Line(acft.X, acft.Y, acft.X+int(ring*math.Sin(a)), acft.Y-int(ring*math.Cos(a)), dim)
		}
	}
	if s.Valid {
		drawAircraft(c, acft, 0)
	}

	// title tag, orientation, GSL, north arrow
	tag := image.Rect(r.Min.X, r.Min.Y, r.Min.X+110, r.Min.Y+24)
	c.FillRound(tag, 4, black)
	drawIcon(c, iconTerrain, image.Rect(tag.Min.X+6, tag.Min.Y+3, tag.Min.X+26, tag.Min.Y+21), false)
	c.Text(tag.Min.X+30, tag.Min.Y+4, "Terrain", white, gfx.Body)
	ot := image.Rect(r.Max.X-110, r.Min.Y, r.Max.X, r.Min.Y+24)
	c.FillRound(ot, 4, black)
	c.TextC(ot.Min.X+ot.Dx()/2, ot.Min.Y+4, "TRK UP", white, gfx.Body)
	gx := r.Max.X - 55
	c.TextC(gx, r.Min.Y+40, "GSL", white, gfx.Label)
	gsl := "_____"
	if s.Valid {
		gsl = fmt.Sprintf("%.0f", math.Round(s.AltFt/20)*20)
	}
	drawValueUnit(c, gx, r.Min.Y+56, gsl, "FT", white, gfx.Ident, 1)
	nx, ny := float64(r.Min.X+30), float64(r.Min.Y+60)
	na := -s.TrackTrue * math.Pi / 180
	pt := func(d, off float64) [2]float64 {
		return [2]float64{nx + d*math.Sin(na+off), ny - d*math.Cos(na+off)}
	}
	c.FillPoly([][2]float64{pt(15, 0), pt(10, 2.4), pt(10, -2.4)}, white)

	mode := "TERRAIN"
	if t.inhibit {
		mode = "TER INH"
	}
	mb := image.Rect(r.Max.X-90, r.Max.Y-24, r.Max.X, r.Max.Y)
	c.FillRound(mb, 4, black)
	c.TextC(mb.Min.X+mb.Dx()/2, mb.Min.Y+4, mode, white, gfx.Body)

	switch {
	case u.terrain == nil:
		p.banner(c, r, "No terrain data")
	case !u.terrainAvailable():
		p.banner(c, r, "Terrain Not Available")
	}
	if t.legend {
		p.drawLegend(c, r)
	}
	if p.menu {
		p.drawMenu(u, c, r)
	}
}

func (p *terrainPage) banner(c *gfx.Canvas, r image.Rectangle, s string) {
	w := gfx.TextW(s, gfx.Body) + 16
	b := image.Rect(r.Min.X+(r.Dx()-w)/2, r.Min.Y+170, r.Min.X+(r.Dx()+w)/2, r.Min.Y+194)
	c.FillRound(b, 4, yellow)
	c.TextC(b.Min.X+b.Dx()/2, b.Min.Y+4, s, black, gfx.Body)
}

func (p *terrainPage) drawLegend(c *gfx.Canvas, r image.Rectangle) {
	b := image.Rect(r.Min.X+4, r.Max.Y-78, r.Min.X+150, r.Max.Y-4)
	c.FillRound(b, 4, black)
	c.RoundRect(b, 4, 1, keyRim)
	rows := []struct {
		col color.Color
		s   string
	}{{terrainColor(0, 0), "Within 100 FT"}, {terrainColor(0, 500), "100 - 1000 FT"}, {black, "Below 1000 FT"}}
	for i, row := range rows {
		y := b.Min.Y + 6 + i*22
		c.Fill(image.Rect(b.Min.X+8, y+2, b.Min.X+26, y+16), row.col)
		c.Rect(image.Rect(b.Min.X+8, y+2, b.Min.X+26, y+16), keyRim)
		c.Text(b.Min.X+32, y, row.s, white, gfx.Label)
	}
}

// drawMenu is the Terrain Menu: View 360°/Arc, Flight Plan and Legend
// layers, TAWS (here: alert) Inhibit (trainer).
func (p *terrainPage) drawMenu(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	t := &u.terr
	mr := image.Rect(r.Min.X+2, r.Min.Y+14, r.Max.X-2, r.Max.Y-2)
	c.FillRound(mr, 8, black)
	c.RoundRect(mr, 8, 1, keyRim)
	u.block(mr)
	c.TextC(mr.Min.X+mr.Dx()/2, mr.Min.Y+4, "Terrain Menu", white, gfx.Body)
	c.TextC(mr.Min.X+100, mr.Min.Y+28, "View", label, gfx.Body)
	c.TextC(mr.Min.X+290, mr.Min.Y+28, "Layers", label, gfx.Body)
	k := func(x, y, w int) image.Rectangle {
		return image.Rect(mr.Min.X+x, mr.Min.Y+y, mr.Min.X+x+w, mr.Min.Y+y+64)
	}
	u.toggleKey(c, k(10, 50, 88), "360°", !t.arc, true, func() { t.arc = false })
	u.toggleKey(c, k(104, 50, 88), "Arc", t.arc, true, func() { t.arc = true })
	u.toggleKey(c, k(210, 50, 92), "Flight\nPlan", t.showFPL, true, func() { t.showFPL = !t.showFPL })
	lg := "Off"
	if t.legend {
		lg = "On"
	}
	u.valueKey(c, k(308, 50, 92), "Legend", lg, "", true, func() { t.legend = !t.legend })
	c.TextC(mr.Min.X+mr.Dx()/2, mr.Min.Y+124, "Alerts", label, gfx.Body)
	u.toggleKey(c, k(150, 146, 112), "Terrain\nInhibit", t.inhibit, true, func() {
		t.inhibit = !t.inhibit
		if t.inhibit {
			t.alert = terrNone
		}
	})
}

// drawRoute draws the active flight plan or direct-to line on a view: the
// active and upcoming legs, not the legs already flown (nav.Engine.DrawFrom).
func (u *Unit) drawRoute(c *gfx.Canvas, v mapView) {
	if fp := u.Nav.Plan(); fp != nil && len(fp.Waypoints) > 1 {
		active := u.Nav.ActiveIndex()
		ptk := u.Nav.ParallelTrack()
		for i := u.Nav.DrawFrom(); i < len(fp.Waypoints); i++ {
			col := white
			if i == active && u.Nav.DirectTarget() == nil {
				col = magenta
			}
			p0, p1 := fp.Waypoints[i-1].Pos, fp.Waypoints[i].Pos
			if u.Nav.PTKLeg(i) {
				// PG 3-37: the offset track magenta, the original course gray
				side := 90.0
				if ptk < 0 {
					side = -90
				}
				brg := geo.Bearing(p0, p1)
				a := v.project(geo.Destination(p0, geo.Norm360(brg+side), math.Abs(ptk)))
				b := v.project(geo.Destination(p1, geo.Norm360(brg+side), math.Abs(ptk)))
				pc := white
				if i == active {
					pc = magenta
				}
				c.ThickLine(a.X, a.Y, b.X, b.Y, 3, pc)
				col = dim
			}
			a, b := v.project(p0), v.project(p1)
			c.ThickLine(a.X, a.Y, b.X, b.Y, 3, col)
		}
	}
	if d := u.Nav.DirectTarget(); d != nil {
		a, b := v.project(u.Nav.DirectOrigin()), v.project(d.Pos)
		c.ThickLine(a.X, a.Y, b.X, b.Y, 3, magenta)
	}
}
