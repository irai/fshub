package app

import (
	"context"
	"io"
	"sort"
	"strings"
	"sync"
	"time"

	"go.bug.st/serial/enumerator"

	"github.com/irai/fshub/panel"
	"github.com/irai/fshub/panels/adapters/realsimgear"
)

// rsgHost finds RealSimGear units on USB and captures the ones that are
// turned on. A unit is seen by its USB vendor id without opening its port,
// so one that is turned off is still listed on the cockpit page and its
// port stays free for RealSimGear's own connector.
type rsgHost struct {
	mu    sync.Mutex
	units map[string]*rsgUnit // by id
	kick  chan struct{}

	// list and open are the serial port calls; tests replace them.
	list func() ([]*enumerator.PortDetails, error)
	open func(port string) (io.ReadWriteCloser, error)
}

// rsgUnit is one RealSimGear unit seen on USB.
type rsgUnit struct {
	ID      string // USB serial number, or the port name when it has none
	Port    string
	Ident   realsimgear.Ident // empty until the unit identified itself
	State   string            // shown on the cockpit page
	running bool
	cancel  context.CancelFunc
}

// Title is the unit's name on the cockpit page.
func (u rsgUnit) Title() string {
	if u.Ident.Model == "" {
		return "RealSimGear unit"
	}
	return "RealSimGear " + strings.TrimPrefix(u.Ident.Model, "RealSimGear-")
}

func rsgKey(id string) string { return "realsimgear." + id }

// RealSimGearEnabled reports whether the unit with this id is captured.
// Units are on unless turned off, so a unit works with no setting.
func (a *App) RealSimGearEnabled(id string) bool {
	v, ok := a.Opts.Store.Get(rsgKey(id))
	return !ok || v == "1"
}

// SetRealSimGear turns capture of a unit on or off and saves the choice.
// Turning it off closes its port at once.
func (a *App) SetRealSimGear(id string, on bool) {
	v := "0"
	if on {
		v = "1"
	}
	a.Opts.Store.Set(rsgKey(id), v)
	h := &a.rsg
	h.mu.Lock()
	if u := h.units[id]; u != nil && !on && u.cancel != nil {
		u.cancel()
		u.State = "off"
	}
	kick := h.kick // nil before startRealSimGear: its first scan is soon
	h.mu.Unlock()
	select {
	case kick <- struct{}{}:
	default:
	}
}

// RealSimGearUnits lists the units seen on USB, by port name.
func (a *App) RealSimGearUnits() []rsgUnit {
	h := &a.rsg
	h.mu.Lock()
	defer h.mu.Unlock()
	out := make([]rsgUnit, 0, len(h.units))
	for _, u := range h.units {
		out = append(out, *u)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Port < out[j].Port })
	return out
}

// startRealSimGear looks for units every 5 s (and at once after a switch on
// the cockpit page) until ctx ends.
func (a *App) startRealSimGear(ctx context.Context) {
	h := &a.rsg
	h.mu.Lock()
	if h.units == nil {
		h.units = map[string]*rsgUnit{}
	}
	if h.kick == nil {
		h.kick = make(chan struct{}, 1)
	}
	if h.list == nil {
		h.list = enumerator.GetDetailedPortsList
	}
	if h.open == nil {
		h.open = func(port string) (io.ReadWriteCloser, error) { return panel.OpenRaw(port, 115200) }
	}
	kick := h.kick
	h.mu.Unlock()
	tk := time.NewTicker(5 * time.Second)
	defer tk.Stop()
	for {
		a.scanRealSimGear(ctx)
		select {
		case <-ctx.Done():
			return
		case <-kick:
		case <-tk.C:
		}
	}
}

// scanRealSimGear matches the units on USB with what is turned on.
func (a *App) scanRealSimGear(ctx context.Context) {
	h := &a.rsg
	ports, err := h.list()
	if err != nil {
		return
	}
	present := map[string]bool{}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, p := range ports {
		if !p.IsUSB || !strings.EqualFold(p.VID, realsimgear.VID) {
			continue
		}
		id := p.SerialNumber
		if id == "" {
			id = p.Name
		}
		present[id] = true
		u := h.units[id]
		if u == nil {
			u = &rsgUnit{ID: id}
			h.units[id] = u
		}
		u.Port = p.Name
		on := a.RealSimGearEnabled(id)
		switch {
		case on && !u.running:
			uctx, cancel := context.WithCancel(ctx)
			u.running, u.cancel, u.State = true, cancel, "connecting"
			go a.hostRealSimGear(uctx, u, p.Name)
		case !on && !u.running:
			u.State = "off"
		}
	}
	for id, u := range h.units {
		if !present[id] && !u.running {
			delete(h.units, id) // unplugged
		}
	}
}

// panelWait is how long a bezel waits to hear of a matching panel on the
// bus before it starts one on its own host.
var panelWait = 3 * time.Second

// ensurePanelFor starts the panel a bezel drives on this instance when no
// panel in the cockpit has the bezel's capability: panels run only once
// opened, so a bezel plugged in with nothing open would drive nothing.
func (a *App) ensurePanelFor(ctx context.Context, m realsimgear.Model) {
	if m.Panel == "" {
		return
	}
	select {
	case <-ctx.Done():
		return
	case <-time.After(panelWait): // let the directory fill from peers
	}
	for _, p := range a.Instance.Directory().List() {
		if p.Desc != nil && p.Desc.HasCap(m.Cap) {
			return
		}
	}
	if _, err := a.OpenPanel(m.Panel); err != nil {
		a.Opts.Logger.Warn("realsimgear: starting the panel for a bezel", "type", m.Panel, "error", err)
	}
}

// hostRealSimGear opens one unit's port, waits for its identification line
// and keeps it on the bus until it is unplugged or turned off.
func (a *App) hostRealSimGear(ctx context.Context, u *rsgUnit, port string) {
	h := &a.rsg
	log := a.Opts.Logger
	state := func(s string) {
		h.mu.Lock()
		if u.State != "off" {
			u.State = s
		}
		h.mu.Unlock()
	}
	defer func() {
		h.mu.Lock()
		u.running = false
		u.cancel()
		h.mu.Unlock()
		select { // look again now: the unit may have been turned back on
		case h.kick <- struct{}{}:
		default:
		}
	}()
	rw, err := h.open(port)
	if err != nil {
		// RealSimGear's own connector has it, most likely: try again quietly
		log.Debug("realsimgear: cannot open port", "port", port, "error", err)
		state("waiting: the port is in use by another program")
		return
	}
	go func() { <-ctx.Done(); rw.Close() }()
	b, err := realsimgear.Open(port, rw, 4*time.Second) // the unit identifies itself every 3 s
	if err != nil {
		if ctx.Err() == nil {
			log.Warn("realsimgear: unit not recognised", "port", port, "error", err)
			state("not recognised: " + err.Error())
		}
		return
	}
	id := b.Ident()
	h.mu.Lock()
	u.Ident = id
	h.mu.Unlock()
	state("on")
	key := "rsg:" + u.ID
	log.Info("realsimgear: bezel connected", "model", id.Model, "unit", id.Unit, "firmware", id.Firmware, "port", port)
	a.Instance.AddPanel(key, b)
	go a.ensurePanelFor(ctx, b.Model())
	select {
	case <-b.Closed():
		state("disconnected")
	case <-ctx.Done():
	}
	a.Instance.RemovePanel(key)
	log.Info("realsimgear: bezel disconnected", "model", id.Model, "port", port)
}
