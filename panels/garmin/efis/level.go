package efis

import (
	"math"
	"sort"

	"github.com/irai/fshub/gns/geo"
)

// Level ground under the runways. The terrain data is a radar survey: it
// takes in buildings and noise, so the ground along a runway goes up and down
// (at Sydney, from -6 to 240 ft on an airport 21 ft above the sea). A runway
// drawn on it would do the same. So the view builds each airport's runways on
// one flat surface, as earthworks do: the plane that fits most of the ground
// along them. It runs a little past the runways and then slopes to the ground
// there is. Everything in the view reads the ground through this, so the
// runways lie on it, are not buried in it and do not float over it.
const (
	padFt    = 300.0  // level this far past the edges and ends of a runway
	padSlope = 1200.0 // and then this far to meet the ground
	padTilt  = 0.02   // the steepest the plane may be: a steep runway's slope
	padEvery = 300.0  // how far apart the ground along a runway is read, feet
)

// apron is the level ground of one airport. Points are feet east and north of at.
type apron struct {
	at       geo.LatLon
	cosl     float64
	lat, lon float64       // how far from at it reaches, degrees
	a, b, c  float64       // the plane: a + b*east + c*north, feet
	rwys     []levelRunway // the runways on it
}

// levelRunway is a runway on an apron: its middle, its direction and its size.
type levelRunway struct{ x, y, ux, uy, long, half float64 }

func (p *apron) xy(q geo.LatLon) (x, y float64) {
	return geo.Norm180(q.Lon-p.at.Lon) * 60 * ftNM * p.cosl, (q.Lat - p.at.Lat) * 60 * ftNM
}

// share is how much the plane counts at a point: 1 on level ground, 0 where
// the terrain is as it was.
func (p *apron) share(x, y float64) float64 {
	d := math.Inf(1)
	for _, r := range p.rwys {
		dx, dy := x-r.x, y-r.y
		along := math.Max(0, math.Abs(dx*r.ux+dy*r.uy)-r.long)
		across := math.Max(0, math.Abs(dx*r.uy-dy*r.ux)-r.half)
		d = math.Min(d, math.Hypot(along, across))
	}
	t := math.Max(0, math.Min(1, 1-(d-padFt)/padSlope))
	return t * t * (3 - 2*t)
}

// newApron levels the ground under the runways of one airport. ok is false
// where there is no terrain data.
func newApron(elev func(geo.LatLon) (float64, bool), rs []Strip) (p *apron, ok bool) {
	p = &apron{at: rs[0].Ends[0].Threshold}
	p.cosl = math.Max(0.02, math.Cos(p.at.Lat*math.Pi/180))
	var pts [][3]float64
	var reach [2]float64
	for _, r := range rs {
		x0, y0 := p.xy(r.Ends[0].Threshold)
		x1, y1 := p.xy(r.Ends[1].Threshold)
		long := math.Hypot(x1-x0, y1-y0)
		if long < 1 {
			continue
		}
		p.rwys = append(p.rwys, levelRunway{(x0 + x1) / 2, (y0 + y1) / 2, (x1 - x0) / long, (y1 - y0) / long, long / 2, r.HalfFt})
		reach[0] = math.Max(reach[0], math.Max(math.Abs(x0), math.Abs(x1)))
		reach[1] = math.Max(reach[1], math.Max(math.Abs(y0), math.Abs(y1)))
		n := max(2, int(math.Round(r.LongFt/padEvery)))
		for i := range n + 1 {
			f := float64(i) / float64(n)
			q := geo.LatLon{Lat: r.Ends[0].Threshold.Lat + f*(r.Ends[1].Threshold.Lat-r.Ends[0].Threshold.Lat),
				Lon: r.Ends[0].Threshold.Lon + f*geo.Norm180(r.Ends[1].Threshold.Lon-r.Ends[0].Threshold.Lon)}
			if ft, ok := elev(q); ok {
				pts = append(pts, [3]float64{x0 + f*(x1-x0), y0 + f*(y1-y0), ft})
			}
		}
	}
	if len(pts) == 0 {
		return nil, false
	}
	const past = padFt + padSlope + 200
	p.lat, p.lon = (reach[1]+past)/60/ftNM, (reach[0]+past)/60/ftNM/p.cosl
	p.a, p.b, p.c = fitPlane(pts)
	return p, true
}

// fitPlane is the plane z = a + b*x + c*y through most of the points: it
// keeps the sum of the distances small, not of their squares, so a building or
// a hole hardly moves it. Where the points say nothing of a slope, as across a
// single runway, it is level.
func fitPlane(pts [][3]float64) (a, b, c float64) {
	const unit = 1000.0 // feet, to keep the sums near 1
	rest := make([]float64, len(pts))
	middle := func() float64 {
		for i, p := range pts {
			rest[i] = p[2] - b*p[0] - c*p[1]
		}
		sort.Float64s(rest)
		return (rest[(len(rest)-1)/2] + rest[len(rest)/2]) / 2
	}
	a = middle()
	for range 12 {
		var w, x, y, z, xx, xy, yy, xz, yz float64
		for _, p := range pts {
			k := 1 / math.Max(1, math.Abs(p[2]-a-b*p[0]-c*p[1]))
			px, py := p[0]/unit, p[1]/unit
			w, x, y, z = w+k, x+k*px, y+k*py, z+k*p[2]
			xx, xy, yy = xx+k*px*px, xy+k*px*py, yy+k*py*py
			xz, yz = xz+k*px*p[2], yz+k*py*p[2]
		}
		x, y, z = x/w, y/w, z/w
		xx, xy, yy = xx/w-x*x+0.01, xy/w-x*y, yy/w-y*y+0.01
		xz, yz = xz/w-x*z, yz/w-y*z
		det := xx*yy - xy*xy
		b, c = (xz*yy-yz*xy)/det/unit, (yz*xx-xz*xy)/det/unit
		if s := math.Hypot(b, c); s > padTilt {
			b, c = b*padTilt/s, c*padTilt/s
		}
		a = z - b*x*unit - c*y*unit
	}
	return middle(), b, c
}

// Level is elev with level ground under the runways, for a picture only:
// terrain alerting must read the terrain as it is.
func Level(elev func(geo.LatLon) (float64, bool), rs []Strip) func(geo.LatLon) (float64, bool) {
	var pads []*apron
	for i := 0; i < len(rs); {
		j := i + 1
		for j < len(rs) && rs[j].Airport == rs[i].Airport {
			j++
		}
		if p, ok := newApron(elev, rs[i:j]); ok {
			pads = append(pads, p)
		}
		i = j
	}
	if len(pads) == 0 {
		return elev
	}
	return func(q geo.LatLon) (float64, bool) {
		ft, ok := elev(q)
		most, plane := 0.0, 0.0
		for _, p := range pads {
			if math.Abs(q.Lat-p.at.Lat) > p.lat || math.Abs(q.Lon-p.at.Lon) > p.lon {
				continue
			}
			x, y := p.xy(q)
			if s := p.share(x, y); s > most {
				most, plane = s, p.a+p.b*x+p.c*y
			}
		}
		switch {
		case most >= 1:
			return plane, true
		case !ok || most == 0 || ft <= 0: // the sea stays the sea beside a runway
			return ft, ok
		}
		return ft + most*(plane-ft), true
	}
}
