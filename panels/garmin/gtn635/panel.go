// Package gtn635 is the GTN 635-style GPS/COM (gtn/unit, model GTN635) as a
// panel on the bus: the GTN 625 navigator with COM 1 tuned through SIM_*
// commands. Position comes from the sim panel, the solution and steering
// go to the gateway's coupler, and the XPDR window drives the simulator's
// transponder as on the GTN 625.
package gtn635

import (
	"context"
	_ "embed"
	"errors"
	"image"
	"log/slog"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gtn/unit"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/garmin/gtn625"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/navbus"
)

// Type is the panel type name.
const Type = "garmin.gtn635"

//go:embed index.html
var indexHTML []byte

func init() {
	panels.Register(panels.Info{Type: Type, Title: "GTN 635 GPS/COM", Screen: true, User: true, New: newPanel})
}

func newPanel(cfg panels.Config) (bus.Panel, error) {
	env, ok := cfg.Env.(*navbus.Env)
	if !ok || env == nil {
		return nil, errors.New("gtn635: no navigation data")
	}
	p := New(env, cfg.Options["key"])
	p.xfill.Store = cfg.Store
	return p, nil
}

// Panel is a GTN 635 on the bus.
type Panel struct {
	U     *unit.Unit
	env   *navbus.Env
	state navbus.State
	h     http.Handler
	xfill *navbus.Crossfill
	leg   *navbus.SimLeg
	sim   *navbus.SimQueue
	com   *navbus.COM1
}

// New creates the panel; key names its stored flight plan file (its own,
// so a GTN 625 and a GTN 635 running together do not overwrite each other's).
func New(env *navbus.Env, key string) *Panel {
	u := unit.NewModel(env.DB, unit.GTN635)
	u.ShowStartup() // power up: databases, then the self-test (PG 1.4)
	u.Procs = env.CIFP
	if env.Terrain != nil {
		u.SetTerrain(env.Terrain)
	}
	if env.Airspace != nil {
		u.SetAirspace(env.Airspace)
	}
	if env.PlansDir != "" {
		name := "gtn635-flightplans.json"
		if key != "" && key != "screen" {
			name = "gtn635-flightplans-" + sanitize(key) + ".json"
		}
		if err := u.LoadCatalog(filepath.Join(env.PlansDir, name)); err != nil {
			slog.Error("gtn635: stored flight plans", "error", err)
		}
	}
	sim := &navbus.SimQueue{Name: "gtn635", Functions: []string{avsys.COM}}
	p := &Panel{U: u, env: env, state: navbus.State{DB: env.DB}, sim: sim, com: &navbus.COM1{Sim: sim}}
	p.xfill = &navbus.Crossfill{U: u, DB: env.DB, Procs: func() *navdb.ProcDB { return u.Procs }, Key: key}
	p.leg = &navbus.SimLeg{U: u, DB: env.DB, Crossfill: p.xfill}
	u.SetCOMControl(unit.COMControl{Swap: p.com.Swap, Standby: p.com.SetStandby})
	u.SetXPDRControl(gtn625.XPDRControl(sim))
	p.h = gtn625.HandlerPage(u, nil, indexHTML)
	return p
}

func sanitize(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' {
			return r
		}
		return '_'
	}, s)
}

// Descriptor implements bus.Panel.
func (p *Panel) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor(Type, bus.KindSoftware)
	d.Impl = "fshub gtn635"
	d.Roles = []string{navbus.RoleNavigator, navbus.RoleNavSource, navbus.RoleCrossfill}
	d.Subscribes = []labels.Label{labels.GPSPosition, labels.AirData, labels.Attitude, labels.SimInfo, labels.Xpdr, labels.ComNav, labels.CDISource, labels.SimGPSLeg, labels.Traffic}
	d.Publishes = []bus.LabelRate{{Label: labels.NavSolution, MaxHz: 5}, {Label: labels.GPSSteering, MaxHz: 10}, {Label: labels.VertSolution, MaxHz: 2}}
	d.Owns = append([]bus.ObjectSchema(nil), navbus.Owns...)
	d.Accepts = []labels.Cmd{labels.CmdKey, labels.CmdKnob, labels.CmdTouch, labels.CmdDrag, labels.CmdMessage, labels.CmdEFBRouteOffer, labels.CmdEFBRouteRequest}
	d.Caps = []string{"screen.600x266", "radio.com1"}
	p.sim.Describe(&d) // a unit of a COM system (panels/avsys)
	return d
}

// Draw implements bus.Screen.
func (p *Panel) Draw() image.Image { return p.U.Draw() }

// DrawScaled renders at s device pixels per screen pixel (display.ScaledScreen).
func (p *Panel) DrawScaled(s int) image.Image { return p.U.DrawScaled(s) }

// Handler serves the unit's browser page.
func (p *Panel) Handler() http.Handler { return p.h }

// Key implements bus.Input: HOME, DIRECT, PUSH (hold: COM flip-flop) and
// VOL (the volume knob's push: squelch; hold: 121.50).
func (p *Panel) Key(name string, hold bool) {
	if k, ok := unit.ParseKey(name); ok {
		if hold {
			p.U.Hold(k)
		} else {
			p.U.Press(k)
		}
	}
}

// Knob implements bus.Input: "Large", "Small" or "Volume".
func (p *Panel) Knob(name string, n int) {
	switch name {
	case "Large":
		p.U.Turn(unit.Large, n)
	case "Small":
		p.U.Turn(unit.Small, n)
	case "Volume":
		p.U.Turn(unit.Volume, n)
	}
}

// Touch implements bus.Input.
func (p *Panel) Touch(x, y int) { p.U.Touch(x, y) }

// Drag implements bus.Input.
func (p *Panel) Drag(x, y, dx, dy int) { p.U.Drag(x, y, dx, dy) }

// Run implements bus.Panel.
func (p *Panel) Run(ctx context.Context, port bus.Port) error {
	u := p.U
	p.sim.Start(ctx, port)
	if p.env.SimProcs {
		u.Procs = navbus.ProcDB(port, p.env.DB, p.env.CIFP)
		p.env.SyncSim(ctx, port)
	}
	p.xfill.Start(port)
	navbus.ServeEFB(ctx, port, u, func(id string) {
		if u.Procs != nil {
			u.Procs.Prefetch(id)
		}
	})
	navbus.ServeInput(port, p)
	port.Serve(labels.CmdMessage, func(c bus.Cmd) bus.Result {
		u.AddMessage(labels.DecodeText(c.Rec).Text)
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
		if s, ok := p.state.Read(port); ok {
			u.Update(s)
		}
		if x, ok := port.Latest(labels.Xpdr, 0); ok {
			r := labels.DecodeXpdr(x.Rec)
			u.SetXPDR(r.Code, gtn625.XPDRMode(r.State))
		}
		gtn625.FeedTraffic(port, u)
		if a, s, ok := p.com.Tick(port); ok {
			u.SetCOM(a, s)
		}
		p.xfill.Tick()
		p.leg.Tick(port)
		u.SetEFBConnected(navbus.EFBConnected(port))
		navbus.Publish(port, u.LinkInput(navbus.HeadingMag(port)))
		navbus.PublishVert(port, u)
		u.SetLinkStatus(navbus.LinkStatus(port, port.Addr()))
	}
}
