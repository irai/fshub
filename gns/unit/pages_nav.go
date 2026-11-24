package unit

import (
	"fmt"
	"image"
	"math"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
)

// dataItem is one of the user-selectable data fields (pilot guide, Default NAV Page).
type dataItem int

const (
	itemBRG dataItem = iota
	itemDIS
	itemDTK
	itemESA
	itemETA
	itemETE
	itemFLOW
	itemGS
	itemMSA
	itemTKE
	itemTRK
	itemVSR
	itemXTK
	itemWPT // destination waypoint ident (Map page data fields)
	itemCount
)

func (d dataItem) label() string {
	return [...]string{"BRG", "DIS", "DTK", "ESA", "ETA", "ETE", "FLOW", "GS", "MSA", "TKE", "TRK", "VSR", "XTK", "WPT"}[d]
}

// value returns the formatted value; destination-dependent items are blank
// until a destination is selected (guide: "appear as blank lines").
func (u *Unit) itemValue(d dataItem) string {
	s := u.sol
	if !u.state.Valid {
		return "____"
	}
	switch d {
	case itemGS:
		if s.GSKt < 100 {
			return fmt.Sprintf("%.1fkt", s.GSKt) // trainer shows "0.0kt"
		}
		return fmt.Sprintf("%.0fkt", s.GSKt)
	case itemTRK:
		return fmtDeg(s.TRKMag)
	case itemVSR:
		// blank until a VNAV profile is set, and again within 500 ft of the target (guide)
		if st := u.vnavCompute(); st.valid && !st.nearTarget {
			return fmt.Sprintf("%.0ffpm", st.vsrFpm)
		}
		return "____"
	case itemFLOW:
		if u.fuel.flowGPH > 0 {
			return fmt.Sprintf("%.1fgh", u.fuel.flowGPH)
		}
		return "____"
	case itemMSA:
		// highest terrain within 10 NM, cleared Grid MORA style (needs -terrain data)
		if u.terr.msaOK {
			return fmt.Sprintf("%.0fft", u.terr.msa)
		}
		return "____"
	case itemESA:
		// highest terrain within 10 NM of the route ahead; blank with no route
		if s.Active && u.terr.esaOK {
			return fmt.Sprintf("%.0fft", u.terr.esa)
		}
		return "____"
	}
	if !s.Active {
		return "____"
	}
	switch d {
	case itemWPT:
		return s.ToIdent
	case itemBRG:
		return fmtDeg(s.BRGMag)
	case itemDIS:
		return fmtNM(s.DISNM)
	case itemDTK:
		return fmtDeg(s.DTKMag)
	case itemETE:
		return fmtDur(s.ETE)
	case itemETA:
		return u.fmtClock(s.ETA)
	case itemTKE:
		dir := "R"
		if s.TKE < 0 {
			dir = "L"
		}
		return fmt.Sprintf("%.0f°%s", math.Abs(s.TKE), dir)
	case itemXTK:
		dir := "R"
		if s.XTKNM < 0 {
			dir = "L"
		}
		return fmt.Sprintf("%.2f%s", math.Abs(s.XTKNM), dir)
	}
	return "____"
}

// defaultNavFields are the factory fields observed on the trainer (main
// software as shipped with the 400W/500W trainer): DIS, BRG, DTK across the
// top and GS, TRK either side of the CDI. (The pilot guide text lists
// DTK/DIS/GS/ETE; the trainer is taken as the reference.)
var defaultNavFields = [5]dataItem{itemDIS, itemBRG, itemDTK, itemGS, itemTRK}

type defaultNavPage struct {
	fields   [5]dataItem
	changing bool
	sel      int
	autoZoom bool // guide: off by default; 200 NM down to 5 NM approaching the waypoint
}

func newDefaultNavPage() *defaultNavPage { return &defaultNavPage{fields: defaultNavFields} }

func (p *defaultNavPage) title() string { return "DEFAULT NAV" }

func (p *defaultNavPage) cursorOn(u *Unit) bool { return p.changing }

