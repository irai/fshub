package navdb

import (
	"github.com/irai/fshub/gns/geo"
)

// Sources that are switched off, and the data changing while navigators use
// it. A navigator keeps its pointer to the database, and the waypoints of
// its flight plan are its own, so it flies on with whatever is left.

// KindSource is a kind of waypoint from one source.
type KindSource struct {
	Kind   Kind
	Source Source
}

// Counts returns how many waypoints of each kind come from each source.
func (db *DB) Counts() map[KindSource]int {
	db.mu.Lock()
	defer db.mu.Unlock()
	out := map[KindSource]int{}
	for _, w := range db.all {
		out[KindSource{w.Kind, w.Source}]++
	}
	return out
}

// SetAllow sets which waypoints the database takes, by kind and source; nil
// takes all. The ones it has that allow refuses are removed at once, and
// later ones are not added. User waypoints are always kept.
func (db *DB) SetAllow(allow func(Kind, Source) bool) {
	db.mu.Lock()
	defer db.mu.Unlock()
	old := db.all
	db.allow = allow
	db.all, db.byIdent, db.grid = nil, map[string][]*Waypoint{}, map[cell][]*Waypoint{}
	db.sorted, db.byName, db.dirty = nil, nil, true
	for _, w := range old {
		db.add(w)
	}
	db.asked = nil // what was refused may be taken now
}

// Replace puts what from has in the place of what the database has. It
// keeps the user waypoints, and the simulator's waypoints that from has not
// and the database takes. A waypoint that is the same in both keeps its
// pointer, so a page or a flight plan that shows it still finds it. from is
// not used again.
func (db *DB) Replace(from *DB) {
	type key struct {
		ident  string
		kind   Kind
		source Source
		pos    geo.LatLon
	}
	keyOf := func(w *Waypoint) key { return key{w.Ident, w.Kind, w.Source, w.Pos} }
	db.mu.Lock()
	was, allow := append([]*Waypoint(nil), db.all...), db.allow
	db.mu.Unlock()

	// built aside: the navigators draw meanwhile
	next := New()
	next.allow = allow
	same := make(map[key]*Waypoint, len(was))
	var apts, fixes, navaids []*Waypoint
	for _, w := range was {
		if w.Source != SourceSimulator {
			same[keyOf(w)] = w
			continue
		}
		switch w.Kind {
		case Airport:
			apts = append(apts, w)
		case Intersection:
			fixes = append(fixes, w)
		case VOR, NDB:
			if w.raw != nil {
				w = w.raw // what the files say now fills it in
			}
			navaids = append(navaids, w)
		}
	}
	for _, w := range from.all {
		if o := same[keyOf(w)]; o != nil && w.Kind != User && (w.Kind != VOR && w.Kind != NDB || sameFacts(o, w)) {
			w = o
		}
		next.add(w)
	}
	for _, w := range apts {
		if next.permits(w) {
			next.addOnceLocked(w)
		}
	}
	next.AddNavaids(navaids) // before the fixes, which leave out navaids
	next.AddFixes(fixes)
	next.index()

	db.mu.Lock()
	defer db.mu.Unlock()
	for _, w := range db.all {
		if w.Kind == User {
			next.add(w)
		}
	}
	db.all, db.byIdent, db.grid = next.all, next.byIdent, next.grid
	db.sorted, db.byName, db.dirty = next.sorted, next.byName, next.dirty
	db.version, db.asked = from.version, nil
}
