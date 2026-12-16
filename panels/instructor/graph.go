package instructor

import (
	"fmt"
	"image"
	stdcolor "image/color"
	"math"
	"slices"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/instructor/coach"
	"github.com/irai/fshub/panels/ui"
)

// graphKind is which way a plate is drawn.
type graphKind int

const (
	graphVertical graphKind = iota
	graphTrack
	graphPlan
)

// bandCol is the tolerance in a graph.
var bandCol = stdcolor.RGBA{0x1f, 0x3a, 0x2a, 0xff}

// drawGraph draws one plate as it was flown, and the corrections.
func (p *Panel) drawGraph(c *gfx.Canvas, r image.Rectangle, d *coach.Debrief) {
	card(c, r)
	x0, x1 := r.Min.X+16, r.Max.X-16
	if len(d.Profiles) == 0 {
		para(c, x0, r.Min.Y+20, x1-x0, "A departure, arrival or approach flown on its plate is drawn here: how high, how far off the track, and from above.", ui.Muted, gfx.UIText)
		return
	}
	p.flown = max(0, min(len(d.Profiles)-1, p.flown))
	pr := &d.Profiles[p.flown]
	var segs []segment
	sw := 0
	for _, s := range []struct {
		name string
		k    graphKind
	}{{"Vertical", graphVertical}, {"Cross-track", graphTrack}, {"Plan view", graphPlan}} {
		segs = append(segs, segment{s.name, p.graph == s.k, func() { p.graph = s.k }})
		sw += gfx.TextW(s.name, gfx.UISmall) + 30
	}
	p.segments(c, "graph:", x1-sw, r.Min.Y+12, 38, gfx.UISmall, segs)
	head := image.Rect(x0, r.Min.Y+12, x1-sw-12, r.Min.Y+50)
	hx := head.Max.X
	if n := len(d.Profiles); n > 1 {
		p.stepper(c, "plate", image.Rect(hx-148, head.Min.Y, hx, head.Max.Y), fmt.Sprintf("%d of %d", p.flown+1, n), true, func(d int) { p.flown += d })
		hx -= 160
	}
	ui.Mid(c, x0, head, ui.Clip(pr.Plate, gfx.UITitle, hx-x0), ui.Text, gfx.UITitle)
	plot := image.Rect(x0+50, r.Min.Y+84, x1-14, r.Min.Y+352)
	switch {
	case len(pr.Points) == 0:
		ui.Mid(c, x0, plot, "Not flown yet.", ui.Muted, gfx.UIText)
	case p.graph == graphPlan:
		drawPlan(c, image.Rect(x0, r.Min.Y+62, x1, r.Min.Y+384), pr)
	default:
		drawProfile(c, plot, pr, p.graph)
	}
	p.drawLegend(c, image.Rect(x0, r.Min.Y+392, x1, r.Min.Y+412), pr)
	y := r.Min.Y + 420
	c.Fill(image.Rect(x0, y, x1, y+1), ui.Line)
	p.scrolled(c, fmt.Sprintf("notes%d", p.flown), image.Rect(x0, y+6, r.Max.X-4, r.Max.Y-8), func(c *gfx.Canvas, y int) int {
		if len(pr.Notes) == 0 {
			c.Text(x0, y+4, "No corrections on this plate.", ui.Muted, gfx.UIText)
			return y + 24
		}
		for i, n := range pr.Notes {
			mark(c, x0+10, y+12, i+1)
			t := sentence(n.Text)
			if n.I < len(pr.Points) {
				if nm := pr.Points[n.I].Dist; nm >= 0 {
					t = fmt.Sprintf("%.1f NM out: %s", nm, t)
				} else {
					t = "Past the end: " + t
				}
			}
			y = max(para(c, x0+30, y+4, x1-x0-30, t, ui.Text, gfx.UIText), y+26) + 2
		}
		return y
	})
}

// mark is a numbered correction.
func mark(c *gfx.Canvas, x, y, n int) {
	c.Disc(x, y, 9, ui.Fault)
	ui.Centre(c, image.Rect(x-10, y-9, x+10, y+9), fmt.Sprint(n), ui.Dark, gfx.UISmall)
}

