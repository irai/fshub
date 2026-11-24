// Command gtn runs the clean-room GTN 625-style navigator in a browser.
//
//	go run ./cmd/gtn                      # demo flight, built-in demo data
//	go run ./cmd/gtn -data D:\ourairports # real open data
//	go run ./cmd/gtn -sim msfs            # follow MSFS (or xplane / auto); procedures from the sim
//	go run ./cmd/gtn -cifp D:\FAACIFP18   # US procedures from the FAA CIFP
//
// Then open http://localhost:8625.
package main

import (
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/irai/fshub/gns/airspace"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gns/terrain"
	"github.com/irai/fshub/gtn/unit"
	"github.com/irai/fshub/panels/garmin/gtn625"
)

func main() {
	dataDir := flag.String("data", "", "folder with OurAirports CSVs (airports.csv, navaids.csv, ...) and optional earth_fix.dat; empty uses a small demo set")
	simName := flag.String("sim", "demo", "position source: demo, msfs, xplane or auto")
	addr := flag.String("addr", "localhost:8625", "HTTP listen address")
	terrainDir := flag.String("terrain", "", "folder with .hgt terrain tiles (N34E150.hgt ...) for the Terrain page, map layer and ESA; empty downloads tiles into <user cache dir>/fshub/terrain; off for none")
	plansPath := flag.String("plans", "", "file for stored flight plans (default: <user config dir>/fshub/gtn-flightplans.json)")
	airspacePath := flag.String("airspace", "", "OpenAir airspace file (user-supplied); empty shows no airspace")
	cifpPath := flag.String("cifp", "", "FAA CIFP file (FAACIFP18, ARINC 424) for approaches, SIDs and STARs; US only")
	flag.BoolVar(&simProcs, "simprocs", true, "with -sim msfs: approaches, SIDs and STARs from the simulator's navigation database (worldwide, current AIRAC); -cifp then only fills gaps")
	flag.Parse()

	db := navdb.Demo()
	if *dataDir != "" {
		var err error
		start := time.Now()
		if db, err = navdb.LoadDir(*dataDir); err != nil {
			slog.Error("gtn: loading data", "error", err)
			os.Exit(1)
		}
		slog.Info("gtn: data loaded", "waypoints", db.Len(), "took", time.Since(start).Round(time.Millisecond))
	} else {
		slog.Info("gtn: using built-in demo data (Sydney area); pass -data for real data")
	}

	u := unit.New(db)
	if tdb, err := terrain.Load(*terrainDir); err != nil {
		slog.Error("gtn: terrain data", "error", err)
		os.Exit(1)
	} else if tdb != nil {
		u.SetTerrain(tdb)
		slog.Info("gtn: terrain tiles", "tiles", tdb.Tiles())
	}
	if *plansPath == "" {
		if dir, err := os.UserConfigDir(); err == nil {
			*plansPath = filepath.Join(dir, "fshub", "gtn-flightplans.json")
		}
	}
	if *plansPath != "" {
		if err := u.LoadCatalog(*plansPath); err != nil {
			slog.Error("gtn: loading stored flight plans", "path", *plansPath, "error", err)
		}
	}
	if *airspacePath != "" {
		as, err := airspace.LoadFile(*airspacePath)
		if err != nil {
			slog.Error("gtn: loading airspace", "path", *airspacePath, "error", err)
			os.Exit(1)
		}
		for i, w := range as.Warnings {
			if i == 20 {
				slog.Warn("gtn: airspace: more warnings not shown", "total", len(as.Warnings))
				break
			}
			slog.Warn("gtn: airspace", "warning", w)
		}
		u.SetAirspace(as)
		slog.Info("gtn: airspace loaded", "airspaces", as.Len())
	}
	if *cifpPath != "" {
		start := time.Now()
		f, err := os.Open(*cifpPath)
		if err == nil {
			u.Procs, err = navdb.LoadCIFP(f, db)
			f.Close()
		}
		if err != nil {
			slog.Error("gtn: loading CIFP", "path", *cifpPath, "error", err)
			os.Exit(1)
		}
		// airports with procedures that the waypoint data lacks
		added := 0
		for _, a := range u.Procs.Airports() {
			if len(db.FindKind(a.Ident, navdb.Airport, a.Pos)) == 0 {
				db.Add(a)
				added++
			}
		}
		slog.Info("gtn: procedures loaded", "airports", u.Procs.Len(), "added", added, "took", time.Since(start).Round(time.Millisecond))
	}
	src, err := newSource(*simName, u, db)
	if err != nil {
		slog.Error("gtn: position source", "error", err)
		os.Exit(1)
	}
	go func() {
		t := time.NewTicker(200 * time.Millisecond)
		for range t.C {
			if s, ok := src.State(); ok {
				u.Update(s)
				src.Couple()
			}
		}
	}()

	// hand the simulator GPS back on Ctrl-C
	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
		<-sig
		src.Release()
		os.Exit(0)
	}()

	slog.Info("gtn: open the unit in a browser", "url", "http://"+*addr, "source", src.Name())
	if err := http.ListenAndServe(*addr, gtn625.Handler(u, src.Steer)); err != nil {
		slog.Error("gtn: http", "error", err)
		os.Exit(1)
	}
}
