package gi275

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"time"

	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/garmin/efis"
)

// The pages other than the ADI. The HSI, the map layers, the traffic and
// terrain alerting and the engine gauges are the shared ones
// (panels/garmin/efis), sized for the round screen.

// The HSI card on the HSI and HSI Map pages: as large as the round
// screen allows with the heading box above and the buttons below.
const (
	hsiCY = 240
	hsiR  = 160
)

func hsiCard(c *gfx.Canvas) efis.HSI { return efis.HSI{C: c, CX: cx, CY: hsiCY, R: hsiR} }

// drawHeadingBox draws the heading readout above the lubber line, with
// "TRK" when the card shows the GPS track.
func drawHeadingBox(c *gfx.Canvas, st state, hdg float64, trk bool) {
	box := image.Rect(cx-38, 22, cx+38, 52)
	c.FillRound(box, 5, black)
	c.RoundRect(box, 5, 2, white)
	col := color.Color(white)
	if trk {
		col = magenta
		c.TextR(box.Min.X-4, box.Min.Y+(box.Dy()-gfx.LineH(body))/2, "TRK", magenta, body)
	}
	c.TextC(cx, box.Min.Y+(box.Dy()-gfx.LineH(mid))/2, efis.Deg3(hdg), col, mid)
}

// drawHSIPage draws the 'HSI' page (GI 275 PG 2.x, HSI): the rotating
// compass card with the heading bug, the ground track, the turn rate
// band, the course pointer and deviation of the CDI source, the bearing
// pointers that are on, and the HDG, CDI and CRS buttons.
func drawHSIPage(c *gfx.Canvas, st state) {
	c.Fill(c.Bounds(), black)
	hdg, trk, ok := st.heading()
	if !ok {
		efis.FailX(c, image.Rect(cx-120, hsiCY-120, cx+120, hsiCY+120), "HDG")
		return
	}
	h := hsiCard(c)
	h.Disc()
	h.Card(hdg)
	if st.attOK {
		// the heading 6 s ahead at the present rate of turn
		h.TurnBand(float64(st.att.TurnRate)*6, float64(st.att.TurnRate), tapeBg)
	}
	if st.apOK {
		h.HeadingBug(hdg, float64(st.ap.HeadingLock))
	}
	if st.gpsOK && st.gps.GSKt >= 5 {
		h.Track(hdg, st.trackMag())
	}
	for i, b := range st.bearing {
		h.BearingPointer(i, b, hdg)
	}
	h.Course(st.cdi, hdg)
	h.Aircraft()
	h.Lubber()
	drawHeadingBox(c, st, hdg, trk)
	drawBearingInfo(c, st)
	drawVDIRight(c, st)
}

// drawBearingInfo shows each bearing pointer's source and station at the
// card's sides.
func drawBearingInfo(c *gfx.Canvas, st state) {
	for i, b := range st.bearing {
		if b.Src == "" {
			continue
		}
		x, y := 22, hsiCY+70
		if i == 1 {
			x = W - 96
		}
		c.Text(x, y, strconv.Itoa(i+1)+" "+b.Src, efis.BearingCol, small)
		s := "NO DATA"
		if b.OK {
			s = b.Ident
		}
		c.Text(x, y+16, s, efis.BearingCol, small)
	}
}

// drawVDIRight draws the vertical deviation right of the card: the
// glideslope or glidepath, or VNAV.
func drawVDIRight(c *gfx.Canvas, st state) {
	if !st.cdi.OK || !st.cdi.GSOK {
		return
	}
	x, cy := W-44, hsiCY
	r := image.Rect(x-10, cy-74, x+10, cy+74)
	c.ShadeRound(r, 5, tapeBg)
	for _, d := range []int{-2, -1, 1, 2} {
		c.Ring(x, cy+d*30, 4, 2, white)
	}
	c.ThickLine(x-8, cy, x+8, cy, 2, white)
	col := efis.NavColour(st.cdi)
	src := "G"
	if st.cdi.VNAVOK {
		src = "V"
	}
	c.TextC(x, r.Min.Y-gfx.LineH(small)-2, src, col, small)
	yy := float64(cy) - math.Max(-1, math.Min(1, st.cdi.GSDev))*60
	xf := float64(x)
	c.FillPoly([][2]float64{{xf, yy - 9}, {xf + 7, yy}, {xf, yy + 9}, {xf - 7, yy}}, col)
}

