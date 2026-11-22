package unit

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
)

// Screen areas (530W): left quarter is COM/VLOC/ident/annunciators, the
// right three quarters is the GPS window, the bottom row is annunciators.
var (
	leftW   = ScreenW / 4
	barH    = gfx.CharH + 2
	gpsRect = image.Rect(leftW+1, 0, ScreenW, ScreenH-barH)
)

// Draw renders the current screen.
func (u *Unit) Draw() *image.RGBA {
	u.mu.Lock()
	defer u.mu.Unlock()
	c := gfx.New(ScreenW, ScreenH)
	if u.startup != startupDone {
		u.drawStartup(c)
		return c.Img
	}
	u.drawLeft(c)
	sub := &gfx.Canvas{Img: c.Img.SubImage(gpsRect).(*image.RGBA)}
	u.current().draw(u, sub, gpsRect)
	if u.menu != nil {
		u.drawMenu(sub, gpsRect)
	}
	u.drawBar(c)
	return c.Img
}

func (u *Unit) drawLeft(c *gfx.Canvas) {
	x := 2
	c.VLine(leftW, 0, ScreenH-barH, gfx.Grey)
	// COM window
	c.Text(x, 2, FmtCom(u.Radio.ComActive), gfx.White, 1)
	c.Text(x, 17, FmtCom(u.Radio.ComStandby), gfx.Cyan, 1)
	if u.Radio.ComSel {
		c.Rect(image.Rect(x-2, 16, x+gfx.TextW("000.000", 1)+2, 17+gfx.CharH+1), gfx.Cyan)
	}
	c.TextR(leftW-2, 2, "COM", gfx.Cyan, 1)
	c.HLine(0, leftW, 33, gfx.Grey)
	// VLOC window
	c.Text(x, 37, FmtNav(u.Radio.NavActive), gfx.White, 1)
	c.Text(x, 52, FmtNav(u.Radio.NavStandby), gfx.Cyan, 1)
	if !u.Radio.ComSel {
		c.Rect(image.Rect(x-2, 51, x+gfx.TextW("000.00", 1)+2, 52+gfx.CharH+1), gfx.Cyan)
	}
	c.TextR(leftW-2, 37, "VLOC", gfx.Cyan, 1)
	c.HLine(0, leftW, 68, gfx.Grey)
	// VLOC ident window: station tuned on the active VLOC frequency, if known.
	if w := u.tunedStation(); w != nil {
		c.Text(x, 72, w.Ident, gfx.White, 1)
		radial := geo.Norm360(geo.Bearing(w.Pos, u.state.Pos) - u.state.MagVar)
		c.Text(x, 87, fmt.Sprintf("R %03.0f°", radial), gfx.White, 1)
	}
	c.HLine(0, leftW, ScreenH-barH-3*gfx.CharH-4, gfx.Grey)
	// annunciators: terrain / flight phase / integrity
	y := ScreenH - barH - 3*gfx.CharH - 2
	u.drawTerrainAnnun(c, x, y)
	c.Text(x, y+gfx.CharH, string(u.sol.Mode), gfx.Green, 1)
	if !u.state.Valid {
		c.TextInv(x, y+2*gfx.CharH, "INTEG", gfx.Yellow, 1)
	}
}

// tunedStation finds a VOR with the active VLOC frequency within 200 NM.
func (u *Unit) tunedStation() *navdb.Waypoint {
	for _, n := range u.nearest[navdb.VOR] {
		if int(n.W.FreqKHz+0.5) == u.Radio.NavActive {
			return n.W
		}
	}
	return nil
}

