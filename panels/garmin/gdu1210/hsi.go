package gdu1210

import (
	"image"
	"image/color"
	"math"
	"strconv"

	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/garmin/efis"
)

// turnBand is the turn rate band's colour: 60% black over the attitude
// display (trainer).
var turnBand = tapeBg

// drawHSI draws the 360° HSI (PG 3-50 to 3-57): the heading-up compass
// card, the current heading box, the heading bug, the ground track
// diamond, the turn rate indicator, and the course pointer with its
// deviation bar and TO/FROM arrow for the selected CDI source. The HDG,
// CRS and VS controls sit above it. The drawing is the shared one
// (efis.HSI).
func drawHSI(c *gfx.Canvas, st state) {
	drawHSIControls(c, st)
	if !st.attOK {
		failX(c, image.Rect(hsiCX-120, hsiCY-120, hsiCX+120, hsiCY+120), "HDG")
		return
	}
	h := efis.HSI{C: c, CX: hsiCX, CY: hsiCY, R: hsiR}
	hdg := float64(st.att.HeadingMag)
	h.Disc()
	if st.hsiMap {
		drawHSIMap(c, st)
	}
	h.Card(hdg)
	// turn rate indicator above the card (PG 3-51, trainer)
	h.TurnBand(st.hdgTrend, st.turnRate, turnBand)
	// heading bug: cyan notch on the rim (PG 3-51)
	if st.apOK {
		h.HeadingBug(hdg, float64(st.ap.HeadingLock))
	}
	// ground track: magenta diamond on the card (PG 3-51)
	if st.gpsOK && st.gps.GSKt >= 5 {
		trk := float64(st.gps.TrackTrue)
		if st.simOK {
			trk -= float64(st.sim.MagVar)
		}
		h.Track(hdg, trk)
	}
	if st.hsiMap {
		h.CoursePointer(st.nav.shared(), hdg)
		ownship(c, float64(hsiCX), float64(hsiCY))
	} else {
		drawBearingPointers(c, st, hdg)
		h.Course(st.nav.shared(), hdg) // GPS magenta, VLOC green (PG 3-51, 3-56)
		h.Aircraft()
	}
	h.Lubber()
}

// shared is the view as the shared drawing takes it.
func (n navView) shared() efis.Nav {
	return efis.Nav{
		OK: n.ok, VLOC: n.vloc, Name: n.name, Valid: n.valid, Crs: n.crs, Dev: n.dev,
		ToFrom: n.toFrom, Ident: n.ident, DisNM: n.disNM, DisOK: n.disOK, Phase: n.phase,
		OBS: n.obs, GSOK: n.gsOK, GSDev: n.gsDev, Src: n.srcAddr, Brg: n.brg, BrgOK: n.brgOK,
		Preset: n.preset, PresetOK: n.presetOK, VNAVOK: n.vnavOK, VSRFPM: n.vsrFPM,
		VNAVTargetFt: n.vnavTargetFt,
	}
}

// drawHSIMap draws the map inside the HSI card (PG 4-2): heading up, the
// aircraft in the centre, the flight plan and traffic, and its range.
func drawHSIMap(c *gfx.Canvas, st state) {
	if !st.gpsOK {
		return
	}
	in := float64(hsiR - 22) // inside the tick marks
	v := mapView{efis.MapView{C: c, Here: geo.LatLon{Lat: st.gps.Lat, Lon: st.gps.Lon}, AC: image.Pt(hsiCX, hsiCY),
		Up: float64(st.att.HeadingTrue), PxPerNM: in / st.hsiRangeNM, ClipR: in, ClipC: image.Pt(hsiCX, hsiCY)}}
	// overlays (HSI Setup > Overlays): TOPO, or terrain relative to the
	// aircraft
	if st.terrain != nil && (st.hsiTopo || st.hsiTerrain) {
		v.terrain(st, st.terrain, st.hsiTerrain)
	}
	v.plan(st)
	alt := 0.0
	if st.airOK {
		alt = float64(st.air.AltIndFt)
	}
	if st.hsiTraffic {
		v.traffic(st, alt)
	}
	// range at the card's lower left, as on the trainer
	s := rangeText(st.hsiRangeNM)
	x, y := hsiCX-hsiR-2, hsiCY-gfx.LineH(body)
	c.Fill(image.Rect(x-2, y-1, x+gfx.TextW(s, body)+4, y+gfx.LineH(body)+1), black)
	c.Rect(image.Rect(x-2, y-1, x+gfx.TextW(s, body)+4, y+gfx.LineH(body)+1), white)
	c.Text(x+1, y, s, white, body)
}

