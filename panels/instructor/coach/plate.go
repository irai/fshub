package coach

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// Plate names a published procedure the lesson is flown on: an approach, a
// departure (SID) or an arrival (STAR). The lesson holds only the name. The
// panel fetches the procedure from the gateway, which has the simulator's
// navigation database, and the monitor holds the student to its track and
// its altitudes.
type Plate struct {
	Airport string `json:"airport"`
	// Kind is PlateApproach, PlateDeparture or PlateArrival.
	Kind string `json:"kind"`
	// Name is the procedure as a navigator lists it ("RNAV 35", "ILS 22L",
	// "MECKO1") or its ARINC ident ("R35"). Case and spaces do not matter.
	Name string `json:"name"`
	// Transition is the approach transition (the IAF), or the en route
	// transition of a departure or an arrival. Empty: an approach's final
	// segments only (vectors to final).
	Transition string `json:"transition,omitempty"`
	// Runway is the runway transition of a departure or an arrival, such
	// as "RW29C".
	Runway string `json:"runway,omitempty"`
}

// The kinds of plate.
const (
	PlateApproach  = "approach"
	PlateDeparture = "departure"
	PlateArrival   = "arrival"
)

// String is the plate as the instructor names it.
func (p Plate) String() string {
	s := strings.ToUpper(p.Airport) + " " + p.Name
	if p.Kind != PlateApproach {
		s += " " + p.Kind
	}
	// vectors to final is the final segments only: no transition to name
	if strings.EqualFold(p.Transition, navdb.VectorsOption) {
		p.Transition = ""
	}
	if p.Runway != "" {
		s += ", " + p.Runway
	}
	if p.Transition != "" {
		s += ", " + p.Transition + " transition"
	}
	return s
}

func (p Plate) check() error {
	switch {
	case p.Airport == "" || p.Name == "":
		return errors.New("a plate needs an airport and a name")
	case p.Kind != PlateApproach && p.Kind != PlateDeparture && p.Kind != PlateArrival:
		return fmt.Errorf("a plate's kind is %q; want approach, departure or arrival", p.Kind)
	}
	return nil
}

// PlateFix is one fix of a plate and what the plate says there.
type PlateFix struct {
	Ident string
	Pos   geo.LatLon
	// MinFt and MaxFt are the altitudes to cross the fix between; 0: none.
	MinFt, MaxFt float64
	// AngleDeg is the descent angle of the path into the fix (the final
	// approach), as a positive number; 0: none.
	AngleDeg float64
	FAF, MAP bool
	// Final: the fix is after the final approach fix.
	Final bool
	// Free: the way to this fix is not a straight line from the fix before
	// (an arc, a hold, a heading leg), so the track to it is not checked.
	Free bool
}

// PlateData is a plate as fetched: its fixes in the order flown. An
// approach ends at its missed approach point.
type PlateData struct {
	Title string
	// Name is the procedure's own name ("RNAV 35"), as said on the radio.
	Name    string
	Kind    string
	Fixes   []PlateFix
	Airport string
	ElevFt  float64 // the airport's elevation, or 0
	// MissedAltFt is the first altitude of an approach's missed approach
	// and MissedTo its last fix, for the approach brief; 0 and "": none.
	MissedAltFt float64
	MissedTo    string
	// base is the index in the whole plate of Fixes[0], when the plate was
	// cut to part of it (slice).
	base int
}

// PlateSource finds a plate. done is false while the plate is still being
// fetched: ask again. err says why there is no plate.
type PlateSource func(p Plate) (d *PlateData, done bool, err error)

// plateKey is a procedure name as compared: upper case, letters and digits.
func plateKey(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z':
			return r - 'a' + 'A'
		case (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9'):
			return r
		}
		return -1
	}, s)
}

