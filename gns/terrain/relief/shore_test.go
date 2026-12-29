package relief

import (
	"image/color"
	"math"
	"testing"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
)

// coast is low land with a deep sea bed beside it, divided by a straight
// shore from south-west to north-east, 3 NM north of here.
func coast(p geo.LatLon) (float64, bool) {
	if off := shoreOff(p); off > 0 {
		return -off * 400, true // the sea bed
	}
	return math.Min(30, -shoreOff(p)*200) + 3.3, true
}

// shoreOff is how far p is past the shore, NM.
func shoreOff(p geo.LatLon) float64 {
	n, e := (p.Lat-here.Lat)*60, (p.Lon-here.Lon)*60*math.Cos(geo.Rad(here.Lat))
	return (n - 3 - 0.5*e) / math.Hypot(1, 0.5)
}

func shoreView(from geo.LatLon) View {
	return View{Here: from, AltFt: 3500, Pitch: -9, CX: 320, CY: 180, PxPerDeg: 11, Focal: 628, FarNM: 25, Steps: 180, NearNM: 0.02,
		ShadeTolNM: 0.1, Exaggeration: 5, Ground: Ramp([]Stop{{0, color.RGBA{0, 0x80, 0, 0xff}}, {4000, color.RGBA{0x80, 0x60, 0x20, 0xff}}}),
		Water: gfx.Blue, Haze: color.RGBA{0x80, 0x80, 0x80, 0xff}, HazeMax: 0.3}
}

// TestShoreIsSteady flies towards a shore. In every frame the shore is where
// it is on the earth to two pixels, all along it, whatever the grids were
// built round, and nothing behind the ground shows through at the water's
// edge.
func TestShoreIsSteady(t *testing.T) {
	k := &Cache{}
	lowest, highest := 0.0, 0.0
	for i := range 40 {
		from := geo.Destination(here, 20, float64(i)*0.037)
		v := shoreView(from)
		v.Cache = k
		c := gfx.New(640, 360)
		back := color.RGBA{0xff, 0, 0xff, 0xff}
		c.Fill(c.Bounds(), back)
		if !v.Draw(c, coast) {
			t.Fatal("nothing drawn")
		}
		horizon := int(180 + math.Tan(v.Pitch*math.Pi/180)*v.Focal)
		for x := 40; x < 600; x += 7 {
			// the shore's row in this column, by the maths
			az := math.Atan((float64(x) + 0.5 - v.CX) / v.Focal)
			lo, hi := 0.1, 20.0
			for range 40 {
				mid := (lo + hi) / 2
				if shoreOff(geo.Destination(from, az*180/math.Pi, mid)) > 0 {
					hi = mid
				} else {
					lo = mid
				}
			}
			want := 180 + (math.Tan(v.Pitch*math.Pi/180)+v.AltFt/(lo*ftPerNM)/math.Cos(az))*v.Focal
			row := 359
			for ; row > horizon; row-- {
				p := c.Img.RGBAAt(x, row)
				if p.R > 0xc0 && p.B > 0xc0 {
					t.Fatalf("frame %d: the background shows at %d, %d", i, x, row)
				}
				if p.B > p.G {
					break
				}
			}
			off := float64(row+1) - want // the top of the land
			lowest, highest = math.Min(lowest, off), math.Max(highest, off)
		}
	}
	t.Logf("the shore is drawn %.1f to %.1f rows from its place", lowest, highest)
	if lowest < -2.2 || highest > 2.2 {
		t.Errorf("the shore is drawn %.1f to %.1f rows from its place", lowest, highest)
	}
}

