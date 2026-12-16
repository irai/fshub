// Package coach is the flight instructor of the instructor panel. The
// student loads a flight plan in a navigator and the instructor flies it
// with them (plan.go), or picks a lesson an instructor wrote. The coach
// follows the flight and says what a flight instructor and ATC would: the
// calls to make, what ATC answers, and a correction when the aircraft
// leaves the planned track or altitude, is on the wrong frequency or has
// the wrong squawk.
//
// It only reads the bus (position, air data, radios, transponder, flight
// plans) and writes nothing to the simulator or to other panels. The
// checks are plain Go (monitor.go) and need no network. Drawing, speech and
// the buttons are the panel's (panels/instructor).
package coach

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/navbus"
)

// feedMax is how many lines of the feed the panel keeps.
const feedMax = 300

// Coach is the flight instructor. Its exported methods are safe for
// concurrent use.
type Coach struct {
	env *navbus.Env // navigation data to find waypoints in, or nil
	dir string      // the user's lessons folder, or ""

	mu      sync.Mutex
	port    bus.Port
	lessons []*Lesson
	notes   []string // lesson files that could not be used
	mon     *Monitor
	procs   *navdb.ProcDB // the gateway's procedures, for the plates; nil before the bus
	last    *Debrief      // the debrief of the run that was stopped, until the next one starts
	feed    []Event
	seq     int // number of feed lines ever added, so a reader finds new ones
	st      State
	// the flight plans of the navigators on the bus, and where their
	// waypoints are
	plans   map[bus.Addr][]string
	planPos map[string]geo.LatLon
	// plan is the flight plan last sent by a navigator, for "Fly your
	// plan". Navigators of one GPS system share one plan, so the latest is
	// the cockpit's.
	plan nav.SharedPlan
	// planRun: the running lesson is made from the plan; planMin is the
	// minimum the student gave, planSig the plan it was made from.
	planRun bool
	planMin float64
	planSig string
	// prog follows the plan leg by leg (progress.go), while planRun
	prog *Progress
	// planStopped is the plan the student stopped: it is not started again
	// on its own. planSeen is the plan last seen and planSeenAt when it
	// changed, so a plan being typed in is flown only once it settles.
	// asked: the instructor has asked for a flight plan.
	planStopped string
	planSeen    string
	planSeenAt  time.Time
	asked       bool
}

// New returns a flight instructor. env may be nil: waypoints are then
// found only in the student's flight plan and the lesson's own points. dir
// is the folder of the user's lessons, or "".
func New(env *navbus.Env, dir string) *Coach {
	p := &Coach{env: env, dir: dir, plans: map[bus.Addr][]string{}, planPos: map[string]geo.LatLon{}}
	p.lessons, p.notes = Load(dir)
	return p
}

// reads are the labels the panel reads.
var reads = []labels.Label{labels.GPSPosition, labels.AirData, labels.Attitude, labels.SimInfo, labels.ComNav, labels.Xpdr, labels.SimFlightPlan, labels.NavSolution}

// Run follows the flight over port until ctx ends. The panel it belongs to
// keeps env's airports in step with the gateway (Env.SyncSim).
func (p *Coach) Run(ctx context.Context, port bus.Port) error {
	ch := port.Subscribe(reads...) // so the sim panel sends them; read with Latest
	navbus.WatchPlans(port, p.setPlan)
	p.mu.Lock()
	p.port = port
	if p.env != nil {
		// the plates come from the gateway's navigation database (PROC_FETCH);
		// a CIFP loaded on this host stands in when the gateway has none
		p.procs = p.env.CIFP
		if p.env.SimProcs {
			p.procs = navbus.ProcDB(port, p.env.DB, p.env.CIFP)
		}
		if p.mon != nil {
			p.prefetch(p.mon.L)
		}
	}
	p.mu.Unlock()
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ch:
		case now := <-t.C:
			p.tick(now, port)
		}
	}
}

// setPlan keeps a navigator's flight plan: its idents, to check what the
// student entered, and its positions, for waypoints this host's data lacks.
func (p *Coach) setPlan(owner bus.Addr, sp nav.SharedPlan) {
	wps := sp.Legs
	if len(wps) == 0 {
		wps = sp.Waypoints
	}
	if sp.Direct != nil {
		wps = append(append([]nav.SharedWaypoint{}, wps...), *sp.Direct)
	}
	ids := make([]string, 0, len(wps))
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, w := range wps {
		id := strings.ToUpper(strings.TrimSpace(w.Ident))
		if id == "" {
			continue
		}
		ids = append(ids, id)
		if w.Lat != 0 || w.Lon != 0 {
			p.planPos[id] = geo.LatLon{Lat: w.Lat, Lon: w.Lon}
		}
	}
	p.plans[owner] = ids
	if hasPlan(sp) {
		p.plan = sp
	}
}

