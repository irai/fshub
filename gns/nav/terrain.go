package nav

import (
	"math"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gns/terrain"
)

// TerrainClearance returns the caution clearance in feet for
// forward-looking terrain alerts in flight phase m (GNS PG "Minimum Terrain
// Clearance Values", level flight): 700 en route and oceanic, 350 terminal
// and departure, 150 on an approach.
func TerrainClearance(m Mode) float64 {
	switch m {
	case ModeENR, ModeOCN:
		return 700
	case ModeTERM, ModeDPRT:
		return 350
	}
	return 150
}

// TerrainAircraft returns s as terrain.ForwardAlert needs it, in flight
// phase m. airport is the nearest airport, or nil.
func (s State) TerrainAircraft(m Mode, airport *navdb.Waypoint) terrain.Aircraft {
	a := terrain.Aircraft{Pos: s.Pos, AltFt: s.AltFt, TrackTrue: s.TrackTrue, GSKt: s.GSKt,
		ClearanceFt: TerrainClearance(m), AirportNM: math.Inf(1)}
	if airport != nil {
		a.AirportNM = geo.Distance(s.Pos, airport.Pos)
	}
	return a
}
