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
	x, y := geo.Offset(v.pos, p, v.rotation)
	return image.Pt(v.centre.X+int(math.Round(x*v.pxPerNM)), v.centre.Y-int(math.Round(y*v.pxPerNM)))
}

// unproject is the position under screen pixel pt.
func (v mapView) unproject(pt image.Point) geo.LatLon {
	return geo.FromOffset(v.pos, float64(pt.X-v.centre.X)/v.pxPerNM, float64(v.centre.Y-pt.Y)/v.pxPerNM, v.rotation)
}

// ---- Map page ----

// map orientation (Map Setup)
const (
	orientTrackUp = iota
	orientNorthUp
)

type mapPage struct {
	panned   bool            // pan mode: map centred on pan, not the aircraft
	pan      geo.LatLon      // pan centre: the cursor
	menu     bool            // Map Menu shown
	overlays bool            // GTN: Map Overlays window over the menu
	config   bool            // GTN: Change User Fields
	sel      *navdb.Waypoint // symbol under the cursor in pan mode
}

// Map geometry is per model (geometry.mapCentre, mapRingR), measured from
// each trainer: the GNC 355 puts the aircraft near the bottom of its shorter
// map, so more of the view is ahead.

func (p *mapPage) title() string { return "Map" }

func (p *mapPage) keys(u *Unit) frameKeys {
	if u.model != GNC355 {
		// trainer: the menu and configuring take Menu and the zoom keys away
		switch {
		case p.overlays:
			return frameKeys{back: &softKey{label: "Back", icon: iconBack, fn: func() { p.overlays = false }}}
		case p.menu:
			return frameKeys{back: &softKey{label: "Back", icon: iconBack, fn: func() { p.menu = false }}}
		case p.config:
			return frameKeys{back: &softKey{label: "Back", icon: iconBack, fn: func() { p.config = false }}}
		}
	}
	fk := frameKeys{
		menu: &softKey{label: "Menu", icon: iconMenu, fn: func() { p.menu = !p.menu }},
		right: []*softKey{
			{label: "In", icon: iconZoomIn, disabled: u.mapRange == 0, fn: func() { u.zoom(-1) }},
			{label: "Out", icon: iconZoomOut, disabled: u.mapRange == len(mapRanges)-1, fn: func() { u.zoom(1) }},
		},
	}
	if p.panned {
		// guide: "To leave Pan Mode, touch the Back key"
		fk.back = &softKey{label: "Back", icon: iconBack, fn: func() { p.panned, p.sel = false, nil }}
		// CRG "Pan Mode": the Waypoint Info key shows the symbol under the
		// cursor, or "Create Waypoint" over open map
		if w := p.sel; w != nil {
			fk.menu = &softKey{label: "Info", icon: iconWptInfo, fn: func() { u.push(u.wptInfoPage(w)) }}
		} else {
			pos := p.pan
			fk.menu = &softKey{label: "Create\nWpt", icon: iconUser, fn: func() { u.push(newUserWptPage(u, pos)) }}
		}
	}
	return fk
}

// tap enters pan mode with the cursor where the map was touched.
func (p *mapPage) tap(u *Unit, pt image.Point) {
	if !u.state.Valid || p.menu || p.config {
		return
	}
	v := p.view(u, u.g.main)
	p.pan, p.panned = v.unproject(pt), true
	p.sel = nil
	best := 12.0 // pixels
	for _, d := range u.mapDrawn {
		if dist := math.Hypot(float64(d.pt.X-pt.X), float64(d.pt.Y-pt.Y)); dist <= best {
			best, p.sel = dist, d.w
		}
	}
	if p.sel != nil {
		p.pan = p.sel.Pos // the cursor snaps to the symbol
	}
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
	// Map Setup North Up Above: track up turns north up at long ranges
	above := u.model != GNC355 && u.mapSet.northUpAbove > 0 && mapRanges[u.mapRange] > u.mapSet.northUpAbove
	if u.mapOrient == orientNorthUp || !u.state.Valid || above {
		return 0, "NORTH UP"
	}
	return u.state.TrackTrue, "TRK UP"
}

func (p *mapPage) view(u *Unit, r image.Rectangle) mapView {
	rot, _ := u.mapRotation()
	v := mapView{r: r, centre: u.g.mapCentre, pxPerNM: float64(u.g.mapRingR) / mapRanges[u.mapRange], rotation: rot, pos: u.state.Pos}
	if p.panned {
		v.pos = p.pan
	}
	return v
}

func (p *mapPage) drag(u *Unit, x, y, dx, dy int) {
	if !u.state.Valid || p.menu || p.config {
		return
	}
	v := p.view(u, u.g.main)
	if !p.panned {
		p.panned, p.pan = true, u.state.Pos
		v.pos = p.pan
	}
	// the map follows the finger: the new centre is what was at centre - delta
	p.pan = v.unproject(image.Pt(v.centre.X-dx, v.centre.Y-dy))
}

