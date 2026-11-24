package demo

import (
	"math"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/geo"
)

// AI traffic: a few aircraft flying circles near where the demo started,
// so the traffic display can be tried with no simulator. Each turns at a
// steady rate, so it stays in range.

type aiPlane struct {
	id      string
	pos     geo.LatLon
	trk, gs float64 // true track, knots
	alt, vs float64 // feet, fpm
	turn    float64 // degrees per second, + right
	altLo   float64 // climbs and descends between altLo and altHi
	altHi   float64
}

// newAI places the demo traffic around start, at alt and above.
func newAI(start geo.LatLon, alt float64) []*aiPlane {
	base := math.Max(alt, 1500)
	return []*aiPlane{
		{id: "VH-DMA", pos: geo.Destination(start, 45, 3), trk: 200, gs: 100, alt: base + 500, turn: 1, altLo: base + 500, altHi: base + 500},
		{id: "VH-DMB", pos: geo.Destination(start, 270, 6), trk: 90, gs: 130, alt: base - 800, vs: 600, turn: -0.6,
			altLo: math.Max(base-1500, 1000), altHi: base + 1500},
		{id: "QFA21", pos: geo.Destination(start, 0, 15), trk: 180, gs: 250, alt: base + 6000, turn: 0.3, altLo: base + 6000, altHi: base + 6000},
	}
}

func (a *aiPlane) step(sec float64) {
	a.trk = geo.Norm360(a.trk + a.turn*sec)
	a.pos = geo.Destination(a.pos, a.trk, a.gs*sec/3600)
	a.alt += a.vs / 60 * sec
	if a.alt >= a.altHi && a.vs > 0 || a.alt <= a.altLo && a.vs < 0 {
		a.vs = -a.vs
	}
}

// Traffic implements fs.TrafficReporter.
func (s *Sim) Traffic() ([]fs.TrafficTarget, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]fs.TrafficTarget, 0, len(s.ai))
	for _, a := range s.ai {
		out = append(out, fs.TrafficTarget{ID: a.id, Lat: a.pos.Lat, Lon: a.pos.Lon, AltFt: a.alt, TrackTrue: a.trk, GSKt: a.gs, VSFpm: a.vs})
	}
	return out, true
}
