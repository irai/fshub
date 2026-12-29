package relief

import (
	"image"
	"image/color"
	"math"
	"testing"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
)

var (
	red    = color.RGBA{0xff, 0, 0, 0xff}
	yellow = color.RGBA{0xff, 0xff, 0, 0xff}
	here   = geo.LatLon{Lat: -33.9, Lon: 151}
)

// slope rises 1000 ft per NM to the north of here.
func slope(p geo.LatLon) (float64, bool) { return (p.Lat - here.Lat) * 60 * 1000, true }

func newMap() Map { return Map{Here: here, X: 50, Y: 50, PxPerNM: 10} }

// TestRelativeBands draws a slope rising north: yellow then red going up
// the screen, black below, with mixed pixels only along the two edges.
func TestRelativeBands(t *testing.T) {
	c := gfx.New(100, 100)
	newMap().Draw(c, c.Bounds(), slope, Relative(1030, red, yellow, color.RGBA{}))
	// the aircraft at 1030 ft: yellow from 30 ft to 930 ft (y 50 to 41),
	// red above; each edge crosses the middle of a pixel
	for _, tc := range []struct {
		y    int
		want color.RGBA
	}{{20, red}, {45, yellow}, {70, gfx.Black}} {
		if got := c.Img.RGBAAt(50, tc.y); got != tc.want {
			t.Errorf("y %d: %v, want %v", tc.y, got, tc.want)
		}
	}
	// one row of mixed pixels at each edge, none elsewhere
	mixed := 0
	for y := 0; y < 100; y++ {
		if p := c.Img.RGBAAt(50, y); p != red && p != yellow && p != gfx.Black {
			mixed++
		}
	}
	if mixed == 0 || mixed > 4 {
		t.Errorf("%d mixed pixels across two edges", mixed)
	}
}

// TestConservativePeak keeps a lone peak, one height sample high, drawn:
// mixing between grid points alone would smooth it below the aircraft.
func TestConservativePeak(t *testing.T) {
	peak := func(p geo.LatLon) (float64, bool) {
		if geo.Distance(here, p) < 0.3 { // narrower than the grid, wider than its four samples' spacing
			return 3000, true
		}
		return 0, true
	}
	count := func(m Map) int {
		c := gfx.New(100, 100)
		m.Draw(c, c.Bounds(), peak, Relative(3050, red, yellow, color.RGBA{}))
		n := 0
		for y := 0; y < 100; y++ {
			for x := 0; x < 100; x++ {
				if c.Img.RGBAAt(x, y) == red {
					n++
				}
			}
		}
		return n
	}
	m := newMap()
	m.PxPerNM = 3 // grid points about 1 NM apart, wider than the peak
	m.Conservative = true
	if n := count(m); n == 0 {
		t.Error("conservative: the peak is not drawn")
	}
}

// TestNoData leaves the canvas as it is where there is no terrain, and
// only inside In.
func TestNoData(t *testing.T) {
	c := gfx.New(100, 100)
	c.Fill(c.Bounds(), gfx.Blue)
	none := func(geo.LatLon) (float64, bool) { return 0, false }
	newMap().Draw(c, c.Bounds(), none, Relative(0, red, yellow, gfx.Black))
	if got := c.Img.RGBAAt(50, 50); got != gfx.Blue {
		t.Errorf("no data: %v", got)
	}
	m := newMap()
	m.In = func(x, y float64) bool { return x < 50 }
	m.Draw(c, c.Bounds(), slope, Relative(1000, red, yellow, gfx.Black))
	if got := c.Img.RGBAAt(75, 20); got != gfx.Blue {
		t.Errorf("outside In: %v", got)
	}
	if got := c.Img.RGBAAt(25, 20); got != red {
		t.Errorf("inside In: %v", got)
	}
}

