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

	// work is held while a change is sent or a partner's is loaded, so the
	// versions always describe the plan the unit shows. It is taken before
	// mu, and never held while waiting for procedures.
	work sync.Mutex

	mu   sync.Mutex
	port bus.Port
	last nav.SharedPlan
	have bool
	ver  avsys.ObjectShare // the shared-state rules (panels/avsys)
	// planVer is the version of the plan shown, apart from its guidance:
	// our last plan edit or the last plan taken. ver also counts guidance.
	// Ordering the two on their own keeps a plan edit and a guidance change
	// made at the same moment on different units: neither hides the other.
	planVer  bus.Version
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
	// PlanVersion goes with GuidanceOnly: the version of the plan the
	// guidance was set on (zero: a start-up plan). A plan edit's own version
	// is the object's. Older senders leave it out.
	PlanVersion *avsys.WireVersion `json:"planVersion,omitempty"`
	// Relay says that the navigator the plan was set on has gone, and this
	// one hands it on (avsys.ObjectShare.HandOn): the version of the guidance.
	// It goes with GuidanceOnly, so PlanVersion is that of the plan.
	Relay *avsys.WireVersion `json:"relay,omitempty"`
}

// withGuidance returns sp with the guidance of g.
func withGuidance(sp, g nav.SharedPlan) nav.SharedPlan {
	sp.OBS, sp.OBSCourse, sp.Susp, sp.PTK, sp.CDIScale, sp.VTF = g.OBS, g.OBSCourse, g.Susp, g.PTK, g.CDIScale, g.VTF
	return sp
}

// withoutGuidance returns sp without the guidance one GPS system shares
// with its plan (nav.SharedPlan OBS, SUSP, parallel track, CDI scale, VTF).
func withoutGuidance(sp nav.SharedPlan) nav.SharedPlan {
	return withGuidance(sp, nav.SharedPlan{})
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
	c.work.Lock()
	defer c.work.Unlock()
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
	c.mu.Unlock()
	c.send(sp, false)
	c.handOn(port, sp)
}

// handOn sends the plan of a navigator that has gone, for one that joins.
// The caller holds work.
func (c *Crossfill) handOn(port bus.Port, sp nav.SharedPlan) {
	if port == nil || !c.ver.Orphaned(port, ObjFPL) {
		return
	}
	c.mu.Lock()
	v := avsys.WireVersion(c.planVer)
	c.mu.Unlock()
	c.ver.HandOn(port, ObjFPL, FPLSchema2, func(relay *avsys.WireVersion) []byte {
		b, _ := json.Marshal(fplWire{SharedPlan: sp, GuidanceOnly: true, PlanVersion: &v, Relay: relay})
		return b
	})
}

// send puts sp as a new version when it differs from the last one sent or
// taken. With guidanceOnly it sends only a change of guidance. The caller
// holds work.
func (c *Crossfill) send(sp nav.SharedPlan, guidanceOnly bool) {
	c.mu.Lock()
	port := c.port
	if port == nil || !c.have || sp.Equal(c.last) {
		c.mu.Unlock()
		return
	}
	w := fplWire{SharedPlan: sp, GuidanceOnly: withoutGuidance(sp).Equal(withoutGuidance(c.last))}
	if guidanceOnly && !w.GuidanceOnly {
		c.mu.Unlock()
		return
	}
	if w.GuidanceOnly {
		v := avsys.WireVersion(c.planVer)
		w.PlanVersion = &v
	}
	c.last = sp
	c.mu.Unlock()
	b, _ := json.Marshal(w)
	c.ver.Put(port, ObjFPL, FPLSchema2, b)
	if o, ok := port.Objects().Own(ObjFPL); ok && !w.GuidanceOnly {
		c.mu.Lock()
		c.planVer = o.Version
		c.mu.Unlock()
	}
}