func (u *Unit) drawBar(c *gfx.Canvas) {
	y := ScreenH - barH + 1
	c.HLine(0, ScreenW, y-1, gfx.Grey)
	// above the CDI key: nav source
	c.Text(leftW+4, y, u.Source.String(), gfx.Green, 1)
	// above the OBS key: OBS/SUSP
	if u.sol.OBSAnnun != "" {
		c.Text(leftW+40, y, u.sol.OBSAnnun, gfx.White, 1)
	}
	// MSG: flashes when unread
	if len(u.msgs) > u.msgSeen && time.Now().UnixMilli()/500%2 == 0 {
		c.TextInv(leftW+84, y, "MSG", gfx.Yellow, 1)
	}
	// right: alert, else page group and page dots
	if u.sol.Alert != "" {
		c.TextR(ScreenW-2, y, u.sol.Alert, gfx.White, 1)
		return
	}
	name, n, cur := u.grp.String(), len(u.groups[u.grp]), u.pageIdx[u.grp]
	if u.overlay != nil {
		d, ok := u.overlay.(interface{ pageDots() (int, int) })
		if !ok {
			c.TextR(ScreenW-2, y, u.overlay.title(), gfx.Cyan, 1)
			return
		}
		name = u.overlay.title()
		n, cur = d.pageDots()
	}
	dotsX := ScreenW - 2 - n*6
	for i := 0; i < n; i++ {
		col := gfx.Grey
		if i == cur {
			col = gfx.Cyan
		}
		c.Fill(image.Rect(dotsX+i*6, y+5, dotsX+i*6+4, y+9), col)
	}
	c.TextR(dotsX-4, y, name, gfx.Cyan, 1)
}

func (u *Unit) drawMenu(c *gfx.Canvas, r image.Rectangle) {
	m := u.menu
	w := gfx.TextW(m.title, 1)
	for _, it := range m.items {
		if tw := gfx.TextW(it.label, 1); tw > w {
			w = tw
		}
	}
	w += 16
	h := (len(m.items)+1)*(gfx.CharH+2) + 8
	min := image.Pt(r.Min.X+(r.Dx()-w)/2, r.Min.Y+(r.Dy()-h)/2)
	box := image.Rectangle{Min: min, Max: min.Add(image.Pt(w, h))}
	c.Fill(box, gfx.Black)
	c.Rect(box, gfx.White)
	c.TextC(box.Min.X+w/2, box.Min.Y+4, m.title, gfx.White, 1)
	for i, it := range m.items {
		y := box.Min.Y + 4 + (i+1)*(gfx.CharH+2)
		if i == m.sel {
			c.TextInv(box.Min.X+8, y, it.label, gfx.Cyan, 1)
		} else {
			c.Text(box.Min.X+8, y, it.label, gfx.Cyan, 1)
		}
	}
}

// ---- shared formatting ----

func fmtDeg(d float64) string { return fmt.Sprintf("%03.0f°", geo.Norm360(math.Round(d))) }

// fmtNM formats a distance as the trainer does: one decimal below 100 NM
// (e.g. "16.5nm", "0.0nm"), whole miles above.
func fmtNM(d float64) string {
	switch {
	case d < 99.95:
		return fmt.Sprintf("%.1fnm", d)
	case d < 1000:
		return fmt.Sprintf("%.0fnm", d)
	}
	return fmt.Sprintf("%.0fk", d/1000)
}

func fmtDur(d time.Duration) string {
	if d <= 0 {
		return "__:__"
	}
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	if h == 0 {
		s := int(d.Seconds()) % 60
		return fmt.Sprintf("%02d:%02d", m, s)
	}
	return fmt.Sprintf("%02d:%02d", h, m)
}

// degMin splits |v| into whole degrees and minutes rounded to 0.01'.
func degMin(v float64) (int, float64) {
	v = math.Abs(v)
	d := math.Floor(v)
	m := math.Round((v-d)*6000) / 100
	if m >= 60 {
		d, m = d+1, 0
	}
	return int(d), m
}

// fmtLat formats latitude as on the trainer, e.g. "S 34°02.42'".
func fmtLat(v float64) string {
	h := "N"
	if v < 0 {
		h = "S"
	}
	d, m := degMin(v)
	return fmt.Sprintf("%s %02d°%05.2f'", h, d, m)
}

// fmtLon formats longitude as on the trainer, e.g. "E150°41.23'".
func fmtLon(v float64) string {
	h := "E"
	if v < 0 {
		h = "W"
	}
	d, m := degMin(v)
	return fmt.Sprintf("%s%03d°%05.2f'", h, d, m)
}

func blank(n int) string {
	s := ""
	for i := 0; i < n; i++ {
		s += "_"
	}
	return s
}

// field draws a selectable field value: inverted when the cursor is on it.
func field(c *gfx.Canvas, x, y int, s string, selected bool) {
	if selected {
		c.TextInv(x, y, s, gfx.Green, 1)
	} else {
		c.Text(x, y, s, gfx.Green, 1)
	}
}

