package relief

import (
	"math"

	"github.com/irai/fshub/gns/geo"
)

// shoreFt is the height above which a map has no shore: with every point of
// its grid higher, none is looked for.
const shoreFt = 100.0

// shore tells a map's water from its land. The map's own grid of heights lies
// on the screen, so its points move over the ground with the aircraft, and a
// shore drawn from it changes shape. These points are at fixed places on the
// earth, about as far apart as the grid's.
type shore struct {
	elev Elev
	// the points: v is landness, unread until a pixel needs it
	v      []float32
	w, h   int
	x0, y0 float64 // the first point, in spacings from the chart's origin
	nm     float64 // the spacing
	cosl   float64 // the chart's scale of longitude
	px     float32 // a pixel, in spacings
	// where the points of the map's grid are among these
	nx     int
	gx, gy []float32
	rx, ry []float32 // mixed for the row of pixels being drawn
}

const unread = 9 // no landness

// inv0 is the size of a physical pixel in logical ones.
func inv0(s int) float64 { return 1 / float64(s) }

// newShore finds the points round the map's grid (nx x ny, heights h, NaN
// where not drawn). pixel is the size of a pixel, in logical pixels.
func (m Map) newShore(elev Elev, h []float32, nx, ny int, at func(i, j int) geo.LatLon, gNM, pixel float64) *shore {
	s := &shore{elev: elev, nx: nx, gx: make([]float32, nx*ny), gy: make([]float32, nx*ny), rx: make([]float32, nx), ry: make([]float32, nx)}
	// the spacing goes in steps of two from the data's, so that zooming moves
	// the points as seldom as can be
	s.nm = pyramidBaseNM * math.Exp2(math.Max(0, math.Round(math.Log2(gNM/pyramidBaseNM))))
	s.px = float32(pixel / m.PxPerNM / s.nm)
	// the chart has whole degrees' scale, not the aircraft's latitude's: that
	// would slide the points east or west as it flies north
	s.cosl = math.Max(0.02, math.Cos(geo.Rad(math.Round(m.Here.Lat))))
	x, y := make([]float64, nx*ny), make([]float64, nx*ny)
	x1, y1 := math.Inf(-1), math.Inf(-1)
	s.x0, s.y0 = math.Inf(1), math.Inf(1)
	for k := range x {
		p := at(k%nx, k/nx)
		x[k] = (m.Here.Lon + geo.Norm180(p.Lon-m.Here.Lon)) * 60 * s.cosl / s.nm
		y[k] = p.Lat * 60 / s.nm
		if h[k] != h[k] {
			continue
		}
		s.x0, x1 = math.Min(s.x0, x[k]), math.Max(x1, x[k])
		s.y0, y1 = math.Min(s.y0, y[k]), math.Max(y1, y[k])
	}
	s.x0, s.y0 = math.Floor(s.x0)-1, math.Floor(s.y0)-1
	s.w, s.h = int(x1-s.x0)+3, int(y1-s.y0)+3
	s.v = make([]float32, s.w*s.h)
	for i := range s.v {
		s.v[i] = unread
	}
	for k := range x {
		s.gx[k], s.gy[k] = float32(x[k]-s.x0), float32(y[k]-s.y0)
	}
	return s
}

// row prepares for a row of pixels wy of the way from row j of the map's grid
// to the next.
func (s *shore) row(j int, wy float32) {
	for i := range s.rx {
		a, b := j*s.nx+i, (j+1)*s.nx+i
		s.rx[i] = s.gx[a] + (s.gx[b]-s.gx[a])*wy
		s.ry[i] = s.gy[a] + (s.gy[b]-s.gy[a])*wy
	}
}

// land is how much of the row's pixel wx of the way from column i of the map's
// grid to the next is land, 0 to 1.
func (s *shore) land(i int, wx float32) float32 {
	x, y := s.rx[i]+(s.rx[i+1]-s.rx[i])*wx, s.ry[i]+(s.ry[i+1]-s.ry[i])*wx
	if x < 0 || y < 0 {
		return 1
	}
	a, b := int(x), int(y)
	if a >= s.w-1 || b >= s.h-1 {
		return 1
	}
	k := b*s.w + a
	v0, v1, v2, v3 := s.v[k], s.v[k+1], s.v[k+s.w], s.v[k+s.w+1]
	if v0 == unread || v1 == unread || v2 == unread || v3 == unread {
		v0, v1, v2, v3 = s.read(a, b), s.read(a+1, b), s.read(a, b+1), s.read(a+1, b+1)
	}
	if v0 == v1 && v0 == v2 && v0 == v3 { // nearly every pixel: all land, or all sea
		if v0 > 0 {
			return 1
		}
		return 0
	}
	x, y = x-float32(a), y-float32(b)
	lo, hi := v0+(v1-v0)*x, v2+(v3-v2)*x
	v := lo + (hi-lo)*y
	// the change over a pixel straight across the shore
	dx, dy := (v1-v0)+(v3-v2-v1+v0)*y, hi-lo
	d := float32(math.Sqrt(float64(dx*dx+dy*dy))) * s.px
	return max(0, min(1, 0.5+v/max(d, 1e-6)))
}

// read is the landness of a point, the mean of four round it. A point with no
// data is land: the map's grid tells where there is none.
func (s *shore) read(a, b int) float32 {
	k := b*s.w + a
	if s.v[k] != unread {
		return s.v[k]
	}
	sum, n := 0.0, 0
	for _, q := range [4][2]float64{{-0.25, -0.25}, {0.25, -0.25}, {-0.25, 0.25}, {0.25, 0.25}} {
		p := geo.LatLon{Lat: (s.y0 + float64(b) + q[1]) * s.nm / 60, Lon: geo.Norm180((s.x0 + float64(a) + q[0]) * s.nm / 60 / s.cosl)}
		if ft, ok := s.elev(p); ok {
			sum += landness(ft)
			n++
		}
	}
	v := float32(1)
	if n > 0 {
		v = float32(sum / float64(n))
	}
	s.v[k] = v
	return v
}
