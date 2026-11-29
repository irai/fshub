package navbus

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/fs/facility"
	"github.com/irai/fshub/gns/airspace"
	"github.com/irai/fshub/gns/geo"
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
	// FixFile is an X-Plane earth_fix.dat whose fixes (intersections) are
	// added when DataDir has no earth_fix.dat of its own. The simulator
	// gives fshub airports but not enroute fixes, so without this a
	// navigator finds only the demo fixes. The app fills it from the local
	// X-Plane install (navdb.XPlaneFixFile).
	FixFile string
	// XPlaneCIFP is the CIFP folder of an X-Plane install (one file per
	// airport, navdb.XPlaneCIFPDir). When there is no CIFP file, the
	// navigators take procedures from it whenever the simulator gives them
	// none: X-Plane gives fshub no procedures over UDP.
	XPlaneCIFP string
	// XPlaneAirspace is the OpenAir airspace file of an X-Plane install
	// (navdb.XPlaneAirspaceFile), used when Airspace is empty. Neither
	// simulator gives fshub airspace, so without a file the navigators draw
	// none. Unlike Airspace, a file that fails to load is only logged.
	XPlaneAirspace string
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
	if o.FixFile != "" && !hasFile(o.DataDir, "earth_fix.dat") {
		start, n := time.Now(), e.DB.Len()
		if err := navdb.LoadXPlaneFixFile(e.DB, o.FixFile); err != nil {
			// navigators still work, with airports, navaids and demo fixes
			log.Warn("fshub: X-Plane fixes", "error", err)
		} else {
			log.Info("fshub: X-Plane fixes loaded", "file", o.FixFile, "fixes", e.DB.Len()-n,
				"took", time.Since(start).Round(time.Millisecond))
		}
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
	} else if o.XPlaneCIFP != "" {
		e.CIFP = navdb.NewFetchProcDB(navdb.XPlaneCIFPFetcher(o.XPlaneCIFP, e.DB), 3*time.Second, nil)
		log.Info("fshub: X-Plane procedures", "dir", o.XPlaneCIFP)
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
	} else if o.XPlaneAirspace != "" {
		start := time.Now()
		as, err := airspace.LoadFile(o.XPlaneAirspace)
		if err != nil {
			// navigators still work, without airspace
			log.Warn("fshub: X-Plane airspace", "error", err)
		} else {
			e.Airspace = as
			log.Info("fshub: X-Plane airspace loaded", "file", o.XPlaneAirspace, "airspaces", as.Len(),
				"took", time.Since(start).Round(time.Millisecond))
		}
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

// hasFile reports whether dir (which may be "") holds a file called name.
func hasFile(dir, name string) bool {
	if dir == "" {
		return false
	}
	fi, err := os.Stat(filepath.Join(dir, name))
	return err == nil && !fi.IsDir()
}

// simSyncCheck is how often SyncSim looks for the simulator, and
// cacheRetry how long it waits before trying a failed cache refresh again.
var (
	simSyncCheck = 5 * time.Second
	cacheRetry   = 30 * time.Second
)

// cacheRefreshPause is the wait between two refresh fetches, so the
// pilot's own requests are not held up.
var cacheRefreshPause = time.Second

// SyncSim keeps the instance's navigation data in step with the simulator
// while ctx runs. Each time the simulator's procedure source appears on the
// bus (MSFS connected to the gateway), it:
//
//   - adds the simulator's world airport list (FacAirportList, MSFS 2024)
//     to the database as partial airports, so any of them can be spelled;
//   - adds the simulator's world waypoint list (FacWaypointList, MSFS 2024)
//     as intersections, so its enroute fixes can be entered and are drawn;
//   - fetches every waypoint in the waypoint cache again, so an AIRAC update
//     in the simulator reaches the cache.
//
// Navigator panels call it from Run; only one runs per Env.
func (e *Env) SyncSim(ctx context.Context, port bus.Port) {
	if e == nil {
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
		var listDone, fixDone, cacheDone bus.Addr // the sim panel each was last done with
		var cacheTried time.Time
		tk := time.NewTicker(simSyncCheck)
		defer tk.Stop()
		for {
			addr := procsAddr(port)
			if addr == 0 {
				listDone, fixDone, cacheDone = 0, 0, 0 // the simulator went away: again when it is back
			}
			if addr != 0 && addr != listDone && e.loadAirportList(ctx, port, addr) {
				listDone = addr
			}
			if addr != 0 && addr != fixDone && e.loadWaypointList(ctx, port, addr) {
				fixDone = addr
			}
			if addr != 0 && addr != cacheDone && e.Cache != nil && time.Since(cacheTried) >= cacheRetry {
				cacheTried = time.Now()
				start, n := time.Now(), e.Cache.Len()
				err := e.Cache.Refresh(ctx, e.DB, AirportFetcher(port, 10*time.Second), cacheRefreshPause)
				if err == nil {
					cacheDone = addr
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

// loadAirportList fetches the simulator's world airport list from the sim
// panel and adds it to the database. It reports false while the list is not
// there yet (the gateway is still reading it, or the simulator has none:
// X-Plane, the demo aircraft).
func (e *Env) loadAirportList(ctx context.Context, port bus.Port, sim bus.Addr) bool {
	cctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	obj, err := port.Objects().Fetch(cctx, sim, FacAirportList, FacSchema)
	if err != nil {
		return false
	}
	list, err := DecodeAirportList(obj.Data)
	if err != nil {
		slog.Warn("navbus: simulator airport list", "error", err)
		return true // a bad list is not fetched again from this sim panel
	}
	ws := make([]*navdb.Waypoint, len(list))
	for i, a := range list {
		ws[i] = &navdb.Waypoint{Ident: a.Ident, Region: a.Region, Pos: geo.LatLon{Lat: a.Lat, Lon: a.Lon}, Source: navdb.SourceSimulator,
			ElevFt: a.ElevFt, MagVar: math.NaN()}
	}
	n := e.DB.AddPartial(ws)
	slog.Info("navbus: simulator airport list", "airports", len(list), "added", n)
	return true
}

// loadWaypointList fetches the simulator's world waypoint list from the sim
// panel and adds its fixes to the database. Like loadAirportList it reports
// false while the list is not there yet, and then for good with a simulator
// that has none (X-Plane, MSFS 2020, the demo aircraft): the sim panel
// advertises CapWaypointList only when it can serve one.
func (e *Env) loadWaypointList(ctx context.Context, port bus.Port, sim bus.Addr) bool {
	if p, ok := port.Directory().Get(sim); !ok || p.Desc == nil || !p.Desc.HasCap(CapWaypointList) {
		return false
	}
	cctx, cancel := context.WithTimeout(ctx, 2*time.Minute)
	defer cancel()
	obj, err := port.Objects().Fetch(cctx, sim, FacWaypointList, FacSchema)
	if err != nil {
		return false
	}
	list, err := DecodeWaypointList(obj.Data)
	if err != nil {
		slog.Warn("navbus: simulator waypoint list", "error", err)
		return true // a bad list is not fetched again from this sim panel
	}
	ws := make([]*navdb.Waypoint, len(list))
	for i, a := range list {
		ws[i] = &navdb.Waypoint{Ident: a.Ident, Region: a.Region, Pos: geo.LatLon{Lat: a.Lat, Lon: a.Lon},
			Source: navdb.SourceSimulator, MagVar: math.NaN()}
	}
	n := e.DB.AddFixes(ws)
	slog.Info("navbus: simulator waypoint list", "waypoints", len(list), "added", n)
	return true
}

// DecodeAirportList decodes the FacAirportList object.
func DecodeAirportList(b []byte) ([]facility.ListAirport, error) {
	var list []facility.ListAirport
	return list, decodeList(b, &list)
}

// DecodeWaypointList decodes the FacWaypointList object.
func DecodeWaypointList(b []byte) ([]facility.ListWaypoint, error) {
	var list []facility.ListWaypoint
	return list, decodeList(b, &list)
}

func decodeList(b []byte, v any) error {
	zr, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return err
	}
	return json.NewDecoder(zr).Decode(v)
}
