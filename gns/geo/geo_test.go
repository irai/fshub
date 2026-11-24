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
	// One degree of latitude on WGS-84: 110.574 km at the equator, 111.694
	// km at the pole.
	near(t, "1deg lat equator", Distance(LatLon{0, 0}, LatLon{1, 0}), 110574/1852.0, 0.01)
	near(t, "1deg lat pole", Distance(LatLon{89, 0}, LatLon{90, 0}), 111694/1852.0, 0.01)

	// Trainer (2026-11-24): YSSY -> YPPH 1773 NM; Vincenty gives 1773.25.
	near(t, "YSSY-YPPH", Distance(LatLon{-33.946111, 151.177222}, LatLon{-31.940333, 115.967}), 1773.25, 0.05)
	// Trainer positions: YWOL -> YGLB shows 54.6 NM (sphere: 54.52).
	near(t, "YWOL-YGLB", Distance(LatLon{-(34 + 33.67/60), 150 + 47.32/60}, LatLon{-(34 + 48.60/60), 149 + 43.60/60}), 54.62, 0.01)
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

	// along-track at the end of a leg is the leg's ellipsoidal length
	sy, ph := LatLon{-33.946111, 151.177222}, LatLon{-31.940333, 115.967}
	near(t, "atk at b", AlongTrack(sy, ph, ph), Distance(sy, ph), 1e-6)
}

func TestNorm(t *testing.T) {
	near(t, "n360", Norm360(-10), 350, 0)
	near(t, "n180", Norm180(190), -170, 0)
	near(t, "n180b", Norm180(180), 180, 0)
}
