// Package relief draws terrain for every unit's displays: the maps'
// topographic and relative terrain shading (Map.Draw) and the synthetic
// vision view on an attitude display (View.Draw). The GNS, GTN, GDU 1210
// and GI 275 all draw terrain through it, so it looks the same on each.
//
// A map is drawn smoothly, not in blocks. Heights are looked up on a grid
// a few pixels apart and interpolated at every screen pixel, so the shading
// follows the ground and colour bands have smooth edges. Each band edge is
// anti-aliased: a pixel on an edge takes both colours in proportion. The
// ground is lit from the top left of the screen (hill shading), so ridges
// and valleys show inside a band as on a printed chart.
package relief

import (
	"image"
	"image/color"
	"math"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/terrain"
)

// Elev is the terrain height at a point in feet MSL, or false where there
// is no data. terrain.DB.Sampler gives one.
type Elev func(geo.LatLon) (float64, bool)

// Colour is the colour of terrain at a height in feet MSL. A colour with
// alpha 0 leaves the pixel as it is (the map's background shows); any
// other colour must be opaque.
type Colour func(ft float64) color.RGBA

// Relative is the terrain display's colouring (terrain.RelativeTo): hazard
// for terrain above or within 100 ft below the aircraft at altFt, near
// within 1000 ft below, and low beneath that. Pass a zero low to leave
// low terrain undrawn.
func Relative(altFt float64, hazard, near, low color.RGBA) Colour {
	return func(ft float64) color.RGBA {
		switch terrain.RelativeTo(ft, altFt) {
		case terrain.Hazard:
			return hazard
		case terrain.Near:
			return near
		}
		return low
	}
}

// Hill shading strengths for Map.Relief.
const (
	ReliefTopo     = 1.0  // topographic maps
	ReliefRelative = 0.45 // terrain displays: the colour bands stay clear
)

// Map is a map's projection for terrain shading: the aircraft (or the map
// centre) at X, Y in logical pixels, the true bearing Up at the top,
// PxPerNM.
type Map struct {
	Here    geo.LatLon
	X, Y    float64
	Up      float64
	PxPerNM float64
	// In reports whether a logical point is on the map (a round map, an
	// arc view); nil: all of the rectangle drawn.
	In func(x, y float64) bool
	// Relief is the hill shading strength, 0 for none (ReliefTopo,
	// ReliefRelative).
	Relief float64
	// Peak, when set, is used in place of the height when grid points
	// are more than PeakNM apart, so a peak between them still shows:
	// terrain.DB.MaxNear.
	Peak Elev
	// Conservative, for terrain displays, gives each grid point the
	// highest of the points round it before the heights are mixed
	// between them, so terrain is never drawn lower than the grid saw it:
	// a peak shows over the grid cells round it instead of being smoothed
	// away. The colour edges move out by up to a cell.
	Conservative bool
	// Sea, when its alpha is not 0, is the colour of water, and the Colour
	// drawn with is asked about land only. The shore is then drawn from points
	// at fixed places on the earth (shore), so it keeps its shape as the map
	// moves and turns.
	Sea color.RGBA
}

// PeakNM is the grid spacing beyond which Map.Peak is used: about the
// size of the terrain database's coarse cells.
const PeakNM = 0.25

const (
	ftPerNM = 6076.12
	// dataNM is about the spacing of SRTM3 samples: the grid is no finer.
	dataNM = 0.05
)

// gridPx is the grid spacing in logical pixels at a scale: as fine as the
// data at short range, and never more than a few pixels.
func gridPx(pxPerNM float64) int {
	return int(math.Max(3, math.Min(6, math.Ceil(dataNM*pxPerNM))))
}

// supersampleNM is the grid spacing beyond which each grid point is the
// mean of four heights round it: a single height then stands for ground
// many samples wide, and neighbouring points jump about (aliasing), which
// hill shading makes stand out as speckle.
const supersampleNM = 2 * dataNM

// exaggeration is the hill shading's vertical scale. The grid smooths
// slopes more at long range, where a pixel is wide, so it grows with the
// size of a pixel.
func exaggeration(nmPerPx float64) float64 {
	return math.Max(2, math.Min(14, 3.5*math.Sqrt(nmPerPx/0.03)))
}

