package geo

import (
	"math"
	"testing"
)

// TestLocal checks the flat chart against Destination: every point is
// within the tolerance, at the edge of the flat part and beyond it.
func TestLocal(t *testing.T) {
	for _, lat := range []float64{0, -33.9, 45, 60, -75, 85, 89.9} {
		for _, lon := range []float64{151, 179.99, -179.99} {
			o := LatLon{Lat: lat, Lon: lon}
			for _, tol := range []float64{0.05, 0.1, 0.5} {
				l := NewLocal(o, tol)
				for _, f := range []float64{0.01, 0.3, 0.7, 1, 1.5, 3} {
					d := f * l.FlatNM()
					for brg := 0.0; brg < 360; brg += 15 {
						want := Destination(o, brg, d)
						got := l.Destination(brg, d)
						if e := Distance(want, got); e > tol {
							t.Errorf("lat %v lon %v tol %v: brg %v d %.2f: off by %.3f NM", lat, lon, tol, brg, d, e)
						}
						s, c := math.Sincos(Rad(brg))
						if e := Distance(want, l.Offset(d*s, d*c)); e > tol {
							t.Errorf("lat %v lon %v tol %v: Offset brg %v d %.2f: off by %.3f NM", lat, lon, tol, brg, d, e)
						}
					}
				}
			}
		}
	}
}

// TestLocalReach checks the flat chart covers what synthetic vision and
// the maps draw at mid latitudes, so they rarely fall back to Destination.
func TestLocalReach(t *testing.T) {
	if r := NewLocal(LatLon{Lat: 45}, 0.1).FlatNM(); r < 18 {
		t.Errorf("0.1 NM at 45°: flat to %.1f NM", r)
	}
	if r := NewLocal(LatLon{Lat: -34}, 0.1).FlatNM(); r < 25 {
		t.Errorf("0.1 NM at 34°S: flat to %.1f NM", r)
	}
}

func BenchmarkLocalDestination(b *testing.B) {
	l := NewLocal(LatLon{Lat: -33.9, Lon: 151}, 0.1)
	d := 0.0
	for b.Loop() {
		if d += 0.001; d > 20 {
			d = 0
		}
		_ = l.Destination(123, d)
	}
}

func BenchmarkDestination(b *testing.B) {
	o := LatLon{Lat: -33.9, Lon: 151}
	d := 0.0
	for b.Loop() {
		if d += 0.001; d > 20 {
			d = 0
		}
		_ = Destination(o, 123, d)
	}
}
