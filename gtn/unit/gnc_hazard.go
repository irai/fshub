package unit

import (
	"fmt"
	"image"
	"math"
	"strings"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
)

// ---- Traffic (PG 5-23 to 5-34) ----
//
// The GNC shows ADS-B In traffic from an external receiver (GDL 88, GTX
// 345). fshub has no traffic source on the bus yet, so the page shows "No
// Data" until SetTraffic is called; the settings and the self-test pattern
// work regardless.

// Traffic is one ADS-B target.
type Traffic struct {
	ID        string // registration or call sign
	Category  string // vehicle type ("Light", "Large" ...)
	Pos       geo.LatLon
	AltFt     float64 // pressure altitude
	TrackTrue float64
	GSKt      float64
	VSFpm     float64
	OnGround  bool
}

// SetTraffic gives the unit the traffic in range (from an ADS-B In source).
func (u *Unit) SetTraffic(t []Traffic) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.trfc.targets, u.trfc.at = append([]Traffic(nil), t...), u.now()
}

// Traffic returns the targets last given by SetTraffic.
func (u *Unit) Traffic() []Traffic {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]Traffic(nil), u.trfc.targets...)
}

// traffic settings (PG 5-29)
type trafficState struct {
	targets []Traffic
	at      time.Time // last SetTraffic

	off      bool // ADS-B Display off
	grouping bool
	vector   int // vecAbsolute, vecRelative, vecOff
	vecDur   int // index into vecDurations
	filter   int // altitude filter, altFilters
	rng      int // index into trfRanges()
	testEnd  time.Time
	overlay  bool // traffic on the Map page (Map Menu > Traffic)
}

const (
	vecAbsolute = iota
	vecRelative
	vecOff
)

var vecNames = []string{"Absolute", "Relative", "Off"}

var vecDurations = []time.Duration{30 * time.Second, time.Minute, 2 * time.Minute, 5 * time.Minute}

// altFilters: label, name and the altitude band relative to ownship (PG 5-30).
var altFilters = []struct {
	label, name string
	below, abv  float64
}{
	{"NORM", "Normal", -2700, 2700}, {"ABV", "Above", -2700, 9900},
	{"BLW", "Below", -9900, 2700}, {"UNR", "Unrestricted", -9900, 9900},
}

// trafficRanges are the outer ring ranges in NM; the inner ring is half.
var trafficRanges = []float64{1, 2, 4, 6, 10, 20, 40}

// gtnTrafficRanges are the GTN's (PG table 9-7, the larger set); the trainer
// starts at 24 NM.
var gtnTrafficRanges = []float64{2, 6, 12, 24, 40}

// trfRanges are the traffic ranges of the unit's model.
func (u *Unit) trfRanges() []float64 {
	if u.model == GNC355 {
		return trafficRanges
	}
	return gtnTrafficRanges
}

// traffic data is stale after this long
const trafficStale = 10 * time.Second

type trafficPage struct {
	menu bool
	sel  int // selected target index, -1 none
}

func (p *trafficPage) title() string { return "Traffic" }

func (p *trafficPage) keys(u *Unit) frameKeys {
	if u.model == GNC355 {
		return frameKeys{menu: &softKey{label: "Menu", icon: iconMenu, fn: func() { p.menu = !p.menu }}}
	}
	// GTN (trainer): In / Out set the range; the menu covers the page and
	// takes the Menu and range keys away, and Back closes it
	if p.menu {
		return frameKeys{back: &softKey{label: "Back", icon: iconBack, fn: func() { p.menu = false }}}
	}
	t := &u.trfc
	return frameKeys{
		menu: &softKey{label: "Menu", icon: iconMenu, fn: func() { p.menu = true }},
		right: []*softKey{
			{label: "In", icon: iconZoomIn, disabled: t.rng == 0, fn: func() { t.rng-- }},
			{label: "Out", icon: iconZoomOut, disabled: t.rng == len(u.trfRanges())-1, fn: func() { t.rng++ }},
		},
	}
}

func (p *trafficPage) knob(u *Unit, k Knob, n int) {
	if k == Small {
		u.trfc.rng = clamp(u.trfc.rng-n, 0, len(u.trfRanges())-1)
	}
}

