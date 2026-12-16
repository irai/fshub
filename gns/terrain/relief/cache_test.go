package relief

import (
	"image/color"
	"math"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
)

// counted is terrain that counts its lookups: a ridge running east to
// west, so a map has slopes, colour edges and hill shading.
type counted struct{ n int }

func (e *counted) elev(p geo.LatLon) (float64, bool) {
	e.n++
	return 1500 + 1200*math.Sin((p.Lat-here.Lat)*60*2) + 300*math.Cos((p.Lon-here.Lon)*60*3), true
}

// clock is a test clock.
type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

// background fills a canvas with a pattern, so a test sees how terrain
// with transparent parts is laid over it.
func background(c *gfx.Canvas) {
	c.Fill(c.Bounds(), gfx.Blue)
	for y := 0; y < c.H(); y += 10 {
		r := c.Bounds()
		r.Min.Y, r.Max.Y = y, y+3
		c.Fill(r, gfx.White)
	}
}

// maxDiff is the largest difference of a channel between two canvases.
func maxDiff(a, b *gfx.Canvas) int {
	d := 0
	for i := range a.Img.Pix {
		d = max(d, int(a.Img.Pix[i])-int(b.Img.Pix[i]), int(b.Img.Pix[i])-int(a.Img.Pix[i]))
	}
	return d
}

// TestCacheSameAsDraw draws a relative map, transparent below the
// yellow band and with a round edge, through a cache: the first frame
// looks as Map.Draw draws it, and a kept one is the same as the first and
// looks up no terrain. Near the round edge they may differ: the kept layer
// has terrain beyond the edge, so it shades the edge from both sides and
// a peak just beyond it widens the colour bands inside, where Map.Draw
// alone sees no terrain past the edge. The edge is the same. Inside, a
// band edge can move by a hundredth of a pixel (the grid's exact
// positions are anchored at the layer's corner), which flips a pixel's
// anti-aliasing by a quarter step: a few pixels differ, none by much on
// average.
func TestCacheSameAsDraw(t *testing.T) {
	m := Map{Here: here, X: 60, Y: 60, PxPerNM: 10, Relief: ReliefRelative, Conservative: true,
		In: func(x, y float64) bool { return (x-60)*(x-60)+(y-60)*(y-60) <= 50*50 }}
	col := Relative(1800, red, yellow, color.RGBA{})
	e := &counted{}
	want := gfx.NewScaled(120, 120, 2)
	background(want)
	m.Draw(want, want.Bounds(), e.elev, col)

	k := &Cache{}
	var first *gfx.Canvas
	for frame := 0; frame < 2; frame++ {
		e.n = 0
		got := gfx.NewScaled(120, 120, 2)
		background(got)
		k.Draw(got, got.Bounds(), m, Key{AltFt: 1800}, e.elev, col)
		// two grid cells in from the edge: few pixels off, little on
		// average; outside the edge: nothing drawn
		off, n, edge := 0, 0, 0
		sum := 0.0
		for py := 0; py < 240; py++ {
			for px := 0; px < 240; px++ {
				x, y := (float64(px)+0.5)/2-60, (float64(py)+0.5)/2-60
				g, w := got.Img.RGBAAt(px, py), want.Img.RGBAAt(px, py)
				switch d := math.Hypot(x, y); {
				case d <= 50-12:
					n++
					sum += float64(chanDiff(g, w))
					if chanDiff(g, w) > 2 {
						off++
					}
				case d > 50:
					if g != w {
						edge++
					}
				}
			}
		}
		if float64(off) > 0.01*float64(n) || sum/float64(n) > 0.3 || edge > 0 {
			t.Errorf("frame %d: inside, %d of %d pixels off, mean %.2f; %d pixels drawn outside the edge", frame, off, n, sum/float64(n), edge)
		}
		if frame == 0 {
			first = got
		} else if d := maxDiff(got, first); d != 0 || e.n != 0 {
			t.Errorf("kept frame: %d from the first, %d lookups", d, e.n)
		}
	}
}

// chanDiff is the largest difference of a channel between two colours.
func chanDiff(a, b color.RGBA) int {
	d := func(x, y uint8) int { return max(int(x)-int(y), int(y)-int(x)) }
	return max(d(a.R, b.R), d(a.G, b.G), d(a.B, b.B), d(a.A, b.A))
}

