package relief

import (
	"encoding/binary"
	"image"
	"math"
	"sync"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
)

// Cache keeps terrain a display drew, so the next frame does not work it
// out again. A map's terrain is kept as a layer reaching a little beyond
// the map, and laid back on the screen moved by whole pixels, or turned
// about the aircraft once the map has turned more than LayerTurnDeg,
// while the map has turned and moved less than the layer reaches and the
// aircraft's altitude is within LayerAltFt; synthetic
// vision keeps its height grids while the aircraft is within a little of
// where they were built. Nothing is kept longer than CacheAge, so terrain
// tiles loaded since show.
//
// A display owns one Cache and passes it to each draw. The zero value is
// ready to use; a nil Cache draws everything each frame. A Cache is safe
// for concurrent use.
type Cache struct {
	// Now is the clock; nil is time.Now.
	Now func() time.Time

	mu     sync.Mutex
	tick   uint64
	layers [cacheLayers]layer
	pyr    *pyramid
	pyrKey viewKey
	pyrAt  time.Time
}

// Key says what a map's colours depend on besides where the map is.
type Key struct {
	// Tag tells apart maps the display draws in the same rectangle, such
	// as a mode or a view's shape (Map.In can't be compared). It must be
	// comparable.
	Tag any
	// AltFt is the altitude a relative map's colours are for.
	AltFt float64
}

const (
	// CacheAge is the longest terrain is kept.
	CacheAge = 2 * time.Second
	// LayerTurnDeg is how far a kept map may have turned and still be laid
	// back pixel for pixel: at 250 px from the aircraft, about a pixel.
	// Beyond it the layer is turned to the map, up to layerTurnMaxDeg.
	LayerTurnDeg = 0.2
	// LayerAltFt is how far the altitude may have changed on a kept
	// relative map: the colour bands move by as much.
	LayerAltFt = 20.0
	// layerTurnMaxDeg is how far a kept layer may be turned: a standard
	// rate turn is 6° in CacheAge.
	layerTurnMaxDeg = 8.0
	// layerShiftPx is how far a kept layer may be moved, in pixels: the
	// layer reaches as far beyond the map.
	layerShiftPx = 3.0
	// maskPx is the size of the cells of a layer's coverage mask.
	maskPx = 4
	// cacheLayers is how many maps are kept: a display shows a few at once
	// (an HSI map and a map page).
	cacheLayers = 4
	// pyramidMarginNM is how far round the aircraft the height grids
	// reach beyond what one frame reads, and so how far the aircraft can
	// fly before they are built again.
	pyramidMarginNM = 0.15
)

// layer is one kept map. Its terrain covers more than the map: all the
// map can show turned up to layerTurnMaxDeg about the aircraft and moved
// up to layerShiftPx, so a later frame can be made from it.
type layer struct {
	img  *image.RGBA     // the terrain over lr, premultiplied, transparent where none
	lr   image.Rectangle // what img covers, logical
	r    image.Rectangle // the map's rectangle
	in   []bool          // the map's In over r, a physical pixel each; nil: all of r
	mask []bool          // which cells of lr a frame can show, maskPx square
	s    int
	tag  any
	m    Map // as it was drawn
	alt  float64
	at   time.Time
	used uint64
	ok   bool
}

func (k *Cache) now() time.Time {
	if k.Now != nil {
		return k.Now()
	}
	return time.Now()
}

