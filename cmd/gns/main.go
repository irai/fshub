// Command gns runs the clean-room GNS 530W-style navigator in a browser.
//
//	go run ./cmd/gns                      # demo flight, built-in demo data
//	go run ./cmd/gns -data D:\ourairports # real open data
//	go run ./cmd/gns -sim msfs            # follow MSFS (or xplane / auto)
//	go run ./cmd/gns -data D:\ourairports -cifp D:\FAACIFP18  # + US procedures
//	go run ./cmd/gns -terrain D:\srtm     # SRTM .hgt tiles for the TERRAIN page
//
// Then open http://localhost:8530.
package main

import (
	"flag"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gns/terrain"
	"github.com/irai/fshub/gns/unit"
)

func main() {
	dataDir := flag.String("data", "", "folder with OurAirports CSVs (airports.csv, navaids.csv, ...) and optional earth_fix.dat; empty uses a small demo set")
	simName := flag.String("sim", "demo", "position source: demo, msfs, xplane or auto")
	addr := flag.String("addr", "localhost:8530", "HTTP listen address")
	plansPath := flag.String("plans", "", "file for stored flight plans (default: <user config dir>/fshub/gns-flightplans.json)")
	cifpPath := flag.String("cifp", "", "FAA CIFP file (FAACIFP18, ARINC 424) for approaches, SIDs and STARs; US only")
	terrainDir := flag.String("terrain", "", "folder with SRTM .hgt terrain tiles (N34E150.hgt ...) for the TERRAIN page and ESA/MSA; empty shows Ter N/A")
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
	if *terrainDir != "" {
		tdb, err := terrain.Open(*terrainDir)
		if err != nil {
			slog.Error("gns: terrain data", "error", err)
			os.Exit(1)
		}
		u.SetTerrain(tdb)
		slog.Info("gns: terrain tiles found", "tiles", tdb.Tiles())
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
			}
		}
	}()

	slog.Info("gns: open the unit in a browser", "url", "http://"+*addr, "source", src.Name())
	if err := http.ListenAndServe(*addr, newServer(u, src)); err != nil {
		slog.Error("gns: http", "error", err)
		os.Exit(1)
	}
}
