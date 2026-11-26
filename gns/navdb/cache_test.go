package navdb

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/irai/fshub/gns/geo"
)

func simApt(ident string, lat, lon float64) *Waypoint {
	return &Waypoint{Ident: ident, Kind: Airport, Name: ident + " SIM", Pos: geo.LatLon{Lat: lat, Lon: lon}, MagVar: 12,
		Runways: []Runway{{Name: "17/35", LengthFt: 5600}}, Freqs: []Frequency{{Type: "CTAF", Desc: ident, MHz: 127.35}}}
}

// fakeProcs is a procedure source that knows the airports in apts.
func fakeProcs(db *DB, apts map[string]*Waypoint) *ProcDB {
	return NewFetchProcDB(func(ident string) (func() *AirportProcs, error) {
		a := apts[ident]
		if a == nil {
			return nil, nil
		}
		return func() *AirportProcs {
			w := db.Match(ident, Airport, "", a.Pos, a.MagVar)
			w.Name, w.Runways, w.Freqs, w.FromSim = a.Name, a.Runways, a.Freqs, true // as simnav marks it
			return NewAirportProcs(w, a.MagVar, nil)
		}, nil
	}, time.Second, nil)
}

// TestWaypointCacheKeepsFetchedAirports: an airport fetched from the
// simulator is in the next session's database before the simulator
// connects; the cache keeps only the most recently used.
func TestWaypointCacheKeepsFetchedAirports(t *testing.T) {
	path := filepath.Join(t.TempDir(), "fshub", "simwaypoints.json")
	ybth := simApt("YBTH", -33.4068, 149.6512)
	apts := map[string]*Waypoint{"YBTH": ybth}
	for i := 0; i < 3; i++ {
		apts[fmt.Sprintf("YX%02d", i)] = simApt(fmt.Sprintf("YX%02d", i), -33-float64(i)/10, 149)
	}

	db := Demo()
	c, err := OpenWaypointCache(path, 3)
	if err != nil {
		t.Fatal(err)
	}
	db.SetWaypointCache(c)
	procs := fakeProcs(db, apts)
	for _, id := range []string{"YX00", "YBTH", "YX01", "YX02"} {
		if l := db.FindOrFetch(id, ybth.Pos, procs); len(l) != 1 {
			t.Fatalf("%s not fetched", id)
		}
	}
	// YX00 is the oldest: dropped from the cache (still in this session's db)
	db.FindOrFetch("YBTH", ybth.Pos, procs) // used again: most recent
	c.Save()

	db2 := Demo()
	c2, err := OpenWaypointCache(path, 3)
	if err != nil || c2.Len() != 3 {
		t.Fatalf("reopened: %d entries, %v", c2.Len(), err)
	}
	db2.SetWaypointCache(c2)
	l := db2.Find("YBTH", ybth.Pos)
	if len(l) != 1 || l[0].Kind != Airport || l[0].Name != "YBTH SIM" || l[0].MagVar != 12 ||
		len(l[0].Runways) != 1 || l[0].Runways[0].LengthFt != 5600 ||
		len(l[0].Freqs) != 1 || l[0].Freqs[0] != (Frequency{Type: "CTAF", Desc: "YBTH", MHz: 127.35}) {
		t.Fatalf("cached YBTH %+v", l)
	}
	if len(db2.Find("YX00", ybth.Pos)) != 0 {
		t.Fatal("oldest airport kept beyond the limit")
	}
	if c2.entries[0].rec.Ident != "YBTH" {
		t.Fatalf("most recent is %s, want YBTH", c2.entries[0].rec.Ident)
	}

	// open data that now has the airport: the cached copy is dropped
	db3 := Demo()
	db3.Add(&Waypoint{Ident: "YBTH", Kind: Airport, Name: "BATHURST", Pos: ybth.Pos, MagVar: math.NaN()})
	c3, _ := OpenWaypointCache(path, 3)
	db3.SetWaypointCache(c3)
	if l := db3.Find("YBTH", ybth.Pos); len(l) != 1 || l[0].Name != "BATHURST" || c3.Len() != 2 {
		t.Fatalf("open data airport: %v, cache %d", l, c3.Len())
	}
}

// TestWaypointCacheRefresh: after an AIRAC update the simulator's data
// replaces the cached copy, an airport the simulator dropped is removed,
// and a simulator that goes away mid-refresh removes nothing.
func TestWaypointCacheRefresh(t *testing.T) {
	path := filepath.Join(t.TempDir(), "simwaypoints.json")
	db := Demo()
	c, _ := OpenWaypointCache(path, 0)
	db.SetWaypointCache(c)
	apts := map[string]*Waypoint{"YBTH": simApt("YBTH", -33.4068, 149.6512), "YOLD": simApt("YOLD", -33, 149), "YKEP": simApt("YKEP", -32, 149)}
	procs := fakeProcs(db, apts)
	for _, id := range []string{"YKEP", "YOLD", "YBTH"} {
		db.FindOrFetch(id, geo.LatLon{}, procs)
	}

	newer := simApt("YBTH", -33.4068, 149.6512)
	newer.Runways = []Runway{{Name: "17/35", LengthFt: 5600}, {Name: "08/26", LengthFt: 2300}}
	sim := map[string]*Waypoint{"YBTH": newer, "YKEP": simApt("YKEP", -32, 149)}
	fetch := func(ident string) (*Waypoint, error) {
		if w := sim[ident]; w != nil {
			cp := *w
			return &cp, nil
		}
		return nil, ErrNoWaypoint
	}
	if err := c.Refresh(context.Background(), db, fetch, 0); err != nil {
		t.Fatal(err)
	}
	if l := db.Find("YBTH", geo.LatLon{}); len(l) != 1 || len(l[0].Runways) != 2 {
		t.Fatalf("YBTH after refresh %+v", l)
	}
	if len(db.Find("YOLD", geo.LatLon{})) != 0 || c.Len() != 2 {
		t.Fatalf("YOLD kept (cache %d)", c.Len())
	}
	re, _ := OpenWaypointCache(path, 0)
	if re.Len() != 2 || re.entries[0].rec.Ident != "YBTH" || len(re.entries[0].rec.Runways) != 2 {
		t.Fatalf("saved cache %+v", re.entries)
	}

	// the simulator goes away: nothing is removed
	gone := errors.New("no simulator procedures on the bus")
	if err := c.Refresh(context.Background(), db, func(string) (*Waypoint, error) { return nil, gone }, 0); !errors.Is(err, gone) {
		t.Fatalf("refresh with no simulator: %v", err)
	}
	if c.Len() != 2 || len(db.Find("YKEP", geo.LatLon{})) != 1 {
		t.Fatal("entries removed while the simulator was away")
	}
}

// TestWaypointCacheDamaged: an unreadable file is an empty cache, and the
// next fetch writes a good one.
func TestWaypointCacheDamaged(t *testing.T) {
	path := filepath.Join(t.TempDir(), "simwaypoints.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := OpenWaypointCache(path, 0)
	if err == nil || c == nil || c.Len() != 0 {
		t.Fatalf("damaged cache: %v, %v", c, err)
	}
	db := Demo()
	db.SetWaypointCache(c)
	db.FindOrFetch("YBTH", geo.LatLon{}, fakeProcs(db, map[string]*Waypoint{"YBTH": simApt("YBTH", -33.4, 149.65)}))
	if re, err := OpenWaypointCache(path, 0); err != nil || re.Len() != 1 {
		t.Fatalf("rewritten cache: %d, %v", re.Len(), err)
	}
}