// Draw draws the map's terrain in r of the canvas as Map.Draw does, from
// the kept layer when there is one for it. The map's In must depend only
// on r and on what Key.Tag tells apart, not on where the aircraft is.
func (k *Cache) Draw(c *gfx.Canvas, r image.Rectangle, m Map, key Key, elev Elev, col Colour) {
	if k == nil {
		m.Draw(c, r, elev, col)
		return
	}
	r = r.Intersect(c.Bounds())
	if r.Empty() || elev == nil || col == nil || m.PxPerNM <= 0 {
		return
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	k.tick++
	now := k.now()
	// the layer of the same map, else an unused one, else the least
	// recently used
	var l *layer
	for i := range k.layers {
		if s := &k.layers[i]; s.ok && s.r == r && s.s == c.S && s.tag == key.Tag {
			l = s
			break
		}
	}
	var p place
	ok := l != nil
	if ok {
		p, ok = l.place(m, key.AltFt, now)
	}
	if !ok {
		if l == nil {
			l = &k.layers[0]
			for i := range k.layers {
				if s := &k.layers[i]; !s.ok || (l.ok && s.used < l.used) {
					l = s
				}
			}
		}
		l.draw(c, r, m, key, elev, col, now)
		p = place{}
	}
	l.used = k.tick
	if p.turned {
		l.turn(c, p)
	} else {
		l.copy(c, p.ix, p.iy)
	}
}

// place is how a kept layer stands for a frame: moved by whole pixels
// ix, iy, or turned about the aircraft by an angle (sin, cos) and moved by
// dx, dy logical pixels.
type place struct {
	turned           bool
	ix, iy           int
	sin, cos, dx, dy float64
}

// place reports whether the layer can stand for the map now, and how.
func (l *layer) place(m Map, alt float64, now time.Time) (place, bool) {
	o := l.m
	if now.Sub(l.at) >= CacheAge || now.Before(l.at) ||
		o.X != m.X || o.Y != m.Y || o.PxPerNM != m.PxPerNM || o.Relief != m.Relief ||
		o.Conservative != m.Conservative || (o.Peak == nil) != (m.Peak == nil) ||
		math.Abs(alt-l.alt) > LayerAltFt {
		return place{}, false
	}
	turn := geo.Norm180(m.Up - o.Up)
	if math.Abs(turn) > layerTurnMaxDeg {
		return place{}, false
	}
	// the aircraft's move since, in the layer's pixels: right and down
	dn := (m.Here.Lat - o.Here.Lat) * 60
	de := geo.Norm180(m.Here.Lon-o.Here.Lon) * 60 * math.Cos(geo.Rad(m.Here.Lat))
	us, uc := math.Sincos(geo.Rad(o.Up))
	dx := (de*uc - dn*us) * m.PxPerNM
	dy := -(de*us + dn*uc) * m.PxPerNM
	if math.Hypot(dx, dy) > layerShiftPx {
		return place{}, false
	}
	if math.Abs(turn) <= LayerTurnDeg {
		return place{ix: int(math.Round(dx)), iy: int(math.Round(dy))}, true
	}
	s, c := math.Sincos(geo.Rad(turn))
	return place{turned: true, sin: s, cos: c, dx: dx, dy: dy}, true
}

// draw draws the map into the layer: over all the map can show turned and
// moved as far as the layer may be, and where the map's In is not met
// within that, not at all.
func (l *layer) draw(c *gfx.Canvas, r image.Rectangle, m Map, key Key, elev Elev, col Colour, now time.Time) {
	s := c.S
	g := gridPx(m.PxPerNM)
	mw := func(lr image.Rectangle) int { return (lr.Dx() + maskPx - 1) / maskPx }
	// the same map drawn again: its In and the layer's extent and mask are
	// as they were
	if l.ok && l.r == r && l.s == s && l.tag == key.Tag && l.m.X == m.X && l.m.Y == m.Y && l.m.PxPerNM == m.PxPerNM && (l.in == nil) == (m.In == nil) {
		l.redraw(c, m, key, elev, col, now, mw(l.lr))
		return
	}
	// the map's own In over r, at each physical pixel as Map.Draw tests
	// it, for laying the layer on a frame
	var in []bool
	if m.In != nil {
		inv := 1 / float64(s)
		in = make([]bool, r.Dx()*r.Dy()*s*s)
		for py := 0; py < r.Dy()*s; py++ {
			for px := 0; px < r.Dx()*s; px++ {
				in[py*r.Dx()*s+px] = m.In(float64(r.Min.X)+(float64(px)+0.5)*inv, float64(r.Min.Y)+(float64(py)+0.5)*inv)
			}
		}
	}
	base := func(x, y float64) bool {
		if x < float64(r.Min.X) || y < float64(r.Min.Y) || x >= float64(r.Max.X) || y >= float64(r.Max.Y) {
			return false
		}
		return in == nil || in[int((y-float64(r.Min.Y))*float64(s))*r.Dx()*s+int((x-float64(r.Min.X))*float64(s))]
	}
	// the layer's extent: r's corners turned both ways about the aircraft
	ts, tc := math.Sincos(geo.Rad(layerTurnMaxDeg))
	lo, hi := [2]float64{math.Inf(1), math.Inf(1)}, [2]float64{math.Inf(-1), math.Inf(-1)}
	for _, p := range [4][2]float64{{float64(r.Min.X), float64(r.Min.Y)}, {float64(r.Max.X), float64(r.Min.Y)}, {float64(r.Min.X), float64(r.Max.Y)}, {float64(r.Max.X), float64(r.Max.Y)}} {
		for _, sg := range [3]float64{-1, 0, 1} {
			x, y := turnAbout(p[0], p[1], m.X, m.Y, sg*ts, 1+(tc-1)*math.Abs(sg))
			lo = [2]float64{math.Min(lo[0], x), math.Min(lo[1], y)}
			hi = [2]float64{math.Max(hi[0], x), math.Max(hi[1], y)}
		}
	}
	// a whole number of grid cells beyond r, so the grid points are where
	// a map drawn over r has them
	const slack = layerShiftPx + 2
	out := func(d float64) int { return (int(math.Ceil(math.Max(d, 0)+slack)) + g - 1) / g * g }
	lr := image.Rect(r.Min.X-out(float64(r.Min.X)-lo[0]), r.Min.Y-out(float64(r.Min.Y)-lo[1]), r.Max.X+out(hi[0]-float64(r.Max.X)), r.Max.Y+out(hi[1]-float64(r.Max.Y)))
	// which cells of the layer a frame can show: a cell is drawn when a
	// corner of it, pushed out by the move allowed, is on the map turned
	// either way or not at all
	mwid, mh := mw(lr), (lr.Dy()+maskPx-1)/maskPx
	mask := make([]bool, mwid*mh)
	const reach = maskPx/2 + slack
	for j := 0; j < mh; j++ {
		cy := float64(lr.Min.Y+j*maskPx) + maskPx/2
		for i := 0; i < mwid; i++ {
			cx := float64(lr.Min.X+i*maskPx) + maskPx/2
			hit := false
			for _, sg := range [3]float64{0, -1, 1} {
				for _, d := range [5][2]float64{{0, 0}, {-reach, -reach}, {reach, -reach}, {-reach, reach}, {reach, reach}} {
					x, y := turnAbout(cx+d[0], cy+d[1], m.X, m.Y, sg*ts, 1+(tc-1)*math.Abs(sg))
					if base(x, y) {
						hit = true
						break
					}
				}
				if hit {
					break
				}
			}
			mask[j*mwid+i] = hit
		}
	}
	*l = layer{img: l.img, lr: lr, r: r, in: in, mask: mask, s: s, tag: key.Tag, ok: true}
	l.redraw(c, m, key, elev, col, now, mwid)
}

// redraw draws the map into the layer, over its extent and mask.
func (l *layer) redraw(c *gfx.Canvas, m Map, key Key, elev Elev, col Colour, now time.Time, mw int) {
	lr, mask := l.lr, l.mask
	mh := len(mask) / mw
	lm := m
	lm.In = func(x, y float64) bool {
		i, j := (int(x)-lr.Min.X)/maskPx, (int(y)-lr.Min.Y)/maskPx
		return x >= float64(lr.Min.X) && y >= float64(lr.Min.Y) && i < mw && j < mh && mask[j*mw+i]
	}
	pr := image.Rect(lr.Min.X*c.S, lr.Min.Y*c.S, lr.Max.X*c.S, lr.Max.Y*c.S)
	if l.img == nil || l.img.Rect.Size() != pr.Size() {
		l.img = image.NewRGBA(pr)
	} else {
		l.img.Rect = pr // the same size: the pixels are kept, moved with it
		clear(l.img.Pix)
	}
	lm.Draw(gfx.Wrap(l.img, lr, c.S), lr, elev, col)
	l.m, l.alt, l.at = m, key.AltFt, now
}

// turnAbout turns x, y about cx, cy by the angle whose sine and cosine are
// s and c (clockwise on the screen for positive s).
func turnAbout(x, y, cx, cy, s, c float64) (float64, float64) {
	rx, ry := x-cx, y-cy
	return cx + rx*c - ry*s, cy + rx*s + ry*c
}

// inRow is the map's In along physical row py of r, from r's left
// edge; nil: all of it.
func (l *layer) inRow(py int) []bool {
	if l.in == nil {
		return nil
	}
	w := l.r.Dx() * l.s
	return l.in[(py-l.r.Min.Y*l.s)*w:][:w]
}

// copy lays the layer over the canvas, moved by whole pixels.
func (l *layer) copy(c *gfx.Canvas, ix, iy int) {
	s := c.S
	src := l.img
	pr := image.Rect(l.r.Min.X*s, l.r.Min.Y*s, l.r.Max.X*s, l.r.Max.Y*s).Intersect(c.Img.Rect)
	le := binary.LittleEndian
	// the pixels whose source is in the layer
	pr = pr.Intersect(src.Rect.Sub(image.Pt(ix*s, iy*s)))
	for py := pr.Min.Y; py < pr.Max.Y; py++ {
		in := l.inRow(py)
		off := c.Img.PixOffset(pr.Min.X, py)
		so := src.PixOffset(pr.Min.X+ix*s, py+iy*s)
		dp, sp := c.Img.Pix, src.Pix
		// runs of opaque pixels inside the map are copied whole
		run := -1 // where the run started, as an offset into sp; off-so is the shift
		for px := pr.Min.X; px < pr.Max.X; px, off, so = px+1, off+4, so+4 {
			q := le.Uint32(sp[so:])
			if q>>24 == 0xff && (in == nil || in[px-l.r.Min.X*s]) {
				if run < 0 {
					run = so
				}
				continue
			}
			if run >= 0 {
				copy(dp[off-(so-run):off], sp[run:so])
				run = -1
			}
			if q>>24 == 0 || in != nil && !in[px-l.r.Min.X*s] {
				continue
			}
			le.PutUint32(dp[off:], over(q, le.Uint32(dp[off:])))
		}
		if run >= 0 {
			copy(dp[off-(so-run):off], sp[run:so])
		}
	}
}

// turn lays the layer over the canvas turned and moved as p says, mixing
// the four pixels round each point.
func (l *layer) turn(c *gfx.Canvas, p place) {
	s := c.S
	src := l.img
	pr := image.Rect(l.r.Min.X*s, l.r.Min.Y*s, l.r.Max.X*s, l.r.Max.Y*s).Intersect(c.Img.Rect)
	// a frame's point, from the aircraft, is the layer's point turned by
	// the turn about the aircraft and moved
	const one = 1 << 16
	du, dv := int64(p.cos*one), int64(p.sin*one) // per physical pixel along a row, in layer pixels
	sw, sh := int64(src.Rect.Dx()-1)<<16, int64(src.Rect.Dy()-1)<<16
	// in strips a few hundred pixels wide: a turned row crosses hundreds
	// of the layer's rows, which a strip's rows then read again while they
	// are in the cache
	const strip = 256
	for sx := pr.Min.X; sx < pr.Max.X; sx += strip {
		ex := min(sx+strip, pr.Max.X)
		for py := pr.Min.Y; py < pr.Max.Y; py++ {
			l.turnRow(c, p, sx, ex, py, du, dv, sw, sh)
		}
	}
}

// turnRow lays physical pixels x0 to x1 (not included) of row py, for
// turn.
func (l *layer) turnRow(c *gfx.Canvas, p place, x0, x1, py int, du, dv, sw, sh int64) {
	const one = 1 << 16
	s := c.S
	src := l.img
	inv, fs := 1/float64(s), float64(s)
	m := l.m
	le := binary.LittleEndian
	{
		in := l.inRow(py)
		y := (float64(py)+0.5)*inv - m.Y
		x := (float64(x0)+0.5)*inv - m.X
		// the layer's physical point, from its corner, less half a pixel to
		// mix between pixel centres
		lx := (m.X+x*p.cos-y*p.sin+p.dx)*fs - 0.5 - float64(src.Rect.Min.X)
		ly := (m.Y+x*p.sin+y*p.cos+p.dy)*fs - 0.5 - float64(src.Rect.Min.Y)
		u, v := int64(lx*one), int64(ly*one)
		// the pixels of the row whose four are in the layer
		n := int64(x1 - x0)
		lo, hi := inside(u, du, sw, n)
		if lo2, hi2 := inside(v, dv, sh, n); lo2 > lo || hi2 < hi {
			lo, hi = max(lo, lo2), min(hi, hi2)
		}
		if lo >= hi {
			return
		}
		u, v = u+lo*du, v+lo*dv
		off := c.Img.PixOffset(x0+int(lo), py)
		pix, st := src.Pix, src.Stride
		for px := x0 + int(lo); px < x0+int(hi); px, off, u, v = px+1, off+4, u+du, v+dv {
			if in != nil && !in[px-l.r.Min.X*s] {
				continue
			}
			k := int(v>>16)*st + int(u>>16)*4
			a, b := le.Uint64(pix[k:k+8]), le.Uint64(pix[k+st:k+st+8])
			p0, p1, p2, p3 := uint32(a), uint32(a>>32), uint32(b), uint32(b>>32)
			if (p0|p1|p2|p3)>>24 == 0 {
				continue
			}
			q := p0
			if p0 != p1 || p0 != p2 || p0 != p3 {
				fu, fv := uint32(u>>8)&0xff, uint32(v>>8)&0xff
				w1, w2, w3 := fu*(256-fv)>>8, (256-fu)*fv>>8, fu*fv>>8
				w0 := 256 - w1 - w2 - w3
				rb := ((p0&evenBytes)*w0 + (p1&evenBytes)*w1 + (p2&evenBytes)*w2 + (p3&evenBytes)*w3 + 0x00800080) >> 8 & evenBytes
				ga := ((p0>>8&evenBytes)*w0 + (p1>>8&evenBytes)*w1 + (p2>>8&evenBytes)*w2 + (p3>>8&evenBytes)*w3 + 0x00800080) &^ evenBytes
				q = rb | ga
			}
			if q>>24 != 0xff {
				q = over(q, le.Uint32(c.Img.Pix[off:]))
			}
			le.PutUint32(c.Img.Pix[off:], q)
		}
	}
}

// viewKey is what a view's height grids are built for.
type viewKey struct {
	far, step, tol float64
	ok             bool
}

// pyramid returns the height grids for a view at here, kept from an
// earlier frame when they still reach, and the aircraft's position east
// and north of their centre.
func (k *Cache) pyramid(elev Elev, here geo.LatLon, tolNM, farNM, step float64) (p *pyramid, east, north float64) {
	if k == nil {
		return newPyramid(elev, geo.NewLocal(here, tolNM), farNM, step, 0), 0, 0
	}
	k.mu.Lock()
	defer k.mu.Unlock()
	now := k.now()
	key := viewKey{far: farNM, step: step, tol: tolNM, ok: true}
	if k.pyr != nil && k.pyrKey == key && now.Sub(k.pyrAt) < CacheAge && !now.Before(k.pyrAt) {
		o := k.pyr.origin
		north = (here.Lat - o.Lat) * 60
		east = geo.Norm180(here.Lon-o.Lon) * 60 * math.Cos(geo.Rad(here.Lat))
		if math.Hypot(east, north) <= pyramidMarginNM {
			return k.pyr, east, north
		}
	}
	p = newPyramid(elev, geo.NewLocal(here, tolNM), farNM, step, pyramidMarginNM)
	k.pyr, k.pyrKey, k.pyrAt = p, key, now
	return p, 0, 0
}