func (p *Panel) drawLegend(c *gfx.Canvas, r image.Rectangle, pr *coach.Profile) {
	x, y := r.Min.X, (r.Min.Y+r.Max.Y)/2
	item := func(w int, draw func(x int), t string) {
		draw(x)
		x = ui.Mid(c, x+w+6, r, t, ui.Soft, gfx.UISmall) + 16
	}
	item(18, func(x int) { dashLine(c, x, y, x+17, y, ui.Bus, 2) }, "Plate")
	if p.graph != graphPlan {
		item(12, func(x int) { c.Fill(image.Rect(x, y-5, x+12, y+5), bandCol) }, "Tolerance")
	}
	item(16, func(x int) { c.ThickLine(x, y, x+15, y, 2, ui.Text) }, "Flown")
	item(16, func(x int) { c.ThickLine(x, y, x+15, y, 4, ui.Fault) }, "Outside")
	if p.graph == graphVertical && slices.ContainsFunc(pr.Points, func(q coach.ProfilePoint) bool { return q.FloorFt > 0 }) {
		item(16, func(x int) { c.ThickLine(x, y, x+15, y, 2, ui.Urgent) }, "Not below")
	}
}

// runsOf are the stretches of points to join: a new pass over the plate, or
// a jump (the aircraft was moved), starts another. keep picks the points.
func runsOf(pts []coach.ProfilePoint, keep func(coach.ProfilePoint) bool) [][]coach.ProfilePoint {
	var out [][]coach.ProfilePoint
	var cur []coach.ProfilePoint
	for i, q := range pts {
		if i > 0 && (q.Run != pts[i-1].Run || math.Hypot(q.X-pts[i-1].X, q.Y-pts[i-1].Y) > 1) || !keep(q) {
			if len(cur) > 0 {
				out = append(out, cur)
			}
			cur = nil
		}
		if keep(q) {
			cur = append(cur, q)
		}
	}
	if len(cur) > 0 {
		out = append(out, cur)
	}
	return out
}

func all(coach.ProfilePoint) bool { return true }

// niceStep is a round step that gives about n lines over span.
func niceStep(span float64, n int) float64 {
	if span <= 0 {
		return 1
	}
	raw := span / float64(n)
	mag := math.Pow(10, math.Floor(math.Log10(raw)))
	for _, k := range []float64{1, 2, 5} {
		if raw <= k*mag {
			return k * mag
		}
	}
	return 10 * mag
}

