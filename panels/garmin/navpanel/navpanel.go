// Package navpanel is what the Garmin navigator panels (gtn625, gtn635,
// gnc355, gns530) share: a navigator unit (gtn/unit, gns/unit) on the bus,
// with its databases, stored flight plans, crossfill, the sim's GPS leg,
// the EFB route, its input commands and the 200 ms loop that feeds it the
// aircraft state and publishes its solution and steering.
//
// A navigator panel package holds only what is its own: the unit model, its
// bezel page and face, and hooks for what it does beyond the others (radios,
// the transponder, the VLOC receiver).
package navpanel

import (
	"context"
	"errors"
	"image"
	"log/slog"
	"path/filepath"
	"strings"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/airspace"
	"github.com/irai/fshub/gns/link"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gns/terrain"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/navbus"
)

// Unit is what the base needs of a navigator unit (gtn/unit.Unit,
// gns/unit.Unit). A unit that also has Touch and Drag takes touch input,
// and one with a VNAV profile (navbus.Verticaler) publishes it.
type Unit interface {
	navbus.Planner
	navbus.EFBUnit
	Update(nav.State)
	LinkInput(headingMag float64) link.Input
	SetLinkStatus(string)
	SetTerrain(*terrain.DB)
	SetAirspace(*airspace.Set)
	// UpdateAirspace replaces the airspace with a newer set, as the aircraft
	// moves on: the pilot's settings and the alerts already given stay.
	UpdateAirspace(*airspace.Set)
	LoadCatalog(path string) error
	DrawScaled(s int) *image.RGBA
}

type toucher interface {
	Touch(x, y int)
	Drag(x, y, dx, dy int)
}

// Config is what differs between navigator panels.
type Config struct {
	Type string // panel type ("garmin.gtn625")
	Name string // short name: log prefix and descriptor Impl ("gtn625")
	// Plans is the stored flight plans' file prefix: "gtn" stores them in
	// gtn-flightplans.json, or gtn-flightplans-<key>.json for a keyed panel.
	Plans string
	Unit  Unit
	// Procs is the unit's procedure database (&u.Procs): the base replaces
	// it with the sim panel's when the simulator has procedures.
	Procs **navdb.ProcDB
	// Input is the panel itself, for its key and knob commands.
	Input bus.Input
	// Subscribes are labels the panel reads beyond the base's.
	Subscribes []labels.Label
	Caps       []string
	// Describe adds the panel's units of avsys systems to its descriptor.
	Describe func(*bus.Descriptor)
	// Start runs first in Run.
	Start func(ctx context.Context, port bus.Port)
	// Sense runs each tick that has aircraft state, before the unit's
	// Update.
	Sense func(port bus.Port)
	// Tick runs each tick after the unit's Update.
	Tick func(port bus.Port)
}

// Base is a navigator on the bus. Panels embed it and add Key and Knob.
type Base struct {
	cfg   Config
	env   *navbus.Env
	state navbus.State
	xfill *navbus.Crossfill
	leg   *navbus.SimLeg
	touch toucher // nil: no touch screen
	vert  navbus.Verticaler
	air   *airspace.Set // what the unit has
	terr  *terrain.DB   // the same
}

// NewBase sets up the unit with the environment's databases and the
// stored flight plans named by key, and returns the base.
func NewBase(env *navbus.Env, key string, cfg Config) *Base {
	u := cfg.Unit
	*cfg.Procs = env.CIFP
	if env.PlansDir != "" {
		name := cfg.Plans + "-flightplans.json"
		if key != "" && key != "screen" {
			name = cfg.Plans + "-flightplans-" + sanitize(key) + ".json"
		}
		if err := u.LoadCatalog(filepath.Join(env.PlansDir, name)); err != nil {
			slog.Error(cfg.Name+": stored flight plans", "error", err)
		}
	}
	b := &Base{cfg: cfg, env: env, state: navbus.State{DB: env.DB}}
	b.airspace()
	b.terrain()
	b.touch, _ = u.(toucher)
	b.vert, _ = u.(navbus.Verticaler)
	b.xfill = &navbus.Crossfill{U: u, DB: env.DB, Procs: func() *navdb.ProcDB { return *cfg.Procs }, Key: key}
	b.leg = &navbus.SimLeg{U: u, DB: env.DB, Crossfill: b.xfill}
	return b
}

// airspace gives the unit the host's airspace when there is a new set: the
// gateway sends one after the panel started, and again as the aircraft
// moves.
func (b *Base) airspace() {
	switch s := b.env.Airspaces(); {
	case s == b.air:
		return
	case b.air == nil:
		b.cfg.Unit.SetAirspace(s)
		b.air = s
	default:
		b.cfg.Unit.UpdateAirspace(s)
		b.air = s
	}
}

