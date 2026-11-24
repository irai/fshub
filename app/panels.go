package app

import (
	"context"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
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
			a.restorePanels()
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

// OpenPanel returns the key of the panel of this type on this instance,
// starting one if none runs yet. Opening a panel in the browser calls
// this, so there is nothing to add first.
func (a *App) OpenPanel(typ string) (string, error) {
	info, err := lookupType(typ)
	if err != nil {
		return "", err
	}
	a.openMu.Lock()
	defer a.openMu.Unlock()
	if k := a.keyOfType(info.Type); k != "" {
		return k, nil
	}
	return a.AddPanel(info.Type, "", nil)
}

// keyOfType is the key of a local panel of this type, or "".
func (a *App) keyOfType(typ string) string {
	for _, k := range a.Instance.LocalKeys() {
		if p, _, ok := a.Instance.Panel(k); ok && p.Descriptor().Type == typ {
			return k
		}
	}
	return ""
}

// AddPanel creates a panel of a registered type and puts it on the bus
// under key ("" picks one). The panel and its key are saved so it comes
// back after a restart.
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
	a.savePanels()
	return key, nil
}

// RemovePanel takes a panel off the bus and forgets it.
func (a *App) RemovePanel(key string) {
	a.Instance.RemovePanel(key)
	a.savePanels()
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

// savePanels remembers the user panels on this instance (type per key).
func (a *App) savePanels() {
	var list []string
	for _, k := range a.Instance.LocalKeys() {
		p, _, ok := a.Instance.Panel(k)
		if !ok {
			continue
		}
		d := p.Descriptor()
		if info, ok := panels.Lookup(d.Type); ok && info.User {
			list = append(list, k+"="+d.Type)
		}
	}
	a.Opts.Store.Set("panels", strings.Join(list, ","))
}

// restorePanels adds the panels saved by savePanels.
func (a *App) restorePanels() {
	s, ok := a.Opts.Store.Get("panels")
	if !ok || s == "" {
		return
	}
	for _, kv := range strings.Split(s, ",") {
		k, typ, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if _, err := a.AddPanel(typ, k, nil); err != nil {
			a.Opts.Logger.Error("fshub: restoring panel", "key", k, "type", typ, "error", err)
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
