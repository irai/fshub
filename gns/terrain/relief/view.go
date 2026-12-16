package relief

import (
	"encoding/binary"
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

// The level view's pixels are packed in a uint32 as image.RGBA keeps them
// in memory (R in the low byte, A in the high), premultiplied. Two
// channels are mixed in one multiply: R and B in the even bytes, G and A
// in the odd ones, each with 16 bits of room.
const evenBytes = 0x00ff00ff

// pack is c as a packed pixel.
func pack(c color.RGBA) uint32 {
	return uint32(c.R) | uint32(c.G)<<8 | uint32(c.B)<<16 | uint32(c.A)<<24
}

// mix mixes a and b: t 0 is a, 256 is b.
func mix(a, b, t uint32) uint32 {
	s := 256 - t
	rb := ((a&evenBytes)*s + (b&evenBytes)*t + 0x00800080) >> 8 & evenBytes
	ga := ((a>>8&evenBytes)*s + (b>>8&evenBytes)*t + 0x00800080) &^ evenBytes
	return rb | ga
}

// mul is p times t/256 (t up to 256).
func mul(p, t uint32) uint32 {
	rb := ((p&evenBytes)*t + 0x00800080) >> 8 & evenBytes
	ga := ((p>>8&evenBytes)*t + 0x00800080) &^ evenBytes
	return rb | ga
}

// over is premultiplied p laid over d.
func over(p, d uint32) uint32 {
	a := p >> 24
	return p + mul(d, 256-(a+a>>7))
}

// scale is an opaque colour made brighter or darker by k, each channel
// at most 255.
func scale(p uint32, k float64) uint32 {
	f := uint32(k * 256)
	m := func(x uint32) uint32 { return min(255, (x*f+128)>>8) }
	return m(p&0xff) | m(p>>8&0xff)<<8 | m(p>>16&0xff)<<16 | p&0xff000000
}

// atanDeg is the arctangent of x in degrees, to within about 0.001°: the
// row of every sample is one, and math.Atan2 was a sixth of the view's
// time.
func atanDeg(x float64) float64 {
	const toDeg = 180 / math.Pi
	ax, inv := math.Abs(x), false
	if ax > 1 {
		ax, inv = 1/ax, true
	}
	z := ax * ax
	a := ax * (0.99997726 + z*(-0.33262347+z*(0.19354346+z*(-0.11643287+z*(0.05265332+z*-0.01172120)))))
	if inv {
		a = math.Pi/2 - a
	}
	if x < 0 {
		a = -a
	}
	return a * toDeg
}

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
	buf, _ := buffers.Get().(*[]uint32)
	if buf == nil || cap(*buf) < nu*no {
		s := make([]uint32, nu*no)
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
	// steps), the haze, the highest row the highest terrain reaches, so a
	// step that can't show above the ground drawn is not looked up, and
	// one over its distance in feet
	lvl := make([]float64, steps+1)
	haze := make([]uint32, steps+1)
	reach := make([]float64, steps+1)
	invFt := make([]float64, steps+1)
	pitchRow := v.Pitch*v.PxPerDeg - omin // the row of the horizon
	for i, d := range dist {
		lvl[i] = math.Max(0, math.Log2(d*(f-1)/pyr.base)-levelBias)
		haze[i] = uint32(256 * math.Min(1, v.HazeMax*math.Pow(d/v.FarNM, 0.8)))
		invFt[i] = 1 / (d * ftPerNM)
		reach[i] = atanDeg((v.AltFt-pyr.hi)*invFt[i])*v.PxPerDeg + pitchRow
	}
	ground := newTable(v.Ground, pyr.lo, pyr.hi)
	water, hazeCol := pack(v.Water), pack(v.Haze)
	e := v.Exaggeration
	if e <= 0 {
		e = 2
	}
	// light from behind the viewer and to the left, above
	const lr, lf, lu = -0.45, -0.55, 0.70
	ln := math.Sqrt(lr*lr + lf*lf + lu*lu)
	flat := lu / ln
	drew := false
	for iu := 0; iu < nu; iu++ {
		az := (umin + float64(iu)) / v.PxPerDeg
		east, north := math.Sincos((v.Heading + az) * math.Pi / 180)
		top := float64(no) // the painted top, a fractional row
		var last uint32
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
			row := atanDeg((v.AltFt-hv)*invFt[s])*v.PxPerDeg + pitchRow
			if row >= top {
				continue // hidden behind nearer ground
			}
			// the colour, lit by the slope along and across the line of sight
			var col uint32
			if hv <= 0 {
				col = water
			} else {
				al := (ge*east + gn*north) * e // rising away from the aircraft
				ar := (ge*north - gn*east) * e // rising to the right
				k := (-ar*lr - al*lf + lu) / (ln * math.Sqrt(al*al+ar*ar+1)) / flat
				col = scale(pack(ground.col(float32(hv))), math.Max(0.45, math.Min(1.4, k)))
			}
			col = mix(col, hazeCol, haze[s])
			if top >= float64(no) {
				last, lastRow = col, float64(no)
			}
			paint(lv, nu, no, iu, row, top, lastRow, last, col)
			top, last, lastRow = row, col, row
			if top <= 0 {
				break
			}
		}
		if known && top > pitchRow {
			// beyond the farthest terrain: the haze down to the horizon
			if top >= float64(no) {
				last = hazeCol
			}
			paint(lv, nu, no, iu, pitchRow, top, lastRow, last, hazeCol)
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
func paint(lv []uint32, nu, no, iu int, row, top, lastRow float64, last, col uint32) {
	first := int(math.Floor(row + 0.5))
	end := min(int(math.Floor(top+0.5)), no-1) // the old top pixel, now covered
	start := max(first, 0)
	if start > end {
		return
	}
	// the mix towards last, in 1/65536ths, stepped by row
	span := lastRow - row
	var t, dt int64
	if span > 0 {
		t = int64((float64(start) - row) / span * 65536)
		dt = int64(65536 / span)
	}
	k := start*nu + iu
	if start == first {
		// the edge pixel: covered in part, over what it had (the hill
		// nearer, behind it)
		p := col
		if span > 0 {
			p = mix(col, last, uint32(min(256, max(0, t>>8))))
		}
		cov := uint32(256 * math.Min(1, math.Max(0, float64(first)+0.5-row)))
		lv[k] = over(mul(p, cov), lv[k])
		start, k, t = start+1, k+nu, t+dt
	}
	if span <= 0 || col == last {
		for io := start; io <= end; io, k = io+1, k+nu {
			lv[k] = col
		}
		return
	}
	for io := start; io <= end; io, k, t = io+1, k+nu, t+dt {
		lv[k] = mix(col, last, uint32(min(256, max(0, t>>8))))
	}
}

// blit turns the level view back to the bank angle onto the canvas,
// mixing the four pixels around each point.
func (v View) blit(c *gfx.Canvas, lv []uint32, nu, no int, umin, omin, sin, cos float64) {
	s := c.S
	b := c.Bounds()
	pr := b
	pr.Min, pr.Max = pr.Min.Mul(s), pr.Max.Mul(s)
	pr = pr.Intersect(c.Img.Rect)
	inv := 1 / float64(s)
	pix := c.Img.Pix
	le := binary.LittleEndian
	// the level view's point for each pixel, in 1/65536ths of a pixel,
	// stepped along the row
	const one = 1 << 16
	du, do := int64(cos*inv*one), int64(sin*inv*one)
	maxU, maxO := int64(nu-1)<<16, int64(no-1)<<16
	for py := pr.Min.Y; py < pr.Max.Y; py++ {
		ry := (float64(py)+0.5)*inv - v.CY
		rx := (float64(pr.Min.X)+0.5)*inv - v.CX
		u, o := int64((rx*cos-ry*sin-umin)*one), int64((rx*sin+ry*cos-omin)*one)
		// the pixels of the row inside the level view, worked out once
		n := int64(pr.Dx())
		lo, hi := inside(u, du, maxU, n)
		if lo2, hi2 := inside(o, do, maxO, n); lo2 > lo || hi2 < hi {
			lo, hi = max(lo, lo2), min(hi, hi2)
		}
		if lo >= hi {
			continue
		}
		u, o = u+lo*du, o+lo*do
		off := c.Img.PixOffset(pr.Min.X+int(lo), py)
		for i := lo; i < hi; i, off, u, o = i+1, off+4, u+du, o+do {
			k := int(o>>16)*nu + int(u>>16)
			q4 := lv[k : k+nu+2 : k+nu+2]
			p0, p1 := q4[0], q4[1]
			p2, p3 := q4[nu], q4[nu+1]
			if (p0|p1|p2|p3)>>24 == 0 {
				continue // sky
			}
			var q uint32
			if p0 == p1 && p0 == p2 && p0 == p3 {
				q = p0 // a flat field: the haze, the sea
			} else {
				fu, fo := uint32(u>>8)&0xff, uint32(o>>8)&0xff
				w1, w2, w3 := fu*(256-fo)>>8, (256-fu)*fo>>8, fu*fo>>8
				w0 := 256 - w1 - w2 - w3
				rb := ((p0&evenBytes)*w0 + (p1&evenBytes)*w1 + (p2&evenBytes)*w2 + (p3&evenBytes)*w3 + 0x00800080) >> 8 & evenBytes
				ga := ((p0>>8&evenBytes)*w0 + (p1>>8&evenBytes)*w1 + (p2>>8&evenBytes)*w2 + (p3>>8&evenBytes)*w3 + 0x00800080) &^ evenBytes
				q = rb | ga
			}
			if q>>24 != 0xff {
				q = over(q, le.Uint32(pix[off:]))
			}
			le.PutUint32(pix[off:], q)
		}
	}
}

// inside returns the steps i, from lo up to but not including hi, of the
// n steps v+i*dv that are at least 0 and below end.
func inside(v, dv, end, n int64) (lo, hi int64) {
	lo, hi = 0, n
	switch {
	case dv == 0:
		if v < 0 || v >= end {
			return 0, 0
		}
	case dv > 0:
		if v < 0 {
			lo = (-v + dv - 1) / dv
		}
		hi = min(n, max(0, (end-v+dv-1)/dv))
	default:
		if v < 0 {
			return 0, 0
		}
		if v >= end {
			lo = (v-end)/-dv + 1
		}
		hi = min(n, max(0, v/-dv+1))
	}
	return lo, max(lo, hi)
}
