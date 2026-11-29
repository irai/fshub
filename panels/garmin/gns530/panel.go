// Package gns530 is the GNS 530W-style navigator (gns/unit) as a panel on
// the bus: position, radios and the NAV receiver from the sim panel; its
// solution and steering to the gateway's coupler; COM/VLOC tuning and the
// CDI key as commands to the sim panel.
package gns530

import (
	"context"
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
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gns/unit"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/cockpit"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/navbus"
)

// Type is the panel type name.
const Type = "garmin.gns530"

func init() {
	panels.Register(panels.Info{Type: Type, Title: "GNS 530 navigator", Screen: true, User: true, New: newPanel})
}

func newPanel(cfg panels.Config) (bus.Panel, error) {
	env, ok := cfg.Env.(*navbus.Env)
	if !ok || env == nil {
		return nil, errors.New("gns530: no navigation data")
	}
	p := New(env, cfg.Options["key"])
	p.xfill.Store = cfg.Store
	return p, nil
}

// Panel is a GNS on the bus.
type Panel struct {
	U     *unit.Unit
	env   *navbus.Env
	state navbus.State
	h     http.Handler
	xfill *navbus.Crossfill
	leg   *navbus.SimLeg
	// ctl: the unit's radios, as units of their systems (panels/avsys)
	ctl *avsys.Controls

	mu   sync.Mutex
	port bus.Port
	ctx  context.Context
}

// New creates the panel.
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
		name := "gns-flightplans.json"
		if key != "" && key != "screen" {
			name = "gns-flightplans-" + strings.Map(func(r rune) rune {
				if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' {
					return r
				}
				return '_'
			}, key) + ".json"
		}
		if err := u.LoadCatalog(filepath.Join(env.PlansDir, name)); err != nil {
			slog.Error("gns530: stored flight plans", "error", err)
		}
	}
	u.PowerOn()
	p := &Panel{U: u, env: env, state: navbus.State{DB: env.DB}}
	p.xfill = &navbus.Crossfill{U: u, DB: env.DB, Procs: func() *navdb.ProcDB { return u.Procs }, Key: key}
	p.leg = &navbus.SimLeg{U: u, DB: env.DB, Crossfill: p.xfill}
	p.ctl = avsys.NewControls("gns530", avsys.COM, avsys.NAV)
	p.h = Handler(u, p.radio, nil)
	return p
}

// Descriptor implements bus.Panel.
func (p *Panel) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor(Type, bus.KindSoftware)
	d.Impl = "fshub gns530"
	d.Roles = []string{navbus.RoleNavigator, navbus.RoleNavSource, navbus.RoleCrossfill}
	d.Subscribes = []labels.Label{labels.GPSPosition, labels.AirData, labels.Attitude, labels.SimInfo, labels.ComNav, labels.NavReceiver, labels.CDISource, labels.SimGPSLeg}
	d.Publishes = []bus.LabelRate{{Label: labels.NavSolution, MaxHz: 5}, {Label: labels.GPSSteering, MaxHz: 10}}
	d.Owns = append([]bus.ObjectSchema(nil), navbus.Owns...)
	d.Accepts = []labels.Cmd{labels.CmdKey, labels.CmdKnob, labels.CmdMessage, labels.CmdEFBRouteOffer, labels.CmdEFBRouteRequest}
	// keys.gns530: it takes the GNS 530 key and knob names (unit.Key), so a
	// hardware bezel such as a RealSimGear GNS530 can drive it.
	d.Caps = []string{"screen.320x234", "radio.com1", "radio.nav1", "keys.gns530"}
	p.ctl.Describe(&d)
	return d
}

// Controls returns the unit's radios as units of their systems.
func (p *Panel) Controls() *avsys.Controls { return p.ctl }

// Draw implements bus.Screen.
func (p *Panel) Draw() image.Image { return p.U.Draw() }

// DrawScaled renders at s device pixels per screen pixel (display.ScaledScreen).
func (p *Panel) DrawScaled(s int) image.Image { return p.U.DrawScaled(s) }

// Handler serves the unit's browser page.
func (p *Panel) Handler() http.Handler { return p.h }

// Key implements bus.Input.
func (p *Panel) Key(name string, hold bool) {
	k, ok := unit.ParseKey(name)
	if !ok {
		return
	}
	if hold {
		p.U.Hold(k)
		return
	}
	p.U.Press(k)
	switch k {
	case unit.KeyCOMFlip:
		p.radio(true, 0, 0, true)
	case unit.KeyVLOCFlip:
		p.radio(false, 0, 0, true)
	}
}

// Knob implements bus.Input: LeftOuter, LeftInner, RightOuter, RightInner.
func (p *Panel) Knob(name string, n int) {
	k, ok := knobs[name]
	if !ok {
		return
	}
	p.U.Turn(k, n)
	if k == unit.LeftOuter || k == unit.LeftInner {
		p.radio(p.U.Radios().ComSel, k, n, false)
	}
}

// Touch and Drag: the GNS has no touch screen.
func (p *Panel) Touch(x, y int)        {}
func (p *Panel) Drag(x, y, dx, dy int) {}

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
			slog.Error("gns530: simulator command", "cmd", labels.CmdName(id), "error", err)
		}
	}()
}

// radios returns the simulator COM and NAV radios this unit tunes, from
// the cockpit profile (1 and 1 unless set).
func (p *Panel) radios() (com, nav int) {
	p.mu.Lock()
	port := p.port
	p.mu.Unlock()
	if port == nil {
		return 1, 1
	}
	prof, name := cockpit.Current(port), port.Descriptor().Name()
	return avsys.NumberOf(prof, name, avsys.COM), avsys.NumberOf(prof, name, avsys.NAV)
}