// TestHillShade lights ground facing the top of the screen, where the
// light comes from, more than ground facing the bottom, and leaves flat
// ground as its colour.
func TestHillShade(t *testing.T) {
	grey := func(float64) color.RGBA { return color.RGBA{0x80, 0x80, 0x80, 0xff} }
	draw := func(elev Elev) uint8 {
		c := gfx.New(100, 100)
		m := newMap()
		m.Relief = ReliefTopo
		m.Draw(c, c.Bounds(), elev, grey)
		return c.Img.RGBAAt(50, 50).R
	}
	// rising to the north, the ground faces south (the bottom of a north
	// up map); falling to the north, it faces north
	facesNorth := func(p geo.LatLon) (float64, bool) { h, _ := slope(p); return 5000 - h, true }
	facesSouth := func(p geo.LatLon) (float64, bool) { h, _ := slope(p); return 5000 + h, true }
	flat := func(geo.LatLon) (float64, bool) { return 2000, true }
	n, s, f := draw(facesNorth), draw(facesSouth), draw(flat)
	if !(n > f && f > s) {
		t.Errorf("facing north %d, flat %d, facing south %d: want lightest to darkest", n, f, s)
	}
	if f != 0x80 {
		t.Errorf("flat ground %d, want its colour 128", f)
	}
	// the sea is flat, though the data has the sea bed under it
	bed := func(p geo.LatLon) (float64, bool) { h, _ := slope(p); return h - 9000, true }
	if s := draw(bed); s != 0x80 {
		t.Errorf("sea %d, want its colour 128", s)
	}
}

// TestLight keeps the light of the 3D view useful at every slope: ground
// facing the light is brighter than flat ground and ground facing away
// darker, and mountain sides do not all go to one brightness.
func TestLight(t *testing.T) {
	at := func(ar float64) float64 { return light(0, ar, 0, 5) }
	if f := at(0); math.Abs(f-1) > 1e-9 {
		t.Errorf("flat ground %.3f, want 1", f)
	}
	last := at(-0.05) // facing right, away from the light
	for _, s := range []float64{0.2, 0.5, 1} {
		k := at(-s)
		if k >= last-0.01 || k < ambient*0.9 {
			t.Errorf("slope %.2f away from the light: %.3f after %.3f", s, k, last)
		}
		last = k
	}
	if at(0.3) <= 1 {
		t.Errorf("slope facing the light %.3f, want above 1", at(0.3))
	}
	if hollow, crest := light(0, 0, -0.1, 5), light(0, 0, 0.1, 5); hollow >= 1 || crest <= 1 {
		t.Errorf("hollow %.3f, crest %.3f, want below and above 1", hollow, crest)
	}
}

// TestGroundBehindAHill draws a red ridge with green ground behind it: the
// ground just above the ridge line is its own colour, not a mix with the
// ridge's, which shows as blocks along the ridges.
func TestGroundBehindAHill(t *testing.T) {
	ridge := func(p geo.LatLon) (float64, bool) {
		if d := geo.Distance(here, p); d > 2 && d < 2.5 {
			return 2000, true
		}
		return 100, true
	}
	c := gfx.New(100, 200)
	v := View{Here: here, AltFt: 5000, CX: 50, CY: 20, PxPerDeg: 10, FarNM: 20, Steps: 60, NearNM: 0.02,
		Ground: func(ft float64) color.RGBA {
			if ft > 1500 {
				return red
			}
			return color.RGBA{0, 0x80, 0, 0xff}
		}}
	v.Draw(c, ridge)
	ground, mixed, seen := 0, 0, false
	for y := 199; y > 0; y-- { // from the bottom up
		p := c.Img.RGBAAt(50, y)
		switch {
		case p.R > 0x60 && p.G < 8:
			seen, ground = true, 0
		case seen && p.R < 8:
			ground++
		case seen && ground == 0:
			mixed++
		}
	}
	if !seen || ground < 10 || mixed > 2 {
		t.Errorf("ridge seen %v, %d rows of ground above it, %d mixed rows between", seen, ground, mixed)
	}
}

