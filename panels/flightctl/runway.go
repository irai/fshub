package flightctl

import (
	"image"
	"image/color"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/garmin/efis"
	"github.com/irai/fshub/panels/navbus"
)

// The runways. A runway a few miles away is only some pixels wide and its
// painted number can't be read, so a sign at the landing end gives it.
// Closer in, the threshold, the number, approach lights and a PAPI show. The
// lights are the same at every runway long enough to have them: the
// navigation data does not say what a runway really has.
const (
	runwayPieceNM = 0.033 // 200 ft: a dash of the centre line, and the gap after it
	runwayFarNM   = 10.0  // the runways show this close
	runwayMarkNM  = 6.0   // the edges and the centre line
	runwayPaintNM = 1.5   // the threshold and the number
	runwayMinPx   = 5.0   // a runway far away is drawn at least this wide
	lightsNM      = 6.0
	lightsMinFt   = 4000.0 // a shorter runway has no approach lights
	papiDeg       = 3.0
	ftNM          = metresNM * ftPerM
)

var (
	runwayCol  = rgba(0x4a4e54)
	runwayMark = rgba(0xf0f0ec)
	lightCol   = rgba(0xfffbe0)
	papiRed    = rgba(0xff3020)
)

// end is a runway seen from one of its ends: where it starts, and the true
// course from there to the other end.
type end struct {
	name string // "16R"
	thr  geo.LatLon
	crs  float64
}

// at is the point ft along the runway from the threshold and right ft to
// the right of the centre line.
func (e end) at(ft, right float64) geo.LatLon {
	return geo.Destination(geo.Destination(e.thr, e.crs, ft/ftNM), e.crs+90, right/ftNM)
}

// strip is one runway.
type strip struct {
	ends         [2]end
	longFt, half float64 // the length, and half the width, feet
	airport      string
}

// strips are an airport's runways. They lie between the thresholds the
// gateway gives (thr, "RW16R"). A runway it has none for is drawn through
// the airport's reference point along the heading its name gives.
func strips(w *navdb.Waypoint, thr map[string]geo.LatLon) []strip {
	mv := w.MagVar
	if math.IsNaN(mv) {
		mv = 0
	}
	var out []strip
	done := map[string]bool{}
	add := func(na, nb string, a, b geo.LatLon, widthFt int) {
		long := geo.Distance(a, b) * ftNM
		if widthFt <= 0 { // the simulator's data has no width
			widthFt = 100
			if long > 6500 {
				widthFt = 150
			}
		}
		crs := geo.Bearing(a, b)
		out = append(out, strip{[2]end{{na, a, crs}, {nb, b, geo.Bearing(b, a)}}, long, float64(max(widthFt, 75)) / 2, w.Ident})
		done[na], done[nb] = true, true
	}
	for _, r := range w.Runways {
		na, nb, _ := strings.Cut(r.Name, "/")
		na, nb = strings.TrimSpace(na), strings.TrimSpace(nb)
		if nb == "" {
			nb = otherEnd(na)
		}
		a, okA := thr["RW"+na]
		b, okB := thr["RW"+nb]
		if !okA || !okB || geo.Distance(a, b) < 0.1 {
			hdg, ok := efis.RunwayHeading(r.Name)
			if !ok || r.LengthFt <= 0 {
				continue
			}
			half := float64(r.LengthFt) / 2 / ftNM
			a, b = geo.Destination(w.Pos, hdg+mv+180, half), geo.Destination(w.Pos, hdg+mv, half)
		}
		add(na, nb, a, b, r.WidthFt)
	}
	names := make([]string, 0, len(thr))
	for n := range thr {
		names = append(names, strings.TrimPrefix(n, "RW"))
	}
	sort.Strings(names)
	for _, na := range names {
		nb := otherEnd(na)
		if b, ok := thr["RW"+nb]; ok && !done[na] && !done[nb] && geo.Distance(thr["RW"+na], b) >= 0.1 {
			add(na, nb, thr["RW"+na], b, 0)
		}
	}
	return out
}

