package gdu1210

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
)

// MFD pages, as the knob function bar names them (PG section 5); CHRT and
// SXM are in pages.go.
const (
	pageMap  = "MAP"
	pageTrfc = "TRFC"
	pageTerr = "TERR"
	pageFPL  = "FPL"
	pageEng  = "ENG"
)

// mfdPages are the pages the MFD key cycles through.
var mfdPages = []string{pageMap, pageTrfc, pageTerr, pageFPL, pageChrt, pageSxm, pageEng}

// drawMFD draws the MFD pane's selected page.
func drawMFD(c *gfx.Canvas, st state) {
	b := c.Bounds()
	c.Fill(b, mapBg)
	switch st.mfdPage {
	case pageFPL:
		drawFPLPage(c, st)
	case pageEng:
		drawEngPage(c, st)
	case pageTrfc:
		drawTrafficPage(c, st)
	case pageChrt:
		drawChartPage(c, st)
	case pageSxm:
		drawSXMPage(c, st)
	case pageHome:
		drawHomePage(c, st)
		drawAdvisoryKey(c, st)
		return
	default:
		drawMapPage(c, st)
	}
	switch st.mfdPage {
	case pageMap:
		drawPageTitle(c, 50, mapViewNames[st.mapView]) // the map view (trainer: "Map 1")
	case pageTerr, pageTrfc:
		drawPageTitle(c, 50, pageTitles[st.mfdPage])
	}
	drawPageKeys(c, st)
	drawMFDMenus(c, st)
	switch {
	case st.mkp != "":
		drawMKeypad(c, st)
	case st.mconfirm != "":
		drawConfirm(c, st)
	}
	drawAdvisoryKey(c, st)
}

// mapNorth reports whether the map is north up: chosen, or above the
// North Up Above range (Map Setup, PG 5-20).
func mapNorth(st state) bool {
	if st.mfdPage == pageTerr {
		return st.northUp
	}
	return st.northUp || (st.setupOn[siNorthUpAbove] && st.rangeNM >= st.setupRange(siNorthUpAbove))
}

// drawMapPage draws the moving map (PG section 5, Map): terrain shading,
// airports and navaids, the flight plan, traffic, the range to altitude
// arc and the aircraft, with a navigation data bar on top.
func drawMapPage(c *gfx.Canvas, st state) {
	b := c.Bounds()
	bar := image.Rect(b.Min.X, b.Min.Y, b.Max.X, b.Min.Y+50)
	m := c.Sub(image.Rect(b.Min.X, bar.Max.Y, b.Max.X, b.Max.Y))
	mb := m.Bounds()
	if !st.gpsOK {
		drawDataBar(c, bar, st)
		failX(m, mb.Inset(40), "NO GPS POSITION")
		return
	}
	// heading or track up: the aircraft low on the map; north up: in the
	// middle
	ac := image.Pt(mb.Min.X+mb.Dx()/2, mb.Max.Y-170)
	up, orient := mapUp(st)
	// north up, and the terrain page's 360° view: the aircraft in the
	// middle
	if mapNorth(st) || (st.mfdPage == pageTerr && !st.terrArc) {
		ac.Y = mb.Min.Y + mb.Dy()/2
	}
	v := mapView{c: m, here: geo.LatLon{Lat: st.gps.Lat, Lon: st.gps.Lon}, ac: ac, up: up,
		pxPerNM: float64(ac.Y-mb.Min.Y-20) / st.rangeNM}
	// the TERR page is the map with terrain shaded relative to the
	// aircraft (PG section 8)
	relative := st.mfdPage == pageTerr || st.mapTerrain
	if st.terrain != nil && (relative || st.mapTopo) {
		v.terrain(st, st.terrain, relative)
	}
	if relative {
		s := "TERRAIN"
		if st.terrain == nil {
			s = "TERRAIN: NO DATA"
		}
		m.TextOn(mb.Min.X+mb.Dx()/2-gfx.TextW(s, body)/2, mb.Min.Y+8, s, yellow, mapBg, body)
	}
	rangeRing(m, ac, v.pxPerNM*st.rangeNM/2, st.rangeNM/2)
	terr := st.mfdPage == pageTerr
	if !terr {
		// overlays and Map Setup items (Aviation tab)
		if st.mapAirspace && st.setupOn[siAirspaces] {
			v.airspace(st.airspace, st.rangeNM)
		}
		if st.mapRunways && st.setupOn[siAirports] {
			v.runways(st.db, st.rangeNM)
		}
		v.navaids(st.db, st.rangeNM, navFilter{
			airports: st.setupOn[siAirports], vors: st.setupOn[siVORs],
			ndbs: st.setupOn[siNDBs], ndbNM: st.setupRange(siNDBs),
			ints: st.setupOn[siIntersection], intNM: st.setupRange(siIntersection),
		})
	}
	if !terr || st.terrPlan {
		v.plan(st)
	}
	if !terr && st.setupOn[siAltArc] {
		v.altitudeArc(st)
	}
	alt := 0.0
	if st.airOK {
		alt = float64(st.air.AltIndFt)
	}
	if !terr && st.mapTraffic && st.setupOn[siTraffic] && st.rangeNM <= st.setupRange(siTraffic) {
		v.traffic(st, alt)
	}
	if !terr && st.setupOn[siFuelRing] {
		v.fuelRangeRing(st)
	}
	if !terr && st.setupOn[siTrackVector] {
		v.trackVector(st, st.setupValue(siTrackVector))
	}
	if terr && st.terrLegend {
		drawTerrainLegend(m)
	}
	ownshipAt(m, st, ac, up)
	// range and orientation at the top left; the title box is at the right
	rs := rangeText(st.rangeNM)
	m.TextOn(mb.Min.X+8, mb.Min.Y+8, rs, white, mapBg, body)
	m.TextOn(mb.Min.X+8+gfx.TextW(rs, body)+16, mb.Min.Y+8, orient, white, mapBg, body)
	drawDataBar(c, bar, st)
}

