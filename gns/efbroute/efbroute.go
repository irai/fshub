// Package efbroute converts between the MSFS 2024 EFB planned route
// (msfs/bridge) and a navigator flight plan (gns/nav). It is shared by the
// GNS and GTN units.
package efbroute

// Conversion between the MSFS 2024 EFB planned route (msfs/bridge) and the
// unit's flight plan.
//
// EFB -> unit: airports and fixes are looked up in the waypoint database by
// ident and kind, nearest to the previous point of the route. SIDs, STARs
// and approaches are looked up in Procs by name and loaded as the PROC key
// would. Airways (a leg's Via) are not expanded, as on the real unit (no
// airways): the plan goes direct to the airway exit fix and a message says
// so.
//
// Unit -> EFB: airports go as facilities; other waypoints go as lat/lon
// points named after the waypoint. The waypoint database has no ICAO
// region codes, and VOR/NDB/intersection idents are not unique, so a lat/lon
// point is the form the EFB can always place. Procedures go by name.

import (
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/msfs/bridge"
)

// EFB approach types (FsApproachProcedureType) as the unit names them; the
// same names simnav and the CIFP loader give procedures ("RNAV 16R Z").
var efbApproachNames = map[bridge.ApproachType]string{
	bridge.ApproachGPS: "GPS", bridge.ApproachVOR: "VOR", bridge.ApproachNDB: "NDB",
	bridge.ApproachILS: "ILS", bridge.ApproachLOC: "LOC", bridge.ApproachSDF: "SDF",
	bridge.ApproachLDA: "LDA", bridge.ApproachVORDME: "VOR/DME", bridge.ApproachNDBDME: "NDB/DME",
	bridge.ApproachRNAV: "RNAV", bridge.ApproachLOCBackCourse: "LOC BC",
}

// ApproachName is the procedure name for an EFB approach: "RNAV 16R Z",
// "ILS 22L", "VOR-A" (circling).
func ApproachName(a bridge.Approach) string {
	t := efbApproachNames[a.Type]
	if t == "" {
		return ""
	}
	switch {
	case a.Runway == "":
		return t + "-" + a.Suffix
	case a.Suffix != "":
		return t + " " + a.Runway + " " + a.Suffix
	}
	return t + " " + a.Runway
}

// ParseApproachName is the reverse of ApproachName.
func ParseApproachName(name string) (bridge.Approach, bool) {
	// longest type name first ("LOC BC" before "LOC", "VOR/DME" before "VOR")
	types := make([]bridge.ApproachType, 0, len(efbApproachNames))
	for t := range efbApproachNames {
		types = append(types, t)
	}
	sort.Slice(types, func(i, j int) bool { return len(efbApproachNames[types[i]]) > len(efbApproachNames[types[j]]) })
	for _, t := range types {
		n := efbApproachNames[t]
		rest, ok := strings.CutPrefix(name, n)
		if !ok {
			continue
		}
		switch {
		case strings.HasPrefix(rest, "-"):
			return bridge.Approach{Type: t, Suffix: rest[1:]}, true
		case strings.HasPrefix(rest, " "):
			f := strings.Fields(rest)
			a := bridge.Approach{Type: t, Runway: f[0]}
			if len(f) > 1 {
				a.Suffix = f[1]
			}
			return a, true
		case rest == "":
			return bridge.Approach{Type: t}, true
		}
	}
	return bridge.Approach{}, false
}

var icaoKinds = map[byte]navdb.Kind{'A': navdb.Airport, 'V': navdb.VOR, 'N': navdb.NDB, 'W': navdb.Intersection, 'U': navdb.User}

// Import is an EFB route converted to a flight plan.
type Import struct {
	Plan  *nav.FlightPlan
	Notes []string // messages for the pilot: what could not be converted
}

type efbConv struct {
	db    *navdb.DB
	procs *navdb.ProcDB
	ref   geo.LatLon // last placed point: resolves duplicate idents
	notes []string
	user  int
}

func (c *efbConv) note(format string, a ...any) {
	s := fmt.Sprintf(format, a...)
	for _, n := range c.notes {
		if n == s {
			return
		}
	}
	c.notes = append(c.notes, s)
}

// airport finds an airport in the database, else in the procedure source
// (the simulator's airport facility).
func (c *efbConv) airport(i bridge.ICAO) *navdb.Waypoint {
	if i.Ident == "" {
		return nil
	}
	if l := c.db.FindKind(i.Ident, navdb.Airport, c.ref); len(l) > 0 {
		return l[0]
	}
	if ap := c.procs.Airport(i.Ident); ap != nil && ap.Airport != nil {
		return ap.Airport
	}
	c.note("EFB: %s not found", i.Ident)
	return nil
}

