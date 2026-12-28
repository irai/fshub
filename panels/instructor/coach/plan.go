package coach

import (
	"errors"
	"fmt"
	"strings"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// "Fly your plan" is a lesson the instructor makes from the flight plan in
// the cockpit, so the student needs no lesson file: whatever the student
// loads in a navigator (a departure, the en route waypoints, an arrival, an
// approach) is what the instructor holds them to. The procedures become
// plates; the en route part is the navigator's active leg and the level the
// student settles at. Nothing is asked of the student but the minimum of
// the approach, which the navigation data lacks.

// PlanLessonID is the id of the lesson made from the flight plan.
const PlanLessonID = "plan"

// The parts of a plan lesson, by id.
const (
	partDeparture = "departure"
	partEnroute   = "enroute"
	partArrival   = "arrival"
	partApproach  = "approach"
)

// planBankDeg is the bank the plan lesson allows: the instrument flight
// test's 30 degrees.
const planBankDeg = 30

// ErrNoPlan is returned when there is no flight plan to make a lesson of.
var ErrNoPlan = errors.New("no flight plan in the cockpit: load one in a navigator first")

// PlanLeg is the navigator's active leg, as the monitor reads it.
type PlanLeg struct {
	// Valid: the navigator is flying a leg of its plan or a direct-to.
	Valid bool
	// From and To are the leg's ends. HaveFrom is false for a direct-to
	// whose start the navigator did not say: its track is not checked.
	From, To       string
	FromPos, ToPos geo.LatLon
	HaveFrom       bool
	// Phase is the part of the plan the leg is on (PhaseDeparture, ...), or
	// "" when the plan alone does not tell. Last: the To is the plan's last
	// waypoint.
	Phase string
	Last  bool
}

// planPlate is the plate of a loaded procedure.
func planPlate(p nav.SharedProc) (Plate, bool) {
	kind := map[navdb.ProcKind]string{navdb.Departure: PlateDeparture, navdb.Arrival: PlateArrival, navdb.Approach: PlateApproach}[navdb.ProcKind(p.Kind)]
	if kind == "" || p.Airport == "" || p.Ident == "" {
		return Plate{}, false
	}
	pl := Plate{Airport: strings.ToUpper(p.Airport), Kind: kind, Name: p.Ident, Transition: p.Trans, Runway: p.Runway}
	if strings.EqualFold(pl.Transition, navdb.VectorsOption) {
		pl.Transition = "" // vectors to final: the final segments only
	}
	return pl, true
}

// planKey is what makes two plans the same lesson: the en route waypoints
// and the procedures, not the leg being flown.
func planKey(sp nav.SharedPlan) string {
	var b strings.Builder
	for _, w := range sp.Waypoints {
		fmt.Fprintf(&b, "%s/%.4f/%.4f;", w.Ident, w.Lat, w.Lon)
	}
	b.WriteString("|")
	for _, p := range sp.Procs {
		fmt.Fprintf(&b, "%d/%s/%s/%s/%s;", p.Kind, p.Airport, p.Ident, p.Trans, p.Runway)
	}
	return b.String()
}

// hasPlan reports whether sp has anything to fly: a direct-to alone is a
// plan of one leg.
func hasPlan(sp nav.SharedPlan) bool {
	return len(sp.Waypoints) > 0 || len(sp.Procs) > 0 || len(sp.Legs) > 1 || sp.Direct != nil
}

// PlanLesson makes the lesson of flight plan sp. minFt is the minimum of
// its approach (DA or MDA), or 0 when the student gave none. title names
// a plate in words ("YBTH RNAV 35" for the plan's "R35"); nil, or "" for a
// plate it does not know yet: the plate's String.
func PlanLesson(sp nav.SharedPlan, minFt float64, title func(Plate) string) (*Lesson, error) {
	if !hasPlan(sp) {
		return nil, ErrNoPlan
	}
	if minFt < 0 || minFt > 20000 {
		return nil, errors.New("the minimum is an altitude in feet")
	}
	l := &Lesson{ID: PlanLessonID, Title: "Fly your plan", Plates: map[string]Plate{}, Limits: Limits{BankMaxDeg: planBankDeg}}
	procs := map[string]Plate{}
	for _, p := range sp.Procs {
		if pl, ok := planPlate(p); ok {
			procs[pl.Kind] = pl
		}
	}
	var route []string
	plate := func(id, kind, what, do string) {
		pl, ok := procs[kind]
		if !ok {
			return
		}
		l.Plates[id] = pl
		name := pl.String()
		if title != nil {
			if t := title(pl); t != "" {
				name = t
			}
		}
		route = append(route, name)
		s := Step{ID: id, Title: what + ": " + name, Plate: id, Do: do}
		if kind == PlateApproach {
			s.MinAltFt = minFt
			if minFt > 0 {
				s.Do += fmt.Sprintf(" Your minimum is %s: don't go below it before the missed approach point.", feet(minFt))
			} else {
				s.Do += " You gave no minimum, so I check the plate's altitudes only."
			}
		}
		l.Parts = append(l.Parts, Part{ID: id, Title: what, Steps: []Step{s}})
	}
	plate(partDeparture, PlateDeparture, "Departure", "Fly the departure. I hold you to its track and the altitudes at its fixes.")
	// en route when the plan has en route waypoints, or nothing else
	if len(sp.Waypoints) > 0 || len(l.Parts) == 0 && len(procs) == 0 {
		var ids []string
		for _, w := range sp.Waypoints {
			ids = append(ids, w.Ident)
		}
		switch {
		case len(ids) > 0:
			route = append(route, strings.Join(ids, " "))
		case sp.Direct != nil:
			route = append(route, "direct "+sp.Direct.Ident)
		}
		l.Parts = append(l.Parts, Part{ID: partEnroute, Title: "En route", Steps: []Step{{ID: partEnroute, Title: "En route",
			FollowPlan: true, HoldLevel: true,
			Do: "Fly the flight plan. I hold you to the active leg, and to the level you settle at: climb or descend deliberately and I take the new level."}}})
	}
	plate(partArrival, PlateArrival, "Arrival", "Fly the arrival. I hold you to its track and its altitudes.")
	plate(partApproach, PlateApproach, "Approach", "Fly the approach. I hold you to its track, its altitudes and its descent path.")
	if len(l.Parts) == 0 {
		return nil, ErrNoPlan
	}
	l.Summary = strings.Join(route, ", then ")
	if err := l.check(); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrLesson, err)
	}
	return l, nil
}