// drawCDIPage draws the 'CDI' page (GI 275 PG 2.x, CDI): the CDI source
// and GPS phase, the waypoint or station and its distance, a wide
// deviation scale with the TO/FROM arrow, the course, and the vertical
// deviation.
func drawCDIPage(c *gfx.Canvas, st state) {
	c.Fill(c.Bounds(), black)
	n := st.cdi
	if !n.OK {
		c.TextC(cx, 200, "NO CDI SOURCE", grey, mid)
		return
	}
	col := efis.NavColour(n)
	c.TextC(cx, 70, n.Name, col, mid)
	if !n.VLOC && n.Phase != "" {
		c.TextC(cx, 100, n.Phase, col, body)
	}
	if n.Ident != "" {
		s := n.Ident
		if n.DisOK {
			s += "  " + strconv.FormatFloat(n.DisNM, 'f', 1, 64) + "NM"
		}
		c.TextC(cx, 150, s, white, mid)
	}
	if n.OBS != "" {
		c.TextC(cx, 182, n.OBS, yellow, body)
	}
	const y, dot = 250, 44
	bg := image.Rect(cx-200, y-30, cx+200, y+30)
	c.ShadeRound(bg, 8, tapeBg)
	for _, d := range []int{-2, -1, 1, 2} {
		c.Ring(cx+d*dot, y, 6, 2, white)
	}
	c.ThickLine(cx, y-26, cx, y+26, 3, white)
	if !n.Valid {
		efis.FailX(c, image.Rect(cx-90, y-28, cx+90, y+28), "")
	} else {
		x := float64(cx) + math.Max(-1, math.Min(1, n.Dev))*2*dot
		c.FillPoly([][2]float64{{x - 6, y - 24}, {x + 6, y - 24}, {x + 6, y + 24}, {x - 6, y + 24}}, col)
		switch n.ToFrom {
		case labels.ToFromTo:
			efis.Tri(c, x-12, y-26, x+12, y-26, x, y-42, col)
		case labels.ToFromFrom:
			efis.Tri(c, x-12, y+26, x+12, y+26, x, y+42, col)
		}
	}
	if st.solOK && !n.VLOC {
		c.TextC(cx, 300, "XTK "+strconv.FormatFloat(math.Abs(float64(st.sol.XTKNM)), 'f', 2, 64)+"NM", white, body)
	}
	drawVDIRight(c, st)
}

// drawHSIMapPage draws the 'HSI Map' page (GI 275 PG 2.x, HSI Map): the
// compass card with a heading-up map inside it, the course as an arrow
// on the rim, the aircraft in the centre, the range and the buttons.
func drawHSIMapPage(c *gfx.Canvas, st state) {
	c.Fill(c.Bounds(), black)
	hdg, trk, ok := st.heading()
	if !ok {
		efis.FailX(c, image.Rect(cx-120, hsiCY-120, cx+120, hsiCY+120), "HDG")
		return
	}
	h := hsiCard(c)
	h.Disc()
	if up, ok := st.headingTrue(); ok && st.gpsOK {
		in := float64(hsiR - 22)
		v := efis.MapView{C: c, Here: st.here(), AC: image.Pt(cx, hsiCY), Up: up, PxPerNM: in / st.hsiRange,
			ClipR: in, ClipC: image.Pt(cx, hsiCY)}
		alt := float64(st.air.AltIndFt)
		if st.hsiTerrain && st.terrain != nil && st.airOK {
			v.Terrain(st.terrain, alt, true)
		}
		if st.hasPlan {
			v.Plan(st.plan)
		}
		if st.hsiTraffic && st.trafficOK {
			o, ok := st.own()
			v.Traffic(st.traffic, o, ok, alt)
		}
		s := efis.RangeText(st.hsiRange)
		x, y := cx-hsiR+30, hsiCY+hsiR-60
		c.TextOn(x, y, s, white, black, body)
	}
	h.Card(hdg)
	if st.apOK {
		h.HeadingBug(hdg, float64(st.ap.HeadingLock))
	}
	if st.gpsOK && st.gps.GSKt >= 5 {
		h.Track(hdg, st.trackMag())
	}
	h.CoursePointer(st.cdi, hdg)
	efis.Ownship(c, cx, hsiCY)
	h.Lubber()
	drawHeadingBox(c, st, hdg, trk)
}

// Map orientations (Map Options > Orientation).
const (
	orientNorth   = "North Up"
	orientTrack   = "Track Up"
	orientHeading = "Heading Up"
)

