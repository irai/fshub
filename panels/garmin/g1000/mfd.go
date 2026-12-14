package g1000

import (
	"image"
	"math"
	"strconv"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/garmin/efis"
)

// render draws the display. Called with the lock held.
func (u *Unit) render(c *gfx.Canvas, st *state) {
	if u.role == PFD {
		u.drawPFD(c, st)
	} else {
		u.drawMFD(c, st)
	}
	drawSoftkeys(c, u.softkeys())
}

// drawMFD draws the multi-function display (PG 1.7): the engine strip on
// the left, the page, the page group indicator, and Direct-To or the
// procedures over the page.
func (u *Unit) drawMFD(c *gfx.Canvas, st *state) {
	c.Fill(c.Bounds(), mapBg)
	u.drawEIS(c.Sub(eisArea), st)
	pc := c.Sub(mfdArea)
	p := u.page()
	w := u.pageWindow()
	r := mfdArea
	switch {
	case p == pgNavMap:
		u.drawMap(pc, r, st, mapOpts{rangeNM: u.set.mapNM, dcltr: u.set.mapDcltr, topo: u.set.mapTopo,
			terr: u.set.mapTerr, trfc: u.set.mapTrfc, hdgUp: u.set.hdgUp, profile: u.set.mapProf, legend: u.set.legend})
	case p == pgTrafficMap:
		u.drawTrafficMap(pc, r, st)
	case p == pgTerrain:
		u.drawMap(pc, r, st, mapOpts{rangeNM: u.set.mapNM, dcltr: 3, terr: true, hdgUp: true, rings: true})
	case p == pgActiveFPL:
		mr := image.Rect(r.Min.X+430, r.Min.Y, r.Max.X, r.Max.Y)
		u.drawMap(c.Sub(mr), mr, st, mapOpts{rangeNM: u.set.mapNM, dcltr: 1})
		u.drawFPL(pc, w, image.Rect(r.Min.X+6, r.Min.Y+30, r.Min.X+424, r.Max.Y-50), true)
	case p == pgCatalog:
		mr := image.Rect(r.Min.X+430, r.Min.Y, r.Max.X, r.Max.Y)
		u.drawMap(c.Sub(mr), mr, st, mapOpts{rangeNM: u.set.mapNM, dcltr: 1})
		u.drawCatalog(pc, w, r)
	case isWpt(p):
		mr := image.Rect(r.Min.X+386, r.Min.Y, r.Max.X, r.Max.Y)
		o := mapOpts{rangeNM: 5, dcltr: 0}
		if wp := u.wptShown(w, p); wp != nil {
			o.centre, o.hasCentre = wp.Pos, true
			if wp.Kind != navdb.Airport {
				o.rangeNM = 10
			}
		}
		u.drawMap(c.Sub(mr), mr, st, o)
		u.drawWptInfo(pc, w, r, p)
	case isNrst(p):
		mr := image.Rect(r.Min.X+386, r.Min.Y, r.Max.X, r.Max.Y)
		o := mapOpts{rangeNM: u.set.mapNM, dcltr: 0}
		if wp := u.pageWpt(); wp != nil && w.cursor {
			o.centre, o.hasCentre = wp.Pos, true
		}
		u.drawMap(c.Sub(mr), mr, st, o)
		u.drawNearList(pc, w, r, p)
	case p == pgSetup:
		u.drawSetup(pc, w, r)
	case p == pgStatus:
		u.drawStatus(pc, r)
	}
	u.drawPageGroup(c)
	if win := u.win; win != nil {
		wr := u.winRect(win.kind)
		switch win.kind {
		case winDirect:
			u.drawDirect(c, win, wr)
		case winProc:
			u.drawProc(c, win, wr)
		case winProcLoad:
			u.drawProcLoad(c, win, wr)
		}
	}
	u.drawTopBar(c, st)
	if u.menu != nil {
		drawMenu(c, u.menu, image.Rect(mfdArea.Min.X, mfdArea.Min.Y, mfdArea.Max.X, mfdArea.Max.Y-30))
	}
}

// mapOpts are what a map shows.
type mapOpts struct {
	rangeNM   float64
	dcltr     int // 0 all; 1 no land data; 2 no airspace; 3 the flight plan only (PG 1.6)
	topo      bool
	terr      bool // terrain relative to the aircraft (PG 6.5)
	trfc      bool
	hdgUp     bool
	profile   bool
	legend    bool
	rings     bool
	centre    geo.LatLon // the map's centre when not the aircraft
	hasCentre bool
}

