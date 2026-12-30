// Package instructor is the instructor panel (IOS#n): everything a flight
// lesson needs on one screen, for an instructor at their own screen or a
// student alone. Its pages are:
//
//   - Fly: the lesson as it is flown. The coach (package coach) follows the
//     flight plan in the navigator, or a lesson an instructor wrote, and
//     says what an instructor and ATC would (fly.go);
//   - Position: places the aircraft (SIM_POSITION), on a final, a downwind
//     or anywhere on the map (position.go, place.go);
//   - Failures: fails sensors, aircraft systems and panels, at once or
//     later (failpage.go, armed.go). The list and its cards are the main
//     window's (packages failures and ui);
//   - Lessons: the flight plan and the scripted lessons (lessons.go);
//   - Debrief: how it was flown, with graphs (debrief.go, graph.go).
//
// The panel draws its own screen, so it shows in a window, on a Pi's screen
// and in a browser like any other. It reads the bus and writes to the
// simulator only through the sim panel's commands. See README.md.
package instructor

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/cockpit"
	"github.com/irai/fshub/panels/failures"
	"github.com/irai/fshub/panels/instructor/coach"
	"github.com/irai/fshub/panels/navbus"
)

// Type is the panel type name.
const Type = "fshub.instructor"

func init() {
	panels.Register(panels.Info{Type: Type, Title: "Instructor", Group: panels.GroupTraining, User: true, Screen: true,
		Data: []string{panels.DataAirports, panels.DataNavaids, panels.DataFixes, panels.DataVFR, panels.DataProcedures},
		New: func(cfg panels.Config) (bus.Panel, error) {
			env, _ := cfg.Env.(*navbus.Env)
			dir := ""
			if d, err := os.UserConfigDir(); err == nil {
				dir = filepath.Join(d, "fshub")
			}
			p := New(env, dir)
			p.store = cfg.Store
			if p.store != nil {
				if v, ok := p.store.Get(voiceKey); ok {
					p.voice = v != "0"
				}
			}
			return p, nil
		}})
}

// voiceKey is the setting that keeps "Voice on".
const voiceKey = "instructor.voice"

// Panel is the instructor panel. Its exported methods are safe for
// concurrent use.
type Panel struct {
	env      *navbus.Env // navigation data for placing the aircraft by waypoint, or nil
	coach    *coach.Coach
	debriefs string // the folder debriefs are saved in, or ""
	store    bus.Store

	mu   sync.Mutex
	port bus.Port
	ctx  context.Context

	// what the bus says, read at most every refreshEvery
	m     model
	mAt   time.Time
	busy  string // what is being done, shown until it is
	msg   string // what was done, or why not
	msgAt time.Time
	bad   bool // msg is a problem

	voice   bool
	spoken  int // feed lines already spoken
	sounds  []bus.Sound
	soundNo int

	screen screen
	fail   failState
	place  place
	part   map[string]string // the part chosen of each lesson
	graph  graphKind
	flown  int // the plate the debrief shows
}

// New returns an instructor panel. env may be nil: waypoints can then not
// be looked up. dir is fshub's folder, with the user's lessons in "lessons"
// and the saved debriefs in "debriefs"; "": none.
func New(env *navbus.Env, dir string) *Panel {
	p := &Panel{env: env, voice: true, part: map[string]string{}}
	lessons := ""
	if dir != "" {
		lessons, p.debriefs = filepath.Join(dir, "lessons"), filepath.Join(dir, "debriefs")
	}
	p.coach = coach.New(env, lessons)
	p.fail.init()
	p.place.init()
	return p
}

// Coach is the panel's flight instructor.
func (p *Panel) Coach() *coach.Coach { return p.coach }

// Descriptor implements bus.Panel.
func (p *Panel) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor(Type, bus.KindSoftware)
	d.Impl = "fshub instructor"
	d.Roles = []string{"instructor", "flight-instructor"}
	return d
}

// reads are the labels the panel itself reads; the coach subscribes to its
// own.
var reads = []labels.Label{labels.GPSPosition, labels.Attitude, labels.AirData, labels.SimInfo, labels.Engines, labels.SimFailures}

// Run implements bus.Panel.
func (p *Panel) Run(ctx context.Context, port bus.Port) error {
	ch := port.Subscribe(reads...) // so the sim panel sends them; read with Latest
	// the hosts' states say which FAIL failures are set; watching keeps them
	port.Objects().Watch(cockpit.HostObjName, cockpit.HostSchema, func(bus.Object) {})
	p.mu.Lock()
	p.port, p.ctx = port, ctx
	p.mu.Unlock()
	p.env.SyncSim(ctx, port) // the gateway's airports and fixes
	done := make(chan error, 1)
	go func() { done <- p.coach.Run(ctx, port) }()
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return <-done
		case <-ch:
		case now := <-t.C:
			p.tick(now)
		}
	}
}

