package flightctl

import (
	"image"
	"image/color"
	"math"
	"sync"

	"github.com/irai/fshub/gns/gfx"
)

// The aircraft in the outside view: a small high-wing single made of
// triangles, our own shape, drawn with a depth buffer and smooth edges.

// vec is a point or a direction in metres. For the aircraft x is forward, y
// right and z up; in the world x is east, y north and z up.
type vec struct{ x, y, z float64 }

func (a vec) add(b vec) vec           { return vec{a.x + b.x, a.y + b.y, a.z + b.z} }
func (a vec) sub(b vec) vec           { return vec{a.x - b.x, a.y - b.y, a.z - b.z} }
func (a vec) mul(k float64) vec       { return vec{a.x * k, a.y * k, a.z * k} }
func (a vec) dot(b vec) float64       { return a.x*b.x + a.y*b.y + a.z*b.z }
func (a vec) cross(b vec) vec         { return vec{a.y*b.z - a.z*b.y, a.z*b.x - a.x*b.z, a.x*b.y - a.y*b.x} }
func (a vec) norm() vec               { return a.mul(1 / math.Max(math.Sqrt(a.dot(a)), 1e-12)) }
func mix(a, b vec, f float64) vec     { return a.add(b.sub(a).mul(f)) }
func clamp(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }

// axes are the forward, right and up directions of something with a true
// heading, a pitch and a roll, in degrees.
type axes struct{ f, r, u vec }

func axesOf(hdg, pitch, roll float64) axes {
	sh, ch := math.Sincos(hdg * math.Pi / 180)
	sp, cp := math.Sincos(pitch * math.Pi / 180)
	sr, cr := math.Sincos(roll * math.Pi / 180)
	f := vec{sh * cp, ch * cp, sp}
	r := vec{ch, -sh, 0}
	u := r.cross(f)
	return axes{f, r.mul(cr).sub(u.mul(sr)), u.mul(cr).add(r.mul(sr))}
}

// out turns a direction in the aircraft's axes into the world's.
func (a axes) out(v vec) vec { return a.f.mul(v.x).add(a.r.mul(v.y)).add(a.u.mul(v.z)) }

// tri is a triangle with a normal at each corner and an opacity.
type tri struct {
	p, n [3]vec
	c    vec // red, green, blue, 0..1
	a    float64
}

type mesh struct{ t []tri }

func (m *mesh) quad(a, b, c, d, col vec) {
	n := b.sub(a).cross(c.sub(a)).norm()
	m.t = append(m.t, tri{[3]vec{a, b, c}, [3]vec{n, n, n}, col, 1}, tri{[3]vec{a, c, d}, [3]vec{n, n, n}, col, 1})
}

// Paint.
var (
	paintWhite = vec{0.95, 0.95, 0.96}
	paintBlue  = vec{0.12, 0.31, 0.59}
	paintGlass = vec{0.15, 0.20, 0.24}
	paintDark  = vec{0.16, 0.17, 0.19}
)