// mapPxPerRange is how far the range reaches on the round map: the range
// ring's radius.
const mapPxPerRange = 180.0

// mapView is the Map page's projection: centred on the aircraft, or the
// panned point, with its orientation.
func mapView(c *gfx.Canvas, st state) (efis.MapView, float64) {
	up := 0.0
	switch st.mapOrient {
	case orientTrack:
		if st.gps.GSKt > 5 {
			up = float64(st.gps.TrackTrue)
		} else if h, ok := st.headingTrue(); ok {
			up = h
		}
	case orientHeading:
		if h, ok := st.headingTrue(); ok {
			up = h
		}
	}
	here := st.here()
	if st.panN != 0 || st.panE != 0 {
		here = geo.Destination(geo.Destination(here, 0, st.panN), 90, st.panE)
	}
	return efis.MapView{C: c, Here: here, AC: image.Pt(cx, cx), Up: up, PxPerNM: mapPxPerRange / st.mapRange,
		ClipR: R - 2, ClipC: image.Pt(cx, cx)}, up
}

// drawMapPage draws the 'Map' page (GI 275 PG section 3, Map): the
// aircraft in the middle, north up unless the options say otherwise,
// topographic shading, airspace, runways, airports and navaids, the
// flight plan and traffic, a range ring, and the Range button. A drag
// pans the map; a push of the knob brings it back over the aircraft.
func drawMapPage(c *gfx.Canvas, st state) {
	c.Fill(c.Bounds(), color.RGBA{0x10, 0x18, 0x20, 0xff})
	if !st.gpsOK {
		c.TextC(cx, 200, "NO GPS POSITION", yellow, mid)
		return
	}
	v, up := mapView(c, st)
	rng := st.mapRange * float64(R) / mapPxPerRange
	if st.mapTopo && st.terrain != nil {
		v.Terrain(st.terrain, 0, false)
	}
	if st.mapAirspc && st.airspace != nil {
		v.Airspace(st.airspace, rng)
	}
	if st.mapRunways && st.db != nil {
		v.Runways(st.db, rng)
	}
	if st.db != nil {
		v.Navaids(st.db, rng, efis.NavFilter{Airports: true, VORs: true, NDBs: st.mapRange <= 20,
			Ints: st.mapRange <= 10, NDBNM: 40, IntNM: 10})
	}
	if st.hasPlan {
		v.Plan(st.plan)
	}
	o, ownOK := st.own()
	if st.mapTraffic && st.trafficOK {
		v.Traffic(st.traffic, o, ownOK, float64(st.air.AltIndFt))
	}
	ax, ay := v.XY(st.here())
	efis.RangeRing(c, image.Pt(cx, cx), mapPxPerRange, st.mapRange, color.RGBA{0x10, 0x18, 0x20, 0xff})
	if v.Inside(ax, ay, 0) {
		hdg := float64(st.gps.TrackTrue)
		if h, ok := st.headingTrue(); ok {
			hdg = h
		}
		efis.OwnshipTurned(c, ax, ay, hdg, up)
	}
	// north arrow, and the orientation
	nx, ny := efis.Polar(cx, cx, R-40, -up)
	c.TextC(int(nx), int(ny)-gfx.LineH(body)/2, "N", white, body)
	c.TextC(cx, 112, map[string]string{orientNorth: "NORTH UP", orientTrack: "TRK UP", orientHeading: "HDG UP"}[st.mapOrient], grey, small)
	if st.panN != 0 || st.panE != 0 {
		c.TextC(cx, 386, "Push knob: centre", grey, small)
	}
}

// Traffic altitude filters (Traffic Options > Altitude Filter).
const (
	filterNormal = "Normal"       // ±2700 ft
	filterAbove  = "Above"        // -2700 to +9000 ft
	filterBelow  = "Below"        // -9000 to +2700 ft
	filterAll    = "Unrestricted" // all
)

// filterTraffic keeps the targets within the altitude filter.
func filterTraffic(ts []labels.TrafficRec, own float64, f string) []labels.TrafficRec {
	lo, hi := -2700.0, 2700.0
	switch f {
	case filterAbove:
		hi = 9000
	case filterBelow:
		lo = -9000
	case filterAll:
		return ts
	}
	var out []labels.TrafficRec
	for _, t := range ts {
		if d := float64(t.AltFt) - own; d >= lo && d <= hi {
			out = append(out, t)
		}
	}
	return out
}