// TestGridsStayOnTheEarth builds the grids round two places: at the same
// point of the earth both hold the same ground.
func TestGridsStayOnTheEarth(t *testing.T) {
	bumps := func(p geo.LatLon) (float64, bool) {
		return 500 + 300*math.Sin(p.Lat*900)*math.Cos(p.Lon*700), true
	}
	there := geo.Destination(here, 63, 0.37)
	a := newPyramid(bumps, geo.NewLocal(here, 0.1), 25, minGridStep, 0)
	b := newPyramid(bumps, geo.NewLocal(there, 0.1), 25, minGridStep, 0)
	o := geo.NewLocal(there, 0.1).O
	dn := (o.Lat - here.Lat) * 60
	de := (o.Lon - here.Lon) * 60 * math.Cos(geo.Rad(here.Lat))
	for l := range a.levels {
		r := a.levels[l].spacing * 8
		for _, q := range [][2]float64{{0, r}, {r, 0.3 * r}, {-0.7 * r, -r}, {0.2 * r, -0.4 * r}} {
			p, ok := a.at(q[0]+de, q[1]+dn, float64(l))
			w, ok2 := b.at(q[0], q[1], float64(l))
			if !ok || !ok2 || math.Abs(float64(p.h-w.h)) > 6 {
				t.Errorf("level %d at %.2f: %.0f ft, and %.0f from the other place", l, q, p.h, w.h)
			}
		}
	}
}

func TestSurface(t *testing.T) {
	for _, tc := range []struct{ ft, alt, want float64 }{
		{-300, 3500, 0},     // the sea bed
		{120, 3500, 120},    // land
		{-1300, -800, -820}, // over the Dead Sea's shore
		{-1300, -1290, -1300},
	} {
		if got := Surface(tc.ft, tc.alt); got != tc.want {
			t.Errorf("%.0f ft from %.0f: %.0f, want %.0f", tc.ft, tc.alt, got, tc.want)
		}
	}
}

// TestMapShoreIsSteady moves and turns a topographic map over a coast of
// bays. The shore is drawn where it is on the earth, whichever way the map's
// own grid falls, and steadier than from that grid's heights.
func TestMapShoreIsSteady(t *testing.T) {
	// past is how far p is into the sea, NM
	past := func(p geo.LatLon) float64 {
		n, e := (p.Lat-here.Lat)*60, (p.Lon-here.Lon)*60*math.Cos(geo.Rad(here.Lat))
		return n - 0.3*math.Sin(e*4)
	}
	elev := func(p geo.LatLon) (float64, bool) {
		if d := past(p); d > 0 {
			return -d * 600, true // a deep sea bed
		} else {
			return 3.3 - d*20, true // low land
		}
	}
	land, sea := color.RGBA{0, 0x80, 0, 0xff}, color.RGBA{0, 0, 0x83, 0xff}
	worst := func(fixed bool) float64 {
		out := 0.0
		for i := range 9 {
			m := Map{Here: geo.Destination(here, 70, float64(i)*0.021), X: 150, Y: 150, Up: float64(i) * 7, PxPerNM: 45, Relief: ReliefTopo}
			col := func(ft float64) color.RGBA {
				if ft <= 0 {
					return sea
				}
				return land
			}
			if fixed {
				m.Sea = sea
				col = func(float64) color.RGBA { return land }
			}
			c := gfx.New(300, 300)
			m.Draw(c, c.Bounds(), elev, col)
			for y := 0; y < 300; y++ {
				for x := 0; x < 300; x++ {
					rt, up := (float64(x)+0.5-m.X)/m.PxPerNM, (m.Y-float64(y)-0.5)/m.PxPerNM
					d := past(geo.Destination(m.Here, m.Up+geo.Deg(math.Atan2(rt, up)), math.Hypot(rt, up)))
					if p := c.Img.RGBAAt(x, y); (p.B > p.G) != (d > 0) {
						out = math.Max(out, math.Abs(d)*m.PxPerNM)
					}
				}
			}
		}
		return out
	}
	fixed, screen := worst(true), worst(false)
	t.Logf("wrong up to %.1f px from the shore; %.1f from the map's grid", fixed, screen)
	if fixed > 2 || fixed > screen/2 {
		t.Errorf("wrong up to %.1f px from the shore; %.1f from the map's grid", fixed, screen)
	}
}
