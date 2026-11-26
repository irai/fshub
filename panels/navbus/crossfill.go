package navbus

import (
	"encoding/json"
	"log/slog"
	"strings"
	"sync"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/cockpit"
)

// Flight plan crossfill: each navigator owns its active plan as the "fpl"
// object. A change is noticed by comparing a snapshot each tick (no hook
// in every editing page), stored as a new version and announced. Partners
// (panels with the same crossfill role) load newer versions; Lamport
// versions make concurrent edits settle the same way everywhere.

// Object names and schemas.
const (
	ObjFPL = "fpl"
	// FPLSchema1: en route waypoints, active waypoint, direct-to.
	// FPLSchema2: + procedures.
	FPLSchema1 = 1
	FPLSchema2 = 2
	// RoleCrossfill is the crossfill group of the fshub Garmin navigators:
	// GTN and GNS share plans (unlike the real units, which only crossfill
	// with their own kind) because a cockpit here mixes them.
	RoleCrossfill = "crossfill:" + Family
	// Family is the crossfill group's name in the cockpit profile.
	Family = "garmin"
)

// Planner is a navigator unit (gtn/unit, gns/unit).
type Planner interface {
	SharedPlan() nav.SharedPlan
	LoadSharedPlan(nav.ResolvedPlan)
	AddMessage(string)
}

// Crossfill keeps a navigator's plan in step with its partners.
type Crossfill struct {
	U     Planner
	DB    *navdb.DB
	Procs func() *navdb.ProcDB
	Store bus.Store
	Key   string

	mu       sync.Mutex
	port     bus.Port
	last     nav.SharedPlan
	have     bool
	mine     bus.Version // version of our last Put
	applied  bus.Version // newest version loaded from a partner
	disabled bool
}

// DowngradeFPL serves a v2 plan to v1 readers: without procedures.
func DowngradeFPL(data []byte, from, to uint16) ([]byte, bool, bool) {
	if to != FPLSchema1 {
		return nil, false, false
	}
	var sp nav.SharedPlan
	if json.Unmarshal(data, &sp) != nil {
		return nil, false, false
	}
	lossy := len(sp.Procs) > 0
	sp.Procs = nil
	b, _ := json.Marshal(sp)
	return b, lossy, true
}

// Enabled reports whether crossfill is on (default on; PANEL_SETUP and the
// store turn it off).
func (c *Crossfill) Enabled() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return !c.disabled
}

// SetEnabled turns crossfill on or off and saves it.
func (c *Crossfill) SetEnabled(on bool) {
	c.mu.Lock()
	c.disabled = !on
	c.mu.Unlock()
	if c.Store != nil {
		v := "on"
		if !on {
			v = "off"
		}
		c.Store.Set("crossfill/"+c.Key, v)
	}
}

// Start connects to the bus (call from the panel's Run).
func (c *Crossfill) Start(port bus.Port) {
	c.mu.Lock()
	c.port = port
	if c.Store != nil {
		if v, ok := c.Store.Get("crossfill/" + c.Key); ok && v == "off" {
			c.disabled = true
		}
	}
	c.mu.Unlock()
	port.Objects().SetDowngrader(ObjFPL, DowngradeFPL)
	port.Objects().Watch(ObjFPL, FPLSchema2, c.remote)
	port.Serve(labels.CmdPanelSetup, func(cmd bus.Cmd) bus.Result {
		ps := labels.DecodePanelSetup(cmd.Rec)
		switch ps.Crossfill {
		case 1:
			c.SetEnabled(true)
		case 2:
			c.SetEnabled(false)
		}
		return bus.OK
	})
}

// Tick publishes the plan when it changed (call every update).
func (c *Crossfill) Tick() {
	sp := c.U.SharedPlan()
	c.mu.Lock()
	port := c.port
	if !c.have {
		// the starting plan is a baseline, not an edit: a panel that joins
		// adopts its partners' plan instead of wiping it
		c.last, c.have = sp, true
		c.mu.Unlock()
		return
	}
	if port == nil || sp.Equal(c.last) {
		c.mu.Unlock()
		return
	}
	c.last, c.have = sp, true
	c.mu.Unlock()
	b, _ := json.Marshal(sp)
	port.Objects().Put(ObjFPL, FPLSchema2, b)
	if o, ok := port.Objects().Own(ObjFPL); ok {
		c.mu.Lock()
		c.mine = o.Version
		c.mu.Unlock()
	}
}

// Adopt takes the navigator's current plan as the baseline, so the next
// Tick does not send it to partners (SimLeg: every navigator mirrors the
// sim itself).
func (c *Crossfill) Adopt() {
	sp := c.U.SharedPlan()
	c.mu.Lock()
	c.last, c.have = sp, true
	c.mu.Unlock()
}

// partner reports whether the panel at a shares its plan with this one:
// both in the crossfill group, and the cockpit profile has the group in
// shared mode (the default) with both as members.
func (c *Crossfill) partner(a bus.Addr) bool {
	p, ok := c.port.Directory().Get(a)
	if !ok || !p.HasRole(RoleCrossfill) {
		return false
	}
	return cockpit.Current(c.port).SharesPlan(Family, c.port.Descriptor().Name(), p.Name())
}

func (c *Crossfill) remote(o bus.Object) {
	c.mu.Lock()
	port := c.port
	off := c.disabled
	newer := o.Version.Newer(c.mine) && o.Version.Newer(c.applied)
	c.mu.Unlock()
	if port == nil || off || !newer || !c.partner(o.Owner) {
		return
	}
	var sp nav.SharedPlan
	if err := json.Unmarshal(o.Data, &sp); err != nil {
		slog.Error("navbus: crossfill plan", "error", err)
		return
	}
	var procs *navdb.ProcDB
	if c.Procs != nil {
		procs = c.Procs()
	}
	r := nav.Resolve(sp, c.DB, procs) // may wait for procedures: no lock held
	c.mu.Lock()
	if !o.Version.Newer(c.applied) || !o.Version.Newer(c.mine) {
		c.mu.Unlock()
		return
	}
	c.applied = o.Version
	c.mu.Unlock()
	c.U.LoadSharedPlan(r)
	// what we now show is the partner's plan: don't send it back
	now := c.U.SharedPlan()
	c.mu.Lock()
	c.last, c.have = now, true
	c.mu.Unlock()
	from := "another navigator"
	if p, ok := port.Directory().Get(o.Owner); ok {
		from = p.Name()
	}
	msg := "Flight plan crossfilled from " + from
	if len(r.Missing) > 0 {
		msg += "; procedures not found: " + strings.Join(r.Missing, ", ")
	}
	if o.Lossy {
		msg += "; some items not shown"
	}
	c.U.AddMessage(msg)
}
