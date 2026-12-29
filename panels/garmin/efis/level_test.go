package efis

import (
	"math"
	"testing"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gns/terrain/relief"
)

// bumpy is an airport on ground that rises gently to the east, with a
// building, a pit and noise on its runways, as the terrain data has them, and
// the sea to the south.
func bumpy() (rs []Strip, elev func(geo.LatLon) (float64, bool), true0 func(geo.LatLon) float64) {
	o := geo.LatLon{Lat: 10, Lon: 20}
	end := func(brg, nm float64) geo.LatLon { return geo.Destination(o, brg, nm) }
	w := &navdb.Waypoint{Ident: "XMPA", Kind: navdb.Airport, Pos: o, Runways: []navdb.Runway{{Name: "09/27", LengthFt: 8500}, {Name: "18/36", LengthFt: 8500}}}
	rs = Strips(w, map[string]geo.LatLon{"RW09": end(270, 0.7), "RW27": end(90, 0.7), "RW18": end(0, 0.7), "RW36": end(180, 0.7)})
	true0 = func(p geo.LatLon) float64 { return 100 + 10*(p.Lon-o.Lon)*60 }
	return rs, func(p geo.LatLon) (float64, bool) {
		if p.Lat < end(180, 1.2).Lat {
			return 0, true
		}
		ft := true0(p) + 15*math.Sin(p.Lon*9000)*math.Cos(p.Lat*7000)
		if d := geo.Distance(p, end(90, 0.55)); d < 0.08 {
			ft += 220
		}
		if d := geo.Distance(p, end(0, 0.3)); d < 0.05 {
			ft -= 60
		}
		return ft, true
	}, true0
}

// A runway is flat: straight from end to end and level across, at the height
// of most of the ground, whatever bumps the terrain data has.
func TestRunwaysAreFlat(t *testing.T) {
	rs, elev, ground := bumpy()
	at := Level(elev, rs)
	for _, r := range rs {
		e := r.Ends[0]
		a, _ := at(e.At(0, 0))
		b, _ := at(e.At(r.LongFt, 0))
		for ft := 0.0; ft <= r.LongFt; ft += 100 {
			want := a + (b-a)*ft/r.LongFt
			for _, right := range []float64{-r.HalfFt, 0, r.HalfFt} {
				if got, ok := at(e.At(ft, right)); !ok || math.Abs(got-want) > 1 {
					t.Fatalf("%s: %.1f ft at %.0f ft along and %.0f across, want %.1f", e.Name, got, ft, right, want)
				}
			}
			if d := want - ground(e.At(ft, 0)); math.Abs(d) > 12 {
				t.Fatalf("%s: %.0f ft off the ground at %.0f ft along", e.Name, d, ft)
			}
		}
	}
	// the ground meets it without a step, and is itself again further out
	last, _ := at(rs[0].Ends[0].At(1000, 0))
	for right := 0.0; right < 4000; right += 25 {
		ft, _ := at(rs[0].Ends[0].At(1000, -right))
		if math.Abs(ft-last) > 12 {
			t.Fatalf("a step of %.0f ft, %.0f ft from the runway", ft-last, right)
		}
		last = ft
	}
	far, sea := geo.Destination(rs[0].Ends[0].Threshold, 300, 1), geo.Destination(rs[1].Ends[1].Threshold, 180, 0.6)
	for _, p := range []geo.LatLon{far, sea} {
		want, _ := elev(p)
		if got, _ := at(p); got != want {
			t.Errorf("the ground away from the runways is %.0f ft, want %.0f", got, want)
		}
	}
}

// Without terrain data there is nothing to level.
func TestLevelWithoutTerrain(t *testing.T) {
	rs, _, _ := bumpy()
	at := Level(func(geo.LatLon) (float64, bool) { return 0, false }, rs)
	if _, ok := at(rs[0].Ends[0].Threshold); ok {
		t.Error("ground where there is no data")
	}
}

// BenchmarkLevel is a frame of synthetic vision in flight near an airport,
// the terrain read afresh every 2 seconds as the cache does, with the ground
// as it is and made level.
func BenchmarkLevel(b *testing.B) {
	rs, elev, _ := bumpy()
	for _, on := range []bool{false, true} {
		b.Run(map[bool]string{false: "as it is", true: "level"}[on], func(b *testing.B) {
			var cache relief.Cache
			c := gfx.New(640, 480)
			for b.Loop() {
				s := SVT{OK: true, Here: geo.Destination(rs[0].Ends[0].Threshold, 200, 2), AltFt: 1100, HeadingTrue: 20,
					CX: 320, CY: 180, PxPerDeg: 12, Terrain: elev, Cache: &cache}
				if on {
					s.Terrain = Level(elev, rs)
				}
				s.DrawTerrain(c)
				s.Runways(c, rs, "", "")
			}
		})
	}
}