// TestCacheRedraws draws a map again when it has moved or turned further
// than a kept layer reaches, the altitude has changed, or the terrain is
// old, and keeps it otherwise.
func TestCacheRedraws(t *testing.T) {
	base := Map{Here: here, X: 50, Y: 50, PxPerNM: 10, Relief: ReliefTopo}
	north := func(nm float64) geo.LatLon { return geo.LatLon{Lat: here.Lat + nm/60, Lon: here.Lon} }
	for _, tc := range []struct {
		name   string
		change func(m *Map, key *Key, c *clock)
		redraw bool
	}{
		{"same", func(*Map, *Key, *clock) {}, false},
		{"moved 0.3 px", func(m *Map, _ *Key, _ *clock) { m.Here = north(0.03) }, false},
		{"moved 1 px", func(m *Map, _ *Key, _ *clock) { m.Here = north(0.1) }, false},
		{"moved 5 px", func(m *Map, _ *Key, _ *clock) { m.Here = north(0.5) }, true},
		{"turned 0.1°", func(m *Map, _ *Key, _ *clock) { m.Up = 0.1 }, false},
		{"turned 5°", func(m *Map, _ *Key, _ *clock) { m.Up = 355 }, false},
		{"turned 10°", func(m *Map, _ *Key, _ *clock) { m.Up = 10 }, true},
		{"10 ft higher", func(_ *Map, k *Key, _ *clock) { k.AltFt += 10 }, false},
		{"30 ft higher", func(_ *Map, k *Key, _ *clock) { k.AltFt += 30 }, true},
		{"1 s later", func(_ *Map, _ *Key, c *clock) { c.t = c.t.Add(time.Second) }, false},
		{"3 s later", func(_ *Map, _ *Key, c *clock) { c.t = c.t.Add(3 * time.Second) }, true},
		{"zoomed", func(m *Map, _ *Key, _ *clock) { m.PxPerNM = 12 }, true},
		{"another view", func(_ *Map, k *Key, _ *clock) { k.Tag = "arc" }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clk := &clock{t: time.Unix(1e9, 0)}
			k := &Cache{Now: clk.now}
			e := &counted{}
			col := Relative(2000, red, yellow, color.RGBA{})
			c := gfx.New(100, 100)
			m, key := base, Key{AltFt: 2000}
			k.Draw(c, c.Bounds(), m, key, e.elev, col)
			tc.change(&m, &key, clk)
			e.n = 0
			k.Draw(c, c.Bounds(), m, key, e.elev, col)
			if got := e.n > 0; got != tc.redraw {
				t.Errorf("redrawn %v (%d lookups), want %v", got, e.n, tc.redraw)
			}
		})
	}
}

// TestCacheViews keeps two views apart: drawing one does not lose the
// other.
func TestCacheViews(t *testing.T) {
	k := &Cache{}
	e := &counted{}
	col := Relative(2000, red, yellow, color.RGBA{})
	c := gfx.New(100, 100)
	m := Map{Here: here, X: 50, Y: 50, PxPerNM: 10}
	k.Draw(c, c.Bounds(), m, Key{Tag: "360"}, e.elev, col)
	k.Draw(c, c.Bounds(), m, Key{Tag: "arc"}, e.elev, col)
	e.n = 0
	k.Draw(c, c.Bounds(), m, Key{Tag: "360"}, e.elev, col)
	if e.n != 0 {
		t.Errorf("first view drawn again: %d lookups", e.n)
	}
}

