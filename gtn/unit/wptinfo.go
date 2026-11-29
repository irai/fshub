package unit

import (
	"fmt"
	"image"
	"strings"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
)

// ---- Waypoint Info (pilot's guide section 7) ----
//
// The Waypoint Info page is a grid of waypoint types. Each opens that
// type's page: the identifier key (touch to change it with the keypad),
// distance and bearing from the aircraft, and the type's details. Airports
// add keys for Info, PROC, Runways, FREQ and Preview, each shown in a
// window over the page, as on the trainer. Pressing Direct-To on a
// waypoint page offers that waypoint.

var wptTiles = []tile{
	{"Airport", iconAirport, func(u *Unit) page { return newWptInfo(u, u.wptDefault(navdb.Airport)) }, false},
	{"INT", iconInt, func(u *Unit) page { return newWptInfo(u, u.wptDefault(navdb.Intersection)) }, false},
	{"VOR", iconVOR, func(u *Unit) page { return newWptInfo(u, u.wptDefault(navdb.VOR)) }, false},
	{"VRP", iconUser, nil, false},
	{"NDB", iconNDB, func(u *Unit) page { return newWptInfo(u, u.wptDefault(navdb.NDB)) }, false},
	{"User WPT", iconUser, func(u *Unit) page { return &wptPage{kind: navdb.User, w: u.wptDefault(navdb.User)} }, false},
	{"Create\nWPT", iconUser, nil, false},
	{"Import\nWPTs", iconUser, nil, false},
}

type wptMenu struct{ tilePage }

func (p *wptMenu) title() string { return "Waypoint Info" }

func (p *wptMenu) keys(u *Unit) frameKeys { return frameKeys{} }

func (p *wptMenu) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	drawTitle(c, r, iconWptInfo, "Waypoint Info")
	p.drawTiles(u, c, r, wptTiles)
}

// wptDefault is the waypoint a type's page opens on: the last one viewed,
// else (airports) the destination, else the nearest of the type. The
// trainer opened its Airport page on the direct-to airport.
func (u *Unit) wptDefault(k navdb.Kind) *navdb.Waypoint {
	if w := u.wptSel[k]; w != nil {
		return w
	}
	if k == navdb.Airport {
		if d := u.Nav.DirectTarget(); d != nil && d.Kind == navdb.Airport {
			return d
		}
		if t := u.sol.ToWaypoint; t != nil && t.Kind == navdb.Airport {
			return t
		}
	}
	if n := u.nearest[k]; len(n) > 0 {
		return n[0].W
	}
	return nil
}

// popups of the airport page
const (
	popNone = iota
	popInfo
	popProc
	popRunways
	popFreq
	popPreview
)

type wptPage struct {
	kind  navdb.Kind
	w     *navdb.Waypoint
	popup int

	rwy    int // runway shown on the Runways window
	list   int // first row of the PROC / FREQ lists
	scroll dragScroll

	rng    int        // preview map range index
	panned bool       // preview map moved by touch
	pan    geo.LatLon // preview map centre when panned
}

// newWptInfo shows waypoint w on its type's page.
func newWptInfo(u *Unit, w *navdb.Waypoint) *wptPage {
	p := &wptPage{kind: navdb.Airport, w: w}
	if w != nil {
		p.kind = w.Kind
		u.wptSel[w.Kind] = w
	}
	return p
}

func (p *wptPage) title() string {
	if p.w == nil {
		return "Waypoint Info"
	}
	return "Waypoint Info " + p.w.Ident
}

// directTarget is what the Direct-To key offers on this page.
func (p *wptPage) directTarget() *navdb.Waypoint { return p.w }

func (p *wptPage) set(u *Unit, w *navdb.Waypoint) {
	p.w, p.kind, p.popup, p.rwy, p.list, p.panned = w, w.Kind, popNone, 0, 0, false
	u.wptSel[w.Kind] = w
}

