package gdu1210

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strconv"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/garmin/efis"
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
		efis.FailX(m, mb.Inset(40), "NO GPS POSITION")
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
	v := mapView{efis.MapView{C: m, Here: geo.LatLon{Lat: st.gps.Lat, Lon: st.gps.Lon}, AC: ac, Up: up,
		PxPerNM: float64(ac.Y-mb.Min.Y-20) / st.rangeNM}}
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
		m.TextOn(mb.Min.X+mb.Dx()/2-gfx.TextW(s, efis.Body)/2, mb.Min.Y+8, s, efis.Yellow, mapBg, efis.Body)
	}
	rangeRing(m, ac, v.PxPerNM*st.rangeNM/2, st.rangeNM/2)
	terr := st.mfdPage == pageTerr
	if !terr {
		// overlays and Map Setup items (Aviation tab)
		if st.mapAirspace && st.setupOn[siAirspaces] {
			v.Airspace(st.airspace, st.rangeNM)
		}
		if st.mapRunways && st.setupOn[siAirports] {
			v.Runways(st.db, st.rangeNM)
		}
		v.Navaids(st.db, st.rangeNM, efis.NavFilter{
			Airports: st.setupOn[siAirports], VORs: st.setupOn[siVORs],
			NDBs: st.setupOn[siNDBs], NDBNM: st.setupRange(siNDBs),
			Ints: st.setupOn[siIntersection], IntNM: st.setupRange(siIntersection),
		})
	}
	if !terr || st.terrPlan {
		v.plan(st)
	}
	if !terr && st.setupOn[siAltArc] {
		v.altitudeArc(st)
	}
	alt := float64(st.gps.AltFt) // the targets' altitudes are true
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
	m.TextOn(mb.Min.X+8, mb.Min.Y+8, rs, efis.White, mapBg, efis.Body)
	m.TextOn(mb.Min.X+8+gfx.TextW(rs, efis.Body)+16, mb.Min.Y+8, orient, efis.White, mapBg, efis.Body)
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
		efis.Ownship(c, float64(ac.X), float64(ac.Y))
		return
	}
	hdg := float64(st.gps.TrackTrue)
	if st.attOK {
		hdg = float64(st.att.HeadingTrue)
	}
	x, y := float64(ac.X), float64(ac.Y)
	nx, ny := efis.Polar(x, y, 16, hdg-up)
	lx, ly := efis.Polar(x, y, 12, hdg-up+140)
	rx, ry := efis.Polar(x, y, 12, hdg-up-140)
	c.FillPoly([][2]float64{{nx, ny}, {lx, ly}, {x, y}, {rx, ry}}, efis.White)
}

func rangeText(nm float64) string { return strconv.FormatFloat(nm, 'f', -1, 64) + "NM" }

// rangeRing draws a dashed ring of radius r with its label.
func rangeRing(c *gfx.Canvas, ac image.Point, r, nm float64) {
	ringCol := color.RGBA{0x80, 0x80, 0x88, 0xff}
	for a := 0; a < 360; a += 6 {
		x0, y0 := efis.Polar(float64(ac.X), float64(ac.Y), r, float64(a))
		x1, y1 := efis.Polar(float64(ac.X), float64(ac.Y), r, float64(a+3))
		c.Line(int(x0), int(y0), int(x1), int(y1), ringCol)
	}
	lx, ly := efis.Polar(float64(ac.X), float64(ac.Y), r, -45)
	c.TextOn(int(lx)-20, int(ly)-10, rangeText(nm), efis.White, mapBg, efis.Body)
}

// drawTrafficPage draws the traffic map (PG section 7): the aircraft in
// the middle, 2 and 6 NM rings, heading up, and the targets with their
// relative altitudes.
func drawTrafficPage(c *gfx.Canvas, st state) {
	b := c.Bounds()
	c.TextC(b.Min.X+b.Dx()/2, b.Min.Y+6, "Traffic", efis.White, efis.Mid)
	m := c.Sub(image.Rect(b.Min.X, b.Min.Y+36, b.Max.X, b.Max.Y))
	mb := m.Bounds()
	ac := image.Pt(mb.Min.X+mb.Dx()/2, mb.Min.Y+mb.Dy()/2)
	if !st.gpsOK {
		efis.FailX(m, mb.Inset(40), "NO GPS POSITION")
		return
	}
	px := float64(mb.Dx()/2-20) / st.trfcRangeNM
	up, orient := mapUp(st)
	v := mapView{efis.MapView{C: m, Here: geo.LatLon{Lat: st.gps.Lat, Lon: st.gps.Lon}, AC: ac, Up: up, PxPerNM: px}}
	for _, r := range []float64{st.trfcRangeNM / 3, st.trfcRangeNM} {
		rangeRing(m, ac, r*px, r)
	}
	alt := float64(st.gps.AltFt) // the targets' altitudes are true
	v.traffic(st, alt)
	ownshipAt(m, st, ac, up)
	m.TextOn(mb.Max.X-8-gfx.TextW(orient, efis.Body), mb.Min.Y+8, orient, efis.White, mapBg, efis.Body)
	status := "NO TRAFFIC DATA"
	if st.trafficOK {
		status = strconv.Itoa(len(st.traffic)) + " TARGETS"
	}
	m.TextOn(mb.Min.X+8, mb.Min.Y+8, status, efis.White, mapBg, efis.Body)
}

