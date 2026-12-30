package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/irai/fshub/app/sysui"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/cockpit"
)

// The Home page of the settings: the home airport, and how the navigators
// work together (cockpit.go). Several waypoints of the world
// have the same ident, and a navigator takes the nearest one. With no
// position (no simulator yet, or no flight loaded) it looks from the home
// airport. It is one for the cockpit, so it is in the cockpit profile.

// setHome is the id of the setting.
const setHome = "home"

// keyHome is the store key of a host's own copy, a cockpit.Home as JSON.
const keyHome = "home"

// homePage is the Home page.
func (a *App) homePage() ([]sysui.Section, bool) {
	cp, ok := a.cockpitPanel()
	if !ok || cp.Port() == nil {
		return nil, false
	}
	it := cockpit.Setting{ID: setHome, Kind: cockpit.KindEntry, Title: "Home airport", Value: "Not set", Button: "Change",
		Note: "Several places in the world can have the same waypoint name. While there is no position from the simulator, the navigators take the one nearest your home airport."}
	if h, ok := cp.Profile().HomeAirport(); ok {
		it.Value, it.On = strings.TrimSpace(h.Ident+" "+h.Name), true
	}
	return []sysui.Section{{Section: cockpit.Section{Title: "Home", Items: []cockpit.Setting{it}}}, a.navigationSettings(cp.Port(), cp.Profile())}, true
}

// setHomeAirport sets the home airport of the cockpit by its ident, "" for
// none, and returns what to say about it. It may wait for the navigation data
// to load, and for the gateway to look the airport up.
func (a *App) setHomeAirport(ident string) (string, error) {
	cp, ok := a.cockpitPanel()
	if !ok {
		return "", errors.New("fshub: no cockpit panel on this host")
	}
	h, said := cockpit.Home{}, "No home airport"
	if ident = strings.ToUpper(strings.TrimSpace(ident)); ident != "" {
		w := findAirport(a.env().DB, ident)
		if w == nil {
			return "", fmt.Errorf("fshub: no airport called %s: enter its ICAO code, such as YSBK", ident)
		}
		h = cockpit.Home{Ident: w.Ident, Name: w.Name, Lat: w.Pos.Lat, Lon: w.Pos.Lon}
		said = "Home airport: " + strings.TrimSpace(h.Ident+" "+h.Name)
	}
	if err := cp.Edit(cockpit.Edit{Op: "home", Home: &h}); err != nil {
		return "", err
	}
	a.syncHome()
	return said, nil
}

func findAirport(db *navdb.DB, ident string) *navdb.Waypoint {
	for _, w := range db.FindOrFetch(ident, geo.LatLon{}, nil) {
		if w.Kind == navdb.Airport {
			return w
		}
	}
	return nil
}

// syncHome gives this host's navigation data the home airport of the cockpit
// profile. As with the data switches (syncData), each host keeps a copy: an
// older fshub that edits the profile drops it, and the gateway then puts it
// back.
func (a *App) syncHome() {
	cp, ok := a.cockpitPanel()
	if !ok {
		return
	}
	a.svcMu.Lock()
	prof := cp.Profile()
	was, _ := a.Opts.Store.Get(keyHome)
	if prof.Home != nil {
		if b, err := json.Marshal(prof.Home); err == nil && string(b) != was {
			a.Opts.Store.Set(keyHome, string(b))
		}
	} else if was != "" && a.IsGateway() && profileSettled(cp) {
		var h cockpit.Home
		if err := json.Unmarshal([]byte(was), &h); err == nil && h.Ident != "" {
			if err := cp.Edit(cockpit.Edit{Op: "home", Home: &h}); err != nil {
				a.Opts.Logger.Error("fshub: home airport to the cockpit profile", "error", err)
			}
			prof = cp.Profile()
		}
	}
	a.svcMu.Unlock()

	if !a.envLoad.mu.TryLock() {
		return // it is loading: the next call, a second later
	}
	env := a.envLoad.env
	a.envLoad.mu.Unlock()
	if env != nil && env.DB != nil {
		h, _ := prof.HomeAirport()
		env.DB.SetHome(geo.LatLon{Lat: h.Lat, Lon: h.Lon})
	}
}