func (p *wptPage) keys(u *Unit) frameKeys {
	if p.popup == popNone {
		if w := p.w; w != nil && w.Kind == navdb.User {
			// guide 7.7.4: delete a user waypoint
			return frameKeys{menu: &softKey{label: "Delete", icon: iconRemove, fn: func() {
				if u.deleteUserWpt(w) {
					p.w = u.wptDefault(navdb.User)
				}
			}}}
		}
		return frameKeys{}
	}
	fk := frameKeys{back: &softKey{label: "Back", icon: iconBack, fn: func() { p.popup = popNone }}}
	switch p.popup {
	case popPreview, popRunways:
		fk.right = []*softKey{
			{label: "In", icon: iconZoomIn, disabled: p.rng == 0, fn: func() { p.rng-- }},
			{label: "Out", icon: iconZoomOut, disabled: p.rng == len(mapRanges)-1, fn: func() { p.rng++ }},
		}
	case popProc, popFreq:
		n := p.listLen(u)
		fk.right = []*softKey{
			{label: "Up", icon: iconUp, disabled: p.list == 0, fn: func() { p.list-- }},
			{label: "Down", icon: iconDown, disabled: p.list+wptListRows >= n, fn: func() { p.list++ }},
		}
	}
	return fk
}

func (p *wptPage) knob(u *Unit, k Knob, n int) {
	switch p.popup {
	case popPreview, popRunways:
		if k == Small {
			p.rng = clamp(p.rng-n, 0, len(mapRanges)-1)
		}
	case popProc, popFreq:
		p.list = clamp(p.list+n, 0, max(0, p.listLen(u)-wptListRows))
	}
}

func (p *wptPage) drag(u *Unit, x, y, dx, dy int) {
	switch p.popup {
	case popPreview, popRunways:
		v := p.previewView(p.previewRect())
		if !p.panned {
			p.panned, p.pan = true, p.w.Pos
			v.pos = p.pan
		}
		p.pan = v.unproject(image.Pt(v.centre.X-dx, v.centre.Y-dy))
	case popProc, popFreq:
		p.list = clamp(p.list-p.scroll.add(dy, wptListPitch), 0, max(0, p.listLen(u)-wptListRows))
	}
}

// geometry (trainer, scaled)
var (
	wptIdentKey = image.Rect(71, 10, 305, 74)
	wptAptKeys  = [8]image.Rectangle{
		image.Rect(76, 89, 167, 160), image.Rect(177, 89, 268, 160), image.Rect(277, 89, 368, 160), image.Rect(377, 89, 467, 160),
		image.Rect(76, 169, 167, 240), image.Rect(177, 169, 268, 240), image.Rect(277, 169, 368, 240), image.Rect(377, 169, 467, 240),
	}
	wptPreviewKey = image.Rect(71, 173, 186, 240)
	wptWindow     = image.Rect(95, 3, 450, 243) // pop-up windows
)

const wptListRows, wptListPitch = 3, 70

func (p *wptPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	p.drawHeader(u, c)
	w := p.w
	if w == nil {
		return
	}
	switch w.Kind {
	case navdb.Airport:
		p.drawAirport(u, c)
	default:
		p.drawNavaid(u, c, r)
	}
	if p.popup != popNone {
		u.block(wptWindow)
	}
	switch p.popup {
	case popInfo:
		p.drawInfo(u, c)
	case popProc:
		p.drawProcs(u, c)
	case popRunways:
		p.drawRunways(u, c)
	case popFreq:
		p.drawFreqs(u, c)
	case popPreview:
		p.drawPreview(u, c, p.previewRect())
	}
}

