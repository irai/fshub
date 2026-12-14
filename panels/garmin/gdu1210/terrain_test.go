package gdu1210

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/terrain"
	"github.com/irai/fshub/gns/terrain/relief"
)

// hills is a synthetic terrain for the screenshots: sea to the east of
// 151.15°E, and west of it rolling hills with ridges and valleys from sea
// level to about 7000 ft, made of a few octaves of smooth waves so it has
// detail at every map range.
func hills(p geo.LatLon) (float64, bool) {
	if p.Lon > 151.15 {
		return 0, true
	}
	x, y := p.Lon*60, p.Lat*60 // NM-ish
	h := 0.0
	amp, f := 2400.0, 0.08
	for i := 0; i < 9; i++ {
		a := float64(i) * 1.7
		u := x*math.Cos(a) - y*math.Sin(a)
		v := x*math.Sin(a) + y*math.Cos(a)
		w := math.Sin(u*f+float64(i)) * math.Cos(v*f*1.3+2*float64(i))
		if i > 0 {
			w = 1 - 2*math.Abs(w) // ridges
		}
		h += amp * w
		amp *= 0.5
		f *= 2.1
	}
	coast := math.Min(1, (151.15-p.Lon)*20) // falls to the sea at the coast
	return math.Max(0, (h+2800)*coast), true
}

// hillTiles writes hills as SRTM3 tiles round the test position and opens
// them, so a benchmark reads terrain as the display does.
func hillTiles(tb testing.TB) *terrain.DB {
	dir := tb.TempDir()
	const n = 1201
	for _, k := range [][2]int{{-34, 150}, {-34, 151}, {-35, 150}, {-35, 151}} {
		p := filepath.Join(dir, terrain.TileName(geo.LatLon{Lat: float64(k[0]) + 0.5, Lon: float64(k[1]) + 0.5}))
		err := terrain.WriteHGT(p, n, func(r, c int) int16 {
			h, _ := hills(geo.LatLon{Lat: float64(k[0]+1) - float64(r)/(n-1), Lon: float64(k[1]) + float64(c)/(n-1)})
			return int16(math.Round(h / 3.28084))
		})
		if err != nil {
			tb.Fatal(err)
		}
	}
	db, err := terrain.Open(dir)
	if err != nil {
		tb.Fatal(err)
	}
	return db
}

// BenchmarkTerrain times a frame of each terrain display with hills read
// from tiles: with nothing kept between frames (fresh), the frame that
// draws the terrain to keep (first), with the terrain kept and the
// aircraft still (kept), flying straight at 120 knots and
// 500 fpm (cruise), and turning at the standard rate (turn), a frame every
// 200 ms.
func BenchmarkTerrain(b *testing.B) {
	db := hillTiles(b)
	scale := 1
	if s := os.Getenv("GDU_SCALE"); s == "2" {
		scale = 2
	}
	for _, tc := range []struct {
		name  string
		setup func(*state)
	}{
		{"home-svt", func(s *state) {}},
		{"home-nosvt", func(s *state) { s.svt = false }},
		{"map", func(s *state) { s.mfdPage = pageMap }},
		{"map-nosvt", func(s *state) { s.mfdPage, s.svt = pageMap, false }},
		{"map-80", func(s *state) { s.mfdPage, s.rangeNM = pageMap, 80 }},
		{"terrain", func(s *state) { s.mfdPage = pageTerr }},
		{"terrain-nosvt", func(s *state) { s.mfdPage, s.svt = pageTerr, false }},
	} {
		for _, mode := range []string{"fresh", "first", "kept", "cruise", "turn"} {
			b.Run(tc.name+"/"+mode, func(b *testing.B) {
				st := cruise()
				tc.setup(&st)
				var k relief.Cache
				clk := time.Unix(1e9, 0)
				k.Now = func() time.Time { return clk }
				c := gfx.NewScaled(W, H, scale)
				for b.Loop() {
					st.terrain = db.Sampler()
					switch mode {
					case "fresh":
					case "first": // a frame that draws the kept layer
						st.terrCache = &relief.Cache{}
					default:
						st.terrCache = &k
					}
					switch mode {
					case "cruise", "turn":
						clk = clk.Add(200 * time.Millisecond)
						p := geo.Destination(geo.LatLon{Lat: st.gps.Lat, Lon: st.gps.Lon}, float64(st.gps.TrackTrue), 120*0.2/3600)
						st.gps.Lat, st.gps.Lon = p.Lat, p.Lon
						st.air.AltIndFt += 500 * 0.2 / 60
						if mode == "turn" {
							st.gps.TrackTrue = float32(geo.Norm360(float64(st.gps.TrackTrue) + 0.6))
							st.att.HeadingTrue = st.gps.TrackTrue
						}
					}
					render(c, st)
				}
			})
		}
	}
}

// TestTerrainScreens draws every terrain display with hills: the map's
// topographic shading, the terrain page and the HSI map's relative
// terrain, and synthetic vision.
func TestTerrainScreens(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup func(*state)
	}{
		{"map-topo", func(s *state) { s.mfdPage = pageMap }},
		{"map-topo-80", func(s *state) { s.mfdPage, s.rangeNM = pageMap, 80 }},
		{"map-topo-2", func(s *state) { s.mfdPage, s.rangeNM = pageMap, 2 }},
		{"terrain", func(s *state) { s.mfdPage = pageTerr }},
		{"terrain-5", func(s *state) { s.mfdPage, s.rangeNM = pageTerr, 5 }},
		{"hsi-terrain", func(s *state) { s.hsiTerrain = true }},
		{"svt-low", func(s *state) { s.air.AltIndFt, s.att.HeadingTrue = 6000, 250 }},
		{"svt-bank", func(s *state) { s.air.AltIndFt, s.att.HeadingTrue, s.att.Roll, s.att.Pitch = 6000, 250, -25, 4 }},
		{"svt-high", func(s *state) { s.air.AltIndFt, s.att.HeadingTrue, s.att.Pitch = 11000, 250, -3 }},
	} {
		st := cruise()
		st.terrain = hills
		tc.setup(&st)
		savePNG(t, "gdu1210-terr-"+tc.name+".png", draw(st))
	}
}