// body adds the fuselage: rounded sections from the spinner to the tail,
// each at x, its centre at height z, half as wide as w and half as high as
// h, squarer with a higher e.
func (m *mesh) body() {
	type section struct{ x, z, w, h, e float64 }
	s := []section{{2.72, 0, .02, .02, 2}, {2.55, 0, .13, .13, 2}, {2.42, 0, .18, .18, 2}, {2.41, -.02, .40, .34, 2.4},
		{2.2, -.03, .49, .41, 2.6}, {1.6, -.03, .54, .48, 2.8}, {0.95, -.01, .56, .53, 2.8}, {0.35, .19, .57, .73, 3.2},
		{-.3, .20, .57, .74, 3.4}, {-1.3, .20, .54, .72, 3.2}, {-2.1, .12, .42, .56, 2.6}, {-3.4, .10, .24, .33, 2.3}, {-5.1, .14, .06, .13, 2}}
	const around, sub = 40, 4
	var fine []section
	for k := 0; k+1 < len(s); k++ {
		for j := 0; j < sub; j++ {
			f := float64(j) / sub
			l := func(a, b float64) float64 { return a + (b-a)*f }
			a, b := s[k], s[k+1]
			fine = append(fine, section{l(a.x, b.x), l(a.z, b.z), l(a.w, b.w), l(a.h, b.h), l(a.e, b.e)})
		}
	}
	fine = append(fine, s[len(s)-1])
	at := func(q section, i int) vec {
		sn, cs := math.Sincos(float64(i) / around * 2 * math.Pi)
		f := func(v float64) float64 { return math.Copysign(math.Pow(math.Abs(v), 2/q.e), v) }
		return vec{q.x, q.w * f(sn), q.z + q.h*f(cs)}
	}
	for k := 0; k+1 < len(fine); k++ {
		q, r := fine[k], fine[k+1]
		for i := 0; i < around; i++ {
			a, b, c, d := at(q, i), at(q, i+1), at(r, i+1), at(r, i)
			mid := a.add(b).add(c).add(d).mul(.25)
			col := paintWhite
			switch {
			case mid.x < .95 && mid.x > -2.0 && mid.z > .32 && mid.z < .86:
				col = paintGlass
			case q.x > 2.41, mid.z > -.16 && mid.z < .02 && math.Abs(mid.y) > .1:
				col = paintBlue
			}
			nm := func(p vec, z float64) vec { return vec{0.1, p.y, (p.z - z) * 0.9}.norm() }
			na, nb, nc, nd := nm(a, q.z), nm(b, q.z), nm(c, r.z), nm(d, r.z)
			m.t = append(m.t, tri{[3]vec{a, b, c}, [3]vec{na, nb, nc}, col, 1}, tri{[3]vec{a, c, d}, [3]vec{na, nc, nd}, col, 1})
		}
	}
}

// surface adds a wing or a tail surface from the leading edge at root to
// the one at tip, with their chords, a thickness and the way up; the end
// of it is blue.
func (m *mesh) surface(root, tip vec, rootC, tipC, thick float64, up vec) {
	prof := [][2]float64{{0, 0}, {.03, .35}, {.12, .75}, {.3, 1}, {.6, .72}, {1, .03}}
	at := func(p vec, c float64, i int, side float64) vec {
		return p.add(vec{-prof[i][0] * c, 0, 0}).add(up.mul(side * prof[i][1] * thick * c / 2))
	}
	const n = 12
	for k := 0; k < n; k++ {
		f0, f1 := float64(k)/n, float64(k+1)/n
		p0, p1 := mix(root, tip, f0), mix(root, tip, f1)
		c0, c1 := rootC+(tipC-rootC)*f0, rootC+(tipC-rootC)*f1
		col := paintWhite
		if k == n-1 {
			col = paintBlue
		}
		for i := 0; i+1 < len(prof); i++ {
			for _, sd := range []float64{1, -1} {
				m.quad(at(p0, c0, i, sd), at(p1, c1, i, sd), at(p1, c1, i+1, sd), at(p0, c0, i+1, sd), col)
			}
			if k == n-1 {
				m.quad(at(p1, c1, i, 1), at(p1, c1, i+1, 1), at(p1, c1, i+1, -1), at(p1, c1, i, -1), col)
			}
		}
	}
}

// rod adds a round bar from a to b: struts, gear legs, wheels.
func (m *mesh) rod(a, b vec, r float64, col vec) {
	d := b.sub(a).norm()
	s := d.cross(vec{0.3, 0.2, 1}).norm()
	t := d.cross(s)
	const n = 12
	for i := 0; i < n; i++ {
		s0, c0 := math.Sincos(float64(i) / n * 2 * math.Pi)
		s1, c1 := math.Sincos(float64(i+1) / n * 2 * math.Pi)
		o0, o1 := s.mul(c0*r).add(t.mul(s0*r)), s.mul(c1*r).add(t.mul(s1*r))
		m.quad(a.add(o0), b.add(o0), b.add(o1), a.add(o1), col)
		m.quad(a, a.add(o0), a.add(o1), a, col)
		m.quad(b, b.add(o0), b.add(o1), b, col)
	}
}

