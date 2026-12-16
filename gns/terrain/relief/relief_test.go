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
	flat := func(geo.LatLon) (float64, bool) { return 2000, true }
	n, s, f := draw(facesNorth), draw(slope), draw(flat)
	if !(n > f && f > s) {
		t.Errorf("facing north %d, flat %d, facing south %d: want lightest to darkest", n, f, s)
	}
	if f != 0x80 {
		t.Errorf("flat ground %d, want its colour 128", f)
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
