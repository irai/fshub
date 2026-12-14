package aiinstructor

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// Progress follows a "Fly your plan" flight leg by leg, for the student to
// see where they are and what comes next: the phase of flight, each leg of
// the plan with what it asks and how it was flown, and the next fix with
// what to do there. It also speaks, but only at decision points:
//
//   - a brief before the departure and before the approach;
//   - the top of descent;
//   - "get ready" about a minute before a fix where there is something to
//     do, as the 5Ts: turn, time, twist, throttle, talk. A fix on a straight
//     leg with nothing to change gets no prompt;
//   - "good" at a fix crossed within its altitudes. A fix crossed outside
//     them is the monitor's finding, not said twice.
//
// It decides from the navigator's plan and the aircraft; it writes nothing
// and holds the student to nothing: the checks are the monitor's. It is
// not safe for concurrent use; the panel holds its mutex.
type Progress struct {
	sig    string
	legs   []progLeg // the plan's Legs; legs[0] is where the plan starts
	active int       // index in legs of the active TO, or -1
	direct *progLeg  // a direct-to off the plan, or nil
	// dirFrom is where a direct-to a waypoint of the plan started: the
	// start of the active leg in place of the waypoint before it
	dirFrom *geo.LatLon
	plates  map[string]*PlateData
	phases  []string
	phase   int
	minFt   float64
	tolFt   float64

	airborne   bool
	groundAlt  float64
	haveGround bool
	descSince  time.Time

	briefed  map[string]bool
	readied  map[int]bool
	raisedAt int // findings raised when the active leg began
	todSaid  bool
	missed   bool // a leg of the missed approach has been flown
	ts       []T  // the 5Ts of the next fix, for the page
}

// progLeg is one waypoint of the plan and the leg into it.
type progLeg struct {
	Ident string
	Pos   geo.LatLon
	Group string    // groupDeparture, ...
	Fix   *PlateFix // what the plate says at the fix, or nil
	// how it was flown: crossed is the altitude at the fix, ok whether it
	// was within its altitudes, findings the corrections on the leg
	done     bool
	crossed  float64
	ok       bool
	findings int
}

// The groups of legs, by the part of the plan they are in.
const (
	groupDeparture = "departure"
	groupEnroute   = "enroute"
	groupArrival   = "arrival"
	groupApproach  = "approach"
	groupMissed    = "missed"
)

// The phases of flight, as the page shows them.
const (
	PhTaxi      = "Taxi"
	PhTakeoff   = "Takeoff"
	PhDeparture = "Departure"
	PhEnroute   = "En route"
	PhDescent   = "Descent"
	PhArrival   = "Arrival"
	PhApproach  = "Approach"
	PhLanding   = "Landing"
	PhMissed    = "Missed approach"
)

// Timings of the prompts.
const (
	// readySec: "get ready" this long before a fix.
	readySec = 75.0
	// briefSec: the approach brief this long before the approach begins.
	briefSec = 150.0
	// todLeadSec: the top of descent is called this long before it.
	todLeadSec = 60.0
	// turnDeg: a course change smaller than this needs no turn prompt.
	turnDeg = 15.0
	// takeoffKt: faster than this on the ground is the takeoff roll.
	takeoffKt = 40.0
	// pathDeg is the descent planned from the top of descent: 3 degrees.
	pathDeg = 3.0
)

// T is one of the 5Ts at the next fix: On when there is something to do.
type T struct {
	Name string `json:"name"`
	On   bool   `json:"on"`
	Text string `json:"text"`
}

// NewProgress starts following a plan. minFt is the approach's minimum,
// or 0; tolFt the altitude tolerance a fix is crossed within.
func NewProgress(minFt, tolFt float64) *Progress {
	return &Progress{active: -1, minFt: minFt, tolFt: tolFt, briefed: map[string]bool{}, readied: map[int]bool{}}
}