// tick does what must happen whether or not anyone looks at the screen:
// the failures that are waiting, and the voice.
func (p *Panel) tick(now time.Time) {
	p.mu.Lock()
	defer p.mu.Unlock()
	a := p.now()
	for _, it := range p.fail.due(a, time.Second) {
		p.send(failures.Target{}, it.id, it.name, true)
	}
	p.speak()
	if p.msg != "" && now.Sub(p.msgAt) > msgFor {
		p.msg = ""
		p.changed()
	}
}

// msgFor is how long a message stays.
const msgFor = 8 * time.Second

// say puts a message in the footer. The caller holds mu.
func (p *Panel) say(bad bool, text string) {
	p.msg, p.bad, p.msgAt = text, bad, time.Now()
	p.changed()
}

// do runs fn away from the screen, because a command waits for its answer.
// busy is shown meanwhile, if it takes a while. fn returns what to say when
// it worked. The caller holds mu.
func (p *Panel) do(busy string, fn func(ctx context.Context, port bus.Port) (string, error)) {
	port, ctx := p.port, p.ctx
	if port == nil {
		p.say(true, "Joining the bus")
		return
	}
	if busy != "" {
		p.busy, p.msg = busy, ""
	}
	p.changed()
	go func() {
		said, err := fn(ctx, port)
		p.mu.Lock()
		defer p.mu.Unlock()
		if busy != "" {
			p.busy = ""
		}
		switch {
		case err != nil:
			p.say(true, sentence(err.Error()))
		case said != "":
			p.say(false, said)
		}
		p.mAt = time.Time{} // read the bus again
		p.changed()
	}()
}

// sentence is an error as a sentence for people.
func sentence(s string) string {
	if s == "" {
		return s
	}
	r := []rune(s)
	if r[0] >= 'a' && r[0] <= 'z' {
		r[0] += 'A' - 'a'
	}
	s = string(r)
	if c := s[len(s)-1]; c != '.' && c != '?' && c != '!' {
		s += "."
	}
	return s
}

// ---- the simulator ----

// aircraftNow is the aircraft's state from the bus.
type aircraftNow struct {
	ok             bool
	pos            geo.LatLon
	altFt, iasKt   float64 // altFt on the altimeter
	trueFt         float64 // GPS altitude, as SIM_POSITION takes
	hdgMag, magVar float64
	engines        int
	paused         bool
	sim, aircraft  string
}

// now reads the aircraft. The caller holds mu.
func (p *Panel) now() aircraftNow {
	a := aircraftNow{engines: 1}
	port := p.port
	if port == nil {
		return a
	}
	if s, ok := port.Latest(labels.GPSPosition, 0); ok {
		g := labels.DecodeGPSPosition(s.Rec)
		a.ok, a.pos, a.altFt = true, geo.LatLon{Lat: g.Lat, Lon: g.Lon}, float64(g.AltFt)
		a.trueFt = a.altFt
	}
	if s, ok := port.Latest(labels.AirData, 0); ok {
		d := labels.DecodeAirData(s.Rec)
		a.iasKt = float64(d.IAS)
		if d.AltIndFt != 0 {
			a.altFt = float64(d.AltIndFt)
		}
	}
	if s, ok := port.Latest(labels.Attitude, 0); ok {
		a.hdgMag = float64(labels.DecodeAttitude(s.Rec).HeadingMag)
	}
	if s, ok := port.Latest(labels.SimInfo, 0); ok {
		si := labels.DecodeSimInfo(s.Rec)
		a.magVar, a.paused, a.sim, a.aircraft = float64(si.MagVar), si.Paused, si.Sim, si.Aircraft
	}
	if s, ok := port.Latest(labels.Engines, 0); ok && len(s.Items()) > 0 {
		a.engines = min(len(s.Items()), 4)
	}
	return a
}

// moveWait is how long a move (SIM_POSITION) may take to be answered: more
// than the 45 s the X-Plane connection gives its web API to load the flight.
const moveWait = 50 * time.Second

// errNoSim is returned when no sim panel is on the bus.
var errNoSim = errors.New("no simulator is connected")

// simCommand sends a command to the sim panel.
func simCommand(ctx context.Context, port bus.Port, id labels.Cmd, rec []byte) error {
	sp, ok := failures.SimPanel(port.Directory().List(), 0)
	if !ok {
		return errNoSim
	}
	wait := 3 * time.Second
	if id == labels.CmdSimPosition {
		// X-Plane answers a move once it has loaded the new flight, about
		// 20 s later (xplane SetPosition): the move must not be reported as
		// failed before then
		wait = moveWait
	}
	cctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	r, err := port.Command(cctx, bus.To(sp.Addr), id, rec)
	if err != nil {
		return err
	}
	switch r.Status {
	case labels.StatusOK:
		return nil
	case labels.StatusUnsupported:
		return errors.New("the simulator does not support this")
	}
	if len(r.Rec) > 0 {
		return errors.New(string(r.Rec))
	}
	return fmt.Errorf("the simulator refused it (status %d)", r.Status)
}

