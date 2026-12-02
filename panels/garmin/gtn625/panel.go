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
	"github.com/irai/fshub/panels/avsys"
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
	// sim: the unit's way to the simulator; it makes the XPDR page a unit
	// of the transponder system (panels/avsys)
	sim *navbus.SimQueue
}

// New creates the panel; key names its stored flight plan file.
func New(env *navbus.Env, key string) *Panel {
	u := unit.New(env.DB)
	u.ShowStartup() // power up: databases, then the self-test (PG 1.4)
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
	p := &Panel{U: u, env: env, state: navbus.State{DB: env.DB}, sim: &navbus.SimQueue{Name: "gtn625", Functions: []string{avsys.XPDR}}}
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
	d.Subscribes = []labels.Label{labels.GPSPosition, labels.AirData, labels.Attitude, labels.SimInfo, labels.Xpdr, labels.CDISource, labels.SimGPSLeg, labels.Traffic}
	d.Publishes = []bus.LabelRate{{Label: labels.NavSolution, MaxHz: 5}, {Label: labels.GPSSteering, MaxHz: 10}, {Label: labels.VertSolution, MaxHz: 2}}
	d.Owns = append([]bus.ObjectSchema(nil), navbus.Owns...)
	d.Accepts = []labels.Cmd{labels.CmdKey, labels.CmdKnob, labels.CmdTouch, labels.CmdDrag, labels.CmdMessage, labels.CmdEFBRouteOffer, labels.CmdEFBRouteRequest}
	d.Caps = []string{"screen.600x266"}
	p.sim.Describe(&d)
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

// XPDRMode is the XPDR window's mode for a simulator transponder state.
func XPDRMode(state string) string { return xpdrModes[state] }

// FeedXPDR gives the unit the transponder to show (shared with the GTN 635
// panel). See xpdrShown.
func FeedXPDR(port bus.Port, sim *navbus.SimQueue, u *unit.Unit) {
	x, ok := sim.Controls().Xpdr()
	var rb *labels.XpdrRec
	if s, ok := port.Latest(labels.Xpdr, 0); ok {
		r := labels.DecodeXpdr(s.Rec)
		rb = &r
	}
	if code, mode, ok := xpdrShown(x, ok, sim.Controls().System(avsys.XPDR), rb); ok {
		u.SetXPDR(code, mode)
	}
}

// xpdrShown is the transponder the unit shows: the state of the XPDR system
// the panel is a unit of, which every unit of that system shows. Only on
// XPDR 1, the simulator's own transponder, before the system has a state
// (the read-back has not arrived), is it the simulator's read-back rb; and
// so when the panel is no unit of a system (a gateway from before them). A
// panel on another system never shows the simulator's transponder: its
// system is independent of XPDR 1. ok is false when there is nothing to
// show yet.
func xpdrShown(x avsys.Xpdr, managed bool, system int, rb *labels.XpdrRec) (code, mode string, ok bool) {
	if managed && (x != avsys.Xpdr{} || system > 1) {
		code = strconv.Itoa(x.Code)
		for len(code) < 4 {
			code = "0" + code
		}
		mode = xpdrModes[x.Mode]
		if mode == "" {
			mode = "STBY" // a system inside fshub that no unit has switched on
		}
		return code, mode, true
	}
	if rb != nil {
		return rb.Code, xpdrModes[rb.State], true
	}
	return "", "", false
}

// XPDRControl sends the XPDR page's changes through sim, which makes them
// changes to the transponder system's state (shared with the GTN 635
// panel).
func XPDRControl(sim *navbus.SimQueue) unit.XPDRControl {
	return unit.XPDRControl{
		Code: func(code string) {
			if v, err := strconv.Atoi(code); err == nil {
				sim.Set("TRANSPONDER", float32(v))
			}
		},
		Mode: func(mode string) {
			st := map[string]string{"STBY": fs.TransponderStateStby, "ON": fs.TransponderStateOn, "ALT": fs.TransponderStateAlt}[mode]
			sim.SetString("TRANSPONDER_STATE", st)
		},
		Ident: func() { sim.Set("TRANSPONDER_IDENT", 1) },
	}
}

// Run implements bus.Panel.
func (p *Panel) Run(ctx context.Context, port bus.Port) error {
	u := p.U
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
	p.sim.Start(ctx, port)
	u.SetXPDRControl(XPDRControl(p.sim))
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
		FeedXPDR(port, p.sim, u)
		FeedTraffic(port, u)
		p.xfill.Tick()
		p.leg.Tick(port)
		u.SetEFBConnected(navbus.EFBConnected(port))
		navbus.Publish(port, u.LinkInput(navbus.HeadingMag(port)))
		navbus.PublishVert(port, u)
		u.SetLinkStatus(navbus.LinkStatus(port, port.Addr()))
	}
}
