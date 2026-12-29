package flightctl

import (
	"image"
	"math"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/garmin/efis"
)

// The aircraft moves evenly from frame to frame though its position comes
// 10 times a second and arrives early or late.
func TestMotionIsEven(t *testing.T) {
	var h history[place]
	start := time.UnixMilli(1_800_000_000_000)
	const speed = 1.0 / 60 / 60 / 1000 // degrees of latitude a millisecond, a lot
	late := []int{4, 31, 12, 58, 3, 22, 45, 9}
	const clock = 7_000_000 // the sender's clock is this far ahead
	next := 0
	var last float64
	frame := 33 * time.Millisecond
	for i := 0; i < 90; i++ {
		now := start.Add(time.Duration(i) * frame)
		for { // the samples that have arrived
			sent := float64(next * 100)
			arrive := sent + float64(late[next%len(late)])
			if millis(start)+arrive > millis(now) {
				break
			}
			ms := millis(start) + sent + clock
			h.add(ms, millis(start)+arrive-ms, place{pos: geo.LatLon{Lat: sent * speed}, altFt: 1000})
			next++
		}
		v, ok := h.at(now, mixPlace)
		if i > 30 {
			step := (v.pos.Lat - last) / speed
			if !ok || math.Abs(step-33) > 1.5 {
				t.Fatalf("frame %d: moved %.1f ms worth of flight, want 33", i, step)
			}
		}
		last = v.pos.Lat
	}
	// the samples stop: it is carried on a little, then it stands still
	end := start.Add(90 * frame)
	a, _ := h.at(end.Add(time.Second), mixPlace)
	b, _ := h.at(end.Add(2*time.Second), mixPlace)
	if a != b {
		t.Fatal("still moving with no samples")
	}
}

func TestMixGoesThroughNorthAndTheDateLine(t *testing.T) {
	if a := mixAngles(angles{hdg: 350}, angles{hdg: 10}, 0.5); a.hdg != 0 && a.hdg != 360 {
		t.Errorf("heading %.1f", a.hdg)
	}
	if v := mixPlace(place{pos: geo.LatLon{Lon: 179.9}}, place{pos: geo.LatLon{Lon: -179.9}}, 0.75); math.Abs(v.pos.Lon+179.95) > 1e-6 {
		t.Errorf("longitude %.3f", v.pos.Lon)
	}
}

// The aircraft shown banks the way it does, and stays in the view.
func TestAircraftBanks(t *testing.T) {
	// edges is the height of the leftmost and the rightmost pixel drawn
	edges := func(roll float64) (l, r int, w int) {
		c := gfx.New(W, H)
		var b raster
		cam := axesOf(0, -camDown, 0)
		b.draw(c, viewRect, axesOf(0, 0, roll), cam, cam.f.mul(-camBackM), 628, [2]float64{320, 180})
		box := image.Rectangle{}
		for y := 0; y < H; y++ {
			for x := 0; x < W; x++ {
				if p := c.Img.RGBAAt(x, y); p.R > 60 || p.B > 60 {
					if box.Empty() || x < box.Min.X {
						l = y
					}
					if box.Empty() || x >= box.Max.X {
						r = y
					}
					box = box.Union(image.Rect(x, y, x+1, y+1))
				}
			}
		}
		if !box.In(viewRect) || box.Dx() < 100 {
			t.Fatalf("roll %.0f: drawn in %v", roll, box)
		}
		return l, r, box.Dx()
	}
	if l, r, _ := edges(30); r-l < 60 {
		t.Errorf("30° right: wing tips at %d and %d", l, r)
	}
	if l, r, _ := edges(-30); l-r < 60 {
		t.Errorf("30° left: wing tips at %d and %d", l, r)
	}
	if l, r, w := edges(0); gfx.Abs(l-r) > 2 || w < 200 {
		t.Errorf("wings level: wing tips at %d and %d, %d wide", l, r, w)
	}
}

// A hill hides the ground lines behind it and not those before it.
func TestHillsHideTheGroundBehind(t *testing.T) {
	here := geo.LatLon{Lat: 47, Lon: 11}
	hill := func(p geo.LatLon) (float64, bool) {
		if d := geo.Distance(here, p); d > 2 && d < 2.5 {
			return 4000, true
		}
		return 0, true
	}
	v := efis.SVT{OK: true, Here: here, AltFt: 2000, HeadingTrue: 90, Terrain: hill}
	r := newRidges(v, 6)
	for _, c := range []struct {
		nm   float64
		hide bool
	}{{1, false}, {1.8, false}, {3.5, true}, {5, true}} {
		az, el, nm := v.Look(geo.Destination(here, 95, c.nm), 0)
		if got := r.hide(az, el, nm); got != c.hide {
			t.Errorf("%.1f NM: hidden %v", c.nm, got)
		}
	}
}

// The attitude shown turns no faster than an aircraft can, and a move by the
// instructor is shown at once.
func TestSceneFollows(t *testing.T) {
	var s scene
	now := time.UnixMilli(1000)
	s.follow(now, angles{hdg: 90}, 0)
	now = now.Add(100 * time.Millisecond)
	s.follow(now, angles{hdg: 100, roll: 30, pitch: 5}, 0)
	if math.Abs(s.roll-rollRate/10) > 1e-9 || math.Abs(s.pitch-pitchRate/10) > 1e-9 || s.cam <= 90 || s.cam >= 95 {
		t.Fatalf("roll %.1f pitch %.1f camera %.1f after 0.1 s", s.roll, s.pitch, s.cam)
	}
	s.follow(now.Add(100*time.Millisecond), angles{hdg: 270}, 1)
	if s.cam != 270 || s.roll != 0 {
		t.Fatalf("camera %.0f roll %.0f after a move", s.cam, s.roll)
	}
}
