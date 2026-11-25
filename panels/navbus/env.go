package navbus

import (
	"context"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/gns/airspace"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gns/terrain"
)

// Env is the navigation data an instance loads once and shares with its
// navigator panels (panels.Config.Env).
type Env struct {
	DB       *navdb.DB
	CIFP     *navdb.ProcDB // FAA CIFP procedures, or nil
	Terrain  *terrain.DB
	Airspace *airspace.Set
	// PlansDir is where navigators keep stored flight plans.
	PlansDir string
	// SimProcs: take procedures from the simulator over the bus.
	SimProcs bool
	// Cache holds airports fetched from the simulator across restarts, or
	// nil. It is this host's own: never shared with other hosts.
	Cache *navdb.WaypointCache

	refreshMu  sync.Mutex
	refreshing bool
}

// EnvOptions are the data locations (the old -data, -cifp, -terrain and
// -airspace flags).
type EnvOptions struct {
	DataDir, CIFP, TerrainDir, Airspace, PlansDir string
	NoSimProcs                                    bool
	// TerrainDB is terrain the caller already opened (the app's download
	// cache). It is used instead of TerrainDir.
	TerrainDB *terrain.DB
	// WaypointCache is the file of the simulator waypoint cache; empty
	// means no cache.
	WaypointCache string
}

// LoadEnv loads navigation data. With no data dir it uses the built-in
// demo set (Sydney area).
func LoadEnv(o EnvOptions, log *slog.Logger) (*Env, error) {
	e := &Env{DB: navdb.Demo(), PlansDir: o.PlansDir, SimProcs: !o.NoSimProcs}
	if o.DataDir != "" {
		start := time.Now()
		db, err := navdb.LoadDir(o.DataDir)
		if err != nil {
			return nil, err
		}
		e.DB = db
		log.Info("fshub: navigation data loaded", "waypoints", db.Len(), "took", time.Since(start).Round(time.Millisecond))
	}
	if o.CIFP != "" {
		f, err := os.Open(o.CIFP)
		if err != nil {
			return nil, err
		}
		e.CIFP, err = navdb.LoadCIFP(f, e.DB)
		f.Close()
		if err != nil {
			return nil, err
		}
	}
	if o.TerrainDB != nil {
		e.Terrain = o.TerrainDB
	} else if o.TerrainDir != "" {
		t, err := terrain.Open(o.TerrainDir)
		if err != nil {
			return nil, err
		}
		e.Terrain = t
	}
	if o.Airspace != "" {
		as, err := airspace.LoadFile(o.Airspace)
		if err != nil {
			return nil, err
		}
		e.Airspace = as
	}
	if o.WaypointCache != "" && e.SimProcs {
		c, err := navdb.OpenWaypointCache(o.WaypointCache, navdb.CacheSize)
		if err != nil {
			// a damaged cache starts empty; lookups still reach the sim
			log.Warn("fshub: simulator waypoint cache", "error", err)
		}
		e.DB.SetWaypointCache(c)
		e.Cache = c
		log.Info("fshub: simulator waypoint cache", "waypoints", c.Len())
	}
	return e, nil
}

// cacheRefreshCheck is how often RefreshCache looks for the simulator.
var cacheRefreshCheck = 30 * time.Second

// cacheRefreshPause is the wait between two refresh fetches, so the
// pilot's own requests are not held up.
var cacheRefreshPause = time.Second

// RefreshCache keeps the waypoint cache up to date while ctx runs: each
// time the simulator's procedure source appears on the bus (MSFS connected
// to the gateway), every cached waypoint is fetched again, so an AIRAC
// update in the simulator reaches the cache. Navigator panels call it from
// Run; only one refresher runs per Env.
func (e *Env) RefreshCache(ctx context.Context, port bus.Port) {
	if e == nil || e.Cache == nil {
		return
	}
	e.refreshMu.Lock()
	if e.refreshing {
		e.refreshMu.Unlock()
		return
	}
	e.refreshing = true
	e.refreshMu.Unlock()
	go func() {
		defer func() {
			e.refreshMu.Lock()
			e.refreshing = false
			e.refreshMu.Unlock()
		}()
		var done bus.Addr // the sim panel last refreshed from
		tk := time.NewTicker(cacheRefreshCheck)
		defer tk.Stop()
		for {
			switch addr := procsAddr(port); {
			case addr == 0:
				done = 0 // the simulator went away: refresh when it is back
			case addr != done:
				start, n := time.Now(), e.Cache.Len()
				err := e.Cache.Refresh(ctx, e.DB, AirportFetcher(port, 10*time.Second), cacheRefreshPause)
				if err == nil {
					done = addr
					slog.Info("navbus: simulator waypoint cache refreshed", "waypoints", n, "kept", e.Cache.Len(),
						"took", time.Since(start).Round(time.Second))
				} else if ctx.Err() == nil {
					slog.Debug("navbus: simulator waypoint cache refresh", "error", err)
				}
			}
			select {
			case <-ctx.Done():
				return
			case <-tk.C:
			}
		}
	}()
}
