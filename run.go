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

// runApp is `fshub`: join the bus, host panels, and become the gateway if
// this is the FS host. Every flag is optional.
func runApp(args []string) {
	fl := flag.NewFlagSet("fshub", flag.ExitOnError)
	iface := fl.String("iface", "", "network interface (default: the one with the default route)")
	noSim := fl.Bool("nosim", false, "never connect to a simulator on this host")
	noHW := fl.Bool("nohw", false, "don't host USB/TCP hardware panels")
	web := fl.String("web", "", "HTTP address for panels in a browser (default :8600; - for none)")
	panelList := fl.String("panel", "", "panels to run here, comma separated (gtn625, gtn635, gnc355, gns530); with a screen, the first is shown on it")
	disp := fl.String("display", "auto", "auto (panel windows on a Windows or Linux desktop; full screen on a Linux device without a desktop), fb, or none (browser only)")
	fbDev := fl.String("fb", "", "framebuffer device (default /dev/fb0)")
	touch := fl.String("touch", "", "evdev touch device (default: found by name; - for none)")
	mf := fl.String("mobiflight", "", "serial ports of MobiFlight boards, comma separated (mapped in <config dir>/mobiflight.json)")
	logLevel := fl.String("l", "error", "log level: error, warn, info, debug")
	var env navbus.EnvOptions
	fl.StringVar(&env.DataDir, "data", "", "folder with OurAirports CSVs and optional earth_fix.dat; empty uses demo data")
	fl.StringVar(&env.CIFP, "cifp", "", "FAA CIFP file for US procedures")
	fl.StringVar(&env.TerrainDir, "terrain", "", "folder with .hgt terrain tiles; empty downloads tiles as you fly (settings on the cockpit page)")
	fl.StringVar(&env.Airspace, "airspace", "", "OpenAir airspace file")
	fl.BoolVar(&env.NoSimProcs, "nosimprocs", false, "don't take procedures from the simulator")
	fl.Parse(args)
	setLogLevel(*logLevel)
	list := splitList(*panelList)
	a, err := app.New(app.Options{Version: version, Iface: *iface, NoSim: *noSim, NoHardware: *noHW, Web: *web, Panels: list, Env: env,
		Display: *disp, FB: *fbDev, Touch: *touch, MobiFlight: splitList(*mf)})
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

func splitList(s string) []string {
	var out []string
	for _, p := range strings.Split(s, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
