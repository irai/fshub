// Package app is the fshub app: one instance on the bus, the panels it
// hosts, and (on the FS host) the sim connection through the gateway
// election.
package app

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/panels/csvpanel"
	"github.com/irai/fshub/panels/sim"
)

// Options configure the app.
type Options struct {
	Version string
	Iface   string // network interface ("" = default route)
	Solo    bool   // no network: an in-process bus
	NoSim   bool   // never become the gateway
	// NoHardware: don't host USB/TCP hardware panels (a second instance on
	// the same host).
	NoHardware bool
	Store      bus.Store
	Logger     *slog.Logger
}

// App is a running fshub instance.
type App struct {
	Opts     Options
	Instance *bus.Instance
	Net      *bus.MemNet // solo mode
}

// ConfigDir is where fshub keeps its settings.
func ConfigDir() string {
	if d, err := os.UserConfigDir(); err == nil {
		return filepath.Join(d, "fshub")
	}
	return "."
}

// New creates the app's instance.
func New(o Options) (*App, error) {
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	if o.Store == nil {
		s, err := bus.OpenFileStore(filepath.Join(ConfigDir(), "node.json"))
		if err != nil {
			return nil, err
		}
		o.Store = s
	}
	a := &App{Opts: o}
	var tr bus.Transport
	if o.Solo {
		a.Net = bus.NewMemNet()
		tr = a.Net.Endpoint("solo")
	} else {
		u, err := bus.ListenUDP(bus.UDPConfig{Iface: o.Iface})
		if err != nil {
			return nil, err
		}
		tr = u
	}
	cfg := bus.Config{Transport: tr, Store: o.Store, App: "fshub " + o.Version, Logger: o.Logger}
	if !o.NoSim {
		cfg.Sim = sim.Hooks{}
	}
	in, err := bus.New(cfg)
	if err != nil {
		return nil, err
	}
	a.Instance = in
	return a, nil
}

// Run runs until ctx ends.
func (a *App) Run(ctx context.Context) error {
	a.Opts.Logger.Info("fshub: on the bus", "instance", a.Instance.ID())
	if !a.Opts.NoHardware {
		go func() {
			// USB serial and TCP :8080 CSV panels, on every instance
			if err := csvpanel.Host(ctx, a.Instance, a.Opts.Logger); err != nil {
				a.Opts.Logger.Warn("fshub: not hosting hardware panels on this instance", "error", err)
			}
		}()
	}
	return a.Instance.Run(ctx)
}
