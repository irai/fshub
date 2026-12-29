package relief

import (
	"math"

	"github.com/irai/fshub/gns/geo"
)

// A pyramid holds the terrain round the aircraft as square grids of
// heights, each level's points twice as far apart as the level before and
// each point the mean of four heights around it. Synthetic vision reads
// each distance from the level whose points are as far apart as its own
// samples along the line of sight: reading fine terrain at wide steps
// gives each column of the screen unrelated heights, which shows as
// vertical streaks.
type pyramid struct {
	base   float64    // NM between the points of level 0
	origin geo.LatLon // the centre of the grids
	lo, hi float64    // the lowest and highest height
	levels []grid
}

// grid is one level: n x n points, centred on the aircraft, spacing NM
// apart, a row at a time from the north.
type grid struct {
	n       int
	spacing float64
	inv     float64 // 1 / spacing
	pt      []point
	h       []float32 // the heights, while the level is built
}

// point is one point of a grid: the height, and the slope east and north
// (ft per ft); h is NaN where there is no data. crest is how far the point
// stands above the ground round it, per foot of distance: more than 0 on a
// ridge, less in a valley. The four are kept together, so reading a point
// touches one place in memory.
type point struct{ h, ge, gn, crest float32 }

const (
	// pyramidBaseNM is the spacing of the finest level: about the SRTM3
	// data's.
	pyramidBaseNM = 0.03
)

// newPyramid builds the levels out to farNM for samples whose spacing is
// step times their distance, centred on here's origin and reaching margin
// NM further all round, so the aircraft can move that far before they are
// built again. It returns nil when no point has data.
func newPyramid(elev Elev, here geo.Local, farNM, step, margin float64) *pyramid {
	p := &pyramid{base: pyramidBaseNM, origin: here.O, lo: math.Inf(1), hi: math.Inf(-1)}
	seen := false
	for s := p.base; ; s *= 2 {
		// a level is read out to where the next one takes over, twice its
		// spacing per step
		reach := math.Min(farNM, 2*s/step)
		half := int(math.Ceil((reach+margin)/s)) + 2
		g := grid{n: 2*half + 1, spacing: s, inv: 1 / s}
		nn := g.n * g.n
		g.h, g.pt = make([]float32, nn), make([]point, nn)
		q := s / 4
		r2 := (reach + margin + 2*s) * (reach + margin + 2*s) // the square's corners are never read
		for j := 0; j < g.n; j++ {
			north := float64(half-j) * s
			for i := 0; i < g.n; i++ {
				east := float64(i-half) * s
				if east*east+north*north > r2 {
					g.h[j*g.n+i] = float32(math.NaN())
					continue
				}
				var sum float64
				var cnt int
				for _, o := range [4][2]float64{{-q, -q}, {q, -q}, {-q, q}, {q, q}} {
					if h, ok := elev(here.Offset(east+o[0], north+o[1])); ok {
						sum += h
						cnt++
					}
				}
				if cnt == 0 {
					g.h[j*g.n+i] = float32(math.NaN())
					continue
				}
				g.h[j*g.n+i] = float32(sum / float64(cnt))
				p.lo, p.hi = math.Min(p.lo, sum/float64(cnt)), math.Max(p.hi, sum/float64(cnt))
				seen = true
			}
		}
		g.slopes()
		p.levels = append(p.levels, g)
		if reach >= farNM {
			break
		}
	}
	if !seen {
		return nil
	}
	return p
}

// slopes sets the grid's points from its heights and their slopes.
func (g *grid) slopes() {
	ft := float32(g.spacing * ftPerNM)
	nan := float32(math.NaN())
	for j := 0; j < g.n; j++ {
		for i := 0; i < g.n; i++ {
			k := j*g.n + i
			if g.h[k] != g.h[k] {
				g.pt[k] = point{nan, nan, nan, nan}
				continue
			}
			// rows run north to south
			g.pt[k] = point{g.h[k], float32(diff(g.h, k, i, g.n, 1)) / ft, -float32(diff(g.h, k, j, g.n, g.n)) / ft, g.crest(i, j) / ft}
		}
	}
	g.h = nil
}

// crest is how far point i, j stands above the mean of the four points two
// away from it, 0 at an edge or beside a point with no data.
func (g *grid) crest(i, j int) float32 {
	if i < 2 || j < 2 || i >= g.n-2 || j >= g.n-2 {
		return 0
	}
	k := j*g.n + i
	c := g.h[k] - (g.h[k-2]+g.h[k+2]+g.h[k-2*g.n]+g.h[k+2*g.n])/4
	if c != c {
		return 0
	}
	return c
}

// at is the ground at a point east and north NM of the grids' centre, read
// from level l (fractional: mixed between two levels).
func (p *pyramid) at(east, north, l float64) (point, bool) {
	l = math.Min(l, float64(len(p.levels)-1))
	i := int(l)
	a, ok := p.levels[i].at(east, north)
	f := float32(l - float64(i))
	if f == 0 || i+1 >= len(p.levels) {
		return a, ok
	}
	b, ok1 := p.levels[i+1].at(east, north)
	switch {
	case !ok:
		return b, ok1
	case !ok1:
		return a, ok
	}
	return point{a.h + (b.h-a.h)*f, a.ge + (b.ge-a.ge)*f, a.gn + (b.gn-a.gn)*f, a.crest + (b.crest-a.crest)*f}, true
}

// at reads the grid between its four points round a point, taking only
// those with data.
func (g *grid) at(east, north float64) (point, bool) {
	half := float64(g.n / 2)
	x, y := east*g.inv+half, half-north*g.inv
	if x < 0 || y < 0 {
		return point{}, false
	}
	i, j := int(x), int(y)
	if i >= g.n-1 || j >= g.n-1 {
		return point{}, false
	}
	wx, wy := float32(x-float64(i)), float32(y-float64(j))
	k := j*g.n + i
	p0, p1, p2, p3 := g.pt[k], g.pt[k+1], g.pt[k+g.n], g.pt[k+g.n+1]
	w0, w1, w2, w3 := (1-wx)*(1-wy), wx*(1-wy), (1-wx)*wy, wx*wy
	if p0.h == p0.h && p1.h == p1.h && p2.h == p2.h && p3.h == p3.h {
		return point{
			p0.h*w0 + p1.h*w1 + p2.h*w2 + p3.h*w3,
			p0.ge*w0 + p1.ge*w1 + p2.ge*w2 + p3.ge*w3,
			p0.gn*w0 + p1.gn*w1 + p2.gn*w2 + p3.gn*w3,
			p0.crest*w0 + p1.crest*w1 + p2.crest*w2 + p3.crest*w3}, true
	}
	// only the points with data, as the maps mix them (bilerp)
	var sh, se, sn, sc, sw float32
	for _, q := range [4]struct {
		p point
		w float32
	}{{p0, w0}, {p1, w1}, {p2, w2}, {p3, w3}} {
		if q.p.h == q.p.h {
			sh, se, sn, sc, sw = sh+q.p.h*q.w, se+q.p.ge*q.w, sn+q.p.gn*q.w, sc+q.p.crest*q.w, sw+q.w
		}
	}
	if sw < 0.5 {
		return point{}, false
	}
	return point{sh / sw, se / sw, sn / sw, sc / sw}, true
}
