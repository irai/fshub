package nav

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// UserWaypointName is the name of a stored waypoint that can no longer be
// found, and of the GTN's user waypoints (UserWaypoints.Name).
const UserWaypointName = "User Waypoint"

// MaxUserWaypoints is how many user waypoints a navigator keeps (GTN PG
// 7.7: up to 1,000; the GNS names them USR001..USR999 the same way).
const MaxUserWaypoints = 1000

// ErrWaypointInUse is returned when deleting a user waypoint that is in the
// active flight plan (GTN PG 7.7.4).
var ErrWaypointInUse = errors.New("waypoint in use")

// UserWaypoints is a navigator's user waypoints. They live in its database,
// so they can be found by ident like any waypoint, and are saved with its
// flight plan catalog. The zero value is empty and ready to use. It is not
// safe for concurrent use; the unit's lock guards it.
type UserWaypoints struct {
	// Name is the name given to the waypoints Add makes: the GTN shows
	// "User Waypoint" under the ident; the GNS leaves it blank.
	Name string

	list []*navdb.Waypoint
}

// All returns the user waypoints in the order they were made. The caller
// must not change the slice.
func (s *UserWaypoints) All() []*navdb.Waypoint { return s.list }

// Len is the number of user waypoints.
func (s *UserWaypoints) Len() int { return len(s.list) }

// Add makes a user waypoint called ident at pos and adds it to db.
func (s *UserWaypoints) Add(db *navdb.DB, ident string, pos geo.LatLon) *navdb.Waypoint {
	w := navdb.NewUserWaypoint(ident, s.Name, pos)
	db.Add(w)
	s.list = append(s.list, w)
	return w
}

// Delete removes w from db and the list. A waypoint of the active plan is
// refused with ErrWaypointInUse, so the plan never holds a waypoint the
// database has lost.
func (s *UserWaypoints) Delete(db *navdb.DB, w *navdb.Waypoint, active *FlightPlan) error {
	if active != nil {
		for _, pw := range active.Waypoints {
			if pw == w {
				return fmt.Errorf("%w: %s", ErrWaypointInUse, w.Ident)
			}
		}
	}
	db.Remove(w)
	out := s.list[:0]
	for _, x := range s.list {
		if x != w {
			out = append(out, x)
		}
	}
	clear(s.list[len(out):])
	s.list = out
	return nil
}

// Load adds stored user waypoints to db. Load them before the stored plans,
// so plans that use them resolve to them.
func (s *UserWaypoints) Load(db *navdb.DB, saved []SharedWaypoint) {
	for _, w := range saved {
		s.Add(db, w.Ident, geo.LatLon{Lat: w.Lat, Lon: w.Lon})
	}
}

// Saved returns the user waypoints as they are stored.
func (s *UserWaypoints) Saved() []SharedWaypoint { return ShareWaypoints(s.list) }

// NextUserIdent returns the first of "USRnnn" from first up that no
// waypoint in db is called. The GTN starts at USR000 (PG 7.8); the GNS at
// USR001.
func NextUserIdent(db *navdb.DB, first int) string {
	for i := first; i < MaxUserWaypoints; i++ {
		n := fmt.Sprintf("USR%03d", i)
		if len(db.Find(n, geo.LatLon{})) == 0 {
			return n
		}
	}
	return fmt.Sprintf("USR%03d", MaxUserWaypoints-1)
}

// ShareWaypoint returns w as it is stored and shared: ident, kind and
// position, so it can be found again in whatever database is loaded.
func ShareWaypoint(w *navdb.Waypoint) SharedWaypoint {
	return SharedWaypoint{Ident: w.Ident, Kind: w.Kind.String(), Lat: w.Pos.Lat, Lon: w.Pos.Lon}
}

// WriteJSON writes v to path as indented JSON, making its folder first. A
// navigator saves its flight plan catalog this way.
func WriteJSON(path string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o644)
}

// ShareWaypoints is ShareWaypoint for a list; nil for an empty one.
func ShareWaypoints(ws []*navdb.Waypoint) []SharedWaypoint {
	var out []SharedWaypoint
	for _, w := range ws {
		out = append(out, ShareWaypoint(w))
	}
	return out
}
