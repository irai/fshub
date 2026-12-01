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
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/cockpit"
)

// Flight plan crossfill: each navigator owns its active plan as the "fpl"
// object. A change is noticed by comparing a snapshot each tick (no hook
// in every editing page), stored as a new version and announced. Partners
// load newer versions; Lamport versions make concurrent edits settle the
// same way everywhere. Partners are the navigators on the same GPS system
// (always), and those on other systems when crossfill shares plans between
// them (panels with the same crossfill role, crossfill on, the profile's
// group in shared mode).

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
	// ObjFPLView is the plan a navigator shows, for displays (PFD and MFD
	// maps). Unlike ObjFPL it is put from start-up and after a crossfill
	// load, and partners never load it, so a navigator that joins still
	// adopts its partners' plan. Same JSON as ObjFPL schema 2, plus the
	// plan's legs with the procedures expanded (nav.SharedPlan.Legs),
	// which ObjFPL leaves out.
	ObjFPLView = "fpl.view"
)

// Owns is what a navigator with crossfill owns, for its descriptor.
var Owns = []bus.ObjectSchema{
	{Name: ObjFPL, Min: FPLSchema1, Max: FPLSchema2},
	{Name: ObjFPLView, Min: FPLSchema2, Max: FPLSchema2},
	{Name: ObjLink, Min: LinkSchema, Max: LinkSchema},
}

// WatchPlans calls set with each navigator's shown plan: its ObjFPLView,
// or its ObjFPL when it is older and puts no view. set runs on the bus's
// object goroutine.
func WatchPlans(port bus.Port, set func(owner bus.Addr, sp nav.SharedPlan)) {
	var mu sync.Mutex
	hasView := map[bus.Addr]bool{}
	port.Objects().Watch(ObjFPLView, FPLSchema2, func(o bus.Object) {
		var sp nav.SharedPlan
		if json.Unmarshal(o.Data, &sp) != nil {
			return
		}
		mu.Lock()
		hasView[o.Owner] = true
		mu.Unlock()
		set(o.Owner, sp)
	})
	port.Objects().Watch(ObjFPL, FPLSchema2, func(o bus.Object) {
		mu.Lock()
		skip := hasView[o.Owner]
		mu.Unlock()
		var sp nav.SharedPlan
		if skip || json.Unmarshal(o.Data, &sp) != nil {
			return
		}
		set(o.Owner, sp)
	})
}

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
	ver      avsys.ObjectShare // the shared-state rules (panels/avsys)
	disabled bool
	view     nav.SharedPlan // last ObjFPLView put
	viewPut  bool
	// link shares the simulator output settings with the navigators of the
	// same GPS system, when U has them (linkshare.go)
	link *LinkShare
}

// fplWire is ObjFPL as sent: the plan, and whether only its guidance
// changed since the sender's previous version. Readers that know nothing
// of the flag read the plan alone.
type fplWire struct {
	nav.SharedPlan
	GuidanceOnly bool `json:"guidanceOnly,omitempty"`
}