// drawHeader: identifier key with symbol, type and name; distance and
// bearing (with a relative arrow) from the aircraft.
func (p *wptPage) drawHeader(u *Unit, c *gfx.Canvas) {
	kr := wptIdentKey
	c.FillRound(kr, 5, black)
	c.RoundRect(kr, 5, 1, keyRim)
	kind := p.kind
	u.hit(kr, func() {
		u.push(newKeypad(p.w, func(w *navdb.Waypoint) { p.set(u, w) }))
	})
	w := p.w
	if w == nil {
		drawCaption(c, kr, "Select "+kindNames[kind], white, gfx.Ident)
		return
	}
	c.Text(kr.Min.X+6, kr.Min.Y+3, w.Ident, cyan, gfx.Value)
	tx := kr.Min.X + 14 + gfx.TextW(w.Ident, gfx.Value)
	drawIcon(c, kindIcon(w.Kind), image.Rect(tx, kr.Min.Y+9, tx+18, kr.Min.Y+27), false)
	c.Text(tx+22, kr.Min.Y+9, truncate(typeName(w), gfx.Body, kr.Max.X-tx-28), white, gfx.Body)
	if w.Kind != navdb.Intersection {
		c.Text(kr.Min.X+6, kr.Min.Y+40, truncate(w.Name, gfx.Body, kr.Dx()-12), white, gfx.Body)
	}

	x0, x1 := 322, 467
	c.Text(x0, 16, "DIS:", label, gfx.Body)
	c.Text(x0, 50, "BRG:", label, gfx.Body)
	dis, brg := "__._", "___"
	if u.state.Valid {
		dis = u.fmtDist(geo.Distance(u.state.Pos, w.Pos))
		b := geo.Bearing(u.state.Pos, w.Pos)
		brg = u.fmtAngle(b, u.state.MagVar)
		drawBearingArrow(c, x0+66, 58, b-u.state.TrackTrue, cyan)
	}
	drawValueUnit(c, x1, 12, dis, u.distU(), white, gfx.Ident, 2)
	drawValueUnit(c, x1, 46, brg, "°", white, gfx.Ident, 2)
}

// typeName is the waypoint type shown beside the identifier.
func typeName(w *navdb.Waypoint) string {
	switch w.Kind {
	case navdb.Airport:
		switch w.SubType {
		case "heliport":
			return "Heliport"
		case "seaplane_base":
			return "Seaplane Base"
		case "closed":
			return "Closed"
		}
		return "Airport"
	case navdb.VOR:
		if w.SubType != "" {
			return w.SubType
		}
		return "VOR"
	case navdb.NDB:
		return "NDB"
	case navdb.User:
		return "User"
	}
	return ""
}

// ---- airport ----

func (p *wptPage) drawAirport(u *Unit, c *gfx.Canvas) {
	w := p.w
	hasProcs := len(p.procItems(u)) > 0
	keys := []struct {
		s  string
		ic icon
		on bool
		pp int
	}{
		{"Info", iconAirport, true, popInfo},
		{"PROC", iconProc, hasProcs, popProc},
		{"Runways", iconRunway, len(w.Runways) > 0, popRunways},
		{"FREQ", iconFreq, len(w.Freqs) > 0, popFreq},
		{"Preview", iconMap, true, popPreview},
		{"WX Data", iconWeather, false, 0},
		{"NOTAMs", iconNotam, false, 0},
		{"VRPs", iconUser, false, 0},
	}
	for i, k := range keys {
		kr := wptAptKeys[i]
		pp := k.pp
		u.drawKey(c, kr, &softKey{label: k.s, icon: k.ic, disabled: !k.on, fn: func() {
			p.popup, p.list, p.panned = pp, 0, false
			p.rng = defaultPreviewRange(w)
		}})
	}
}

// window draws a pop-up window with a title and returns its inside.
func window(c *gfx.Canvas, title string) image.Rectangle {
	return windowAt(c, title, wptWindow.Min.X+wptWindow.Dx()/2)
}

// windowAt is window with the title centred on x.
func windowAt(c *gfx.Canvas, title string, x int) image.Rectangle {
	c.FillRound(wptWindow, 8, black)
	c.RoundRect(wptWindow, 8, 1, keyRim)
	c.TextC(x, wptWindow.Min.Y+4, title, white, gfx.Body)
	return windowInside()
}

