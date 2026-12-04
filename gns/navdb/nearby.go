package navdb

import (
	"time"

	"github.com/irai/fshub/gns/geo"
)

// Nearest list sizes: the 25 nearest of each kind within 200 NM, as the
// navigators' Nearest pages list them.
const (
	NearbyCount = 25
	NearbyMaxNM = 200
)

// nearbyKinds are the kinds a navigator keeps nearest lists for.
var nearbyKinds = []Kind{Airport, VOR, NDB, Intersection, User}

// Nearby holds a navigator's nearest-waypoint lists, refreshed as the
// aircraft moves. The zero value is empty and ready to use. It is not safe
// for concurrent use; the unit's lock guards it.
type Nearby struct {
	at    time.Time
	pos   geo.LatLon
	lists map[Kind][]Near
}

// List returns the nearest waypoints of kind k, nearest first.
func (n *Nearby) List(k Kind) []Near { return n.lists[k] }

// First returns the nearest waypoint of kind k, or nil.
func (n *Nearby) First(k Kind) *Waypoint {
	if l := n.lists[k]; len(l) > 0 {
		return l[0].W
	}
	return nil
}

// Stale makes the next Refresh search again, after the database or the
// nearest airport criteria changed.
func (n *Nearby) Stale() { n.at = time.Time{} }

// Refresh searches db again around pos when a second has passed since the
// last search or the aircraft has moved half a mile. airports, if not nil,
// filters the airports (the pilot's nearest airport criteria). It reports
// whether it searched.
func (n *Nearby) Refresh(db *DB, pos geo.LatLon, now time.Time, airports func(*Waypoint) bool) bool {
	if now.Sub(n.at) <= time.Second && geo.Distance(pos, n.pos) <= 0.5 {
		return false
	}
	n.at, n.pos = now, pos
	if n.lists == nil {
		n.lists = map[Kind][]Near{}
	}
	for _, k := range nearbyKinds {
		var filter func(*Waypoint) bool
		if k == Airport {
			filter = airports
		}
		n.lists[k] = db.Nearest(pos, k, NearbyCount, NearbyMaxNM, filter)
	}
	return true
}
