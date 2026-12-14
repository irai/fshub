package relief

import (
	"image/color"
	"math"
	"sync"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
)

// View is the synthetic vision view of an attitude display: the ground
// seen from the aircraft, drawn from terrain heights (TXi PG 4-13).
//
// It is drawn the way terrain games and flight displays draw a height
// field. The screen is turned level with the horizon, and each column of
// pixels is a bearing. Along it the terrain is looked up from near to far,
// each height is placed on its row, and the rows up to it are filled. A
// nearer hill hides the ground behind it, hills stand up above the
// horizon, and the ridge lines are as sharp as the screen. Between two
// samples the colour is mixed, so the near ground has no bands. The
// result is turned back to the bank angle with smooth edges.
type View struct {
	Here        geo.LatLon
	AltFt       float64
	Heading     float64 // true
	Pitch, Roll float64 // degrees
	// CX, CY is the logical screen point where the horizon crosses the
	// aircraft symbol at zero pitch; the pitch scale is PxPerDeg.
	CX, CY   float64
	PxPerDeg float64
	FarNM    float64 // the farthest terrain drawn
	// Ground is the colour of land by height; Water of the sea (height
	// at or below 0); Haze is the colour distant terrain fades to.
	Ground       Colour
	Water, Haze  color.RGBA
	HazeMax      float64 // how far the farthest terrain fades to Haze, 0 to 1
	ShadeTolNM   float64 // how far a sample may be from its exact position
	Steps        int     // distance samples, spaced geometrically
	NearNM       float64 // the first sample
	Exaggeration float64 // the hill shading's vertical scale
	// Cache, when set, keeps the terrain heights between frames.
	Cache *Cache
}

// levelBias reads the pyramid finer than the steps along the line of sight:
// the columns are much closer together than the steps, so a little
// aliasing along it is a fair price for sharper terrain.
const levelBias = 0.6

// buffers holds the level view between frames.
var buffers sync.Pool