// Draw shades r of the canvas with terrain coloured by col. A display
// drawing every frame draws through a Cache instead.
func (m Map) Draw(c *gfx.Canvas, r image.Rectangle, elev Elev, col Colour) {
	if elev == nil || col == nil || m.PxPerNM <= 0 {
		return
	}
	r = r.Intersect(c.Bounds())
	if r.Empty() {
		return
	}
	g := gridPx(m.PxPerNM)
	gNM := float64(g) / m.PxPerNM
	nx, ny := (r.Dx()+g-1)/g+3, (r.Dy()+g-1)/g+3 // a node beyond each edge
	at := m.positions(r, g, nx, ny)
	sample, peak := elev, m.Peak != nil && gNM > PeakNM
	if peak {
		sample = m.Peak
	}
	// with points far apart, each is the mean of four heights round it (on
	// a conservative map the highest)
	var dLat, dLon float64
	if gNM > supersampleNM && !peak {
		dLat = gNM / 4 / 60
		dLon = dLat * geo.LonPerNM(m.Here.Lat) * 60
	}
	h := make([]float32, nx*ny)
	nan := float32(math.NaN())
	seen := false
	for j := 0; j < ny; j++ {
		y := float64(r.Min.Y + (j-1)*g)
		for i := 0; i < nx; i++ {
			x := float64(r.Min.X + (i-1)*g)
			if m.In != nil && !m.near(x, y, float64(g)) {
				h[j*nx+i] = nan // no pixel on the map reads it
				continue
			}
			p := at(i, j)
			var v float64
			ok := false
			if dLat == 0 {
				v, ok = sample(p)
			} else {
				n := 0
				top := math.Inf(-1)
				for _, o := range [4][2]float64{{-1, -1}, {1, -1}, {-1, 1}, {1, 1}} {
					if s, sok := sample(geo.LatLon{Lat: p.Lat + o[0]*dLat, Lon: p.Lon + o[1]*dLon}); sok {
						v += s
						top = math.Max(top, s)
						n++
					}
				}
				v, ok = v/float64(max(n, 1)), n > 0
				if m.Conservative {
					v = top
				}
			}
			if !ok {
				h[j*nx+i] = nan
				continue
			}
			if m.Sea.A != 0 {
				v = math.Max(v, 0) // the sea is level: its bed lights no slopes
			}
			h[j*nx+i] = float32(v)
			seen = true
		}
	}
	if !seen {
		return
	}
	if m.Conservative {
		h = dilate(h, nx, ny)
	}
	// per node: the hill shade and the height change per pixel
	shade := make([]float32, nx*ny)
	grad := make([]float32, nx*ny)
	gFt := gNM * ftPerNM
	e := exaggeration(gNM / float64(g))
	lo, hi := math.Inf(1), math.Inf(-1)
	// light from the top left, 45° up: (-1, -1, √2)/2 with y down
	for j := 0; j < ny; j++ {
		for i := 0; i < nx; i++ {
			k := j*nx + i
			if h[k] != h[k] {
				continue
			}
			dx := diff(h, k, i, nx, 1)
			dy := diff(h, k, j, ny, nx)
			grad[k] = float32(math.Hypot(dx, dy) / float64(g))
			sx, sy := dx/gFt*e, dy/gFt*e
			l := (sx + sy + math.Sqrt2) / (2 * math.Sqrt(sx*sx+sy*sy+1)) / (math.Sqrt2 / 2)
			shade[k] = float32(math.Max(0.35, math.Min(1.45, 1+m.Relief*(l-1))))
			lo = math.Min(lo, float64(h[k])-float64(grad[k]))
			hi = math.Max(hi, float64(h[k])+float64(grad[k]))
		}
	}
	var sea *shore
	if m.Sea.A != 0 {
		lo = math.Max(lo, 1) // land only
		hi = math.Max(hi, lo)
		if lo < shoreFt {
			sea = m.newShore(elev, h, nx, ny, at, gNM, inv0(c.S))
		}
	}
	lut := newTable(col, lo, hi)

	s := c.S
	pr := image.Rect(r.Min.X*s, r.Min.Y*s, r.Max.X*s, r.Max.Y*s).Intersect(c.Img.Rect)
	inv := 1 / float64(s)
	ig := 1 / float64(g)
	pix := c.Img.Pix
	// along a row, each column of grid points is mixed once for the row,
	// and the pixels between two columns step from one to the other
	// ch, cs: height and shade; cv: the height change down the cell
	ch, cs, cv := make([]float32, nx), make([]float32, nx), make([]float32, nx)
	cell := g * s             // pixels per grid cell
	x0 := (r.Min.X - g) * s   // the pixel of grid column 0
	step := 1 / float32(cell) // wx per pixel
	ginv := float32(inv)      // per pixel, from per logical pixel
	for py := pr.Min.Y; py < pr.Max.Y; py++ {
		fy := (float64(py) + 0.5) * inv
		ty := (fy-float64(r.Min.Y))*ig + 1
		j := int(ty)
		wy := float32(ty - float64(j))
		for i := 0; i < nx; i++ {
			a, b := j*nx+i, (j+1)*nx+i
			ch[i] = h[a] + (h[b]-h[a])*wy // NaN when either is
			cs[i] = shade[a] + (shade[b]-shade[a])*wy
			cv[i] = h[b] - h[a]
		}
		if sea != nil {
			sea.row(j, wy)
		}
		o := c.Img.PixOffset(pr.Min.X, py)
		for px := pr.Min.X; px < pr.Max.X; {
			i := (px - x0) / cell
			end := min(pr.Max.X, x0+(i+1)*cell)
			fast := ch[i] == ch[i] && ch[i+1] == ch[i+1]
			wx := (float32(px-x0-i*cell) + 0.5) * step
			hv, dh := ch[i]+(ch[i+1]-ch[i])*wx, (ch[i+1]-ch[i])*step
			sv, ds := cs[i]+(cs[i+1]-cs[i])*wx, (cs[i+1]-cs[i])*step
			// the height change across a pixel, for the colour edges: along the
			// row, and down it as the cell's two sides mix
			vv, dv := (cv[i]+(cv[i+1]-cv[i])*wx)*step, (cv[i+1]-cv[i])*step*step
			adh := abs32(dh)
			for ; px < end; px, o, wx, hv, sv, vv = px+1, o+4, wx+step, hv+dh, sv+ds, vv+dv {
				if m.In != nil && !m.In((float64(px)+0.5)*inv, fy) {
					continue
				}
				ph, ps, pg := hv, sv, adh+abs32(vv)
				if !fast {
					var ok bool
					if ph, ps, pg, ok = bilerp(h, shade, grad, j*nx+i, nx, wx, wy); !ok {
						continue
					}
					pg *= ginv
				}
				land := float32(1)
				if sea != nil {
					if land = sea.land(i, wx); land <= 0 {
						pix[o], pix[o+1], pix[o+2], pix[o+3] = m.Sea.R, m.Sea.G, m.Sea.B, 0xff
						continue
					}
				}
				p := lut.at(ph, pg)
				if p.A == 0 {
					continue
				}
				if ph > 0 || m.Sea.A != 0 { // water is flat, whatever the sea bed is like
					p = lit(p, ps)
				}
				if land < 1 { // the pixel the shore crosses
					p = Lerp(m.Sea, p, float64(land))
				}
				if p.A == 0xff {
					pix[o], pix[o+1], pix[o+2], pix[o+3] = p.R, p.G, p.B, 0xff
					continue
				}
				a := 255 - uint32(p.A)
				pix[o] = p.R + uint8(uint32(pix[o])*a/255)
				pix[o+1] = p.G + uint8(uint32(pix[o+1])*a/255)
				pix[o+2] = p.B + uint8(uint32(pix[o+2])*a/255)
				pix[o+3] = p.A + uint8(uint32(pix[o+3])*a/255)
			}
		}
	}
}

