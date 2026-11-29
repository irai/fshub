package navdb

import (
	"strings"

	"github.com/irai/fshub/gns/geo"
)

// FindOrFetch is Find, and for an ident the database lacks, the airport of
// that ident from procs: the simulator's navigation database (fetched on
// demand, so it waits up to the ProcDB's wait time) or a CIFP file. The
// airport is added to the database, so later lookups, maps and nearest lists
// find it too, and to the waypoint cache when the database has one. A
// partial airport (from the simulator's world list) found first is
// completed the same way. This lets a navigator run on the demo data, or on
// open data that misses an airport, and still take any airport the
// simulator knows. procs may be nil.
//
// Call it when the pilot enters a whole ident (Enter), not on each
// character: a fetch can take a few seconds.
func (db *DB) FindOrFetch(ident string, ref geo.LatLon, procs *ProcDB) []*Waypoint {
	if l := db.Find(ident, ref); len(l) > 0 || procs == nil {
		if len(l) > 0 {
			l[0] = db.Complete(l[0], procs)
		}
		return l
	}
	ident = strings.ToUpper(strings.TrimSpace(ident))
	if !FetchableIdent(ident) {
		return nil
	}
	w := db.fetchAirport(ident, procs)
	if w == nil {
		return nil
	}
	return []*Waypoint{w}
}

// Complete is for the waypoint the pilot enters. It returns the whole
// airport for a partial one (fetched from procs, waiting as FindOrFetch
// does, and put in its place in the database), else w itself: also when the
// simulator can't be asked, as the partial airport is still a position to
// fly to. An airport from the simulator goes to the front of the waypoint
// cache. procs may be nil.
func (db *DB) Complete(w *Waypoint, procs *ProcDB) *Waypoint {
	if w != nil && w.Partial && procs != nil {
		w = db.completeFrom(w, procs.Airport(w.Ident))
	}
	if c := db.waypointCache(); c != nil && w != nil && w.FromSim && !w.Partial {
		c.put(w)
	}
	return w
}

// CompleteKnown is Complete without waiting, for a match shown while the
// pilot types: it starts fetching a partial airport and returns the whole
// one once the answer is in (a later redraw), else w. It does not touch the
// waypoint cache: passing over an airport while spelling is not using it.
func (db *DB) CompleteKnown(w *Waypoint, procs *ProcDB) *Waypoint {
	if w == nil || !w.Partial || procs == nil {
		return w
	}
	ap, ok := procs.Known(w.Ident) // starts the fetch when it is not done
	if !ok {
		return w
	}
	return db.completeFrom(w, ap)
}

// completeFrom puts the airport of ap in the partial airport w's place.
func (db *DB) completeFrom(w *Waypoint, ap *AirportProcs) *Waypoint {
	if ap == nil || ap.Airport == nil || ap.Airport.Ident != w.Ident || ap.Airport.Partial ||
		geo.Distance(ap.Airport.Pos, w.Pos) >= 1 {
		return w
	}
	return db.AddAirport(ap.Airport) // takes the partial airport's place
}

// fetchAirport gets an airport the database lacks from procs and adds it.
func (db *DB) fetchAirport(ident string, procs *ProcDB) *Waypoint {
	ap := procs.Airport(ident)
	if ap == nil || ap.Airport == nil || ap.Airport.Ident != ident {
		return nil
	}
	w := db.AddAirport(ap.Airport)
	if c := db.waypointCache(); c != nil && w == ap.Airport {
		c.put(w)
	}
	return w
}

// FetchableIdent reports whether FindOrFetch would ask the procedure source
// for ident: 3 to 7 characters (simulator airport idents; navaids are
// shorter). Entry pages use it to keep Enter available for an ident the
// database lacks.
func FetchableIdent(ident string) bool {
	n := len(strings.TrimSpace(ident))
	return n >= 3 && n <= 7
}

// AddAirport adds an airport unless the database already has an airport of
// the same ident within 1 NM, and returns the database's airport. Two
// navigators that fetch the same airport at once get one waypoint.
func (db *DB) AddAirport(w *Waypoint) *Waypoint {
	w.Kind = Airport
	return db.addOnce(w)
}

// AddPartial adds the airports of the simulator's world list (marked
// Partial) that the database does not have yet, and returns how many it
// added. An airport the database has within 1 NM, from the open data or the
// waypoint cache, is kept as it is.
func (db *DB) AddPartial(ws []*Waypoint) int {
	db.mu.Lock()
	defer db.mu.Unlock()
	n := 0
	for _, w := range ws {
		w.Ident = strings.ToUpper(strings.TrimSpace(w.Ident))
		w.Kind, w.Partial = Airport, true
		if w.Ident != "" && db.addOnceLocked(w) == w {
			n++
		}
	}
	return n
}

// AddFixes adds the waypoints of the simulator's world waypoint list as
// intersections, and returns how many it added. A waypoint the database
// already has within 1 NM under the same ident is kept as it is: a fix of
// the X-Plane data, or a VOR or NDB (the simulator lists navaids among its
// waypoints too), so each shows once.
func (db *DB) AddFixes(ws []*Waypoint) int {
	db.mu.Lock()
	defer db.mu.Unlock()
	n := 0
next:
	for _, w := range ws {
		w.Ident = strings.ToUpper(strings.TrimSpace(w.Ident))
		if w.Ident == "" {
			continue
		}
		w.Kind = Intersection
		for _, x := range db.byIdent[w.Ident] {
			if x.Kind != Airport && geo.Distance(x.Pos, w.Pos) < 1 {
				continue next
			}
		}
		db.add(w)
		n++
	}
	return n
}

// addOnce adds w unless the database has a waypoint of the same ident and
// kind within 1 NM, and returns the database's waypoint.
func (db *DB) addOnce(w *Waypoint) *Waypoint {
	w.Ident = strings.ToUpper(strings.TrimSpace(w.Ident))
	db.mu.Lock()
	defer db.mu.Unlock()
	return db.addOnceLocked(w)
}

func (db *DB) addOnceLocked(w *Waypoint) *Waypoint {
	for _, x := range db.byIdent[w.Ident] {
		if x.Kind == w.Kind && geo.Distance(x.Pos, w.Pos) < 1 {
			if x.Partial && !w.Partial {
				// the whole airport replaces a partial one
				db.remove(x)
				break
			}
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