// Draw draws the view on the canvas and reports whether it drew anything.
// Where there is no terrain data the canvas is left as it is.
func (v View) Draw(c *gfx.Canvas, elev Elev) bool {
	if elev == nil || v.Ground == nil || v.PxPerDeg <= 0 || v.FarNM <= 0 {
		return false
	}
	steps := max(v.Steps, 8)
	near := math.Max(v.NearNM, 0.005)
	b := c.Bounds()
	sin, cos := math.Sincos(v.Roll * math.Pi / 180)
	// the level view's extent: u along the horizon, o down from the pitch
	// line through CX, CY
	umin, umax, omin, omax := math.Inf(1), math.Inf(-1), math.Inf(1), math.Inf(-1)
	for _, p := range [4][2]float64{{float64(b.Min.X), float64(b.Min.Y)}, {float64(b.Max.X), float64(b.Min.Y)}, {float64(b.Min.X), float64(b.Max.Y)}, {float64(b.Max.X), float64(b.Max.Y)}} {
		rx, ry := p[0]-v.CX, p[1]-v.CY
		u, o := rx*cos-ry*sin, rx*sin+ry*cos
		umin, umax = math.Min(umin, u), math.Max(umax, u)
		omin, omax = math.Min(omin, o), math.Max(omax, o)
	}
	umin, omin = math.Floor(umin)-1, math.Floor(omin)-1
	nu, no := int(math.Ceil(umax-umin))+2, int(math.Ceil(omax-omin))+2
	if nu <= 0 || no <= 0 || nu*no > 1<<23 {
		return false
	}
	buf, _ := buffers.Get().(*[]color.RGBA)
	if buf == nil || cap(*buf) < nu*no {
		s := make([]color.RGBA, nu*no)
		buf = &s
	}
	lv := (*buf)[:nu*no]
	clear(lv)
	defer buffers.Put(buf)

	dist := make([]float64, steps+1)
	f := math.Pow(v.FarNM/near, 1/float64(steps))
	for i, d := 0, near; i <= steps; i, d = i+1, d*f {
		dist[i] = d
	}
	pyr, oe, on := v.Cache.pyramid(elev, v.Here, math.Max(v.ShadeTolNM, 0.01), v.FarNM, f-1)
	if pyr == nil {
		return false
	}
	// per step: the pyramid level it reads (its grid as far apart as the
	// steps), the haze, and the highest row the highest terrain reaches, so
	// a step that can't show above the ground drawn is not looked up
	lvl := make([]float64, steps+1)
	haze := make([]uint32, steps+1)
	reach := make([]float64, steps+1)
	for i, d := range dist {
		lvl[i] = math.Max(0, math.Log2(d*(f-1)/pyr.base)-levelBias)
		haze[i] = uint32(256 * math.Min(1, v.HazeMax*math.Pow(d/v.FarNM, 0.8)))
		reach[i] = (math.Atan2(v.AltFt-pyr.hi, d*ftPerNM)*180/math.Pi+v.Pitch)*v.PxPerDeg - omin
	}
	ground := newTable(v.Ground, pyr.lo, pyr.hi)
	e := v.Exaggeration
	if e <= 0 {
		e = 2
	}
	// light from behind the viewer and to the left, above
	const lr, lf, lu = -0.45, -0.55, 0.70
	ln := math.Sqrt(lr*lr + lf*lf + lu*lu)
	flat := lu / ln
	horizon := v.Pitch*v.PxPerDeg - omin // the row of the horizon
	drew := false
	for iu := 0; iu < nu; iu++ {
		az := (umin + float64(iu)) / v.PxPerDeg
		east, north := math.Sincos((v.Heading + az) * math.Pi / 180)
		top := float64(no) // the painted top, a fractional row
		var last color.RGBA
		lastRow := float64(no)
		known := false
		for s, d := range dist {
			if reach[s] >= top {
				known = true // nothing here can show; the column has data
				continue
			}
			hv, ge, gn, ok := pyr.at(oe+d*east, on+d*north, lvl[s])
			if !ok {
				continue
			}
			known = true
			dft := d * ftPerNM
			row := (math.Atan2(v.AltFt-hv, dft)*180/math.Pi+v.Pitch)*v.PxPerDeg - omin
			if row >= top {
				continue // hidden behind nearer ground
			}
			// the colour, lit by the slope along and across the line of sight
			var col color.RGBA
			if hv <= 0 {
				col = v.Water
			} else {
				col = ground.col(float32(hv))
				al := (ge*east + gn*north) * e // rising away from the aircraft
				ar := (ge*north - gn*east) * e // rising to the right
				k := (-ar*lr - al*lf + lu) / (ln * math.Sqrt(al*al+ar*ar+1)) / flat
				col = scale(col, math.Max(0.45, math.Min(1.4, k)))
			}
			col = mix(col, v.Haze, haze[s])
			if top >= float64(no) {
				last, lastRow = col, float64(no)
			}
			paint(lv, nu, no, iu, row, top, lastRow, last, col)
			top, last, lastRow = row, col, row
			if top <= 0 {
				break
			}
		}
		if known && top > horizon {
			// beyond the farthest terrain: the haze down to the horizon
			if top >= float64(no) {
				last = v.Haze
			}
			paint(lv, nu, no, iu, horizon, top, lastRow, last, v.Haze)
		}
		drew = drew || known
	}
	if drew {
		v.blit(c, lv, nu, no, umin, omin, sin, cos)
	}
	return drew
}

// paint fills column iu of the level view from row up to top (rows are
// fractional; a row's pixel is centred on it). The colour goes from col
// at row to last at lastRow. The pixel the edge at row crosses is covered
// in part, so the ridge line is smooth.
func paint(lv []color.RGBA, nu, no, iu int, row, top, lastRow float64, last, col color.RGBA) {
	first := int(math.Floor(row + 0.5))
	end := min(int(math.Floor(top+0.5)), no-1) // the old top pixel, now covered
	span := lastRow - row
	// the mix towards last, 256 = all of it, in 1/256ths: stepped by row
	start := max(first, 0)
	var t, dt int64
	if span > 0 {
		t = int64((float64(start) - row) / span * 65536)
		dt = int64(65536 / span)
	}
	for io := start; io <= end; io, t = io+1, t+dt {
		p := col
		if span > 0 {
			p = mix(col, last, uint32(min(256, max(0, t>>8))))
		}
		k := io*nu + iu
		if io == first {
			cov := math.Min(1, float64(io)+0.5-row)
			old := lv[k]
			p = premul(p, cov)
			// over what the pixel had: the hill nearer, behind it
			a := 255 - uint32(p.A)
			p = color.RGBA{p.R + uint8(uint32(old.R)*a/255), p.G + uint8(uint32(old.G)*a/255), p.B + uint8(uint32(old.B)*a/255), p.A + uint8(uint32(old.A)*a/255)}
		}
		lv[k] = p
	}
}