// TestView draws synthetic vision over flat ground with a ridge ahead
// higher than the aircraft: ground below the horizon, the ridge above it,
// and sky (the canvas) above the ridge.
func TestView(t *testing.T) {
	ridge := func(p geo.LatLon) (float64, bool) {
		if geo.Distance(here, p) > 4 && geo.Distance(here, p) < 6 && math.Abs(geo.Norm180(geo.Bearing(here, p))) < 3 {
			return 3000, true
		}
		return 100, true
	}
	c := gfx.New(200, 200)
	c.Fill(c.Bounds(), gfx.Blue)
	v := View{Here: here, AltFt: 1500, CX: 100, CY: 100, PxPerDeg: 10, FarNM: 20, Steps: 100, NearNM: 0.02,
		Ground: Ramp([]Stop{{0, color.RGBA{0, 0x80, 0, 0xff}}, {5000, color.RGBA{0x80, 0x60, 0x20, 0xff}}}),
		Water:  gfx.Blue, Haze: color.RGBA{0x80, 0x80, 0x80, 0xff}}
	if !v.Draw(c, ridge) {
		t.Fatal("nothing drawn")
	}
	if got := c.Img.RGBAAt(100, 150); got == gfx.Blue {
		t.Error("no ground below the horizon")
	}
	// the ridge top: atan(1500/(4·6076)) = 3.5° above the horizon, 35 px
	if got := c.Img.RGBAAt(100, 75); got == gfx.Blue {
		t.Error("the ridge does not stand above the horizon")
	}
	if got := c.Img.RGBAAt(100, 40); got != gfx.Blue {
		t.Errorf("sky above the ridge is %v", got)
	}
	if got := c.Img.RGBAAt(10, 75); got != gfx.Blue {
		t.Errorf("sky beside the ridge is %v", got)
	}
	// no data: nothing drawn
	if v.Draw(gfx.New(10, 10), func(geo.LatLon) (float64, bool) { return 0, false }) {
		t.Error("drew without data")
	}
}

// BenchmarkMap times a map of 500 x 650 pixels.
func BenchmarkMap(b *testing.B) {
	c := gfx.New(500, 650)
	m := Map{Here: here, X: 250, Y: 480, PxPerNM: 15, Relief: ReliefTopo}
	col := Ramp([]Stop{{0, color.RGBA{0x1c, 0x44, 0x1e, 0xff}}, {9000, color.RGBA{0x76, 0x5c, 0x44, 0xff}}})
	wave := func(p geo.LatLon) (float64, bool) {
		return 2000 + 1500*math.Sin(p.Lat*300)*math.Cos(p.Lon*250), true
	}
	for b.Loop() {
		m.Draw(c, image.Rect(0, 0, 500, 650), wave, col)
	}
}

// TestAtanDeg checks the view's arctangent against math.Atan over the
// slopes a view sees, steep ones included: within 0.001 degree, a
// hundredth of a pixel at 10 pixels a degree.
func TestAtanDeg(t *testing.T) {
	for x := -50.0; x <= 50; x += 0.0137 {
		if d := math.Abs(atanDeg(x) - math.Atan(x)*180/math.Pi); d > 0.001 {
			t.Fatalf("atanDeg(%g) is %g degrees out", x, d)
		}
	}
}

// TestPackedMix checks the packed pixel arithmetic against the channel by
// channel sums it stands for.
func TestPackedMix(t *testing.T) {
	a, b := pack(color.RGBA{10, 200, 30, 255}), pack(color.RGBA{250, 0, 128, 255})
	for _, tc := range []struct{ t, want uint32 }{{0, a}, {256, b}, {128, pack(color.RGBA{130, 100, 79, 255})}} {
		if got := mix(a, b, tc.t); got != tc.want {
			t.Errorf("mix t %d: %08x, want %08x", tc.t, got, tc.want)
		}
	}
	half := mul(pack(color.RGBA{200, 100, 50, 255}), 128) // half covered
	if got, want := over(half, pack(color.RGBA{0, 0, 255, 255})), pack(color.RGBA{100, 50, 152, 255}); got != want {
		t.Errorf("over: %08x, want %08x", got, want)
	}
}

// TestInside checks inside against stepping through every point.
func TestInside(t *testing.T) {
	for v := int64(-12); v <= 12; v++ {
		for dv := int64(-4); dv <= 4; dv++ {
			for _, n := range []int64{0, 1, 5, 9} {
				lo, hi := inside(v, dv, 7, n)
				for i := int64(0); i < n; i++ {
					p := v + i*dv
					if want, got := p >= 0 && p < 7, i >= lo && i < hi; want != got {
						t.Fatalf("inside(%d, %d, 7, %d) = %d, %d: step %d", v, dv, n, lo, hi, i)
					}
				}
			}
		}
	}
}
