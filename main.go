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
	version     = "0.12.0"
	date        = "Jun 2026"
	downloadURL = "https://github.com/irai/fshub-bin"
)

var programLevel = new(slog.LevelVar) // Info by default

var ctrl *controller.Controller

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: programLevel}))
	slog.SetDefault(logger)
	if len(os.Args) > 2 && os.Args[1] == "bus" && os.Args[2] == "dump" {
		busDump(os.Args[3:])
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "node" {
		runNode(os.Args[2:])
		return
	}
	var logLevel string
	flag.StringVar(&logLevel, "l", "info", "set log level to error, info, debug")
	flag.Parse()
	switch logLevel {
	case "debug":
		programLevel.Set(slog.LevelDebug)
	case "info":
		programLevel.Set(slog.LevelInfo)
	default:
		programLevel.Set(slog.LevelError)
	}

	// wait for Control-C
	go func() {
		sigterm := make(chan os.Signal, 1)
		defer close(sigterm)
		signal.Notify(sigterm, os.Interrupt, syscall.SIGTERM)
		<-sigterm
		slog.Info("fshub: shutting down")
		if ctrl != nil {
			ctrl.Shutdown()
		}
		os.Exit(0)
	}()

	slog.Info("fshub: flight simulator hub", "version", version, "date", date, "url", downloadURL)
	var err error
	for {
		ctrl, err = controller.NewController()
		if err != nil && !errors.Is(err, controller.ErrNoFlightSimulator) {
			slog.Error("error creating controller", "error", err)
			os.Exit(1)
		}
		if ctrl != nil {
			slog.Info("fshub connected", "name", ctrl.Name())

			err = ctrl.ListenAndServe()
			if err != nil {
				slog.Error("error in controller", "error", err)
			}
			ctrl.Shutdown()
			ctrl = nil
		}

		time.Sleep(15 * time.Second)
	}
}
