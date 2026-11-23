package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/irai/fshub/app"
)

// runNode is `fshub node`: join the bus, become the gateway if this is the
// FS host.
func runNode(args []string) {
	fl := flag.NewFlagSet("node", flag.ExitOnError)
	iface := fl.String("iface", "", "network interface (default: the one with the default route)")
	noSim := fl.Bool("nosim", false, "never connect to a simulator on this host")
	solo := fl.Bool("solo", false, "no network: run everything in this process")
	fl.Parse(args)
	a, err := app.New(app.Options{Version: version, Iface: *iface, NoSim: *noSim, Solo: *solo})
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
