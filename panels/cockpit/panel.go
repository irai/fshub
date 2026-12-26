package cockpit

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"log/slog"
	"strconv"
	"sync"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/sensor"
)

// Type and Role of the cockpit panel.
const (
	Type = "fshub.cockpit"
	Role = "cockpit"
)

// store keys
const (
	keyProfile = "cockpit.profile"
	keyID      = "cockpit.id"
)

func init() {
	panels.Register(panels.Info{Type: Type, Title: "Cockpit profile", New: func(cfg panels.Config) (bus.Panel, error) {
		return New(cfg.Store), nil
	}})
	// panels read the sensor unit the profile binds them to
	sensor.SetBinding(func(port bus.Port, role string) int {
		return Current(port).SensorUnit(port.Descriptor().Name(), role)
	})
}

// Panel keeps this instance's copy of the cockpit profile. Every instance
// runs one. It saves the profile, so a cockpit keeps its setup across
// restarts, and owns it as the bus object "cockpit". When another
// instance's copy has a newer revision it adopts it, so all copies
// converge on the newest edit. Edits come as COCKPIT_EDIT, or from Edit on
// this instance.
type Panel struct {
	store bus.Store

	mu   sync.Mutex
	id   uint64
	cur  Profile
	port bus.Port
	host Host // the app, for switching panels (host.go); nil without one
}

// New creates the cockpit panel. store keeps the profile across restarts
// (nil: memory only).
func New(store bus.Store) *Panel {
	if store == nil {
		store = bus.NewMemStore()
	}
	p := &Panel{store: store}
	if s, ok := store.Get(keyID); ok {
		p.id, _ = strconv.ParseUint(s, 16, 64)
	}
	if p.id == 0 {
		var b [8]byte
		rand.Read(b[:])
		p.id = binary.LittleEndian.Uint64(b[:]) | 1
		store.Set(keyID, strconv.FormatUint(p.id, 16))
	}
	if s, ok := store.Get(keyProfile); ok {
		if prof, err := Decode([]byte(s)); err == nil {
			p.cur = prof
		}
	}
	return p
}

// Descriptor implements bus.Panel.
func (p *Panel) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor(Type, bus.KindSoftware)
	d.Impl = "fshub cockpit"
	d.Roles = []string{Role}
	d.Owns = []bus.ObjectSchema{{Name: ObjName, Min: Schema, Max: Schema}}
	d.Accepts = []labels.Cmd{labels.CmdCockpitEdit}
	if p.host != nil {
		describeHost(&d)
		describeSettings(&d)
	}
	return d
}

// Run implements bus.Panel.
func (p *Panel) Run(ctx context.Context, port bus.Port) error {
	p.mu.Lock()
	p.port = port
	cur := p.cur
	p.mu.Unlock()
	port.Objects().Put(ObjName, Schema, cur.Encode())
	port.Objects().Watch(ObjName, Schema, p.adopt)
	port.Serve(labels.CmdCockpitEdit, func(c bus.Cmd) bus.Result {
		e, err := DecodeEdit(c.Rec)
		if err == nil {
			err = p.Edit(e)
		}
		if err != nil {
			return bus.Result{Status: labels.StatusError, Rec: []byte(err.Error())}
		}
		return bus.OK
	})
	if p.host != nil {
		go p.runSettings(ctx, port)
		p.runHost(ctx, port)
	}
	<-ctx.Done()
	return nil
}

// Port returns the panel's bus port, nil before it runs. This instance's
// pages read the bus through it.
func (p *Panel) Port() bus.Port {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.port
}

// Profile returns this instance's copy.
func (p *Panel) Profile() Profile {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.cur
}

// Edit applies one change, as a new revision, and sends it to the other
// instances.
func (p *Panel) Edit(e Edit) error {
	p.mu.Lock()
	next := p.cur
	// copy the slices: Apply edits in place
	next.Groups = append([]Group(nil), p.cur.Groups...)
	next.NavSources = append([]NavSource(nil), p.cur.NavSources...)
	next.Sensors = append([]Sensor(nil), p.cur.Sensors...)
	next.Radios = append([]Radio(nil), p.cur.Radios...)
	next.Systems = append([]System(nil), p.cur.Systems...)
	next.Services = append([]Service(nil), p.cur.Services...)
	next.Data = append([]DataSwitch(nil), p.cur.Data...)
	if err := next.Apply(e); err != nil {
		p.mu.Unlock()
		return err
	}
	next.Rev = Rev{N: p.cur.Rev.N + 1, ID: p.id}
	p.mu.Unlock()
	p.set(next)
	slog.Info("cockpit: profile changed", "op", e.Op, "panel", e.Panel, "rev", next.Rev.N)
	return nil
}

// adopt takes another instance's copy when it is newer.
func (p *Panel) adopt(o bus.Object) {
	prof, err := Decode(o.Data)
	if err != nil {
		return
	}
	p.mu.Lock()
	newer := prof.Rev.Newer(p.cur.Rev)
	p.mu.Unlock()
	if newer {
		p.set(prof)
	}
}

// set stores a profile, saves it and announces it.
func (p *Panel) set(prof Profile) {
	p.mu.Lock()
	if !prof.Rev.Newer(p.cur.Rev) {
		p.mu.Unlock()
		return
	}
	p.cur = prof
	port := p.port
	p.mu.Unlock()
	b := prof.Encode()
	p.store.Set(keyProfile, string(b))
	if port != nil {
		port.Objects().Put(ObjName, Schema, b)
	}
}

// cache keeps the last decoded copy per owner, so Current decodes only
// when a copy changes. A hit needs the same bytes, not only the same
// version: an instance that restarts keeps its ID and starts its Lamport
// clock low again, so an address and version can come back with other
// data (and test rigs in one process reuse both).
var cache struct {
	sync.Mutex
	m map[bus.Addr]cached
}

type cached struct {
	ver  bus.Version
	data []byte
	prof Profile
}

// Current returns the cockpit profile as this panel's instance knows it:
// the newest copy among the cockpit panels on the bus. With no cockpit
// panel it is the default profile.
func Current(port bus.Port) Profile {
	var best Profile
	for _, pi := range port.Directory().ByRole(Role) {
		o, ok := port.Objects().Get(pi.Addr, ObjName)
		if !ok {
			continue
		}
		prof := decodeCached(pi.Addr, o)
		if prof.Rev.Newer(best.Rev) {
			best = prof
		}
	}
	return best
}

func decodeCached(owner bus.Addr, o bus.Object) Profile {
	cache.Lock()
	defer cache.Unlock()
	if c, ok := cache.m[owner]; ok && c.ver == o.Version && bytes.Equal(c.data, o.Data) {
		return c.prof
	}
	prof, err := Decode(o.Data)
	if err != nil {
		return Profile{}
	}
	if cache.m == nil {
		cache.m = map[bus.Addr]cached{}
	}
	cache.m[owner] = cached{o.Version, append([]byte(nil), o.Data...), prof}
	return prof
}

// PanelAddr finds a confirmed panel by its name (GTN#1).
func PanelAddr(d bus.Directory, name string) (bus.Addr, bool) {
	for _, p := range d.List() {
		if p.Confirmed && p.Name() == name {
			return p.Addr, true
		}
	}
	return 0, false
}

// SendEdit sends an edit to a cockpit panel (any instance's: the edit
// reaches all of them).
func SendEdit(ctx context.Context, port bus.Port, e Edit) error {
	_, err := port.Command(ctx, bus.ToRole(Role), labels.CmdCockpitEdit, e.Encode())
	return err
}
