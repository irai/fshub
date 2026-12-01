package nav

import (
	"math"
	"strings"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// SharedPlan is the active flight plan in a form other navigators can
// load with their own databases (crossfill over fsbus): en route
// waypoints by ident, kind and position, procedures by reference, and the
// active waypoint. Encoded as JSON in the "fpl" object.
type SharedPlan struct {
	Comment   string           `json:"comment,omitempty"`
	Waypoints []SharedWaypoint `json:"waypoints,omitempty"` // en route only
	Procs     []SharedProc     `json:"procs,omitempty"`     // schema 2
	Active    string           `json:"active,omitempty"`    // ident of the active TO waypoint
	Direct    *SharedWaypoint  `json:"direct,omitempty"`
	// DirectFrom is where the direct-to course starts. Without it a partner
	// starts the course at its own present position, and a second Direct-To
	// to the same waypoint (which restarts the course) would not be sent at
	// all, leaving the partners on different courses.
	DirectFrom *SharedPos `json:"directFrom,omitempty"`
	// Legs is every waypoint of the plan as the navigator shows it, the
	// procedures' legs included (an altitude leg ends where the climb is
	// expected to reach it), and ActiveLeg the index of the active TO
	// waypoint in it (0: none, as the first waypoint is never a TO). They
	// are for displays drawing the route (the PFD and MFD maps), which
	// have no procedure data of their own. Partners never load them: a
	// navigator rebuilds the procedures from Procs. Older senders leave
	// them out.
	Legs      []SharedWaypoint `json:"legs,omitempty"`
	ActiveLeg int              `json:"activeLeg,omitempty"`

	// Guidance on the plan, shared with the plan so that every navigator
	// of a GPS system flies the same after the last pilot input on any of
	// them: OBS mode and its course, suspended sequencing, the parallel
	// track offset, the CDI scale and an approach activated with vectors
	// to final. They travel with the plan, not on their own, because
	// loading a plan resets them: one version keeps them together. An fshub
	// addition: real units crossfill the plan only. Older senders leave
	// them out, and older readers ignore them.
	OBS       bool    `json:"obs,omitempty"`
	OBSCourse float64 `json:"obsCourse,omitempty"` // magnetic, in OBS mode
	Susp      bool    `json:"susp,omitempty"`
	PTK       float64 `json:"ptk,omitempty"`      // NM, positive right
	CDIScale  int     `json:"cdiScale,omitempty"` // CDIScale
	VTF       bool    `json:"vtf,omitempty"`
}

// WithoutLegs returns sp without the display-only Legs and ActiveLeg: what
// crossfill sends to partners.
func (sp SharedPlan) WithoutLegs() SharedPlan {
	sp.Legs, sp.ActiveLeg = nil, 0
	return sp
}

// SharedPos is a position in a SharedPlan.
type SharedPos struct {
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

// SharedWaypoint is a waypoint found again by ident, kind and position.
type SharedWaypoint struct {
	Ident string  `json:"ident"`
	Kind  string  `json:"kind"`
	Lat   float64 `json:"lat"`
	Lon   float64 `json:"lon"`
}

// SharedProc references a loaded procedure.
type SharedProc struct {
	Kind    int    `json:"kind"` // navdb.ProcKind
	Airport string `json:"airport"`
	Ident   string `json:"ident"`
	Trans   string `json:"trans,omitempty"`
	Runway  string `json:"runway,omitempty"`
}

func shareWpt(w *navdb.Waypoint) SharedWaypoint {
	return SharedWaypoint{Ident: w.Ident, Kind: w.Kind.String(), Lat: w.Pos.Lat, Lon: w.Pos.Lon}
}

// Share returns the engine's active plan, direct-to and guidance as a
// SharedPlan.
func (e *Engine) Share() SharedPlan {
	sp := SharedPlan{CDIScale: int(e.CDIScale), Susp: e.susp, PTK: e.ptk, OBS: e.obs}
	if e.obs {
		sp.OBSCourse = e.obsCourse
	}
	if e.direct != nil {
		// also a direct-to a plan waypoint: its course starts at the
		// present position, not at the previous plan waypoint
		d := shareWpt(e.direct)
		sp.Direct = &d
		if e.directOrigin != (geo.LatLon{}) {
			sp.DirectFrom = &SharedPos{Lat: e.directOrigin.Lat, Lon: e.directOrigin.Lon}
		}
	}
	fp := e.plan
	if fp == nil {
		return sp
	}
	sp.Comment = fp.Comment
	for _, w := range fp.Waypoints {
		if fp.Leg(w) == nil {
			sp.Waypoints = append(sp.Waypoints, shareWpt(w))
		}
		sp.Legs = append(sp.Legs, shareWpt(w))
	}
	for k := navdb.Departure; k <= navdb.Approach; k++ {
		if r := fp.Procedure(k); r != nil && r.Proc != nil && r.Proc.Airport != nil {
			sp.Procs = append(sp.Procs, SharedProc{Kind: int(k), Airport: r.Proc.Airport.Ident, Ident: r.Proc.Ident, Trans: r.Trans, Runway: r.Runway})
		}
	}
	if e.planNav && e.activeIdx >= 0 && e.activeIdx < len(fp.Waypoints) {
		sp.Active = fp.Waypoints[e.activeIdx].Ident
		sp.ActiveLeg = e.activeIdx
	}
	sp.VTF = e.vtf && e.direct == nil
	return sp
}

// ResolvedPlan is a SharedPlan matched to a database, ready to load. Build
// it outside the unit's lock: finding procedures may wait for the
// simulator.
type ResolvedPlan struct {
	Plan   *FlightPlan
	Procs  []ProcRef
	Active string
	Direct *navdb.Waypoint
	// DirectFrom is where the direct-to course starts; zero means the
	// present position.
	DirectFrom geo.LatLon
	Missing    []string // procedures not found
	// the guidance shared with the plan (SharedPlan)
	OBS       bool
	OBSCourse float64
	Susp      bool
	PTK       float64
	CDIScale  CDIScale
	VTF       bool
}

// ResolveWaypoint finds a shared waypoint in db (same ident and kind within
// 1 NM), else makes it a user waypoint.
func ResolveWaypoint(db *navdb.DB, s SharedWaypoint) *navdb.Waypoint {
	return resolveWaypoint(db, nil, s)
}

// resolveWaypoint is ResolveWaypoint that also fetches an airport db lacks
// from procs (the simulator), so a plan crossfilled from a host with other
// data keeps its airports as airports.
func resolveWaypoint(db *navdb.DB, procs *navdb.ProcDB, s SharedWaypoint) *navdb.Waypoint {
	p := geo.LatLon{Lat: s.Lat, Lon: s.Lon}
	var fetch *navdb.ProcDB
	if s.Kind == navdb.Airport.String() {
		fetch = procs
	}
	for _, w := range db.FindOrFetch(s.Ident, p, fetch) {
		if w.Kind.String() == s.Kind && geo.Distance(w.Pos, p) < 1 {
			return w
		}
	}
	return &navdb.Waypoint{Ident: s.Ident, Name: "User Waypoint", Kind: navdb.User, Pos: p, MagVar: math.NaN()}
}

// Resolve matches sp to db and procs (procs may be nil).
func Resolve(sp SharedPlan, db *navdb.DB, procs *navdb.ProcDB) ResolvedPlan {
	r := ResolvedPlan{OBS: sp.OBS, OBSCourse: sp.OBSCourse, Susp: sp.Susp, PTK: sp.PTK, VTF: sp.VTF}
	if sp.CDIScale >= int(CDIAuto) && sp.CDIScale <= int(CDI2_0) {
		r.CDIScale = CDIScale(sp.CDIScale) // a scale this version does not know stays Auto
	}
	if math.Abs(sp.PTK) > MaxPTKNM {
		r.PTK = 0
	}
	if len(sp.Waypoints) > 0 {
		r.Plan = &FlightPlan{Comment: sp.Comment}
		for _, s := range sp.Waypoints {
			r.Plan.Waypoints = append(r.Plan.Waypoints, resolveWaypoint(db, procs, s))
		}
	}
	for _, p := range sp.Procs {
		var proc *navdb.Procedure
		if ap := procs.Airport(p.Airport); ap != nil {
			for _, x := range ap.List(navdb.ProcKind(p.Kind)) {
				if x.Ident == p.Ident {
					proc = x
				}
			}
		}
		if proc == nil {
			r.Missing = append(r.Missing, p.Airport+"-"+p.Ident)
			continue
		}
		r.Procs = append(r.Procs, ProcRef{Proc: proc, Trans: p.Trans, Runway: p.Runway})
	}
	r.Active = sp.Active
	if sp.Direct != nil {
		r.Direct = resolveWaypoint(db, procs, *sp.Direct)
		if r.Plan != nil {
			// the plan's own waypoint, so DirectTo continues the plan after it
			// (a user waypoint resolves to a new value each time)
			for _, w := range r.Plan.Waypoints {
				if w.Ident == r.Direct.Ident && geo.Distance(w.Pos, r.Direct.Pos) < 0.01 {
					r.Direct = w
					break
				}
			}
		}
		if sp.DirectFrom != nil {
			r.DirectFrom = geo.LatLon{Lat: sp.DirectFrom.Lat, Lon: sp.DirectFrom.Lon}
		}
	}
	return r
}

// Load makes r the active plan: the plan with its procedures, navigating
// the leg to the same waypoint as the sender, or the same direct-to.
func (e *Engine) Load(r ResolvedPlan) {
	switch {
	case r.Plan == nil && r.Direct == nil:
		e.DeletePlan()
		e.direct = nil
	case r.Plan == nil:
		e.DeletePlan()
	default:
		e.ActivatePlan(r.Plan)
		for _, ref := range r.Procs {
			e.LoadProcedure(ref)
		}
		e.PlanChanged()
		if r.Active != "" && r.Direct == nil {
			for i, w := range e.plan.Waypoints {
				if i > 0 && strings.EqualFold(w.Ident, r.Active) {
					e.ActivateLeg(i)
					break
				}
			}
		}
	}
	if r.Direct != nil {
		e.DirectTo(r.Direct)
		if r.DirectFrom != (geo.LatLon{}) {
			e.directOrigin = r.DirectFrom
		}
	}
	// the guidance last, as loading the plan reset it
	// (vectors to final: the flag only, which shapes the leg into the FAF
	// and the approach scaling; the active leg came with the plan, and
	// ActivateVTF would move it back to the FAF)
	e.CDIScale = r.CDIScale
	e.vtf = r.VTF && r.Direct == nil && e.plan != nil && e.plan.Procedure(navdb.Approach) != nil
	e.obs, e.susp, e.ptk = r.OBS, r.Susp, r.PTK
	if r.OBS {
		e.obsCourse = geo.Norm360(r.OBSCourse)
	}
}

// DropLeading removes the first en route waypoints of a plan with the given
// comment when they are ws, in order, and clears the comment. It removes
// the copy of the simulator's GPS leg (navbus.SimLeg) once the pilot has
// taken the plan over, so the old leg is not left on the map. What the
// pilot added (waypoints after the leg, procedures, a direct-to) stays.
//
// wait is true while the active leg still starts or ends at one of ws:
// the waypoints are removed once the aircraft has moved past them, or the
// pilot has gone direct somewhere else. With wait false there is nothing
// (more) to do; removed says whether the plan changed.
func (e *Engine) DropLeading(ws []SharedWaypoint, comment string) (removed, wait bool) {
	fp := e.plan
	n := len(ws)
	if fp == nil || n == 0 || fp.Comment != comment || len(fp.Waypoints) < n {
		return false, false
	}
	for i, s := range ws {
		w := fp.Waypoints[i]
		if fp.Leg(w) != nil || shareWpt(w) != s {
			return false, false // the pilot changed them: the plan is theirs
		}
	}
	if e.planNav {
		last := n // a leg from ws[n-1] still uses it
		if e.direct != nil {
			last = n - 1 // a direct-to has its own start
		}
		if e.activeIdx <= last {
			return false, true
		}
	}
	fp.Waypoints = append([]*navdb.Waypoint(nil), fp.Waypoints[n:]...)
	fp.Comment = ""
	if e.planNav {
		e.activeIdx -= n
	}
	if len(fp.Waypoints) == 0 {
		e.DeletePlan() // a direct-to stays
	} else {
		e.PlanChanged()
	}
	return true, false
}

// Equal reports whether two shared plans are the same.
func (a SharedPlan) Equal(b SharedPlan) bool {
	if a.Comment != b.Comment || a.Active != b.Active || len(a.Waypoints) != len(b.Waypoints) || len(a.Procs) != len(b.Procs) {
		return false
	}
	if a.OBS != b.OBS || a.OBSCourse != b.OBSCourse || a.Susp != b.Susp || a.PTK != b.PTK || a.CDIScale != b.CDIScale || a.VTF != b.VTF {
		return false
	}
	if (a.Direct == nil) != (b.Direct == nil) || a.Direct != nil && *a.Direct != *b.Direct {
		return false
	}
	if (a.DirectFrom == nil) != (b.DirectFrom == nil) || a.DirectFrom != nil && *a.DirectFrom != *b.DirectFrom {
		return false
	}
	for i := range a.Waypoints {
		if a.Waypoints[i] != b.Waypoints[i] {
			return false
		}
	}
	for i := range a.Procs {
		if a.Procs[i] != b.Procs[i] {
			return false
		}
	}
	if a.ActiveLeg != b.ActiveLeg || len(a.Legs) != len(b.Legs) {
		return false
	}
	for i := range a.Legs {
		if a.Legs[i] != b.Legs[i] {
			return false
		}
	}
	return true
}
