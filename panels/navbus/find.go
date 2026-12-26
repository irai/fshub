package navbus

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// WaypointQuery is the record of WAYPOINT_FIND (JSON): the ident a pilot has
// spelled, and where the aircraft is.
type WaypointQuery struct {
	Ident string  `json:"i"`
	Lat   float64 `json:"a"`
	Lon   float64 `json:"o"`
}

// FoundWaypoint is one waypoint of the answer to WAYPOINT_FIND, a JSON list:
// those with exactly the ident asked for, nearest first and at most
// MaxFound, or else the first one whose ident starts with it.
type FoundWaypoint struct {
	Ident   string  `json:"i"`
	Region  string  `json:"r,omitempty"`
	Lat     float64 `json:"a"`
	Lon     float64 `json:"o"`
	ElevFt  float64 `json:"e,omitempty"`
	Airport bool    `json:"apt,omitempty"`
}

// MaxFound keeps the answer in one datagram.
const MaxFound = 12

// finder looks idents up at the gateway, so a navigator on any host can
// enter a waypoint before the gateway's lists have reached its host, or when
// they can't. The answer is a command's, by UDP, so it needs no TCP
// connection to the gateway.
func finder(ctx context.Context, port bus.Port) navdb.Finder {
	return func(ident string) ([]*navdb.Waypoint, error) {
		q := WaypointQuery{Ident: ident}
		if s, ok := port.Latest(labels.GPSPosition, 0); ok {
			g := labels.DecodeGPSPosition(s.Rec)
			q.Lat, q.Lon = g.Lat, g.Lon
		}
		b, err := json.Marshal(q)
		if err != nil {
			return nil, err
		}
		cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		res, err := port.Command(cctx, bus.ToRole("sim"), labels.CmdWaypointFind, b)
		if err != nil {
			return nil, err
		}
		if res.Status != labels.StatusOK {
			return nil, errors.New("navbus: " + string(res.Rec))
		}
		var list []FoundWaypoint
		if err := json.Unmarshal(res.Rec, &list); err != nil {
			return nil, err
		}
		ws := make([]*navdb.Waypoint, len(list))
		for i, f := range list {
			ws[i] = &navdb.Waypoint{Ident: f.Ident, Region: f.Region, Pos: geo.LatLon{Lat: f.Lat, Lon: f.Lon}, Kind: navdb.Intersection,
				Source: navdb.SourceSimulator, MagVar: math.NaN()}
			if f.Airport {
				ws[i].Kind, ws[i].ElevFt = navdb.Airport, f.ElevFt
			}
		}
		return ws, nil
	}
}