// withoutGuidance returns sp without the guidance one GPS system shares
// with its plan (nav.SharedPlan OBS, SUSP, parallel track, CDI scale, VTF).
func withoutGuidance(sp nav.SharedPlan) nav.SharedPlan {
	sp.OBS, sp.OBSCourse, sp.Susp, sp.PTK, sp.CDIScale, sp.VTF = false, 0, false, 0, 0, false
	return sp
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
	if l, ok := c.U.(Linker); ok {
		c.link = &LinkShare{U: l}
	}
	link := c.link
	c.mu.Unlock()
	if link != nil {
		link.Start(port)
	}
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

// Tick publishes the plan when it changed (call every update), and the
// simulator output settings.
func (c *Crossfill) Tick() {
	c.mu.Lock()
	link := c.link
	c.mu.Unlock()
	if link != nil {
		link.Tick()
	}
	view := c.U.SharedPlan()
	// partners rebuild procedures themselves: the legs are for displays
	sp := view.WithoutLegs()
	c.mu.Lock()
	port := c.port
	if port != nil && (!c.viewPut || !view.Equal(c.view)) {
		// what this navigator shows, for displays: from start-up
		c.view, c.viewPut = view, true
		c.mu.Unlock()
		b, _ := json.Marshal(view)
		port.Objects().Put(ObjFPLView, FPLSchema2, b)
		c.mu.Lock()
	}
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
	w := fplWire{SharedPlan: sp, GuidanceOnly: withoutGuidance(sp).Equal(withoutGuidance(c.last))}
	c.last, c.have = sp, true
	c.mu.Unlock()
	b, _ := json.Marshal(w)
	c.ver.Put(port, ObjFPL, FPLSchema2, b)
}

// Adopt takes the navigator's current plan as the baseline, so the next
// Tick does not send it to partners (SimLeg: every navigator mirrors the
// sim itself).
func (c *Crossfill) Adopt() {
	sp := c.U.SharedPlan().WithoutLegs()
	c.mu.Lock()
	c.last, c.have = sp, true
	c.mu.Unlock()
}

// partner reports whether the panel at a shares its plan with this one.
// Navigators on the same GPS system (panels/avsys) always do: they are one
// system, as if wired together. Between systems it is crossfill: both in
// the crossfill group, crossfill on, and the cockpit profile has the group
// in shared mode (the default) with both as members.
func (c *Crossfill) partner(a bus.Addr) (ok, sameSystem bool) {
	d := c.port.Directory()
	p, ok := d.Get(a)
	if !ok {
		return false, false
	}
	prof := cockpit.Current(c.port)
	if me, ok := d.Get(c.port.Addr()); ok && p.HasRole(RoleNavSource) && me.HasRole(RoleNavSource) &&
		avsys.Number(prof, p, avsys.GPS) == avsys.Number(prof, me, avsys.GPS) {
		return true, true
	}
	if !p.HasRole(RoleCrossfill) || !c.Enabled() {
		return false, false
	}
	return prof.SharesPlan(Family, c.port.Descriptor().Name(), p.Name()), false
}

func (c *Crossfill) remote(o bus.Object) {
	c.mu.Lock()
	port := c.port
	c.mu.Unlock()
	if port == nil || !c.ver.Newer(o.Version) {
		return
	}
	partner, sameSystem := c.partner(o.Owner)
	if !partner {
		return
	}
	var sp nav.SharedPlan
	if err := json.Unmarshal(o.Data, &sp); err != nil {
		slog.Error("navbus: crossfill plan", "error", err)
		return
	}
	if sp.Comment == SimLegComment && mirrorable(sp) && !mirrorable(c.U.SharedPlan()) {
		// a partner's copy of the sim's leg never replaces a plan the
		// pilot built, as the sim's leg itself does not (SimLeg): it may
		// have been sent just as the pilot edited, and won on version
		return
	}
	if !sameSystem {
		// crossfill between GPS systems shares the plan only, as real
		// units do: the guidance (OBS, SUSP, parallel track, CDI scale) is
		// one system's. A version that changed only the other system's
		// guidance is not a plan change here: it carries that unit's plan
		// as it was, and loading it would undo a newer plan edit here and
		// reset our guidance.
		var w fplWire
		if json.Unmarshal(o.Data, &w) == nil && w.GuidanceOnly {
			c.ver.Adopt(o.Version)
			return
		}
		// a new plan: the CDI scale stays this unit's; the rest is reset
		// by loading a plan, as before
		sp = withoutGuidance(sp)
		sp.CDIScale = c.U.SharedPlan().CDIScale
	}
	var procs *navdb.ProcDB
	if c.Procs != nil {
		procs = c.Procs()
	}
	r := nav.Resolve(sp, c.DB, procs) // may wait for procedures: no lock held
	if !c.ver.Adopt(o.Version) {
		return
	}
	c.U.LoadSharedPlan(r)
	// what we now show is the partner's plan: don't send it back
	now := c.U.SharedPlan().WithoutLegs()
	c.mu.Lock()
	c.last, c.have = now, true
	c.mu.Unlock()
	if sameSystem && len(r.Missing) == 0 && !o.Lossy {
		return // one system: nothing to tell the pilot
	}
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