// Update follows the flight one tick: the plan sp and its plates by group
// (groupDeparture, groupArrival, groupApproach; missing ones are not known
// yet), the aircraft st, and raised, the findings raised in the run so
// far. It returns what the instructor says.
func (p *Progress) Update(now time.Time, sp nav.SharedPlan, plates map[string]*PlateData, st State, raised int) []Event {
	p.plates = plates
	if sig := planKey(sp) + fmt.Sprint(len(sp.Legs)); sig != p.sig {
		p.sig, p.active, p.readied, p.todSaid = sig, -1, map[int]bool{}, false
		p.legs = nil
		for _, w := range sp.Legs {
			p.legs = append(p.legs, progLeg{Ident: strings.ToUpper(w.Ident), Pos: geo.LatLon{Lat: w.Lat, Lon: w.Lon}})
		}
	}
	p.group(sp)
	if !st.Valid {
		return nil
	}
	var out []Event
	say := func(text string) { out = append(out, Event{At: now, Who: WhoInstructor, Text: text}) }

	// the active leg, and the fixes passed since the last tick
	act := activeIndex(sp, len(p.legs))
	p.direct, p.dirFrom = nil, nil
	if sp.Direct != nil && act >= 0 && sp.DirectFrom != nil {
		p.dirFrom = &geo.LatLon{Lat: sp.DirectFrom.Lat, Lon: sp.DirectFrom.Lon}
	}
	if sp.Direct != nil && act < 0 {
		p.direct = &progLeg{Ident: strings.ToUpper(sp.Direct.Ident), Pos: geo.LatLon{Lat: sp.Direct.Lat, Lon: sp.Direct.Lon}, Group: groupEnroute}
	}
	if act > p.active && p.active >= 1 {
		for k := p.active; k < act; k++ {
			l := &p.legs[k]
			l.done, l.crossed, l.findings = true, st.AltFt, raised-p.raisedAt
			l.ok = l.Fix == nil || withinFix(l.Fix, st.AltFt, p.tolFt)
			p.raisedAt = raised
			if k == act-1 && l.Fix != nil && !l.Fix.MAP && (l.Fix.MinFt > 0 || l.Fix.MaxFt > 0) && l.ok {
				say(fmt.Sprintf("%s at %s. Good.", l.Ident, feet(roundTo(st.AltFt, 10))))
			}
		}
	}
	if act != p.active {
		if act < p.active {
			p.raisedAt = raised // went back: a new attempt at the leg
		}
		p.active = act
	}

	p.updatePhase(now, st)

	// the briefs
	if d := p.plates[groupDeparture]; d != nil && !p.briefed[groupDeparture] {
		p.briefed[groupDeparture] = true // late is too late: only before the takeoff
		if p.phase <= p.index(PhTakeoff) {
			say(p.departureBrief(d))
		}
	}
	if d := p.plates[groupApproach]; d != nil && !p.briefed[groupApproach] && st.GSKt > 30 {
		if t, ok := p.secondsTo(groupApproach, st); ok && t <= briefSec {
			p.briefed[groupApproach] = true
			say(p.approachBrief(d))
		}
	}
	out = append(out, p.topOfDescent(now, st)...)

	// the next fix: get ready, once, when there is something to do
	p.ts = nil
	if p.active >= 1 && p.active < len(p.legs) {
		p.ts = p.fiveTs(p.active, st)
		if t, ok := p.secondsToFix(st); ok && t <= readySec && !p.readied[p.active] {
			p.readied[p.active] = true
			var lit []string
			for _, x := range p.ts {
				if x.On {
					lit = append(lit, x.Text)
				}
			}
			if len(lit) > 0 {
				say(p.legs[p.active].Ident + " coming up. " + strings.Join(lit, ". ") + ".")
			}
		}
	}
	return out
}

// withinFix reports whether alt is within a fix's altitudes, give or take
// tol.
func withinFix(f *PlateFix, alt, tol float64) bool {
	return (f.MinFt == 0 || alt >= f.MinFt-tol) && (f.MaxFt == 0 || alt <= f.MaxFt+tol)
}