// windowInside is the area of a pop-up window below its title.
func windowInside() image.Rectangle {
	return image.Rect(wptWindow.Min.X+6, wptWindow.Min.Y+24, wptWindow.Max.X-6, wptWindow.Max.Y-4)
}

func (p *wptPage) drawInfo(u *Unit, c *gfx.Canvas) {
	w := p.w
	in := window(c, w.Ident+" Information")
	x, y := in.Min.X+8, in.Min.Y
	c.Text(x, y, w.Ident, white, gfx.Value)
	tx := x + gfx.TextW(w.Ident, gfx.Value) + 50
	drawIcon(c, kindIcon(w.Kind), image.Rect(tx, y+6, tx+18, y+24), false)
	c.Text(tx+24, y+6, typeName(w), white, gfx.Body)
	y += gfx.LineH(gfx.Value) + 2
	for _, s := range []string{w.Name, joinNonEmpty(", ", w.City, w.Region)} {
		if s != "" {
			c.Text(x, y, truncate(s, gfx.Ident, in.Dx()-16), white, gfx.Ident)
			y += gfx.LineH(gfx.Ident) + 2
		}
	}
	y = max(y+4, in.Max.Y-62)
	mid := in.Min.X + 165
	c.VLine(mid, y, in.Max.Y-6, keyRim)
	c.Text(x, y+4, "Elevation:", label, gfx.Body)
	drawValueUnit(c, mid-8, y, fmt.Sprintf("%.0f", w.ElevFt), "FT", white, gfx.Ident, 2)
	c.TextC((mid+in.Max.X)/2, y+4, fmtLat(w.Pos.Lat), white, gfx.Ident)
	c.TextC((mid+in.Max.X)/2, y+30, fmtLon(w.Pos.Lon), white, gfx.Ident)
}

// procItems are the airport's procedures, approaches first (trainer).
func (p *wptPage) procItems(u *Unit) []*navdb.Procedure {
	ap := u.Procs.Airport(p.w.Ident)
	var out []*navdb.Procedure
	for _, k := range []navdb.ProcKind{navdb.Approach, navdb.Arrival, navdb.Departure} {
		out = append(out, ap.List(k)...)
	}
	return out
}

func (p *wptPage) listLen(u *Unit) int {
	if p.popup == popProc {
		return len(p.procItems(u))
	}
	return len(p.w.Freqs)
}

// listRow is row i of a pop-up list.
func listRowRect(in image.Rectangle, i int) image.Rectangle {
	return image.Rect(in.Min.X+4, in.Min.Y+i*wptListPitch, in.Max.X-14, in.Min.Y+i*wptListPitch+wptListPitch-6)
}

// drawProcs lists the airport's procedures ("YSCN Procedures"); touching
// one opens its PROC page with it chosen (guide figure 7-8).
func (p *wptPage) drawProcs(u *Unit, c *gfx.Canvas) {
	in := window(c, p.w.Ident+" Procedures")
	procs := p.procItems(u)
	p.list = clamp(p.list, 0, max(0, len(procs)-wptListRows))
	for i := 0; i < wptListRows && p.list+i < len(procs); i++ {
		pr := procs[p.list+i]
		kr := listRowRect(in, i)
		drawKeyFace(c, kr, false)
		c.Text(kr.Min.X+5, kr.Min.Y+2, procKindNames[pr.Kind], label, gfx.Label)
		drawProcName(c, kr.Min.X+kr.Dx()/2, kr.Min.Y+26, pr, false, white, gfx.Ident, kr.Dx()-10)
		u.hit(kr, func() {
			s := &procSelPage{kind: pr.Kind, apt: pr.Airport}
			s.choose(pr)
			u.push(s)
		})
	}
	drawListBar(c, in, p.list, len(procs))
}