// read gathers the state from the bus.
func (p *Coach) read(port bus.Port) State {
	var st State
	if s, ok := port.Latest(labels.GPSPosition, 0); ok && s.Status == bus.Normal {
		g := labels.DecodeGPSPosition(s.Rec)
		st.Valid, st.Pos, st.AltFt, st.GSKt = true, geo.LatLon{Lat: g.Lat, Lon: g.Lon}, float64(g.AltFt), float64(g.GSKt)
	}
	if s, ok := port.Latest(labels.NavSolution, 0); ok && s.Status == bus.Normal {
		n := labels.DecodeNavSolution(s.Rec)
		st.Nav = NavState{Valid: n.Valid && n.Active, To: strings.ToUpper(n.ToIdent), DisNM: float64(n.DISNM), Phase: n.Phase}
	}
	if s, ok := port.Latest(labels.AirData, 0); ok && s.Status == bus.Normal {
		d := labels.DecodeAirData(s.Rec)
		st.IASKt, st.VSFPM, st.BaroHPa = float64(d.IAS), float64(d.VSFPM), float64(d.BaroMB)
		if d.AltIndFt != 0 {
			st.AltFt = float64(d.AltIndFt) // the altimeter is what the student flies
		}
	}
	if s, ok := port.Latest(labels.Attitude, 0); ok && s.Status == bus.Normal {
		a := labels.DecodeAttitude(s.Rec)
		st.HaveAtt, st.HdgMag, st.BankDeg = true, float64(a.HeadingMag), float64(a.Roll)
	}
	if s, ok := port.Latest(labels.SimInfo, 0); ok {
		st.MagVar = float64(labels.DecodeSimInfo(s.Rec).MagVar)
	}
	if s, ok := port.Latest(labels.ComNav, 0); ok {
		st.Com1 = labels.DecodeComNav(s.Rec).Com1A
	}
	if s, ok := port.Latest(labels.Xpdr, 0); ok {
		st.Squawk = labels.DecodeXpdr(s.Rec).Code
	}
	if s, ok := port.Latest(labels.SimFlightPlan, 0); ok {
		var ids []string
		for _, it := range s.Items() {
			ids = append(ids, strings.ToUpper(labels.DecodeSimLeg(it).Ident))
		}
		if len(ids) > 0 {
			st.Plans = append(st.Plans, ids)
		}
	}
	p.mu.Lock()
	for _, ids := range p.plans {
		if len(ids) > 0 { // a navigator with no plan is not one seen
			st.Plans = append(st.Plans, ids)
		}
	}
	st.Leg = planLeg(p.plan)
	p.mu.Unlock()
	return st
}

func (p *Coach) tick(now time.Time, port bus.Port) {
	st := p.read(port)
	p.mu.Lock()
	defer p.mu.Unlock()
	p.st = st
	if k := planKey(p.plan); k != p.planSeen {
		p.planSeen, p.planSeenAt = k, now
	}
	p.autoPlan(now)
	if p.planRun && p.mon != nil {
		p.followPlan(now, st)
	}
	if p.mon != nil {
		p.add(p.mon.Tick(now, st)...)
	}
	if p.planRun && p.prog != nil && p.mon != nil {
		p.add(p.prog.Update(now, p.plan, p.planPlates(p.mon.L), st, raisedTotal(p.mon))...)
	}
}

// followPlan keeps a plan lesson with the cockpit: a new lesson when the
// student changes the plan's route or procedures, and the part the
// navigator is flying when the student skips ahead (a direct-to past the
// rest of a departure, to an approach's first fix). It never goes back:
// Back is the student's. The caller holds mu.
func (p *Coach) followPlan(now time.Time, st State) {
	if sig := planKey(p.plan); sig != p.planSig && hasPlan(p.plan) && now.Sub(p.planSeenAt) >= planSettle {
		l, err := PlanLesson(p.plan, p.planMin, p.plateTitle)
		if err != nil {
			return
		}
		p.startPlan(l, now, "Your flight plan changed. ")
		return
	}
	if !st.Leg.Valid || p.mon.Done() {
		return
	}
	want := planStart(p.mon.L, st.Leg, p.plateFixes(p.mon.L))
	for part, _ := p.mon.Position(); part < want && !p.mon.Done(); part, _ = p.mon.Position() {
		p.mon.Next()
	}
}