// mapSuspKey is the SUSP / UNSUSP key on the Map page (trainer, scaled).
var mapSuspKey = image.Rect(403, 181, 474, 244)

func (p *mapPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	if !u.state.Valid {
		drawCaption(c, r, "No GPS Position", yellow, gfx.Body)
		p.drawWindows(u, c, r)
		return
	}
	v := p.view(u, r)
	// touching the map (not a field or key, drawn later) moves the cursor
	u.hit(r, func() { p.tap(u, u.touchPt) })
	if u.terr.onMap && u.terrainAvailable() {
		u.shadeTerrain(c, v, r, nil, "map")
	}
	if u.mapAirspace {
		u.drawAirspace(c, v, mapRanges[u.mapRange])
	}
	u.drawMap(c, v, mapRanges[u.mapRange])
	if u.trfc.overlay {
		u.drawTrafficOverlay(c, v, r)
	}
	acft := v.project(u.state.Pos)
	if !p.panned {
		acft = v.centre
	}
	// range ring with compass marks around the aircraft
	ringR := u.g.mapRingR
	if !u.mapSet.noRing { // Map Setup NAV Range Ring
		c.Ring(acft.X, acft.Y, ringR, 1, white)
		for _, m := range []struct {
			brg float64
			s   string
		}{{0, "N"}, {90, "E"}, {180, "S"}, {270, "W"}} {
			a := geo.Rad(m.brg - v.rotation)
			x := acft.X + int(float64(ringR-10)*math.Sin(a))
			y := acft.Y - int(float64(ringR-10)*math.Cos(a))
			c.TextC(x, y-gfx.LineH(gfx.Label)/2, m.s, white, gfx.Label)
		}
		num, unit := u.mapRangeLabel(mapRanges[u.mapRange])
		lx, ly := acft.X+int(float64(ringR)*0.71), acft.Y+int(float64(ringR)*0.71)
		if u.model == GNC355 {
			// GNC trainer: the range label sits on the ring up and to the left
			lx, ly = acft.X-int(float64(ringR)*0.71), acft.Y-int(float64(ringR)*0.71)
		}
		c.Fill(image.Rect(lx-26, ly-9, lx+36, ly+9), black)
		drawValueUnit(c, lx+5, ly-8, num, unit, white, gfx.Label, 1)
	}
	drawAircraft(c, acft, geo.Norm180(u.state.TrackTrue-v.rotation))

	// orientation
	_, orient := u.mapRotation()
	ox, oy := r.Min.X+30, r.Min.Y+122
	if u.model == GNC355 {
		ox, oy = r.Min.X+30, r.Min.Y+70 // between the left corner fields
	}
	na := geo.Rad(-v.rotation)
	tip := [2]float64{float64(ox) + 14*math.Sin(na), float64(oy) - 14*math.Cos(na)}
	left := [2]float64{float64(ox) + 9*math.Sin(na-2.4), float64(oy) - 9*math.Cos(na-2.4)}
	right := [2]float64{float64(ox) + 9*math.Sin(na+2.4), float64(oy) - 9*math.Cos(na+2.4)}
	c.FillPoly([][2]float64{tip, right, left}, white)
	c.TextC(ox, oy+14, orient, white, gfx.Label)

	// corner fields
	corner := []image.Point{{r.Min.X + 55, r.Min.Y + 6}, {r.Max.X - 58, r.Min.Y + 6},
		{r.Min.X + 55, r.Max.Y - 58}, {r.Max.X - 58, r.Max.Y - 58}}
	if u.model == GNC355 {
		corner[2].Y, corner[3].Y = r.Min.Y+100, r.Min.Y+100
	}
	susp := u.obsLabel()
	if u.model == GNC355 || p.panned || p.menu || p.config {
		susp = "OBS"
	}
	for i, pt := range corner {
		if i == 3 && susp != "OBS" {
			// trainer: the key takes the place of the lower right field
			u.drawSuspKey(c, mapSuspKey, susp)
			break
		}
		f := u.mapFields[i]
		c.TextC(pt.X, pt.Y, f.label(), white, gfx.Label)
		num, unit := f.value(u)
		drawValueUnit(c, pt.X, pt.Y+17, num, unit, white, gfx.Value, 1)
		if u.model == GNC355 {
			i := i
			u.hit(image.Rect(pt.X-55, pt.Y-4, pt.X+55, pt.Y+50), func() {
				u.push(&fieldPage{target: &u.mapFields[i], def: defaultMapFields[i]})
			})
		}
	}
	if p.panned {
		d := geo.Distance(u.state.Pos, p.pan)
		brg := geo.Norm360(geo.Bearing(u.state.Pos, p.pan) - u.state.MagVar)
		txt := fmt.Sprintf("%s%s  %s %s", u.fmtAngle(brg+u.state.MagVar, u.state.MagVar), u.angleU(), u.fmtDist(d), u.distU())
		if p.sel != nil {
			txt = p.sel.Ident + "  " + txt
		}
		c.FillRound(image.Rect(r.Min.X+100, r.Max.Y-24, r.Max.X-100, r.Max.Y-3), 4, color.RGBA{0, 0, 0, 255})
		c.TextC(r.Min.X+r.Dx()/2, r.Max.Y-22, txt, cyan, gfx.Body)
		if p.sel != nil {
			c.RoundRect(image.Rect(v.centre.X-12, v.centre.Y-12, v.centre.X+12, v.centre.Y+12), 3, 2, cyan)
		} else {
			// cross-hair cursor
			c.ThickLine(v.centre.X-10, v.centre.Y, v.centre.X+10, v.centre.Y, 2, cyan)
			c.ThickLine(v.centre.X, v.centre.Y-10, v.centre.X, v.centre.Y+10, 2, cyan)
		}
	}
	p.drawWindows(u, c, r)
}

