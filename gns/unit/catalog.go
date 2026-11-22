package unit

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// savedWaypoint is how a flight plan waypoint is stored on disk: ident and
// position, so it can be found again in whatever database is loaded.
type savedWaypoint struct {
	Ident string  `json:"ident"`
	Kind  string  `json:"kind"`
	Lat   float64 `json:"lat"`
	Lon   float64 `json:"lon"`
}

type savedCatalog struct {
	Plans    [catalogSize][]savedWaypoint `json:"plans"`
	Comments [catalogSize]string          `json:"comments,omitempty"`
	Users    []savedWaypoint              `json:"user_waypoints,omitempty"`
}

// LoadCatalog reads stored flight plans and user waypoints from path and remembers path so that
// later catalog changes are saved there. A missing file is not an error.
func (u *Unit) LoadCatalog(path string) error {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.catalogPath = path
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	var sc savedCatalog
	if err := json.Unmarshal(b, &sc); err != nil {
		return err
	}
	// user waypoints first, so stored plans that use them resolve to them
	for _, s := range sc.Users {
		w := &navdb.Waypoint{Ident: s.Ident, Kind: navdb.User, Pos: geo.LatLon{Lat: s.Lat, Lon: s.Lon}, MagVar: math.NaN()}
		u.DB.Add(w)
		u.userWpts = append(u.userWpts, w)
	}
	for i, wps := range sc.Plans {
		if len(wps) == 0 {
			u.catalog[i] = nil
			continue
		}
		fp := &nav.FlightPlan{Comment: sc.Comments[i]}
		for _, s := range wps {
			fp.Waypoints = append(fp.Waypoints, u.resolveSaved(s))
		}
		u.catalog[i] = fp
	}
	return nil
}

// resolveSaved finds the saved waypoint in the database (same ident and kind,
// within 1 NM of the saved position); otherwise recreates it as a user waypoint.
func (u *Unit) resolveSaved(s savedWaypoint) *navdb.Waypoint {
	p := geo.LatLon{Lat: s.Lat, Lon: s.Lon}
	for _, w := range u.DB.Find(s.Ident, p) {
		if w.Kind.String() == s.Kind && geo.Distance(w.Pos, p) < 1 {
			return w
		}
	}
	return &navdb.Waypoint{Ident: s.Ident, Kind: navdb.User, Pos: p, MagVar: math.NaN()}
}

// saveCatalog writes the catalog if a path was set; errors become messages.
// Called with the lock held.
func (u *Unit) saveCatalog() {
	if u.catalogPath == "" {
		return
	}
	var sc savedCatalog
	for i, fp := range u.catalog {
		if fp == nil {
			continue
		}
		sc.Comments[i] = fp.Comment
		for _, w := range fp.Waypoints {
			sc.Plans[i] = append(sc.Plans[i], savedWaypoint{Ident: w.Ident, Kind: w.Kind.String(), Lat: w.Pos.Lat, Lon: w.Pos.Lon})
		}
	}
	for _, w := range u.userWpts {
		sc.Users = append(sc.Users, savedWaypoint{Ident: w.Ident, Kind: w.Kind.String(), Lat: w.Pos.Lat, Lon: w.Pos.Lon})
	}
	b, _ := json.MarshalIndent(sc, "", "  ")
	if err := os.MkdirAll(filepath.Dir(u.catalogPath), 0o755); err == nil {
		err = os.WriteFile(u.catalogPath, b, 0o644)
		if err == nil {
			return
		}
	}
	u.msgs = append(u.msgs, "Unable to save flight plans")
}