// activeIndex is the index in a plan's Legs of the waypoint the navigator
// flies to, or -1 (none, or a direct-to off the plan).
func activeIndex(sp nav.SharedPlan, n int) int {
	switch {
	case sp.OBS:
		return -1
	case sp.Direct != nil:
		if i := sp.DirectAt - 1; i >= 0 && i < n && i < len(sp.Legs) && strings.EqualFold(sp.Legs[i].Ident, sp.Direct.Ident) {
			return i
		}
		return -1
	case sp.ActiveLeg > 0 && sp.ActiveLeg < n:
		return sp.ActiveLeg
	}
	return -1
}

// group sorts the legs into the parts of the plan and gives each the
// plate's altitudes at its fix. The plates may come later than the plan,
// so it is done each tick.
func (p *Progress) group(sp nav.SharedPlan) {
	fixes := func(g string) map[string]*PlateFix {
		d := p.plates[g]
		if d == nil {
			return nil
		}
		m := map[string]*PlateFix{}
		for i := range d.Fixes {
			m[d.Fixes[i].Ident] = &d.Fixes[i]
		}
		return m
	}
	dep, arr, app := fixes(groupDeparture), fixes(groupArrival), fixes(groupApproach)
	hasDep, hasArr, hasApp := hasProc(sp, navdb.Departure), hasProc(sp, navdb.Arrival), hasProc(sp, navdb.Approach)
	first, last, j := -1, -1, 0
	for i, l := range p.legs {
		if j < len(sp.Waypoints) && strings.EqualFold(l.Ident, sp.Waypoints[j].Ident) &&
			geo.Distance(l.Pos, geo.LatLon{Lat: sp.Waypoints[j].Lat, Lon: sp.Waypoints[j].Lon}) < 0.1 {
			if first < 0 {
				first = i
			}
			last, j = i, j+1
		}
	}
	inT := func(id string) bool { return app[id] != nil || arr[id] != nil }
	g := groupDeparture
	if !hasDep {
		g = groupEnroute
		if first < 0 && (hasArr || hasApp) {
			g = groupArrival
		}
	}
	for i := range p.legs {
		l := &p.legs[i]
		id := l.Ident
		switch {
		case first >= 0 && i >= first && i <= last:
			g = groupEnroute
		case first >= 0 && i > last && (g == groupEnroute || g == groupDeparture):
			g = groupArrival
		case first < 0 && g == groupDeparture && dep[id] == nil && inT(id):
			g = groupArrival
		}
		// the terminal area: the arrival until the approach's own fixes
		if g == groupArrival && (!hasArr || app[id] != nil && arr[id] == nil) && hasApp {
			g = groupApproach
		}
		if g == groupArrival && !hasArr && !hasApp {
			g = groupEnroute
		}
		l.Group = g
		switch g {
		case groupDeparture:
			l.Fix = dep[id]
		case groupArrival:
			l.Fix = arr[id]
		case groupApproach:
			l.Fix = app[id]
			if l.Fix != nil && l.Fix.MAP {
				g = groupMissed // the legs after the missed approach point
			}
		default:
			l.Fix = nil
		}
	}
}

