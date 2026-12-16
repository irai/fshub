package instructor

import (
	"fmt"
	"image"
	stdcolor "image/color"
	"math"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/ui"
)

// Colours of the small pictures.
var (
	skyCol    = stdcolor.RGBA{0x2a, 0x6f, 0xbf, 0xff}
	groundCol = stdcolor.RGBA{0x7a, 0x4a, 0x1e, 0xff}
	courseCol = stdcolor.RGBA{0xd8, 0x4f, 0xd8, 0xff}
)

// drawPosition draws the page that places the aircraft.
func (p *Panel) drawPosition(c *gfx.Canvas) {
	pl := &p.place
	if pl.wpt == nil {
		r := image.Rect(left, bodyTop, right, bodyEnd)
		card(c, r)
		head, text := "Waiting for the aircraft's position", "The aircraft can be placed when a simulator is connected."
		switch {
		case p.env == nil || p.env.DB == nil:
			head, text = "No navigation data", "This host has no airports or fixes to place the aircraft at."
		case p.m.a.ok:
			head, text = "No airport near the aircraft", "Choose the waypoint to place it at."
			p.btn(c, "wpt", image.Rect(left+28, bodyTop+250, left+228, bodyTop+296), "Choose a waypoint", ui.Primary, p.openKeypad)
		}
		c.Text(r.Min.X+28, r.Min.Y+150, head, ui.Text, gfx.UIHead)
		c.Text(r.Min.X+28, r.Min.Y+194, text, ui.Soft, gfx.UIText)
		return
	}
	const n = 5
	for i, name := range presets {
		r := image.Rect(left+i*(right-left+8)/n, bodyTop, left+(i+1)*(right-left+8)/n-8, bodyTop+44)
		st := ui.Plain
		switch {
		case !p.canPreset(name):
			st = ui.Off
		case pl.preset == name:
			st = ui.Chosen
		}
		p.btn(c, "preset:"+name, r, name, st, func() { p.usePreset(name) })
	}
	p.drawMap(c, image.Rect(left, 175, 620, bodyEnd))
	p.drawTarget(c, image.Rect(632, 175, right, bodyEnd))
}

func (p *Panel) openKeypad() {
	p.place.typing, p.place.text = true, ""
}

// drawTarget draws the values and the buttons.
func (p *Panel) drawTarget(c *gfx.Canvas, r image.Rectangle) {
	pl := &p.place
	card(c, r)
	x0, x1 := r.Min.X+14, r.Max.X-14
	y := r.Min.Y + 8
	const rowH = 50
	box := func(i int) image.Rectangle { return image.Rect(x1-178, y+4, x1, y+rowH-4) }
	row := func(label string) {
		ui.Mid(c, x0, image.Rect(x0, y, x1, y+rowH), label, ui.Text, gfx.UIText)
	}
	row("Waypoint")
	b := box(0)
	bg := ui.Dark
	if p.screen.press == "wpt" {
		bg = ui.Pressed
	}
	c.FillRound(b, 6, bg)
	c.RoundRect(b, 6, 1, ui.Edge)
	ui.Mid(c, b.Min.X+12, b, pl.wpt.Ident, ui.Text, gfx.UITitle)
	ui.Right(c, b.Max.X-12, b, "Change", ui.Bus, gfx.UISmall)
	p.add(c, "wpt", b, p.openKeypad)
	y += rowH
	brg, nm := pl.from()
	brgT := heading(brg)
	if nm == 0 {
		brgT = "–"
	}
	type line struct{ label, id, value string }
	lines := []line{}
	if rw, ok := pl.runwayNow(); ok {
		lines = append(lines, line{"Runway", "rwy", rw.name})
	}
	lines = append(lines,
		line{"Bearing from it", "brg", brgT},
		line{"Distance", "dist", fmt.Sprintf("%.1f NM", nm)},
		line{"Altitude", "alt", fmt.Sprintf("%.0f ft", pl.to.altFt)},
		line{"Heading", "hdg", heading(pl.to.hdgTrue - pl.magVar)},
		line{"Airspeed", "ias", fmt.Sprintf("%.0f kt", pl.to.iasKt)})
	for _, l := range lines {
		c.Fill(image.Rect(x0, y, x1, y+1), ui.Line)
		row(l.label)
		p.stepper(c, l.id, box(0), l.value, true, func(d int) { p.step(l.id, d) })
		y += rowH
	}
	c.Fill(image.Rect(x0, y, x1, y+1), ui.Line)
	by := r.Max.Y - 60
	if p.m.canPause {
		cr := image.Rect(x0, y+8, x1, y+8+36)
		k := image.Rect(x0+4, cr.Min.Y+8, x0+24, cr.Min.Y+28)
		if pl.pause {
			c.FillRound(k, 4, ui.Bus)
			c.ThickLine(k.Min.X+4, k.Min.Y+10, k.Min.X+8, k.Min.Y+14, 2, ui.Dark)
			c.ThickLine(k.Min.X+8, k.Min.Y+14, k.Min.X+15, k.Min.Y+5, 2, ui.Dark)
		} else {
			c.RoundRect(k, 4, 1, ui.Muted)
		}
		ui.Mid(c, k.Max.X+12, cr, "Pause after the move", ui.Text, gfx.UIText)
		p.add(c, "pause-after", cr, func() { pl.pause = !pl.pause })
	}
	st, back := ui.Off, ui.Off
	if p.m.canMove && p.busy == "" {
		st = ui.Primary
		if pl.back != nil {
			back = ui.Plain
		}
	}
	p.btn(c, "put-back", image.Rect(x0, by, x0+143, by+46), "Put it back", back, p.putBack)
	p.btn(c, "move", image.Rect(x0+151, by, x1, by+46), "Move aircraft", st, p.move)
}

