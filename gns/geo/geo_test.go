package geo

import (
	"math"
	"testing"
)

func near(t *testing.T, name string, got, want, tol float64) {
	t.Helper()
	if math.Abs(got-want) > tol {
		t.Errorf("%s = %.4f, want %.4f ±%.4f", name, got, want, tol)
	}
}

func TestDistanceBearing(t *testing.T) {
	// One degree of latitude is 60 NM on this sphere (to within 0.1%).
	near(t, "1deg lat", Distance(LatLon{0, 0}, LatLon{1, 0}), 60.04, 0.1)
	near(t, "north", Bearing(LatLon{0, 0}, LatLon{1, 0}), 0, 1e-9)
	near(t, "east", Bearing(LatLon{0, 0}, LatLon{0, 1}), 90, 1e-9)
	near(t, "west", Bearing(LatLon{0, 0}, LatLon{0, -1}), 270, 1e-9)

	// YSSY -> YMML: about 380 NM, initial bearing about 230 true.
	sy := LatLon{-33.9461, 151.1772}
	ml := LatLon{-37.6733, 144.8433}
	near(t, "YSSY-YMML", Distance(sy, ml), 381, 3)
	near(t, "YSSY-YMML brg", Bearing(sy, ml), 233, 2)
}

func TestDestinationRoundTrip(t *testing.T) {
	p := LatLon{-33.9, 151.2}
	q := Destination(p, 45, 100)
	near(t, "dist", Distance(p, q), 100, 1e-6)
	near(t, "brg", Bearing(p, q), 45, 1e-6)
}

func TestCrossAlongTrack(t *testing.T) {
	a := LatLon{0, 0}
	b := LatLon{0, 2} // course 090
	right := LatLon{-0.1, 1}
	left := LatLon{0.1, 1}
	near(t, "xtk right", CrossTrack(a, b, right), 6.0, 0.05)
	near(t, "xtk left", CrossTrack(a, b, left), -6.0, 0.05)
	near(t, "atk", AlongTrack(a, b, right), 60.0, 0.2)
	near(t, "atk behind", AlongTrack(a, b, LatLon{0, -0.5}), -30.0, 0.2)
}

func TestNorm(t *testing.T) {
	near(t, "n360", Norm360(-10), 350, 0)
	near(t, "n180", Norm180(190), -170, 0)
	near(t, "n180b", Norm180(180), 180, 0)
}