// mapUp is the true bearing at the top of the map and its label: north up,
// track up (chosen, or without a heading), or heading up.
func mapUp(st state) (float64, string) {
	switch {
	case mapNorth(st):
		return 0, "NORTH UP"
	case st.trackUp && st.gpsOK:
		return float64(st.gps.TrackTrue), "TRK UP"
	case st.attOK:
		return float64(st.att.HeadingTrue), "HDG UP"
	case st.gpsOK:
		return float64(st.gps.TrackTrue), "TRK UP"
	}
	return 0, "NORTH UP"
}

// ownshipAt draws the aircraft symbol, turned to the heading on a north up
// map.
func ownshipAt(c *gfx.Canvas, st state, ac image.Point, up float64) {
	if !mapNorth(st) && !st.trackUp {
		ownship(c, float64(ac.X), float64(ac.Y))
		return
	}
	hdg := float64(st.gps.TrackTrue)
	if st.attOK {
		hdg = float64(st.att.HeadingTrue)
	}
	x, y := float64(ac.X), float64(ac.Y)
	nx, ny := polar(x, y, 16, hdg-up)
	lx, ly := polar(x, y, 12, hdg-up+140)
	rx, ry := polar(x, y, 12, hdg-up-140)
	c.FillPoly([][2]float64{{nx, ny}, {lx, ly}, {x, y}, {rx, ry}}, white)
}

func rangeText(nm float64) string { return strconv.FormatFloat(nm, 'f', -1, 64) + "NM" }

// rangeRing draws a dashed ring of radius r with its label.
func rangeRing(c *gfx.Canvas, ac image.Point, r, nm float64) {
	ringCol := color.RGBA{0x80, 0x80, 0x88, 0xff}
	for a := 0; a < 360; a += 6 {
		x0, y0 := polar(float64(ac.X), float64(ac.Y), r, float64(a))
		x1, y1 := polar(float64(ac.X), float64(ac.Y), r, float64(a+3))
		c.Line(int(x0), int(y0), int(x1), int(y1), ringCol)
	}
	lx, ly := polar(float64(ac.X), float64(ac.Y), r, -45)
	c.TextOn(int(lx)-20, int(ly)-10, rangeText(nm), white, mapBg, body)
}