// ldiRect is the lateral deviation strip under the attitude display, used
// with the HSI map.
var ldiRect = image.Rect(104, 356, 392, 386)

// drawLDI draws the lateral deviation indicator (PG 3-50, 3-56): the CDI
// source on the left, a two-dot scale either side of the centre, the
// deviation bar and the GPS phase on the right.
func drawLDI(c *gfx.Canvas, st state) {
	r := ldiRect
	c.ShadeRound(r, fieldRad, color.RGBA{0, 0, 0, 0xa0})
	n := st.nav
	if !n.ok {
		c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+6, "NO CDI SOURCE", grey, body)
		return
	}
	col := color.Color(magenta)
	if n.vloc {
		col = green
	}
	cy := r.Min.Y + r.Dy()/2
	c.Text(r.Min.X+4, cy-gfx.LineH(mid)/2, n.name, col, mid)
	const dot = 34
	for _, d := range []int{-2, -1, 1, 2} {
		c.Circle(attCX+d*dot, cy, 4, white)
	}
	c.ThickLine(attCX, r.Min.Y+2, attCX, r.Max.Y-2, 2, white)
	if !n.vloc && n.phase != "" {
		c.TextR(r.Max.X-4, cy-gfx.LineH(body)/2, n.phase, col, body)
	}
	if !n.valid {
		failX(c, image.Rect(attCX-60, r.Min.Y+2, attCX+60, r.Max.Y-2), "")
		return
	}
	x := float64(attCX) + math.Max(-1, math.Min(1, n.dev))*2*dot
	c.FillPoly([][2]float64{{x - 5, float64(r.Min.Y + 4)}, {x + 5, float64(r.Min.Y + 4)}, {x + 5, float64(r.Max.Y - 4)}, {x - 5, float64(r.Max.Y - 4)}}, col)
	switch n.toFrom {
	case labels.ToFromTo:
		tri(c, x, float64(r.Min.Y+1), x-5, float64(r.Min.Y+7), x+5, float64(r.Min.Y+7), col)
	case labels.ToFromFrom:
		tri(c, x, float64(r.Max.Y-1), x-5, float64(r.Max.Y-7), x+5, float64(r.Max.Y-7), col)
	}
}

// drawHSIControls draws the HDG and CRS controls and the current heading
// box above the card, and the VS control (PG 3-50).
func drawHSIControls(c *gfx.Canvas, st state) {
	hdgV := "---°"
	if st.apOK {
		hdgV = deg3(float64(st.ap.HeadingLock))
	}
	labelValue(c, hdgCtl, "HDG", hdgV, cyan, st.knob == "HDG")
	crsV, crsCol := "---°", color.Color(magenta)
	if st.nav.ok {
		crsV = deg3(st.nav.crs)
		if st.nav.vloc {
			crsCol = green
		}
	}
	labelValue(c, crsCtl, "CRS", crsV, crsCol, st.knob == "CRS")
	vsV := "- - -"
	if st.apOK && st.ap.VsHold {
		vsV = strconv.Itoa(int(st.ap.VerticalHoldLock))
	} else if st.apOK {
		vsV = "0"
	}
	labelValue(c, vsCtl, "VS", vsV, cyan, st.knob == "VS")
	// current heading
	c.FillRound(hdgBox, 4, black)
	c.RoundRect(hdgBox, 4, 2, white)
	h := "---°"
	if st.attOK {
		h = deg3(float64(st.att.HeadingMag))
	}
	c.TextC(hdgBox.Min.X+hdgBox.Dx()/2, hdgBox.Min.Y+(hdgBox.Dy()-gfx.LineH(big))/2, h, white, big)
}
