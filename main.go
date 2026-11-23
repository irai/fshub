// Command fshub is the fshub app. With no arguments it joins the cockpit
// network with no configuration: it finds the other fshub hosts, becomes
// the gateway if this is the FS host, hosts USB hardware panels, and shows
// its panels on this host's screen or in a browser.
//
//	fshub                    zero-config start (same as `fshub node`)
//	fshub node [flags]       the same, with options (fshub node -h)
//	fshub bus dump           watch the instances, panels and traffic
//	fshub legacy             the pre-network hub (one process, CSV panels)
package main

import (
	"errors"
	"flag"
	"os"
	"os/signal"
	"syscall"
	"time"

	"log/slog"

	"github.com/irai/fshub/controller"
)

var (
	version     = "0.13.0"
	date        = "Nov 2026"
	downloadURL = "https://github.com/irai/fshub-bin"
)

var programLevel = new(slog.LevelVar) // Info by default

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: programLevel}))
	slog.SetDefault(logger)
	args := os.Args[1:]
	switch {
	case len(args) > 1 && args[0] == "bus" && args[1] == "dump":
		busDump(args[2:])
	case len(args) > 0 && args[0] == "node":
		runNode(args[1:])
	case len(args) > 0 && args[0] == "legacy":
		runLegacy(args[1:])
	default:
		runNode(args)
	}
}

func setLogLevel(level string) {
	switch level {
	case "debug":
		programLevel.Set(slog.LevelDebug)
	case "info":
		programLevel.Set(slog.LevelInfo)
	default:
		programLevel.Set(slog.LevelError)
	}
}

// runLegacy is the pre-network hub: one process connected to the
// simulator, CSV panels on USB and TCP :8080.
func runLegacy(args []string) {
	fl := flag.NewFlagSet("legacy", flag.ExitOnError)
	logLevel := fl.String("l", "info", "set log level to error, info, debug")
	fl.Parse(args)
	setLogLevel(*logLevel)
	var ctrl *controller.Controller
	go func() {
		sigterm := make(chan os.Signal, 1)
		signal.Notify(sigterm, os.Interrupt, syscall.SIGTERM)
		<-sigterm
		slog.Info("fshub: shutting down")
		if ctrl != nil {
			ctrl.Shutdown()
		}
		os.Exit(0)
	}()

	slog.Info("fshub: flight simulator hub (legacy)", "version", version, "date", date, "url", downloadURL)
	var err error
	for {
		ctrl, err = controller.NewController()
		if err != nil && !errors.Is(err, controller.ErrNoFlightSimulator) {
			slog.Error("error creating controller", "error", err)
			os.Exit(1)
		}
		if ctrl != nil {
			slog.Info("fshub connected", "name", ctrl.Name())
			if err = ctrl.ListenAndServe(); err != nil {
				slog.Error("error in controller", "error", err)
			}
			ctrl.Shutdown()
			ctrl = nil
		}
		time.Sleep(15 * time.Second)
	}
}
