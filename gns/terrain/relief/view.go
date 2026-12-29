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
	// Focal, when set, draws the view as a camera sees it instead, Focal
	// pixels from a flat picture: straight lines on the ground stay straight.
	// The picture plane stands upright, and the pitch moves the horizon on it.
	Focal float64
	FarNM float64 // the farthest terrain drawn
	// Ground is the colour of land by height; Water of the sea (height
	// at or below 0, to half way to the lowest land); Haze is the colour distant terrain fades to.
	Ground       Colour
	Water, Haze  color.RGBA
	HazeMax      float64 // how far distant terrain fades to Haze, 0 to 1; the last of it fades out
	ShadeTolNM   float64 // how far a sample may be from its exact position
	Steps        int     // distance samples, spaced geometrically
	NearNM       float64 // the first sample
	Exaggeration float64 // the hill shading's vertical scale on gentle ground
	// Cache, when set, keeps the terrain heights between frames.
	Cache *Cache
}

// levelBias reads the pyramid finer than the steps along the line of sight:
// the columns are much closer together than the steps, so a little
// aliasing along it is a fair price for sharper terrain.
const levelBias = 0.6

// minRow is the least of a pixel row a step must add to be drawn: far away
// many steps fall in one row.
const minRow = 0.2

// minGridStep is the finest the terrain is read, as a share of its distance.
// The steps along the line of sight may be closer than this: they then find
// the ridge lines more exactly in the same heights.
const minGridStep = 0.04

// The view's light and shade.
const (
	ambient   = 0.40 // the light on ground turned right away from the sun
	maxLight  = 1.35 // the brightest a slope gets, flat ground being 1
	hollow    = 1.6  // how much hollows darken and crests lighten
	coolShade = 0.22 // how much of its blue the ground keeps in shade
)

// light is how bright ground is, flat ground being 1. al and ar are its
// slopes away from the viewer and to the right, and crest is how far it
// stands above the ground round it (point.crest). The light comes from
// behind the viewer, to the left and above.
func light(al, ar, crest, e float64) float64 {
	const lr, lf, lu = -0.55, -0.35, 0.70
	// gentle ground is exaggerated in full, so low hills show; steep ground
	// less and less, so mountain sides keep their detail instead of all
	// going black or white
	s := e / (1 + e*(math.Abs(al)+math.Abs(ar))/2.2)
	al, ar = al*s, ar*s
	k := (-ar*lr - al*lf + lu) / (lu * math.Sqrt(al*al+ar*ar+1))
	k = ambient + (1-ambient)*math.Max(0, k)
	k *= 1 + math.Max(-0.3, math.Min(0.2, crest*hollow))
	return math.Min(maxLight, k)
}

