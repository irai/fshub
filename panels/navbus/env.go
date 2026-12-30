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
	"sync/atomic"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/fs/facility"
	"github.com/irai/fshub/gns/airspace"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gns/terrain"
	"github.com/irai/fshub/panels"
)

// Env is the navigation data an instance loads once and shares with its
// navigator panels (panels.Config.Env).
type Env struct {
	DB   *navdb.DB
	CIFP *navdb.ProcDB // procedures of files (CIFP, X-Plane), or nil
	// Terrain is this host's terrain, or nil. Panels use TerrainNow, which
	// has none while terrain is off.
	Terrain *terrain.DB
	// Airspace is a set given to the Env, or nil. Panels use Airspaces,
	// which also has the files and what the gateway sends.
	Airspace *airspace.Set
	// PlansDir is where navigators keep stored flight plans.
	PlansDir string
	// SimProcs: take procedures from the simulator over the bus.
	SimProcs bool

	refreshMu  sync.Mutex
	refreshing bool
	syncUsers  []syncUser    // the panels that called SyncSim
	wake       chan struct{} // the switches changed: sync now

	airMu      sync.Mutex
	nearAir    *airspace.Set // the gateway's (airspace.go)
	nearAirVer bus.Version
	fileAir    map[string]*airspace.Set // of the files, by source (switch.go)

	// the switches (switch.go)
	opts     EnvOptions // where the files are
	loaded   bool       // made by LoadEnv
	applyMu  sync.Mutex // one Apply at a time
	offMu    sync.Mutex
	off      panels.DataOff
	faults   map[string]string // why a source can't be read
	cifpFile *navdb.ProcDB     // the CIFP file, once read
	epoch    atomic.Uint64
}

// syncUser is one panel that keeps SyncSim running: its Run context and its
// port.
type syncUser struct {
	ctx  context.Context
	port bus.Port
}

// EnvOptions are the data locations (the old -data, -cifp, -terrain and
// -airspace flags).
type EnvOptions struct {
	DataDir, CIFP, TerrainDir, Airspace, PlansDir string
	NoSimProcs                                    bool
	// NavFile is the user's X-Plane earth_nav.dat (navdb.XPlaneNavFile), ""
	// for none: more navaids, used before those of DataDir.
	NavFile string
	// Off is what is switched off (Env.Apply changes it).
	Off panels.DataOff
	// TerrainDB is terrain the caller already opened (the app's download
	// cache). It is used instead of TerrainDir.
	TerrainDB *terrain.DB
	// FixFile is an X-Plane earth_fix.dat whose fixes (intersections) are
	// added when DataDir has no earth_fix.dat of its own. The simulator
	// gives fshub airports but not enroute fixes, so without this a
	// navigator finds only the demo fixes. The app fills it from the local
	// X-Plane install (navdb.XPlaneFixFile).
	FixFile string
	// XPlaneCIFP is the CIFP folder of an X-Plane install (one file per
	// airport, navdb.XPlaneCIFPDir). The navigators take procedures from it
	// when neither the simulator nor the CIFP file has them: X-Plane gives
	// fshub no procedures over UDP.
	XPlaneCIFP string
	// XPlaneAirspace is the OpenAir airspace file of an X-Plane install
	// (navdb.XPlaneAirspaceFile), used when Airspace is empty or off. Neither
	// simulator gives fshub airspace, so without a file on this host or the
	// gateway the navigators draw none.
	XPlaneAirspace string
	// VFRFile is the user's file of VFR waypoints (navdb.LoadVFRFile), "" for
	// none.
	VFRFile string
}

// LoadEnv loads navigation data. With no data dir it uses the built-in
// demo set (Sydney area). A file that can't be read is logged and noted
// (Fault), and the panels run without it.
func LoadEnv(o EnvOptions, log *slog.Logger) *Env {
	e := &Env{PlansDir: o.PlansDir, SimProcs: !o.NoSimProcs, opts: o, loaded: true}
	e.setOff(o.Off)
	e.DB = e.loadDB(log)
	e.setProcFiles(log)
	if o.TerrainDB != nil {
		e.Terrain = o.TerrainDB
	} else if o.TerrainDir != "" {
		t, err := terrain.Open(o.TerrainDir)
		if err != nil {
			e.fault(log, "terrain", err, panels.DataSource(panels.DataTerrain, panels.SourceFile))
		}
		e.Terrain = t
	}
	e.loadAirspace(log)
	return e
}

// hasFile reports whether dir (which may be "") holds a file called name.
func hasFile(dir, name string) bool {
	if dir == "" {
		return false
	}
	fi, err := os.Stat(filepath.Join(dir, name))
	return err == nil && !fi.IsDir()
}

// simSyncCheck is how often SyncSim looks for the simulator.
var simSyncCheck = 5 * time.Second

