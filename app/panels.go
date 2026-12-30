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
	done bool
}

// env returns the navigation data, and loads it the first time. A file that
// can't be read is shown on the Data page; the panels run without it.
func (a *App) env() *navbus.Env {
	e := &a.envLoad
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.done {
		o := a.envOptions()
		o.Off = a.dataOff()
		if t, err := a.Terrain(); err != nil {
			// navigators still work, showing terrain as not available
			a.Opts.Logger.Warn("fshub: no terrain", "error", err)
		} else {
			o.TerrainDB = t
		}
		e.env = navbus.LoadEnv(o, a.Opts.Logger)
		e.done = true
	}
	return e.env
}

// envOptions is where this host's data is: the start options, and what is
// found on this computer.
func (a *App) envOptions() navbus.EnvOptions {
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
	if o.NavFile == "" {
		o.NavFile = navdb.XPlaneNavFile()
	}
	if o.XPlaneCIFP == "" {
		// procedures when the simulator gives none (X-Plane)
		o.XPlaneCIFP = navdb.XPlaneCIFPDir()
	}
	if o.XPlaneAirspace == "" {
		// airspace boundaries: neither simulator gives them
		o.XPlaneAirspace = navdb.XPlaneAirspaceFile()
	}
	if f := a.vfrFile(); o.VFRFile == "" && isFile(f) {
		o.VFRFile = f
	}
	return o
}

// isFile reports whether path is a file.
func isFile(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && !fi.IsDir()
}

// navCache is fshub's own folder for the OurAirports files.
func (a *App) navCache() string {
	if a.Opts.NavDataDir != "" {
		return a.Opts.NavDataDir
	}
	return filepath.Join(ConfigDir(), "navdata")
}

// vfrFile is where this host keeps the user's file of VFR waypoints: the
// Import button puts it there (vfrimport.go), or the user does.
func (a *App) vfrFile() string {
	if a.Opts.VFRFile != "" {
		return a.Opts.VFRFile
	}
	return filepath.Join(ConfigDir(), navdb.VFRFileName)
}

// watchVFRFile loads the VFR waypoints again when the user adds, changes or
// removes the file, so nothing has to be restarted. The file stays on this
// host: it is the user's, and its terms are not known.
func (a *App) watchVFRFile(ctx context.Context) {
	stamp := func() string {
		fi, err := os.Stat(a.vfrFile())
		if err != nil || fi.IsDir() {
			return ""
		}
		return fi.ModTime().String() + " " + strconv.FormatInt(fi.Size(), 10)
	}
	last := stamp()
	tk := time.NewTicker(vfrFileCheck)
	defer tk.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
		case <-a.vfrGet.ready():
		}
		now := stamp()
		if now == last {
			continue
		}
		last = now
		a.envLoad.mu.Lock()
		env := a.envLoad.env
		a.envLoad.mu.Unlock()
		if env != nil { // else it is read when a panel starts
			env.SetVFRFile(a.envOptions().VFRFile, a.Opts.Logger)
		}
	}
}

// vfrFileCheck is how often watchVFRFile looks at the file.
var vfrFileCheck = 5 * time.Second

// navDataCheck is how often shareNavData looks at the gateway's copy.
var navDataCheck = 15 * time.Second