// drawMap draws a navigation map in r (PG 5.2): topography or relative
// terrain, airspace, airports and navaids, the flight plan, traffic and
// the aircraft, with the orientation and the range. The range is the
// map's top to bottom distance (PG 5.1).
func (u *Unit) drawMap(c *gfx.Canvas, r image.Rectangle, st *state, o mapOpts) {
	c.Fill(r, mapBg)
	here, ok := st.here()
	centre := here
	if o.hasCentre {
		centre = o.centre
	} else if !ok {
		c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2, "NO GPS POSITION", efis.White, fBody)
		return
	}
	foot := r.Max.Y
	if o.profile {
		foot = r.Max.Y - 130
	}
	mr := image.Rect(r.Min.X, r.Min.Y, r.Max.X, foot)
	up := 0.0
	ac := image.Pt(mr.Min.X+mr.Dx()/2, mr.Min.Y+mr.Dy()/2)
	if o.hdgUp && st.attOK && !o.hasCentre {
		up = float64(st.att.HeadingTrue)
		ac.Y = mr.Min.Y + mr.Dy()*2/3
	}
	v := efis.MapView{C: c.Sub(mr), Here: centre, AC: ac, Up: up, PxPerNM: float64(mr.Dy()) / o.rangeNM, Cache: &u.terrC}
	alt := float64(st.air.AltIndFt)
	if st.terrain != nil && (o.topo || o.terr) {
		v.Terrain(st.terrain, alt, o.terr && st.airOK)
	}
	if o.dcltr < 2 && u.air != nil {
		v.Airspace(u.air, o.rangeNM)
	}
	if o.dcltr < 3 && u.DB != nil {
		v.Runways(u.DB, o.rangeNM)
		f := efis.NavFilter{Airports: true, VORs: true, NDBs: o.dcltr == 0, Ints: o.dcltr == 0, NDBNM: 30, IntNM: 15}
		v.Navaids(u.DB, o.rangeNM, f)
	}
	v.Plan(st.plan)
	if o.trfc && st.trafficOK {
		own, ok := efis.OwnFrom(st.gps, st.gpsOK, st.air, st.airOK)
		v.Traffic(st.traffic, own, ok, alt)
	}
	if o.rings {
		efis.RangeRing(c, ac, float64(mr.Dy())/4, o.rangeNM/4, mapBg)
	}
	if ok {
		x, y := v.XY(here)
		if st.attOK {
			efis.OwnshipTurned(c, x, y, float64(st.att.HeadingTrue), up)
		} else {
			efis.Ownship(c, x, y)
		}
		if st.gpsOK {
			v.TrackVector(float64(st.gps.GSKt), float64(st.gps.TrackTrue), 60)
		}
	}
	orient := "NORTH UP"
	if up != 0 {
		orient = "HDG UP"
	}
	c.TextR(mr.Max.X-8, mr.Min.Y+30, orient, efis.White, fSmall)
	rs := efis.RangeText(o.rangeNM)
	if o.rangeNM < 1 {
		rs = strconv.Itoa(int(math.Round(o.rangeNM*6076/100))*100) + "FT"
	}
	rb := image.Rect(mr.Max.X-gfx.TextW(rs, fBody)-14, mr.Max.Y-58, mr.Max.X-6, mr.Max.Y-36)
	c.Fill(rb, efis.Black)
	c.Rect(rb, winRim)
	c.Text(rb.Min.X+4, rb.Min.Y+3, rs, efis.White, fBody)
	if o.legend && st.terrain != nil {
		efis.TerrainLegend(c, image.Rect(mr.Max.X-150, mr.Min.Y+50, mr.Max.X-8, mr.Min.Y+150), winRim)
	}
	if o.profile {
		u.drawProfile(c, image.Rect(r.Min.X, foot, r.Max.X, r.Max.Y), st, o.rangeNM)
	}
}