// fix finds a facility leg's waypoint, nearest to the previous point.
func (c *efbConv) fix(i bridge.ICAO) *navdb.Waypoint {
	switch i.Type {
	case 'A':
		return c.airport(i)
	case 'R':
		if ap := c.procs.Airport(i.Airport); ap != nil {
			if pos, ok := ap.Runways[i.Ident]; ok {
				return &navdb.Waypoint{Ident: i.Ident, Kind: navdb.Intersection, SubType: "runway", Pos: pos, MagVar: math.NaN()}
			}
		}
	default:
		if k, ok := icaoKinds[i.Type]; ok {
			if l := c.db.FindKind(i.Ident, k, c.ref); len(l) > 0 {
				return l[0]
			}
		}
		// the open data may file it under another kind
		if l := c.db.Find(i.Ident, c.ref); len(l) > 0 && l[0].Kind != navdb.Airport {
			return l[0]
		}
	}
	c.note("EFB: %s not found", i.Ident)
	return nil
}

// userPoint makes a waypoint for a lat/lon or bearing/distance leg: the
// database waypoint of that name if one is within 1 NM (a plan the unit sent
// coming back), else a new one that is not added to the database.
func (c *efbConv) userPoint(name, fallback string, pos geo.LatLon) *navdb.Waypoint {
	ident := strings.ToUpper(strings.ReplaceAll(name, " ", ""))
	if ident != "" {
		for _, w := range c.db.Find(ident, pos) {
			if geo.Distance(w.Pos, pos) < 1 {
				return w
			}
		}
	}
	if ident == "" || len(ident) > 6 {
		ident = fallback
	}
	if ident == "" {
		c.user++
		ident = fmt.Sprintf("EFB%03d", c.user)
	}
	return &navdb.Waypoint{Ident: ident, Name: name, Kind: navdb.User, Pos: pos, MagVar: math.NaN()}
}

func (c *efbConv) leg(g bridge.Leg) *navdb.Waypoint {
	switch g.Kind {
	case bridge.LegLatLon:
		return c.userPoint(g.Name, "", geo.LatLon{Lat: g.Lat, Lon: g.Lon})
	case bridge.LegPointBearingDistance:
		ref := c.fix(g.Ref)
		if ref == nil {
			return nil
		}
		fallback := fmt.Sprintf("%.3s%03.0f", ref.Ident, math.Round(g.DistanceNM))
		return c.userPoint(g.Name, fallback, geo.Destination(ref.Pos, g.BearingTrue, g.DistanceNM))
	}
	return c.fix(g.Fix)
}

// procedure finds a SID/STAR by name at airport apt.
func (c *efbConv) procedure(k navdb.ProcKind, apt *navdb.Waypoint, name string) *navdb.Procedure {
	if apt == nil || name == "" {
		return nil
	}
	for _, p := range c.procs.Airport(apt.Ident).List(k) {
		if strings.EqualFold(p.Ident, name) || strings.EqualFold(p.Name, name) {
			return p
		}
	}
	c.note("EFB: %s %s not found", apt.Ident, name)
	return nil
}

func hasName(names []string, n string) bool {
	for _, x := range names {
		if x == n {
			return true
		}
	}
	return false
}

// runwayTrans picks the procedure's runway transition for an EFB runway
// ("34L"): "RW34L", else the both-parallels "RW34B", else the only one.
func runwayTrans(p *navdb.Procedure, rwy string) string {
	names := p.RunwayNames()
	if len(names) == 0 {
		return ""
	}
	if rwy != "" {
		if hasName(names, "RW"+rwy) {
			return "RW" + rwy
		}
		base := strings.TrimRight(rwy, "LRC")
		if hasName(names, "RW"+base+"B") {
			return "RW" + base + "B"
		}
		if hasName(names, "RW"+base) {
			return "RW" + base
		}
	}
	if len(names) == 1 {
		return names[0]
	}
	return ""
}

// approach finds the EFB approach at the destination.
func (c *efbConv) approach(apt *navdb.Waypoint, a bridge.Approach) *navdb.Procedure {
	name := ApproachName(a)
	if apt == nil || name == "" {
		return nil
	}
	list := c.procs.Airport(apt.Ident).List(navdb.Approach)
	for _, p := range list {
		if p.Name == name {
			return p
		}
	}
	if a.Suffix == "" {
		// "RNAV 16" in the EFB, "RNAV 16 Z" in the data: only if unambiguous
		var found *navdb.Procedure
		for _, p := range list {
			if strings.HasPrefix(p.Name, name+" ") {
				if found != nil {
					found = nil
					break
				}
				found = p
			}
		}
		if found != nil {
			return found
		}
	}
	c.note("EFB: %s %s not found", apt.Ident, name)
	return nil
}