// abs32 is |x|.
func abs32(x float32) float32 { return math.Float32frombits(math.Float32bits(x) &^ (1 << 31)) }

// latticeNodes is how many grid points apart the positions are worked out
// exactly; the points between take their position from the four around
// them. Exact positions cost more than the drawing, and over a few grid
// points the ground is flat enough to interpolate.
const latticeNodes = 8

// positions returns the position of grid point (i, j) of an nx x ny grid
// g pixels apart over r, the point (1, 1) on r's corner.
func (m Map) positions(r image.Rectangle, g, nx, ny int) func(i, j int) geo.LatLon {
	lx, ly := (nx+latticeNodes-2)/latticeNodes+1, (ny+latticeNodes-2)/latticeNodes+1
	lat := make([]float64, lx*ly)
	lon := make([]float64, lx*ly) // unwrapped from the aircraft's
	// exact positions (Destination), not geo.Local's flat chart: the chart
	// bends with direction, and mixing between its points leaves creases
	// that the hill shading shows as a faint square lattice
	for J := 0; J < ly; J++ {
		u := (m.Y - float64(r.Min.Y+(J*latticeNodes-1)*g)) / m.PxPerNM
		for I := 0; I < lx; I++ {
			rt := (float64(r.Min.X+(I*latticeNodes-1)*g) - m.X) / m.PxPerNM
			p := geo.Destination(m.Here, m.Up+geo.Deg(math.Atan2(rt, u)), math.Hypot(rt, u))
			lat[J*lx+I] = p.Lat
			lon[J*lx+I] = m.Here.Lon + geo.Norm180(p.Lon-m.Here.Lon)
		}
	}
	const inv = 1.0 / latticeNodes
	return func(i, j int) geo.LatLon {
		I, J := i/latticeNodes, j/latticeNodes
		fx, fy := float64(i%latticeNodes)*inv, float64(j%latticeNodes)*inv
		if I >= lx-1 {
			I, fx = lx-2, fx+1
		}
		if J >= ly-1 {
			J, fy = ly-2, fy+1
		}
		k := J*lx + I
		w0, w1, w2, w3 := (1-fx)*(1-fy), fx*(1-fy), (1-fx)*fy, fx*fy
		p := geo.LatLon{
			Lat: lat[k]*w0 + lat[k+1]*w1 + lat[k+lx]*w2 + lat[k+lx+1]*w3,
			Lon: lon[k]*w0 + lon[k+1]*w1 + lon[k+lx]*w2 + lon[k+lx+1]*w3,
		}
		if p.Lon > 180 || p.Lon <= -180 {
			p.Lon = geo.Norm180(p.Lon)
		}
		return p
	}
}