// drawIdent draws an ident editor field.
func drawIdent(c *gfx.Canvas, x, y int, e *identEdit, selected bool) {
	if !e.editing {
		field(c, x, y, padTo(e.text, 5), selected)
		return
	}
	s := padTo(e.text, 5)
	for i := 0; i < len(s); i++ {
		cx := x + i*gfx.CharW
		if i == e.pos {
			c.TextInv(cx, y, s[i:i+1], gfx.Green, 1)
		} else {
			c.Text(cx, y, s[i:i+1], gfx.Green, 1)
		}
	}
}

// ---- map drawing ----

// Default NAV look-ahead ranges (guide: nine settings, 5 to 200 NM).
var navRanges = []float64{5, 8, 10, 15, 20, 30, 50, 100, 200}

// Map page ranges (guide: 23 settings from 500 ft to 2000 NM).
var mapRanges = []float64{0.08, 0.2, 0.3, 0.5, 0.8, 1, 1.5, 2, 3, 5, 8, 10, 15, 20, 30, 50, 80, 100, 150, 200, 500, 1000, 2000}

func fmtRange(nm float64) string {
	if nm < 0.1 {
		return "500ft"
	}
	if nm < 1 {
		return fmt.Sprintf("%.1fnm", nm)
	}
	return fmt.Sprintf("%.0fnm", nm)
}

type mapView struct {
	r        image.Rectangle // drawing area
	acft     image.Point     // aircraft pixel position
	pxPerNM  float64
	rotation float64 // degrees true at the top of the map
	pos      geo.LatLon
}

func (v mapView) project(p geo.LatLon) image.Point {
	d := geo.Distance(v.pos, p)
	a := (geo.Bearing(v.pos, p) - v.rotation) * math.Pi / 180
	return image.Pt(v.acft.X+int(math.Round(d*math.Sin(a)*v.pxPerNM)), v.acft.Y-int(math.Round(d*math.Cos(a)*v.pxPerNM)))
}

// declutterHides reports whether declutter level lvl (0 = everything, 3 =
// least; changed with CLR on the Map page) hides waypoints of kind k.
func declutterHides(lvl int, k navdb.Kind) bool {
	switch {
	case lvl >= 1 && k == navdb.Intersection:
		return true
	case lvl >= 2 && k == navdb.NDB:
		return true
	case lvl >= 3 && k != navdb.Airport:
		return true
	}
	return false
}

// mapMaxRangeNM is the largest map range at which a waypoint is drawn: the
// trainer's Map Setup > Waypoint group defaults (large airports 150 NM,
// medium 50, small 20, intersections 10, NDBs 10, VORs 150, user 150).
// Heliports and seaplane bases count as small airports.
func mapMaxRangeNM(w *navdb.Waypoint) float64 {
	switch w.Kind {
	case navdb.Airport:
		switch w.SubType {
		case "large_airport":
			return 150
		case "medium_airport":
			return 50
		}
		return 20
	case navdb.Intersection, navdb.NDB:
		return 10
	}
	return 150 // VOR, user
}

// mapWaypoints returns the waypoints to draw on a map of the given range
// around p, querying only the kinds that range can show.
func (u *Unit) mapWaypoints(p geo.LatLon, rangeNM float64) []*navdb.Waypoint {
	var out []*navdb.Waypoint
	for _, k := range []navdb.Kind{navdb.Airport, navdb.VOR, navdb.NDB, navdb.Intersection, navdb.User} {
		limit := map[navdb.Kind]float64{navdb.Airport: 150, navdb.VOR: 150, navdb.NDB: 10, navdb.Intersection: 10, navdb.User: 150}[k]
		if rangeNM > limit {
			continue
		}
		for _, n := range u.DB.Nearest(p, k, math.MaxInt32, rangeNM*1.2, func(w *navdb.Waypoint) bool {
			return rangeNM <= mapMaxRangeNM(w)
		}) {
			out = append(out, n.W)
		}
	}
	return out
}

