package navdb

import (
	"math"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
)

// TestPartialAirports: the simulator's world list lets any airport be
// spelled; entering one completes it (name, runways) from the simulator,
// and an airport the database already has is not replaced by the list.
func TestPartialAirports(t *testing.T) {
	db := Demo()
	ybth := geo.LatLon{Lat: -33.40944, Lon: 149.65194}
	ysbk := db.Find("YSBK", geo.LatLon{})[0]
	n := db.AddPartial([]*Waypoint{
		{Ident: "YBTH", Region: "YM", Pos: ybth, MagVar: math.NaN()},
		{Ident: "YBRW", Region: "YB", Pos: geo.LatLon{Lat: -29.97, Lon: 146.82}, MagVar: math.NaN()},
		{Ident: "YSBK", Region: "YM", Pos: ysbk.Pos, MagVar: math.NaN()}, // the demo data has it
	})
	if n != 2 {
		t.Fatalf("added %d, want 2", n)
	}
	if l := db.Find("YSBK", ysbk.Pos); len(l) != 1 || l[0] != ysbk {
		t.Fatal("the list replaced an airport the database had")
	}
	if w := db.SpellNFind("YBT", Airport); w == nil || w.Ident != "YBTH" || !w.Partial {
		t.Fatalf("spelling YBT: %+v", w)
	}

	// no simulator: the partial airport is still a place to go
	if l := db.FindOrFetch("YBTH", ybth, nil); len(l) != 1 || !l[0].Partial {
		t.Fatalf("without a source: %+v", l)
	}
	procs := fakeProcs(db, map[string]*Waypoint{"YBTH": simApt("YBTH", ybth.Lat, ybth.Lon)})
	l := db.FindOrFetch("YBTH", ybth, procs)
	if len(l) != 1 || l[0].Partial || l[0].Name != "YBTH SIM" || len(l[0].Runways) != 1 {
		t.Fatalf("completed YBTH %+v", l)
	}
	if f := db.Find("YBTH", ybth); len(f) != 1 || f[0] != l[0] {
		t.Fatalf("partial YBTH still in the database: %v", f)
	}
	// while typing: the partial airport's fetch starts without waiting, and
	// a later redraw gets the whole airport
	yorg := geo.LatLon{Lat: -33.3817, Lon: 149.1333}
	db.AddPartial([]*Waypoint{{Ident: "YORG", Region: "YM", Pos: yorg, MagVar: math.NaN()}})
	slow := make(chan struct{})
	typing := NewFetchProcDB(func(ident string) (func() *AirportProcs, error) {
		<-slow
		return func() *AirportProcs {
			w := db.Match(ident, Airport, "", yorg, 12)
			w.Name, w.FromSim = "Orange", true
			return NewAirportProcs(w, 12, nil)
		}, nil
	}, time.Second, nil)
	p := db.SpellNFind("YORG", Airport)
	if w := db.CompleteKnown(p, typing); w != p {
		t.Fatal("CompleteKnown waited for the simulator")
	}
	close(slow)
	var w *Waypoint
	for i := 0; i < 100 && (w == nil || w.Partial); i++ {
		time.Sleep(10 * time.Millisecond)
		w = db.CompleteKnown(db.SpellNFind("YORG", Airport), typing)
	}
	if w.Partial || w.Name != "Orange" {
		t.Fatalf("after the answer: %+v", w)
	}

	// Complete leaves whole airports and nil alone
	if db.Complete(ysbk, procs) != ysbk || db.Complete(nil, procs) != nil {
		t.Fatal("Complete changed a whole airport")
	}
	// the list arriving again does not bring the partial airport back
	if n := db.AddPartial([]*Waypoint{{Ident: "YBTH", Pos: ybth, MagVar: math.NaN()}}); n != 0 {
		t.Fatalf("re-added %d", n)
	}
}