// updatePhase moves the phase of flight on. It goes back only for a missed
// approach after a landing was expected.
func (p *Progress) updatePhase(now time.Time, st State) {
	p.phases = p.phaseList()
	on := st.IASKt < takeoffKt && math.Abs(st.VSFPM) < 300
	if on && !p.airborne {
		p.groundAlt, p.haveGround = st.AltFt, true
	}
	if !p.airborne && st.IASKt >= takeoffKt && (!p.haveGround || st.AltFt > p.groundAlt+200 || st.VSFPM > 300) {
		p.airborne = true
	}
	if !p.airborne && !p.haveGround && st.IASKt >= takeoffKt {
		p.airborne = true // started in the air
	}
	want := PhTaxi
	g := ""
	if p.active >= 1 && p.active < len(p.legs) {
		g = p.legs[p.active].Group
	} else if p.direct != nil {
		g = groupEnroute
	}
	switch {
	case !p.airborne && st.IASKt < takeoffKt:
		want = PhTaxi
	case !p.airborne || p.haveGround && st.AltFt < p.groundAlt+400 && p.phase <= p.index(PhTakeoff):
		want = PhTakeoff
	case p.airborne && on:
		want = PhLanding
	case g == groupMissed:
		want, p.missed = PhMissed, true
		p.phases = p.phaseList()
	case g == groupApproach:
		want = PhApproach
	case g == groupArrival:
		want = PhArrival
	case g == groupDeparture:
		want = PhDeparture
	default:
		want = PhEnroute
		// descending for a while in the en route part: the descent
		if st.VSFPM < -300 {
			if p.descSince.IsZero() {
				p.descSince = now
			}
			if now.Sub(p.descSince) >= 20*time.Second && p.hasTerminal() {
				want = PhDescent
			}
		} else {
			p.descSince = time.Time{}
		}
		if p.phase == p.index(PhDescent) {
			want = PhDescent // a level-off in the descent is still the descent
		}
	}
	if i := p.index(want); i > p.phase || want == PhMissed {
		p.phase = i
	}
}

func (p *Progress) hasTerminal() bool {
	for _, l := range p.legs {
		if l.Group == groupArrival || l.Group == groupApproach {
			return true
		}
	}
	return false
}

// phaseList is the phases of this plan's flight, in order.
func (p *Progress) phaseList() []string {
	has := map[string]bool{}
	for _, l := range p.legs {
		has[l.Group] = true
	}
	if p.direct != nil {
		has[groupEnroute] = true
	}
	out := []string{PhTaxi, PhTakeoff}
	if has[groupDeparture] {
		out = append(out, PhDeparture)
	}
	if has[groupEnroute] || len(p.legs) == 0 {
		out = append(out, PhEnroute)
	}
	if has[groupArrival] || has[groupApproach] {
		out = append(out, PhDescent)
	}
	if has[groupArrival] {
		out = append(out, PhArrival)
	}
	if has[groupApproach] {
		out = append(out, PhApproach)
	}
	if p.missed {
		return append(out, PhMissed)
	}
	return append(out, PhLanding)
}

// index is a phase's place in the list; a phase the plan lacks takes the
// place of the next one it has.
func (p *Progress) index(ph string) int {
	order := []string{PhTaxi, PhTakeoff, PhDeparture, PhEnroute, PhDescent, PhArrival, PhApproach, PhLanding, PhMissed}
	rank := map[string]int{}
	for i, o := range order {
		rank[o] = i
	}
	if ph == PhMissed || ph == PhLanding {
		return len(p.phases) - 1
	}
	for i, x := range p.phases {
		if rank[x] >= rank[ph] {
			return i
		}
	}
	return len(p.phases) - 1
}

// Phase is the current phase of flight.
func (p *Progress) Phase() string {
	if p.phase < len(p.phases) {
		return p.phases[p.phase]
	}
	return PhTaxi
}

// distToFix is the distance to the active leg's fix: the navigator's, or
// the straight line.
func (p *Progress) distToFix(st State) float64 {
	l := p.legs[p.active]
	if st.Nav.Valid && strings.EqualFold(st.Nav.To, l.Ident) && st.Nav.DisNM > 0 {
		return st.Nav.DisNM
	}
	return geo.Distance(st.Pos, l.Pos)
}

// secondsToFix is the time to the active leg's fix at the ground speed.
func (p *Progress) secondsToFix(st State) (float64, bool) {
	if p.active < 1 || p.active >= len(p.legs) || st.GSKt < 30 {
		return 0, false
	}
	return p.distToFix(st) / st.GSKt * 3600, true
}