func (p *wptPage) drawFreqs(u *Unit, c *gfx.Canvas) {
	in := window(c, p.w.Ident+" Frequencies")
	fs := p.w.Freqs
	p.list = clamp(p.list, 0, max(0, len(fs)-wptListRows))
	for i := 0; i < wptListRows && p.list+i < len(fs); i++ {
		f := fs[p.list+i]
		rr := listRowRect(in, i)
		c.FillRound(rr, 6, black)
		c.RoundRect(rr, 6, 1, keyRim)
		kr := image.Rect(rr.Min.X, rr.Min.Y, rr.Min.X+200, rr.Max.Y)
		drawKeyFace(c, kr, false)
		c.Text(kr.Min.X+6, kr.Min.Y+6, freqName(f.Type), white, gfx.Ident)
		if f.Desc != "" && !strings.EqualFold(f.Desc, f.Type) {
			c.Text(kr.Min.X+6, kr.Min.Y+36, truncate(f.Desc, gfx.Label, kr.Dx()-12), label, gfx.Label)
		}
		c.VLine(kr.Max.X+4, rr.Min.Y+6, rr.Max.Y-7, keyRim)
		if k := freqKHz(f); u.hasCOM() && k >= comLoKHz && k <= comHiKHz+15 {
			// PG 7.2.5: touch the frequency key to load it into COM standby
			fr := image.Rect(rr.Max.X-118, rr.Min.Y+6, rr.Max.X-6, rr.Max.Y-6)
			u.drawKey(c, fr, &softKey{label: fmtCOM(k), fn: func() { u.setStby(k) }})
			continue
		}
		// the 625 has no COM radio, so the frequency is shown, not tuned
		c.TextR(rr.Max.X-10, rr.Min.Y+(rr.Dy()-gfx.LineH(gfx.Ident))/2, fmtMHz(f.MHz), white, gfx.Ident)
	}
	drawListBar(c, in, p.list, len(fs))
}

// fmtMHz shows a frequency as the trainer does: two decimals unless the
// third is needed ("125.10", "118.775").
func fmtMHz(mhz float64) string {
	s := fmt.Sprintf("%.3f", mhz)
	return strings.TrimSuffix(s, "0")
}

// freqName spells out the database frequency types as the trainer lists
// them ("ATIS", "Ground", "Tower").
func freqName(t string) string {
	names := map[string]string{"GND": "Ground", "TWR": "Tower", "APP": "Approach", "DEP": "Departure",
		"CTR": "Center", "CLD": "Clearance", "DEL": "Clearance", "UNIC": "Unicom", "UNICOM": "Unicom",
		"AWOS": "AWOS", "AWIS": "Awis", "ATIS": "ATIS", "CTAF": "CTAF", "FSS": "FSS", "RDO": "Radio"}
	if n, ok := names[strings.ToUpper(t)]; ok {
		return n
	}
	return t
}

func drawListBar(c *gfx.Canvas, in image.Rectangle, top, n int) {
	if n <= wptListRows {
		return
	}
	track := image.Rect(in.Max.X-8, in.Min.Y, in.Max.X-6, in.Min.Y+wptListRows*wptListPitch-6)
	c.Fill(track, colorRGBA(60, 70, 80))
	h := track.Dy() * wptListRows / n
	y := track.Min.Y + (track.Dy()-h)*top/max(1, n-wptListRows)
	c.Fill(image.Rect(track.Min.X, y, track.Max.X, y+h), label)
}

