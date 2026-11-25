package navdb

import (
	"strings"

	"github.com/irai/fshub/gns/geo"
)

// FindOrFetch is Find, and for an ident the database lacks, the airport of
// that ident from procs: the simulator's navigation database (fetched on
// demand, so it waits up to the ProcDB's wait time) or a CIFP file. The
// airport is added to the database, so later lookups, maps and nearest lists
// find it too, and to the waypoint cache when the database has one. This
// lets a navigator run on the demo data, or on open data that misses an
// airport, and still take any airport the simulator knows. procs may be nil.
//
// Call it when the pilot enters a whole ident (Enter), not on each
// character: a fetch can take a few seconds.
func (db *DB) FindOrFetch(ident string, ref geo.LatLon, procs *ProcDB) []*Waypoint {
	if l := db.Find(ident, ref); len(l) > 0 || procs == nil {
		if c := db.waypointCache(); c != nil && len(l) > 0 {
			c.touch(l[0])
		}
		return l
	}
	ident = strings.ToUpper(strings.TrimSpace(ident))
	if len(ident) < 3 || len(ident) > 7 {
		return nil // too short for an airport ident (navaids are 1-3)
	}
	ap := procs.Airport(ident)
	if ap == nil || ap.Airport == nil || ap.Airport.Ident != ident {
		return nil
	}
	w := db.AddAirport(ap.Airport)
	if c := db.waypointCache(); c != nil && w == ap.Airport {
		c.put(w)
	}
	return []*Waypoint{w}
}

// AddAirport adds an airport unless the database already has an airport of
// the same ident within 1 NM, and returns the database's airport. Two
// navigators that fetch the same airport at once get one waypoint.
func (db *DB) AddAirport(w *Waypoint) *Waypoint {
	w.Kind = Airport
	return db.addOnce(w)
}

// addOnce adds w unless the database has a waypoint of the same ident and
// kind within 1 NM, and returns the database's waypoint.
func (db *DB) addOnce(w *Waypoint) *Waypoint {
	w.Ident = strings.ToUpper(strings.TrimSpace(w.Ident))
	db.mu.Lock()
	defer db.mu.Unlock()
	for _, x := range db.byIdent[w.Ident] {
		if x.Kind == w.Kind && geo.Distance(x.Pos, w.Pos) < 1 {
			return x
		}
	}
	if w.Ident != "" {
		db.add(w)
	}
	return w
}

// SetWaypointCache adds the cached simulator waypoints to the database and
// keeps airports fetched later in the cache. A cached waypoint the database
// already has (the open data now covers it) is dropped from the cache.
func (db *DB) SetWaypointCache(c *WaypointCache) {
	if c == nil {
		return
	}
	c.addTo(db)
	db.mu.Lock()
	db.cache = c
	db.mu.Unlock()
}

func (db *DB) waypointCache() *WaypointCache {
	db.mu.Lock()
	defer db.mu.Unlock()
	return db.cache
}