// drawTrafficPage draws the traffic map (PG section 7): the aircraft in
// the middle, 2 and 6 NM rings, heading up, and the targets with their
// relative altitudes.
func drawTrafficPage(c *gfx.Canvas, st state) {
	b := c.Bounds()
	c.TextC(b.Min.X+b.Dx()/2, b.Min.Y+6, "Traffic", white, mid)
	m := c.Sub(image.Rect(b.Min.X, b.Min.Y+36, b.Max.X, b.Max.Y))
	mb := m.Bounds()
	ac := image.Pt(mb.Min.X+mb.Dx()/2, mb.Min.Y+mb.Dy()/2)
	if !st.gpsOK {
		failX(m, mb.Inset(40), "NO GPS POSITION")
		return
	}
	px := float64(mb.Dx()/2-20) / st.trfcRangeNM
	up, orient := mapUp(st)
	v := mapView{c: m, here: geo.LatLon{Lat: st.gps.Lat, Lon: st.gps.Lon}, ac: ac, up: up, pxPerNM: px}
	for _, r := range []float64{st.trfcRangeNM / 3, st.trfcRangeNM} {
		rangeRing(m, ac, r*px, r)
	}
	alt := 0.0
	if st.airOK {
		alt = float64(st.air.AltIndFt)
	}
	v.traffic(st, alt)
	ownshipAt(m, st, ac, up)
	m.TextOn(mb.Max.X-8-gfx.TextW(orient, body), mb.Min.Y+8, orient, white, mapBg, body)
	status := "NO TRAFFIC DATA"
	if st.trafficOK {
		status = strconv.Itoa(len(st.traffic)) + " TARGETS"
	}
	m.TextOn(mb.Min.X+8, mb.Min.Y+8, status, white, mapBg, body)
}

// drawFPLPage draws the active flight plan (PG section 5, Active Flight
// Plan): each waypoint with the leg's desired track and distance and the
// cumulative distance, the active waypoint in magenta.
func drawFPLPage(c *gfx.Canvas, st state) {
	b := c.Bounds()
	c.TextC(b.Min.X+b.Dx()/2, b.Min.Y+6, "Active Flight Plan", white, mid)
	cols := []int{b.Min.X + 16, b.Min.X + 230, b.Min.X + 340, b.Min.X + 470}
	y := b.Min.Y + 44
	c.Text(cols[0], y, "Waypoint", grey, body)
	c.TextR(cols[1], y, "DTK", grey, body)
	c.TextR(cols[2], y, "DIS", grey, body)
	c.TextR(cols[3], y, "CUM", grey, body)
	c.HLine(b.Min.X+8, b.Max.X-8, y+24, fieldRim)
	y += 34
	if !st.hasPlan || (len(planLegs(st.plan)) == 0 && st.plan.Direct == nil) {
		c.TextC(b.Min.X+b.Dx()/2, y+40, "No flight plan", grey, body)
		return
	}
	mv := 0.0
	if st.simOK {
		mv = float64(st.sim.MagVar)
	}
	here := geo.LatLon{Lat: st.gps.Lat, Lon: st.gps.Lon}
	row := func(ident string, dtk, dis, cum float64, col color.Color, haveLeg bool) {
		c.Text(cols[0], y, ident, col, mid)
		if haveLeg {
			c.TextR(cols[1], y, deg3(normDeg(dtk-mv)), col, mid)
			c.TextR(cols[2], y, strconv.FormatFloat(dis, 'f', 1, 64), col, mid)
			c.TextR(cols[3], y, strconv.FormatFloat(cum, 'f', 0, 64), col, mid)
		}
		y += 32
	}
	if d := st.plan.Direct; d != nil {
		p := geo.LatLon{Lat: d.Lat, Lon: d.Lon}
		dis := geo.Distance(here, p)
		row("-D-> "+d.Ident, geo.Bearing(here, p), dis, dis, magenta, st.gpsOK)
	}
	active := activeIndex(st)
	wps := planLegs(st.plan)
	cum := 0.0
	for i, w := range wps {
		if y > b.Max.Y-36 {
			c.TextC(b.Min.X+b.Dx()/2, y, "...", grey, body)
			break
		}
		p := geo.LatLon{Lat: w.Lat, Lon: w.Lon}
		col := color.Color(white)
		if i == active {
			col = magenta
		}
		if i == 0 {
			row(w.Ident, 0, 0, 0, col, false)
			continue
		}
		prev := wps[i-1]
		pp := geo.LatLon{Lat: prev.Lat, Lon: prev.Lon}
		dis := geo.Distance(pp, p)
		cum += dis
		row(w.Ident, geo.Bearing(pp, p), dis, cum, col, true)
	}
	for _, pr := range st.plan.Procs {
		if y > b.Max.Y-36 {
			break
		}
		c.Text(cols[0], y, pr.Airport+" "+pr.Ident, cyan, body)
		y += 26
	}
}