// BuildPlate finds plate p among an airport's procedures and lays its
// fixes out.
func BuildPlate(ap *navdb.AirportProcs, p Plate) (*PlateData, error) {
	kind := map[string]navdb.ProcKind{PlateApproach: navdb.Approach, PlateDeparture: navdb.Departure, PlateArrival: navdb.Arrival}[p.Kind]
	var proc *navdb.Procedure
	var have []string
	for _, c := range ap.List(kind) {
		if plateKey(c.Name) == plateKey(p.Name) || plateKey(c.Ident) == plateKey(p.Name) {
			proc = c
			break
		}
		if len(have) < 12 {
			have = append(have, c.Name)
		}
	}
	if proc == nil {
		if len(have) == 0 {
			return nil, fmt.Errorf("%s has no %s procedures in the navigation data", strings.ToUpper(p.Airport), p.Kind)
		}
		return nil, fmt.Errorf("%s has no %s %q; it has %s", strings.ToUpper(p.Airport), p.Kind, p.Name, strings.Join(have, ", "))
	}
	named := func(want string, names []string, what string) error {
		if want == "" {
			return nil
		}
		for _, n := range names {
			if strings.EqualFold(n, want) {
				return nil
			}
		}
		return fmt.Errorf("%s has no %s %q; it has %s", proc.Name, what, want, strings.Join(names, ", "))
	}
	if err := named(p.Transition, proc.TransitionNames(), "transition"); err != nil {
		return nil, err
	}
	if err := named(p.Runway, proc.RunwayNames(), "runway"); err != nil {
		return nil, err
	}
	legs := proc.Legs(strings.ToUpper(p.Transition), strings.ToUpper(p.Runway))
	var missed []navdb.Leg
	if kind == navdb.Approach {
		mi := navdb.MissedIndex(legs)
		legs, missed = legs[:mi], legs[mi:]
	}
	// the title in the plate's own name when p gives its ident (a flight
	// plan's procedure); an author's spelling of the name is kept
	shown := p
	if plateKey(p.Name) != plateKey(proc.Name) && proc.Name != "" {
		shown.Name = proc.Name
	}
	d := &PlateData{Title: shown.String(), Name: proc.Name, Kind: p.Kind}
	if ap.Airport != nil {
		d.Airport = ap.Airport.Ident
		d.ElevFt = ap.Airport.ElevFt
	}
	for _, l := range missed {
		if d.MissedAltFt == 0 && l.Alt1 > 0 {
			d.MissedAltFt = l.Alt1
		}
		if l.Fix != nil {
			d.MissedTo = l.Fix.Ident
		}
	}
	free, final := false, false
	for i := range legs {
		l := &legs[i]
		switch {
		case l.Fix == nil:
			free = true // a heading or a course to an altitude: no line to hold
			continue
		case l.Type == "HM" || l.Type == "HA" || l.Type == "HF" || l.Type == "PI":
			free = true // a hold or a procedure turn at the fix before
			continue
		}
		f := PlateFix{Ident: l.Fix.Ident, Pos: l.Fix.Pos, AngleDeg: math.Abs(l.VertAngle), FAF: l.FAF(), MAP: l.MAP(), Final: final,
			Free: free || l.Type == "RF" || l.Type == "AF" || l.Type == "DF"}
		if l.Alt1 > 0 {
			switch l.AltDesc {
			case '+':
				f.MinFt = l.Alt1
			case '-':
				f.MaxFt = l.Alt1
			case 'B':
				f.MinFt, f.MaxFt = math.Min(l.Alt1, l.Alt2), math.Max(l.Alt1, l.Alt2)
				if l.Alt2 <= 0 {
					f.MinFt, f.MaxFt = l.Alt1, 0
				}
			case '@', ' ', 0:
				f.MinFt, f.MaxFt = l.Alt1, l.Alt1
			default:
				f.MinFt = l.Alt1 // a descriptor not known here: at least not below it
			}
		}
		if n := len(d.Fixes); n > 0 && d.Fixes[n-1].Ident == f.Ident {
			continue // the same fix twice: the end of one part and the start of the next
		}
		d.Fixes = append(d.Fixes, f)
		free, final = false, final || f.FAF
	}
	if len(d.Fixes) == 0 {
		return nil, fmt.Errorf("%s has no fixes to check", proc.Name)
	}
	d.Fixes[0].Free = true // nothing before it
	return d, nil
}

// slice cuts the plate to the fixes from..to (idents; "" is the end).
func (d *PlateData) slice(from, to string) (*PlateData, error) {
	a, b := 0, len(d.Fixes)-1
	find := func(id string) (int, error) {
		for i, f := range d.Fixes {
			if strings.EqualFold(f.Ident, id) {
				return i, nil
			}
		}
		return 0, fmt.Errorf("%s has no fix %s", d.Title, strings.ToUpper(id))
	}
	var err error
	if from != "" {
		if a, err = find(from); err != nil {
			return nil, err
		}
	}
	if to != "" {
		if b, err = find(to); err != nil {
			return nil, err
		}
	}
	if b < a {
		return nil, fmt.Errorf("%s: %s comes after %s", d.Title, strings.ToUpper(from), strings.ToUpper(to))
	}
	c := *d
	c.Fixes = append([]PlateFix{}, d.Fixes[a:b+1]...)
	c.Fixes[0].Free = true
	c.base = d.base + a
	return &c, nil
}

