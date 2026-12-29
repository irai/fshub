// Package panels is the panel registry. Each panel type lives in its own
// package under panels/ and registers itself in init; panels/all imports
// them all. Adding a panel type touches only its package, one line in
// panels/all and the bus/labels registry. See "Panel registry" in
// docs/network-architecture.md.
package panels

import (
	"errors"
	"sort"
	"strings"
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
	// Title is shown on the system screen and the Pi's panel picker.
	Title string
	// Screen: the panel draws a screen, shown in a window, on a Pi's screen
	// or in a browser. Screen panels run on every instance; other user panels
	// are services, off by default and run only on the gateway.
	Screen bool
	// User: people may start it by hand (false for the sim panel and
	// hardware proxies, which the app creates itself).
	User bool
	// Fixed: the panel's window opens at the panel's own size and can't be
	// resized.
	Fixed bool
	// Group is the job the panel does in the cockpit, one of Groups. The
	// system screen lists panels by group, so a long list stays easy to
	// read. Empty is GroupOther.
	Group string
	// Data lists the kinds of data the panel uses (DataAirports...), so the
	// Data page can say which panels a switch reaches.
	Data []string
	New  Factory
}

// The panel groups, by the job a panel does. A panel type names its own in
// its registration, so a new type needs no change here unless it does a
// new job.
const (
	GroupNavigators = "Navigators"
	GroupDisplays   = "Flight displays"
	GroupAutopilots = "Autopilots"
	GroupRadios     = "Radios and audio"
	GroupTraining   = "Instruction"
	GroupTools      = "Test and tools"
	GroupOther      = "Other"
)

// Groups is the order the groups are listed in: the panels used most on
// every flight first.
var Groups = []string{GroupNavigators, GroupDisplays, GroupAutopilots, GroupRadios, GroupTraining, GroupTools, GroupOther}

// GroupOf is i's group, GroupOther when it names none or one not in Groups.
func (i Info) GroupOf() string {
	for _, g := range Groups {
		if i.Group == g {
			return g
		}
	}
	return GroupOther
}

// Viewable reports whether the panel is something people look at, as
// opposed to a background service.
func (i Info) Viewable() bool { return i.Screen }

// ShortTitle is the title without what its group already says: "GTN 625
// navigator" is "GTN 625".
func (i Info) ShortTitle() string {
	t := i.Title
	if n := strings.Index(t, " ("); n > 0 {
		t = t[:n]
	}
	for _, s := range []string{" navigator", " GPS/COM", " autopilot"} {
		t = strings.TrimSuffix(t, s)
	}
	return t
}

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