// drawMap draws airspace boundaries, waypoints, the flight plan (with
// fly-by turn arcs) and the aircraft. lvl is the declutter level.
func (u *Unit) drawMap(c *gfx.Canvas, v mapView, labels bool, lvl int) {
	if !u.state.Valid {
		c.TextC(v.r.Min.X+v.r.Dx()/2, v.r.Min.Y+v.r.Dy()/2, "NO GPS POSITION", gfx.Yellow, 1)
		return
	}
	rangeNM := float64(v.r.Dy()) / v.pxPerNM
	u.drawAirspace(c, v, rangeNM, lvl) // under the waypoints and route
	for _, w := range u.mapWaypoints(v.pos, rangeNM) {
		p := v.project(w.Pos)
		if !p.In(v.r) || declutterHides(lvl, w.Kind) {
			continue
		}
		drawSymbol(c, p, w)
		if labels {
			c.Text(p.X+5, p.Y-6, w.Ident, gfx.White, 1)
		}
	}
	// fly-by turn arcs, dashed magenta (as on the trainer)
	for _, arc := range u.Nav.TurnArcs() {
		for i := 1; i < len(arc); i += 2 {
			a, b := v.project(arc[i-1]), v.project(arc[i])
			c.ThickLine(a.X, a.Y, b.X, b.Y, 2, gfx.Magenta)
		}
	}
	// flight plan / direct-to path
	if fp := u.Nav.Plan(); fp != nil && len(fp.Waypoints) > 1 {
		active := u.Nav.ActiveIndex()
		for i := 1; i < len(fp.Waypoints); i++ {
			col := color.Color(gfx.White)
			if i == active && u.Nav.DirectTarget() == nil {
				col = gfx.Magenta
			}
			a, b := v.project(fp.Waypoints[i-1].Pos), v.project(fp.Waypoints[i].Pos)
			c.ThickLine(a.X, a.Y, b.X, b.Y, 2, col)
		}
	}
	if d := u.Nav.DirectTarget(); d != nil {
		a := v.project(u.Nav.DirectOrigin())
		b := v.project(d.Pos)
		c.ThickLine(a.X, a.Y, b.X, b.Y, 2, gfx.Magenta)
	}
	drawAircraft(c, v.acft, geo.Norm180(u.state.TrackTrue-v.rotation))
}

func drawSymbol(c *gfx.Canvas, p image.Point, w *navdb.Waypoint) {
	switch w.Kind {
	case navdb.Airport:
		c.Circle(p.X, p.Y, 4, gfx.Cyan)
		if len(w.Runways) > 0 && w.Runways[0].Hard {
			c.Disc(p.X, p.Y, 2, gfx.Cyan)
		}
	case navdb.VOR:
		for i := 0; i < 6; i++ {
			a1 := float64(i) * math.Pi / 3
			a2 := float64(i+1) * math.Pi / 3
			c.Line(p.X+int(5*math.Cos(a1)), p.Y+int(5*math.Sin(a1)), p.X+int(5*math.Cos(a2)), p.Y+int(5*math.Sin(a2)), gfx.Blue)
		}
		c.Set(p.X, p.Y, gfx.Blue)
	case navdb.NDB:
		c.Disc(p.X, p.Y, 2, gfx.Brown)
		c.Circle(p.X, p.Y, 5, gfx.Brown)
	case navdb.Intersection:
		c.Line(p.X-4, p.Y+3, p.X+4, p.Y+3, gfx.White)
		c.Line(p.X-4, p.Y+3, p.X, p.Y-4, gfx.White)
		c.Line(p.X+4, p.Y+3, p.X, p.Y-4, gfx.White)
	default:
		c.Rect(image.Rect(p.X-3, p.Y-3, p.X+4, p.Y+4), gfx.White)
	}
}

// drawAircraft draws a simple airplane symbol pointing hdg degrees (screen-relative).
func drawAircraft(c *gfx.Canvas, p image.Point, hdg float64) {
	rot := func(x, y float64) (int, int) {
		a := hdg * math.Pi / 180
		return p.X + int(math.Round(x*math.Cos(a)-y*math.Sin(a))), p.Y + int(math.Round(x*math.Sin(a)+y*math.Cos(a)))
	}
	seg := func(x0, y0, x1, y1 float64) {
		ax, ay := rot(x0, y0)
		bx, by := rot(x1, y1)
		c.ThickLine(ax, ay, bx, by, 2, gfx.White)
	}
	seg(0, -8, 0, 7)   // fuselage
	seg(-7, -1, 7, -1) // wings
	seg(-3, 6, 3, 6)   // tail
}
