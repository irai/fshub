package unit

import (
	"testing"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// Map Setup > Waypoint group defaults observed on the trainer (2026-11-22):
// large airports 150 NM, medium 50, small 20, INT 10, NDB 10, VOR 150.
func TestMapWaypointRanges(t *testing.T) {
	u := newTestUnit(t)
	p := geo.LatLon{Lat: -33.93, Lon: 151.0} // near Bankstown
	kinds := func(rng float64) map[string]bool {
		got := map[string]bool{}
		for _, w := range u.mapWaypoints(p, rng) {
			got[w.Ident] = true
		}
		return got
	}
	at8 := kinds(8)
	if !at8["PROSP"] || !at8["BK"] || !at8["YSBK"] {
		t.Fatalf("8 NM map missing INT/NDB/airport: %v", at8)
	}
	at15 := kinds(15)
	if at15["PROSP"] || at15["BK"] {
		t.Fatalf("15 NM map shows INT/NDB: %v", at15)
	}
	if !at15["YSHW"] || !at15["SY"] {
		t.Fatalf("15 NM map missing medium airport or VOR: %v", at15)
	}
	// demo airports are all medium: gone above 50 NM, VORs stay to 150 NM
	at100 := kinds(100)
	if at100["YSBK"] || !at100["SY"] {
		t.Fatalf("100 NM map: %v", at100)
	}
	if got := mapMaxRangeNM(&navdb.Waypoint{Kind: navdb.Airport, SubType: "heliport"}); got != 20 {
		t.Fatalf("heliport range %v", got)
	}
}