// pathInto is the descent path into fix i of the plate, when the plate has
// a descent angle there and an altitude to end it at: the fix's own, or at
// a missed approach point that has none, 50 ft over the airport (the usual
// height over the threshold). It caps at the altitude of the fix before.
func (d *PlateData) pathInto(i int) (Path, bool) {
	fx := d.Fixes
	if i <= 0 || i >= len(fx) || fx[i].AngleDeg <= 0 {
		return Path{}, false
	}
	end := fx[i].MinFt
	if end == 0 && fx[i].MAP && d.ElevFt > 0 {
		end = d.ElevFt + 50
	}
	if end <= 0 {
		return Path{}, false
	}
	p := Path{AngleDeg: fx[i].AngleDeg, ToAltFt: end, FromAltFt: fx[i-1].MinFt}
	if p.FromAltFt < end {
		p.FromAltFt = 0
	}
	return p, true
}

// Alt is the fix's altitudes in words, or "".
func (f PlateFix) Alt() string {
	s := ""
	switch {
	case f.MinFt > 0 && f.MaxFt == f.MinFt:
		s = "at " + feet(f.MinFt)
	case f.MinFt > 0 && f.MaxFt > 0:
		s = feet(f.MinFt) + " to " + feet(f.MaxFt)
	case f.MinFt > 0:
		s = "at or above " + feet(f.MinFt)
	case f.MaxFt > 0:
		s = "at or below " + feet(f.MaxFt)
	}
	return s
}

// plateNear is how close to a fix the aircraft is taken to be turning from
// one leg to the next: there it is on track when it is on either leg.
const plateNear = 1.5

// legCloser is how much closer the other leg of a turn must be for the
// aircraft to be held to it instead of the leg to the fix ahead (NM).
const legCloser = 0.01

// plateJoin is how far off a leg the aircraft may be and still be taken as
// flying it when the step begins.
const plateJoin = 2.0

// finalTrackNM is the track tolerance after the final approach fix, unless
// the step sets its own: the 0.3 NM of an RNP approach.
const finalTrackNM = 0.3

// plateRun is the plate of the current step and where the aircraft is on it.
type plateRun struct {
	d *PlateData
	// to is the index of the fix the aircraft is flying to; len(d.Fixes)
	// when it has passed the last one.
	to int
	// err is why there is no plate.
	err string
	// prof is the record of the flight on the whole plate, for the debrief,
	// and run the number of this step's pass over it.
	prof *Profile
	run  int
}

// done reports whether the aircraft has flown the plate to its end.
func (r *plateRun) done() bool { return r != nil && r.d != nil && r.to >= len(r.d.Fixes) }

// PlateState is the plate of the current step for the page: its fixes, the
// one the aircraft is flying to, or why there is no plate.
func (m *Monitor) PlateState() (d *PlateData, to int, note string) {
	if m.plate == nil {
		return nil, 0, ""
	}
	if m.plate.d == nil {
		if m.plate.err != "" {
			return nil, 0, m.plate.err
		}
		return nil, 0, "Fetching the plate from the gateway."
	}
	return m.plate.d, m.plate.to, ""
}

// loadPlate gets the step's plate, asking again each tick while the
// gateway is still fetching it. It tells the student once when there is no
// plate.
func (m *Monitor) loadPlate(now time.Time, st State, s *Step) []Event {
	if m.plate == nil {
		m.plate = &plateRun{}
	}
	r := m.plate
	if r.d != nil {
		return nil
	}
	ref := m.L.Plates[s.Plate]
	var d *PlateData
	done, err := true, errors.New("this host has no procedure data")
	if m.Plates != nil {
		d, done, err = m.Plates(ref)
	}
	if !done {
		return nil
	}
	whole := d
	if err == nil {
		d, err = d.slice(s.PlateFrom, s.PlateTo)
	}
	if err != nil {
		r.err = err.Error()
		if m.plateSaid[s.Plate] {
			return nil
		}
		m.plateSaid[s.Plate] = true
		return []Event{{At: now, Who: WhoInstructor, Text: "I can't check you against the plate " + ref.String() + ": " + r.err + "."}}
	}
	r.d, r.err = d, ""
	r.prof, r.run = m.profileFor(s.Plate, whole)
	// where the aircraft is on it: on the last leg it is abeam and close
	// to, else joining at the first fix
	r.to = 0
	for i := 1; i < len(d.Fixes); i++ {
		a, b := d.Fixes[i-1].Pos, d.Fixes[i].Pos
		if along := geo.AlongTrack(a, b, st.Pos); along >= 0 && along <= geo.Distance(a, b) && math.Abs(geo.CrossTrack(a, b, st.Pos)) <= plateJoin {
			r.to = i
		}
	}
	return nil
}