// drawEngPage draws the engine page (PG section 9): every engine reading
// as a bar, with fuel totals, endurance and range.
func drawEngPage(c *gfx.Canvas, st state) {
	b := c.Bounds()
	c.TextC(b.Min.X+b.Dx()/2, b.Min.Y+6, "Engine", white, mid)
	pr := st.profile
	e := unknownEngine()
	if st.engOK {
		e = st.eng[0]
	}
	cht := gauge{min: 100, max: 500, bands: []band{{100, 150, white}, {150, 435, green}, {435, 460, yellow}, {460, 463, red}}}
	rows := []struct {
		name string
		g    gauge
		v    float64
		dp   int
	}{
		{"RPM", pr.rpmRange, e.rpm, 0},
		{"Fuel Flow GPH", pr.ffRange, e.ffGPH, 1},
		{"EGT °F", pr.egt, e.egtF, 0},
		{"CHT °F", cht, e.chtF, 0},
		{"Oil PSI", pr.oilPSI, e.oilPSI, 0},
		{"Oil °F", pr.oilF, e.oilF, 0},
		{"Fuel PSI", pr.fuelPSI, e.fuelPSI, 1},
	}
	if pr.hasMAP {
		rows = append([]struct {
			name string
			g    gauge
			v    float64
			dp   int
		}{{"MAP IN", pr.mapRange, e.mapInHg, 1}}, rows...)
	}
	y := b.Min.Y + 44
	for _, r := range rows {
		hbar(c, image.Rect(b.Min.X+20, y, b.Max.X-20, y+56), r.name, r.g, r.v, r.dp, flashOn(st.now))
		y += 62
	}
	// the fuel computer's values, as the trainer's page shows them (PG
	// 9-83): two columns of three
	y += 6
	c.HLine(b.Min.X+20, b.Max.X-20, y-4, darkGrey)
	f := st.fuel
	half := (b.Dx() - 40) / 2
	for i, kv := range [][2]string{
		{"EST Fuel Remaining", galText(f.est)}, {"Fuel Used", galText(f.used)}, {"Range", numText(f.rangeNM, "NM")},
		{"Endurance", hoursText(f.endurH)}, {"Fuel at DEST", galText(f.atDest)}, {"Endur. at DEST", hoursText(f.endurDest)},
	} {
		x0 := b.Min.X + 20 + (i/3)*(half+10)
		yy := y + (i%3)*26
		c.Text(x0, yy, kv[0], white, body)
		c.TextR(x0+half-10, yy, kv[1], white, body)
	}
	drawLeanAssist(c, st)
}

// unknownEngine is an engine with every reading unknown.
func unknownEngine() engine {
	n := math.NaN()
	return engine{rpm: n, mapInHg: n, ffGPH: n, egtF: n, chtF: n, oilPSI: n, oilF: n, fuelPSI: n}
}

