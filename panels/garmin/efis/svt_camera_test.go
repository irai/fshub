package efis

import (
	"image/color"
	"math"
	"testing"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
)

// The ground DrawTerrain draws and the points Point gives fall together, in a
// display's picture and in a camera's, where a straight shore is straight.
func TestTerrainAndPointsAgree(t *testing.T) {
	here := geo.LatLon{Lat: 10, Lon: 20}
	shore := geo.Destination(here, 0, 1).Lat
	s := SVT{OK: true, Here: here, AltFt: 1000, Pitch: -9, CX: 320, CY: 180, PxPerDeg: 11,
		Terrain: func(p geo.LatLon) (float64, bool) {
			if p.Lat > shore {
				return 4, true // the lowest land: the data is in metres
			}
			return 0, true // water
		}}
	for _, focal := range []float64{0, 628} {
		s.Focal = focal
		c := gfx.New(640, 360)
		if !s.DrawTerrain(c) {
			t.Fatal("nothing drawn")
		}
		var ys []float64
		for _, east := range []float64{-0.45, -0.2, 0, 0.2, 0.45} {
			az, el, _ := s.Look(geo.LatLon{Lat: shore, Lon: here.Lon + east/60/math.Cos(here.Lat*math.Pi/180)}, 0)
			x, y := s.Point(az, el)
			ys = append(ys, y)
			row := 359 // up from the bottom to the end of the water
			for ; row > 0; row-- {
				if p := c.Img.At(int(x), row).(color.RGBA); p.G > p.B {
					break
				}
			}
			if math.Abs(float64(row)-y) > 6 {
				t.Errorf("focal %.0f, %.2f NM east: the shore is drawn at row %d, its point is at %.0f", focal, east, row, y)
			}
		}
		if bend := math.Abs(ys[0] - ys[2]); focal > 0 && bend > 0.3 {
			t.Errorf("a straight shore bends %.1f px", bend)
		}
	}
}
