// Package panels is the panel registry. Each panel type lives in its own
// package under panels/ and registers itself in init; panels/all imports
// them all. Adding a panel type touches only its package, one line in
// panels/all and the bus/labels registry. See "Panel registry" in
// docs/network-architecture.md.
package panels

import (
	"errors"
	"sort"
	"sync"

	"github.com/irai/fshub/bus"
)

// Config is what a panel constructor gets.
type Config struct {
	// Options are panel-specific settings (from the command line or the
	// browser).
	Options map[string]string
	// Store keeps the panel's settings across restarts.
	Store bus.Store
	// Env holds shared resources the app loaded once (navigation data,
	// terrain...). Panels type-assert what they need.
	Env any
}

// Factory builds a panel.
type Factory func(cfg Config) (bus.Panel, error)

// Info describes a registered panel type.
type Info struct {
	Type string // bus/labels panel type name
	// Title is shown on the browser's cockpit page and the Pi picker.
	Title string
	// Screen: the panel draws a screen (can be a Pi's or a browser panel).
	Screen bool
	// Page: the panel has its own browser page (Handler) but no screen.
	// Screen and Page panels are on by default on every instance; other
	// user panels are services, off by default and run only on the gateway.
	Page bool
	// User: people may start it by hand (false for the sim panel and
	// hardware proxies, which the app creates itself).
	User bool
	New  Factory
}

// Viewable reports whether the panel is something people look at (it has
// a screen or a page), as opposed to a background service.
func (i Info) Viewable() bool { return i.Screen || i.Page }

var (
	mu  sync.Mutex
	reg = map[string]Info{}
)

// Register adds a panel type. It panics on a duplicate (a programming
// error caught at start-up).
func Register(i Info) {
	mu.Lock()
	defer mu.Unlock()
	if _, dup := reg[i.Type]; dup {
		panic("panels: duplicate registration of " + i.Type)
	}
	reg[i.Type] = i
}

// ErrUnknown is returned for an unregistered panel type.
var ErrUnknown = errors.New("panels: unknown panel type")

// New builds a panel of a registered type.
func New(typ string, cfg Config) (bus.Panel, error) {
	mu.Lock()
	i, ok := reg[typ]
	mu.Unlock()
	if !ok {
		return nil, ErrUnknown
	}
	if cfg.Options == nil {
		cfg.Options = map[string]string{}
	}
	return i.New(cfg)
}

// Lookup returns a registered type.
func Lookup(typ string) (Info, bool) {
	mu.Lock()
	defer mu.Unlock()
	i, ok := reg[typ]
	return i, ok
}

// List returns every registered type, sorted by title.
func List() []Info {
	mu.Lock()
	defer mu.Unlock()
	var out []Info
	for _, i := range reg {
		out = append(out, i)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Title < out[b].Title })
	return out
}