// planLeg is the active leg of plan sp.
func planLeg(sp nav.SharedPlan) PlanLeg {
	legs := sp.Legs
	pos := func(w nav.SharedWaypoint) geo.LatLon { return geo.LatLon{Lat: w.Lat, Lon: w.Lon} }
	var leg PlanLeg
	idx := -1
	switch {
	case sp.OBS:
		return leg // the pilot set the course: no leg of the plan to hold
	case sp.InDirectHold || (sp.Direct == nil && holdAt(sp, sp.ActiveLeg)):
		return leg // holding at a waypoint: no straight leg to keep to
	case sp.Direct != nil:
		leg.Valid, leg.To, leg.ToPos = true, sp.Direct.Ident, pos(*sp.Direct)
		if sp.DirectFrom != nil {
			leg.HaveFrom, leg.From, leg.FromPos = true, "present position", geo.LatLon{Lat: sp.DirectFrom.Lat, Lon: sp.DirectFrom.Lon}
		}
		if i := sp.DirectAt - 1; i >= 0 && i < len(legs) && strings.EqualFold(legs[i].Ident, sp.Direct.Ident) {
			idx = i
		}
	case sp.ActiveLeg > 0 && sp.ActiveLeg < len(legs):
		idx = sp.ActiveLeg
		a, b := legs[idx-1], legs[idx]
		leg = PlanLeg{Valid: true, From: a.Ident, To: b.Ident, FromPos: pos(a), ToPos: pos(b), HaveFrom: true}
	default:
		return leg
	}
	if idx < 0 {
		leg.Phase = PhaseEnroute // a direct-to off the plan
		return leg
	}
	leg.Last = idx == len(legs)-1
	// the en route waypoints are in Legs in order, between the departure's
	// legs and the arrival's
	first, last, j := -1, -1, 0
	for i, w := range legs {
		if j < len(sp.Waypoints) && w == sp.Waypoints[j] {
			if first < 0 {
				first = i
			}
			last, j = i, j+1
		}
	}
	dep := hasProc(sp, navdb.Departure)
	term := hasProc(sp, navdb.Arrival) || hasProc(sp, navdb.Approach)
	switch {
	case first >= 0 && dep && idx < first:
		leg.Phase = PhaseDeparture
	case first >= 0 && term && idx > last:
		leg.Phase = PhaseTerminal
	case first >= 0:
		leg.Phase = PhaseEnroute
	case dep && term:
		leg.Phase = "" // all procedures: which one, only their fixes tell
	case dep:
		leg.Phase = PhaseDeparture
	case term:
		leg.Phase = PhaseTerminal
	default:
		leg.Phase = PhaseEnroute
	}
	return leg
}