// trafficTargets are the targets shown: the test pattern during a test,
// else fresh data inside the altitude filter.
func (u *Unit) trafficTargets() ([]Traffic, string) {
	now := u.now()
	if now.Before(u.trfc.testEnd) {
		return trafficTest(u.state.Pos, u.state.AltFt), "Test"
	}
	if u.trfc.off {
		return nil, "Off"
	}
	if u.trfc.at.IsZero() || now.Sub(u.trfc.at) > trafficStale {
		return nil, "No Data"
	}
	f := altFilters[u.trfc.filter]
	var out []Traffic
	for _, t := range u.trfc.targets {
		if d := t.AltFt - u.state.AltFt; d >= f.below && d <= f.abv {
			out = append(out, t)
		}
	}
	return out, "On"
}

// drawTrafficOverlay draws the traffic on a map (PG 5-28): the Traffic
// page's symbols and altitude separation, inside the altitude filter, and
// the overlay status icon at the lower left, crossed out while traffic is
// unavailable. Motion vectors are on the Traffic page only (PG 5-30).
func (u *Unit) drawTrafficOverlay(c *gfx.Canvas, v mapView, r image.Rectangle) {
	targets, status := u.trafficTargets()
	for _, t := range targets {
		pt := v.project(t.Pos)
		if !pt.In(r) {
			continue
		}
		dAlt := t.AltFt - u.state.AltFt
		d := geo.Distance(u.state.Pos, t.Pos)
		col := colorT(white)
		proximate := d <= 6 && math.Abs(dAlt) <= 1200
		if proximate {
			col = cyan
		}
		drawTarget(c, pt, t.TrackTrue-v.rotation, col, proximate)
		sep := fmt.Sprintf("%+03.0f", dAlt/100)
		if dAlt >= 0 {
			c.TextC(pt.X, pt.Y-22, sep, col, gfx.Label)
		} else {
			c.TextC(pt.X, pt.Y+9, sep, col, gfx.Label)
		}
	}
	// status icon: a small traffic symbol
	ir := image.Rect(r.Min.X+6, r.Max.Y-24, r.Min.X+28, r.Max.Y-4)
	c.FillRound(ir, 3, black)
	c.RoundRect(ir, 3, 1, keyRim)
	drawTarget(c, image.Pt(ir.Min.X+11, ir.Min.Y+10), 0, white, true)
	if status != "On" && status != "Test" {
		c.ThickLine(ir.Min.X+3, ir.Min.Y+3, ir.Max.X-4, ir.Max.Y-4, 2, yellow)
		c.ThickLine(ir.Max.X-4, ir.Min.Y+3, ir.Min.X+3, ir.Max.Y-4, 2, yellow)
	}
}

// trafficTest is the self-test pattern: four targets around the ownship.
func trafficTest(pos geo.LatLon, alt float64) []Traffic {
	tgt := func(id string, brg, dis, dAlt, vs float64) Traffic {
		return Traffic{ID: id, Category: "Test", Pos: geo.Destination(pos, brg, dis), AltFt: alt + dAlt, TrackTrue: brg + 180, GSKt: 120, VSFpm: vs}
	}
	return []Traffic{tgt("TEST1", 45, 2, 1000, 0), tgt("TEST2", 135, 1.5, -500, -800), tgt("TEST3", 225, 3, 200, 700), tgt("TEST4", 315, 0.8, -100, 0)}
}

// traffic geometry: the GNC's, and the GTN's (trainer)
type trfGeom struct {
	centre     image.Point
	outer      int
	info, next image.Rectangle
}

var (
	gncTrf = trfGeom{image.Pt(272, 92), 84, image.Rect(392, 6, 476, 112), image.Rect(400, 118, 476, 170)}
	gtnTrf = trfGeom{image.Pt(272, 128), 98, image.Rect(388, 32, 478, 176), image.Rect(388, 182, 478, 244)}
)

func (u *Unit) trfGeom() trfGeom {
	if u.model == GNC355 {
		return gncTrf
	}
	return gtnTrf
}