// drawTrafficPage draws the 'Traffic' page (GI 275 PG section 4,
// Traffic): heading up, rings at the range and half of it, the targets
// with their relative altitude and trend, the altitude filter and the
// Range button.
func drawTrafficPage(c *gfx.Canvas, st state) {
	c.Fill(c.Bounds(), black)
	up, ok := st.headingTrue()
	if !st.trafficOK || !st.gpsOK || !ok {
		c.TextC(cx, 200, "NO TRAFFIC DATA", yellow, mid)
		return
	}
	v := efis.MapView{C: c, Here: st.here(), AC: image.Pt(cx, cx), Up: up, PxPerNM: mapPxPerRange / st.trfcRange,
		ClipR: R - 2, ClipC: image.Pt(cx, cx)}
	efis.RangeRing(c, image.Pt(cx, cx), mapPxPerRange, st.trfcRange, black)
	efis.RangeRing(c, image.Pt(cx, cx), mapPxPerRange/2, st.trfcRange/2, black)
	alt := float64(st.air.AltIndFt)
	o, ownOK := st.own()
	v.Traffic(filterTraffic(st.traffic, alt, st.trfcFilter), o, ownOK, alt)
	efis.Ownship(c, cx, cx)
	c.TextC(cx, 112, "ALT "+st.trfcFilter, grey, small)
	if st.tas > 0 {
		c.TextC(cx, 132, "TRAFFIC", yellow, body)
	}
}

// drawTerrainPage draws the 'Terrain' page (GI 275 PG section 4,
// Terrain): heading up, terrain coloured by its height relative to the
// aircraft (red within 100 ft below, yellow within 1000 ft below), the
// range ring, the alert and the Range button.
func drawTerrainPage(c *gfx.Canvas, st state) {
	c.Fill(c.Bounds(), black)
	up, ok := st.headingTrue()
	switch {
	case st.terrain == nil:
		c.TextC(cx, 200, "NO TERRAIN DATA", yellow, mid)
		return
	case !st.gpsOK || !st.airOK || !ok:
		c.TextC(cx, 200, "TERRAIN FAIL", yellow, mid)
		return
	}
	v := efis.MapView{C: c, Here: st.here(), AC: image.Pt(cx, cx), Up: up, PxPerNM: mapPxPerRange / st.terrRange,
		ClipR: R - 2, ClipC: image.Pt(cx, cx)}
	v.Terrain(st.terrain, float64(st.air.AltIndFt), true)
	efis.RangeRing(c, image.Pt(cx, cx), mapPxPerRange, st.terrRange, black)
	efis.Ownship(c, cx, cx)
	switch {
	case st.terrInhibit:
		c.TextC(cx, 112, "TER INHIBIT", yellow, body)
	case st.terrLevel == efis.TerrainWarning:
		c.TextC(cx, 112, "PULL UP", red, mid)
	case st.terrLevel == efis.TerrainCaution:
		c.TextC(cx, 112, "TERRAIN AHEAD", yellow, mid)
	}
	if st.terrLegend {
		drawTerrainLegend(c)
	}
}

// drawTerrainLegend shows the colours (Terrain Options > Legend).
func drawTerrainLegend(c *gfx.Canvas) {
	r := image.Rect(cx-110, 300, cx+110, 392)
	c.FillRound(r, 5, color.RGBA{0, 0, 0, 0xd0})
	for i, row := range []struct {
		col   color.Color
		label string
	}{{efis.TerrainRed, "Above -100FT"}, {efis.TerrainYellow, "-100 to -1000FT"}, {efis.TerrainBlack, "Below -1000FT"}} {
		y := r.Min.Y + 6 + i*28
		c.Fill(image.Rect(r.Min.X+10, y, r.Min.X+30, y+20), row.col)
		c.Rect(image.Rect(r.Min.X+10, y, r.Min.X+30, y+20), grey)
		c.Text(r.Min.X+38, y+2, row.label, white, small)
	}
}

// The MFD Data page's fields (GI 275 PG section 3, MFD Data).
var dataChoices = []string{"Active WPT", "BRG", "DIS", "DIS to DEST", "DTK", "ETA", "ETE", "GS", "GSL",
	"OAT", "TAS", "TKE", "TRK", "XTK", "Time", "Fuel Flow"}

