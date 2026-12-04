package navpanel

import (
	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/fsconv"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gtn/unit"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/navbus"
)

// GTNModel is what differs between the panels of the gtn/unit models.
type GTNModel struct {
	Type  string     // panel type ("garmin.gtn635")
	Name  string     // short name ("gtn635")
	Plans string     // stored flight plans' file prefix (Config.Plans)
	Model unit.Model // the unit's model
	// Startup shows the power-up pages: databases, then the self-test
	// (PG 1.4).
	Startup bool
	// COM: the unit is a unit of a COM system and tunes it.
	COM bool
	// XPDR: the unit's XPDR window is a unit of a transponder system.
	XPDR bool
	// ExternalOBS: the HSI's course knob sets the OBS course in OBS mode
	// (PG 3-35).
	ExternalOBS bool
	Page        []byte   // the bezel page (index.html)
	Caps        []string // the descriptor's capabilities
}

// GTN is a gtn/unit navigator (GTN 625, GTN 635, GNC 355) on the bus.
type GTN struct {
	*Base
	U *unit.Unit
	// sim: the unit's way to the simulator; it makes the COM and XPDR
	// windows units of their systems (panels/avsys)
	sim  *navbus.SimQueue
	com  *navbus.COM1 // nil without a COM radio
	m    GTNModel
	knob map[string]unit.Knob
}

// NewGTN creates the panel; key names its stored flight plan file.
func NewGTN(env *navbus.Env, key string, m GTNModel) *GTN {
	u := unit.NewModel(env.DB, m.Model)
	if m.Startup {
		u.ShowStartup()
	}
	g := &GTN{U: u, m: m, sim: &navbus.SimQueue{Name: m.Name}}
	subs := []labels.Label{labels.Traffic}
	if m.COM {
		g.sim.Functions = append(g.sim.Functions, avsys.COM)
		g.com = &navbus.COM1{Sim: g.sim}
		u.SetCOMControl(unit.COMControl{Swap: g.com.Swap, Standby: g.com.SetStandby})
		subs = append(subs, labels.ComNav)
	}
	if m.XPDR {
		g.sim.Functions = append(g.sim.Functions, avsys.XPDR)
		u.SetXPDRControl(xpdrControl(g.sim))
		subs = append(subs, labels.Xpdr)
	}
	if m.ExternalOBS {
		subs = append(subs, labels.NavReceiver)
	}
	g.Base = NewBase(env, key, Config{
		Type: m.Type, Name: m.Name, Plans: m.Plans,
		Unit: u, Procs: &u.Procs, Input: g, Handler: handler(u, m.Page),
		Subscribes: subs, Caps: m.Caps,
		Describe: g.sim.Describe,
		Start:    g.sim.Start,
		Sense:    g.sense,
		Tick:     g.tick,
	})
	return g
}

func (g *GTN) sense(port bus.Port) {
	if !g.m.ExternalOBS {
		return
	}
	if r, ok := port.Latest(labels.NavReceiver, 0); ok {
		if n := fsconv.Navigation(labels.DecodeNavReceiver(r.Rec)); n.ObsCourseMag != 0 {
			g.U.SetExternalOBS(n.ObsCourseMag)
		}
	}
}

func (g *GTN) tick(port bus.Port) {
	if g.m.XPDR {
		feedXPDR(port, g.sim, g.U)
	}
	feedTraffic(port, g.U)
	if g.com != nil {
		if a, s, ok := g.com.Tick(port); ok {
			g.U.SetCOM(a, s)
		}
	}
}

// Key implements bus.Input: HOME, DIRECT, PUSH (hold, with a COM: the
// flip-flop) and VOL (the GTN 635's volume knob push: squelch; hold:
// 121.50).
func (g *GTN) Key(name string, hold bool) {
	if k, ok := unit.ParseKey(name); ok {
		if hold {
			g.U.Hold(k)
		} else {
			g.U.Press(k)
		}
	}
}

// Knob implements bus.Input: "Large", "Small" or "Volume" (the GTN 635
// only; the unit ignores it on the others).
func (g *GTN) Knob(name string, n int) {
	if k, ok := knobs[name]; ok {
		g.U.Turn(k, n)
	}
}

var knobs = map[string]unit.Knob{"Large": unit.Large, "Small": unit.Small, "Volume": unit.Volume}