// blit turns the level view back to the bank angle onto the canvas,
// mixing the four pixels around each point.
func (v View) blit(c *gfx.Canvas, lv []color.RGBA, nu, no int, umin, omin, sin, cos float64) {
	s := c.S
	b := c.Bounds()
	pr := b
	pr.Min, pr.Max = pr.Min.Mul(s), pr.Max.Mul(s)
	pr = pr.Intersect(c.Img.Rect)
	inv := 1 / float64(s)
	pix := c.Img.Pix
	// the level view's point for each pixel, in 1/65536ths of a pixel,
	// stepped along the row
	const one = 1 << 16
	du, do := int64(cos*inv*one), int64(sin*inv*one)
	maxU, maxO := int64(nu-1)<<16, int64(no-1)<<16
	for py := pr.Min.Y; py < pr.Max.Y; py++ {
		ry := (float64(py)+0.5)*inv - v.CY
		rx := (float64(pr.Min.X)+0.5)*inv - v.CX
		u, o := int64((rx*cos-ry*sin-umin)*one), int64((rx*sin+ry*cos-omin)*one)
		off := c.Img.PixOffset(pr.Min.X, py)
		for px := pr.Min.X; px < pr.Max.X; px, off, u, o = px+1, off+4, u+du, o+do {
			if u < 0 || o < 0 || u >= maxU || o >= maxO {
				continue
			}
			iu, io := int(u>>16), int(o>>16)
			k := io*nu + iu
			p0, p1, p2, p3 := lv[k], lv[k+1], lv[k+nu], lv[k+nu+1]
			if p0.A|p1.A|p2.A|p3.A == 0 {
				continue
			}
			if p0 == p1 && p0 == p2 && p0 == p3 && p0.A == 0xff { // the haze, a flat field
				pix[off], pix[off+1], pix[off+2], pix[off+3] = p0.R, p0.G, p0.B, 0xff
				continue
			}
			fu, fo := uint32(u>>8)&0xff, uint32(o>>8)&0xff
			w0, w1, w2, w3 := (256-fu)*(256-fo), fu*(256-fo), (256-fu)*fo, fu*fo // sum 65536
			a := (uint32(p0.A)*w0 + uint32(p1.A)*w1 + uint32(p2.A)*w2 + uint32(p3.A)*w3 + 32768) >> 16
			r := (uint32(p0.R)*w0 + uint32(p1.R)*w1 + uint32(p2.R)*w2 + uint32(p3.R)*w3 + 32768) >> 16
			g := (uint32(p0.G)*w0 + uint32(p1.G)*w1 + uint32(p2.G)*w2 + uint32(p3.G)*w3 + 32768) >> 16
			bl := (uint32(p0.B)*w0 + uint32(p1.B)*w1 + uint32(p2.B)*w2 + uint32(p3.B)*w3 + 32768) >> 16
			if a >= 255 {
				pix[off], pix[off+1], pix[off+2], pix[off+3] = uint8(min(r, 255)), uint8(min(g, 255)), uint8(min(bl, 255)), 255
				continue
			}
			na := 255 - a
			pix[off] = uint8(min(255, r+uint32(pix[off])*na/255))
			pix[off+1] = uint8(min(255, g+uint32(pix[off+1])*na/255))
			pix[off+2] = uint8(min(255, bl+uint32(pix[off+2])*na/255))
			pix[off+3] = uint8(min(255, a+uint32(pix[off+3])*na/255))
		}
	}
}

// mix mixes a and b: t 0 is a, 256 is b.
func mix(a, b color.RGBA, t uint32) color.RGBA {
	l := func(x, y uint8) uint8 { return uint8((uint32(x)*(256-t) + uint32(y)*t + 128) >> 8) }
	return color.RGBA{l(a.R, b.R), l(a.G, b.G), l(a.B, b.B), l(a.A, b.A)}
}

// premul is an opaque colour covering a fraction f of a pixel,
// premultiplied.
func premul(p color.RGBA, f float64) color.RGBA {
	if f >= 1 {
		return p
	}
	f = math.Max(0, f)
	m := func(x uint8) uint8 { return uint8(float64(x)*f + 0.5) }
	return color.RGBA{m(p.R), m(p.G), m(p.B), m(p.A)}
}

// scale is an opaque colour made brighter or darker by k.
func scale(p color.RGBA, k float64) color.RGBA {
	f := uint32(k * 256)
	m := func(x uint8) uint8 { return uint8(min(255, (uint32(x)*f+128)>>8)) }
	return color.RGBA{m(p.R), m(p.G), m(p.B), p.A}
}
