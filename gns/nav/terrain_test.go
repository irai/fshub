package nav

import (
	"math"
	"testing"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

func TestTerrainClearance(t *testing.T) {
	for m, want := range map[Mode]float64{
		ModeENR: 700, ModeOCN: 700, ModeTERM: 350, ModeDPRT: 350,
		ModeLPV: 150, ModeLNAV: 150, ModeMAPR: 150,
	} {
		if got := TerrainClearance(m); got != want {
			t.Errorf("TerrainClearance(%s) = %v, want %v", m, got, want)
		}
	}
}

func TestTerrainAircraft(t *testing.T) {
	s := State{Pos: geo.LatLon{Lat: -34, Lon: 151}, AltFt: 3000, TrackTrue: 45, GSKt: 120}
	a := s.TerrainAircraft(ModeTERM, nil)
	if !math.IsInf(a.AirportNM, 1) || a.ClearanceFt != 350 || a.AltFt != 3000 || a.GSKt != 120 || a.TrackTrue != 45 {
		t.Fatalf("no airport: %+v", a)
	}
	apt := &navdb.Waypoint{Pos: geo.Destination(s.Pos, 0, 1.5)}
	if a := s.TerrainAircraft(ModeENR, apt); math.Abs(a.AirportNM-1.5) > 0.01 {
		t.Fatalf("airport at %.2f NM, want 1.5", a.AirportNM)
	}
}