// routeTo is the distance along the plan to the first leg of group g (to
// its first fix), from the aircraft on the active leg. ok is false when the
// group is behind or not in the plan.
func (p *Progress) routeTo(g string, st State) (float64, int, bool) {
	if p.active < 1 || p.active >= len(p.legs) {
		return 0, 0, false
	}
	d := p.distToFix(st)
	if p.legs[p.active].Group == g {
		if p.active > 1 && p.legs[p.active-1].Group == g {
			return 0, p.active, true // in it already
		}
		return d, p.active, true // on the leg to its first fix
	}
	for i := p.active; i < len(p.legs); i++ {
		if p.legs[i].Group == g {
			return d, i, true
		}
		if i+1 < len(p.legs) {
			d += geo.Distance(p.legs[i].Pos, p.legs[i+1].Pos)
		}
	}
	return 0, 0, false
}

// secondsTo is the time to the start of group g.
func (p *Progress) secondsTo(g string, st State) (float64, bool) {
	d, _, ok := p.routeTo(g, st)
	if !ok || st.GSKt < 30 {
		return 0, false
	}
	return d / st.GSKt * 3600, true
}

// from is where the leg into legs[i] starts: the waypoint before it, or
// where a direct-to it started.
func (p *Progress) from(i int) geo.LatLon {
	if i == p.active && p.dirFrom != nil {
		return *p.dirFrom
	}
	return p.legs[i-1].Pos
}

// course is the magnetic course of the leg into legs[i].
func (p *Progress) course(i int, magVar float64) (float64, bool) {
	if i < 1 || i >= len(p.legs) || geo.Distance(p.from(i), p.legs[i].Pos) < 0.2 {
		return 0, false
	}
	return geo.Norm360(geo.Bearing(p.from(i), p.legs[i].Pos) - magVar), true
}

// fpmFor is the rate of descent of a path of deg degrees at gs knots.
func fpmFor(deg, gs float64) float64 {
	return roundTo(gs*ftPerNM/60*math.Tan(deg*math.Pi/180), 50)
}

// fiveTs are the 5Ts at fix i, the end of the active leg, for the leg
// after it. A T is lit only when the change at the fix asks for it.
func (p *Progress) fiveTs(i int, st State) []T {
	l := p.legs[i]
	var next *progLeg
	if i+1 < len(p.legs) {
		next = &p.legs[i+1]
	}
	turn, tm, twist, thr, talk := T{Name: "Turn"}, T{Name: "Time"}, T{Name: "Twist"}, T{Name: "Throttle"}, T{Name: "Talk"}
	faf, mapt := l.Fix != nil && l.Fix.FAF, l.Fix != nil && l.Fix.MAP
	app := p.plates[groupApproach]
	appName := "the approach"
	if app != nil && app.Name != "" {
		appName = app.Name
	}

	// turn: the course of the next leg
	if a, ok := p.course(i, st.MagVar); ok && next != nil {
		if b, ok := p.course(i+1, st.MagVar); ok {
			d := math.Mod(b-a+540, 360) - 180
			if math.Abs(d) >= turnDeg {
				side := "right"
				if d < 0 {
					side = "left"
				}
				turn.On, turn.Text = true, fmt.Sprintf("Turn %s to %03.0f", side, hdg360(b))
				if mapt {
					turn.Text = "If you go around: t" + turn.Text[1:]
				}
			}
		}
	}
	if !turn.On {
		turn.Text = "None: straight on"
	}

	// time, twist and talk: where the plan changes
	// the approach's first fix: the approach begins there
	enter := l.Group == groupApproach && p.legs[i-1].Group != groupApproach
	switch {
	case mapt:
		twist.On, twist.Text = true, "If you go around, start the missed approach on the navigator"
		talk.On, talk.Text = true, `If you go around: "Going around"`
	case faf:
		twist.On, twist.Text = true, "Check the CDI is at approach scale and the approach mode"
		talk.On, talk.Text = true, fmt.Sprintf(`"Final, %s"`, appName)
		if next != nil && (next.Fix == nil || next.Fix.AngleDeg == 0) {
			tm.On, tm.Text = true, "Note the time: no descent path to follow"
		}
	case enter:
		twist.On, twist.Text = true, "Check the approach is loaded and the CDI goes to terminal scale"
		talk.On, talk.Text = true, "Tell ATC you are starting "+appName
	case next != nil && l.Group == groupDeparture && next.Group != groupDeparture:
		talk.On, talk.Text = true, "The departure ends here: report your level to ATC"
	}
	if !tm.On {
		tm.Text = "Not needed"
	}
	if !twist.On {
		twist.Text = "No change"
	}
	if !talk.On {
		talk.Text = "No call"
	}

	// throttle: the altitude the next fix asks for, or the missed approach
	switch {
	case mapt && app != nil && app.MissedAltFt > 0:
		thr.On, thr.Text = true, "If you go around: full power, climb to "+feet(app.MissedAltFt)
	case faf && next != nil && next.Fix != nil && next.Fix.AngleDeg > 0 && st.GSKt > 30:
		// the path starts at the final approach fix
		thr.On, thr.Text = true, fmt.Sprintf("Power back for about %.0f ft/min down the %.1f° path", fpmFor(next.Fix.AngleDeg, st.GSKt), next.Fix.AngleDeg)
	case next != nil && next.Fix != nil:
		f := next.Fix
		target, verb := 0.0, ""
		switch {
		case f.MinFt > 0 && st.AltFt < f.MinFt-200:
			target, verb = f.MinFt, "Climb"
		case f.MaxFt > 0 && st.AltFt > f.MaxFt+200:
			target, verb = f.MaxFt, "Descend"
		}
		if verb != "" {
			thr.On = true
			thr.Text = fmt.Sprintf("%s to %s by %s", verb, feet(target), next.Ident)
			if dist := geo.Distance(l.Pos, next.Pos); st.GSKt > 30 && dist > 0.5 {
				thr.Text += fmt.Sprintf(": about %.0f ft/min", roundTo(math.Abs(target-st.AltFt)/(dist/st.GSKt*60), 50))
			}
		}
	}
	if !thr.On {
		thr.Text = "No change"
	}
	return []T{turn, tm, twist, thr, talk}
}