// drawProfile draws the altitude, or the distance off the track, against
// the distance to the plate's end.
func drawProfile(c *gfx.Canvas, r image.Rectangle, pr *coach.Profile, kind graphKind) {
	pts := pr.Points
	dMax, dMin := pr.Fixes[0].Dist, 0.0
	for _, q := range pts {
		dMax, dMin = math.Max(dMax, q.Dist), math.Min(dMin, q.Dist)
	}
	dMax = math.Min(dMax, pr.Fixes[0].Dist+10) // a long way in would squeeze the plate
	val := func(q coach.ProfilePoint) float64 { return q.AltFt }
	if kind == graphTrack {
		val = func(q coach.ProfilePoint) float64 { return q.Xtk }
	}
	lo, hi := math.Inf(1), math.Inf(-1)
	see := func(v float64) { lo, hi = math.Min(lo, v), math.Max(hi, v) }
	for _, q := range pts {
		if q.Dist > dMax {
			continue
		}
		see(val(q))
		if kind == graphTrack && q.XtkLim > 0 {
			see(-1.5 * q.XtkLim)
			see(1.5 * q.XtkLim)
		}
	}
	if kind == graphVertical {
		for _, l := range pr.Path {
			for _, q := range l {
				see(q[1])
			}
		}
		for _, f := range pr.Fixes {
			if f.MinFt > 0 {
				see(f.MinFt)
			}
			if f.MaxFt > 0 {
				see(f.MaxFt)
			}
		}
	} else {
		m := math.Max(math.Abs(lo), math.Abs(hi))
		lo, hi = -m, m
	}
	pad := math.Max((hi-lo)*0.08, 0.01)
	lo, hi = lo-pad, hi+pad
	X := func(d float64) int {
		return r.Max.X - int(math.Round((d-dMin)/math.Max(dMax-dMin, 0.1)*float64(r.Dx())))
	}
	Y := func(v float64) int { return r.Max.Y - int(math.Round((v-lo)/(hi-lo)*float64(r.Dy()))) }

	// the grid
	step := niceStep(hi-lo, 5)
	for v := math.Ceil(lo/step) * step; v <= hi; v += step {
		y := Y(v)
		c.Fill(image.Rect(r.Min.X, y, r.Max.X, y+1), ui.Line)
		t := fmt.Sprintf("%.0f", v)
		if kind == graphTrack {
			t = fmt.Sprintf("%.1f", math.Abs(v))
			if v := math.Round(v * 10); v > 0 {
				t += " R"
			} else if v < 0 {
				t += " L"
			} else {
				t = "0"
			}
		}
		c.TextR(r.Min.X-8, y-8, t, ui.Muted, gfx.UISmall)
	}
	step = niceStep(dMax-dMin, 7)
	for d := math.Ceil(dMin/step) * step; d <= dMax; d += step {
		c.Fill(image.Rect(X(d), r.Min.Y, X(d)+1, r.Max.Y), ui.Line)
		t := fmt.Sprintf("%g", math.Round(d*10)/10)
		if math.Abs(d) < step/2 {
			t = "0 NM"
		}
		c.TextC(X(d), r.Max.Y+6, t, ui.Muted, gfx.UISmall)
	}
	g := c.Sub(image.Rect(r.Min.X, r.Min.Y-22, r.Max.X+14, r.Max.Y+1))

	// the tolerance
	band := func(keep func(coach.ProfilePoint) bool, lim func(coach.ProfilePoint) (a, b float64)) {
		for _, run := range runsOf(pts, keep) {
			if len(run) < 2 {
				continue
			}
			var up, dn [][2]float64
			for _, q := range run {
				a, b := lim(q)
				up = append(up, [2]float64{float64(X(q.Dist)), float64(Y(b))})
				dn = append(dn, [2]float64{float64(X(q.Dist)), float64(Y(a))})
			}
			slices.Reverse(dn)
			g.FillPoly(append(up, dn...), bandCol)
		}
	}
	if kind == graphVertical {
		band(func(q coach.ProfilePoint) bool { return q.PathLim > 0 }, func(q coach.ProfilePoint) (float64, float64) {
			return q.PathFt - q.PathLim, q.PathFt + q.PathLim
		})
	} else {
		band(func(q coach.ProfilePoint) bool { return q.XtkLim > 0 }, func(q coach.ProfilePoint) (float64, float64) { return -q.XtkLim, q.XtkLim })
		dashLine(g, r.Min.X, Y(0), r.Max.X, Y(0), ui.Bus, 2)
	}
	// the fixes, their names kept apart
	last := math.MinInt / 2
	for _, f := range pr.Fixes {
		x := X(f.Dist)
		dashLine(g, x, r.Min.Y, x, r.Max.Y, ui.Edge, 1)
		w := gfx.TextW(f.Ident, gfx.UISmall)
		tx := x + 5
		if tx+w > r.Max.X+14 {
			tx = x - 5 - w
		}
		if tx > last {
			g.Text(tx, r.Min.Y-18, f.Ident, ui.Soft, gfx.UISmall)
			last = tx + w + 6
		}
		if kind == graphVertical { // what the plate asks there
			if f.MinFt > 0 {
				g.Fill(image.Rect(x-7, Y(f.MinFt), x+8, Y(f.MinFt)+2), ui.Bus)
			}
			if f.MaxFt > 0 && f.MaxFt != f.MinFt {
				g.Fill(image.Rect(x-7, Y(f.MaxFt), x+8, Y(f.MaxFt)+2), ui.Bus)
			}
		}
	}
	if kind == graphVertical {
		for _, l := range pr.Path {
			for i := 1; i < len(l); i++ {
				dashLine(g, X(l[i-1][0]), Y(l[i-1][1]), X(l[i][0]), Y(l[i][1]), ui.Bus, 2)
			}
		}
		line(g, runsOf(pts, func(q coach.ProfilePoint) bool { return q.FloorFt > 0 }), func(q coach.ProfilePoint) (int, int) { return X(q.Dist), Y(q.FloorFt) }, 1, ui.Urgent)
	}
	at := func(q coach.ProfilePoint) (int, int) { return X(q.Dist), Y(val(q)) }
	line(g, runsOf(pts, all), at, 2, ui.Text)
	outside(g, pts, at, kind)
	notes(g, pr, at, r)
}