// trafficHeader is the GTN's title tag, status box, orientation box and
// motion vector line (trainer).
func (u *Unit) trafficHeader(c *gfx.Canvas, r image.Rectangle, status, orient string) {
	tag := image.Rect(r.Min.X, r.Min.Y, r.Min.X+104, r.Min.Y+26)
	c.FillRound(tag, 4, black)
	drawIcon(c, iconTraffic, image.Rect(tag.Min.X+4, tag.Min.Y+3, tag.Min.X+24, tag.Min.Y+23), false)
	c.Text(tag.Min.X+28, tag.Min.Y+4, "Traffic", white, gfx.Body)
	sb := image.Rect(r.Min.X, r.Min.Y+28, r.Min.X+104, r.Min.Y+70)
	c.FillRound(sb, 4, black)
	c.Text(sb.Min.X+4, sb.Min.Y+3, "ADS:", white, gfx.Label)
	c.Text(sb.Min.X+46, sb.Min.Y+3, strings.ToUpper(status), white, gfx.Label)
	c.Text(sb.Min.X+4, sb.Min.Y+21, "ALT:", white, gfx.Label)
	c.Text(sb.Min.X+46, sb.Min.Y+21, altFilters[u.trfc.filter].label, white, gfx.Label)
	ob := image.Rect(r.Max.X-92, r.Min.Y, r.Max.X-2, r.Min.Y+26)
	c.FillRound(ob, 4, black)
	c.TextC(ob.Min.X+ob.Dx()/2, ob.Min.Y+4, orient, white, gfx.Body)
	if u.trfc.vector != vecOff {
		mode := map[int]string{vecAbsolute: "ABSOLUTE MOTION", vecRelative: "RELATIVE MOTION"}[u.trfc.vector]
		c.TextC(r.Min.X+200, r.Max.Y-15, mode+" - "+fmtVecDur(vecDurations[u.trfc.vecDur]), white, gfx.Label)
	}
}

func (p *trafficPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, colorRGBA(20, 22, 26))
	targets, status := u.trafficTargets()
	g := u.trfGeom()
	rot, orient := u.mapRotation()
	if u.model == GNC355 {
		// title tab and status (PG 5-25)
		c.Text(r.Min.X+8, r.Min.Y+3, "Traffic", white, gfx.Body)
		c.Text(r.Min.X+8, r.Min.Y+26, "ADS: "+status, white, gfx.Label)
		c.Text(r.Min.X+8, r.Min.Y+42, "ALT: "+altFilters[u.trfc.filter].label, white, gfx.Label)
		c.Text(r.Min.X+8, r.Min.Y+62, orient, white, gfx.Label)
		if u.trfc.vector != vecOff {
			d := vecDurations[u.trfc.vecDur]
			c.Text(r.Min.X+8, r.Max.Y-36, fmtVecDur(d), white, gfx.Label)
			c.Text(r.Min.X+8, r.Max.Y-20, map[int]string{vecAbsolute: "ABSOLUTE MOTION", vecRelative: "RELATIVE MOTION"}[u.trfc.vector], white, gfx.Label)
		}
	} else {
		u.trafficHeader(c, r, status, orient)
	}
	// rings
	outer := u.trfRanges()[u.trfc.rng]
	ctr, trfOuterR := g.centre, g.outer
	c.Ring(ctr.X, ctr.Y, trfOuterR, 2, white)
	c.Ring(ctr.X, ctr.Y, trfOuterR/2, 1, white)
	for a := 0; a < 360; a += 30 {
		s, co := math.Sin(float64(a)*math.Pi/180), math.Cos(float64(a)*math.Pi/180)
		c.Disc(ctr.X+int(float64(trfOuterR)*s), ctr.Y-int(float64(trfOuterR)*co), 2, white)
	}
	ringLabel := func(nm float64, rad int) {
		num, un := fmtRange(nm)
		x, y := ctr.X+int(float64(rad)*0.71), ctr.Y+int(float64(rad)*0.71)
		if u.model != GNC355 {
			x -= int(float64(rad) * 1.42) // GTN (trainer): lower left
		}
		c.FillRound(image.Rect(x-14, y-8, x+24, y+8), 3, black)
		c.RoundRect(image.Rect(x-14, y-8, x+24, y+8), 3, 1, white)
		drawValueUnit(c, x+5, y-7, num, un, white, gfx.Label, 1)
	}
	ringLabel(outer, trfOuterR)
	ringLabel(outer/2, trfOuterR/2)
	// ownship: always an arrow (PG 5-25)
	c.FillPoly([][2]float64{{float64(ctr.X), float64(ctr.Y - 10)}, {float64(ctr.X + 6), float64(ctr.Y + 8)}, {float64(ctr.X), float64(ctr.Y + 4)}, {float64(ctr.X - 6), float64(ctr.Y + 8)}}, white)

	switch status {
	case "No Data", "Off":
		msg := "No Data"
		if status == "Off" {
			msg = "ADS-B Display Off"
		}
		c.FillRound(image.Rect(ctr.X-62, ctr.Y+20, ctr.X+62, ctr.Y+42), 3, black)
		c.TextC(ctr.X, ctr.Y+22, msg, yellow, gfx.Body)
	}
	pxPerNM := float64(trfOuterR) / outer
	if p.sel >= len(targets) {
		p.sel = -1
	}
	for i, t := range targets {
		d := geo.Distance(u.state.Pos, t.Pos)
		a := (geo.Bearing(u.state.Pos, t.Pos) - rot) * math.Pi / 180
		pt := image.Pt(ctr.X+int(d*math.Sin(a)*pxPerNM), ctr.Y-int(d*math.Cos(a)*pxPerNM))
		dAlt := t.AltFt - u.state.AltFt
		col := colorT(white)
		proximate := d <= 6 && math.Abs(dAlt) <= 1200
		if proximate {
			col = cyan
		}
		offScale := d > outer
		if offScale {
			// PG 5-28: half symbols on the outer ring at the bearing
			pt = image.Pt(ctr.X+int(float64(trfOuterR)*math.Sin(a)), ctr.Y-int(float64(trfOuterR)*math.Cos(a)))
		}
		drawTarget(c, pt, t.TrackTrue-rot, col, proximate)
		if i == p.sel {
			c.RoundRect(image.Rect(pt.X-10, pt.Y-10, pt.X+10, pt.Y+10), 2, 1, cyan)
		}
		// altitude separation in hundreds of feet, above or below the symbol
		sep := fmt.Sprintf("%+03.0f", dAlt/100)
		if dAlt >= 0 {
			c.TextC(pt.X, pt.Y-24, sep, col, gfx.Label)
		} else {
			c.TextC(pt.X, pt.Y+9, sep, col, gfx.Label)
		}
		if math.Abs(t.VSFpm) > 500 {
			// vertical trend arrow
			x := pt.X + 11
			if t.VSFpm > 0 {
				c.VLine(x, pt.Y-6, pt.Y+6, col)
				c.FillPoly([][2]float64{{float64(x - 3), float64(pt.Y - 4)}, {float64(x + 4), float64(pt.Y - 4)}, {float64(x) + .5, float64(pt.Y - 9)}}, col)
			} else {
				c.VLine(x, pt.Y-6, pt.Y+6, col)
				c.FillPoly([][2]float64{{float64(x - 3), float64(pt.Y + 4)}, {float64(x + 4), float64(pt.Y + 4)}, {float64(x) + .5, float64(pt.Y + 9)}}, col)
			}
		}
		if u.trfc.vector != vecOff && !offScale {
			u.drawVector(c, pt, t, rot, pxPerNM)
		}
		i := i
		u.hit(image.Rect(pt.X-12, pt.Y-12, pt.X+12, pt.Y+12), func() { p.sel = i })
	}
	p.drawInfo(u, c, targets)
	if p.menu {
		p.drawMenu(u, c, r)
	}
}