// setPause pauses or resumes the simulator. The caller holds mu.
func (p *Panel) setPause(on bool) {
	p.do("", func(ctx context.Context, port bus.Port) (string, error) {
		if err := simCommand(ctx, port, labels.CmdSimPause, labels.SimPauseCmd{Paused: on}.Append(nil)); err != nil {
			return "", err
		}
		p.waitFor(func(a aircraftNow) bool { return a.paused == on })
		return "", nil
	})
}

// settle is how long a command waits for the bus to show what it changed.
const settle = 1500 * time.Millisecond

// waitFor waits up to settle for the aircraft to be as ok says, so the
// screen does not show the old state after the new one was set.
func (p *Panel) waitFor(ok func(aircraftNow) bool) {
	for end := time.Now().Add(settle); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		p.mu.Lock()
		a := p.now()
		p.mu.Unlock()
		if ok(a) {
			return
		}
	}
}

// Fail sets the status of a label (0 = all) of the panel at addr.
// bus.Normal restores it.
func (p *Panel) Fail(addr bus.Addr, l labels.Label, st bus.Status) error {
	p.mu.Lock()
	port, ctx := p.port, p.ctx
	p.mu.Unlock()
	if port == nil {
		return bus.ErrNotReady
	}
	cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	return failures.Force(cctx, port, failures.Target{Addr: addr, Label: l}, st)
}

// ---- what the screen shows of the bus ----

// refreshEvery is how often the bus is read for the screen.
const refreshEvery = 200 * time.Millisecond

// model is the cockpit as the pages need it.
type model struct {
	joined            bool
	v                 coach.View
	a                 aircraftNow
	sim               bool // a simulator is connected
	canMove, canPause bool
	items             []failures.Item
	set               failures.Set
	hosts             []hostUnits
	active            int // failures in effect
}

// hostUnits are the panels of one host.
type hostUnits struct {
	name, note string
	units      []failures.Unit
}

// refresh reads the bus for the screen. The caller holds mu.
func (p *Panel) refresh() {
	m := model{v: p.coach.Snapshot(), a: p.now()}
	port := p.port
	if port == nil {
		p.m = m
		return
	}
	m.joined = true
	dir := port.Directory().List()
	states, set := failures.Hosts(port, dir, nil)
	now := time.Now()
	p.fail.overlay(set, now)
	m.set = set
	m.active = len(set)
	sp, ok := failures.SimPanel(dir, 0)
	if ok {
		m.sim = true
		m.canMove, m.canPause = sp.Desc.HasCap(navbus.CapSimPosition), sp.Desc.HasCap(navbus.CapSimPause)
		m.items = failures.Items(port, dir, sp, set, m.a.engines)
		for i := range m.items {
			p.fail.overlayItem(&m.items[i], now)
			if m.items[i].Failed && m.items[i].Sim() {
				m.active++
			}
		}
	}
	prof := cockpit.Current(port)
	self := uint64(0)
	if me, ok := port.Directory().Get(port.Addr()); ok {
		self = me.Instance
	}
	several := map[string]int{} // numbered as in the fshub window
	for _, d := range dir {
		several[d.Short]++
	}
	at := map[uint64]int{}
	for _, d := range dir {
		if d.Addr == port.Addr() { // it is not part of the aircraft
			continue
		}
		u, ok := failures.UnitOf(d, states[d.Instance], prof, m.items, set)
		if !ok {
			continue
		}
		if several[d.Short] > 1 {
			u.Name += " #" + strconv.Itoa(d.Unit)
		}
		i, ok := at[d.Instance]
		if !ok {
			i = len(m.hosts)
			at[d.Instance] = i
			h := hostUnits{name: d.Host}
			switch {
			case sp.Desc != nil && d.Instance == sp.Instance && d.Instance == self:
				h.note = "Gateway, this host"
			case sp.Desc != nil && d.Instance == sp.Instance:
				h.note = "Gateway"
			case d.Instance == self:
				h.note = "This host"
			}
			m.hosts = append(m.hosts, h)
		}
		m.hosts[i].units = append(m.hosts[i].units, u)
	}
	p.m = m
}

// item is the failure of a kind, or false when the cockpit has none.
func (m *model) item(kind string) (failures.Item, bool) {
	for _, it := range m.items {
		if it.Kind == kind {
			return it, true
		}
	}
	return failures.Item{}, false
}

// heading is a heading or bearing for people: 360 for north.
func heading(d float64) string {
	h := geo.FormatBearing(d)
	if h == "000" {
		h = "360"
	}
	return h + "°"
}
