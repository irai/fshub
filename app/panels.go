package app

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels"
	_ "github.com/irai/fshub/panels/all"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/navdata"
)

// envOnce loads navigation data the first time a navigator is added.
type envOnce struct {
	mu   sync.Mutex
	env  *navbus.Env
	err  error
	done bool
}

func (a *App) env() (*navbus.Env, error) {
	e := &a.envLoad
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.done {
		o := a.Opts.Env
		if o.PlansDir == "" {
			o.PlansDir = ConfigDir()
		}
		if o.DataDir == "" && navdata.Have(a.navCache()) {
			o.DataDir = a.navCache()
		}
		if o.FixFile == "" {
			// enroute fixes: the simulator gives airports only
			o.FixFile = navdb.XPlaneFixFile()
		}
		if o.XPlaneCIFP == "" {
			// procedures when the simulator gives none (X-Plane)
			o.XPlaneCIFP = navdb.XPlaneCIFPDir()
		}
		if o.Airspace == "" && o.XPlaneAirspace == "" {
			// airspace boundaries: neither simulator gives them
			o.XPlaneAirspace = navdb.XPlaneAirspaceFile()
		}
		if o.WaypointCache == "" {
			if d, err := os.UserCacheDir(); err == nil {
				// airports fetched from the simulator (AGENTS.md waypoint
				// cache): this host's own, never shared over the bus
				o.WaypointCache = filepath.Join(d, "fshub", "simwaypoints.json")
			}
		}
		if t, err := a.Terrain(); err != nil {
			// navigators still work, showing terrain as not available
			a.Opts.Logger.Warn("fshub: no terrain", "error", err)
		} else {
			o.TerrainDB = t
		}
		e.env, e.err = navbus.LoadEnv(o, a.Opts.Logger)
		e.done = true
	}
	return e.env, e.err
}

func (a *App) navCache() string { return filepath.Join(ConfigDir(), "navdata") }

// shareNavData serves -data to other hosts, or fetches it from one when
// this host has none, then reloads the navigators with it.
func (a *App) shareNavData(ctx context.Context) {
	if d := a.Opts.Env.DataDir; d != "" {
		a.Instance.AddPanel("navdata", &navdata.Server{Dir: d})
		return
	}
	for ctx.Err() == nil {
		changed, err := navdata.Fetch(ctx, a.Instance, a.navCache(), time.Minute)
		if err != nil {
			a.Opts.Logger.Warn("fshub: copying navigation data from another host", "error", err)
		}
		if changed {
			a.Opts.Logger.Info("fshub: navigation data copied from another host; reloading navigators")
			a.envLoad.mu.Lock()
			a.envLoad.done = false
			a.envLoad.mu.Unlock()
			a.reloadPanels()
			return
		}
		if err == nil && navdata.Have(a.navCache()) {
			return // up to date
		}
		select {
		case <-ctx.Done():
		case <-time.After(time.Minute):
		}
	}
}

// lookupType finds a registered type by full or short name (gtn625 ->
// garmin.gtn625) that people may start.
func lookupType(typ string) (panels.Info, error) {
	info, ok := panels.Lookup(typ)
	if !ok {
		for _, i := range panels.List() {
			if strings.HasSuffix(i.Type, "."+typ) {
				info, ok = i, true
			}
		}
	}
	if !ok || !info.User {
		return info, errors.New("fshub: unknown panel type " + typ)
	}
	return info, nil
}

// Enabled reports whether a panel type is turned on for this instance.
// Nothing is on until used: a panel starts the first time it is opened (in
// a browser, on this host's screen, or by a bezel that drives it) and then
// stays on, across restarts, until turned off. So an instance runs only
// the panels someone uses, and the gateway, which usually nobody looks at,
// runs only the sim panel. Services (EFB output, X-Plane facade...) are
// turned on the same way, from the gateway's page.
func (a *App) Enabled(typ string) bool {
	info, ok := panels.Lookup(typ)
	if !ok || !info.User {
		return false
	}
	v, ok := a.Opts.Store.Get(enabledKey(typ))
	return ok && v == "1"
}

func enabledKey(typ string) string { return "enabled." + typ }

// SetEnabled turns a panel type on or off for this instance, saves the
// choice and starts or stops the panel to match.
func (a *App) SetEnabled(typ string, on bool) error {
	info, err := lookupType(typ)
	if err != nil {
		return err
	}
	v := "0"
	if on {
		v = "1"
	}
	a.Opts.Store.Set(enabledKey(info.Type), v)
	if !on {
		a.CloseWindow(info.Type) // a window of a stopped panel would show a frozen screen
	}
	a.syncPanels()
	return nil
}

// IsGateway reports whether this instance is the gateway (connected to
// the simulator).
func (a *App) IsGateway() bool {
	r, _ := a.Instance.Role()
	return r == bus.RoleGateway
}

