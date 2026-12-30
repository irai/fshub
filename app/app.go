// Package app is the fshub app: one instance on the bus, the panels it
// hosts, its web server, and (on the FS host) the sim connection through
// the gateway election.
package app

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"sync/atomic"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/display"
	"github.com/irai/fshub/panels/cockpit"
	"github.com/irai/fshub/panels/csvpanel"
	"github.com/irai/fshub/panels/navbus"
)

// CockpitKey is the panel key of this instance's cockpit panel.
const CockpitKey = "cockpit"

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
	// Display: "auto" (the framebuffer on a Linux device with a screen and
	// no desktop; panel windows on a Windows or Linux desktop), "fb", or
	// "none" (browser only:
	// no framebuffer and no windows).
	Display string
	FB      string // framebuffer device (default /dev/fb0)
	Touch   string // evdev touch device ("" finds one, "-" none)
	// Panels are panel types to turn on ("gtn625", "garmin.gns530", ...),
	// on top of the ones enabled in an earlier run.
	Panels []string
	// MobiFlight lists serial ports with MobiFlight boards (mapped with
	// <config dir>/mobiflight.json).
	MobiFlight []string
	Env        navbus.EnvOptions
	// TerrainCache is the folder for downloaded terrain tiles ("" =
	// <user cache dir>/fshub/terrain). Not used with Env.TerrainDir.
	TerrainCache string
	// NavCache is the folder of the gateway's copy of the simulator's
	// navigation database ("" = <user cache dir>/fshub/simnav; "-" = none).
	NavCache string
	// NavDataDir is the folder of the OurAirports files that fshub
	// downloads or copies from another host, "" for navdata in ConfigDir.
	NavDataDir string
	// NavDataURL is where they are downloaded from, "" for the OurAirports
	// web site.
	NavDataURL string
	// VFRFile is the user's file of VFR waypoints, "" for vfr-waypoints.csv in
	// ConfigDir. It need not be there.
	VFRFile string
	// ServoCache is the folder where the gateway's servos keep what they
	// learn about each aircraft ("" = <user cache dir>/fshub/servo; "-" =
	// none).
	ServoCache string
	Store      bus.Store
	Logger     *slog.Logger
}

// App is a running fshub instance.
type App struct {
	Opts     Options
	Instance *bus.Instance
	envLoad  envOnce
	data     dataState  // the data this host has (data.go)
	navGet   navFetch   // the download of the OurAirports files (navfetch.go)
	vfrGet   vfrImport  // the import of a VFR waypoint file (vfrimport.go)
	openMu   sync.Mutex // one OpenPanel or sync at a time, so two clicks start one panel
	syncMu   sync.Mutex
	svcMu    sync.Mutex        // one syncServices at a time (services.go)
	syncErr  map[string]string // panel type -> last start error, logged once
	screens  sync.Map          // panel key -> *webscreen.Encoder for the browser page and mirrors
	webViews sync.Map          // panel key -> *webView, what its browser page shows (facepage.go)
	rsg      rsgHost           // RealSimGear units on USB (realsimgear.go)
	usb      usbHost           // control devices on USB (usbcontrol.go)
	terr     terrainOnce       // terrain folder or download cache (terrain.go)
	simNav   navCacheOnce      // the simulator's navigation database on disk (demo.go)
	demoOn   atomic.Bool       // the demo aircraft is turned on, in this run only (demo.go)
	simWait  atomic.Value      // string: why a simulator running here is not connected (cockpit.HostState.SimWait)
	mcp      mcpState          // the MCP endpoint for code agents (mcp.go)

	bridgeMu    sync.Mutex
	bridgeNotes []string // fshub bridge install results (bridge.go)

	// stop ends Run, for "Stop fshub" in the settings. It is set
	// before the web server starts and is nil when Run is not running.
	stop   context.CancelFunc
	runCtx context.Context // Run's context, for mirrors

	// this host's screen (screen.go) and what it mirrors (mirror.go)
	hasScreen  bool
	mirrorMu   sync.Mutex
	mirror     *Mirror
	mirrorStop context.CancelFunc

	// panels in desktop windows, by panel type (window.go)
	winMu sync.Mutex
	wins  map[string]*display.Window

	sys        systemState // the system screen (system.go)
	figures    figures     // a host's load and memory, in its settings (settings.go)
	dark       darks       // stand-ins for failed panels (dark.go)
	corner     cornerCache // the panel on this host's own screen (screen.go)
	avsysWatch sync.Once   // the settings read the gateway's avsys object (cockpit.go)
	webPort    string      // the port of the pages, "" when off

	// the speakers windows play panels' sounds on (window.go)
	soundOnce sync.Once
	sound     soundOut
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
	// With -nosim the hooks still run, but only for the demo aircraft
	// (demo.go); they never touch MSFS or X-Plane.
	cfg.Sim = a.simHooks()
	in, err := bus.New(cfg)
	if err != nil {
		return nil, err
	}
	a.Instance = in
	return a, nil
}