// planSettle is how long a flight plan must stay the same before the
// instructor flies it: a plan being typed into the navigator changes with
// each waypoint, and each change would start the lesson again.
const planSettle = 8 * time.Second

// AskPlan is what the instructor says while there is no flight plan.
const AskPlan = "Load your flight plan in a navigator (a GTN or GNS panel): a departure, a few waypoints, an arrival or an approach. Anything you want to fly. We start as soon as it is in."

// autoPlan makes the flight plan the way into a lesson: with nothing
// running, the instructor asks for a plan, and flies it once it has
// settled. A plan the student stopped is not started again until it
// changes. The caller holds mu.
func (p *Coach) autoPlan(now time.Time) {
	if p.mon != nil || p.port == nil {
		return
	}
	if !hasPlan(p.plan) {
		if !p.asked {
			p.asked = true
			p.add(Event{At: now, Who: WhoInstructor, Text: AskPlan})
		}
		return
	}
	k := planKey(p.plan)
	if k == p.planStopped || now.Sub(p.planSeenAt) < planSettle {
		return
	}
	l, err := PlanLesson(p.plan, p.planMin, p.plateTitle)
	if err != nil {
		return
	}
	p.last = nil
	p.prog = NewProgress(p.planMin, l.Tolerances.AltFt)
	p.startPlan(l, now, "")
}

// SetMinimum sets the approach minimum (DA or MDA) of "Fly your plan", 0
// for none: of the running flight, or of the next. It is not in the
// navigation data, so the student gives it, at the latest at the approach
// brief.
func (p *Coach) SetMinimum(minFt float64) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if minFt < 0 || minFt > 20000 {
		return errors.New("the minimum is an altitude in feet")
	}
	p.planMin = minFt
	if !p.planRun || p.mon == nil {
		return nil
	}
	if p.prog != nil {
		p.prog.minFt = minFt
	}
	// the running lesson's approach steps, as PlanLesson makes them
	if nl, err := PlanLesson(p.plan, minFt, p.plateTitle); err == nil && len(nl.Parts) == len(p.mon.L.Parts) {
		for i := range nl.Parts {
			for j := range nl.Parts[i].Steps {
				if j < len(p.mon.L.Parts[i].Steps) {
					s := &p.mon.L.Parts[i].Steps[j]
					s.MinAltFt, s.Do = nl.Parts[i].Steps[j].MinAltFt, nl.Parts[i].Steps[j].Do
				}
			}
		}
	}
	text := "Minimum cleared."
	if minFt > 0 {
		text = "Minimum " + feet(minFt) + ". Don't go below it before the missed approach point."
	}
	p.add(Event{At: time.Now(), Who: WhoInstructor, Text: text})
	return nil
}

// plateFixes gives the fixes of a plan lesson's plates that the gateway
// has sent, for planStart. The caller holds mu.
func (p *Coach) plateFixes(l *Lesson) func(part string) ([]string, bool) {
	return func(part string) ([]string, bool) {
		pl, ok := l.Plates[part]
		if !ok {
			return nil, false
		}
		d, done, err := p.plateSource(pl)
		if !done || err != nil || d == nil {
			return nil, false
		}
		ids := make([]string, len(d.Fixes))
		for i, f := range d.Fixes {
			ids[i] = f.Ident
		}
		return ids, true
	}
}

// StartPlan begins "Fly your plan": a lesson made from the flight plan in
// the cockpit (PlanLesson), started at the part the navigator is flying.
// minFt is the approach's minimum, or 0. A lesson already running is
// replaced.
func (p *Coach) StartPlan(minFt float64) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	l, err := PlanLesson(p.plan, minFt, p.plateTitle)
	if err != nil {
		return err
	}
	p.feed, p.last = nil, nil
	p.planMin = minFt
	p.prog = NewProgress(minFt, l.Tolerances.AltFt)
	p.startPlan(l, time.Now(), "")
	return nil
}

// startPlan runs plan lesson l. The caller holds mu.
func (p *Coach) startPlan(l *Lesson, now time.Time, why string) {
	p.prefetch(l)
	part := planStart(l, planLeg(p.plan), p.plateFixes(l))
	p.mon = NewMonitor(l, part, p.resolver(l))
	p.mon.Plates = p.plateSource
	p.planRun, p.planSig = true, planKey(p.plan)
	p.add(Event{At: now, Who: WhoInstructor, Text: why + "Flying your plan: " + l.Summary + "."})
	var names []string
	for _, part := range l.Parts {
		if s := part.Steps[0]; s.Plate != "" {
			names = append(names, strings.TrimPrefix(s.Title, part.Title+": "))
		}
	}
	if len(names) > 0 {
		p.add(Event{At: now, Who: WhoInstructor, Text: "Have these plates out: " + strings.Join(names, "; ") + "."})
	}
}

