package app

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sync"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/flightctl"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim"
	"github.com/irai/fshub/panels/sim/demo"
	"github.com/irai/fshub/panels/sim/navcache"
)

// The demo aircraft stands in for a simulator, so navigators can be tested
// with none running (panels/sim/demo). It is turned on for this instance on
// the cockpit page and saved in the store, so no flag is needed. When it
// is on and no real simulator runs here, this instance claims the gateway
// with the demo aircraft as its simulator.

// keyDemo is the store key of the demo setting: "1" on, else off.
const keyDemo = "sim.demo"

// demoStart is where the demo aircraft starts: the airport nearest this
// point in the navigation data (Bankstown in the demo data, as on the
// trainer).
var demoStart = geo.LatLon{Lat: -33.9244, Lon: 150.9883}

// DemoOn reports whether the demo aircraft is turned on for this instance.
func (a *App) DemoOn() bool {
	v, _ := a.Opts.Store.Get(keyDemo)
	return v == "1"
}

// SetDemo turns the demo aircraft on or off and saves the choice. Turning
// it on starts it at the next election step if no simulator is connected;
// turning it off ends it within a few seconds (sim.Hooks).
func (a *App) SetDemo(on bool) {
	v := "0"
	if on {
		v = "1"
	}
	a.Opts.Store.Set(keyDemo, v)
}

// simHooks connects the election to a simulator on this host, or to the
// demo aircraft.
func (a *App) simHooks() sim.Hooks {
	return sim.Hooks{NoReal: a.Opts.NoSim, DemoOn: a.DemoOn, NewDemo: a.newDemo, AircraftDir: filepath.Join(ConfigDir(), "aircraft"),
		NavCache: a.simNavCache, ServoDir: a.servoCacheDir()}
}

// servoCacheDir is where the gateway's servos keep what they learn about
// each aircraft, or "" for nowhere.
func (a *App) servoCacheDir() string {
	switch dir := a.Opts.ServoCache; dir {
	case "-":
		return ""
	case "":
		d, err := os.UserCacheDir()
		if err != nil {
			a.Opts.Logger.Warn("fshub: no servo cache", "error", err)
			return ""
		}
		return filepath.Join(d, "fshub", "servo")
	default:
		return dir
	}
}

// navCacheOnce opens the simulator navigation cache the first time this
// instance becomes the gateway.
type navCacheOnce struct {
	once  sync.Once
	store *navcache.Store
}

// simNavCache returns the gateway's copy on disk of the simulator's
// navigation database, in the user's cache folder (AGENTS.md, "Simulator
// database cache"), or nil when it can't be opened: the gateway then works
// as it does without one.
func (a *App) simNavCache() *navcache.Store {
	c := &a.simNav
	c.once.Do(func() {
		dir := a.Opts.NavCache
		if dir == "-" {
			return
		}
		if dir == "" {
			d, err := os.UserCacheDir()
			if err != nil {
				a.Opts.Logger.Warn("fshub: no simulator navigation cache", "error", err)
				return
			}
			dir = filepath.Join(d, "fshub", "simnav")
		}
		s, err := navcache.Open(dir)
		if err != nil {
			a.Opts.Logger.Warn("fshub: no simulator navigation cache", "error", err)
			return
		}
		a.Opts.Logger.Info("fshub: simulator navigation cache", "dir", dir, "airports", s.Len())
		c.store = s
	})
	return c.store
}

func (a *App) newDemo() fs.FlightSimulatorInterface {
	var db *navdb.DB
	if env, err := a.env(); err == nil {
		db = env.DB
	} else {
		a.Opts.Logger.Warn("fshub: demo aircraft without navigation data", "error", err)
	}
	start := demoStart
	var magVar func(geo.LatLon) float64
	if db != nil {
		if n := db.Nearest(start, navdb.Airport, 1, 20000, nil); len(n) > 0 {
			start = n[0].W.Pos
		}
		magVar = func(p geo.LatLon) float64 { return navbus.MagVarAt(db, p) }
	}
	a.Opts.Logger.Info("fshub: flying the demo aircraft", "lat", start.Lat, "lon", start.Lon)
	return demo.New(demo.Options{Start: start, HeadingMag: 100, IASKt: 120, AltFt: 3500, MagVar: magVar})
}

// demoSection is the demo aircraft's switch on the cockpit page.
func (a *App) demoSection(w http.ResponseWriter) {
	fmt.Fprint(w, "<h2>Demo aircraft</h2><p class=muted>A simulated aircraft for testing the navigators with no simulator. "+
		"When it is on and no simulator runs on this host, this instance becomes the gateway and flies it. "+
		"Turning it on starts the flight test panel here, to fly it. It ends when MSFS or X-Plane starts on any host in the cockpit.</p>")
	state, button, to := "off", "turn on", "1"
	if a.DemoOn() {
		state, button, to = "on", "turn off", "0"
	}
	fmt.Fprintf(w, `<table><tr><td>Demo aircraft</td><td class=muted>%s</td><td><form method=post action="/demo?on=%s" style="display:inline"><button>%s</button></form></td></tr></table>`,
		state, to, button)
}

// demoSwitch turns the demo aircraft on or off.
func (a *App) demoSwitch(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	on := r.FormValue("on") == "1"
	a.SetDemo(on)
	if on {
		// the demo is flown from the flight test panel: start it here
		if err := a.SetEnabled(flightctl.Type, true); err != nil {
			a.Opts.Logger.Warn("fshub: starting the flight test panel", "error", err)
		}
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}