var defaultDataFields = [6]string{"Active WPT", "DIS", "BRG", "ETE", "GS", "TRK"}

// dataRect is field i of the page: two columns of three.
func dataRect(i int) image.Rectangle {
	x := cx - 176 + (i%2)*180
	y := 134 + (i/2)*84
	return image.Rect(x, y, x+172, y+76)
}

// dataValue is a field's value.
func dataValue(st state, f string) string {
	dash := "----"
	nm := func(v float32) string { return strconv.FormatFloat(float64(v), 'f', 1, 64) + "NM" }
	sol := st.solOK && st.sol.Valid && st.sol.Active
	gs := float64(st.gps.GSKt)
	switch f {
	case "Active WPT":
		if st.cdi.Ident != "" {
			return st.cdi.Ident
		}
	case "BRG":
		if sol {
			return efis.Deg3(float64(st.sol.BRGMag))
		}
	case "DIS":
		if st.cdi.DisOK {
			return strconv.FormatFloat(st.cdi.DisNM, 'f', 1, 64) + "NM"
		}
	case "DIS to DEST":
		if d, ok := destDistance(st); ok {
			return strconv.FormatFloat(d, 'f', 1, 64) + "NM"
		}
	case "DTK":
		if sol {
			return efis.Deg3(float64(st.sol.DTKMag))
		}
	case "ETE", "ETA":
		if !st.cdi.DisOK || !st.gpsOK || gs < 30 {
			break
		}
		d := time.Duration(st.cdi.DisNM / gs * float64(time.Hour))
		if f == "ETA" {
			return st.now.Add(d).UTC().Format("15:04") + "Z"
		}
		return hhmm(d)
	case "GS":
		if st.gpsOK {
			return efis.Itoa(gs, 1) + "KT"
		}
	case "GSL":
		if st.gpsOK {
			return efis.Itoa(float64(st.gps.AltFt), 1) + "FT"
		}
	case "OAT":
		if st.airOK {
			return strconv.Itoa(int(math.Round(float64(st.air.OATC)))) + "°C"
		}
	case "TAS":
		if st.airOK && st.tasKt > 0 {
			return efis.Itoa(st.tasKt, 1) + "KT"
		}
	case "TKE":
		if sol {
			return strconv.FormatFloat(math.Abs(float64(st.sol.TKE)), 'f', 0, 64) + "°"
		}
	case "TRK":
		if st.gpsOK && gs >= 5 {
			return efis.Deg3(st.trackMag())
		}
	case "XTK":
		if sol {
			return nm(float32(math.Abs(float64(st.sol.XTKNM))))
		}
	case "Time":
		return st.now.UTC().Format("15:04:05") + "Z"
	case "Fuel Flow":
		if st.engOK && !math.IsNaN(st.eng.FFGPH) {
			return strconv.FormatFloat(st.eng.FFGPH, 'f', 1, 64) + "GPH"
		}
	}
	return dash
}

// hhmm formats a duration as hours and minutes.
func hhmm(d time.Duration) string {
	m := int(d.Round(time.Minute).Minutes())
	return strconv.Itoa(m/60) + ":" + strconv.Itoa(m%60/10) + strconv.Itoa(m%10)
}

// destination is the flight plan's last waypoint.
func destination(st state) (string, geo.LatLon, bool) {
	if !st.hasPlan || len(st.plan.Waypoints) == 0 {
		return "", geo.LatLon{}, false
	}
	w := st.plan.Waypoints[len(st.plan.Waypoints)-1]
	return w.Ident, geo.LatLon{Lat: w.Lat, Lon: w.Lon}, true
}

// destDistance is the distance to the destination along the plan from
// the active waypoint, or direct without one.
func destDistance(st state) (float64, bool) {
	_, dest, ok := destination(st)
	if !ok || !st.gpsOK {
		return 0, false
	}
	legs := efis.PlanLegs(st.plan)
	i := efis.ActiveIndex(st.plan)
	if i < 0 || i >= len(legs) {
		return geo.Distance(st.here(), dest), true
	}
	d := geo.Distance(st.here(), geo.LatLon{Lat: legs[i].Lat, Lon: legs[i].Lon})
	for j := i; j+1 < len(legs); j++ {
		d += geo.Distance(geo.LatLon{Lat: legs[j].Lat, Lon: legs[j].Lon}, geo.LatLon{Lat: legs[j+1].Lat, Lon: legs[j+1].Lon})
	}
	return d, true
}