// planPlates are the plates of plan lesson l the gateway has sent, by
// part (departure, arrival, approach), for the progress. The caller holds
// mu.
func (p *Coach) planPlates(l *Lesson) map[string]*PlateData {
	out := map[string]*PlateData{}
	for part, pl := range l.Plates {
		if d, done, err := p.plateSource(pl); done && err == nil && d != nil {
			out[part] = d
		}
	}
	return out
}

// raisedTotal is how many findings the run has raised.
func raisedTotal(m *Monitor) int {
	n := 0
	for _, v := range m.Raised {
		n += v
	}
	return n
}

// plateTitle is a plate in words as the gateway's data names it, or ""
// while the gateway has not sent it. The caller holds mu.
func (p *Coach) plateTitle(pl Plate) string {
	if d, done, err := p.plateSource(pl); done && err == nil && d != nil {
		return d.Title
	}
	return ""
}

// add appends to the feed. The caller holds mu.
func (p *Coach) add(ev ...Event) {
	p.feed = append(p.feed, ev...)
	p.seq += len(ev)
	if n := len(p.feed) - feedMax; n > 0 {
		p.feed = append([]Event{}, p.feed[n:]...)
	}
}

// resolver finds waypoints for a lesson: its own points, then this host's
// navigation data, then the student's flight plan. The monitor calls it,
// and the monitor always runs with mu held, so it reads planPos directly.
func (p *Coach) resolver(l *Lesson) Resolver {
	return func(ident string, near geo.LatLon) (geo.LatLon, bool) {
		id := strings.ToUpper(strings.TrimSpace(ident))
		if pt, ok := l.Points[id]; ok {
			return geo.LatLon{Lat: pt.Lat, Lon: pt.Lon}, true
		}
		if p.env != nil && p.env.DB != nil {
			if ws := p.env.DB.Find(id, near); len(ws) > 0 {
				return ws[0].Pos, true
			}
		}
		pos, ok := p.planPos[id]
		return pos, ok
	}
}

// plateSource finds a lesson's plate in the gateway's procedures. The
// monitor calls it, with mu held. It never waits: while the gateway is
// still answering, done is false and the monitor asks again.
func (p *Coach) plateSource(pl Plate) (*PlateData, bool, error) {
	if p.procs == nil {
		return nil, true, errors.New("there are no procedures on this host or the gateway")
	}
	ap, done := p.procs.Known(pl.Airport)
	if !done {
		return nil, false, nil
	}
	if ap == nil {
		return nil, true, fmt.Errorf("the gateway has no procedures for %s", strings.ToUpper(pl.Airport))
	}
	d, err := BuildPlate(ap, pl)
	return d, true, err
}

// prefetch asks the gateway for the airports of a lesson's plates, so they
// are there when their steps begin. The caller holds mu.
func (p *Coach) prefetch(l *Lesson) {
	for _, pl := range l.Plates {
		p.procs.Prefetch(pl.Airport)
	}
}

// ErrNoLesson is returned by Start for an unknown lesson or part.
var ErrNoLesson = errors.New("no such lesson or part")

// Start begins a lesson at one of its parts ("" is the first). A lesson
// already running is replaced.
func (p *Coach) Start(lessonID, partID string) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, l := range p.lessons {
		if l.ID != lessonID {
			continue
		}
		part := 0
		if partID != "" {
			part = -1
			for i := range l.Parts {
				if l.Parts[i].ID == partID {
					part = i
				}
			}
			if part < 0 {
				return ErrNoLesson
			}
		}
		p.mon = NewMonitor(l, part, p.resolver(l))
		p.mon.Plates = p.plateSource
		p.prefetch(l)
		p.feed, p.last, p.planRun = nil, nil, false
		p.add(Event{At: time.Now(), Who: WhoInstructor, Text: "Lesson: " + l.Title + ". " + l.Parts[part].Title + "."})
		if names := plateNames(l); len(names) > 0 {
			p.add(Event{At: time.Now(), Who: WhoInstructor, Text: "Have these plates out: " + strings.Join(names, "; ") + "."})
		}
		return nil
	}
	return ErrNoLesson
}

// Stop ends the running lesson. The feed and the debrief stay until the
// next lesson starts.
func (p *Coach) Stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.mon != nil {
		d := p.mon.Debrief(time.Now())
		p.last = &d
		if !d.Done {
			p.add(Event{At: time.Now(), Who: WhoInstructor, Text: "Lesson stopped. " + d.Summary})
		}
	}
	p.mon, p.planRun, p.prog = nil, false, nil
	p.planStopped = planKey(p.plan)
}