// propDisc adds the turning propeller, which shows as a faint disc. It is
// last in the mesh, so it is drawn over what is behind it.
func (m *mesh) propDisc() {
	const n, r = 40, .95
	c, fwd := vec{2.5, 0, 0}, vec{1, 0, 0}
	for i := 0; i < n; i++ {
		s0, c0 := math.Sincos(float64(i) / n * 2 * math.Pi)
		s1, c1 := math.Sincos(float64(i+1) / n * 2 * math.Pi)
		m.t = append(m.t, tri{[3]vec{c, {2.5, s0 * r, c0 * r}, {2.5, s1 * r, c1 * r}}, [3]vec{fwd, fwd, fwd}, vec{.33, .35, .36}, .16})
	}
}

// aircraft is the mesh, made once.
var aircraft = sync.OnceValue(func() *mesh {
	m := &mesh{}
	m.body()
	for _, s := range []float64{-1, 1} {
		m.surface(vec{.42, 0, .93}, vec{.18, s * 5.5, 1.08}, 1.62, 1.12, .13, vec{0, 0, 1})
		m.surface(vec{-4.15, 0, .22}, vec{-4.4, s * 1.75, .22}, .95, .65, .10, vec{0, 0, 1})
		m.rod(vec{-.15, s * .5, -.38}, vec{-.25, s * 2.7, .93}, .045, paintWhite)
		m.rod(vec{-.55, s * .4, -.45}, vec{-.6, s * 1.2, -.95}, .04, paintWhite)
		m.rod(vec{-.6, s * 1.14, -1.02}, vec{-.6, s * 1.30, -1.02}, .2, paintDark)
	}
	m.surface(vec{-3.75, 0, .2}, vec{-4.75, 0, 1.75}, 1.5, .75, .09, vec{0, 1, 0})
	m.rod(vec{1.75, 0, -.4}, vec{1.8, 0, -1}, .035, paintWhite)
	m.rod(vec{1.8, -.07, -1.05}, vec{1.8, .07, -1.05}, .17, paintDark)
	m.propDisc()
	return m
})

// Light on the aircraft: from the north east, 40° up.
var sun = vec{0.45, 0.62, 0.62}.norm()

const (
	ambient = 0.52
	sunlit  = 0.64
	shine   = 0.28
)

// raster is the drawing of the aircraft before it goes on the screen, kept
// between frames. Colours are red, green, blue and cover, already
// multiplied by the cover.
type raster struct {
	pts []corner
	col [][4]float32
	z   []float32
}

// corner is a corner of a triangle on the screen, and its light.
type corner struct{ x, y, z, l float64 }

// draw draws the aircraft with the attitude att, seen from eye (metres from
// the aircraft, world axes) along cam. focal is the picture's focal length
// and mid its centre, in panel pixels; view is where it may draw.
func (b *raster) draw(c *gfx.Canvas, view image.Rectangle, att, cam axes, eye vec, focal float64, mid [2]float64) {
	m := aircraft()
	// smooth edges: each screen pixel is the mean of ss x ss
	ss := 3
	if c.S > 1 {
		ss = 2
	}
	k := float64(c.S * ss)

	b.pts = b.pts[:0]
	x0, y0, x1, y1 := math.Inf(1), math.Inf(1), math.Inf(-1), math.Inf(-1)
	for i := range m.t {
		t := &m.t[i]
		for j := range t.p {
			w := att.out(t.p[j])
			q := w.sub(eye)
			z := q.dot(cam.f)
			if z < 1 {
				return // the camera is never this close
			}
			n, look := att.out(t.n[j]), q.mul(-1).norm()
			if n.dot(look) < 0 {
				n = n.mul(-1)
			}
			s := math.Max(0, n.dot(sun.add(look).norm()))
			s *= s // ^64, the shine
			s *= s
			s *= s
			s *= s
			s *= s
			s *= s
			o := corner{mid[0] + q.dot(cam.r)/z*focal, mid[1] - q.dot(cam.u)/z*focal, z,
				ambient*(0.62+0.38*n.z) + sunlit*math.Max(0, n.dot(sun)) + shine*s}
			x0, y0, x1, y1 = math.Min(x0, o.x), math.Min(y0, o.y), math.Max(x1, o.x), math.Max(y1, o.y)
			b.pts = append(b.pts, o)
		}
	}
	r := image.Rect(int(math.Floor(x0)), int(math.Floor(y0)), int(math.Ceil(x1))+1, int(math.Ceil(y1))+1).Intersect(view)
	if r.Empty() {
		return
	}
	bw, bh := r.Dx()*c.S*ss, r.Dy()*c.S*ss
	if cap(b.z) < bw*bh {
		b.z, b.col = make([]float32, bw*bh), make([][4]float32, bw*bh)
	}
	b.z, b.col = b.z[:bw*bh], b.col[:bw*bh]
	clear(b.z) // holds 1/distance: 0 is as far as can be
	clear(b.col)
	for i := range m.t {
		q := b.pts[3*i : 3*i+3]
		for j := range q {
			q[j].x, q[j].y = (q[j].x-float64(r.Min.X))*k, (q[j].y-float64(r.Min.Y))*k
		}
		b.fill(q, bw, bh, m.t[i].c, m.t[i].a)
	}
	b.blend(c, r, bw, ss)
}

