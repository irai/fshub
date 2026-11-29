package gtn625

import (
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/fsconv"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gtn/unit"
	"github.com/irai/fshub/panels/navbus"
)

// FeedTraffic gives the unit the simulator's traffic (TRAFFIC from the sim
// panel) when it is fresh, for the Traffic page. Without it the page shows
// No Data.
func FeedTraffic(port bus.Port, u *unit.Unit) {
	if t, ok := port.Latest(labels.Traffic, 0); ok && time.Since(t.At) < navbus.MaxAge {
		u.SetTraffic(Traffic(fsconv.Traffic(t.Items())))
	}
}

// Traffic converts the simulator's targets for the unit.
func Traffic(ts []fs.TrafficTarget) []unit.Traffic {
	out := make([]unit.Traffic, 0, len(ts))
	for _, t := range ts {
		out = append(out, unit.Traffic{ID: t.ID, Pos: geo.LatLon{Lat: t.Lat, Lon: t.Lon}, AltFt: t.AltFt,
			TrackTrue: t.TrackTrue, GSKt: t.GSKt, VSFpm: t.VSFpm, OnGround: t.OnGround})
	}
	return out
}