func fmtVecDur(d time.Duration) string {
	if d < time.Minute {
		return fmt.Sprintf("%d SEC", int(d.Seconds()))
	}
	return fmt.Sprintf("%d MIN", int(d.Minutes()))
}

// drawTarget is an ADS-B directional symbol (PG 5-27): an arrow pointing
// along the track, filled when proximate.
func drawTarget(c *gfx.Canvas, pt image.Point, trk float64, col colorT, filled bool) {
	a := trk * math.Pi / 180
	rp := func(dx, dy float64) [2]float64 {
		return [2]float64{float64(pt.X) + dx*math.Cos(a) - dy*math.Sin(a), float64(pt.Y) + dx*math.Sin(a) + dy*math.Cos(a)}
	}
	poly := [][2]float64{rp(0, -8), rp(6, 7), rp(0, 3), rp(-6, 7)}
	if filled {
		c.FillPoly(poly, col)
		return
	}
	c.FillPoly(poly, col)
	inner := [][2]float64{rp(0, -4), rp(3, 4), rp(0, 1.5), rp(-3, 4)}
	c.FillPoly(inner, colorRGBA(20, 22, 26))
}

// drawVector draws a motion vector (PG 5-30): absolute (white, the
// target's ground track) or relative (green, against the ownship).
func (u *Unit) drawVector(c *gfx.Canvas, pt image.Point, t Traffic, rot, pxPerNM float64) {
	h := vecDurations[u.trfc.vecDur].Hours()
	vx := t.GSKt * h * math.Sin(t.TrackTrue*math.Pi/180)
	vy := t.GSKt * h * math.Cos(t.TrackTrue*math.Pi/180)
	col := colorT(white)
	if u.trfc.vector == vecRelative {
		if u.state.GSKt < 35 {
			return // "Relative Motion - Unavailable" on the ground
		}
		vx -= u.state.GSKt * h * math.Sin(u.state.TrackTrue*math.Pi/180)
		vy -= u.state.GSKt * h * math.Cos(u.state.TrackTrue*math.Pi/180)
		col = green
	}
	ra := -rot * math.Pi / 180
	ex := vx*math.Cos(ra) - vy*math.Sin(ra)
	ey := vx*math.Sin(ra) + vy*math.Cos(ra)
	c.Line(pt.X, pt.Y, pt.X+int(ex*pxPerNM), pt.Y-int(ey*pxPerNM), col)
}