// departureBrief is said before the takeoff.
func (p *Progress) departureBrief(d *PlateData) string {
	s := "Departure brief: " + d.Title + "."
	for _, f := range d.Fixes {
		if a := f.Alt(); a != "" {
			s += fmt.Sprintf(" First altitude: %s %s.", f.Ident, a)
			break
		}
	}
	return s + " Bank no more than 30 degrees."
}

// approachBrief is said a couple of minutes before the approach.
func (p *Progress) approachBrief(d *PlateData) string {
	s := "Approach brief: " + d.Title + "."
	for _, f := range d.Fixes {
		if f.FAF {
			s += " Final approach fix " + f.Ident
			if a := f.Alt(); a != "" {
				s += " " + a
			}
			s += "."
		}
	}
	if p.minFt > 0 {
		s += " Minimum " + feet(p.minFt) + "."
	} else {
		s += " Set your minimum: it is not in the navigation data."
	}
	if d.MissedAltFt > 0 {
		s += " Missed approach: climb to " + feet(d.MissedAltFt)
		if d.MissedTo != "" {
			s += ", to " + d.MissedTo
		}
		s += "."
	}
	return s
}

// topOfDescent calls the descent for the first altitude of the arrival or
// the approach: a 3 degree path back from it, a minute before.
func (p *Progress) topOfDescent(now time.Time, st State) []Event {
	// en route, or on the leg into the first fix of the arrival or the
	// approach
	into := p.active >= 1 && p.active < len(p.legs) && p.legs[p.active].Group != p.legs[p.active-1].Group &&
		(p.legs[p.active].Group == groupArrival || p.legs[p.active].Group == groupApproach)
	if p.todSaid || st.GSKt < 30 || p.Phase() != PhEnroute && !into {
		return nil
	}
	for _, g := range []string{groupArrival, groupApproach} {
		d, i, ok := p.routeTo(g, st)
		if !ok {
			continue
		}
		// the first fix there with an altitude
		for k := i; k < len(p.legs) && p.legs[k].Group == g; k++ {
			f := p.legs[k].Fix
			if f == nil || f.MinFt == 0 && f.MaxFt == 0 {
				if k+1 < len(p.legs) {
					d += geo.Distance(p.legs[k].Pos, p.legs[k+1].Pos)
				}
				continue
			}
			target := f.MaxFt
			if target == 0 {
				target = f.MinFt
			}
			need := st.AltFt - target
			if need < 1000 {
				return nil
			}
			tod := need / (ftPerNM * math.Tan(pathDeg*math.Pi/180))
			lead := st.GSKt / 3600 * todLeadSec
			rate := fpmFor(pathDeg, st.GSKt)
			switch {
			case d-tod < 0:
				p.todSaid = true
				return []Event{{At: now, Who: WhoInstructor, Text: fmt.Sprintf("You are past the top of descent for %s at %s. Descend now, about %.0f ft/min.", p.legs[k].Ident, feet(target), rate*1.3)}}
			case d-tod <= lead:
				p.todSaid = true
				return []Event{{At: now, Who: WhoInstructor, Text: fmt.Sprintf("Top of descent in about a minute: descend to %s by %s, about %.0f ft/min.", feet(target), p.legs[k].Ident, rate)}}
			}
			return nil
		}
		return nil
	}
	return nil
}