// TestViewCache keeps synthetic vision's terrain heights while the
// aircraft flies a little way, and the view drawn from them is the one
// drawn from new heights.
func TestViewCache(t *testing.T) {
	e := &counted{}
	k := &Cache{}
	v := View{Here: here, AltFt: 2500, Heading: 30, CX: 100, CY: 80, PxPerDeg: 8, FarNM: 15, Steps: 90, NearNM: 0.02,
		ShadeTolNM: 0.1, Ground: Ramp([]Stop{{0, color.RGBA{0, 0x80, 0, 0xff}}, {4000, color.RGBA{0x80, 0x60, 0x20, 0xff}}}),
		Water: gfx.Blue, Haze: color.RGBA{0x80, 0x80, 0x80, 0xff}, HazeMax: 0.3}
	v.Cache = k
	if !v.Draw(gfx.New(200, 160), e.elev) {
		t.Fatal("nothing drawn")
	}
	// 0.1 NM on: kept
	v.Here = geo.Destination(here, 30, 0.1)
	e.n = 0
	got := gfx.New(200, 160)
	v.Draw(got, e.elev)
	if e.n != 0 {
		t.Errorf("0.1 NM on: %d lookups", e.n)
	}
	u := v
	u.Cache = nil
	want := gfx.New(200, 160)
	u.Draw(want, e.elev)
	// the grids' points are in other places: the shading differs a little
	var sum float64
	for i := range got.Img.Pix {
		sum += math.Abs(float64(got.Img.Pix[i]) - float64(want.Img.Pix[i]))
	}
	if mean := sum / float64(len(got.Img.Pix)); mean > 2 {
		t.Errorf("kept heights: mean difference %.2f", mean)
	}
	// 0.3 NM on: built again
	v.Here = geo.Destination(here, 30, 0.3)
	e.n = 0
	v.Draw(gfx.New(200, 160), e.elev)
	if e.n == 0 {
		t.Error("0.3 NM on: heights kept")
	}
}

// BenchmarkCache is a frame of a map that has not moved.
func BenchmarkCache(b *testing.B) {
	c := gfx.New(500, 650)
	m := Map{Here: here, X: 250, Y: 480, PxPerNM: 15, Relief: ReliefTopo}
	col := Ramp([]Stop{{0, color.RGBA{0x1c, 0x44, 0x1e, 0xff}}, {9000, color.RGBA{0x76, 0x5c, 0x44, 0xff}}})
	e := &counted{}
	k := &Cache{}
	for b.Loop() {
		k.Draw(c, c.Bounds(), m, Key{}, e.elev, col)
	}
}

// TestCacheTurned turns a map 5? and moves it 2 pixels after its layer
// was drawn: the frame made from the layer looks as the map drawn afresh
// does, on a round map and on a square one whose corners the layer must
// reach, and no terrain is looked up. Turning the wrong way would put
// the terrain 8 pixels out at the edge of the map.
func TestCacheTurned(t *testing.T) {
	for _, round := range []bool{true, false} {
		m := Map{Here: here, X: 60, Y: 70, PxPerNM: 10, Relief: ReliefTopo}
		if round {
			m.In = func(x, y float64) bool { return (x-60)*(x-60)+(y-70)*(y-70) <= 45*45 }
		}
		col := Ramp([]Stop{{0, color.RGBA{0x1c, 0x44, 0x1e, 0xff}}, {3000, color.RGBA{0x76, 0x5c, 0x44, 0xff}}})
		e := &counted{}
		k := &Cache{}
		c := gfx.New(120, 120)
		k.Draw(c, c.Bounds(), m, Key{}, e.elev, col)
		m.Up = 5
		m.Here = geo.Destination(here, 40, 0.2) // 2 px
		e.n = 0
		got := gfx.New(120, 120)
		k.Draw(got, got.Bounds(), m, Key{}, e.elev, col)
		if e.n != 0 {
			t.Errorf("round %v: turned frame drawn again (%d lookups)", round, e.n)
		}
		// the frame against the map drawn afresh turned each way: one pass
		// of mixing softens it a little, and the move is to the nearest
		// pixel or less; turned the wrong way it is far off. The fresh
		// map shades its own border from one side only, so the border is
		// left out.
		mean := func(up float64) float64 {
			w := m
			w.Up = up
			want := gfx.New(120, 120)
			w.Draw(want, want.Bounds(), e.elev, col)
			sum, n := 0.0, 0
			for y := 6; y < 114; y++ {
				for x := 6; x < 114; x++ {
					n++
					sum += float64(chanDiff(got.Img.RGBAAt(x, y), want.Img.RGBAAt(x, y)))
				}
			}
			return sum / float64(n)
		}
		right, wrong := mean(5), mean(-5)
		if right > 5 || wrong < 4*right {
			t.Errorf("round %v: turned frame: mean difference %.2f, turned the wrong way %.2f", round, right, wrong)
		}
	}
}