// drawMap draws the airport, the approach, the aircraft now and the
// target, north up. A tap places the aircraft.
func (p *Panel) drawMap(c *gfx.Canvas, r image.Rectangle) {
	pl := &p.place
	c.FillRound(r, 8, ui.Row)
	m := c.Sub(r)
	o := pl.wpt.Pos
	cx, cy := (r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2
	scale := float64(r.Dy()/2-18) / pl.rng
	at := func(q geo.LatLon) (x, y int) {
		ex, ny := geo.Offset(o, q, 0)
		return cx + int(math.Round(ex*scale)), cy - int(math.Round(ny*scale))
	}
	near := func(q geo.LatLon) bool { return geo.Distance(o, q) < 3*pl.rng }
	for _, k := range []float64{pl.rng / 2, pl.rng} {
		m.Circle(cx, cy, int(k*scale), ui.Line)
		t := fmt.Sprintf("%g NM", k)
		d := int(k * scale * math.Sqrt2 / 2)
		m.Text(cx+d+4, cy-d-14, t, ui.Dead, gfx.UISmall)
	}
	// the runway and its extended centreline
	if rw, ok := pl.runwayNow(); ok && near(rw.thr) {
		far := geo.Destination(rw.thr, rw.course+180, 1.3*pl.rng)
		x0, y0 := at(rw.thr)
		x1, y1 := at(far)
		dashLine(m, x0, y0, x1, y1, ui.Bus, 1)
		ex, ey := geo.Polar(rw.course, 1)
		l := math.Max(10, 1.2*scale) // at least to be seen
		m.ThickLine(x0, y0, x0+int(ex*l), y0-int(ey*l), 6, ui.Text)
	} else {
		m.Disc(cx, cy, 4, ui.Text)
	}
	// the approach
	if ap := p.coach.ApproachPlate(); ap != nil && ap.Airport == pl.wpt.Ident {
		for i, f := range ap.Fixes {
			if !near(f.Pos) {
				continue
			}
			x, y := at(f.Pos)
			if i > 0 && near(ap.Fixes[i-1].Pos) && !f.Free {
				x0, y0 := at(ap.Fixes[i-1].Pos)
				m.ThickLine(x0, y0, x, y, 2, ui.Bus)
			}
		}
		for _, f := range ap.Fixes {
			if !near(f.Pos) || f.MAP {
				continue
			}
			x, y := at(f.Pos)
			tri := [][2]float64{{float64(x), float64(y - 7)}, {float64(x + 7), float64(y + 5)}, {float64(x - 7), float64(y + 5)}}
			m.FillPoly(tri, ui.Bus)
			m.Text(x+11, y-18, f.Ident, ui.Soft, gfx.UISmall)
		}
	}
	name, nx, ny := pl.wpt.Ident, cx+14, cy-22
	if rw, ok := pl.runwayNow(); ok {
		// off the runway and its centreline: below the one, beside the other
		name += ", runway " + rw.name
		if ex, n := geo.Polar(rw.course, 1); n > 0 {
			ny = cy + 8
			if ex < 0 {
				nx = cx - 14 - gfx.TextW(name, gfx.UIBold)
			}
		} else if ex >= 0 {
			nx = cx - 14 - gfx.TextW(name, gfx.UIBold)
			ny = cy + 8
		}
	}
	m.Text(nx, ny, name, ui.Text, gfx.UIBold)
	if a := p.m.a; a.ok && near(a.pos) {
		x, y := at(a.pos)
		plane(m, x, y, a.hdgMag+a.magVar, ui.Text)
		if tx, ty := at(pl.to.pos); abs(tx-x) > 24 || abs(ty-y) > 24 { // else it is under the target
			m.Text(x+16, y-7, "Now", ui.Text, gfx.UISmall)
		}
	}
	tx, ty := at(pl.to.pos)
	m.Ring(tx, ty, 18, 2, ui.OK)
	plane(m, tx, ty, pl.to.hdgTrue, ui.OK)
	lab := fmt.Sprintf("%.0f ft, %.0f kt", pl.to.altFt, pl.to.iasKt)
	lx := tx + 26
	if lx+gfx.TextW(lab, gfx.UISmall) > r.Max.X-8 {
		lx = tx - 26 - gfx.TextW(lab, gfx.UISmall)
	}
	ly := min(ty-7, r.Max.Y-44)
	if a := p.m.a; a.ok { // not over "Now"
		if ax, ay := at(a.pos); abs(ax-tx) > 24 && abs(ax-tx) < 60 && abs(ay-ty) < 16 {
			ly = ty + 20
		}
	}
	m.Text(lx, ly, lab, ui.OK, gfx.UISmall)
	m.Text(r.Min.X+12, r.Max.Y-26, "Tap the map to place the aircraft. North is up.", ui.Muted, gfx.UISmall)
	p.add(c, "map", r, func() {
		q := p.screen.pressAt
		pl.to.pos = geo.FromOffset(o, float64(q.X-cx)/scale, float64(cy-q.Y)/scale, 0)
		pl.preset = ""
		pl.fit()
	})
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// dashLine draws a dashed line of width w.
func dashLine(c *gfx.Canvas, x0, y0, x1, y1 int, col color, w int) {
	dx, dy := float64(x1-x0), float64(y1-y0)
	n := math.Hypot(dx, dy)
	const on, step = 6.0, 11.0
	for t := 0.0; t < n; t += step {
		e := math.Min(t+on, n)
		c.ThickLine(x0+int(dx*t/n), y0+int(dy*t/n), x0+int(dx*e/n), y0+int(dy*e/n), w, col)
	}
}

// planeShape is an aircraft seen from above, nose up, in pixels.
var planeShape = [][2]float64{{0, -11}, {1.6, -8}, {1.8, -3}, {11, 2}, {11, 4.5}, {1.8, 2.5}, {1.3, 7}, {4.5, 9.2}, {4.5, 11}, {0, 10}}

// plane draws an aircraft at x, y flying hdg.
func plane(c *gfx.Canvas, x, y int, hdg float64, col color) {
	s, k := math.Sincos(geo.Rad(hdg))
	var pts [][2]float64
	put := func(px, py float64) {
		pts = append(pts, [2]float64{float64(x) + px*k - py*s, float64(y) + px*s + py*k})
	}
	for _, q := range planeShape {
		put(q[0], q[1])
	}
	for i := len(planeShape) - 2; i > 0; i-- {
		put(-planeShape[i][0], planeShape[i][1])
	}
	c.FillPoly(pts, col)
}

// drawKeypad draws the keys for a waypoint over the page.
func (p *Panel) drawKeypad(c *gfx.Canvas) {
	c.Shade(image.Rect(0, 0, W, H), stdcolor.RGBA{0, 0, 0, 0xa0})
	const kw, kh, cols = 60, 52, 10
	w, h := cols*kw+32, 4*kh+150
	r := image.Rect((W-w)/2, (H-h)/2, (W+w)/2, (H+h)/2)
	c.FillRound(r, 10, ui.Card)
	c.RoundRect(r, 10, 1, ui.Edge)
	x0, y := r.Min.X+16, r.Min.Y+14
	c.Text(x0+4, y, "Airport, navaid or fix", ui.Muted, gfx.UISmall)
	f := image.Rect(x0+4, y+22, r.Max.X-20, y+66)
	c.FillRound(f, 6, ui.Dark)
	c.RoundRect(f, 6, 1, ui.Bus)
	x := ui.Mid(c, f.Min.X+14, f, p.place.text, ui.Text, gfx.UIHead)
	c.Fill(image.Rect(x+2, f.Min.Y+9, x+4, f.Max.Y-9), ui.Bus)
	y += 78
	key := func(i int, n int, name, label string, st ui.Style) {
		kr := image.Rect(x0+i%cols*kw+4, y+i/cols*kh+4, x0+(i%cols+n)*kw-4, y+(i/cols+1)*kh-4)
		p.btn(c, "key:"+name, kr, label, st, func() { p.typeKey(name) })
	}
	for i, k := range "1234567890ABCDEFGHIJKLMNOPQRSTUVWXYZ" {
		key(i, 1, string(k), string(k), ui.Plain)
	}
	key(36, 2, "Backspace", "Delete", ui.Plain)
	st := ui.Primary
	if p.place.text == "" {
		st = ui.Off
	}
	key(38, 2, "Enter", "Find", st)
	p.btn(c, "key:Escape", image.Rect(x0+4, r.Max.Y-50, r.Max.X-20, r.Max.Y-12), "Cancel", ui.Plain, func() { p.typeKey("Escape") })
}
