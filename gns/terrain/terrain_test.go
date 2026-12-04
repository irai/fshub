package terrain

import (
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/irai/fshub/gns/geo"
)

// Synthetic S34E151 tile, 121 x 121 samples (30 arc-seconds): flat 100 m
// with a single 1000 m peak at row 60, col 60 (S33°30' E151°30') and one void.
const n = 121

var peak = geo.LatLon{Lat: -33.5, Lon: 151.5}

func synthetic(t testing.TB) *DB {
	t.Helper()
	dir := t.TempDir()
	err := WriteHGT(filepath.Join(dir, "S34E151.hgt"), n, func(r, c int) int16 {
		switch {
		case r == 60 && c == 60:
			return 1000
		case r == 10 && c == 10:
			return Void
		}
		return 100
	})
	if err != nil {
		t.Fatal(err)
	}
	// a broken tile must not stop the rest working
	if err := os.WriteFile(filepath.Join(dir, "s35e151.HGT"), []byte{1, 2, 3}, 0o644); err != nil {
		t.Fatal(err)
	}
	d, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func near(a, b float64) bool { return math.Abs(a-b) < 1 }

func TestParseName(t *testing.T) {
	for name, want := range map[string]key{
		"N34E150.hgt": {34, 150}, "S34E151.hgt": {-34, 151}, "n01w001.HGT": {1, -1}, "S01W180.hgt": {-1, -180},
	} {
		if k, ok := parseName(name); !ok || k != want {
			t.Errorf("%s: got %v %v want %v", name, k, ok, want)
		}
	}
	for _, name := range []string{"X34E150.hgt", "N34E150.tif", "N3E150.hgt", "N34Q150.hgt"} {
		if _, ok := parseName(name); ok {
			t.Errorf("%s accepted", name)
		}
	}
	if s := TileName(geo.LatLon{Lat: -33.9, Lon: 151.2}); s != "S34E151.hgt" {
		t.Errorf("TileName = %s", s)
	}
	if s := TileName(geo.LatLon{Lat: 47.5, Lon: -122.3}); s != "N47W123.hgt" {
		t.Errorf("TileName = %s", s)
	}
}

func TestOpenEmpty(t *testing.T) {
	if _, err := Open(t.TempDir()); err == nil {
		t.Fatal("expected error for a folder without tiles")
	}
}

func TestElevation(t *testing.T) {
	d := synthetic(t)
	if d.Tiles() != 2 {
		t.Fatalf("tiles = %d", d.Tiles())
	}
	if v, ok := d.Elevation(peak); !ok || !near(v, 1000*ftPerM) {
		t.Errorf("peak = %v %v", v, ok)
	}
	if v, ok := d.Elevation(geo.LatLon{Lat: -33.2, Lon: 151.2}); !ok || !near(v, 100*ftPerM) {
		t.Errorf("flat = %v %v", v, ok)
	}
	// halfway between the peak and its east neighbour
	half := geo.LatLon{Lat: -33.5, Lon: 151.5 + 0.5/120}
	if v, ok := d.Elevation(half); !ok || !near(v, 550*ftPerM) {
		t.Errorf("interpolated = %v %v", v, ok)
	}
	// on the void sample the neighbours are used
	if v, ok := d.Elevation(geo.LatLon{Lat: -33 - 10.0/120, Lon: 151 + 10.0/120}); !ok || !near(v, 100*ftPerM) {
		t.Errorf("void = %v %v", v, ok)
	}
	if _, ok := d.Elevation(geo.LatLon{Lat: -33.5, Lon: 152.5}); ok {
		t.Error("elevation outside the tiles")
	}
	if _, ok := d.Elevation(geo.LatLon{Lat: -34.5, Lon: 151.5}); ok {
		t.Error("elevation from a broken tile")
	}
	if !d.Covered(peak) || d.Covered(geo.LatLon{Lat: -33.5, Lon: 150.5}) {
		t.Error("Covered")
	}
	var nilDB *DB
	if _, ok := nilDB.Elevation(peak); ok || nilDB.Covered(peak) {
		t.Error("nil DB has data")
	}
}

func TestMaxNearAndWithin(t *testing.T) {
	d := synthetic(t)
	// a point inside a cell touching the peak sample sees the peak
	if v, ok := d.MaxNear(geo.LatLon{Lat: -33.5 + 0.2/120, Lon: 151.5 + 0.3/120}); !ok || !near(v, 1000*ftPerM) {
		t.Errorf("MaxNear = %v %v", v, ok)
	}
	if v, ok := d.MaxNear(geo.LatLon{Lat: -33.3, Lon: 151.3}); !ok || !near(v, 100*ftPerM) {
		t.Errorf("MaxNear flat = %v %v", v, ok)
	}
	five := geo.Destination(peak, 45, 5)
	if v, ok := d.MaxWithin(five, 10); !ok || !near(v, 1000*ftPerM) {
		t.Errorf("MaxWithin 5 NM = %v %v", v, ok)
	}
	fifteen := geo.Destination(peak, 0, 15)
	if v, ok := d.MaxWithin(fifteen, 10); !ok || !near(v, 100*ftPerM) {
		t.Errorf("MaxWithin 15 NM = %v %v", v, ok)
	}
	if _, ok := d.MaxWithin(geo.LatLon{Lat: -33.5, Lon: 153}, 10); ok {
		t.Error("MaxWithin outside the tiles")
	}
}

func TestMaxAlong(t *testing.T) {
	d := synthetic(t)
	// a 40 NM leg passing 6 NM north of the peak
	mid := geo.Destination(peak, 0, 6)
	a, b := geo.Destination(mid, 270, 20), geo.Destination(mid, 90, 20)
	if v, ok := d.MaxAlong([]geo.LatLon{a, b}, 10); !ok || !near(v, 1000*ftPerM) {
		t.Errorf("abeam 6 NM = %v %v", v, ok)
	}
	mid = geo.Destination(peak, 0, 12)
	a, b = geo.Destination(mid, 270, 20), geo.Destination(mid, 90, 20)
	if v, ok := d.MaxAlong([]geo.LatLon{a, b}, 10); !ok || !near(v, 100*ftPerM) {
		t.Errorf("abeam 12 NM = %v %v", v, ok)
	}
	// beyond the end of a leg, inside its end circle
	end := geo.Destination(peak, 270, 8)
	if v, ok := d.MaxAlong([]geo.LatLon{geo.Destination(end, 270, 20), end}, 10); !ok || !near(v, 1000*ftPerM) {
		t.Errorf("end circle = %v %v", v, ok)
	}
}

func TestSafeAltitude(t *testing.T) {
	for in, want := range map[float64]float64{0: 1000, 328: 1400, 3281: 4300, 5000: 6000, 5001: 7100, 7350: 9400, -20: 1000} {
		if got := SafeAltitude(in); got != want {
			t.Errorf("SafeAltitude(%v) = %v want %v", in, got, want)
		}
	}
}

// TestSampler checks a sampler answers as Elevation does, inside a tile,
// across tiles, outside them and on a broken tile, and that a nil DB's
// sampler has no data.
func TestSampler(t *testing.T) {
	d := synthetic(t)
	s := d.Sampler()
	for _, p := range []geo.LatLon{
		peak, {Lat: -33.2, Lon: 151.2}, {Lat: -33.5, Lon: 151.5 + 0.5/120},
		{Lat: -33.5, Lon: 152.5}, {Lat: -33.4, Lon: 151.3}, {Lat: -34.5, Lon: 151.5}, peak,
		{Lat: -33 - 10.0/120, Lon: 151 + 10.0/120},
	} {
		wv, wok := d.Elevation(p)
		gv, gok := s(p)
		if wv != gv || wok != gok {
			t.Errorf("%v: sampler %v %v, Elevation %v %v", p, gv, gok, wv, wok)
		}
	}
	var nilDB *DB
	if _, ok := nilDB.Sampler()(peak); ok {
		t.Error("nil DB has data")
	}
}

func BenchmarkElevation(b *testing.B) {
	d := synthetic(b)
	p := geo.LatLon{Lat: -33.4, Lon: 151.3}
	for b.Loop() {
		d.Elevation(p)
	}
}

func BenchmarkSampler(b *testing.B) {
	d := synthetic(b)
	s := d.Sampler()
	p := geo.LatLon{Lat: -33.4, Lon: 151.3}
	for b.Loop() {
		s(p)
	}
}

func TestFineTileEviction(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"S34E151.hgt", "S34E152.hgt", "S34E153.hgt"} {
		if err := WriteHGT(filepath.Join(dir, name), 11, func(r, c int) int16 { return 50 }); err != nil {
			t.Fatal(err)
		}
	}
	d, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	d.MaxFineTiles = 1
	for lon := 151.5; lon < 154; lon++ {
		if _, ok := d.Elevation(geo.LatLon{Lat: -33.5, Lon: lon}); !ok {
			t.Fatalf("no data at %v", lon)
		}
	}
	if len(d.fine) != 1 || len(d.coarse) != 3 {
		t.Errorf("fine %d coarse %d", len(d.fine), len(d.coarse))
	}
	// coarse grids stay available after eviction
	if _, ok := d.MaxNear(geo.LatLon{Lat: -33.5, Lon: 151.5}); !ok {
		t.Error("coarse lost")
	}
}