// drawRunways: the runway (touch to step through them), its size, surface
// and lighting, beside a map of the airport (trainer "YSCN Runways").
func (p *wptPage) drawRunways(u *Unit, c *gfx.Canvas) {
	w := p.w
	mr := p.previewRect()
	windowAt(c, w.Ident+" Runways", mr.Min.X+mr.Dx()/2) // title over the map (trainer)
	if len(w.Runways) == 0 {
		return
	}
	p.rwy = clamp(p.rwy, 0, len(w.Runways)-1)
	rw := w.Runways[p.rwy]
	left := image.Rect(wptWindow.Min.X+6, wptWindow.Min.Y+6, wptWindow.Min.X+142, wptWindow.Max.Y-6)
	kr := image.Rect(left.Min.X+4, left.Min.Y, left.Max.X-4, left.Min.Y+60)
	drawKeyFace(c, kr, false)
	c.TextC(kr.Min.X+kr.Dx()/2, kr.Min.Y+5, "Runway", label, gfx.Body)
	c.TextC(kr.Min.X+kr.Dx()/2, kr.Min.Y+29, rw.Name, cyan, gfx.Ident)
	u.hit(kr, func() { p.rwy = (p.rwy + 1) % len(w.Runways) })
	cx := left.Min.X + left.Dx()/2
	y := kr.Max.Y + 8
	size := fmt.Sprintf("%d FT x %d FT", rw.LengthFt, rw.WidthFt)
	if rw.WidthFt == 0 {
		size = fmt.Sprintf("%d FT", rw.LengthFt)
	}
	c.TextC(cx, y, size, white, gfx.Body)
	y += gfx.LineH(gfx.Body) + 4
	surf := "Soft Surface"
	if rw.Hard {
		surf = "Hard Surface"
	}
	c.TextC(cx, y, surf, white, gfx.Body)
	y += gfx.LineH(gfx.Body) + 4
	if rw.Surface != "" {
		c.TextC(cx, y, truncate(strings.ToUpper(rw.Surface), gfx.Label, left.Dx()-6), label, gfx.Label)
		y += gfx.LineH(gfx.Label) + 4
	}
	if rw.Lighted {
		c.TextC(cx, y, "Lighted", white, gfx.Body)
	}
	p.drawPreview(u, c, p.previewRect())
}

// previewRect is the map area of the Preview and Runways windows.
func (p *wptPage) previewRect() image.Rectangle {
	if p.popup == popRunways {
		return image.Rect(wptWindow.Min.X+148, wptWindow.Min.Y+26, wptWindow.Max.X-6, wptWindow.Max.Y-6)
	}
	return image.Rect(wptWindow.Min.X+4, wptWindow.Min.Y+4, wptWindow.Max.X-4, wptWindow.Max.Y-4)
}

// defaultPreviewRange: 1 NM around an airport, 5 NM around a navaid.
func defaultPreviewRange(w *navdb.Waypoint) int {
	want := 5.0
	if w != nil && w.Kind == navdb.Airport {
		want = 1
	}
	for i, r := range mapRanges {
		if r >= want {
			return i
		}
	}
	return defaultMapRange
}

func (p *wptPage) previewView(mr image.Rectangle) mapView {
	v := mapView{r: mr, centre: image.Pt(mr.Min.X+mr.Dx()/2, mr.Min.Y+mr.Dy()/2),
		pxPerNM: float64(mr.Dy()/2) / mapRanges[p.rng], pos: p.w.Pos}
	if p.panned {
		v.pos = p.pan
	}
	return v
}

// drawPreview is a north-up map around the waypoint with a range label.
func (p *wptPage) drawPreview(u *Unit, c *gfx.Canvas, mr image.Rectangle) {
	sub := c.Sub(mr)
	sub.Fill(mr, black)
	v := p.previewView(mr)
	u.drawMap(sub, v, mapRanges[p.rng])
	pt := v.project(p.w.Pos)
	drawWaypointSymbol(sub, pt, p.w)
	sub.Ring(pt.X, pt.Y, 13, 2, cyan) // the waypoint shown
	if u.state.Valid {
		if a := v.project(u.state.Pos); a.In(mr) {
			drawAircraft(sub, a, u.state.TrackTrue)
		}
	}
	// north arrow and range
	nx, ny := float64(mr.Min.X+20), float64(mr.Min.Y+12)
	sub.FillPoly([][2]float64{{nx, ny}, {nx + 9, ny + 22}, {nx - 9, ny + 22}}, white)
	sub.TextC(int(nx), int(ny)+9, "N", black, gfx.Label)
	num, unit := u.mapRangeLabel(mapRanges[p.rng])
	drawValueUnit(sub, mr.Max.X-8, mr.Max.Y-22, num, unit, white, gfx.Label, 2)
	sub.RoundRect(mr, 6, 2, colorRGBA(170, 200, 220))
}