// drawProfile draws the vertical profile below the map (PROFILE, PG
// 6.6): the terrain along the track ahead, the aircraft and the selected
// altitude.
func (u *Unit) drawProfile(c *gfx.Canvas, r image.Rectangle, st *state, rangeNM float64) {
	c.Fill(r, efis.Black)
	c.HLine(r.Min.X, r.Max.X, r.Min.Y, winRim)
	here, ok := st.here()
	if !ok || !st.airOK {
		c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+50, "PROFILE NOT AVAILABLE", efis.White, fBody)
		return
	}
	alt := float64(st.air.AltIndFt)
	top := math.Ceil((alt+2000)/1000) * 1000
	bot := math.Max(0, top-6000)
	y := func(ft float64) int {
		return r.Max.Y - 4 - int((ft-bot)/(top-bot)*float64(r.Dy()-10))
	}
	x0 := r.Min.X + 40
	if st.terrain != nil {
		trk := float64(st.gps.TrackTrue)
		for x := x0; x < r.Max.X; x += 3 {
			d := float64(x-x0) / float64(r.Max.X-x0) * rangeNM
			if h, ok := st.terrain(geo.Destination(here, trk, d)); ok {
				col := efis.TopoColour(h)
				if h > alt-100 {
					col = efis.Red
				} else if h > alt-1000 {
					col = efis.Yellow
				}
				c.Fill(image.Rect(x, y(h), x+3, r.Max.Y), col)
			}
		}
	}
	for ft := bot; ft <= top; ft += 2000 {
		c.Text(r.Min.X+2, y(ft)-6, strconv.Itoa(int(ft)), efis.White, fSmall)
	}
	if st.apOK {
		sy := y(float64(st.ap.AltitudeTarget))
		if sy > r.Min.Y && sy < r.Max.Y {
			for x := x0; x < r.Max.X; x += 12 {
				c.HLine(x, x+6, sy, efis.Cyan)
			}
		}
	}
	ay := y(alt)
	efis.Tri(c, float64(x0), float64(ay), float64(x0-14), float64(ay-6), float64(x0-14), float64(ay+6), efis.White)
}

// drawTrafficMap draws the traffic map page (PG 6.9): heading up, the
// aircraft in the middle, range rings, and the targets in the altitude
// range the softkeys select.
func (u *Unit) drawTrafficMap(c *gfx.Canvas, r image.Rectangle, st *state) {
	c.Fill(r, efis.Black)
	ac := image.Pt(r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2+10)
	here, ok := st.here()
	if !ok {
		c.TextC(ac.X, ac.Y, "NO GPS POSITION", efis.White, fBody)
		return
	}
	rad := float64(r.Dy()/2 - 40)
	up := 0.0
	if st.attOK {
		up = float64(st.att.HeadingTrue)
	}
	efis.RangeRing(c, ac, rad, u.set.trfcNM, efis.Black)
	efis.RangeRing(c, ac, rad/2, u.set.trfcNM/2, efis.Black)
	v := efis.MapView{C: c.Sub(r), Here: here, AC: ac, Up: up, PxPerNM: rad / u.set.trfcNM, ClipR: rad + 20, ClipC: ac}
	if st.trafficOK {
		own, ok := efis.OwnFrom(st.gps, st.gpsOK, st.air, st.airOK)
		var ts = st.traffic[:0:0]
		lo, hi := -2700.0, 2700.0
		switch u.set.trfcMode {
		case 1:
			lo, hi = -2700, 9000
		case 2:
			lo, hi = -9000, 2700
		case 3:
			lo, hi = -1e9, 1e9
		}
		alt := float64(st.air.AltIndFt)
		for _, t := range st.traffic {
			if d := float64(t.AltFt) - alt; d >= lo && d <= hi {
				ts = append(ts, t)
			}
		}
		v.Traffic(ts, own, ok, alt)
	} else {
		c.TextC(ac.X, r.Min.Y+60, "NO DATA", efis.Yellow, fMid)
	}
	efis.OwnshipTurned(c, float64(ac.X), float64(ac.Y), up, up)
	mode := []string{"NORMAL", "ABOVE", "BELOW", "UNRESTRICTED"}[u.set.trfcMode]
	c.Text(r.Min.X+10, r.Min.Y+30, "ALT RANGE: "+mode, efis.White, fBody)
}

// drawInset draws the PFD inset map (PG 5.1): a small navigation map in
// the lower left corner, with the INSET softkeys' layers.
func (u *Unit) drawInset(c *gfx.Canvas, st *state) {
	r := insetRect
	u.drawMap(c.Sub(r), r, st, mapOpts{rangeNM: u.set.insetNM, dcltr: u.set.insetDcltr, topo: u.set.insetTopo,
		terr: u.set.insetTerr, trfc: u.set.insetTrfc, hdgUp: true})
	c.Rect(r, winRim)
}

