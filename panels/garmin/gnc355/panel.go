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
	"math"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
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
	tune  tuner

	mu   sync.Mutex
	port bus.Port
	ctx  context.Context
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
	p := &Panel{U: u, env: env, state: navbus.State{DB: env.DB}}
	p.xfill = &navbus.Crossfill{U: u, DB: env.DB, Procs: func() *navdb.ProcDB { return u.Procs }, Key: key}
	p.leg = &navbus.SimLeg{U: u, DB: env.DB, Crossfill: p.xfill}
	u.SetCOMControl(unit.COMControl{
		Swap:    func() { p.setVar("COM_RADIO_STANDBY_SWAP", 1) },
		Standby: p.setStandby,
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
	d.Publishes = []bus.LabelRate{{Label: labels.NavSolution, MaxHz: 5}, {Label: labels.GPSSteering, MaxHz: 10}}
	d.Owns = []bus.ObjectSchema{{Name: navbus.ObjFPL, Min: navbus.FPLSchema1, Max: navbus.FPLSchema2}}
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

// sim sends a command to the sim panel without blocking the caller.
func (p *Panel) sim(id labels.Cmd, rec []byte) {
	p.mu.Lock()
	port, ctx := p.port, p.ctx
	p.mu.Unlock()
	if port == nil {
		return
	}
	go func() {
		cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		if _, err := port.Command(cctx, bus.ToRole("sim"), id, rec); err != nil {
			slog.Error("gnc355: simulator command", "cmd", labels.CmdName(id), "error", err)
		}
	}()
}

func simVar(name string) uint16 { v, _ := labels.SimVarByName(name); return v }

func (p *Panel) setVar(name string, v float32) {
	p.sim(labels.CmdSimSet, labels.SimSetCmd{Var: simVar(name), Index: 1, Value: v}.Append(nil))
}

func (p *Panel) incVar(name string, n int) {
	step := float32(1)
	if n < 0 {
		step, n = -1, -n
	}
	for i := 0; i < n; i++ {
		p.sim(labels.CmdSimInc, labels.SimSetCmd{Var: simVar(name), Index: 1, Value: step}.Append(nil))
	}
}

// Run implements bus.Panel.
func (p *Panel) Run(ctx context.Context, port bus.Port) error {
	u := p.U
	p.mu.Lock()
	p.port, p.ctx = port, ctx
	p.mu.Unlock()
	if p.env.SimProcs {
		u.Procs = navbus.ProcDB(port, p.env.DB, p.env.CIFP)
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
		if c, ok := port.Latest(labels.ComNav, 0); ok {
			r := labels.DecodeComNav(c.Rec)
			a, s := parseKHz(r.Com1A), parseKHz(r.Com1S)
			u.SetCOM(a, s)
			p.tune.tick(time.Now(), s, p.incVar)
		}
		p.xfill.Tick()
		p.leg.Tick(port)
		u.SetEFBConnected(navbus.EFBConnected(port))
		navbus.Publish(port, u.LinkInput(navbus.HeadingMag(port)))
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

// parseKHz reads a simulator frequency string ("122.750") as kHz.
func parseKHz(s string) int {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || v <= 0 {
		return 0
	}
	return int(math.Round(v * 1000))
}

// tuner moves the simulator's COM 1 standby to the frequency the pilot set.
// The simulators only step the frequency (whole MHz and fraction events, as
// the GNS panel uses), so it sends the steps from the standby the simulator
// reports, waits for the simulator to catch up, and corrects. Fraction steps
// are counted as 25 kHz; with 8.33 kHz spacing the correction converges in
// a few rounds.
type tuner struct {
	mu     sync.Mutex
	target int       // kHz, 0 none
	wait   time.Time // steps sent: wait for the simulator before more
	tries  int
}

// tunerWait is how long the simulator gets to apply a round of steps.
const tunerWait = 600 * time.Millisecond

// tunerTries bounds the rounds for one target.
const tunerTries = 6

func (t *tuner) set(khz int) { t.setAfter(khz, time.Time{}) }

// setAfter takes a target but sends no steps before at: the simulator
// gets time to take a direct set first.
func (t *tuner) setAfter(khz int, at time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.target, t.tries, t.wait = khz, 0, at
}

// tunerGrace is how long a direct set gets before the tuner steps.
const tunerGrace = 1500 * time.Millisecond

// setStandby tunes the simulator's COM 1 standby: set directly
// (COM_RADIO_STANDBY_SET, any channel spacing), with stepping as the
// fallback for a gateway or simulator that does not take it.
func (p *Panel) setStandby(khz int) {
	p.setVar("COM_RADIO_STANDBY_SET", float32(khz))
	p.tune.setAfter(khz, time.Now().Add(tunerGrace))
}

// tick sends the steps that take the simulator's standby (khz, 0 unknown)
// to the target; inc(name, n) steps a simulator variable n times.
func (t *tuner) tick(now time.Time, khz int, inc func(name string, n int)) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.target == 0 || khz == 0 || now.Before(t.wait) {
		return
	}
	if khz == t.target || t.tries >= tunerTries {
		if khz != t.target {
			slog.Warn("gnc355: simulator COM standby did not follow", "want", t.target, "have", khz)
		}
		t.target = 0
		return
	}
	t.tries++
	whole, fract := tuneSteps(khz, t.target)
	if whole != 0 {
		inc("COM_RADIO_FREQ_WHOLE", whole)
	}
	if fract != 0 {
		inc("COM_RADIO_FREQ_FRACT", fract)
	}
	t.wait = now.Add(tunerWait)
}

// tuneSteps is how many whole MHz and 25 kHz fraction steps go from one
// frequency to another. The fraction wraps within the MHz in both
// simulators, so the two are independent; each takes the shorter way round.
func tuneSteps(from, to int) (whole, fract int) {
	whole = to/1000 - from/1000
	fract = (to%1000)/25 - (from%1000)/25
	if fract == 0 && to%1000 != from%1000 {
		// same 25 kHz block, different 8.33 kHz channel: one step past it
		fract = 1
		if to%1000 < from%1000 {
			fract = -1
		}
	}
	if fract > 20 {
		fract -= 40
	} else if fract < -20 {
		fract += 40
	}
	return whole, fract
}