// radio tunes the unit's COM or NAV radio: n steps of the standby, or a
// swap. The radio is a unit of its COM or NAV system (p.ctl), so the change
// shows on every unit of that system and its primary sets the simulator.
func (p *Panel) radio(com bool, k unit.Knob, n int, flip bool) {
	comIdx, navIdx := p.radios()
	idx := navIdx
	if com {
		idx = comIdx
	}
	if flip {
		v := "NAV_RADIO_STANDBY_SWAP"
		if com {
			v = "COM_RADIO_STANDBY_SWAP"
		}
		p.ctl.Set(v, idx, 1)
		return
	}
	v := map[[2]bool]string{
		{true, true}: "COM_RADIO_FREQ_WHOLE", {true, false}: "COM_RADIO_FREQ_FRACT",
		{false, true}: "NAV_RADIO_FREQ_WHOLE", {false, false}: "NAV_RADIO_FREQ_FRACT",
	}[[2]bool{com, k == unit.LeftOuter}]
	p.ctl.Inc(v, idx, n)
}

// drivesHSI reports whether this navigator is the coupler's nav source. With
// no CDI_SOURCE yet (the coupler has not spoken) it assumes so, so a single
// navigator's CDI key works from the start.
func drivesHSI(port bus.Port) bool {
	s, ok := port.Latest(labels.CDISource, 0)
	if !ok || time.Since(s.At) > navbus.MaxAge {
		return true
	}
	return bus.Addr(labels.DecodeCDISource(s.Rec).Src) == port.Addr()
}

func parseKHz(s string) int {
	v, err := strconv.ParseFloat(s, 64)
	if err != nil || v <= 0 {
		return 0
	}
	return int(math.Round(v * 1000))
}

// vlocFrom maps the simulator's NAV receiver to the unit's VLOC: only when
// NAV1/NAV2 (not the simulator GPS) drives the HSI. Needles are +/-127.
func vlocFrom(n fs.Navigation) unit.VLOC {
	if !strings.HasPrefix(n.Source, "VOR") {
		return unit.VLOC{}
	}
	tf := n.ToFrom
	if tf != "TO" && tf != "FROM" {
		tf = ""
	}
	return unit.VLOC{Valid: n.CdiValid, Ident: strings.TrimSpace(n.StationIdent), CDI: float64(n.CdiNeedle) / 127, ToFrom: tf,
		CourseMag: n.ObsCourseMag, BearingMag: n.BearingMag, DistNM: n.DistanceNM, GSValid: n.GlideslopeValid, GS: float64(n.GlideslopeDev) / 127}
}

// Run implements bus.Panel.
func (p *Panel) Run(ctx context.Context, port bus.Port) error {
	u := p.U
	p.mu.Lock()
	p.port, p.ctx = port, ctx
	p.mu.Unlock()
	if p.env.SimProcs {
		u.Procs = navbus.ProcDB(port, p.env.DB, p.env.CIFP)
		p.env.SyncSim(ctx, port)
	}
	p.xfill.Start(port)
	p.ctl.Start(ctx, port)
	navbus.ServeEFB(ctx, port, u, func(id string) {
		if u.Procs != nil {
			u.Procs.Prefetch(id)
		}
	})
	// CDI key: as on the real unit it switches only this navigator's own CDI
	// output between GPS and VLOC (pilot's guide, CDI key). It never takes the HSI
	// from another navigator; the cockpit's source switch (the GDU) does that.
	// When this navigator already drives the HSI, the coupler is told so the
	// simulator HSI follows.
	u.OnSource = func(src unit.NavSource) {
		if !drivesHSI(port) {
			return
		}
		rec := labels.NavSourceSelectCmd{HSI: 1, Src: uint8(port.Addr()), VLOC: src == unit.SourceVLOC}.Append(nil)
		p.sim(labels.CmdNavSourceSelect, rec)
	}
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
			if r, ok := port.Latest(labels.NavReceiver, 0); ok {
				n := fsconv.Navigation(labels.DecodeNavReceiver(r.Rec))
				if n.ObsCourseMag != 0 {
					u.SetExternalOBS(n.ObsCourseMag)
				}
				u.SetVLOC(vlocFrom(n))
			}
			if c, ok := port.Latest(labels.ComNav, 0); ok {
				r := labels.DecodeComNav(c.Rec)
				comA, comS, navA, navS := r.Com1A, r.Com1S, r.Nav1A, r.Nav1S
				if com, nav := p.radios(); com == 2 || nav == 2 {
					if com == 2 {
						comA, comS = r.Com2A, r.Com2S
					}
					if nav == 2 {
						navA, navS = r.Nav2A, r.Nav2S
					}
				}
				ca, cs, na, ns := parseKHz(comA), parseKHz(comS), parseKHz(navA), parseKHz(navS)
				// what the unit's COM and NAV systems have: the same on
				// every unit of them
				if r, ok := p.ctl.Com(); ok && r.Active != 0 {
					ca, cs = r.Active, r.Standby
				}
				if r, ok := p.ctl.Nav(); ok && r.Active != 0 {
					na, ns = r.Active, r.Standby
				}
				u.SetRadios(ca, cs, na, ns)
			}
			u.Update(s)
		}
		p.xfill.Tick()
		p.leg.Tick(port)
		u.SetEFBConnected(navbus.EFBConnected(port))
		navbus.Publish(port, u.LinkInput(navbus.HeadingMag(port)))
		u.SetLinkStatus(navbus.LinkStatus(port, port.Addr()))
	}
}
