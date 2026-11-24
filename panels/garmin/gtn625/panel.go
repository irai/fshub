// Package gtn625 is the GTN 625-style navigator (gtn/unit) as a panel on
// the bus: position from the sim panel, its solution and steering out to
// the gateway's coupler, its XPDR page driving the simulator through SIM_*
// commands, and its screen in a browser or on a Pi.
package gtn625

import (
	"context"
	"errors"
	"image"
	"log/slog"
	"net/http"
	"path/filepath"
	"strconv"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gtn/unit"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/navbus"
)

// Type is the panel type name.
const Type = "garmin.gtn625"

func init() {
	panels.Register(panels.Info{Type: Type, Title: "GTN 625 navigator", Screen: true, User: true, New: newPanel})
}

func newPanel(cfg panels.Config) (bus.Panel, error) {
	env, ok := cfg.Env.(*navbus.Env)
	if !ok || env == nil {
		return nil, errors.New("gtn625: no navigation data")
	}
	p := New(env, cfg.Options["key"])
	p.xfill.Store = cfg.Store
	return p, nil
}

// Panel is a GTN on the bus.
type Panel struct {
	U     *unit.Unit
	env   *navbus.Env
	state navbus.State
	h     http.Handler
	xfill *navbus.Crossfill
	leg   *navbus.SimLeg
}

// New creates the panel; key names its stored flight plan file.
func New(env *navbus.Env, key string) *Panel {
	u := unit.New(env.DB)
	u.Procs = env.CIFP
	if env.Terrain != nil {
		u.SetTerrain(env.Terrain)
	}
	if env.Airspace != nil {
		u.SetAirspace(env.Airspace)
	}
	if env.PlansDir != "" {
		name := "gtn-flightplans.json"
		if key != "" && key != "screen" {
			name = "gtn-flightplans-" + sanitize(key) + ".json"
		}
		if err := u.LoadCatalog(filepath.Join(env.PlansDir, name)); err != nil {
			slog.Error("gtn625: stored flight plans", "error", err)
		}
	}
	p := &Panel{U: u, env: env, state: navbus.State{DB: env.DB}}
	p.xfill = &navbus.Crossfill{U: u, DB: env.DB, Procs: func() *navdb.ProcDB { return u.Procs }, Key: key}
	p.leg = &navbus.SimLeg{U: u, DB: env.DB, Crossfill: p.xfill}
	p.h = Handler(u, nil)
	return p
}

func sanitize(s string) string {
	b := []byte(s)
	for i, c := range b {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-') {
			b[i] = '_'
		}
	}
	return string(b)
}

// Descriptor implements bus.Panel.
func (p *Panel) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor(Type, bus.KindSoftware)
	d.Impl = "fshub gtn625"
	d.Roles = []string{navbus.RoleNavigator, navbus.RoleNavSource, navbus.RoleCrossfill}
	d.Subscribes = []labels.Label{labels.GPSPosition, labels.AirData, labels.Attitude, labels.SimInfo, labels.Xpdr, labels.CDISource, labels.SimGPSLeg}
	d.Publishes = []bus.LabelRate{{Label: labels.NavSolution, MaxHz: 5}, {Label: labels.GPSSteering, MaxHz: 10}}
	d.Owns = []bus.ObjectSchema{{Name: navbus.ObjFPL, Min: navbus.FPLSchema1, Max: navbus.FPLSchema2}}
	d.Accepts = []labels.Cmd{labels.CmdKey, labels.CmdKnob, labels.CmdTouch, labels.CmdDrag, labels.CmdMessage, labels.CmdEFBRouteOffer, labels.CmdEFBRouteRequest}
	d.Caps = []string{"screen.600x266"}
	return d
}

// Draw implements bus.Screen.
func (p *Panel) Draw() image.Image { return p.U.Draw() }

// DrawScaled renders at s device pixels per screen pixel (display.ScaledScreen).
func (p *Panel) DrawScaled(s int) image.Image { return p.U.DrawScaled(s) }

// Handler serves the unit's browser page.
func (p *Panel) Handler() http.Handler { return p.h }

// Key implements bus.Input.
func (p *Panel) Key(name string, hold bool) {
	if k, ok := unit.ParseKey(name); ok {
		if hold {
			p.U.Hold(k)
		} else {
			p.U.Press(k)
		}
	}
}

// Knob implements bus.Input: "Large" or "Small".
func (p *Panel) Knob(name string, n int) {
	if k, ok := knobs[name]; ok {
		p.U.Turn(k, n)
	}
}

// Touch implements bus.Input.
func (p *Panel) Touch(x, y int) { p.U.Touch(x, y) }

// Drag implements bus.Input.
func (p *Panel) Drag(x, y, dx, dy int) { p.U.Drag(x, y, dx, dy) }

// xpdrModes maps fshub transponder states to the XPDR window's mode.
var xpdrModes = map[string]string{
	fs.TransponderStateOff: "OFF", fs.TransponderStateStby: "STBY", fs.TransponderStateTst: "TEST",
	fs.TransponderStateOn: "ON", fs.TransponderStateAlt: "ALT",
}

// Run implements bus.Panel.
func (p *Panel) Run(ctx context.Context, port bus.Port) error {
	u := p.U
	if p.env.SimProcs {
		u.Procs = navbus.ProcDB(port, p.env.DB, p.env.CIFP)
	}
	p.xfill.Start(port)
	navbus.ServeEFB(ctx, port, u, func(id string) {
		if u.Procs != nil {
			u.Procs.Prefetch(id)
		}
	})
	sim := func(id labels.Cmd, rec []byte) {
		go func() {
			cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
			if _, err := port.Command(cctx, bus.ToRole("sim"), id, rec); err != nil {
				slog.Error("gtn625: simulator command", "cmd", labels.CmdName(id), "error", err)
			}
		}()
	}
	num := func(name string) uint16 { n, _ := labels.SimVarByName(name); return n }
	u.SetXPDRControl(unit.XPDRControl{
		Code: func(code string) {
			if v, err := strconv.Atoi(code); err == nil {
				sim(labels.CmdSimSet, labels.SimSetCmd{Var: num("TRANSPONDER"), Index: 1, Value: float32(v)}.Append(nil))
			}
		},
		Mode: func(mode string) {
			st := map[string]string{"STBY": fs.TransponderStateStby, "ON": fs.TransponderStateOn, "ALT": fs.TransponderStateAlt}[mode]
			sim(labels.CmdSimSetString, labels.SimSetStringCmd{Var: num("TRANSPONDER_STATE"), Index: 1, Value: st}.Append(nil))
		},
		Ident: func() {
			sim(labels.CmdSimSet, labels.SimSetCmd{Var: num("TRANSPONDER_IDENT"), Index: 1, Value: 1}.Append(nil))
		},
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
			u.SetXPDR(r.Code, xpdrModes[r.State])
		}
		p.xfill.Tick()
		p.leg.Tick(port)
		u.SetEFBConnected(navbus.EFBConnected(port))
		navbus.Publish(port, u.LinkInput(navbus.HeadingMag(port)))
		u.SetLinkStatus(navbus.LinkStatus(port, port.Addr()))
	}
}
