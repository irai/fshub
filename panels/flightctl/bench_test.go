package flightctl

import (
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/navbus"
)

// BenchmarkScene draws the outside view over flat ground. The window draws it
// 30 times a second.
func BenchmarkScene(b *testing.B) {
	p := NewWithEnv(&navbus.Env{DB: navdb.Demo()})
	c := gfx.New(W, H)
	now := time.Unix(1, 0)
	for b.Loop() {
		now = now.Add(33 * time.Millisecond)
		p.drawScene(c, now, place{geo.LatLon{Lat: -33.92, Lon: 150.98}, 1200}, angles{hdg: 120}, 0)
	}
}
