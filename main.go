// Command fshub is the fshub app. Run it with no arguments: it finds the
// other fshub hosts, becomes the gateway if a simulator runs on this
// computer, hosts USB hardware panels (old CSV and native fsbus), and
// prints the address of its panel pages.
//
//	fshub                    start (flags only for a specific panel or port: fshub -h)
//	fshub bus dump           watch the instances, panels and traffic
package main

import (
	"log/slog"
	"os"
)

var version = "0.13.0"

// programLevel is Error by default: the console shows problems only, and
// -l info or -l debug shows more.
var programLevel = func() *slog.LevelVar {
	v := new(slog.LevelVar)
	v.Set(slog.LevelError)
	return v
}()

func main() {
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: programLevel}))
	slog.SetDefault(logger)
	args := os.Args[1:]
	if len(args) > 1 && args[0] == "bus" && args[1] == "dump" {
		busDump(args[2:])
		return
	}
	runApp(args)
}

func setLogLevel(level string) {
	switch level {
	case "debug":
		programLevel.Set(slog.LevelDebug)
	case "info":
		programLevel.Set(slog.LevelInfo)
	case "warn":
		programLevel.Set(slog.LevelWarn)
	default:
		programLevel.Set(slog.LevelError)
	}
}