// fill paints one triangle into the raster.
func (b *raster) fill(q []corner, bw, bh int, col vec, alpha float64) {
	area := (q[1].x-q[0].x)*(q[2].y-q[0].y) - (q[2].x-q[0].x)*(q[1].y-q[0].y)
	if math.Abs(area) < 1e-9 {
		return
	}
	y0 := max(0, int(math.Min(q[0].y, math.Min(q[1].y, q[2].y))))
	y1 := min(bh-1, int(math.Max(q[0].y, math.Max(q[1].y, q[2].y))))
	x0 := max(0, int(math.Min(q[0].x, math.Min(q[1].x, q[2].x))))
	x1 := min(bw-1, int(math.Max(q[0].x, math.Max(q[1].x, q[2].x))))
	d1x, d2x := (q[2].y-q[0].y)/area, -(q[1].y-q[0].y)/area // change of w1, w2 a pixel
	iz := [3]float64{1 / q[0].z, 1 / q[1].z, 1 / q[2].z}
	for y := y0; y <= y1; y++ {
		fx, fy := float64(x0)+.5-q[0].x, float64(y)+.5-q[0].y
		w1 := (fx*(q[2].y-q[0].y) - (q[2].x-q[0].x)*fy) / area
		w2 := ((q[1].x-q[0].x)*fy - fx*(q[1].y-q[0].y)) / area
		for x := x0; x <= x1; x, w1, w2 = x+1, w1+d1x, w2+d2x {
			w0 := 1 - w1 - w2
			if w0 < 0 || w1 < 0 || w2 < 0 {
				continue
			}
			z := float32(w0*iz[0] + w1*iz[1] + w2*iz[2])
			i := y*bw + x
			if z <= b.z[i] {
				continue
			}
			l := w0*q[0].l + w1*q[1].l + w2*q[2].l
			o := &b.col[i]
			a := float32(alpha)
			if alpha == 1 {
				b.z[i] = z
			}
			for j, v := range [3]float64{col.x, col.y, col.z} {
				o[j] += (float32(math.Min(1, v*l)) - o[j]) * a
			}
			o[3] += (1 - o[3]) * a
		}
	}
}

// blend puts the raster on the canvas, each pixel the mean of ss x ss.
func (b *raster) blend(c *gfx.Canvas, r image.Rectangle, bw, ss int) {
	pix, n := c.Img.Pix, float32(1)/float32(ss*ss)
	for y := 0; y < r.Dy()*c.S; y++ {
		o := c.Img.PixOffset(r.Min.X*c.S, r.Min.Y*c.S+y)
		for x := 0; x < r.Dx()*c.S; x, o = x+1, o+4 {
			var s [4]float32
			for j := 0; j < ss; j++ {
				for _, q := range b.col[(y*ss+j)*bw+x*ss:][:ss] {
					s[0], s[1], s[2], s[3] = s[0]+q[0], s[1]+q[1], s[2]+q[2], s[3]+q[3]
				}
			}
			if s[3] == 0 {
				continue
			}
			for j := 0; j < 3; j++ {
				pix[o+j] = uint8(min(255, 255*s[j]*n+float32(pix[o+j])*(1-s[3]*n)+.5))
			}
		}
	}
}

// rgba is a colour from 0xRRGGBB.
func rgba(h uint32) color.RGBA { return color.RGBA{uint8(h >> 16), uint8(h >> 8), uint8(h), 0xff} }