// terrain gives the unit the host's terrain, and takes it away while terrain
// is switched off.
func (b *Base) terrain() {
	if t := b.env.TerrainNow(); t != b.terr {
		b.cfg.Unit.SetTerrain(t)
		b.terr = t
	}
}

// sanitize makes a panel key safe in a file name.
func sanitize(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' {
			return r
		}
		return '_'
	}, s)
}

// SetStore gives crossfill the instance's store, where it keeps the plan.
func (b *Base) SetStore(s bus.Store) { b.xfill.Store = s }

// Factory returns a panels.Info New function for a navigator panel: it
// takes the navigation environment from the config.
func Factory[P interface {
	bus.Panel
	SetStore(bus.Store)
}](name string, newPanel func(env *navbus.Env, key string) P) func(panels.Config) (bus.Panel, error) {
	return func(cfg panels.Config) (bus.Panel, error) {
		env, ok := cfg.Env.(*navbus.Env)
		if !ok || env == nil {
			return nil, errors.New(name + ": no navigation data")
		}
		p := newPanel(env, cfg.Options["key"])
		p.SetStore(cfg.Store)
		return p, nil
	}
}

// Descriptor implements bus.Panel.
func (b *Base) Descriptor() bus.Descriptor {
	c := b.cfg
	d := bus.NewDescriptor(c.Type, bus.KindSoftware)
	d.Impl = "fshub " + c.Name
	d.Roles = []string{navbus.RoleNavigator, navbus.RoleNavSource, navbus.RoleCrossfill}
	d.Subscribes = append([]labels.Label{labels.GPSPosition, labels.AirData, labels.Attitude, labels.SimInfo, labels.CDISource, labels.SimGPSLeg}, c.Subscribes...)
	d.Publishes = []bus.LabelRate{{Label: labels.NavSolution, MaxHz: 5}, {Label: labels.GPSSteering, MaxHz: 10}}
	if b.vert != nil {
		d.Publishes = append(d.Publishes, bus.LabelRate{Label: labels.VertSolution, MaxHz: 2})
	}
	d.Owns = append([]bus.ObjectSchema(nil), navbus.Owns...)
	d.Accepts = []labels.Cmd{labels.CmdKey, labels.CmdKnob}
	if b.touch != nil {
		d.Accepts = append(d.Accepts, labels.CmdTouch, labels.CmdDrag)
	}
	d.Accepts = append(d.Accepts, labels.CmdMessage, labels.CmdEFBRouteOffer, labels.CmdEFBRouteRequest)
	d.Caps = append([]string(nil), c.Caps...)
	if c.Describe != nil {
		c.Describe(&d)
	}
	return d
}

// Draw implements bus.Screen.
func (b *Base) Draw() image.Image { return b.cfg.Unit.DrawScaled(1) }

// DrawScaled renders at s device pixels per screen pixel (display.ScaledScreen).
func (b *Base) DrawScaled(s int) image.Image { return b.cfg.Unit.DrawScaled(s) }

// Touch implements bus.Input; a unit with no touch screen ignores it.
func (b *Base) Touch(x, y int) {
	if b.touch != nil {
		b.touch.Touch(x, y)
	}
}

// Drag implements bus.Input; a unit with no touch screen ignores it.
func (b *Base) Drag(x, y, dx, dy int) {
	if b.touch != nil {
		b.touch.Drag(x, y, dx, dy)
	}
}

// Run implements bus.Panel.
func (b *Base) Run(ctx context.Context, port bus.Port) error {
	c, u := b.cfg, b.cfg.Unit
	if c.Start != nil {
		c.Start(ctx, port)
	}
	if b.env.SimProcs {
		*c.Procs = b.env.ProcDB(port)
		b.env.SyncSim(ctx, port)
	}
	b.xfill.Start(port)
	navbus.ServeEFB(ctx, port, u, func(id string) {
		if p := *c.Procs; p != nil {
			p.Prefetch(id)
		}
	})
	navbus.ServeInput(port, c.Input)
	port.Serve(labels.CmdMessage, func(cmd bus.Cmd) bus.Result {
		u.AddMessage(labels.DecodeText(cmd.Rec).Text)
		return bus.OK
	})
	tk := time.NewTicker(200 * time.Millisecond)
	defer tk.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tk.C:
		}
		b.airspace()
		b.terrain()
		if s, ok := b.state.Read(port); ok {
			if c.Sense != nil {
				c.Sense(port)
			}
			u.Update(s)
		}
		if c.Tick != nil {
			c.Tick(port)
		}
		b.xfill.Tick()
		b.leg.Tick(port)
		u.SetEFBConnected(navbus.EFBConnected(port))
		navbus.Publish(port, u.LinkInput(navbus.HeadingMag(port)))
		if b.vert != nil {
			navbus.PublishVert(port, b.vert)
		}
		u.SetLinkStatus(navbus.LinkStatus(port, port.Addr()))
	}
}