// Debrief is the record of the running lesson, or of the last one stopped.
// ok is false when there is neither.
func (p *Coach) Debrief() (d Debrief, ok bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch {
	case p.mon != nil:
		return p.mon.Debrief(time.Now()), true
	case p.last != nil:
		return *p.last, true
	}
	return Debrief{}, false
}

// lessonID is what a lesson's id must look like to be a file name.
var lessonID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

// SaveCopy writes a lesson to the user's lessons folder, for an instructor
// to change, and returns the file. The copy keeps the lesson's id, so it
// takes the built-in one's place. A lesson that is already a file there is
// not written again.
func (p *Coach) SaveCopy(id string) (string, error) {
	p.mu.Lock()
	var l *Lesson
	for _, x := range p.lessons {
		if x.ID == id {
			l = x
		}
	}
	p.mu.Unlock()
	if l == nil {
		return "", ErrNoLesson
	}
	if !lessonID.MatchString(id) {
		return "", fmt.Errorf("the id %q can't name a file: use letters, digits, - and _", id)
	}
	b, err := json.MarshalIndent(l, "", "  ")
	if err != nil {
		return "", err
	}
	name := filepath.Join(p.dir, id+".json")
	if err := writeNew(p.dir, name, b); err != nil {
		return "", err
	}
	p.Reload()
	return name, nil
}

// SaveDebrief writes the debrief to a file in dir and returns the file. The
// profiles, which hold the simulator's fixes, are not in it.
func (p *Coach) SaveDebrief(dir string) (string, error) {
	d, ok := p.Debrief()
	if !ok {
		return "", errors.New("there is no debrief yet")
	}
	b, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return "", err
	}
	name := "debrief"
	if lessonID.MatchString(d.LessonID) {
		name += "-" + d.LessonID
	}
	at := d.Started
	if at.IsZero() {
		at = d.Ended
	}
	name = filepath.Join(dir, name+at.Format("-20060102-150405")+".json")
	if dir == "" {
		return "", errNoFolder
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	return name, os.WriteFile(name, b, 0o644)
}

var errNoFolder = errors.New("this host has no folder to save it in")

// writeNew writes a file that is not there yet.
func writeNew(dir, name string, b []byte) error {
	if dir == "" {
		return errNoFolder
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, os.ErrExist) {
		return fmt.Errorf("%s is already in the lessons folder", filepath.Base(name))
	}
	if err != nil {
		return err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// Dir is the user's lessons folder, or "".
func (p *Coach) Dir() string { return p.dir }

// ApproachPlate is the plate of the approach being flown or in the flight
// plan, for placing the aircraft on it; nil while there is none, or the
// gateway has not sent it yet.
func (p *Coach) ApproachPlate() *PlateData {
	p.mu.Lock()
	defer p.mu.Unlock()
	if d := p.lessonApproach(); d != nil {
		return d
	}
	l, err := PlanLesson(p.plan, 0, nil)
	if err != nil {
		return nil
	}
	pl, ok := l.Plates[partApproach]
	if !ok {
		return nil
	}
	p.procs.Prefetch(pl.Airport)
	if d, done, err := p.plateSource(pl); done && err == nil {
		return d
	}
	return nil
}

// Fix is a waypoint of the flight plan.
type Fix struct {
	Ident string
	Pos   geo.LatLon
}

// FixesAhead are the waypoints of the flight plan still to be flown to, the
// active one first.
func (p *Coach) FixesAhead() []Fix {
	p.mu.Lock()
	defer p.mu.Unlock()
	legs, from := p.plan.Legs, 0
	if len(legs) == 0 {
		legs = p.plan.Waypoints
	} else if p.plan.ActiveAt > 0 {
		from = min(p.plan.ActiveAt-1, len(legs))
	}
	var out []Fix
	if d := p.plan.Direct; d != nil {
		out = append(out, Fix{d.Ident, geo.LatLon{Lat: d.Lat, Lon: d.Lon}})
	}
	for _, w := range legs[from:] {
		if w.Ident == "" || w.Lat == 0 && w.Lon == 0 || len(out) > 0 && out[len(out)-1].Ident == w.Ident {
			continue
		}
		out = append(out, Fix{w.Ident, geo.LatLon{Lat: w.Lat, Lon: w.Lon}})
	}
	return out
}

// FindWaypoint finds the waypoint nearest to near by its ident, asking the
// gateway for an airport this host lacks. It may wait for the answer.
func (p *Coach) FindWaypoint(ident string, near geo.LatLon) *navdb.Waypoint {
	if p.env == nil || p.env.DB == nil {
		return nil
	}
	p.mu.Lock()
	procs := p.procs
	p.mu.Unlock()
	ws := p.env.DB.FindOrFetch(strings.ToUpper(strings.TrimSpace(ident)), near, procs)
	if len(ws) == 0 {
		return nil
	}
	return p.env.DB.Complete(ws[0], procs)
}

// Thresholds are an airport's runway thresholds ("RW35"), as far as the
// gateway has sent its procedures.
func (p *Coach) Thresholds(airport string) map[string]geo.LatLon {
	p.mu.Lock()
	procs := p.procs
	p.mu.Unlock()
	if procs == nil {
		return nil
	}
	if ap, ok := procs.Known(airport); ok && ap != nil {
		return ap.Runways
	}
	return nil
}

// lessonApproach is the approach of the running scripted lesson: the
// current step's, else the first. The caller holds mu.
func (p *Coach) lessonApproach() *PlateData {
	if p.mon == nil || p.planRun {
		return nil
	}
	var keys []string
	if s := p.mon.Step(); s != nil && s.Plate != "" {
		keys = append(keys, s.Plate)
	}
	for _, pt := range p.mon.L.Parts {
		for _, s := range pt.Steps {
			keys = append(keys, s.Plate)
		}
	}
	for _, k := range keys {
		pl, ok := p.mon.L.Plates[k]
		if !ok || pl.Kind != PlateApproach {
			continue
		}
		if d, done, err := p.plateSource(pl); done && err == nil {
			return d
		}
	}
	return nil
}

// Next ends the current step: the student has done it, or skips it.
func (p *Coach) Next() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.mon != nil {
		p.mon.Next()
		if p.mon.Done() {
			p.add(Event{At: time.Now(), Who: WhoInstructor, Text: "Lesson complete. " + p.mon.Debrief(time.Now()).Summary})
		}
	}
}

// Back returns to the previous step.
func (p *Coach) Back() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.mon != nil {
		p.mon.Back()
	}
}

