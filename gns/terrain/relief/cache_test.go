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
// yellow band and with a round edge, through a cache: the first frame and
// a kept one look as Map.Draw draws it, and the kept one looks up no
// terrain.
func TestCacheSameAsDraw(t *testing.T) {
	m := Map{Here: here, X: 60, Y: 60, PxPerNM: 10, Relief: ReliefRelative, Conservative: true,
		In: func(x, y float64) bool { return (x-60)*(x-60)+(y-60)*(y-60) <= 50*50 }}
	col := Relative(1800, red, yellow, color.RGBA{})
	e := &counted{}
	want := gfx.NewScaled(120, 120, 2)
	background(want)
	m.Draw(want, want.Bounds(), e.elev, col)

	k := &Cache{}
	for frame := 0; frame < 2; frame++ {
		e.n = 0
		got := gfx.NewScaled(120, 120, 2)
		background(got)
		k.Draw(got, got.Bounds(), m, Key{AltFt: 1800}, e.elev, col)
		if d := maxDiff(got, want); d > 1 {
			t.Errorf("frame %d: a channel is %d from Map.Draw's", frame, d)
		}
		if frame == 1 && e.n != 0 {
			t.Errorf("kept frame: %d lookups", e.n)
		}
	}
}

// TestCacheRedraws draws a map again when it has moved half a pixel,
// turned, the altitude has changed, or the terrain is old, and keeps it
// otherwise.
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
		{"moved 1 px", func(m *Map, _ *Key, _ *clock) { m.Here = north(0.1) }, true},
		{"turned 0.1°", func(m *Map, _ *Key, _ *clock) { m.Up = 0.1 }, false},
		{"turned 0.5°", func(m *Map, _ *Key, _ *clock) { m.Up = 359.5 }, true},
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
