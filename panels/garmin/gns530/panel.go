// Package gns530 is the GNS 530W-style navigator (gns/unit) as a panel on
// the bus: position, radios and the NAV receiver from the sim panel; its
// solution and steering to the gateway's coupler; COM/VLOC tuning and the
// CDI key as commands to the sim panel. What it shares with the other
// navigators is in panels/garmin/navpanel.
package gns530

import (
	"context"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/fsconv"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/unit"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/cockpit"
	"github.com/irai/fshub/panels/garmin/navpanel"
	"github.com/irai/fshub/panels/navbus"
)

// Type is the panel type name.
const Type = "garmin.gns530"

func init() {
	panels.Register(panels.Info{Type: Type, Title: "GNS 530 navigator", Group: panels.GroupNavigators, Screen: true, User: true,
		Data: []string{panels.DataAirports, panels.DataNavaids, panels.DataFixes, panels.DataVFR, panels.DataProcedures, panels.DataAirspace, panels.DataTerrain},
		New:  navpanel.Factory("gns530", New)})
}

// Panel is a GNS on the bus.
type Panel struct {
	*navpanel.Base
	U *unit.Unit
	// ctl: the unit's radios, as units of their systems (panels/avsys)
	ctl *avsys.Controls

	mu   sync.Mutex
	port bus.Port
	ctx  context.Context
}

// New creates the panel; key names its stored flight plan file.
func New(env *navbus.Env, key string) *Panel {
	u := unit.New(env.DB)
	p := &Panel{U: u, ctl: avsys.NewControls("gns530", avsys.COM, avsys.NAV)}
	p.Base = navpanel.NewBase(env, key, navpanel.Config{
		Type: Type, Name: "gns530", Plans: "gns",
		Unit: u, Procs: &u.Procs, Input: p,
		Subscribes: []labels.Label{labels.ComNav, labels.NavReceiver},
		// keys.gns530: it takes the GNS 530 key and knob names (unit.Key), so a
		// hardware bezel such as a RealSimGear GNS530 can drive it.
		Caps:     []string{"screen.320x234", "radio.com1", "radio.nav1", "keys.gns530"},
		Describe: p.ctl.Describe,
		Start:    p.start,
		Sense:    p.sense,
	})
	u.PowerOn()
	return p
}

// Controls returns the unit's radios as units of their systems.
func (p *Panel) Controls() *avsys.Controls { return p.ctl }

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

// knobs are the unit's knobs by their input names.
var knobs = map[string]unit.Knob{
	"LeftOuter": unit.LeftOuter, "LeftInner": unit.LeftInner,
	"RightOuter": unit.RightOuter, "RightInner": unit.RightInner,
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

// start connects the radios and the CDI key to the bus (navpanel.Config
// Start).
func (p *Panel) start(ctx context.Context, port bus.Port) {
	u := p.U
	p.mu.Lock()
	p.port, p.ctx = port, ctx
	p.mu.Unlock()
	p.ctl.Start(ctx, port)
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
}

// sense gives the unit the NAV receiver and its radios' frequencies before
// each update (navpanel.Config Sense).
func (p *Panel) sense(port bus.Port) {
	u := p.U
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
}
