// Command gtn runs the clean-room GTN 625-style navigator in a browser.
//
//	go run ./cmd/gtn                      # demo flight, built-in demo data
//	go run ./cmd/gtn -data D:\ourairports # real open data
//	go run ./cmd/gtn -sim msfs            # follow MSFS (or xplane / auto)
//
// Then open http://localhost:8625.
package main

import (
	"flag"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gtn/unit"
)

func main() {
	dataDir := flag.String("data", "", "folder with OurAirports CSVs (airports.csv, navaids.csv, ...) and optional earth_fix.dat; empty uses a small demo set")
	simName := flag.String("sim", "demo", "position source: demo, msfs, xplane or auto")
	addr := flag.String("addr", "localhost:8625", "HTTP listen address")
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
	if err := http.ListenAndServe(*addr, newServer(u, src)); err != nil {
		slog.Error("gtn: http", "error", err)
		os.Exit(1)
	}
}