// Adopt takes the navigator's current plan as the baseline, so the next
// Tick does not send it to partners (SimLeg: every navigator mirrors the
// sim itself).
func (c *Crossfill) Adopt() {
	sp := c.U.SharedPlan().WithoutLegs()
	c.mu.Lock()
	c.last, c.have = sp, true
	c.mu.Unlock()
	c.ver.From(0) // no partner's plan, so not one to hand on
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

// merged is what a partner's version makes of the plan shown here.
type merged struct {
	sp       nav.SharedPlan
	plan     bool        // the partner's plan is taken
	guidance bool        // its guidance is taken (or reset, from another system)
	planVer  bus.Version // the version of the partner's plan
}

// merge works out what to take of a partner's version. The plan and its
// guidance are each taken when newer than ours. From another GPS system
// only a plan is taken, and it resets our guidance, as loading a plan does,
// unless our guidance is the newer input.
func (c *Crossfill) merge(o bus.Object, w fplWire, sameSystem bool) merged {
	cur := c.U.SharedPlan().WithoutLegs()
	c.mu.Lock()
	planVer := c.planVer
	c.mu.Unlock()
	m := merged{planVer: o.Version, guidance: c.ver.Newer(o.Version)}
	switch {
	case !w.GuidanceOnly:
		m.plan = m.guidance || o.Version.Newer(planVer)
	case !sameSystem:
		// crossfill between GPS systems shares the plan only, as real units
		// do: the guidance (OBS, SUSP, parallel track, CDI scale) is one
		// system's. Nothing of this version is taken, so its version is not
		// adopted either: a plan edited at the same moment may have a lower
		// version and arrive later, and must still load.
		return merged{}
	case w.PlanVersion == nil:
		m.plan = m.guidance // an older sender: all or nothing
	default:
		m.planVer = bus.Version(*w.PlanVersion)
		// also when the plans have the same version: the units of a system
		// show the last input's plan, and a copy of the sim's leg has no
		// version of its own
		m.plan = m.planVer.Newer(planVer) || m.guidance && !planVer.Newer(m.planVer)
	}
	m.sp = cur
	if m.plan {
		m.sp = withGuidance(w.SharedPlan, cur)
	}
	if m.guidance {
		g := w.SharedPlan
		if !sameSystem {
			g = nav.SharedPlan{CDIScale: cur.CDIScale} // the CDI scale stays this unit's
		}
		m.sp = withGuidance(m.sp, g)
	}
	return m
}

func (c *Crossfill) remote(o bus.Object) {
	c.mu.Lock()
	port := c.port
	c.mu.Unlock()
	if port == nil {
		return
	}
	partner, sameSystem := c.partner(o.Owner)
	if !partner {
		return
	}
	var w fplWire
	if err := json.Unmarshal(o.Data, &w); err != nil {
		slog.Error("navbus: crossfill plan", "error", err)
		return
	}
	w.SharedPlan = w.WithoutLegs()
	if w.Relay != nil && w.PlanVersion != nil {
		o.Version = bus.Version(*w.Relay)
		if !sameSystem {
			// crossfill shares the plan only: take it as when it was set
			o.Version, w.GuidanceOnly = bus.Version(*w.PlanVersion), false
			if o.Version == (bus.Version{}) {
				return
			}
		}
	}
	var procs *navdb.ProcDB
	if c.Procs != nil {
		procs = c.Procs()
	}
	var r nav.ResolvedPlan
	var resolved *nav.SharedPlan
	for {
		c.work.Lock()
		// guidance the pilot changed here since the last tick is the later
		// input: send it first, or loading this plan would drop it
		c.send(c.U.SharedPlan().WithoutLegs(), true)
		m := c.merge(o, w, sameSystem)
		if !m.plan && !m.guidance ||
			// a partner's copy of the sim's leg never replaces a plan the
			// pilot built, as the sim's leg itself does not (SimLeg): it may
			// have been sent just as the pilot edited, and won on version
			m.plan && w.Comment == SimLegComment && mirrorable(w.SharedPlan) && !mirrorable(c.U.SharedPlan()) {
			c.work.Unlock()
			return
		}
		if resolved != nil && resolved.Equal(m.sp) {
			c.take(o, m, r)
			c.work.Unlock()
			if !m.plan {
				return
			}
			break
		}
		c.work.Unlock()
		sp := m.sp
		r, resolved = nav.Resolve(sp, c.DB, procs), &sp // may wait for procedures: no lock held
	}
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

// take loads r, what m made of o, and records the versions. The caller
// holds work.
func (c *Crossfill) take(o bus.Object, m merged, r nav.ResolvedPlan) {
	c.ver.From(o.Owner)
	if m.guidance {
		c.ver.Adopt(o.Version, o.Owner)
	}
	c.U.LoadSharedPlan(r)
	now := c.U.SharedPlan().WithoutLegs()
	c.mu.Lock()
	defer c.mu.Unlock()
	if m.plan {
		// what we now show is the partner's: don't send it back
		c.last, c.have, c.planVer = now, true, m.planVer
	} else if c.have {
		// guidance only: a plan edit of ours not sent yet still goes out
		c.last = withGuidance(c.last, now)
	}
}