// Reload reads the lesson files again, so an edited lesson can be used
// without restarting fshub. A running lesson keeps the version it started.
func (p *Coach) Reload() {
	ls, notes := Load(p.dir)
	p.mu.Lock()
	p.lessons, p.notes = ls, notes
	p.mu.Unlock()
}

// View is the instructor's state, for the panel to draw.
type View struct {
	Lessons []LessonView `json:"lessons"`
	Notes   []string     `json:"notes,omitempty"`
	Dir     string       `json:"dir,omitempty"`
	Run     *RunView     `json:"run,omitempty"`
	// Debrief is the record of the running lesson, or of the last one.
	Debrief *Debrief `json:"debrief,omitempty"`
	Bus     bool     `json:"bus"` // the panel has joined the bus
	// Plan is the flight plan in the cockpit, for "Fly your plan".
	Plan PlanView `json:"plan"`
	// Flight is the progress of a "Fly your plan" flight, leg by leg.
	Flight *FlightView `json:"flight,omitempty"`
	Acft   AcftView    `json:"acft"`
	Feed   []Event     `json:"feed"`
	Seq    int         `json:"seq"`
}

// PlanView is the flight plan "Fly your plan" would fly.
type PlanView struct {
	// Ready: there is a plan to fly. Route is what the instructor would
	// check, in words; Approach: the plan has an approach, so a minimum
	// can be given.
	Ready    bool   `json:"ready"`
	Route    string `json:"route,omitempty"`
	Approach bool   `json:"approach,omitempty"`
	// Min is the approach minimum the student gave, or 0.
	Min float64 `json:"min,omitempty"`
	// Starting: the plan starts on its own once it stops changing.
	// Stopped: the student stopped this plan; it starts again from the
	// page, or on its own when it changes.
	Starting bool `json:"starting,omitempty"`
	Stopped  bool `json:"stopped,omitempty"`
}

// LessonView is a lesson in the list.
type LessonView struct {
	ID      string     `json:"id"`
	Title   string     `json:"title"`
	Summary string     `json:"summary,omitempty"`
	Parts   []PartView `json:"parts"`
	// User: the lesson is a file in the user's folder (uploaded or put
	// there), not one built into fshub.
	User bool `json:"user,omitempty"`
}