// otherEnd is the name of the same runway the other way: "34L" of "16R".
func otherEnd(n string) string {
	num := strings.TrimRight(n, "LRCTW")
	v, err := strconv.Atoi(num)
	if err != nil || v < 1 || v > 36 {
		return ""
	}
	s := strconv.Itoa((v+17)%36 + 1)
	if len(s) < 2 {
		s = "0" + s
	}
	switch side := n[len(num):]; side {
	case "L":
		return s + "R"
	case "R":
		return s + "L"
	default:
		return s + side
	}
}

// runwaysNear are the runways within runwayFarNM. It asks the gateway for
// the thresholds of an airport the first time it is near.
func (p *Panel) runwaysNear(here geo.LatLon, db *navdb.DB) (out []strip) {
	if db == nil {
		return nil
	}
	procs := p.thresholds()
	for _, w := range db.InBox(here, runwayFarNM) {
		if w.Kind != navdb.Airport || geo.Distance(here, w.Pos) > runwayFarNM {
			continue
		}
		var thr map[string]geo.LatLon
		if navdb.FetchableIdent(w.Ident) {
			if ap, ok := procs.Known(w.Ident); ok && ap != nil {
				thr = ap.Runways
			}
		}
		out = append(out, strips(w, thr)...)
	}
	return out
}

// thresholds is where the runway thresholds come from: the gateway while its
// sim panel has airport records, else this host's procedure file. A gateway
// without them is not asked, as each try would fail and be logged.
func (p *Panel) thresholds() *navdb.ProcDB {
	p.mu.Lock()
	port, procs := p.port, p.procs
	p.mu.Unlock()
	if port != nil {
		for _, s := range port.Directory().ByRole("sim") {
			if s.Desc != nil && s.Desc.HasCap(navbus.CapProcs) {
				return procs
			}
		}
	}
	if p.env == nil {
		return nil
	}
	return p.env.CIFP
}

// drawStrip draws a runway on the ground, in pieces, so the rest of it still
// shows when a part is behind the camera.
func drawStrip(c *gfx.Canvas, v efis.SVT, hills *ridges, r strip) {
	near := math.Min(geo.Distance(v.Here, r.ends[0].thr), geo.Distance(v.Here, r.ends[1].thr))
	n := max(1, round(r.longFt/ftNM/runwayPieceNM))
	if near > runwayMarkNM {
		n = min(n, 8)
	}
	e := r.ends[0]
	var last [3]spot // left edge, middle, right edge
	for i := 0; i <= n; i++ {
		ft := r.longFt * float64(i) / float64(n)
		m := look(v, hills, e.at(ft, 0))
		half := math.Max(r.half, m.nm*ftNM*math.Tan(runwayMinPx/2/v.PxPerDeg*math.Pi/180))
		at := [3]spot{look(v, hills, e.at(ft, -half)), m, look(v, hills, e.at(ft, half))}
		if i > 0 && at[0].ok && at[2].ok && last[0].ok && last[2].ok {
			c.FillPoly([][2]float64{{last[0].x, last[0].y}, {last[2].x, last[2].y}, {at[2].x, at[2].y}, {at[0].x, at[0].y}}, runwayCol)
			if d := at[1].nm; d < runwayMarkNM {
				a, wide := 1-d/runwayMarkNM, clamp(0.8/d, 0.7, 3)
				for _, k := range []int{0, 2} {
					softLine(c, last[k].x, last[k].y, at[k].x, at[k].y, wide, runwayMark, a)
				}
				if i%2 == 0 && last[1].ok && at[1].ok {
					softLine(c, last[1].x, last[1].y, at[1].x, at[1].y, wide, runwayMark, a)
				}
				if i == 1 {
					softLine(c, last[0].x, last[0].y, last[2].x, last[2].y, wide, runwayMark, a)
				}
				if i == n {
					softLine(c, at[0].x, at[0].y, at[2].x, at[2].y, wide, runwayMark, a)
				}
			}
		}
		last = at
	}
	if near < runwayPaintNM {
		for _, e := range r.ends {
			paintEnd(c, v, hills, e, r.half)
		}
	}
}

