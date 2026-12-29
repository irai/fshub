package flightctl

import (
	"testing"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/panels/garmin/efis"
)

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

// The end the aircraft comes to, and how far it is off the centre line.
func TestLanding(t *testing.T) {
	thr := geo.LatLon{Lat: 10, Lon: 20}
	far := geo.Destination(thr, 353, 1)
	r := efis.Strip{Ends: [2]efis.RunwayEnd{{Name: "17R", Threshold: far, Course: 173}, {Name: "35L", Threshold: thr, Course: 353}}}
	if e, off := landing(r, geo.Destination(thr, 173, 3), 350); e.Name != "35L" || off > 0.1 {
		t.Errorf("from the south: %s, %.1f° off", e.Name, off)
	}
}