func (p *defaultNavPage) key(u *Unit, k Key) bool {
	switch k {
	case KeyMENU:
		items := []menuItem{
			{label: "Change Fields?", fn: func() { p.changing, p.sel = true, 0; u.cursor = true }},
			{label: "Restore Defaults?", fn: func() { p.fields = defaultNavFields }},
		}
		if p.autoZoom {
			items = append(items, menuItem{label: "Disable Auto Zoom?", fn: func() { p.autoZoom = false }})
		} else {
			items = append(items, menuItem{label: "Enable Auto Zoom?", fn: func() { p.autoZoom = true }})
		}
		if on, _ := u.Nav.OBS(); on {
			items = append([]menuItem{{label: "Set OBS Course?", fn: func() { u.setOverlay(&obsPage{}) }}}, items...)
		}
		u.openMenu(pageMenu, items...)
		return true
	case KeyENT, KeyRightPush:
		if p.changing {
			p.changing = false
			u.cursor = false
			return true
		}
	}
	return false
}

func (p *defaultNavPage) turn(u *Unit, k Knob, n int) {
	if !p.changing {
		return
	}
	if k == RightOuter {
		p.sel = clamp(p.sel+n, 0, len(p.fields)-1)
		return
	}
	p.fields[p.sel] = dataItem(((int(p.fields[p.sel])+n)%int(itemCount) + int(itemCount)) % int(itemCount))
}

// draw lays the page out as observed on the trainer: three fields across the
// top (label above value), the track-up map, the active leg and a boxed CDI,
// with one field either side of the CDI.
func (p *defaultNavPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	lg := gfx.LineH(gfx.Large)
	fieldAt := func(i, x, y int, align int) {
		lbl := p.fields[i].label()
		num, top, bottom := splitUnit(u.itemValue(p.fields[i]))
		sel := p.changing && u.cursor && p.sel == i
		// small cyan label over a large green value with a stacked unit
		lw := gfx.TextW(lbl, gfx.Small)
		lx := [3]int{x, x - lw/2, x - lw}[align]
		if sel {
			c.TextInv(lx, y, lbl, gfx.Cyan, gfx.Small)
		} else {
			c.Text(lx, y, lbl, gfx.Cyan, gfx.Small)
		}
		c.ValueUnit(x, y+10, num, top, bottom, gfx.Green, gfx.Large, align)
	}
	x0, xm, x1 := r.Min.X+3, r.Min.X+r.Dx()/2, r.Max.X-3
	fieldAt(0, x0, r.Min.Y+1, 0)
	fieldAt(1, xm, r.Min.Y+1, 1)
	fieldAt(2, x1, r.Min.Y+1, 2)
	bottomY := r.Max.Y - 10 - lg - 1
	fieldAt(3, x0, bottomY, 0)
	fieldAt(4, x1, bottomY, 2)

	// look-ahead map, track up, present position bottom centre
	cdiH := 22
	mapR := image.Rect(r.Min.X, r.Min.Y+11+lg, r.Max.X, bottomY-lg-4)
	if p.autoZoom && u.sol.Active {
		u.navRange = autoZoomIndex(navRanges, u.sol.DISNM, 5)
	}
	rng := navRanges[u.navRange]
	v := mapView{r: mapR, acft: image.Pt(mapR.Min.X+mapR.Dx()/2, mapR.Max.Y-10),
		pxPerNM: float64(mapR.Dy()-10) / rng, rotation: u.state.TrackTrue, pos: u.state.Pos}
	sub := c.Sub(mapR)
	u.drawMap(sub, v, false, 1)
	if u.state.Valid {
		u.drawCompassArc(sub, v.acft, v.acft.Y-mapR.Min.Y-4)
	}
	c.Text(mapR.Min.X+2, mapR.Max.Y-gfx.CharH-12, fmtRange(rng), gfx.White, gfx.Small)
	// hold timer (guide: "As you fly the holding pattern, a timer appears on
	// the Default NAV Page")
	if u.sol.Holding {
		m := int(u.sol.HoldTimer.Minutes())
		s := int(u.sol.HoldTimer.Seconds()) % 60
		c.TextR(mapR.Max.X-3, mapR.Max.Y-gfx.CharH-12, "HOLD", gfx.Cyan, gfx.Small)
		c.TextR(mapR.Max.X-3, mapR.Max.Y-gfx.CharH-1, fmt.Sprintf("%02d:%02d", m, s), gfx.White, gfx.Normal)
	}

	// active leg line above the CDI
	legY := bottomY - lg - 2
	cx := r.Min.X + r.Dx()/2
	if u.sol.Active {
		u.drawActiveLeg(c, cx, legY)
	}

	// CDI, boxed, between the two bottom fields
	u.drawCDI(c, image.Rect(r.Min.X+60, r.Max.Y-cdiH-1, r.Max.X-60, r.Max.Y-1))
}

