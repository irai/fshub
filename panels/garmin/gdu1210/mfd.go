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

// mapRangeNM is the MFD map's range: the distance from the aircraft to the
// top of the map. The range knob comes in phase 3.
const mapRangeNM = 20.0

// drawMFD draws the MFD pane's map page (PG 5-6): a heading-up moving map
// with the flight plan (the active leg magenta, the rest white), range
// rings, the aircraft and a data bar of GS, DTK, TRK, the active waypoint,
// its distance and ETE. Terrain, traffic and the other pages come in
// phase 3.
func drawMFD(c *gfx.Canvas, st state) {
	b := c.Bounds()
	c.Fill(b, mapBg)
	bar := image.Rect(b.Min.X, b.Min.Y, b.Max.X, b.Min.Y+50)
	drawDataBar(c, bar, st)
	m := c.Sub(image.Rect(b.Min.X, bar.Max.Y, b.Max.X, b.Max.Y))
	mb := m.Bounds()
	// the aircraft sits low on the map, as on a heading-up map
	ac := image.Pt(mb.Min.X+mb.Dx()/2, mb.Max.Y-170)
	pxPerNM := float64(ac.Y-mb.Min.Y-20) / mapRangeNM
	if !st.gpsOK {
		failX(m, mb.Inset(40), "NO GPS POSITION")
		return
	}
	up := float64(st.gps.TrackTrue)
	orient := "TRK UP"
	if st.attOK {
		up = float64(st.att.HeadingTrue)
		orient = "HDG UP"
	}
	here := geo.LatLon{Lat: st.gps.Lat, Lon: st.gps.Lon}
	toXY := func(p geo.LatLon) (float64, float64) {
		d := geo.Distance(here, p) * pxPerNM
		return polar(float64(ac.X), float64(ac.Y), d, geo.Bearing(here, p)-up)
	}
	// range ring at half range, with its label
	rr := int(pxPerNM * mapRangeNM / 2)
	ringCol := color.RGBA{0x80, 0x80, 0x88, 0xff}
	for a := 0; a < 360; a += 6 {
		x0, y0 := polar(float64(ac.X), float64(ac.Y), float64(rr), float64(a))
		x1, y1 := polar(float64(ac.X), float64(ac.Y), float64(rr), float64(a+3))
		m.Line(int(x0), int(y0), int(x1), int(y1), ringCol)
	}
	lx, ly := polar(float64(ac.X), float64(ac.Y), float64(rr), -45)
	m.TextOn(int(lx)-20, int(ly)-10, strconv.FormatFloat(mapRangeNM/2, 'f', -1, 64)+"NM", white, mapBg, body)

	drawPlanOnMap(m, st, toXY)

	// aircraft symbol: a white aeroplane pointing up (heading up)
	x, y := float64(ac.X), float64(ac.Y)
	c.FillPoly([][2]float64{{x, y - 16}, {x + 3, y - 6}, {x + 16, y + 2}, {x + 16, y + 5}, {x + 3, y + 2}, {x + 2, y + 11}, {x + 7, y + 15}, {x - 7, y + 15}, {x - 2, y + 11}, {x - 3, y + 2}, {x - 16, y + 5}, {x - 16, y + 2}, {x - 3, y - 6}}, white)
	m.TextOn(mb.Max.X-8-gfx.TextW(orient, body), mb.Min.Y+8, orient, white, mapBg, body)
	m.TextOn(mb.Min.X+8, mb.Min.Y+8, strconv.FormatFloat(mapRangeNM, 'f', -1, 64)+"NM", white, mapBg, body)
}

// drawPlanOnMap draws the flight plan legs and waypoints.
func drawPlanOnMap(c *gfx.Canvas, st state, toXY func(geo.LatLon) (float64, float64)) {
	if !st.hasPlan {
		return
	}
	sp := st.plan
	pts := make([][2]float64, len(sp.Waypoints))
	for i, w := range sp.Waypoints {
		x, y := toXY(geo.LatLon{Lat: w.Lat, Lon: w.Lon})
		pts[i] = [2]float64{x, y}
	}
	active := -1
	if sp.Direct == nil {
		for i, w := range sp.Waypoints {
			if w.Ident == sp.Active {
				active = i
			}
		}
	}
	for i := 1; i < len(pts); i++ {
		col, w := color.Color(white), 2
		if i == active {
			col, w = magenta, 4
		}
		c.ThickLine(int(pts[i-1][0]), int(pts[i-1][1]), int(pts[i][0]), int(pts[i][1]), w, col)
	}
	if d := sp.Direct; d != nil {
		x, y := toXY(geo.LatLon{Lat: d.Lat, Lon: d.Lon})
		fx, fy := toXY(geo.LatLon{Lat: st.gps.Lat, Lon: st.gps.Lon})
		if sp.DirectFrom != nil {
			fx, fy = toXY(geo.LatLon{Lat: sp.DirectFrom.Lat, Lon: sp.DirectFrom.Lon})
		}
		c.ThickLine(int(fx), int(fy), int(x), int(y), 4, magenta)
		wpt(c, x, y, d.Ident, magenta)
	}
	for i, w := range sp.Waypoints {
		col := color.Color(white)
		if i == active {
			col = magenta
		}
		wpt(c, pts[i][0], pts[i][1], w.Ident, col)
	}
}

func wpt(c *gfx.Canvas, x, y float64, ident string, col color.Color) {
	c.FillPoly([][2]float64{{x, y - 6}, {x + 6, y}, {x, y + 6}, {x - 6, y}}, col)
	c.Text(int(x)+9, int(y)-gfx.LineH(body)/2, ident, col, body)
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

// drawBar draws the knob function bar along the bottom (PG section 1):
// the PFD knob's functions on the left with the selected one in cyan, and
// the MFD pages on the right.
func drawBar(c *gfx.Canvas, st state) {
	b := c.Bounds()
	c.Fill(b, black)
	x := b.Min.X + 6
	c.Text(x, b.Min.Y+1, "Push Sync", white, small)
	x += gfx.TextW("Push Sync", small) + 12
	for _, f := range []string{"HDG", "ALT", "VS", "IAS", "CRS", "BARO"} {
		col := color.Color(grey)
		if f == st.knob {
			col = cyan
		}
		c.Text(x, b.Min.Y+1, f, col, small)
		x += gfx.TextW(f, small) + 8
		c.VLine(x-5, b.Min.Y+3, b.Max.Y-3, grey)
	}
	x = mfdRect.Max.X - 4
	pages := []string{"ENG", "SXM", "CHRT", "TERR", "TRFC", "MAP"}
	for _, f := range pages {
		col := color.Color(grey)
		if f == "MAP" {
			col = cyan
		}
		c.TextR(x, b.Min.Y+1, f, col, small)
		x -= gfx.TextW(f, small) + 8
		c.VLine(x+4, b.Min.Y+3, b.Max.Y-3, grey)
	}
}
