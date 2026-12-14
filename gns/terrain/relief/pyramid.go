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
// apart; h is the height, ge and gn the slope east and north (ft per ft),
// NaN where there is no data.
type grid struct {
	n         int
	spacing   float64
	h, ge, gn []float32
}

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
		g := grid{n: 2*half + 1, spacing: s}
		nn := g.n * g.n
		g.h, g.ge, g.gn = make([]float32, nn), make([]float32, nn), make([]float32, nn)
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

// slopes sets the grid's slopes from its heights.
func (g *grid) slopes() {
	ft := float32(g.spacing * ftPerNM)
	for j := 0; j < g.n; j++ {
		for i := 0; i < g.n; i++ {
			k := j*g.n + i
			if g.h[k] != g.h[k] {
				g.ge[k], g.gn[k] = float32(math.NaN()), float32(math.NaN())
				continue
			}
			// rows run north to south
			g.ge[k] = float32(diff(g.h, k, i, g.n, 1)) / ft
			g.gn[k] = -float32(diff(g.h, k, j, g.n, g.n)) / ft
		}
	}
}

// at is the height and slopes at a point east and north NM of the
// grids' centre, read from level l (fractional: mixed between two levels).
func (p *pyramid) at(east, north, l float64) (h, ge, gn float64, ok bool) {
	l = math.Min(l, float64(len(p.levels)-1))
	i := int(l)
	f := l - float64(i)
	h, ge, gn, ok = p.levels[i].at(east, north)
	if f == 0 || i+1 >= len(p.levels) {
		return h, ge, gn, ok
	}
	h1, ge1, gn1, ok1 := p.levels[i+1].at(east, north)
	switch {
	case !ok:
		return h1, ge1, gn1, ok1
	case !ok1:
		return h, ge, gn, ok
	}
	return h + (h1-h)*f, ge + (ge1-ge)*f, gn + (gn1-gn)*f, true
}

// at reads the grid between its four points round a point, taking only
// those with data.
func (g *grid) at(east, north float64) (h, ge, gn float64, ok bool) {
	half := float64(g.n / 2)
	x, y := east/g.spacing+half, half-north/g.spacing
	i, j := int(math.Floor(x)), int(math.Floor(y))
	if i < 0 || j < 0 || i >= g.n-1 || j >= g.n-1 {
		return 0, 0, 0, false
	}
	wx, wy := float32(x-float64(i)), float32(y-float64(j))
	k := j*g.n + i
	hv, sv, gv, ok := bilerp(g.h, g.ge, g.gn, k, g.n, wx, wy)
	return float64(hv), float64(sv), float64(gv), ok
}
