package app

import (
	"os"
	"path/filepath"
	"sync"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/airspace"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim"
	"github.com/irai/fshub/panels/sim/demo"
	"github.com/irai/fshub/panels/sim/navcache"
)

// The demo aircraft stands in for a simulator, so navigators can be tested
// with none running (panels/sim/demo). It is turned on for this instance on
// the system screen, so no flag is needed. When it is on and no real
// simulator runs here, this instance claims the gateway with the demo
// aircraft as its simulator. The switch is not saved: fshub always starts
// with the demo off, so it never flies unless the pilot turned it on in
// this run. (Earlier versions saved it under the store key "sim.demo",
// which is no longer read.)

// demoStart is where the demo aircraft starts: the airport nearest this
// point in the navigation data (Bankstown in the demo data, as on the
// trainer).
var demoStart = geo.LatLon{Lat: -33.9244, Lon: 150.9883}

// DemoOn reports whether the demo aircraft is turned on for this instance.
func (a *App) DemoOn() bool { return a.demoOn.Load() }

// SetDemo turns the demo aircraft on or off until fshub ends. Turning it on starts it at the next election step if no simulator is connected;
// turning it off ends it within a few seconds (sim.Hooks).
func (a *App) SetDemo(on bool) { a.demoOn.Store(on) }

// simHooks connects the election to a simulator on this host, or to the
// demo aircraft.
func (a *App) simHooks() sim.Hooks {
	return sim.Hooks{NoReal: a.Opts.NoSim, DemoOn: a.DemoOn, NewDemo: a.newDemo, AircraftDir: filepath.Join(ConfigDir(), "aircraft"),
		NavCache: a.simNavCache, ServoDir: a.servoCacheDir(), Waiting: a.setSimWait, Airspace: a.airspaceFile}
}

// airspaceFile is the airspace this host read from a file, which the
// gateway shares with the hosts that have none.
func (a *App) airspaceFile() *airspace.Set {
	env, err := a.env()
	if err != nil {
		a.Opts.Logger.Warn("fshub: no airspace to share", "error", err)
		return nil
	}
	return env.Airspace
}

// setSimWait notes why a simulator that runs here is not connected, and
// logs a change.
func (a *App) setSimWait(why string) {
	if was, _ := a.simWait.Swap(why).(string); was != why && why != "" {
		a.Opts.Logger.Info("fshub: a simulator runs here but is not connected", "waiting", why)
	}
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
