// Package app is the fshub app: one instance on the bus, the panels it
// hosts, its web server, and (on the FS host) the sim connection through
// the gateway election.
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/panels/csvpanel"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim"
)

// Options configure the app.
type Options struct {
	Version string
	Host    string // shown in the cockpit; default os.Hostname
	Iface   string // network interface ("" = default route)
	NoSim   bool   // never become the gateway
	// NoHardware: don't host USB/TCP hardware panels (a second instance on
	// the same host).
	NoHardware bool
	// Web is the HTTP listen address ("" = :8600; "-" = none).
	Web string
	// Display: "auto" (the framebuffer on a Pi with a screen and no
	// desktop), "fb", or "none" (browser only).
	Display string
	FB      string // framebuffer device (default /dev/fb0)
	Touch   string // evdev touch device ("" finds one, "-" none)
	// Panels are added at start-up ("gtn625", "garmin.gns530", ...), on
	// top of the panels saved from the last run.
	Panels []string
	// MobiFlight lists serial ports with MobiFlight boards (mapped with
	// <config dir>/mobiflight.json).
	MobiFlight []string
	Env        navbus.EnvOptions
	Store      bus.Store
	Logger     *slog.Logger
}

// App is a running fshub instance.
type App struct {
	Opts     Options
	Instance *bus.Instance
	envLoad  envOnce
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
	if o.Host == "" {
		o.Host, _ = os.Hostname()
	}
	if o.Store == nil {
		s, err := bus.OpenFileStore(filepath.Join(ConfigDir(), "node.json"))
		if err != nil {
			return nil, err
		}
		o.Store = s
	}
	a := &App{Opts: o}
	tr, err := bus.ListenUDP(bus.UDPConfig{Iface: o.Iface})
	if err != nil {
		return nil, err
	}
	cfg := bus.Config{Transport: tr, Store: o.Store, App: "fshub " + o.Version, Host: o.Host, Logger: o.Logger}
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
	log := a.Opts.Logger
	log.Info("fshub: on the bus", "instance", strconv.FormatUint(a.Instance.ID(), 16))
	a.startMobiFlight(ctx)
	if !a.Opts.NoHardware {
		go func() {
			// USB serial and TCP :8080 CSV panels, on every instance
			if err := csvpanel.Host(ctx, a.Instance, log); err != nil {
				log.Warn("fshub: not hosting hardware panels on this instance", "error", err)
			}
		}()
	}
	a.restorePanels()
	go a.shareNavData(ctx)
	panelsToAdd := a.Opts.Panels
	if a.useFB() {
		rest, err := a.startScreen(ctx)
		if err != nil {
			return err
		}
		panelsToAdd = rest
	}
	for _, typ := range panelsToAdd {
		if a.hasType(typ) {
			continue
		}
		if _, err := a.AddPanel(typ, "", nil); err != nil {
			return err
		}
	}
	if a.Opts.Web != "-" {
		addr := a.Opts.Web
		if addr == "" {
			addr = ":" + strconv.Itoa(WebPort)
		}
		ln, err := net.Listen("tcp", addr)
		if err != nil {
			log.Warn("fshub: no web server", "addr", addr, "error", err)
			fmt.Printf("\nfshub: no panel pages: %v\n\n", err)
		} else {
			printURLs(portOf(addr))
			srv := &http.Server{Handler: a.Handler()}
			go srv.Serve(ln)
			go func() { <-ctx.Done(); srv.Close() }()
		}
	}
	return a.Instance.Run(ctx)
}

// printURLs prints where to open the panel pages, on stdout so it stands
// out from the log: this computer, and other devices on the LAN.
func printURLs(port string) {
	fmt.Printf("\nfshub: open the panels at http://localhost:%s\n", port)
	if ip := lanIP(); ip != "" {
		fmt.Printf("fshub: from another device: http://%s\n", net.JoinHostPort(ip, port))
	}
	fmt.Println()
}

// lanIP is this host's address on the default route. Dialling UDP sends
// nothing; it only picks the outgoing interface.
func lanIP() string {
	c, err := net.Dial("udp4", "192.0.2.1:9")
	if err != nil {
		return ""
	}
	defer c.Close()
	if a, ok := c.LocalAddr().(*net.UDPAddr); ok && !a.IP.IsLoopback() {
		return a.IP.String()
	}
	return ""
}

func portOf(addr string) string {
	_, p, err := net.SplitHostPort(addr)
	if err != nil {
		return strconv.Itoa(WebPort)
	}
	return p
}

// hasType reports whether a panel of this type (or short name) runs here.
func (a *App) hasType(typ string) bool {
	for _, k := range a.Instance.LocalKeys() {
		if p, _, ok := a.Instance.Panel(k); ok {
			t := p.Descriptor().Type
			if t == typ || filepath.Ext(t) == "."+typ {
				return true
			}
		}
	}
	return false
}

// ErrNoPanel is returned for an unknown panel key.
var ErrNoPanel = errors.New("fshub: no such panel")