// drawInfo is the selected traffic window and Next key (PG 5-31).
func (p *trafficPage) drawInfo(u *Unit, c *gfx.Canvas, targets []Traffic) {
	g := u.trfGeom()
	r := g.info
	c.FillRound(r, 4, black)
	c.RoundRect(r, 4, 1, keyRim)
	lc := dim
	var t *Traffic
	if p.sel >= 0 && p.sel < len(targets) {
		t, lc = &targets[p.sel], label
	}
	cat, cr, trk, gs := "Traffic\nCategory", "____", "___", "____"
	if t != nil {
		cat = t.ID + "\n" + t.Category
		trk = fmtDeg(t.TrackTrue - u.state.MagVar)
		gs = fmt.Sprintf("%.0f", t.GSKt)
		// closure rate: how fast the distance is shrinking
		d0 := geo.Distance(u.state.Pos, t.Pos)
		dt := 1.0 / 3600
		own := geo.Destination(u.state.Pos, u.state.TrackTrue, u.state.GSKt*dt)
		tgt := geo.Destination(t.Pos, t.TrackTrue, t.GSKt*dt)
		cr = fmt.Sprintf("%.0f", (d0-geo.Distance(own, tgt))/dt)
	}
	drawCaption(c, image.Rect(r.Min.X, r.Min.Y+2, r.Max.X, r.Min.Y+38), cat, lc, gfx.Label)
	for i, row := range []struct{ l, v, un string }{{"CR:", cr, "KT"}, {"TRK:", trk, "°"}, {"GS:", gs, "KT"}} {
		y := r.Min.Y + 44 + i*20
		c.Text(r.Min.X+4, y, row.l, lc, gfx.Label)
		drawValueUnit(c, r.Max.X-4, y, row.v, row.un, white, gfx.Label, 2)
	}
	u.drawKey(c, g.next, &softKey{label: "Next", disabled: len(targets) == 0, fn: func() {
		p.sel = (p.sel + 1) % len(targets)
	}})
}

// drawMenu is the Traffic menu (PG 5-29).
func (p *trafficPage) drawMenu(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	mr := image.Rect(r.Min.X+8, r.Min.Y+3, r.Max.X-8, r.Max.Y-3)
	top, rowH, keyH := 8, 82, 74
	if u.model != GNC355 {
		// GTN (trainer): a "Traffic Menu" window over the lower part
		mr = image.Rect(r.Min.X+2, r.Min.Y+26, r.Max.X-2, r.Max.Y-2)
		top, rowH, keyH = 36, 78, 64
	}
	c.FillRound(mr, 6, slateDk)
	c.RoundRect(mr, 6, 1, keyRim)
	u.block(mr)
	if u.model != GNC355 {
		c.TextC(mr.Min.X+mr.Dx()/2, mr.Min.Y+6, "Traffic Menu", white, gfx.Ident)
	}
	t := &u.trfc
	w := (mr.Dx() - 40) / 3
	key := func(col, row int) image.Rectangle {
		x, y := mr.Min.X+10+col*(w+10), mr.Min.Y+top+row*rowH
		return image.Rect(x, y, x+w, y+keyH)
	}
	u.toggleKey(c, key(0, 0), "ADS-B Display", !t.off, true, func() { t.off = !t.off })
	if u.model == GNC355 {
		// the GTN shows TCAS Status here; fshub has no TCAS
		u.toggleKey(c, key(1, 0), "Traffic\nGrouping", t.grouping, true, func() { t.grouping = !t.grouping })
	}
	// PG 5-29: test only on the ground with the ADS-B display off
	onGround := u.state.GSKt < 35
	u.drawKey(c, key(2, 0), &softKey{label: "Test", disabled: !(onGround && t.off), fn: func() {
		t.testEnd = u.now().Add(10 * time.Second)
		p.menu = false
	}})
	u.valueKey(c, key(0, 1), "Motion Vector", vecNames[t.vector], "", true, func() {
		u.push(&choicePage{heading: "Motion Vector", choices: vecNames, sel: t.vector, set: func(i int) { t.vector = i }})
	})
	var durs []string
	for _, d := range vecDurations {
		durs = append(durs, fmtVecDur(d))
	}
	u.valueKey(c, key(1, 1), "Vector Duration", durs[t.vecDur], "", t.vector != vecOff, func() {
		u.push(&choicePage{heading: "Vector Duration", choices: durs, sel: t.vecDur, set: func(i int) { t.vecDur = i }})
	})
	var flt []string
	for _, f := range altFilters {
		flt = append(flt, f.name)
	}
	u.valueKey(c, key(2, 1), "Altitude Filter", altFilters[t.filter].name, "", true, func() {
		u.push(&choicePage{heading: "Altitude Filter", choices: flt, sel: t.filter, set: func(i int) { t.filter = i }})
	})
}