// strokes are the characters of a runway's name as lines, x to the right and
// y up, 0 to 1.
var strokes = map[rune][][2]float64{
	'0': {{0, 0}, {0, 1}, {1, 1}, {1, 0}, {0, 0}},
	'1': {{.5, 0}, {.5, 1}},
	'2': {{0, 1}, {1, 1}, {1, .5}, {0, .5}, {0, 0}, {1, 0}},
	'3': {{0, 1}, {1, 1}, {1, .5}, {.3, .5}, {1, .5}, {1, 0}, {0, 0}},
	'4': {{0, 1}, {0, .45}, {1, .45}, {1, 1}, {1, 0}},
	'5': {{1, 1}, {0, 1}, {0, .5}, {1, .5}, {1, 0}, {0, 0}},
	'6': {{1, 1}, {0, 1}, {0, 0}, {1, 0}, {1, .5}, {0, .5}},
	'7': {{0, 1}, {1, 1}, {.4, 0}},
	'8': {{0, .5}, {0, 1}, {1, 1}, {1, 0}, {0, 0}, {0, .5}, {1, .5}},
	'9': {{1, .5}, {0, .5}, {0, 1}, {1, 1}, {1, 0}, {0, 0}},
	'L': {{0, 1}, {0, 0}, {1, 0}},
	'R': {{0, 0}, {0, 1}, {1, 1}, {1, .5}, {0, .5}, {1, 0}},
	'C': {{1, 1}, {0, 1}, {0, 0}, {1, 0}},
}

// paintEnd paints the threshold bars and the runway's name. The name is
// about twice as long as a real one, to be read from further away.
func paintEnd(c *gfx.Canvas, v efis.SVT, hills *ridges, e end, half float64) {
	quad := func(a, b, d, f geo.LatLon) {
		var pts [][2]float64
		for _, p := range []geo.LatLon{a, b, d, f} {
			s := look(v, hills, p)
			if !s.ok || s.nm < 0.01 {
				return
			}
			pts = append(pts, [2]float64{s.x, s.y})
		}
		c.FillPoly(pts, runwayMark)
	}
	bar := half * 0.09
	for i := -4; i <= 4; i++ {
		if i != 0 {
			x := float64(i) * half * 0.2
			quad(e.at(20, x-bar), e.at(20, x+bar), e.at(150, x+bar), e.at(150, x-bar))
		}
	}
	const tall, gap = 130.0, 40.0
	num := strings.TrimRight(e.name, "LRCTW")
	y := 150 + gap
	for _, row := range []string{e.name[len(num):], num} { // the letter comes first
		if row == "" {
			continue
		}
		wide, thick := half*0.5, half*0.08
		x := -(float64(len(row))*wide + float64(len(row)-1)*wide*0.5) / 2
		for _, ch := range row {
			pts := strokes[ch]
			for i := 1; i < len(pts); i++ {
				x0, y0, x1, y1 := x+pts[i-1][0]*wide, y+pts[i-1][1]*tall, x+pts[i][0]*wide, y+pts[i][1]*tall
				if math.Abs(y1-y0) > 1 { // up the runway: as wide as thick
					quad(e.at(y0, x0-thick), e.at(y0, x0+thick), e.at(y1, x1+thick), e.at(y1, x1-thick))
				} else { // across: longer, as it is seen at a flat angle
					quad(e.at(y0-10, x0-thick), e.at(y0-10, x1+thick), e.at(y0+10, x1+thick), e.at(y0+10, x0-thick))
				}
			}
			x += wide * 1.5
		}
		y += tall + gap
	}
}

// landing is the end of a runway the aircraft would land on: the one whose
// course is nearer to its heading. off is how far the aircraft is from the
// extended centre line, seen from the threshold, degrees.
func (r strip) landing(here geo.LatLon, hdg float64) (e end, off float64) {
	e = r.ends[0]
	if math.Abs(geo.Norm180(e.crs-hdg)) > 90 {
		e = r.ends[1]
	}
	return e, math.Abs(geo.Norm180(geo.Bearing(here, e.thr) - e.crs))
}

