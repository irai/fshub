package main

import (
	"context"
	"flag"
	"log/slog"
	"os"
	"os/signal"
	"time"

	"github.com/irai/fshub/bus"
)

// busDump is `fshub bus dump`: watch the instances, panels and traffic on
// the bus.
func busDump(args []string) {
	fl := flag.NewFlagSet("bus dump", flag.ExitOnError)
	iface := fl.String("iface", "", "network interface (default: the one with the default route)")
	period := fl.Duration("every", 2*time.Second, "report period")
	fl.Parse(args)
	tr, err := bus.ListenUDP(bus.UDPConfig{Iface: *iface})
	if err != nil {
		slog.Error("fshub: bus", "error", err)
		os.Exit(1)
	}
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt)
	defer cancel()
	cfg := bus.Config{Transport: tr, App: "fshub " + version + " (bus dump)", InstanceID: uint64(time.Now().UnixNano()) | 1}
	if err := bus.Dump(ctx, cfg, os.Stdout, *period); err != nil {
		slog.Error("fshub: bus dump", "error", err)
		os.Exit(1)
	}
}
