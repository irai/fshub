package flightctl

import (
	"math"
	"testing"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// bumpy is an airport on ground that rises gently to the east, with a
// building, a pit and noise on its runways, as the terrain data has them, and
// the sea to the south.
func bumpy() (rs []strip, elev func(geo.LatLon) (float64, bool), true0 func(geo.LatLon) float64) {
	o := geo.LatLon{Lat: 10, Lon: 20}
	end := func(brg, nm float64) geo.LatLon { return geo.Destination(o, brg, nm) }
	w := &navdb.Waypoint{Ident: "XMPA", Kind: navdb.Airport, Pos: o, Runways: []navdb.Runway{{Name: "09/27", LengthFt: 8500}, {Name: "18/36", LengthFt: 8500}}}
	rs = strips(w, map[string]geo.LatLon{"RW09": end(270, 0.7), "RW27": end(90, 0.7), "RW18": end(0, 0.7), "RW36": end(180, 0.7)})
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
	at := levelled(elev, rs)
	for _, r := range rs {
		e := r.ends[0]
		a, _ := at(e.at(0, 0))
		b, _ := at(e.at(r.longFt, 0))
		for ft := 0.0; ft <= r.longFt; ft += 100 {
			want := a + (b-a)*ft/r.longFt
			for _, right := range []float64{-r.half, 0, r.half} {
				if got, ok := at(e.at(ft, right)); !ok || math.Abs(got-want) > 1 {
					t.Fatalf("%s: %.1f ft at %.0f ft along and %.0f across, want %.1f", e.name, got, ft, right, want)
				}
			}
			if d := want - ground(e.at(ft, 0)); math.Abs(d) > 12 {
				t.Fatalf("%s: %.0f ft off the ground at %.0f ft along", e.name, d, ft)
			}
		}
	}
	// the ground meets it without a step, and is itself again further out
	last, _ := at(rs[0].ends[0].at(1000, 0))
	for right := 0.0; right < 4000; right += 25 {
		ft, _ := at(rs[0].ends[0].at(1000, -right))
		if math.Abs(ft-last) > 12 {
			t.Fatalf("a step of %.0f ft, %.0f ft from the runway", ft-last, right)
		}
		last = ft
	}
	far, sea := geo.Destination(rs[0].ends[0].thr, 300, 1), geo.Destination(rs[1].ends[1].thr, 180, 0.6)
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
	at := levelled(func(geo.LatLon) (float64, bool) { return 0, false }, rs)
	if _, ok := at(rs[0].ends[0].thr); ok {
		t.Error("ground where there is no data")
	}
}

// The sign is at the start of the runway and off the runway.
func TestSignBox(t *testing.T) {
	const x, y, w = 300, 200, 30
	start := spot{x: x, y: y, ok: true}
	for _, tt := range []struct {
		name  string
		on    spot
		above bool
		side  int // -1 left, 1 right
	}{
		{"across, to the right", spot{x: 400, y: 198, ok: true}, true, 0},
		{"across, to the left", spot{x: 200, y: 202, ok: true}, true, 0},
		{"straight up", spot{x: 300, y: 150, ok: true}, false, 1},
		{"up, leaning right", spot{x: 330, y: 150, ok: true}, false, -1},
		{"up, leaning left", spot{x: 270, y: 150, ok: true}, false, 1},
		{"the rest out of the picture", spot{}, true, 0},
	} {
		b, post := signBox(x, y, w, start, tt.on)
		if above := b.Max.Y < y; above != tt.above {
			t.Errorf("%s: box %v above %v", tt.name, b, above)
		}
		if tt.side > 0 && b.Min.X <= x || tt.side < 0 && b.Max.X >= x {
			t.Errorf("%s: box %v on the wrong side", tt.name, b)
		}
		if b.Dx() != w || post.Empty() {
			t.Errorf("%s: box %v post %v", tt.name, b, post)
		}
	}
}