// shareNavData keeps the waypoint base data (the open data files) the same
// on every host, with the gateway's copy as the master:
//
//   - the gateway serves its data, from -data or from its copy;
//   - a host started with -data keeps and serves its own, so a gateway with
//     none can take it from there;
//   - every other host copies the gateway's files into its own folder (any
//     other host's while the gateway serves none) and loads them again
//     when they change. It keeps the copy, so the data is there at the next
//     start before the gateway is.
//
// Files that this host downloaded (navfetch.go) are loaded, and served by the
// gateway, the same way.
//
// Each host still reads the data from its own memory: only the files move.
func (a *App) shareNavData(ctx context.Context) {
	log := a.Opts.Logger
	own := a.Opts.Env.DataDir // given with -data: never replaced
	serving := ""             // the folder the navdata panel serves, or ""
	synced := ""              // the index of the copy this host last made
	var warned string
	tk := time.NewTicker(navDataCheck)
	defer tk.Stop()
	fetched, downloaded := a.navGet.ready(), false
	for {
		changed := false
		if own == "" {
			if src, ok := navdata.Pick(a.Instance.Directory()); ok {
				idx, err := navdata.Index(ctx, a.Instance, src)
				if err == nil && string(idx) != synced {
					if changed, err = navdata.FetchFrom(ctx, a.Instance, src, a.navCache()); err == nil {
						synced = string(idx)
					}
				}
				if err != nil && ctx.Err() == nil && err.Error() != warned {
					warned = err.Error() // once, not every check
					log.Warn("fshub: copying navigation data from another host", "error", err)
				}
			}
		}
		changed, downloaded = changed || downloaded, false
		// what this host serves: its -data always, its copy while it is the
		// gateway
		dir := own
		if dir == "" && a.IsGateway() && navdata.Have(a.navCache()) {
			dir = a.navCache()
		}
		switch {
		case dir == "" && serving != "":
			a.Instance.RemovePanel("navdata")
		case dir != "" && (dir != serving || changed):
			a.Instance.AddPanel("navdata", &navdata.Server{Dir: dir}) // again when the files changed
		}
		serving = dir
		if changed {
			log.Info("fshub: new navigation data")
			a.envLoad.mu.Lock()
			env := a.envLoad.env
			a.envLoad.mu.Unlock()
			if env != nil { // else it is read when a panel starts
				env.SetDataDir(a.navCache(), log)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
		case <-fetched:
			downloaded = true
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
// turned on for the whole cockpit, in its profile; this host's store keeps
// a copy of that (services.go).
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
// choice and starts or stops the panel to match. A service is turned on or
// off for the whole cockpit.
func (a *App) SetEnabled(typ string, on bool) error {
	info, err := lookupType(typ)
	if err != nil {
		return err
	}
	if cp, ok := a.cockpitPanel(); ok && !info.Viewable() {
		if err := a.setService(cp, info.Type, on); err != nil {
			return err
		}
	} else {
		a.Opts.Store.Set(enabledKey(info.Type), onOff(on))
	}
	if !on {
		a.closeWindow(info.Type) // a window of a stopped panel would show a frozen screen
	}
	a.syncPanels()
	return nil
}

// moveOldPanels carries the settings of a panel type that is gone to the
// one that took its place: the flight instructor is part of the instructor
// panel now. A panel that was a page in the browser had no window, so its
// successor gets one.
func (a *App) moveOldPanels() {
	const old, now = "fshub.aiinstructor", "fshub.instructor"
	st := a.Opts.Store
	first := false
	if v, ok := st.Get(enabledKey(old)); ok && v != "" {
		if v == "1" {
			st.Set(enabledKey(now), "1")
		}
		st.Set(enabledKey(old), "")
		first = true
	}
	const moved = "moved.instructor"
	if v, _ := st.Get(moved); v == "" {
		st.Set(moved, "1")
		first = true
	}
	if !first {
		return
	}
	if v, _ := st.Get(enabledKey(now)); v == "1" {
		if w, _ := st.Get(windowKey(now)); w == "" {
			st.Set(windowKey(now), "{}")
		}
	}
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
				a.Instance.RemovePanel(k)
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
// gateway and stops them when it stops being one, and follows their
// switches in the cockpit profile, which any host changes.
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
		// a simulator on another host ends the demo here, connected or not
		if a.DemoOn() {
			if s := a.realSim(); s != "" {
				a.stopDemo(s)
			}
		}
		changed := a.syncServices()
		a.syncData()
		a.syncHome()
		a.syncTerrain()
		if gw := a.IsGateway(); gw != was || changed {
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
	env := a.env()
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

// screenPanel is a local panel with a screen.
func (a *App) screenPanel(key string) (bus.Panel, bool) {
	p, _, ok := a.Instance.Panel(key)
	if !ok {
		return nil, false
	}
	_, isScreen := p.(bus.Screen)
	return p, isScreen
}