// PartView is a part the student can start from.
type PartView struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// RunView is the running lesson.
type RunView struct {
	ID       string         `json:"id"` // the lesson's id
	Lesson   string         `json:"lesson"`
	Part     string         `json:"part"`
	PartN    int            `json:"partN"`
	Parts    int            `json:"parts"`
	Titles   []string       `json:"titles"` // of the parts
	Step     string         `json:"step"`
	StepN    int            `json:"stepN"`
	Steps    int            `json:"steps"`
	Do       string         `json:"do,omitempty"`
	Calls    []Call         `json:"calls,omitempty"`
	Targets  []string       `json:"targets,omitempty"`
	Ends     string         `json:"ends"`
	Findings []Finding      `json:"findings,omitempty"`
	Gauges   []Gauge        `json:"gauges,omitempty"`
	Plate    *PlateView     `json:"plate,omitempty"`
	Missing  []string       `json:"missing,omitempty"`
	Raised   map[string]int `json:"raised,omitempty"`
	Done     bool           `json:"done"`
}

// PlateView is the plate of the current step: its fixes with their
// altitudes, or why the instructor has no plate.
type PlateView struct {
	Title string         `json:"title"`
	Note  string         `json:"note,omitempty"`
	Fixes []PlateFixView `json:"fixes,omitempty"`
}

// PlateFixView is one fix of the plate.
type PlateFixView struct {
	Ident string `json:"ident"`
	Role  string `json:"role,omitempty"` // "FAF", "MAP"
	Alt   string `json:"alt,omitempty"`
	// Angle is the descent angle into the fix, in degrees.
	Angle float64 `json:"angle,omitempty"`
	// Active: the aircraft is flying to this fix. Passed: it is behind.
	Active bool `json:"active,omitempty"`
	Passed bool `json:"passed,omitempty"`
}

// plateNames are the plates of a lesson in words, in the order of their
// keys.
func plateNames(l *Lesson) []string {
	keys := make([]string, 0, len(l.Plates))
	for k := range l.Plates {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]string, len(keys))
	for i, k := range keys {
		out[i] = l.Plates[k].String()
	}
	return out
}

// AcftView is the aircraft as the instructor sees it.
type AcftView struct {
	Valid  bool    `json:"valid"`
	AltFt  float64 `json:"altFt"`
	IASKt  float64 `json:"iasKt"`
	VSFPM  float64 `json:"vsFpm"`
	HdgMag float64 `json:"hdgMag"`
	Baro   float64 `json:"baro"`
	Com1   string  `json:"com1"`
	Squawk string  `json:"squawk"`
	Plans  int     `json:"plans"`
}

// Snapshot returns the state.
func (p *Coach) Snapshot() View {
	p.mu.Lock()
	defer p.mu.Unlock()
	v := View{Notes: p.notes, Dir: p.dir, Bus: p.port != nil, Feed: append([]Event{}, p.feed...), Seq: p.seq,
		Acft: AcftView{Valid: p.st.Valid, AltFt: p.st.AltFt, IASKt: p.st.IASKt, VSFPM: p.st.VSFPM, HdgMag: hdg360(p.st.HdgMag), Baro: p.st.BaroHPa,
			Com1: p.st.Com1, Squawk: p.st.Squawk, Plans: len(p.st.Plans)}}
	if p.mon != nil {
		d := p.mon.Debrief(time.Now())
		v.Debrief = &d
	} else if p.last != nil {
		v.Debrief = p.last
	}
	if l, err := PlanLesson(p.plan, 0, p.plateTitle); err == nil {
		_, app := l.Plates[partApproach]
		v.Plan = PlanView{Ready: true, Route: l.Summary, Approach: app}
		if p.mon == nil {
			v.Plan.Stopped = planKey(p.plan) == p.planStopped
			v.Plan.Starting = !v.Plan.Stopped
		}
	}
	v.Plan.Min = p.planMin
	if p.planRun {
		if p.prog != nil {
			fv := p.prog.View(p.st)
			v.Flight = &fv
		}
	}
	for _, l := range p.lessons {
		lv := LessonView{ID: l.ID, Title: l.Title, Summary: l.Summary, User: l.user}
		for _, pt := range l.Parts {
			lv.Parts = append(lv.Parts, PartView{ID: pt.ID, Title: pt.Title})
		}
		v.Lessons = append(v.Lessons, lv)
	}
	if m := p.mon; m != nil {
		l := m.L
		pi, si := m.Position()
		part := &l.Parts[pi]
		r := &RunView{ID: l.ID, Lesson: l.Title, Part: part.Title, PartN: pi + 1, Parts: len(l.Parts), StepN: si + 1, Steps: len(part.Steps),
			Findings: m.Findings(), Gauges: append([]Gauge{}, m.Gauges()...), Missing: m.Missing, Raised: m.Raised, Done: m.Done()}
		for i := range l.Parts {
			r.Titles = append(r.Titles, l.Parts[i].Title)
		}
		if s := m.Step(); s != nil {
			r.Step, r.Do, r.Ends = s.Title, l.Text(s.Do), m.Ends(s.Until)
			for _, c := range s.Calls {
				r.Calls = append(r.Calls, Call{Who: c.Who, Text: l.Text(c.Text)})
			}
			r.Targets = targets(l, s)
			if s.HoldLevel {
				if lv := m.Level(); lv > 0 {
					r.Targets = append([]string{"Level " + feet(lv)}, r.Targets...)
				} else {
					r.Targets = append([]string{"The level you settle at"}, r.Targets...)
				}
			}
			if s.FollowPlan && s.Until.IsZero() {
				r.Ends = "your flight plan's active leg is on the arrival or the approach, or you reach its last waypoint"
			}
			if s.Plate != "" {
				pv := &PlateView{Title: l.Plates[s.Plate].String()}
				d, to, note := m.PlateState()
				pv.Note = note
				if d != nil {
					// the procedure's own name, here and in the targets
					for i, t := range r.Targets {
						if t == "Plate "+pv.Title {
							r.Targets[i] = "Plate " + d.Title
						}
					}
					pv.Title = d.Title
					for i, f := range d.Fixes {
						fv := PlateFixView{Ident: f.Ident, Alt: f.Alt(), Angle: f.AngleDeg, Active: i == to, Passed: i < to}
						if f.FAF {
							fv.Role = "FAF"
						} else if f.MAP {
							fv.Role = "MAP"
						}
						pv.Fixes = append(pv.Fixes, fv)
					}
					if s.Until.IsZero() {
						r.Ends = "you pass " + d.Fixes[len(d.Fixes)-1].Ident + ", the last fix of the plate"
					}
				}
				r.Plate = pv
			}
		}
		v.Run = r
	}
	return v
}