// ---- FIS-B Weather (PG 5-5 to 5-22) ----
//
// FIS-B weather comes over the ADS-B In link (978 MHz UAT). fshub has no
// such source, so the page is the map with the product status: every
// product "Unavailable" and no age.

// fisbProducts are the products the Weather menu turns on (PG 5-8).
var fisbProducts = []string{"NEXRAD", "METAR", "TFR", "Lightning", "PIREP", "SIGMET", "AIRMET", "Cloud Tops"}

type weatherPage struct {
	menu bool
}

func (p *weatherPage) title() string { return "FIS-B Weather" }

func (p *weatherPage) keys(u *Unit) frameKeys {
	return frameKeys{menu: &softKey{label: "Menu", icon: iconMenu, fn: func() { p.menu = !p.menu }}}
}

func (p *weatherPage) knob(u *Unit, k Knob, n int) {
	if k == Small {
		u.zoom(-n)
	}
}

func (p *weatherPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	if !u.state.Valid {
		drawCaption(c, r, "No GPS Position", yellow, gfx.Body)
		return
	}
	rot, orient := u.mapRotation()
	v := mapView{r: r, centre: u.g.mapCentre, pxPerNM: float64(u.g.mapRingR) / mapRanges[u.mapRange], rotation: rot, pos: u.state.Pos}
	u.drawMap(c, v, mapRanges[u.mapRange])
	drawAircraft(c, v.centre, geo.Norm180(u.state.TrackTrue-rot))
	c.Text(r.Min.X+8, r.Min.Y+4, orient, white, gfx.Label)
	num, un := u.mapRangeLabel(mapRanges[u.mapRange])
	drawValueUnit(c, r.Min.X+8, r.Min.Y+20, num, un, white, gfx.Label, 0)
	// product status box (PG 5-9): no FIS-B source
	sb := image.Rect(r.Max.X-112, r.Min.Y+3, r.Max.X-4, r.Min.Y+62)
	c.FillRound(sb, 4, black)
	c.RoundRect(sb, 4, 1, keyRim)
	c.TextC(sb.Min.X+sb.Dx()/2, sb.Min.Y+2, "FIS-B", white, gfx.Label)
	y := sb.Min.Y + 18
	for _, pr := range fisbProducts {
		if !u.fisb[pr] {
			continue
		}
		if y > sb.Max.Y-16 {
			break
		}
		c.Text(sb.Min.X+5, y, pr+": ---", dim, gfx.Label)
		y += 15
	}
	c.FillRound(image.Rect(r.Min.X+130, r.Max.Y-44, r.Max.X-130, r.Max.Y-24), 3, black)
	c.TextC(r.Min.X+r.Dx()/2, r.Max.Y-43, "No FIS-B Data", yellow, gfx.Body)
	if p.menu {
		mr := image.Rect(r.Min.X+8, r.Min.Y+3, r.Max.X-8, r.Max.Y-3)
		c.FillRound(mr, 6, slateDk)
		c.RoundRect(mr, 6, 1, keyRim)
		u.block(mr)
		w := (mr.Dx() - 50) / 4
		for i, pr := range fisbProducts {
			col, row := i%4, i/4
			kr := image.Rect(mr.Min.X+10+col*(w+10), mr.Min.Y+10+row*80, mr.Min.X+10+col*(w+10)+w, mr.Min.Y+80+row*80)
			pr := pr
			u.toggleKey(c, kr, pr, u.fisb[pr], true, func() { u.fisb[pr] = !u.fisb[pr] })
		}
	}
}