// drawEIS draws the engine indication system strip (PG 3.1 to 3.3): the
// ENGINE display with the tachometer, fuel flow, oil, EGT, fuel quantity
// and electrical readouts; LEAN with EGT and CHT; SYSTEM with the
// electrical system and the fuel totalizer.
func (u *Unit) drawEIS(c *gfx.Canvas, st *state) {
	b := c.Bounds()
	c.Fill(b, eisBg)
	c.VLine(b.Max.X-1, b.Min.Y, b.Max.Y, barLine)
	pr := st.engPr
	e := efis.NoEngine()
	if st.engOK {
		e = st.eng[0]
	}
	fl := efis.FlashOn(st.now)
	x0, x1 := b.Min.X+6, b.Max.X-8
	y := b.Min.Y + 4
	c.TextC(b.Min.X+b.Dx()/2, y, []string{"ENGINE", "LEAN", "SYSTEM"}[u.set.engPage], efis.White, fSmall)
	y += 18
	bar := func(name string, g efis.Gauge, v float64, dp int) {
		efis.HBar(c, image.Rect(x0, y, x1, y+52), name, g, v, dp, fl)
		y += 56
	}
	switch u.set.engPage {
	case 0:
		if pr.HasMAP {
			efis.Dial(c, float64(b.Min.X+b.Dx()/2), float64(y+60), 62, pr.MAPRange, e.MAPInHg, "MAN", "IN", 1, efis.White, fl)
			y += 132
		}
		efis.Dial(c, float64(b.Min.X+b.Dx()/2), float64(y+62), 62, pr.RPMRange, e.RPM, "RPM", "", 0, efis.Green, fl)
		y += 134
		bar("FFLOW GPH", pr.FFRange, e.FFGPH, 1)
		bar("OIL PRES", pr.OilPSI, e.OilPSI, 0)
		bar("OIL TEMP", pr.OilF, e.OilF, 0)
		bar("EGT", pr.EGT, e.EGTF, 0)
		fuelBars(c, image.Rect(x0, y, x1, y+70), pr, st)
		y += 74
	case 1:
		bar("EGT °F", pr.EGT, e.EGTF, 0)
		bar("CHT °F", pr.CHT, e.CHTF, 0)
		bar("FFLOW GPH", pr.FFRange, e.FFGPH, 1)
	case 2:
		bar("FUEL PRES", pr.FuelPSI, e.FuelPSI, 1)
		y += 6
		row := func(l, v string) {
			c.Text(x0, y, l, efis.White, fSmall)
			c.TextR(x1, y, v, efis.White, fBody)
			y += 22
		}
		volts, amps := "--.-", "--"
		if st.afrOK {
			volts = strconv.FormatFloat(float64(st.afr.BusVolts), 'f', 1, 64)
			amps = strconv.Itoa(int(math.Round(float64(st.afr.AltAmps))))
		}
		row("BUS VOLTS", volts)
		row("ALT AMPS", amps)
		y += 10
		c.Text(x0, y, "FUEL CALC", titleCol, fSmall)
		y += 18
		row("GAL USED", efis.Itoa(u.set.fuelUsed, 1))
		rem := "--"
		if u.set.fuelSet {
			rem = efis.Itoa(u.set.fuelRem, 1)
		}
		row("GAL REM", rem)
	}
	if !st.engOK {
		efis.FailX(c, image.Rect(x0, b.Min.Y+24, x1, b.Min.Y+300), "")
	}
}

// fuelBars draws the fuel quantity as the G1000's EIS strip does (PG
// 3.1): one bar for the left tanks and one for the right, in gallons.
func fuelBars(c *gfx.Canvas, r image.Rectangle, pr efis.EngineProfile, st *state) {
	c.Text(r.Min.X, r.Min.Y, "FUEL QTY GAL", efis.White, fSmall)
	full := pr.TankGal
	if full <= 0 {
		full = 30
	}
	var gal [2]float64
	for _, t := range pr.Tanks {
		side := 0
		if t.Which == efis.TankRightMain || t.Which == efis.TankRightAux {
			side = 1
		}
		gal[side] += efis.TankGal(st.afr, t.Which)
	}
	for i, l := range []string{"L", "R"} {
		y := r.Min.Y + 20 + i*24
		c.Text(r.Min.X, y, l, efis.White, fBody)
		bar := image.Rect(r.Min.X+16, y+4, r.Max.X-40, y+14)
		c.Rect(bar, efis.White)
		if st.afrOK {
			f := math.Max(0, math.Min(1, gal[i]/full))
			col := efis.Cyan
			if gal[i] < 5 { // low fuel
				col = efis.Yellow
			}
			c.Fill(image.Rect(bar.Min.X+1, bar.Min.Y+1, bar.Min.X+1+int(f*float64(bar.Dx()-2)), bar.Max.Y-1), col)
			c.TextR(r.Max.X, y, efis.Itoa(gal[i], 1), efis.White, fBody)
		} else {
			c.TextR(r.Max.X, y, "--", efis.White, fBody)
		}
	}
}