// drawDataPage draws the 'MFD Data' page: the destination at the top and
// six fields the pilot picks by touching them.
func drawDataPage(c *gfx.Canvas, st state) {
	c.Fill(c.Bounds(), black)
	dest := "NO DESTINATION"
	if id, _, ok := destination(st); ok {
		dest = "DEST " + id
	}
	c.TextC(cx, 90, dest, white, mid)
	for i, f := range st.dataFields {
		r := dataRect(i)
		c.FillRound(r, 6, color.RGBA{0x10, 0x14, 0x1a, 0xff})
		c.RoundRect(r, 6, 1, cyan)
		c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+6, f, cyan, small)
		c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+32, dataValue(st, f), white, mid)
	}
}

// The engine pages (GI 275 PG section 8, EIS): RPM and manifold pressure
// at the top of each, the gauges of the shared EIS below. A touch on the
// CHT/EGT bars or the fuel opens their pages; on RPM or MAP the main
// page.
var (
	eisTop   = image.Rect(60, 40, W-60, 200)   // the RPM and MAP dials
	eisTemps = image.Rect(60, 340, W-60, 394)  // the EGT bar
	eisFuel  = image.Rect(60, 394, W-60, H-20) // the tank line
)

// drawEngineTop draws the RPM and MAP dials, or the RPM alone with a
// fixed-pitch propeller.
func drawEngineTop(c *gfx.Canvas, st state) {
	fl := st.now.UnixMilli()%1000 < 500
	pr := st.engPr
	if pr.HasMAP {
		efis.Dial(c, cx-82, 122, 70, pr.MAPRange, st.eng.MAPInHg, "MAP", "IN", 1, white, fl)
		efis.Dial(c, cx+82, 122, 70, pr.RPMRange, st.eng.RPM, "RPM", "", 0, green, fl)
	} else {
		efis.Dial(c, cx, 122, 76, pr.RPMRange, st.eng.RPM, "RPM", "", 0, green, fl)
	}
}

// drawEISPage draws the 'Main EIS' page: RPM and MAP, oil pressure and
// temperature, fuel flow, EGT and the fuel in each tank.
func drawEISPage(c *gfx.Canvas, st state) {
	c.Fill(c.Bounds(), efis.EISPanel)
	drawEngineTop(c, st)
	fl := st.now.UnixMilli()%1000 < 500
	pr, e := st.engPr, st.eng
	x0, x1 := 74, W-74
	y := 206
	for _, g := range []struct {
		name string
		g    efis.Gauge
		v    float64
		dp   int
	}{{"Oil PSI", pr.OilPSI, e.OilPSI, 0}, {"Oil °F", pr.OilF, e.OilF, 0}, {"FF GPH", pr.FFRange, e.FFGPH, 1},
		{"EGT °F", pr.EGT, e.EGTF, 0}} {
		efis.HBar(c, image.Rect(x0, y, x1, y+44), g.name, g.g, g.v, g.dp, fl)
		y += 46
	}
	drawTankLine(c, st, 400)
	if !st.engOK {
		efis.FailX(c, image.Rect(70, 50, W-70, 360), "ENGINE")
	}
}

// drawTankLine shows each tank's quantity in a line.
func drawTankLine(c *gfx.Canvas, st state, y int) {
	s := "GAL"
	for _, t := range st.engPr.Tanks {
		v := "--"
		if st.afrOK {
			v = strconv.Itoa(int(math.Round(efis.TankGal(st.afr, t.Which))))
		}
		s += "  " + t.Label + " " + v
	}
	c.TextC(cx, y, s, white, small)
}