// shade is an opaque colour in light k: brighter above 1, and below it
// darker and a little bluer, as ground lit only by the sky is.
func shade(p uint32, k float64) uint32 {
	fr, fb := uint32(k*256), uint32(k*256)
	if k < 1 {
		fb = uint32((k + (1-k)*coolShade) * 256)
	}
	m := func(x, f uint32) uint32 { return min(255, (x*f+128)>>8) }
	return m(p&0xff, fr) | m(p>>8&0xff, fr)<<8 | m(p>>16&0xff, fb)<<16 | p&0xff000000
}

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
	grid := math.Max(f-1, minGridStep)
	pyr, oe, on := v.Cache.pyramid(elev, v.Here, math.Max(v.ShadeTolNM, 0.01), v.FarNM, grid)
	if pyr == nil {
		return false
	}
	// per step: the pyramid level it reads (its grid as far apart as the
	// steps), the haze, the slope down to the highest terrain, so a step
	// that can't show above the ground drawn is not looked up, and one over
	// its distance in feet
	lvl := make([]float64, steps+1)
	haze := make([]uint32, steps+1)
	reach := make([]float64, steps+1)
	invFt := make([]float64, steps+1)
	pitchRow := v.Pitch*v.PxPerDeg - omin // the row of the horizon
	if v.Focal > 0 {
		pitchRow = math.Tan(v.Pitch*math.Pi/180)*v.Focal - omin
	}
	for i, d := range dist {
		lvl[i] = math.Max(0, math.Log2(d*grid/pyr.base)-levelBias)
		// terrain ends in the haze, not at an edge
		far := d / v.FarNM
		haze[i] = uint32(256 * math.Min(1, v.HazeMax*math.Pow(far, 0.8)+(1-v.HazeMax)*math.Pow(far, 6)))
		invFt[i] = 1 / (d * ftPerNM)
		reach[i] = (v.AltFt - pyr.hi) * invFt[i]
	}
	// what hides a step is compared as a slope down from the aircraft, not as
	// a row: the arctangent is then worked out for the ground that shows only
	bottom := math.Inf(1)
	if v.Focal > 0 {
		bottom = (float64(no) - pitchRow) / v.Focal
	} else if a := (float64(no) - pitchRow) / v.PxPerDeg; a < 89 {
		bottom = math.Tan(math.Max(a, -89) * math.Pi / 180)
	}
	ground := newTable(v.Ground, math.Max(0, pyr.lo), math.Max(0, pyr.hi))
	// the lowest land has the colour of the first step above the water: a
	// Ramp's water is transparent, and the haze would show through
	lowest := 1 / ground.inv
	floor := float32(Surface(math.Inf(-1), v.AltFt))
	water, hazeCol := pack(v.Water), pack(v.Haze)
	e := v.Exaggeration
	if e <= 0 {
		e = 2
	}
	drew := false
	for iu := 0; iu < nu; iu++ {
		az, stretch := (umin+float64(iu))/v.PxPerDeg, 0.0
		if v.Focal > 0 {
			a := math.Atan((umin + float64(iu)) / v.Focal)
			az, stretch = a*180/math.Pi, v.Focal/math.Cos(a)
		}
		// rowAt is the row of ground seen at a slope down from the aircraft
		rowAt := func(down float64) float64 {
			if stretch > 0 {
				return down*stretch + pitchRow
			}
			return atanDeg(down)*v.PxPerDeg + pitchRow
		}
		east, north := math.Sincos((v.Heading + az) * math.Pi / 180)
		top := float64(no) // the painted top, a fractional row
		crest := bottom    // the slope down to it
		var last uint32
		lastRow := float64(no)
		var lastD, lastH, lastLand float64 // the step last belongs to
		known, hidden := false, false
		// colour is the ground's colour at step s: lit by the slope along
		// and across the line of sight, and fading with distance
		colour := func(q *point, s int) uint32 {
			col := water
			if q.land > 0 {
				ge, gn := float64(q.ge), float64(q.gn)
				k := light(ge*east+gn*north, ge*north-gn*east, float64(q.crest), e)
				col = shade(pack(ground.col(max(q.h, lowest))), k)
			}
			return mix(col, hazeCol, haze[s])
		}
		rowOf := func(q *point, s int) float64 {
			return rowAt((v.AltFt - float64(q.h)) * invFt[s])
		}
		for s, d := range dist {
			if reach[s] >= crest {
				known, hidden = true, true // nothing here can show; the column has data
				continue
			}
			q, ok := pyr.at(oe+d*east, on+d*north, lvl[s])
			if !ok {
				continue
			}
			known = true
			q.h = max(q.h, floor)
			down := (v.AltFt - float64(q.h)) * invFt[s]
			if down >= crest {
				hidden = true // behind nearer ground
				continue
			}
			row := rowAt(down)
			if top-row < minRow {
				continue // too little to see: the next step takes it in
			}
			col := colour(&q, s)
			if top >= float64(no) && !hidden {
				last, lastRow, lastLand = col, float64(no), float64(q.land)
			} else if hidden {
				// the ground comes out from behind a hill, or into the
				// picture, between the step
				// before and this one: its colour goes from that step's to this
				// one's, not from the hill's
				last, lastRow, lastLand = col, top, float64(q.land)
				if p, ok := pyr.at(oe+dist[s-1]*east, on+dist[s-1]*north, lvl[s-1]); ok {
					p.h = max(p.h, floor)
					last, lastRow = colour(&p, s-1), math.Max(top, rowOf(&p, s-1))
					lastD, lastH, lastLand = dist[s-1], float64(p.h), float64(p.land)
				}
			}
			hidden = false
			if land := float64(q.land); (land > 0) != (lastLand > 0) {
				// a shore between the two steps: an edge where it is, not a
				// colour mixed from one step to the other
				f := lastLand / (lastLand - land)
				at := rowAt((v.AltFt - (lastH + (float64(q.h)-lastH)*f)) / ((lastD + (d-lastD)*f) * ftPerNM))
				paintShore(lv, nu, no, iu, row, top, math.Max(row, math.Min(lastRow, at)), last, col)
			} else {
				paint(lv, nu, no, iu, row, top, lastRow, last, col)
			}
			top, crest, last, lastRow = row, down, col, row
			lastD, lastH, lastLand = d, float64(q.h), float64(q.land)
			if top <= 0 {
				break
			}
		}
		if known && top > pitchRow {
			// beyond the farthest terrain: the haze up to the horizon
			paint(lv, nu, no, iu, pitchRow, top, top, hazeCol, hazeCol)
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

// paintShore fills column iu from row up to top as paint does, with near below
// the row the shore is at and col above it. The pixel the shore crosses is a
// mix of the two.
func paintShore(lv []uint32, nu, no, iu int, row, top, shore float64, near, col uint32) {
	first := int(math.Floor(row + 0.5))
	end := min(int(math.Floor(top+0.5)), no-1)
	for io := max(first, 0); io <= end; io++ {
		k := io*nu + iu
		p := mix(col, near, uint32(256*math.Min(1, math.Max(0, float64(io)+0.5-shore))))
		if io == first {
			p = over(mul(p, uint32(256*math.Min(1, math.Max(0, float64(first)+0.5-row)))), lv[k])
		}
		lv[k] = p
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