// dilate returns the grid with each point the highest of itself and the
// eight round it that have data. A point with no data stays without.
func dilate(h []float32, nx, ny int) []float32 {
	out := make([]float32, len(h))
	for j := 0; j < ny; j++ {
		for i := 0; i < nx; i++ {
			k := j*nx + i
			v := h[k]
			if v != v {
				out[k] = v
				continue
			}
			for dj := max(j-1, 0); dj <= min(j+1, ny-1); dj++ {
				for di := max(i-1, 0); di <= min(i+1, nx-1); di++ {
					if w := h[dj*nx+di]; w > v {
						v = w
					}
				}
			}
			out[k] = v
		}
	}
	return out
}

// near reports whether a grid point at x, y is within g of the map (In):
// whether a pixel on the map reads it.
func (m Map) near(x, y, g float64) bool {
	return m.In(x, y) || m.In(x-g, y-g) || m.In(x+g, y-g) || m.In(x-g, y+g) || m.In(x+g, y+g)
}

// diff is the central difference of heights at node k along one axis (n
// nodes, step apart in the slice), one-sided at an edge or beside a node
// with no data, 0 when there is neither.
func diff(h []float32, k, idx, n, step int) float64 {
	var a, b float32
	var ok0, ok1 bool
	if idx > 0 {
		a = h[k-step]
		ok0 = a == a
	}
	if idx < n-1 {
		b = h[k+step]
		ok1 = b == b
	}
	switch {
	case ok0 && ok1:
		return float64(b-a) / 2
	case ok1:
		return float64(b - h[k])
	case ok0:
		return float64(h[k] - a)
	}
	return 0
}

// bilerp interpolates height, shade and gradient between the four nodes
// from k, taking only the nodes with data.
func bilerp(h, shade, grad []float32, k, nx int, wx, wy float32) (float32, float32, float32, bool) {
	k1, k2, k3 := k+1, k+nx, k+nx+1
	h0, h1, h2, h3 := h[k], h[k1], h[k2], h[k3]
	w0, w1, w2, w3 := (1-wx)*(1-wy), wx*(1-wy), (1-wx)*wy, wx*wy
	if h0 == h0 && h1 == h1 && h2 == h2 && h3 == h3 {
		return h0*w0 + h1*w1 + h2*w2 + h3*w3,
			shade[k]*w0 + shade[k1]*w1 + shade[k2]*w2 + shade[k3]*w3,
			grad[k]*w0 + grad[k1]*w1 + grad[k2]*w2 + grad[k3]*w3, true
	}
	var sh, ss, sg, sw float32
	for _, n := range [4]struct {
		k int
		w float32
	}{{k, w0}, {k1, w1}, {k2, w2}, {k3, w3}} {
		if v := h[n.k]; v == v {
			sh += v * n.w
			ss += shade[n.k] * n.w
			sg += grad[n.k] * n.w
			sw += n.w
		}
	}
	// a pixel goes with its nearest nodes: one beside a node with no data
	// is drawn only when that node is the further away
	if sw < 0.5 {
		return 0, 0, 0, false
	}
	return sh / sw, ss / sw, sg / sw, true
}