// ---- intersections, VORs, NDBs, user waypoints ----

func (p *wptPage) drawNavaid(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	w := p.w
	x, y := wptIdentKey.Min.X+4, wptIdentKey.Max.Y+8
	loc := []string{joinNonEmpty(", ", w.City), w.Region}
	if w.Kind == navdb.Intersection {
		loc = []string{w.Region}
	}
	for _, s := range loc {
		if s != "" {
			c.Text(x, y, truncate(s, gfx.Ident, 240), white, gfx.Ident)
			y += gfx.LineH(gfx.Ident) + 2
		}
	}
	if (w.Kind == navdb.VOR || w.Kind == navdb.NDB) && w.HasMagVar() {
		dir := "E"
		if w.MagVar < 0 {
			dir = "W"
		}
		c.Text(x, y+4, "Station Declination:", label, gfx.Body)
		c.Text(x+gfx.TextW("Station Declination:", gfx.Body)+6, y+4, fmt.Sprintf("%.0f°%s", absf(w.MagVar), dir), white, gfx.Body)
	}
	u.drawKey(c, wptPreviewKey, &softKey{label: "Preview", icon: iconMap, fn: func() {
		p.popup, p.panned, p.rng = popPreview, false, defaultPreviewRange(w)
	}})
	if f := navFreq(w); f != "" {
		fx := (wptPreviewKey.Max.X + 318) / 2
		c.TextC(fx, wptPreviewKey.Min.Y+4, "Frequency", label, gfx.Body)
		c.TextC(fx, wptPreviewKey.Min.Y+30, f, white, gfx.Ident)
	}

	// right column: position, then the nearest airport (VOR, NDB) or VOR
	// (intersection, user waypoint)
	rx0, rx1 := 322, 470
	cx := (rx0 + rx1) / 2
	c.HLine(rx0, rx1, 82, keyRim)
	c.TextC(cx, 90, fmtLat(w.Pos.Lat), white, gfx.Ident)
	c.TextC(cx, 114, fmtLon(w.Pos.Lon), white, gfx.Ident)
	c.HLine(rx0, rx1, 144, keyRim)
	ref, lbl := navdb.Airport, "Nearest Airport"
	if w.Kind == navdb.Intersection || w.Kind == navdb.User {
		ref, lbl = navdb.VOR, "Nearest VOR:"
	}
	c.TextC(cx, 152, lbl, label, gfx.Body)
	near := u.DB.Nearest(w.Pos, ref, 2, 300, nil)
	for _, n := range near {
		if n.W == w {
			continue
		}
		c.TextC(cx-20, 176, n.W.Ident, white, gfx.Ident)
		drawIcon(c, kindIcon(ref), image.Rect(cx+26, 178, cx+44, 196), false)
		// from a VOR: the radial the waypoint is on; else bearing to the airport
		brg := geo.Bearing(w.Pos, n.W.Pos)
		if ref == navdb.VOR {
			brg = geo.Bearing(n.W.Pos, w.Pos)
		}
		drawValueUnit(c, cx-34, 204, u.fmtDist(n.DistNM), u.distU(), white, gfx.Body, 1)
		drawValueUnit(c, cx+40, 204, u.fmtAngle(brg, magVar(u, n.W)), u.angleU(), white, gfx.Body, 1)
		break
	}
}

func joinNonEmpty(sep string, parts ...string) string {
	var out []string
	for _, s := range parts {
		if s != "" {
			out = append(out, s)
		}
	}
	return strings.Join(out, sep)
}

func absf(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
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
