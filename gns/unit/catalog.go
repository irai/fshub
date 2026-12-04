package unit

import (
	"encoding/json"
	"os"

	"github.com/irai/fshub/gns/nav"
)

// savedCatalog is the GNS catalog file: the 19 numbered plans in their
// slots, then the user waypoints. Waypoints are stored by ident, kind and
// position (nav.SharedWaypoint), so they can be found again in whatever
// database is loaded.
type savedCatalog struct {
	Plans    [catalogSize][]nav.SharedWaypoint `json:"plans"`
	Comments [catalogSize]string               `json:"comments,omitempty"`
	Users    []nav.SharedWaypoint              `json:"user_waypoints,omitempty"`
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
	u.userWpts.Load(u.DB, sc.Users)
	for i, wps := range sc.Plans {
		if len(wps) == 0 {
			u.catalog[i] = nil
			continue
		}
		fp := &nav.FlightPlan{Comment: sc.Comments[i]}
		for _, s := range wps {
			fp.Waypoints = append(fp.Waypoints, nav.ResolveWaypoint(u.DB, s))
		}
		u.catalog[i] = fp
	}
	return nil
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
		sc.Plans[i] = nav.ShareWaypoints(fp.Waypoints)
	}
	sc.Users = u.userWpts.Saved()
	if err := nav.WriteJSON(u.catalogPath, sc); err != nil {
		u.msgs = append(u.msgs, "Unable to save flight plans")
	}
}
