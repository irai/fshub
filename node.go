package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/irai/fshub/app"
	"github.com/irai/fshub/panels/navbus"
)

// runNode is `fshub node`: join the bus, host panels, and become the
// gateway if this is the FS host.
func runNode(args []string) {
	fl := flag.NewFlagSet("node", flag.ExitOnError)
	iface := fl.String("iface", "", "network interface (default: the one with the default route)")
	noSim := fl.Bool("nosim", false, "never connect to a simulator on this host")
	noHW := fl.Bool("nohw", false, "don't host USB/TCP hardware panels")
	solo := fl.Bool("solo", false, "no network: run everything in this process")
	web := fl.String("web", "", "HTTP address for panels in a browser (default :8600; - for none)")
	panelList := fl.String("panel", "", "panels to run here, comma separated (gtn625, gns530)")
	var env navbus.EnvOptions
	fl.StringVar(&env.DataDir, "data", "", "folder with OurAirports CSVs and optional earth_fix.dat; empty uses demo data")
	fl.StringVar(&env.CIFP, "cifp", "", "FAA CIFP file for US procedures")
	fl.StringVar(&env.TerrainDir, "terrain", "", "folder with SRTM .hgt tiles")
	fl.StringVar(&env.Airspace, "airspace", "", "OpenAir airspace file")
	fl.BoolVar(&env.NoSimProcs, "nosimprocs", false, "don't take procedures from the simulator")
	fl.Parse(args)
	var list []string
	for _, p := range strings.Split(*panelList, ",") {
		if p = strings.TrimSpace(p); p != "" {
			list = append(list, p)
		}
	}
	a, err := app.New(app.Options{Version: version, Iface: *iface, NoSim: *noSim, NoHardware: *noHW, Solo: *solo, Web: *web, Panels: list, Env: env})
	if err != nil {
		slog.Error("fshub", "error", err)
		os.Exit(1)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if err := a.Run(ctx); err != nil {
		slog.Error("fshub", "error", err)
		os.Exit(1)
	}
}