// drawDataBar draws the MFD's navigation data bar.
func drawDataBar(c *gfx.Canvas, r image.Rectangle, st state) {
	c.Fill(r, color.RGBA{0x1a, 0x1c, 0x20, 0xff})
	c.HLine(r.Min.X, r.Max.X, r.Max.Y-1, fieldRim)
	type item struct{ label, value string }
	gs, trk, dtk, wp, dis, ete := "---", "---°", "---°", "----", "--.-", "--:--"
	if st.gpsOK {
		gs = itoa(float64(st.gps.GSKt), 1) + "KT"
		t := float64(st.gps.TrackTrue)
		if st.simOK {
			t -= float64(st.sim.MagVar)
		}
		trk = deg3(t)
	}
	if n := st.nav; n.ok && !n.vloc && n.valid {
		dtk, wp = deg3(n.crs), n.ident
		if n.disOK {
			dis = strconv.FormatFloat(n.disNM, 'f', 1, 64) + "NM"
			if st.gpsOK && st.gps.GSKt > 30 {
				m := n.disNM / float64(st.gps.GSKt) * 60
				ete = fmt.Sprintf("%02d:%02d", int(m)/60, int(math.Mod(m, 60)))
			}
		}
	}
	items := []item{{"GS", gs}, {"DTK", dtk}, {"TRK", trk}, {"WPT", wp}, {"DIS", dis}, {"ETE", ete}}
	w := r.Dx() / len(items)
	for i, it := range items {
		x := r.Min.X + i*w + w/2
		c.TextC(x, r.Min.Y+3, it.label, white, small)
		col := color.Color(magenta)
		if it.label == "GS" || it.label == "TRK" {
			col = white
		}
		c.TextC(x, r.Min.Y+20, it.value, col, mid)
	}
}

// barKey is a label on the knob function bar and where it is.
type barKey struct {
	name string
	r    image.Rectangle
}

// barLayout lays out the knob function bar: the PFD knob functions from
// the left, the MFD pages from the MFD's right edge leftwards. In the full
// layout both knobs work the PFD, so the right side lists the PFD functions
// too, ending at the EIS's right edge (trainer).
func barLayout(full bool) (pfd, mfd []barKey) {
	y0, y1 := barRect.Min.Y, barRect.Max.Y
	x := barRect.Min.X + 6 + gfx.TextW("Push Sync", small) + 12
	for _, f := range []string{"HDG", "ALT", "VS", "IAS", "CRS", "BARO"} {
		w := gfx.TextW(f, small)
		pfd = append(pfd, barKey{f, image.Rect(x-3, y0, x+w+3, y1)})
		x += w + 8
	}
	if full {
		x = barRect.Max.X - 6 - gfx.TextW("Push Sync", small) - 12
		for i := len(knobFuncs) - 1; i >= 0; i-- {
			f := knobFuncs[i]
			w := gfx.TextW(f, small)
			mfd = append(mfd, barKey{f, image.Rect(x-w-3, y0, x+3, y1)})
			x -= w + 8
		}
		return pfd, mfd
	}
	x = mfdRect.Max.X - 4
	for _, f := range []string{"ENG", "SXM", "CHRT", "TERR", pageFPL, pageTrfc, pageMap} {
		w := gfx.TextW(f, small)
		mfd = append(mfd, barKey{f, image.Rect(x-w-3, y0, x+3, y1)})
		x -= w + 8
	}
	return pfd, mfd
}

// drawBar draws the knob function bar along the bottom (PG section 1):
// the PFD knob's functions on the left with the selected one in cyan, and
// the MFD pages on the right with the shown one in cyan. Touching a page
// shows it.
func drawBar(c *gfx.Canvas, st state) {
	b := c.Bounds()
	c.Fill(b, barBg)
	// what a push of the knob does (trainer)
	push := "Push Sync"
	switch {
	case st.kp != "":
		push = "Push Enter"
	case st.knob == "BARO":
		push = "Push STD"
	}
	c.Text(b.Min.X+6, b.Min.Y+1, push, white, small)
	pfd, mfd := barLayout(st.full)
	if st.full {
		c.TextR(b.Max.X-6, b.Min.Y+1, push, white, small)
	}
	for _, k := range pfd {
		col := color.Color(grey)
		if k.name == st.knob {
			col = cyan
		}
		c.Text(k.r.Min.X+3, b.Min.Y+1, k.name, col, small)
		c.VLine(k.r.Max.X+2, b.Min.Y+3, b.Max.Y-3, grey)
	}
	for _, k := range mfd {
		col := color.Color(grey)
		if k.name == st.mfdPage || (st.full && k.name == st.knob) {
			col = cyan
		}
		c.Text(k.r.Min.X+3, b.Min.Y+1, k.name, col, small)
		c.VLine(k.r.Min.X-2, b.Min.Y+3, b.Max.Y-3, grey)
	}
}