// ToPlan converts an EFB route. pos is the aircraft position (resolves
// duplicate idents when the route has no departure airport).
func ToPlan(r bridge.Route, db *navdb.DB, procs *navdb.ProcDB, pos geo.LatLon) Import {
	c := &efbConv{db: db, procs: procs, ref: pos}
	fp := &nav.FlightPlan{}
	add := func(w *navdb.Waypoint) {
		if w == nil {
			return
		}
		if n := len(fp.Waypoints); n > 0 && fp.Waypoints[n-1] == w {
			return
		}
		fp.Waypoints = append(fp.Waypoints, w)
		c.ref = w.Pos
	}

	dep := c.airport(r.DepartureAirport)
	if dep != nil {
		c.ref = dep.Pos
	}
	add(dep)
	var airways []string
	for _, g := range r.Legs {
		if g.Via != "" && !hasName(airways, g.Via) {
			airways = append(airways, g.Via)
		}
		add(c.leg(g))
	}
	dst := c.airport(r.DestinationAirport)
	add(dst)
	if len(airways) > 0 {
		c.note("EFB: airway %s flown direct", strings.Join(airways, ", "))
	}

	// procedures, loaded as the PROC key would load them
	var refs []nav.ProcRef
	if p := c.procedure(navdb.Departure, dep, r.Departure); p != nil {
		ref := nav.ProcRef{Proc: p, Runway: runwayTrans(p, r.DepartureRunway)}
		if hasName(p.TransitionNames(), r.DepartureTransition) {
			ref.Trans = r.DepartureTransition
		}
		refs = append(refs, ref)
	}
	if p := c.procedure(navdb.Arrival, dst, r.Arrival); p != nil {
		rwy := r.DestinationRunway
		if rwy == "" {
			rwy = r.Approach.Runway
		}
		ref := nav.ProcRef{Proc: p, Runway: runwayTrans(p, rwy)}
		if hasName(p.TransitionNames(), r.ArrivalTransition) {
			ref.Trans = r.ArrivalTransition
		}
		refs = append(refs, ref)
	}
	if p := c.approach(dst, r.Approach); p != nil {
		ref := nav.ProcRef{Proc: p, Trans: navdb.VectorsOption}
		if r.ApproachTransition != "" && hasName(p.TransitionNames(), r.ApproachTransition) {
			ref.Trans = r.ApproachTransition
		}
		refs = append(refs, ref)
	}
	if len(refs) > 0 {
		e := nav.New()
		e.SetPlan(fp)
		for _, ref := range refs {
			if err := e.LoadProcedure(ref); err != nil {
				c.note("EFB: %s not loaded", ref.Name())
			}
		}
		fp = e.Plan()
	}
	return Import{Plan: fp, Notes: c.notes}
}

// FromPlan converts a flight plan to an EFB route.
func FromPlan(fp *nav.FlightPlan) bridge.Route {
	var r bridge.Route
	if fp == nil {
		return r
	}
	var plain []*navdb.Waypoint
	for _, w := range fp.Waypoints {
		if fp.Leg(w) == nil {
			plain = append(plain, w)
		}
	}
	if len(plain) > 0 && plain[0].Kind == navdb.Airport {
		r.DepartureAirport = bridge.ICAO{Type: 'A', Ident: plain[0].Ident}
		plain = plain[1:]
	}
	if n := len(plain); n > 0 && plain[n-1].Kind == navdb.Airport {
		r.DestinationAirport = bridge.ICAO{Type: 'A', Ident: plain[n-1].Ident}
		plain = plain[:n-1]
	}
	for _, w := range plain {
		if w.Kind == navdb.Airport {
			r.Legs = append(r.Legs, bridge.Leg{Kind: bridge.LegFix, Fix: bridge.ICAO{Type: 'A', Ident: w.Ident}})
			continue
		}
		r.Legs = append(r.Legs, bridge.Leg{Kind: bridge.LegLatLon, Lat: w.Pos.Lat, Lon: w.Pos.Lon, Name: w.Ident})
	}
	trimRW := func(s string) string { return strings.TrimPrefix(s, "RW") }
	if ref := fp.Procedure(navdb.Departure); ref != nil {
		r.Departure = ref.Proc.Ident
		r.DepartureTransition = ref.Trans
		r.DepartureRunway = trimRW(ref.Runway)
	}
	if ref := fp.Procedure(navdb.Arrival); ref != nil {
		r.Arrival = ref.Proc.Ident
		r.ArrivalTransition = ref.Trans
	}
	if ref := fp.Procedure(navdb.Approach); ref != nil {
		if a, ok := ParseApproachName(ref.Proc.Name); ok {
			r.Approach = a
			r.DestinationRunway = a.Runway
		}
		if ref.Trans != navdb.VectorsOption {
			r.ApproachTransition = ref.Trans
		}
	}
	return r
}

// Key identifies a route by what the pilot sees, to recognise the unit's
// own plan coming back from the EFB.
func Key(r bridge.Route) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s|%s|%s.%s|%s.%s|%s.%s|", r.DepartureAirport.Ident, r.DestinationAirport.Ident,
		r.Departure, r.DepartureTransition, r.Arrival, r.ArrivalTransition, ApproachName(r.Approach), r.ApproachTransition)
	for _, g := range r.Legs {
		switch {
		case g.Name != "":
			b.WriteString(strings.ToUpper(g.Name))
		default:
			b.WriteString(g.Fix.Ident)
		}
		b.WriteByte(' ')
	}
	return b.String()
}