// drawLights draws the approach lights and the PAPI of the end the aircraft
// comes to. They show further through the haze than the ground does.
func drawLights(c *gfx.Canvas, v efis.SVT, hills *ridges, f fog, pl place, r strip) {
	e, off := r.landing(v.Here, v.HeadingTrue)
	d := geo.Distance(v.Here, e.thr)
	if r.longFt < lightsMinFt || off > 45 || d > lightsNM {
		return
	}
	light := func(ft, right float64, col color.RGBA) {
		s := look(v, hills, e.at(ft, right))
		a := (1 - f.hides(0.7*s.nm)) * (1 - 0.5*s.nm/lightsNM)
		if !s.ok || s.nm < 0.02 || a < 0.05 {
			return
		}
		w := clamp(0.9/s.nm, 1.3, 3.5)
		softLine(c, s.x-w/2, s.y, s.x+w/2, s.y, w, col, a)
	}
	for ft := 200.0; ft <= 2400; ft += 200 {
		light(-ft, 0, lightCol)
	}
	for x := -60.0; x <= 60; x += 20 {
		light(-1000, x, lightCol)
	}
	// the PAPI, left of the runway 1000 ft in: a light is red when the
	// aircraft is under its angle
	at := e.at(1000, -r.half-60)
	if ft, ok := v.Terrain(at); ok {
		angle := math.Atan2(pl.altFt-ft, geo.Distance(pl.pos, at)*ftNM) * 180 / math.Pi
		for i := range 4 {
			col := lightCol
			if angle < papiDeg+[]float64{0.5, 0.17, -0.17, -0.5}[3-i] {
				col = papiRed
			}
			light(1000, -r.half-60-float64(3-i)*30, col)
		}
	}
}

// drawSigns puts a sign with the name of the end the aircraft would land on at
// that end of each runway, the end where it touches down. The runway it is
// lined up with best is white. A sign that would cover another is left out, so
// of parallel runways far away only the one ahead has a sign.
func drawSigns(c *gfx.Canvas, v efis.SVT, hills *ridges, f fog, rs []strip) {
	type sign struct {
		name   string
		s, far spot
		off    float64
	}
	var l []sign
	for _, r := range rs {
		e, off := r.landing(v.Here, v.HeadingTrue)
		s := look(v, hills, e.thr)
		if e.name != "" && s.ok && s.nm > 0.15 && s.nm < runwayFarNM && f.hides(s.nm) < 0.8 {
			// how the runway runs in the picture, from a part near its start
			l = append(l, sign{e.name, s, look(v, hills, e.at(r.longFt/4, 0)), off})
		}
	}
	sort.SliceStable(l, func(i, j int) bool { return l[i].off < l[j].off })
	var used []image.Rectangle
next:
	for i, g := range l {
		x, y := round(g.s.x), round(g.s.y)
		w := gfx.TextW(g.name, gfx.UIBold) + 10
		r, post := signBox(x, y, w, g.s, g.far)
		for _, u := range used {
			if r.Overlaps(u) {
				continue next
			}
		}
		used = append(used, r)
		back, txt := boxBg, textCol
		if i == 0 && g.off < 30 {
			back, txt = textCol, panelBg
		}
		c.Fill(post, back)
		c.FillRound(r, 4, back)
		c.TextC(r.Min.X+w/2, mid(r, gfx.UIBold), g.name, txt, gfx.UIBold)
	}
}

// signBox is where the sign of a runway that starts at x, y goes, and the
// post that joins them. The sign must not cover the runway. Over a runway that
// runs across the picture it stands on a post. One that runs up the picture
// has it beside its start, on the side the runway leans away from.
func signBox(x, y, w int, start, on spot) (box, post image.Rectangle) {
	const tall, high, aside = 18, 12, 22
	dx, dy := on.x-start.x, start.y-on.y
	if !on.ok || dy < math.Abs(dx)/2 {
		return image.Rect(x-w/2, y-high-tall, x-w/2+w, y-high), image.Rect(x, y-high, x+1, y)
	}
	if dx > 0 {
		return image.Rect(x-aside-w, y-tall/2, x-aside, y+tall/2), image.Rect(x-aside, y, x, y+1)
	}
	return image.Rect(x+aside, y-tall/2, x+aside+w, y+tall/2), image.Rect(x, y, x+aside, y+1)
}
