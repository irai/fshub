// Command gns runs the clean-room GNS 530W-style navigator in a browser.
//
//	go run ./cmd/gns                      # demo flight, built-in demo data
//	go run ./cmd/gns -data D:\ourairports # real open data
//	go run ./cmd/gns -sim msfs            # follow MSFS (or xplane / auto); procedures from the sim
//	go run ./cmd/gns -data D:\ourairports -cifp D:\FAACIFP18  # + US procedures
//	go run ./cmd/gns -terrain D:\srtm     # your own .hgt tiles (default: download as you fly)
//	go run ./cmd/gns -airspace au.txt     # OpenAir airspace file
//
// Then open http://localhost:8530.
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
	"github.com/irai/fshub/gns/unit"
	"github.com/irai/fshub/panels/garmin/gns530"
)

func main() {
	dataDir := flag.String("data", "", "folder with OurAirports CSVs (airports.csv, navaids.csv, ...) and optional earth_fix.dat; empty uses a small demo set")
	simName := flag.String("sim", "demo", "position source: demo, msfs, xplane or auto")
	addr := flag.String("addr", "localhost:8530", "HTTP listen address")
	plansPath := flag.String("plans", "", "file for stored flight plans (default: <user config dir>/fshub/gns-flightplans.json)")
	cifpPath := flag.String("cifp", "", "FAA CIFP file (FAACIFP18, ARINC 424) for approaches, SIDs and STARs; US only")
	terrainDir := flag.String("terrain", "", "folder with .hgt terrain tiles (N34E150.hgt ...) for the TERRAIN page and ESA/MSA; empty downloads tiles into <user cache dir>/fshub/terrain; off for none")
	airspacePath := flag.String("airspace", "", "OpenAir airspace file (user-supplied); empty shows no airspace")
	flag.BoolVar(&simProcs, "simprocs", true, "with -sim msfs: approaches, SIDs and STARs from the simulator's navigation database (worldwide, current AIRAC); -cifp then only fills gaps")
	flag.Parse()

	db := navdb.Demo()
	if *dataDir != "" {
		var err error
		start := time.Now()
		if db, err = navdb.LoadDir(*dataDir); err != nil {
			slog.Error("gns: loading data", "error", err)
			os.Exit(1)
		}
		slog.Info("gns: data loaded", "waypoints", db.Len(), "took", time.Since(start).Round(time.Millisecond))
	} else {
		slog.Info("gns: using built-in demo data (Sydney area); pass -data for real data")
	}

	u := unit.New(db)
	if *cifpPath != "" {
		start := time.Now()
		f, err := os.Open(*cifpPath)
		if err == nil {
			u.Procs, err = navdb.LoadCIFP(f, db)
			f.Close()
		}
		if err != nil {
			slog.Error("gns: loading CIFP", "path", *cifpPath, "error", err)
			os.Exit(1)
		}
		slog.Info("gns: procedures loaded", "airports", u.Procs.Len(), "took", time.Since(start).Round(time.Millisecond))
	}
	if tdb, err := terrain.Load(*terrainDir); err != nil {
		slog.Error("gns: terrain data", "error", err)
		os.Exit(1)
	} else if tdb != nil {
		u.SetTerrain(tdb)
		slog.Info("gns: terrain tiles", "tiles", tdb.Tiles())
	}
	if *airspacePath != "" {
		as, err := airspace.LoadFile(*airspacePath)
		if err != nil {
			slog.Error("gns: loading airspace", "path", *airspacePath, "error", err)
			os.Exit(1)
		}
		for i, w := range as.Warnings {
			if i == 20 {
				slog.Warn("gns: airspace: more warnings not shown", "total", len(as.Warnings))
				break
			}
			slog.Warn("gns: airspace", "warning", w)
		}
		slog.Info("gns: airspace loaded", "airspaces", as.Len())
		u.SetAirspace(as)
	}
	if *plansPath == "" {
		if dir, err := os.UserConfigDir(); err == nil {
			*plansPath = filepath.Join(dir, "fshub", "gns-flightplans.json")
		}
	}
	if *plansPath != "" {
		if err := u.LoadCatalog(*plansPath); err != nil {
			slog.Error("gns: loading stored flight plans", "path", *plansPath, "error", err)
		}
	}
	u.PowerOn()
	src, err := newSource(*simName, u, db)
	if err != nil {
		slog.Error("gns: position source", "error", err)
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

	slog.Info("gns: open the unit in a browser", "url", "http://"+*addr, "source", src.Name())
	if err := http.ListenAndServe(*addr, gns530.Handler(u, src.Radio, src.Steer)); err != nil {
		slog.Error("gns: http", "error", err)
		os.Exit(1)
	}
}