// FlightView is the flight's progress for the page.
type FlightView struct {
	Phases []PhaseView `json:"phases"`
	Groups []GroupView `json:"groups"`
	Next   *NextView   `json:"next,omitempty"`
	// Now is the aircraft against the active leg, in words.
	Now string `json:"now,omitempty"`
}

// PhaseView is one phase of flight: "done", "now" or "next".
type PhaseView struct {
	Name  string `json:"name"`
	State string `json:"state"`
}

// GroupView is a part of the plan and its legs.
type GroupView struct {
	Title string    `json:"title"`
	State string    `json:"state"` // "done", "now", "next"
	Legs  []LegView `json:"legs"`
}

// LegView is one leg: the fix it goes to, its course and length, what the
// plate asks at the fix, and how it was flown or how far along it is.
type LegView struct {
	Ident      string  `json:"ident"`
	Role       string  `json:"role,omitempty"`
	Course     float64 `json:"course,omitempty"`
	DistNM     float64 `json:"distNM,omitempty"`
	Constraint string  `json:"constraint,omitempty"`
	State      string  `json:"state"` // "done", "now", "next"
	Result     string  `json:"result,omitempty"`
	Good       bool    `json:"good,omitempty"`
	// for the active leg: the share flown (0 to 1), the distance and the
	// seconds to go
	Progress float64 `json:"progress,omitempty"`
	ToGoNM   float64 `json:"toGoNM,omitempty"`
	ToGoSec  float64 `json:"toGoSec,omitempty"`
}

// NextView is the next fix and what to do there.
type NextView struct {
	Ident  string  `json:"ident"`
	Title  string  `json:"title"`
	ToGoNM float64 `json:"toGoNM"`
	// ToGoSec is 0 when the ground speed is not known.
	ToGoSec float64 `json:"toGoSec,omitempty"`
	Ts      []T     `json:"ts"`
	// Ready: close enough to the fix to get ready for it.
	Ready bool `json:"ready,omitempty"`
}

// role is what a fix is, in words.
func (p *Progress) role(i int) string {
	l := p.legs[i]
	switch {
	case l.Fix != nil && l.Fix.FAF:
		return "Final approach fix"
	case l.Fix != nil && l.Fix.MAP:
		return "Missed approach point"
	case l.Group == groupMissed:
		return ""
	case i == len(p.legs)-1:
		return "Destination"
	case l.Group == groupApproach && (i == 0 || p.legs[i-1].Group != groupApproach):
		return "Start of the approach"
	case l.Group == groupDeparture && i+1 < len(p.legs) && p.legs[i+1].Group != groupDeparture:
		return "End of the departure"
	}
	return ""
}