// drawCompassArc draws the Default NAV page's track-up heading arc (cyan
// ticks every 10°, labels every 30° with N/E/S/W) centred on the aircraft,
// and a green pointer at the bearing to the active waypoint, as on the
// trainer.
func (u *Unit) drawCompassArc(c *gfx.Canvas, ac image.Point, r int) {
	trk := u.sol.TRKMag
	pt := func(hdg float64, rad int) image.Point {
		a := (hdg - trk) * math.Pi / 180
		return image.Pt(ac.X+int(math.Round(float64(rad)*math.Sin(a))), ac.Y-int(math.Round(float64(rad)*math.Cos(a))))
	}
	const span = 80.0 // degrees each side of track
	prev := pt(trk-span, r)
	for d := -span + 2; d <= span; d += 2 {
		p := pt(trk+d, r)
		c.Line(prev.X, prev.Y, p.X, p.Y, gfx.Cyan)
		prev = p
	}
	first := math.Ceil((trk-span)/10) * 10
	for h := first; h <= trk+span; h += 10 {
		hh := geo.Norm360(h)
		in := 4
		if int(math.Round(hh))%30 == 0 {
			in = 7
		}
		a, b := pt(h, r), pt(h, r-in)
		c.Line(a.X, a.Y, b.X, b.Y, gfx.Cyan)
		if int(math.Round(hh))%30 != 0 {
			continue
		}
		lbl := fmt.Sprintf("%d", int(math.Round(hh))/10)
		switch int(math.Round(hh)) {
		case 0, 360:
			lbl = "N"
		case 90:
			lbl = "E"
		case 180:
			lbl = "S"
		case 270:
			lbl = "W"
		}
		lp := pt(h, r-15)
		c.TextC(lp.X, lp.Y-gfx.CharH/2, lbl, gfx.Cyan, gfx.Normal)
	}
	// lubber line at the top
	top := pt(trk, r)
	c.VLine(top.X, top.Y-6, top.Y, gfx.Cyan)
	// bearing pointer to the active waypoint
	if u.sol.Active {
		if d := geo.Norm180(u.sol.BRGMag - trk); math.Abs(d) <= span {
			tip, base := pt(u.sol.BRGMag, r-1), pt(u.sol.BRGMag, r-12)
			ang := (u.sol.BRGMag - trk) * math.Pi / 180
			px, py := math.Cos(ang)*4, math.Sin(ang)*4 // perpendicular to the pointer
			c.ThickLine(base.X, base.Y, tip.X, tip.Y, 3, gfx.Green)
			c.ThickLine(base.X-int(px), base.Y-int(py), base.X+int(px), base.Y+int(py), 2, gfx.Green)
		}
	}
}

// drawActiveLeg draws the active leg above the CDI as on the trainer: green
// idents in the large font with a magenta arrow (or the magenta D-arrow
// symbol before the destination of a direct-to).
func (u *Unit) drawActiveLeg(c *gfx.Canvas, cx, y int) {
	s := u.sol
	lg := gfx.LineH(gfx.Large)
	my := y + lg/2
	arrow := func(x int) {
		c.ThickLine(x, my, x+14, my, 3, gfx.Magenta)
		for d := 0; d <= 4; d++ {
			c.VLine(x+14+d, my-4+d, my+4-d, gfx.Magenta)
		}
	}
	if s.DirectTo || s.FromIdent == "" {
		w := 26 + gfx.TextW(s.ToIdent, gfx.Large)
		x := cx - w/2
		c.Text(x, y, "D", gfx.Magenta, gfx.Large)
		arrow(x + 2)
		c.Text(x+26, y, s.ToIdent, gfx.Green, gfx.Large)
		return
	}
	a := s.FromIdent
	w := gfx.TextW(a, gfx.Large) + 30 + gfx.TextW(s.ToIdent, gfx.Large)
	x := cx - w/2
	c.Text(x, y, a, gfx.Green, gfx.Large)
	ax := x + gfx.TextW(a, gfx.Large) + 5
	arrow(ax)
	c.Text(ax+25, y, s.ToIdent, gfx.Green, gfx.Large)
}