// drawFPLPage draws the active flight plan (PG section 5, Active Flight
// Plan): each waypoint with the leg's desired track and distance and the
// cumulative distance, the active waypoint in magenta.
func drawFPLPage(c *gfx.Canvas, st state) {
	b := c.Bounds()
	c.TextC(b.Min.X+b.Dx()/2, b.Min.Y+6, "Active Flight Plan", efis.White, efis.Mid)
	cols := []int{b.Min.X + 16, b.Min.X + 230, b.Min.X + 340, b.Min.X + 470}
	y := b.Min.Y + 44
	c.Text(cols[0], y, "Waypoint", efis.Grey, efis.Body)
	c.TextR(cols[1], y, "DTK", efis.Grey, efis.Body)
	c.TextR(cols[2], y, "DIS", efis.Grey, efis.Body)
	c.TextR(cols[3], y, "CUM", efis.Grey, efis.Body)
	c.HLine(b.Min.X+8, b.Max.X-8, y+24, fieldRim)
	y += 34
	if !st.hasPlan || (len(efis.PlanLegs(st.plan)) == 0 && st.plan.Direct == nil) {
		c.TextC(b.Min.X+b.Dx()/2, y+40, "No flight plan", efis.Grey, efis.Body)
		return
	}
	mv := 0.0
	if st.simOK {
		mv = float64(st.sim.MagVar)
	}
	here := geo.LatLon{Lat: st.gps.Lat, Lon: st.gps.Lon}
	row := func(ident string, dtk, dis, cum float64, col color.Color, haveLeg bool) {
		c.Text(cols[0], y, ident, col, efis.Mid)
		if haveLeg {
			c.TextR(cols[1], y, efis.Deg3(geo.Norm360(dtk-mv)), col, efis.Mid)
			c.TextR(cols[2], y, strconv.FormatFloat(dis, 'f', 1, 64), col, efis.Mid)
			c.TextR(cols[3], y, strconv.FormatFloat(cum, 'f', 0, 64), col, efis.Mid)
		}
		y += 32
	}
	if d := st.plan.Direct; d != nil {
		p := geo.LatLon{Lat: d.Lat, Lon: d.Lon}
		dis := geo.Distance(here, p)
		row("-D-> "+d.Ident, geo.Bearing(here, p), dis, dis, efis.Magenta, st.gpsOK)
	}
	active := activeIndex(st)
	wps := efis.PlanLegs(st.plan)
	cum := 0.0
	for i, w := range wps {
		if y > b.Max.Y-36 {
			c.TextC(b.Min.X+b.Dx()/2, y, "...", efis.Grey, efis.Body)
			break
		}
		p := geo.LatLon{Lat: w.Lat, Lon: w.Lon}
		col := color.Color(efis.White)
		if i == active {
			col = efis.Magenta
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
		c.Text(cols[0], y, pr.Airport+" "+pr.Ident, efis.Cyan, efis.Body)
		y += 26
	}
}

// drawEngPage draws the engine page (PG section 9): every engine reading
// as a bar, with fuel totals, endurance and range.
func drawEngPage(c *gfx.Canvas, st state) {
	b := c.Bounds()
	c.TextC(b.Min.X+b.Dx()/2, b.Min.Y+6, "Engine", efis.White, efis.Mid)
	pr := st.profile
	e := unknownEngine()
	if st.engOK {
		e = st.eng[0]
	}
	rows := []struct {
		name string
		g    efis.Gauge
		v    float64
		dp   int
	}{
		{"RPM", pr.RPMRange, e.RPM, 0},
		{"Fuel Flow GPH", pr.FFRange, e.FFGPH, 1},
		{"EGT °F", pr.EGT, e.EGTF, 0},
		{"CHT °F", pr.CHT, e.CHTF, 0},
		{"Oil PSI", pr.OilPSI, e.OilPSI, 0},
		{"Oil °F", pr.OilF, e.OilF, 0},
		{"Fuel PSI", pr.FuelPSI, e.FuelPSI, 1},
	}
	if pr.HasMAP {
		rows = append([]struct {
			name string
			g    efis.Gauge
			v    float64
			dp   int
		}{{"MAP IN", pr.MAPRange, e.MAPInHg, 1}}, rows...)
	}
	y := b.Min.Y + 44
	for _, r := range rows {
		efis.HBar(c, image.Rect(b.Min.X+20, y, b.Max.X-20, y+56), r.name, r.g, r.v, r.dp, efis.FlashOn(st.now))
		y += 62
	}
	// the fuel computer's values, as the trainer's page shows them (PG
	// 9-83): two columns of three
	y += 6
	c.HLine(b.Min.X+20, b.Max.X-20, y-4, efis.DarkGrey)
	f := st.fuel
	half := (b.Dx() - 40) / 2
	for i, kv := range [][2]string{
		{"EST Fuel Remaining", galText(f.est)}, {"Fuel Used", galText(f.used)}, {"Range", numText(f.rangeNM, "NM")},
		{"Endurance", hoursText(f.endurH)}, {"Fuel at DEST", galText(f.atDest)}, {"Endur. at DEST", hoursText(f.endurDest)},
	} {
		x0 := b.Min.X + 20 + (i/3)*(half+10)
		yy := y + (i%3)*26
		c.Text(x0, yy, kv[0], efis.White, efis.Body)
		c.TextR(x0+half-10, yy, kv[1], efis.White, efis.Body)
	}
	drawLeanAssist(c, st)
}

// unknownEngine is an engine with every reading unknown.
func unknownEngine() efis.Engine {
	return efis.NoEngine()
}

// drawDataBar draws the MFD's navigation data bar.
func drawDataBar(c *gfx.Canvas, r image.Rectangle, st state) {
	c.Fill(r, color.RGBA{0x1a, 0x1c, 0x20, 0xff})
	c.HLine(r.Min.X, r.Max.X, r.Max.Y-1, fieldRim)
	type item struct{ label, value string }
	gs, trk, dtk, wp, dis, ete := "---", "---°", "---°", "----", "--.-", "--:--"
	if st.gpsOK {
		gs = efis.Itoa(float64(st.gps.GSKt), 1) + "KT"
		t := float64(st.gps.TrackTrue)
		if st.simOK {
			t -= float64(st.sim.MagVar)
		}
		trk = efis.Deg3(t)
	}
	if n := st.nav; n.ok && !n.vloc && n.valid {
		dtk, wp = efis.Deg3(n.crs), n.ident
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
		c.TextC(x, r.Min.Y+3, it.label, efis.White, efis.Small)
		col := color.Color(efis.Magenta)
		if it.label == "GS" || it.label == "TRK" {
			col = efis.White
		}
		c.TextC(x, r.Min.Y+20, it.value, col, efis.Mid)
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
	x := barRect.Min.X + 6 + gfx.TextW("Push Sync", efis.Small) + 12
	for _, f := range []string{"HDG", "ALT", "VS", "IAS", "CRS", "BARO"} {
		w := gfx.TextW(f, efis.Small)
		pfd = append(pfd, barKey{f, image.Rect(x-3, y0, x+w+3, y1)})
		x += w + 8
	}
	if full {
		x = barRect.Max.X - 6 - gfx.TextW("Push Sync", efis.Small) - 12
		for i := len(knobFuncs) - 1; i >= 0; i-- {
			f := knobFuncs[i]
			w := gfx.TextW(f, efis.Small)
			mfd = append(mfd, barKey{f, image.Rect(x-w-3, y0, x+3, y1)})
			x -= w + 8
		}
		return pfd, mfd
	}
	x = mfdRect.Max.X - 4
	for _, f := range []string{"ENG", "SXM", "CHRT", "TERR", pageFPL, pageTrfc, pageMap} {
		w := gfx.TextW(f, efis.Small)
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
	c.Text(b.Min.X+6, b.Min.Y+1, push, efis.White, efis.Small)
	pfd, mfd := barLayout(st.full)
	if st.full {
		c.TextR(b.Max.X-6, b.Min.Y+1, push, efis.White, efis.Small)
	}
	for _, k := range pfd {
		col := color.Color(efis.Grey)
		if k.name == st.knob {
			col = efis.Cyan
		}
		c.Text(k.r.Min.X+3, b.Min.Y+1, k.name, col, efis.Small)
		c.VLine(k.r.Max.X+2, b.Min.Y+3, b.Max.Y-3, efis.Grey)
	}
	for _, k := range mfd {
		col := color.Color(efis.Grey)
		if k.name == st.mfdPage || (st.full && k.name == st.knob) {
			col = efis.Cyan
		}
		c.Text(k.r.Min.X+3, b.Min.Y+1, k.name, col, efis.Small)
		c.VLine(k.r.Min.X-2, b.Min.Y+3, b.Max.Y-3, efis.Grey)
	}
}