// Run runs until ctx ends or the app is stopped from the settings. Such a
// stop returns nil, so the process exits with status 0
// and a service manager that restarts only on failure leaves it stopped.
func (a *App) Run(ctx context.Context) error {
	ctx, a.stop = context.WithCancel(ctx)
	defer a.stop()
	a.runCtx = ctx
	log := a.Opts.Logger
	// Take the web port first: if another fshub (or anything else) has it,
	// stop before starting panels, so the user does not end up with an
	// instance whose panels can't be opened.
	var ln net.Listener
	if a.Opts.Web != "-" {
		addr := a.Opts.Web
		if addr == "" {
			addr = ":" + strconv.Itoa(WebPort)
		}
		var err error
		if ln, err = net.Listen("tcp", addr); err != nil {
			if a.windowsOK() && askRunning(portOf(addr)) {
				fmt.Println("fshub is already running on this computer: here it is.")
				return nil
			}
			return fmt.Errorf("fshub: can't use web port %s (is fshub already running?): %w", portOf(addr), err)
		}
		defer ln.Close() // early returns below; harmless after the server closes it
		a.webPort = portOf(ln.Addr().String())
	}
	defer a.closeTerrain()
	log.Info("fshub: on the bus", "instance", strconv.FormatUint(a.Instance.ID(), 16))
	go a.installBridge()
	a.startMobiFlight(ctx)
	if !a.Opts.NoHardware {
		go a.startRealSimGear(ctx)
		go a.startUSB(ctx)
		go func() {
			// USB serial and TCP :8080 CSV panels, on every instance
			if err := csvpanel.Host(ctx, a.Instance, log); err != nil {
				log.Warn("fshub: not hosting hardware panels on this instance", "error", err)
			}
		}()
	}
	go a.shareNavData(ctx)
	go a.watchVFRFile(ctx)
	// this instance's copy of the cockpit profile (panels/cockpit)
	cp := cockpit.New(a.Opts.Store)
	cp.SetHost(a) // any host switches this one's panels (hostctl.go)
	a.Instance.AddPanel(CockpitKey, cp)
	a.moveOldPanels()
	panelsToAdd := a.Opts.Panels
	if a.useFB() {
		rest, err := a.startScreen(ctx)
		if err != nil {
			return err
		}
		panelsToAdd = rest
	}
	for _, typ := range panelsToAdd {
		if err := a.SetEnabled(typ, true); err != nil {
			return err
		}
	}
	a.syncPanels()
	a.startWindows()
	if a.windowsOK() && !a.hasScreen {
		if err := a.openSystem(); err != nil {
			log.Error("fshub: the system window", "error", err)
		}
	}
	go a.watchGateway(ctx)
	if ln != nil {
		printURLs(portOf(ln.Addr().String()))
		srv := &http.Server{Handler: a.Handler()}
		go srv.Serve(ln)
		go func() { <-ctx.Done(); srv.Close() }()
	}
	return a.Instance.Run(ctx)
}

// printURLs prints where to open the panel pages, on stdout so it stands
// out from the log: this computer, and other devices on the LAN.
func printURLs(port string) {
	fmt.Printf("\nfshub: panels in a browser: http://localhost:%s\n", port)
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