// table is a Colour looked up in steps of a few feet over the heights of
// one frame: the colour of every pixel is read from it, often four times.
type table struct {
	lo, inv float32 // the first height, steps per foot
	c       []color.RGBA
}

// tableSteps bounds a table's size; tableFt is its finest step.
const (
	tableSteps = 8192
	tableFt    = 2.0
)

func newTable(col Colour, lo, hi float64) table {
	step := math.Max(tableFt, (hi-lo)/tableSteps)
	n := int((hi-lo)/step) + 2
	t := table{lo: float32(lo), inv: float32(1 / step), c: make([]color.RGBA, n)}
	for i := range t.c {
		t.c[i] = col(lo + float64(i)*step)
	}
	return t
}

func (t table) col(ft float32) color.RGBA {
	i := int((ft-t.lo)*t.inv + 0.5)
	return t.c[max(0, min(len(t.c)-1, i))]
}

// at is the colour of a pixel of height ft whose height changes by dft
// across it: where a band edge crosses the pixel it is a mix of the
// colours either side, premultiplied.
func (t table) at(ft, dft float32) color.RGBA {
	if dft < 1 {
		return t.col(ft)
	}
	lo, hi := t.col(ft-dft/2), t.col(ft+dft/2)
	if close(lo, hi) {
		return lo
	}
	var r, g, b, a uint32
	for _, f := range [4]float32{-0.375, -0.125, 0.125, 0.375} {
		p := t.col(ft + f*dft)
		if p.A == 0 {
			continue
		}
		r, g, b, a = r+uint32(p.R), g+uint32(p.G), b+uint32(p.B), a+255
	}
	return color.RGBA{uint8(r / 4), uint8(g / 4), uint8(b / 4), uint8(a / 4)}
}

// close reports whether two colours are near enough not to need mixing: a
// smooth ramp, not a band edge.
func close(a, b color.RGBA) bool {
	d := func(x, y uint8) bool { return int(x)-int(y) < 6 && int(y)-int(x) < 6 }
	return a.A == b.A && d(a.R, b.R) && d(a.G, b.G) && d(a.B, b.B)
}

// lit is p (premultiplied) lit by the hill shade k.
func lit(p color.RGBA, k float32) color.RGBA {
	f := uint32(k * 256)
	if f == 256 {
		return p
	}
	a := uint32(p.A)
	m := func(v uint8) uint8 { return uint8(min(a, uint32(v)*f>>8)) }
	return color.RGBA{m(p.R), m(p.G), m(p.B), p.A}
}

// Ramp is a colour by height between stops, mixed linearly between them,
// the last stop's colour above it. Heights at or below 0 are water:
// undrawn, so the map's background shows.
func Ramp(stops []Stop) Colour {
	return func(ft float64) color.RGBA {
		if ft <= 0 || len(stops) == 0 {
			return color.RGBA{}
		}
		for i := 1; i < len(stops); i++ {
			if ft <= stops[i].Ft {
				f := (ft - stops[i-1].Ft) / (stops[i].Ft - stops[i-1].Ft)
				return Lerp(stops[i-1].Col, stops[i].Col, math.Max(0, f))
			}
		}
		return stops[len(stops)-1].Col
	}
}

// Stop is a height and its colour on a Ramp.
type Stop struct {
	Ft  float64
	Col color.RGBA
}

// Lerp mixes a and b: f 0 is a, 1 is b.
func Lerp(a, b color.RGBA, f float64) color.RGBA {
	l := func(x, y uint8) uint8 { return uint8(float64(x) + (float64(y)-float64(x))*f + 0.5) }
	return color.RGBA{l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), l(a.A, b.A)}
}