// line joins the points of each run.
func line(c *gfx.Canvas, runs [][]coach.ProfilePoint, at func(coach.ProfilePoint) (int, int), w int, col color) {
	for _, run := range runs {
		x0, y0 := at(run[0])
		for _, q := range run[1:] {
			if x, y := at(q); abs(x-x0)+abs(y-y0) >= 2 {
				c.ThickLine(x0, y0, x, y, w, col)
				x0, y0 = x, y
			}
		}
	}
}

// outside marks where the flight was past its tolerance: in the vertical
// graph off the path or too low, else off the track.
func outside(c *gfx.Canvas, pts []coach.ProfilePoint, at func(coach.ProfilePoint) (int, int), kind graphKind) {
	marks := []struct {
		kind string
		col  color
	}{{coach.KindTrack, ui.Fault}}
	if kind == graphVertical {
		marks[0].kind = coach.KindPath
		marks = append(marks, struct {
			kind string
			col  color
		}{coach.KindMinimum, ui.Urgent})
	}
	for _, m := range marks {
		line(c, runsOf(pts, func(q coach.ProfilePoint) bool { return slices.Contains(q.Off, m.kind) }), at, 4, m.col)
	}
}

// notes puts the corrections' numbers by the flight, not on top of each
// other.
func notes(c *gfx.Canvas, pr *coach.Profile, at func(coach.ProfilePoint) (int, int), r image.Rectangle) {
	var put []image.Point
	for i, n := range pr.Notes {
		if n.I >= len(pr.Points) {
			continue
		}
		x, y := at(pr.Points[n.I])
		q := image.Pt(x, y-18)
		if q.Y < r.Min.Y+10 {
			q.Y = y + 18
		}
		for _, o := range put {
			if abs(o.X-q.X) < 19 && abs(o.Y-q.Y) < 19 {
				q.X = o.X + 20
			}
		}
		put = append(put, q)
		mark(c, q.X, q.Y, i+1)
	}
}

// drawPlan draws the plate and the flight from above, north up.
func drawPlan(c *gfx.Canvas, r image.Rectangle, pr *coach.Profile) {
	c.FillRound(r, 6, ui.Row)
	g := c.Sub(r)
	x0, x1, y0, y1 := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	see := func(x, y float64) {
		x0, x1, y0, y1 = math.Min(x0, x), math.Max(x1, x), math.Min(y0, y), math.Max(y1, y)
	}
	for _, f := range pr.Fixes {
		see(f.X, f.Y)
	}
	far := pr.Fixes[0].Dist + 10
	for _, q := range pr.Points {
		if q.Dist <= far {
			see(q.X, q.Y)
		}
	}
	scale := math.Min(float64(r.Dx()-120)/math.Max(x1-x0, 0.5), float64(r.Dy()-60)/math.Max(y1-y0, 0.5))
	cx, cy := (r.Min.X+r.Max.X)/2, (r.Min.Y+r.Max.Y)/2
	P := func(x, y float64) (int, int) {
		return cx + int(math.Round((x-(x0+x1)/2)*scale)), cy - int(math.Round((y-(y0+y1)/2)*scale))
	}
	for i, f := range pr.Fixes {
		if i == 0 {
			continue
		}
		ax, ay := P(pr.Fixes[i-1].X, pr.Fixes[i-1].Y)
		bx, by := P(f.X, f.Y)
		dashLine(g, ax, ay, bx, by, ui.Bus, 2)
	}
	at := func(q coach.ProfilePoint) (int, int) { return P(q.X, q.Y) }
	line(g, runsOf(pr.Points, all), at, 2, ui.Text)
	outside(g, pr.Points, at, graphPlan)
	for _, f := range pr.Fixes {
		x, y := P(f.X, f.Y)
		g.Disc(x, y, 4, ui.Bus)
		g.Text(x+9, y-8, f.Ident, ui.Soft, gfx.UISmall)
	}
	notes(g, pr, at, r)
	// the scale
	nm := niceStep(float64(r.Dx())/scale, 5)
	w := int(nm * scale)
	by := r.Max.Y - 14
	g.Fill(image.Rect(r.Max.X-14-w, by, r.Max.X-14, by+2), ui.Muted)
	g.TextR(r.Max.X-14, by-20, fmt.Sprintf("%g NM, north up", nm), ui.Muted, gfx.UISmall)
}