// drawWindows draws the Map Menu or Change User Fields over the map.
func (p *mapPage) drawWindows(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	switch {
	case p.menu && u.model != GNC355:
		p.drawMenuGTN(u, c, r)
	case p.menu:
		p.drawMenu(u, c, r)
	case p.config:
		p.drawConfig(u, c, r)
	}
}

func (p *mapPage) drawMenu(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	mr := image.Rect(r.Min.X+20, r.Min.Y+4, r.Max.X-20, r.Max.Y-4)
	c.FillRound(mr, 6, slateDk)
	c.RoundRect(mr, 6, 1, keyRim)
	u.block(mr)
	c.TextC(mr.Min.X+mr.Dx()/2, mr.Min.Y+4, "Map Menu", white, gfx.Body)
	_, orient := u.mapRotation()
	k := mapMenuKey
	if u.model == GNC355 {
		k = gncMapMenuKey
	}
	// Map Setup and Map Detail (guide 8.1): detail 0 shows the most
	u.drawKey(c, k(2, 0), &softKey{label: "Map Setup", icon: iconMap, fn: func() { p.menu = false; u.push(&gncMapSetupPage{}) }})
	u.valueKey(c, k(2, 1), "Map Detail", fmt.Sprintf("%d", u.mapSet.detail), "", true, func() {
		u.mapSet.detail = (u.mapSet.detail + 1) % 4
	})
	u.valueKey(c, k(0, 0), "Orientation", map[bool]string{true: "North Up", false: "Track Up"}[orient == "NORTH UP"], "", true,
		func() { u.mapOrient = 1 - u.mapOrient })
	u.drawKey(c, k(1, 0), &softKey{label: "Restore\nUser Fields", fn: func() { u.mapFields = defaultMapFields; p.menu = false }})
	// overlays (CRG "Map": Terrain ... Traffic)
	u.toggleKey(c, k(0, 1), "Terrain", u.terr.onMap, u.terrain != nil, func() { u.terr.onMap = !u.terr.onMap })
	u.toggleKey(c, k(1, 1), "Airspace", u.mapAirspace, u.airspace != nil, func() { u.mapAirspace = !u.mapAirspace })
	if u.model == GNC355 {
		// PG 5-29: Map > Menu > Traffic turns the traffic overlay on and off
		u.toggleKey(c, k(3, 0), "Traffic", u.trfc.overlay, true, func() { u.trfc.overlay = !u.trfc.overlay })
	}
}

// mapMenuKey is the Map Menu key in column col (0..2) and row (0..1).
func mapMenuKey(col, row int) image.Rectangle {
	mr := image.Rect(mainRect.Min.X+20, mainRect.Min.Y+4, mainRect.Max.X-20, mainRect.Max.Y-4)
	w := (mr.Dx() - 40) / 3
	x, y := mr.Min.X+10+col*(w+10), mr.Min.Y+28+row*(96+10)
	return image.Rect(x, y, x+w, y+96)
}

// gncMapMenuKey is mapMenuKey in the GNC's shorter main area.
func gncMapMenuKey(col, row int) image.Rectangle {
	m := gncGeom.main
	mr := image.Rect(m.Min.X+20, m.Min.Y+4, m.Max.X-20, m.Max.Y-4)
	w, h := (mr.Dx()-50)/4, 64 // four columns: the GNC adds Traffic
	x, y := mr.Min.X+10+col*(w+10), mr.Min.Y+26+row*(h+6)
	return image.Rect(x, y, x+w, y+h)
}

// drawMap draws waypoints, the flight plan / direct-to course and labels.
// ring is the map range, which decides the waypoint types shown.
func (u *Unit) drawMap(c *gfx.Canvas, v mapView, ring float64) {
	// flight plan legs under the symbols: the active leg magenta
	u.drawRoute(c, v)
	u.drawWaypoints(c, v, ring)
	u.drawATKs(c, v)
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
	for i := 0; i < int(fieldGridCount); i++ {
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
