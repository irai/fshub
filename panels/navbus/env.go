package navbus

import (
	"log/slog"
	"os"
	"time"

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
}

// EnvOptions are the data locations (the old -data, -cifp, -terrain and
// -airspace flags).
type EnvOptions struct {
	DataDir, CIFP, TerrainDir, Airspace, PlansDir string
	NoSimProcs                                    bool
	// TerrainDB is terrain the caller already opened (the app's download
	// cache). It is used instead of TerrainDir.
	TerrainDB *terrain.DB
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
	return e, nil
}