// syncPanels starts and stops this instance's panels to match what is
// enabled. Services run only while this instance is the gateway: they
// feed the simulator's data to other programs, and only the gateway is
// connected to the simulator.
func (a *App) syncPanels() {
	a.openMu.Lock()
	defer a.openMu.Unlock()
	gw := a.IsGateway()
	for _, i := range panels.List() {
		if !i.User {
			continue
		}
		want := a.Enabled(i.Type) && (i.Viewable() || gw)
		keys := a.keysOfType(i.Type)
		switch {
		case want && len(keys) == 0:
			_, err := a.AddPanel(i.Type, "", nil)
			a.logSyncError(i.Type, err)
		case !want:
			for _, k := range keys {
				if k != ScreenKey { // this host's own screen stays
					a.Instance.RemovePanel(k)
				}
			}
		}
	}
}

// logSyncError logs a panel that fails to start once, not on every sync.
func (a *App) logSyncError(typ string, err error) {
	a.syncMu.Lock()
	defer a.syncMu.Unlock()
	if a.syncErr == nil {
		a.syncErr = map[string]string{}
	}
	msg := ""
	if err != nil {
		msg = err.Error()
	}
	if a.syncErr[typ] != msg && err != nil {
		a.Opts.Logger.Error("fshub: starting panel", "type", typ, "error", err)
	}
	a.syncErr[typ] = msg
}

// watchGateway starts the enabled services when this instance becomes the
// gateway and stops them when it stops being one.
func (a *App) watchGateway(ctx context.Context) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	was := a.IsGateway()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if gw := a.IsGateway(); gw != was {
			was = gw
			a.syncPanels()
		}
	}
}

// OpenPanel returns the key of the panel of this type on this instance,
// turning the type on first if it was off.
func (a *App) OpenPanel(typ string) (string, error) {
	info, err := lookupType(typ)
	if err != nil {
		return "", err
	}
	if !a.Enabled(info.Type) {
		if err := a.SetEnabled(info.Type, true); err != nil {
			return "", err
		}
	}
	a.openMu.Lock()
	defer a.openMu.Unlock()
	if k := a.keyOfType(info.Type); k != "" {
		return k, nil
	}
	if !info.Viewable() && !a.IsGateway() {
		return "", errors.New("fshub: " + info.Title + " runs only on the gateway")
	}
	return a.AddPanel(info.Type, "", nil)
}

// keyOfType is the key of a local panel of this type, or "".
func (a *App) keyOfType(typ string) string {
	if k := a.keysOfType(typ); len(k) > 0 {
		return k[0]
	}
	return ""
}

func (a *App) keysOfType(typ string) []string {
	var out []string
	for _, k := range a.Instance.LocalKeys() {
		if p, _, ok := a.Instance.Panel(k); ok && p.Descriptor().Type == typ {
			out = append(out, k)
		}
	}
	return out
}

// AddPanel creates a panel of a registered type and puts it on the bus
// under key ("" picks one). Whether it comes back after a restart depends
// on whether its type is enabled, not on this call.
func (a *App) AddPanel(typ, key string, opts map[string]string) (string, error) {
	info, err := lookupType(typ)
	if err != nil {
		return "", err
	}
	typ = info.Type
	if key == "" {
		key = a.freeKey(typ)
	}
	env, err := a.env()
	if err != nil {
		return "", err
	}
	if opts == nil {
		opts = map[string]string{}
	}
	opts["key"] = key
	p, err := panels.New(typ, panels.Config{Options: opts, Store: a.Opts.Store, Env: env})
	if err != nil {
		return "", err
	}
	a.Instance.AddPanel(key, p)
	return key, nil
}

func (a *App) freeKey(typ string) string {
	short := typ[strings.LastIndex(typ, ".")+1:]
	used := map[string]bool{}
	for _, k := range a.Instance.LocalKeys() {
		used[k] = true
	}
	for i := 1; ; i++ {
		k := short + "-" + strconv.Itoa(i)
		if !used[k] {
			return k
		}
	}
}

// reloadPanels rebuilds this instance's panels under the same keys, so
// they pick up newly copied navigation data.
func (a *App) reloadPanels() {
	a.openMu.Lock()
	defer a.openMu.Unlock()
	for _, k := range a.Instance.LocalKeys() {
		p, _, ok := a.Instance.Panel(k)
		if !ok {
			continue
		}
		typ := p.Descriptor().Type
		if info, ok := panels.Lookup(typ); ok && info.User && info.Viewable() {
			if _, err := a.AddPanel(typ, k, nil); err != nil {
				a.Opts.Logger.Error("fshub: reloading panel", "key", k, "type", typ, "error", err)
			}
		}
	}
}

// screenPanel is a local panel with a screen.
func (a *App) screenPanel(key string) (bus.Panel, bool) {
	p, _, ok := a.Instance.Panel(key)
	if !ok {
		return nil, false
	}
	_, isScreen := p.(bus.Screen)
	return p, isScreen
}