// targets lists what the step holds the student to.
func targets(l *Lesson, s *Step) []string {
	var out []string
	if s.AltFt > 0 {
		out = append(out, upper1(l.Authority(s))+" level "+feet(s.AltFt))
	}
	if s.MinAltFt > 0 {
		out = append(out, "Not below "+feet(s.MinAltFt))
	}
	if s.MaxAltFt > 0 {
		out = append(out, "Not above "+feet(s.MaxAltFt))
	}
	if p := s.Path; !p.IsZero() {
		if p.AngleDeg > 0 {
			out = append(out, fmt.Sprintf("Descent path %g° to %s at %s", p.AngleDeg, feet(p.ToAltFt), s.To))
		} else {
			out = append(out, fmt.Sprintf("Descent path %s at %s to %s at %s", feet(p.FromAltFt), s.From, feet(p.ToAltFt), s.To))
		}
	}
	if s.Plate != "" {
		out = append(out, "Plate "+l.Plates[s.Plate].String())
	}
	if s.HdgDeg > 0 {
		out = append(out, fmt.Sprintf("Heading %03.0f", s.HdgDeg))
	}
	lim := l.LimitsFor(s)
	switch {
	case lim.IASMinKt > 0 && lim.IASMaxKt > 0:
		out = append(out, fmt.Sprintf("Speed %.0f to %.0f kt", lim.IASMinKt, lim.IASMaxKt))
	case lim.IASMinKt > 0:
		out = append(out, fmt.Sprintf("Speed not below %.0f kt", lim.IASMinKt))
	case lim.IASMaxKt > 0:
		out = append(out, fmt.Sprintf("Speed not above %.0f kt", lim.IASMaxKt))
	}
	if lim.BankMaxDeg > 0 {
		out = append(out, fmt.Sprintf("Bank %.0f° or less", lim.BankMaxDeg))
	}
	if lim.SinkMaxFPM > 0 {
		out = append(out, fmt.Sprintf("Descent %.0f ft/min or less", lim.SinkMaxFPM))
	}
	if q := l.QNHFor(s); q != 0 {
		out = append(out, fmt.Sprintf("QNH %.0f", q))
	}
	if s.FollowPlan {
		out = append(out, "Track: your flight plan's active leg")
	}
	if s.To != "" {
		from := "present position"
		if s.From != "" {
			from = s.From
		}
		out = append(out, upper1(l.Authority(s))+" track "+from+" to "+s.To)
	}
	if f, ok := l.Frequencies[s.Com]; ok {
		if f.MHz != "" {
			out = append(out, f.Name+" "+f.MHz)
		} else {
			out = append(out, f.Name+" (frequency not in the lesson)")
		}
	}
	if s.Squawk && l.Squawk != "" {
		out = append(out, "Squawk "+l.Squawk)
	}
	return out
}

// upper1 capitalises the first letter of an ASCII word.
func upper1(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
