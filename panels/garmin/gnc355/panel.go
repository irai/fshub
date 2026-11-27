// Package gnc355 is the GNC 355-style GPS/COM (gtn/unit, model GNC355) as a
// panel on the bus: position from the sim panel, its solution and steering
// out to the gateway's coupler, and COM 1 tuned through SIM_* commands.
package gnc355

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
	"github.com/irai/fshub/bus/fsconv"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gtn/unit"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/garmin/gtn625"
	"github.com/irai/fshub/panels/navbus"
)

// Type is the panel type name.
const Type = "garmin.gnc355"

//go:embed index.html
var indexHTML []byte

func init() {
	panels.Register(panels.Info{Type: Type, Title: "GNC 355 GPS/COM", Screen: true, User: true, New: newPanel})
}

func newPanel(cfg panels.Config) (bus.Panel, error) {
	env, ok := cfg.Env.(*navbus.Env)
	if !ok || env == nil {
		return nil, errors.New("gnc355: no navigation data")
	}
	p := New(env, cfg.Options["key"])
	p.xfill.Store = cfg.Store
	return p, nil
}

// Panel is a GNC 355 on the bus.
type Panel struct {
	U     *unit.Unit
	env   *navbus.Env
	state navbus.State
	h     http.Handler
	xfill *navbus.Crossfill
	leg   *navbus.SimLeg
	com   *navbus.COM1
}

// New creates the panel; key names its stored flight plan file.
func New(env *navbus.Env, key string) *Panel {
	u := unit.NewModel(env.DB, unit.GNC355)
	u.Procs = env.CIFP
	if env.Terrain != nil {
		u.SetTerrain(env.Terrain)
	}
	if env.Airspace != nil {
		u.SetAirspace(env.Airspace)
	}
	if env.PlansDir != "" {
		name := "gnc-flightplans.json"
		if key != "" && key != "screen" {
			name = "gnc-flightplans-" + sanitize(key) + ".json"
		}
		if err := u.LoadCatalog(filepath.Join(env.PlansDir, name)); err != nil {
			slog.Error("gnc355: stored flight plans", "error", err)
		}
	}
	p := &Panel{U: u, env: env, state: navbus.State{DB: env.DB}, com: &navbus.COM1{Sim: &navbus.SimQueue{Name: "gnc355"}}}
	p.xfill = &navbus.Crossfill{U: u, DB: env.DB, Procs: func() *navdb.ProcDB { return u.Procs }, Key: key}
	p.leg = &navbus.SimLeg{U: u, DB: env.DB, Crossfill: p.xfill}
	u.SetCOMControl(unit.COMControl{
		Swap:    p.com.Swap,
		Standby: p.com.SetStandby,
	})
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
	d.Impl = "fshub gnc355"
	d.Roles = []string{navbus.RoleNavigator, navbus.RoleNavSource, navbus.RoleCrossfill}
	d.Subscribes = []labels.Label{labels.GPSPosition, labels.AirData, labels.Attitude, labels.SimInfo, labels.ComNav, labels.NavReceiver, labels.CDISource, labels.SimGPSLeg, labels.Traffic}
	d.Publishes = []bus.LabelRate{{Label: labels.NavSolution, MaxHz: 5}, {Label: labels.GPSSteering, MaxHz: 10}, {Label: labels.VertSolution, MaxHz: 2}}
	d.Owns = append([]bus.ObjectSchema(nil), navbus.Owns...)
	d.Accepts = []labels.Cmd{labels.CmdKey, labels.CmdKnob, labels.CmdTouch, labels.CmdDrag, labels.CmdMessage, labels.CmdEFBRouteOffer, labels.CmdEFBRouteRequest}
	d.Caps = []string{"screen.600x195", "radio.com1"}
	return d
}

// Draw implements bus.Screen.
func (p *Panel) Draw() image.Image { return p.U.Draw() }

// DrawScaled renders at s device pixels per screen pixel (display.ScaledScreen).
func (p *Panel) DrawScaled(s int) image.Image { return p.U.DrawScaled(s) }

// Handler serves the unit's browser page.
func (p *Panel) Handler() http.Handler { return p.h }

// Key implements bus.Input: HOME and PUSH (hold PUSH: COM flip-flop).
func (p *Panel) Key(name string, hold bool) {
	if k, ok := unit.ParseKey(name); ok {
		if hold {
			p.U.Hold(k)
		} else {
			p.U.Press(k)
		}
	}
}

// Knob implements bus.Input: "Large" (outer) or "Small" (inner).
func (p *Panel) Knob(name string, n int) {
	switch name {
	case "Large":
		p.U.Turn(unit.Large, n)
	case "Small":
		p.U.Turn(unit.Small, n)
	}
}

// Touch implements bus.Input.
func (p *Panel) Touch(x, y int) { p.U.Touch(x, y) }

// Drag implements bus.Input.
func (p *Panel) Drag(x, y, dx, dy int) { p.U.Drag(x, y, dx, dy) }

// Run implements bus.Panel.
func (p *Panel) Run(ctx context.Context, port bus.Port) error {
	u := p.U
	p.com.Sim.Start(ctx, port)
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
			// the HSI's course knob sets the OBS course in OBS mode (PG 3-35)
			if r, ok := port.Latest(labels.NavReceiver, 0); ok {
				if n := fsconv.Navigation(labels.DecodeNavReceiver(r.Rec)); n.ObsCourseMag != 0 {
					u.SetExternalOBS(n.ObsCourseMag)
				}
			}
			u.Update(s)
		}
		if t, ok := port.Latest(labels.Traffic, 0); ok && time.Since(t.At) < navbus.MaxAge {
			u.SetTraffic(traffic(fsconv.Traffic(t.Items())))
		}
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

// traffic converts the simulator's targets for the unit.
func traffic(ts []fs.TrafficTarget) []unit.Traffic {
	out := make([]unit.Traffic, 0, len(ts))
	for _, t := range ts {
		out = append(out, unit.Traffic{ID: t.ID, Pos: geo.LatLon{Lat: t.Lat, Lon: t.Lon}, AltFt: t.AltFt,
			TrackTrue: t.TrackTrue, GSKt: t.GSKt, VSFpm: t.VSFpm, OnGround: t.OnGround})
	}
	return out
}