// drawCHTEGTPage draws the 'CHT/EGT' page: EGT (cyan) and CHT (green) as
// bars against their scales, with the values. The simulators report one
// EGT and one CHT per engine, so there is one pair of bars, not one per
// cylinder.
func drawCHTEGTPage(c *gfx.Canvas, st state) {
	c.Fill(c.Bounds(), efis.EISPanel)
	c.TextC(cx, 40, "CHT/EGT", white, mid)
	rpm := "RPM " + efis.ValueText(st.eng.RPM, 0)
	if st.engPr.HasMAP {
		rpm += "   MAP " + efis.ValueText(st.eng.MAPInHg, 1)
	}
	c.TextC(cx, 72, rpm, white, body)
	bar := func(x int, name string, g efis.Gauge, v float64, col color.Color) {
		r := image.Rect(x-26, 110, x+26, 350)
		c.Fill(r, color.RGBA{0x18, 0x1c, 0x22, 0xff})
		c.Rect(r, grey)
		if !math.IsNaN(v) {
			f := math.Max(0, math.Min(1, (v-g.Min)/(g.Max-g.Min)))
			top := r.Max.Y - int(f*float64(r.Dy()))
			bc := col
			if b := efis.BandColour(g, v); b == red || b == yellow {
				bc = b
			}
			c.Fill(image.Rect(r.Min.X+2, top, r.Max.X-2, r.Max.Y-1), bc)
		}
		c.TextC(x, r.Max.Y+6, name, col, body)
		c.TextC(x, r.Max.Y+28, efis.ValueText(v, 0)+"°F", white, mid)
	}
	bar(cx-70, "EGT", st.engPr.EGT, st.eng.EGTF, cyan)
	bar(cx+70, "CHT", st.engPr.CHT, st.eng.CHTF, green)
	if !st.engOK {
		efis.FailX(c, image.Rect(120, 100, W-120, 400), "ENGINE")
	}
}

// fuelView is the Fuel page's numbers: the fuel on board from the tanks,
// the flow, what was burned, and how long and how far it lasts at the
// present flow and ground speed.
type fuelView struct {
	remGal, ffGPH, usedGal float64
	endur                  time.Duration
	rangeNM, nmPerGal      float64
	ok, flowOK, gsOK       bool
}

func fuelFrom(st state) fuelView {
	f := fuelView{usedGal: st.fuel.usedGal}
	if st.afrOK {
		for _, t := range st.engPr.Tanks {
			f.remGal += efis.TankGal(st.afr, t.Which)
		}
		f.ok = true
	}
	if st.engOK && !math.IsNaN(st.eng.FFGPH) && st.eng.FFGPH > 0.5 {
		f.ffGPH, f.flowOK = st.eng.FFGPH, true
	}
	if f.ok && f.flowOK {
		f.endur = time.Duration(f.remGal / f.ffGPH * float64(time.Hour))
		if st.gpsOK && st.gps.GSKt > 30 {
			f.gsOK = true
			f.rangeNM = f.endur.Hours() * float64(st.gps.GSKt)
			f.nmPerGal = float64(st.gps.GSKt) / f.ffGPH
		}
	}
	return f
}

// drawFuelPage draws the 'Fuel' page: fuel remaining, flow, used,
// endurance, range and economy, with the tank bars.
func drawFuelPage(c *gfx.Canvas, st state) {
	c.Fill(c.Bounds(), efis.EISPanel)
	c.TextC(cx, 40, "Fuel", white, mid)
	f := fuelFrom(st)
	gal := func(v float64, ok bool) string {
		if !ok {
			return "--.-"
		}
		return strconv.FormatFloat(v, 'f', 1, 64) + " GAL"
	}
	rows := []struct{ label, v string }{
		{"Fuel Remaining", gal(f.remGal, f.ok)},
		{"Fuel Flow", map[bool]string{true: strconv.FormatFloat(f.ffGPH, 'f', 1, 64) + " GPH", false: "--.-"}[f.flowOK]},
		{"Fuel Used", gal(f.usedGal, true)},
		{"Endurance", map[bool]string{true: hhmm(f.endur), false: "--:--"}[f.ok && f.flowOK]},
		{"Range", map[bool]string{true: strconv.Itoa(int(f.rangeNM)) + " NM", false: "---"}[f.gsOK]},
		{"Economy", map[bool]string{true: strconv.FormatFloat(f.nmPerGal, 'f', 1, 64) + " NM/GAL", false: "--.-"}[f.gsOK]},
	}
	for i, r := range rows {
		y := 84 + i*34
		c.Text(84, y, r.label, grey, body)
		c.TextR(W-84, y, r.v, white, body)
	}
	efis.FuelQty(c, image.Rect(110, 300, W-110, 410), st.engPr, st.afr, st.afrOK)
}

// touchEngine is a touch on an engine page: the gauges lead to their
// pages.
func (p *Panel) touchEngine(st state, pt image.Point) {
	switch {
	case pt.In(eisTop):
		p.goPage(pageEIS)
	case st.shown() == pageEIS && pt.In(eisTemps):
		p.goPage(pageCHTEGT)
	case st.shown() == pageEIS && pt.In(eisFuel):
		p.goPage(pageFuel)
	}
}
