package relief

import (
	"image"
	"image/draw"
	"math"
	"sync"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
)

// Cache keeps terrain a display drew, so the next frame does not work it
// out again. A map's terrain is kept as a layer and laid back on the
// screen while the map has moved less than half a pixel, turned less than
// LayerTurnDeg and the aircraft's altitude is within LayerAltFt; synthetic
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
	// LayerTurnDeg is how far a kept map may have turned: at 250 px from
	// the aircraft, about a pixel.
	LayerTurnDeg = 0.2
	// LayerAltFt is how far the altitude may have changed on a kept
	// relative map: the colour bands move by as much.
	LayerAltFt = 20.0
	// layerMovePx is how far the map may have moved, in pixels.
	layerMovePx = 0.5
	// cacheLayers is how many maps are kept: a display shows a few at once
	// (an HSI map and a map page).
	cacheLayers = 4
	// pyramidMarginNM is how far round the aircraft the height grids
	// reach beyond what one frame reads, and so how far the aircraft can
	// fly before they are built again.
	pyramidMarginNM = 0.15
)

// layer is one kept map.
type layer struct {
	img  *image.RGBA // the terrain, premultiplied, transparent where none
	r    image.Rectangle
	s    int
	tag  any
	m    Map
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
// the kept layer when there is one for it.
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
	if l == nil || !l.fits(m, key.AltFt, now) {
		if l == nil {
			l = &k.layers[0]
			for i := range k.layers {
				if s := &k.layers[i]; !s.ok || (l.ok && s.used < l.used) {
					l = s
				}
			}
		}
		l.draw(c, r, m, key, elev, col, now)
	}
	l.used = k.tick
	l.blit(c)
}

// fits reports whether the layer can stand for the map now.
func (l *layer) fits(m Map, alt float64, now time.Time) bool {
	o := l.m
	if now.Sub(l.at) >= CacheAge || now.Before(l.at) ||
		o.X != m.X || o.Y != m.Y || o.PxPerNM != m.PxPerNM || o.Relief != m.Relief ||
		o.Conservative != m.Conservative || (o.Peak == nil) != (m.Peak == nil) || (o.In == nil) != (m.In == nil) {
		return false
	}
	if math.Abs(geo.Norm180(m.Up-o.Up)) > LayerTurnDeg || math.Abs(alt-l.alt) > LayerAltFt {
		return false
	}
	dn := (m.Here.Lat - o.Here.Lat) * 60
	de := geo.Norm180(m.Here.Lon-o.Here.Lon) * 60 * math.Cos(geo.Rad(m.Here.Lat))
	return math.Hypot(dn, de)*m.PxPerNM <= layerMovePx
}

// draw draws the map into the layer.
func (l *layer) draw(c *gfx.Canvas, r image.Rectangle, m Map, key Key, elev Elev, col Colour, now time.Time) {
	pr := image.Rect(r.Min.X*c.S, r.Min.Y*c.S, r.Max.X*c.S, r.Max.Y*c.S)
	if l.img == nil || l.img.Rect.Size() != pr.Size() {
		l.img = image.NewRGBA(pr)
	} else {
		l.img.Rect = pr // the same size: the pixels are kept, moved with it
		clear(l.img.Pix)
	}
	m.Draw(gfx.Wrap(l.img, r, c.S), r, elev, col)
	*l = layer{img: l.img, r: r, s: c.S, tag: key.Tag, m: m, alt: key.AltFt, at: now, ok: true}
}

// blit lays the layer over the canvas.
func (l *layer) blit(c *gfx.Canvas) {
	pr := l.img.Rect.Intersect(c.Img.Rect)
	draw.Draw(c.Img, pr, l.img, pr.Min, draw.Over)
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