// splitUnit splits a formatted value into number and a two-letter stacked
// unit, as the trainer draws "16.5ⁿₘ", "233°ₘ", "0.0ᵏₜ", "-500ᶠᵖₘ".
func splitUnit(v string) (num, top, bottom string) {
	for _, u := range []struct{ suffix, top, bottom string }{
		{"nm", "n", "m"}, {"°", "°", "M"}, {"kt", "k", "t"}, {"fpm", "fp", "m"}, {"gh", "g", "h"},
	} {
		if len(v) > len(u.suffix) && v[len(v)-len(u.suffix):] == u.suffix {
			return v[:len(v)-len(u.suffix)], u.top, u.bottom
		}
	}
	if v == "____" {
		return "___", "", ""
	}
	return v, "", ""
}

// drawCDI draws the graphic CDI as seen on the trainer: a cyan box with two
// dots each side of centre, and a green TO/FROM triangle that moves with the
// course deviation.
//
// Off scale (GPS cross-track beyond full scale) the trainer stops the needle
// and shows the cross-track instead, on the side the needle would be pegged
// with an arrow toward the course ("2.0 →" left of a DME arc it had to
// join); the TO/FROM triangle stays in the centre (gns/checks/2026-11-24-turns-and-distances.md).
func (u *Unit) drawCDI(c *gfx.Canvas, r image.Rectangle) {
	c.Rect(r, gfx.Cyan)
	cx := r.Min.X + r.Dx()/2
	cy := r.Min.Y + r.Dy()/2
	half := r.Dx()/2 - 6
	active, defl, toFrom := u.cdiInputs()
	off := 0 // side of an off-scale cross-track number: -1 left, +1 right
	if active && u.Source != SourceVLOC && u.sol.CDIScaleNM > 0 && math.Abs(u.sol.XTKNM) > u.sol.CDIScaleNM {
		off = 1 // right of course: steer left, so the number is on the left
		if u.sol.XTKNM < 0 {
			off = -1
		}
		off = -off
	}
	for _, i := range []int{-2, -1, 1, 2} {
		if off != 0 && i*off > 0 {
			continue // the number replaces these dots
		}
		x := cx + i*half/2
		c.Fill(image.Rect(x-1, cy-1, x+2, cy+2), gfx.Cyan)
	}
	if u.Source == SourceVLOC {
		c.Text(r.Min.X+3, r.Min.Y+1, "VLOC", gfx.Green, gfx.Tiny)
	}
	if !active {
		return
	}
	if off != 0 {
		drawXTKNumber(c, r, cy, math.Abs(u.sol.XTKNM), off)
		drawToFrom(c, cx, cy, toFrom)
		return
	}
	nx := cx + int(math.Round(defl*float64(half)))
	drawToFrom(c, nx, cy, toFrom)
	c.Fill(image.Rect(nx-1, cy+3, nx+2, r.Max.Y-2), gfx.Green)
}

// drawToFrom draws the green TO (up) or FROM (down) triangle at x.
func drawToFrom(c *gfx.Canvas, x, cy int, toFrom string) {
	for dy := 0; dy <= 6; dy++ {
		if toFrom == "FROM" {
			c.HLine(x-6+dy, x+6-dy, cy-4+dy, gfx.Green)
		} else {
			c.HLine(x-dy, x+dy, cy-4+dy, gfx.Green)
		}
	}
}

// drawXTKNumber draws an off-scale cross-track ("2.0") with an arrow toward
// the course, against the side of the CDI box given by side (+1 right).
func drawXTKNumber(c *gfx.Canvas, r image.Rectangle, cy int, xtk float64, side int) {
	s := fmt.Sprintf("%.1f", xtk)
	if xtk >= 99.95 {
		s = fmt.Sprintf("%.0f", xtk)
	}
	const shaft, head = 4, 5 // arrow: shaft then a head pointing outwards
	aw := shaft + head
	tw := gfx.TextW(s, gfx.Normal)
	// right "2.0 ->", left "<- 2.0"
	ax, tx := r.Max.X-4-aw, r.Max.X-4-aw-2-tw
	if side < 0 {
		ax, tx = r.Min.X+4, r.Min.X+4+aw+2
	}
	c.Text(tx, cy-gfx.CharH/2, s, gfx.Green, gfx.Normal)
	for i := 0; i < aw; i++ {
		d := i // distance from the inner end
		if side < 0 {
			d = aw - 1 - i
		}
		h := 1 // shaft half-height
		if d >= shaft {
			h = head - 1 - (d - shaft) // head narrows to the tip
		}
		c.VLine(ax+i, cy-h, cy+h, gfx.Green)
	}
}