// plateCheck is what the plate asks of the aircraft now.
type plateCheck struct {
	// track: the leg to hold, when ok.
	trackOK  bool
	from, to PlateFix
	xtk      float64
	limit    float64
	// floor is the altitude not to be below, until the fix floorTo; 0: none.
	floor   float64
	floorTo string
	// path is the descent path into the fix pathTo, when pathOK. That is
	// the fix the aircraft is flying to, which near a fix may not be the
	// `to` of the leg it is held to.
	pathOK bool
	path   Path
	pathTo PlateFix
}

// flyPlate moves the aircraft along the plate and returns what the plate
// asks of it now, with a line for each fix crossed outside its altitudes.
func (m *Monitor) flyPlate(now time.Time, st State, s *Step, sc *StepScore) (c plateCheck, out []Event) {
	r := m.plate
	if r == nil || r.d == nil {
		return c, nil
	}
	fx := r.d.Fixes
	tol := m.L.Tolerances
	// sequence: past the fix it was flying to
	for r.to < len(fx) {
		f := fx[r.to]
		passed := geo.Distance(st.Pos, f.Pos) <= 0.3
		if r.to > 0 {
			a := fx[r.to-1].Pos
			passed = passed || geo.AlongTrack(a, f.Pos, st.Pos) >= geo.Distance(a, f.Pos)
		} else if len(fx) > 1 {
			// joining: on the first leg, or at the first fix
			b := fx[1].Pos
			along := geo.AlongTrack(f.Pos, b, st.Pos)
			passed = passed || (along >= 0 && along <= geo.Distance(f.Pos, b) && math.Abs(geo.CrossTrack(f.Pos, b, st.Pos)) <= plateJoin)
		}
		if !passed {
			break
		}
		// the altitude at the fix; not at the missed approach point, which
		// is crossed at the minimum, not at the plate's threshold height
		if !f.MAP {
			low := f.MinFt > 0 && st.AltFt < f.MinFt-tol.AltFt
			high := f.MaxFt > 0 && st.AltFt > f.MaxFt+tol.AltFt
			if (low && r.d.Kind != PlateDeparture) || high {
				m.Raised[KindCrossing]++
				sc.Count[KindCrossing]++
				out = append(out, Event{At: now, Who: WhoInstructor, Kind: KindCrossing,
					Text: fmt.Sprintf("You crossed %s at %s. The plate has it %s.", f.Ident, feet(roundTo(st.AltFt, 10)), f.Alt())})
			}
		}
		r.to++
	}
	if r.to >= len(fx) {
		return c, out
	}
	to := fx[r.to]

	// the track: the leg to the fix, or near a fix either leg of the turn
	if r.to > 0 && !to.Free {
		from := fx[r.to-1]
		c.trackOK, c.from, c.to = true, from, to
		c.xtk = geo.CrossTrack(from.Pos, to.Pos, st.Pos)
		// the other leg only when it is clearly closer: on a straight-in
		// the two are one line, and rounding must not pick the tolerance
		other := func(a, b PlateFix) {
			if x := geo.CrossTrack(a.Pos, b.Pos, st.Pos); !b.Free && math.Abs(x) < math.Abs(c.xtk)-legCloser {
				c.xtk, c.from, c.to = x, a, b
			}
		}
		if r.to+1 < len(fx) && geo.Distance(st.Pos, to.Pos) < plateNear {
			other(to, fx[r.to+1])
		}
		if r.to > 1 && geo.Distance(st.Pos, from.Pos) < plateNear {
			other(fx[r.to-2], from)
		}
		switch {
		case s.TrackNM > 0:
			c.limit = s.TrackNM
		case c.to.Final:
			c.limit = math.Min(finalTrackNM, tol.TrackNM)
		default:
			c.limit = tol.TrackNM
		}
	}

	// going down (an approach, an arrival): not below the altitude of the
	// next fix that has one, and on the path of the final approach
	if r.d.Kind != PlateDeparture {
		for _, f := range fx[r.to:] {
			if f.MinFt > 0 {
				c.floor, c.floorTo = f.MinFt, f.Ident
				break
			}
		}
		if p, ok := r.d.pathInto(r.to); ok {
			c.pathOK, c.path, c.pathTo = true, p, to
			// on the path the aircraft is below the fix before but never
			// below the path's end
			c.floor, c.floorTo = 0, ""
		}
	}
	return c, out
}