// SyncSim keeps the instance's navigation data in step with the gateway
// while ctx runs. Each time the gateway's procedure source appears on the
// bus (a simulator with facility records, or the gateway's cache of one),
// it:
//
//   - adds the world airport list (FacAirportList) to the database as
//     partial airports, so any of them can be spelled and drawn;
//   - adds the world waypoint list (FacWaypointList) as intersections, so
//     its enroute fixes can be entered and are drawn.
//
// The host also takes the airspace around the aircraft
// from the gateway (airspace.go).
//
// While it runs, an ident the database lacks is looked up at the gateway as
// it is spelled (WAYPOINT_FIND, find.go).
//
// Every panel that reads the Env's database calls it from Run: the
// navigators, the displays with a map, the instructor panels. One sync runs
// per Env, for as long as any of those panels does.
func (e *Env) SyncSim(ctx context.Context, port bus.Port) {
	if e == nil || e.DB == nil {
		return
	}
	e.watchAirspace(port)
	e.refreshMu.Lock()
	e.syncUsers = append(e.syncUsers, syncUser{ctx, port})
	if e.refreshing {
		e.refreshMu.Unlock()
		return
	}
	e.refreshing = true
	e.wake = make(chan struct{}, 1)
	wake := e.wake
	e.refreshMu.Unlock()
	// user is a panel that still runs; ok is false, and the sync over, when
	// none does
	user := func() (u syncUser, ok bool) {
		e.refreshMu.Lock()
		defer e.refreshMu.Unlock()
		live := e.syncUsers[:0]
		for _, u := range e.syncUsers {
			if u.ctx.Err() == nil {
				live = append(live, u)
			}
		}
		for i := len(live); i < len(e.syncUsers); i++ {
			e.syncUsers[i] = syncUser{}
		}
		e.syncUsers = live
		if len(live) == 0 {
			e.refreshing = false
			return syncUser{}, false
		}
		return live[0], true
	}
	go func() {
		var listDone, fixDone, navDone bus.Addr // the sim panel each was last done with
		epoch := e.Epoch()
		tk := time.NewTicker(simSyncCheck)
		defer tk.Stop()
		for {
			u, ok := user()
			if !ok {
				return // the finder of the last panel fails from here on
			}
			ctx, port := u.ctx, u.port
			e.DB.SetFinder(finder(ctx, port))
			addr := procsAddr(port)
			if addr == 0 {
				listDone, fixDone, navDone = 0, 0, 0 // the simulator went away: again when it is back
			}
			if n := e.Epoch(); n != epoch {
				epoch, listDone, fixDone, navDone = n, 0, 0, 0 // the switches changed
			}
			if addr != 0 && addr != listDone && e.loadAirportList(ctx, port, addr) {
				listDone = addr
			}
			if addr != 0 && addr != fixDone && e.loadWaypointList(ctx, port, addr) {
				fixDone = addr
			}
			if addr != 0 && addr != navDone && e.loadNavaidList(ctx, port, addr) {
				navDone = addr
			}
			select {
			case <-ctx.Done(): // this panel stopped: carry on with another
			case <-wake:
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
	if !e.On(panels.DataAirports, panels.SourceSimulator) {
		return true // nothing to do until it is on
	}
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
	if !e.On(panels.DataFixes, panels.SourceSimulator) {
		return true // nothing to do until it is on
	}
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

// loadNavaidList fetches the simulator's world navaid list from the sim panel
// and adds its VORs and NDBs, in the place of the same ones of the files
// (navdb.DB.AddNavaids). It reports false like loadWaypointList.
func (e *Env) loadNavaidList(ctx context.Context, port bus.Port, sim bus.Addr) bool {
	if !e.On(panels.DataNavaids, panels.SourceSimulator) {
		return true // nothing to do until it is on
	}
	if p, ok := port.Directory().Get(sim); !ok || p.Desc == nil || !p.Desc.HasCap(CapNavaidList) {
		return false
	}
	cctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	obj, err := port.Objects().Fetch(cctx, sim, FacNavaidList, FacSchema)
	if err != nil {
		return false
	}
	list, err := DecodeNavaidList(obj.Data)
	if err != nil {
		slog.Warn("navbus: simulator navaid list", "error", err)
		return true // a bad list is not fetched again from this sim panel
	}
	ws := make([]*navdb.Waypoint, 0, len(list))
	for _, a := range list {
		w := &navdb.Waypoint{Ident: a.Ident, Region: a.Region, SubType: a.Type, Pos: geo.LatLon{Lat: a.Lat, Lon: a.Lon},
			ElevFt: a.ElevFt, FreqKHz: a.FreqKHz, Source: navdb.SourceSimulator, MagVar: math.NaN()}
		switch a.Type {
		case facility.NavaidVOR, facility.NavaidVORDME, facility.NavaidDME:
			w.Kind = navdb.VOR
		case facility.NavaidNDB:
			w.Kind = navdb.NDB
		default:
			continue
		}
		ws = append(ws, w)
	}
	n := e.DB.AddNavaids(ws)
	slog.Info("navbus: simulator navaid list", "navaids", len(list), "added", n)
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

// DecodeNavaidList decodes the FacNavaidList object.
func DecodeNavaidList(b []byte) ([]facility.ListNavaid, error) {
	var list []facility.ListNavaid
	return list, decodeList(b, &list)
}

func decodeList(b []byte, v any) error {
	zr, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		return err
	}
	return json.NewDecoder(zr).Decode(v)
}