// holdAt reports whether leg i of a plan is a hold the pilot put at a
// waypoint.
func holdAt(sp nav.SharedPlan, i int) bool {
	for _, l := range sp.UserLegs {
		if l.At-1 == i && l.ATK == 0 {
			return true
		}
	}
	return false
}

// The phases of a flight plan, by where its active leg is.
const (
	PhaseDeparture = "departure"
	PhaseEnroute   = "enroute"
	PhaseTerminal  = "terminal" // the arrival or the approach
)

func hasProc(sp nav.SharedPlan, k navdb.ProcKind) bool {
	for _, p := range sp.Procs {
		if navdb.ProcKind(p.Kind) == k {
			return true
		}
	}
	return false
}

// planStart is the part of plan lesson l to start in, for an aircraft on
// leg: the part the leg is on. fixes gives the fixes of a plate part, when
// the plate is known; it tells the departure from the arrival from the
// approach where the plan alone does not. The earlier plate wins unless the
// leg's To is a fix of the later one only: a leg to a point with no fix (a
// climb to an altitude) is on neither list.
func planStart(l *Lesson, leg PlanLeg, fixes func(part string) ([]string, bool)) int {
	find := func(id string) int {
		for i := range l.Parts {
			if l.Parts[i].ID == id {
				return i
			}
		}
		return -1
	}
	// on reports whether the leg's To is a fix of the part's plate; false
	// when the plate is not known
	on := func(part string) bool {
		if fixes == nil || find(part) < 0 {
			return false
		}
		fx, _ := fixes(part)
		for _, f := range fx {
			if strings.EqualFold(f, leg.To) {
				return true
			}
		}
		return false
	}
	// later reports whether the leg is on the later of two plates
	later := func(early, late string) bool { return on(late) && !on(early) }
	if !leg.Valid {
		return 0
	}
	first := func(ids ...string) int {
		for _, id := range ids {
			if i := find(id); i >= 0 {
				return i
			}
		}
		return 0
	}
	// the terminal area: the arrival until the leg is on the approach
	terminal := func() int {
		if later(partArrival, partApproach) {
			return first(partApproach)
		}
		return first(partArrival, partApproach)
	}
	switch leg.Phase {
	case PhaseDeparture:
		return first(partDeparture)
	case PhaseEnroute:
		return first(partEnroute)
	case PhaseTerminal:
		return terminal()
	}
	// all procedures: on the departure, or past it
	if later(partDeparture, partArrival) || later(partDeparture, partApproach) {
		return terminal()
	}
	return first(partDeparture)
}