// View is the flight's progress for the page.
func (p *Progress) View(st State) FlightView {
	var v FlightView
	for i, ph := range p.phases {
		s := "next"
		switch {
		case i < p.phase:
			s = "done"
		case i == p.phase:
			s = "now"
		}
		v.Phases = append(v.Phases, PhaseView{Name: ph, State: s})
	}
	titles := map[string]string{groupDeparture: "Departure", groupEnroute: "En route", groupArrival: "Arrival", groupApproach: "Approach", groupMissed: "Missed approach"}
	for g, d := range p.plates {
		if d != nil {
			titles[g] += ": " + d.Title
		}
	}
	add := func(group string, lv LegView) {
		n := len(v.Groups)
		if n == 0 || v.Groups[n-1].Title != titles[group] {
			v.Groups = append(v.Groups, GroupView{Title: titles[group], State: "done"})
			n++
		}
		g := &v.Groups[n-1]
		g.Legs = append(g.Legs, lv)
		switch {
		case lv.State == "now":
			g.State = "now"
		case lv.State == "next" && g.State == "done":
			g.State = "next"
		}
	}
	if p.direct != nil {
		lv := LegView{Ident: p.direct.Ident, Role: "Direct to", State: "now", ToGoNM: roundTo(geo.Distance(st.Pos, p.direct.Pos), 0.1)}
		if st.GSKt > 30 {
			lv.ToGoSec = math.Round(lv.ToGoNM / st.GSKt * 3600)
		}
		add(groupEnroute, lv)
		v.Next = &NextView{Ident: lv.Ident, Title: "Direct to", ToGoNM: lv.ToGoNM, ToGoSec: lv.ToGoSec}
	}
	for i := 1; i < len(p.legs); i++ {
		l := p.legs[i]
		lv := LegView{Ident: l.Ident, Role: p.role(i), DistNM: roundTo(geo.Distance(p.from(i), l.Pos), 0.1)}
		if c, ok := p.course(i, st.MagVar); ok {
			lv.Course = hdg360(c)
		}
		if l.Fix != nil {
			lv.Constraint = l.Fix.Alt()
			if l.Fix.AngleDeg > 0 {
				if lv.Constraint != "" {
					lv.Constraint += ", "
				}
				lv.Constraint += fmt.Sprintf("%.1f° path", l.Fix.AngleDeg)
			}
		}
		switch {
		case p.active >= 0 && i < p.active || l.done:
			lv.State = "done"
			var r []string
			if l.done && l.Fix != nil && (l.Fix.MinFt > 0 || l.Fix.MaxFt > 0) {
				r = append(r, "crossed "+feet(roundTo(l.crossed, 10)))
			}
			switch {
			case !l.done:
				r = append(r, "skipped")
			case l.findings == 1:
				r = append(r, "1 correction")
			case l.findings > 1:
				r = append(r, fmt.Sprintf("%d corrections", l.findings))
			default:
				r = append(r, "within limits")
			}
			lv.Result, lv.Good = strings.Join(r, ", "), l.done && l.ok && l.findings == 0
		case i == p.active:
			lv.State = "now"
			lv.ToGoNM = roundTo(p.distToFix(st), 0.1)
			if lv.DistNM > 0 {
				lv.Progress = math.Max(0, math.Min(1, 1-lv.ToGoNM/lv.DistNM))
			}
			if t, ok := p.secondsToFix(st); ok {
				lv.ToGoSec = math.Round(t)
			}
			nv := &NextView{Ident: l.Ident, Title: lv.Role, ToGoNM: lv.ToGoNM, ToGoSec: lv.ToGoSec, Ts: p.ts}
			if nv.Title == "" {
				nv.Title = "Waypoint"
			}
			nv.Ready = lv.ToGoSec > 0 && lv.ToGoSec <= readySec
			v.Next = nv
		default:
			lv.State = "next"
		}
		add(l.Group, lv)
	}
	if p.active >= 1 && p.active < len(p.legs) {
		v.Now = fmt.Sprintf("Altitude %s · GS %.0f kt", feet(roundTo(st.AltFt, 10)), st.GSKt)
		if st.Nav.Valid && st.Nav.Phase != "" {
			v.Now += " · CDI " + st.Nav.Phase
		}
	}
	return v
}