// ---- NAVCOM page ----

// navcomPage lists the frequencies of the departure or arrival airport
// (or the nearest airport with no plan). ENT loads the highlighted
// frequency into the COM or VLOC standby field.
type navcomPage struct {
	useDeparture bool
	sel          int
}

func (p *navcomPage) title() string { return "NAVCOM" }

func (p *navcomPage) airport(u *Unit) *navdb.Waypoint {
	if fp := u.Nav.Plan(); fp != nil && len(fp.Waypoints) > 0 {
		w := fp.Waypoints[len(fp.Waypoints)-1]
		if p.useDeparture {
			w = fp.Waypoints[0]
		}
		if w.Kind == navdb.Airport {
			return w
		}
	}
	if d := u.Nav.DirectTarget(); d != nil && d.Kind == navdb.Airport {
		return d
	}
	if n := u.nearest[navdb.Airport]; len(n) > 0 {
		return n[0].W
	}
	return nil
}

func (p *navcomPage) cursorOn(u *Unit) bool {
	p.sel = 0
	return true
}

func (p *navcomPage) turn(u *Unit, k Knob, n int) {
	a := p.airport(u)
	if k == RightInner && p.sel == 0 {
		p.useDeparture = !p.useDeparture
		return
	}
	max := 0
	if a != nil {
		max = len(a.Freqs)
	}
	p.sel = clamp(p.sel+n, 0, max)
}

func (p *navcomPage) key(u *Unit, k Key) bool {
	if k == KeyENT && u.cursor && p.sel > 0 {
		if a := p.airport(u); a != nil && p.sel <= len(a.Freqs) {
			if u.Radio.SetStandby(a.Freqs[p.sel-1].MHz) {
				u.radiosChanged()
			}
		}
		return true
	}
	return false
}

func (p *navcomPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	x := r.Min.X + 4
	y := r.Min.Y + 2
	a := p.airport(u)
	which := "ARRIVAL"
	if p.useDeparture {
		which = "DEPARTURE"
	}
	if a == nil {
		c.Text(x, y, "NO AIRPORT", gfx.Cyan, 1)
		return
	}
	field(c, x, y, a.Ident, u.cursor && p.sel == 0)
	c.Text(x+50, y, which, gfx.Cyan, 1)
	y += gfx.CharH + 2
	c.Text(x, y, trunc(a.Name, 32), gfx.Green, 1)
	y += gfx.CharH + 4
	c.HLine(r.Min.X, r.Max.X, y-2, gfx.Cyan)
	if len(a.Freqs) == 0 {
		c.Text(x, y, "No frequencies", gfx.Cyan, 1)
	}
	for i, f := range a.Freqs {
		if y > r.Max.Y-gfx.CharH {
			break
		}
		c.Text(x, y, trunc(f.Type, 10), gfx.Green, 1)
		field(c, r.Max.X-4-gfx.TextW("000.000", 1), y, fmt.Sprintf("%.3f", f.MHz), u.cursor && p.sel == i+1)
		y += gfx.CharH + 1
	}
}

func trunc(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

// bearing/distance helper for pages
func (u *Unit) brgDis(p geo.LatLon) (string, string) {
	if !u.state.Valid {
		return "____", "____"
	}
	d := geo.Distance(u.state.Pos, p)
	return u.fmtBrg(geo.Bearing(u.state.Pos, p), d), fmtNM(d)
}

// fmtBrg formats a true bearing as magnetic; a waypoint the aircraft is on
// (under 0.05 NM) shows 000°, as the trainer does.
func (u *Unit) fmtBrg(brgTrue, distNM float64) string {
	if distNM < 0.05 {
		return "000°"
	}
	return fmtDeg(brgTrue - u.state.MagVar)
}
