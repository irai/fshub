// Package sim is the sim panel (SIM#1): the gateway's connection to MSFS
// or X-Plane as a panel on the bus. It publishes the simulator's state as
// sensor labels and carries out SIM_* commands. Only the gateway instance
// runs it; the election starts and stops it (bus.SimHooks).
package sim

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/fsconv"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/airspace"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/msfs"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/cockpit"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim/navcache"
	"github.com/irai/fshub/simconnect"
	"github.com/irai/fshub/xplane"
)

// Type is the panel type name.
const Type = "fshub.sim"

func init() {
	panels.Register(panels.Info{Type: Type, Title: "Simulator connection", New: func(panels.Config) (bus.Panel, error) {
		return nil, errors.New("sim: the sim panel is created by the gateway election")
	}})
}

// Hooks connect the election to MSFS or X-Plane on this host.
type Hooks struct {
	// Extensions are added to every sim panel this creates (the coupler,
	// procedures, EFB): see AddExtension.
	Extensions []Extension
	// NoReal: never connect to MSFS or X-Plane (fshub -nosim). The demo
	// aircraft can still run.
	NoReal bool
	// DemoOn reports whether the demo aircraft is turned on for this
	// instance (nil = never). It is checked again while the demo flies, so
	// turning it off ends the demo.
	DemoOn func() bool
	// NewDemo builds the demo aircraft (panels/sim/demo).
	NewDemo func() fs.FlightSimulatorInterface
	// RealRunning reports whether MSFS or X-Plane is running on this host,
	// so a demo gateway steps down for it (nil = RealSimRunning).
	RealRunning func() bool
	// AircraftDir holds the user's aircraft profile files (Systems).
	AircraftDir string
	// NavCache returns the gateway's copy on disk of the simulator's
	// navigation database (Procs), or nil for none. It is called when a
	// sim panel is made, so the cache is opened only on a gateway.
	NavCache func() *navcache.Store
	// Airspace returns the airspace file of this host, or nil for none
	// (Airspace extension).
	Airspace func() *airspace.Set
	// ServoDir is the folder where the servos keep what they learn about
	// each aircraft (Servo.Dir), "" for none.
	ServoDir string
	// Waiting is told after each attempt to connect why a simulator that
	// runs on this host is not connected (cockpit.SimWaitFlight,
	// SimWaitAnswer), or "" (nil = not told).
	Waiting func(why string)
}

// waiting reports why to Waiting.
func (h Hooks) waiting(why string) {
	if h.Waiting != nil {
		h.Waiting(why)
	}
}

// simWait is why X-Plane, which did not answer on UDP, is not connected.
func simWait(i xplane.Idle) string {
	switch i {
	case xplane.NoFlight:
		return cockpit.SimWaitFlight
	case xplane.NoAnswer:
		return cockpit.SimWaitAnswer
	}
	return ""
}

// demoCheck is how often a running demo looks for a real simulator and
// for being turned off.
var demoCheck = 10 * time.Second

// Connect tries MSFS, then X-Plane, then the demo aircraft if it is turned
// on. MSFS and X-Plane fail fast when not running.
func (h Hooks) Connect(ctx context.Context) (bus.SimPanel, error) {
	return h.connect(ctx, true)
}

// ConnectReal tries MSFS, then X-Plane, never the demo aircraft. The
// election uses it to take the gateway from a demo aircraft on another
// instance (bus.RealSimHooks): the demo never runs while a real simulator
// is connected anywhere in the cockpit.
func (h Hooks) ConnectReal(ctx context.Context) (bus.SimPanel, error) {
	return h.connect(ctx, false)
}

func (h Hooks) connect(ctx context.Context, allowDemo bool) (bus.SimPanel, error) {
	var sim fs.FlightSimulatorInterface
	if !h.NoReal {
		if m, err := msfs.NewFS2020(); err == nil {
			sim = m
		} else if xplane.XplaneIsRunning() {
			x, err := xplane.NewXplane12Handler()
			if err != nil {
				return nil, err
			}
			sim = x
		}
	}
	demo := false
	if sim == nil && allowDemo && h.DemoOn != nil && h.NewDemo != nil && h.DemoOn() {
		sim, demo = h.NewDemo(), true
	}
	if sim == nil {
		if !h.NoReal && h.Waiting != nil {
			h.waiting(simWait(xplane.WhyIdle(ctx)))
		}
		return nil, errors.New("sim: no simulator running")
	}
	h.waiting("")
	p := New(sim)
	p.standIn = demo
	exts := h.Extensions
	if exts == nil {
		exts = DefaultExtensions()
	}
	for _, e := range exts {
		if s, ok := e.(Systems); ok && s.Dir == "" {
			e = Systems{Dir: h.AircraftDir}
		}
		if sv, ok := e.(Servo); ok && sv.Dir == "" {
			sv.Dir = h.ServoDir
			e = sv
		}
		if pr, ok := e.(Procs); ok && pr.Cache == nil && h.NavCache != nil {
			e = Procs{Cache: h.NavCache()}
		}
		if as, ok := e.(Airspace); ok && as.Source == nil {
			e = Airspace{Source: h.Airspace}
		}
		p.AddExtension(e)
	}
	if demo {
		go h.watchDemo(p)
	}
	return p, nil
}

// watchDemo ends the demo when it is turned off or a real simulator
// starts on this host. The sim panel then reports the connection lost, the
// gateway steps down, and the next election connects to the real one.
func (h Hooks) watchDemo(p *Panel) {
	realRunning := h.RealRunning
	if realRunning == nil {
		realRunning = RealSimRunning
	}
	tk := time.NewTicker(demoCheck)
	defer tk.Stop()
	for {
		select {
		case <-p.done:
			return
		case <-tk.C:
		}
		if !h.DemoOn() {
			slog.Info("sim: demo aircraft turned off")
			p.Sim.Close()
			return
		}
		if !h.NoReal && realRunning() {
			slog.Info("sim: a simulator started, ending the demo aircraft")
			p.Sim.Close()
			return
		}
	}
}

// RealSimRunning reports whether MSFS (its SimConnect port answers) or
// X-Plane is running on this host. It opens no lasting connection.
func RealSimRunning() bool {
	if c, err := simconnect.Open("fshub probe", simconnect.DefaultAddr); err == nil {
		c.Close()
		return true
	}
	return xplane.XplaneIsRunning()
}

// DefaultExtensions are the gateway services every sim panel runs.
func DefaultExtensions() []Extension {
	return []Extension{Coupler{}, Procs{}, EFB{}, Calc{}, Systems{}, Instructor{}, Servo{}, AFCSDisplay{}, Avsys{}, Actuators{}, Airspace{}}
}

// Extension adds behaviour to the sim panel: more commands, labels or
// capabilities (the GPS coupler, procedure fetch, EFB sync).
type Extension interface {
	// Describe adds to the sim panel's descriptor.
	Describe(d *bus.Descriptor)
	// Run runs alongside the sim panel until ctx ends.
	Run(ctx context.Context, p *Panel, port bus.Port)
}

// Panel is the sim panel.
type Panel struct {
	Sim    fs.FlightSimulatorInterface
	done   chan struct{}
	closed atomic.Bool
	exts   []Extension
	// actuators: the Actuators extension runs, so units of its systems
	// may not write those systems' variables directly (bypass)
	actuators bool
	// standIn: the simulator is the demo aircraft, which gives way to a
	// real simulator on any instance (bus.StandIn)
	standIn bool

	mu      sync.Mutex
	prev    geo.LatLon
	prevT   time.Time
	gs, trk float64
	// GPS receiver failures set by the instructor (sensors.go)
	gpsNoSBAS, gpsNoIntegrity bool

	// markerMuted: the audio actuator has the marker sound off until the
	// signal ends (audio.go)
	markerMuted atomic.Bool

	wqOnce sync.Once
	wq     *writeQueue // write coalescing (writes.go)

	// link rates (LinkRates), from the handler's counters once a second
	lastStats fs.LinkStats
	lastAt    time.Time
	rates     LinkRates
}

// LinkRates is the traffic between the gateway and the simulator, per
// second, over the last second: fshub's load on the simulator.
type LinkRates struct {
	RxHz, TxHz     float64            // messages
	RxKBps, TxKBps float64            // kilobytes
	Groups         map[string]float64 // data updates per group
	At             time.Time
}

// LinkRates returns the latest rates. ok is false when the simulator
// handler does not count its traffic (fs.LinkStatsReporter).
func (p *Panel) LinkRates() (LinkRates, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.rates, !p.rates.At.IsZero()
}

// updateRates turns the handler's counters into rates.
func (p *Panel) updateRates(now time.Time) {
	r, ok := p.Sim.(fs.LinkStatsReporter)
	if !ok {
		return
	}
	st := r.LinkStats()
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.lastAt.IsZero() {
		dt := now.Sub(p.lastAt).Seconds()
		if dt > 0 {
			lr := LinkRates{At: now, Groups: map[string]float64{},
				RxHz: float64(st.RxMsgs-p.lastStats.RxMsgs) / dt, TxHz: float64(st.TxMsgs-p.lastStats.TxMsgs) / dt,
				RxKBps: float64(st.RxBytes-p.lastStats.RxBytes) / dt / 1024, TxKBps: float64(st.TxBytes-p.lastStats.TxBytes) / dt / 1024}
			for g, n := range st.Groups {
				lr.Groups[g] = float64(n-p.lastStats.Groups[g]) / dt
			}
			p.rates = lr
		}
	}
	p.lastStats, p.lastAt = st, now
}

// New wraps a connected simulator and starts its dispatch loop.
func New(sim fs.FlightSimulatorInterface) *Panel {
	p := &Panel{Sim: sim, done: make(chan struct{})}
	go func() {
		defer close(p.done)
		if err := sim.ListenAndServe(); err != nil && !p.closed.Load() {
			slog.Error("sim: simulator connection ended", "sim", sim.Name(), "error", err)
		}
	}()
	return p
}

// StandIn implements bus.StandIn: true when the simulator is the demo
// aircraft.
func (p *Panel) StandIn() bool { return p.standIn }

// AddExtension adds an extension before the panel joins the bus.
func (p *Panel) AddExtension(e Extension) {
	p.exts = append(p.exts, e)
	if _, ok := e.(Actuators); ok {
		p.actuators = true
	}
}

// Descriptor implements bus.Panel.
func (p *Panel) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor(Type, bus.KindSim)
	d.Impl = "fshub sim (" + p.Sim.Name() + ")"
	d.Roles = []string{"sim"}
	// position, attitude and air data come from its sensor panels
	// (Companions)
	for _, l := range []labels.Label{labels.SimInfo, labels.ComNav,
		labels.Xpdr, labels.NavReceiver, labels.APState, labels.Engines, labels.LandingGear, labels.SimFlightPlan, labels.SimGPSLeg, labels.Traffic, labels.Airframe} {
		d.Publishes = append(d.Publishes, bus.LabelRate{Label: l, MaxHz: labels.Info(l).MaxHz})
	}
	d.Accepts = []labels.Cmd{labels.CmdSimSet, labels.CmdSimInc, labels.CmdSimSetString}
	d.Caps = []string{"sim." + p.Sim.Name()}
	if _, ok := p.Sim.(fs.TrafficReporter); ok {
		d.Caps = append(d.Caps, CapTraffic)
	}
	if _, ok := p.Sim.(fs.AudioPanel); ok {
		d.Publishes = append(d.Publishes, bus.LabelRate{Label: labels.Audio, MaxHz: labels.Info(labels.Audio).MaxHz})
	}
	for _, e := range p.exts {
		if sd, ok := e.(SimDescriber); ok {
			sd.DescribeSim(p, &d)
		} else {
			e.Describe(&d)
		}
	}
	return d
}

// Capabilities the sim panel advertises only when its simulator has the
// service, so panels gate features on them, never on the simulator's name.
const (
	CapTraffic      = "sim.traffic"          // TRAFFIC from the simulator
	CapCalc         = "sim.calc"             // SIM_CALC runs (MSFS with the bridge)
	CapAirportList  = "nav.airport_list"     // the facility object with every airport
	CapWaypointList = navbus.CapWaypointList // the facility object with every waypoint
	CapNavaidList   = navbus.CapNavaidList   // the facility object with every navaid
)

// SimDescriber is an Extension whose description depends on what the
// simulator can do; the sim panel calls DescribeSim instead of Describe.
type SimDescriber interface {
	DescribeSim(p *Panel, d *bus.Descriptor)
}

// Connected implements bus.SimPanel.
func (p *Panel) Connected() bool {
	if p.closed.Load() {
		return false
	}
	select {
	case <-p.done:
		return false
	default:
		return true
	}
}

// Close implements bus.SimPanel.
func (p *Panel) Close() error {
	if p.closed.Swap(true) {
		return nil
	}
	return p.Sim.Close()
}

// Run implements bus.Panel.
func (p *Panel) Run(ctx context.Context, port bus.Port) error {
	// a unit of a system reaches it through its command label: refused here
	gate := func(fn func(bus.Cmd) bus.Result, index func(bus.Cmd) (uint16, uint8)) func(bus.Cmd) bus.Result {
		return func(c bus.Cmd) bus.Result {
			if num, idx := index(c); p.bypass(port, c.From, num, idx) {
				return bus.Result{Status: labels.StatusRefused}
			}
			return fn(c)
		}
	}
	setIndex := func(c bus.Cmd) (uint16, uint8) { s := labels.DecodeSimSet(c.Rec); return s.Var, s.Index }
	port.Serve(labels.CmdSimSet, gate(p.simSet, setIndex))
	port.Serve(labels.CmdSimInc, gate(p.simInc, setIndex))
	port.Serve(labels.CmdSimSetString, gate(p.simSetString, func(c bus.Cmd) (uint16, uint8) {
		s := labels.DecodeSimSetString(c.Rec)
		return s.Var, s.Index
	}))
	for _, e := range p.exts {
		go e.Run(ctx, p, port)
	}
	ch := p.changes(100 * time.Millisecond)
	defer ch.Stop()
	tk := time.NewTicker(time.Second)
	defer tk.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-p.done:
			return nil
		case <-ch.C():
			if ch.Due() {
				p.publishSlow(port)
			}
		case now := <-tk.C:
			p.updateRates(now)
			p.updateDemand(port)
		}
	}
}

// changeGate paces a publisher: with a handler that counts its updates
// (fs.ChangeCounter), Due is true only when something arrived since the
// last publish, or a second has passed (the labels' minimum rate). Without
// one (the demo aircraft), every tick.
type changeGate struct {
	tk     *time.Ticker
	cc     fs.ChangeCounter
	counts bool
	seen   uint64
	last   time.Time
}

func (p *Panel) changes(every time.Duration) *changeGate {
	cc, ok := p.Sim.(fs.ChangeCounter)
	return &changeGate{tk: time.NewTicker(every), cc: cc, counts: ok}
}

// C is the gate's ticker.
func (g *changeGate) C() <-chan time.Time { return g.tk.C }

// Due reports whether to publish now.
func (g *changeGate) Due() bool {
	now := time.Now()
	if g.counts {
		seq := g.cc.Changes()
		if seq == g.seen && now.Sub(g.last) < time.Second {
			return false
		}
		g.seen = seq
	}
	g.last = now
	return true
}

func (g *changeGate) Stop() { g.tk.Stop() }

// groupLabels says which labels each simulator data group feeds. A group
// is asked for at the highest maximum rate of its wanted labels, and at
// least once a second (other state, such as the coupler's heading, comes
// from it too). Traffic alone stops when nobody shows it.
var groupLabels = []struct {
	group  string
	labels []labels.Label
}{
	{fs.GroupCore, []labels.Label{labels.Attitude, labels.AirData, labels.GPSPosition}},
	{fs.GroupAircraft, nil},
	{fs.GroupEngine, []labels.Label{labels.Engines, labels.Airframe}}, // MSFS reads the airframe with the engines
	{fs.GroupRadio, []labels.Label{labels.ComNav, labels.Xpdr}},
	{fs.GroupAudio, []labels.Label{labels.Audio}},
	{fs.GroupAutopilot, []labels.Label{labels.APState}},
	{fs.GroupGear, []labels.Label{labels.LandingGear}},
	{fs.GroupWeather, []labels.Label{labels.SimInfo}},
	{fs.GroupNavigation, []labels.Label{labels.NavReceiver}},
	{fs.GroupFlightPlan, []labels.Label{labels.SimFlightPlan}},
	{fs.GroupGPSLeg, []labels.Label{labels.SimGPSLeg}},
	{fs.GroupTraffic, []labels.Label{labels.Traffic}},
}

// Demand returns the rate each data group is wanted at, from which labels
// any panel subscribes to.
func Demand(wanted func(labels.Label) bool) map[string]float64 {
	out := map[string]float64{}
	for _, g := range groupLabels {
		hz := 1.0
		if g.group == fs.GroupTraffic {
			hz = 0
		}
		for _, l := range g.labels {
			if wanted(l) {
				if r := float64(labels.Info(l).MaxHz); r > hz {
					hz = r
				}
			}
		}
		out[g.group] = hz
	}
	return out
}

// updateDemand tells the simulator handler how often to send each group.
func (p *Panel) updateDemand(port bus.Port) {
	ds, ok := p.Sim.(fs.DemandSetter)
	if !ok {
		return
	}
	dp, ok := port.(bus.DemandPort)
	if !ok {
		return
	}
	for g, hz := range Demand(dp.Wanted) {
		ds.SetDemand(g, hz)
	}
}

// minTrackKt is the ground speed below which a track means nothing: the
// velocity of a stopped aircraft is noise, and its direction turns at
// random (X-Plane's hpath does), so the navigators' maps and track fields
// spin.
const minTrackKt = 2

// Track returns ground speed (kt) and true track. It uses the simulator's
// flight model values when the handler reports them
// (fs.GroundVelocityReporter): working them out from successive positions
// jumps by several knots and degrees, because positions arrive at uneven
// times and MSFS sends them only after an 11 m change. Below minTrackKt the
// track is the true heading, which is steady on the ground and right after
// the aircraft is moved.
func (p *Panel) Track() (gs, trk float64) {
	gs, trk = p.rawTrack()
	if gs < minTrackKt {
		trk = geo.Norm360(p.Sim.GetCoreInstruments().HeadingIndicatorTrue)
	}
	return gs, trk
}

func (p *Panel) rawTrack() (gs, trk float64) {
	if r, ok := p.Sim.(fs.GroundVelocityReporter); ok {
		if gs, trk, ok := r.GroundVelocity(); ok {
			return gs, trk
		}
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.gs, p.trk
}

func (p *Panel) updateTrack(ci fs.CoreInstruments) bool {
	pos := geo.LatLon{Lat: ci.Latitude, Lon: ci.Longitude}
	if pos.Lat == 0 && pos.Lon == 0 {
		return false
	}
	now := time.Now()
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.prevT.IsZero() {
		if dt := now.Sub(p.prevT).Hours(); dt > 0.2/3600 {
			d := geo.Distance(p.prev, pos)
			if gs := d / dt; gs < 1000 {
				p.gs = 0.7*p.gs + 0.3*gs
			}
			if d > 0.002 {
				p.trk = geo.Bearing(p.prev, pos)
			}
			p.prev, p.prevT = pos, now
		}
	} else {
		p.prev, p.prevT = pos, now
	}
	return true
}

func (p *Panel) publishSlow(port bus.Port) {
	h := p.Sim
	ci := h.GetCoreInstruments()
	w := h.GetWeather()
	si := fsconv.ToSimInfo(ci, w, h.GetFlight(), h.Name(), h.IsFlying())
	si.EFB = efbUp.Load()
	if pz, ok := h.(fs.Pauser); ok {
		si.Paused = pz.Paused()
	}
	if lr, ok := p.LinkRates(); ok {
		si.SimRxHz, si.SimTxHz = float32(lr.RxHz), float32(lr.TxHz)
	}
	port.Publish(labels.SimInfo, bus.Normal, si.Append(nil))
	r := h.GetRadio()
	port.Publish(labels.ComNav, bus.Normal, fsconv.ToComNav(r).Append(nil))
	port.Publish(labels.Xpdr, bus.Normal, fsconv.ToXpdr(r).Append(nil))
	if a, ok := h.(fs.AudioPanel); ok {
		if st, ok := a.Audio(); ok {
			port.Publish(labels.Audio, bus.Normal, fsconv.ToAudio(st, p.markerMuted.Load()).Append(nil))
		}
	}
	port.Publish(labels.NavReceiver, bus.Normal, fsconv.ToNavReceiver(h.GetNavigation()).Append(nil))
	port.Publish(labels.APState, bus.Normal, fsconv.ToAPState(h.GetAutopilot()).Append(nil))
	port.Publish(labels.Engines, bus.Normal, []byte{}, fsconv.ToEngines(h.GetEngines())...)
	port.Publish(labels.LandingGear, bus.Normal, fsconv.ToLandingGear(h.GetLandingGear()).Append(nil))
	rec, legs := fsconv.ToSimFlightPlan(h.GetFlightPlan())
	port.Publish(labels.SimFlightPlan, bus.Normal, rec.Append(nil), legs...)
	// a hidden leg (fshub overrides the sim GPS) is not sent: readers keep
	// the leg they have, where an invalid leg would mean the sim plan was
	// removed (navbus.SimLeg)
	if r, ok := h.(fs.GPSLegReporter); ok {
		if leg := r.GPSLeg(); !leg.Hidden {
			port.Publish(labels.SimGPSLeg, bus.Normal, fsconv.ToSimGPSLeg(leg).Append(nil))
		}
	}
	// airframe: only once the handler has values, so the label stays
	// absent (dashes on engine displays) for simulators without them
	if r, ok := h.(fs.AirframeReporter); ok {
		if a, ok := r.Airframe(); ok {
			port.Publish(labels.Airframe, bus.Normal, fsconv.ToAirframe(a).Append(nil))
		}
	}
	// traffic: no computed data (no traffic source) while the handler has no
	// current list, and while the pilot has traffic switched off. It has to
	// be said: the bus sends the last list again until there is a new one.
	if r, ok := h.(fs.TrafficReporter); ok {
		ts, ok := r.Traffic()
		if ok && cockpit.Current(port).DataOn(panels.DataTraffic, panels.SourceSimulator) {
			port.Publish(labels.Traffic, bus.Normal, []byte{}, fsconv.ToTraffic(ts, ci.Latitude, ci.Longitude)...)
		} else {
			port.Publish(labels.Traffic, bus.NoComputedData, []byte{})
		}
	}
}

// bypass reports whether a SIM_* command is a unit writing its own
// system's variable to the simulator directly. A unit changes its system
// through its command label, so that every unit of the system sees the
// change and only the primary's reaches the simulator (panels/avsys); a
// direct write would go round both. The command is refused only when:
//
//   - the variable belongs to a function (COM, NAV, XPDR, the autopilot's
//     controls) the sender is a unit of;
//   - the gateway runs that system for the aircraft;
//   - for a radio, the index names the sender's own system. Index 0 is
//     "the radio the audio panel has selected", and another system's radio
//     is not the sender's: both are the pilot's hand in the simulator.
//
// A panel that is no unit of the function (a switch box, a panel from
// before systems) is the pilot's hand too: its write goes through, and the
// units follow the simulator's read-back.
func (p *Panel) bypass(port bus.Port, from bus.Addr, num uint16, index uint8) bool {
	name, ok := labels.SimVarName(num)
	if !ok {
		return false
	}
	fn, ok := avsys.VarFunction(name)
	if !ok {
		return false
	}
	sender, ok := port.Directory().Get(from)
	if !ok || !sender.HasRole(avsys.Role(fn)) {
		return false
	}
	n := avsys.Number(cockpit.Current(port), sender, fn)
	if (fn == avsys.COM || fn == avsys.NAV) && int(index) != n {
		return false
	}
	// only where this sim panel runs the system's actuator
	if !p.actuators {
		return false
	}
	for _, s := range aircraftSystems(p.Sim) {
		if s.Fn == fn && s.N == n {
			return true
		}
	}
	return false
}

func variable(num uint16) (fs.Variable, bool) {
	name, ok := labels.SimVarName(num)
	if !ok {
		return fs.InvalidVariable, false
	}
	v := fs.FindVariable(name)
	return v, v != fs.InvalidVariable
}

func fail(err error) bus.Result {
	if errors.Is(err, fs.ErrUnsupported) {
		return bus.Result{Status: labels.StatusUnsupported, Rec: []byte(err.Error())}
	}
	return bus.Result{Status: labels.StatusError, Rec: []byte(err.Error())}
}

func (p *Panel) simSet(c bus.Cmd) bus.Result {
	s := labels.DecodeSimSet(c.Rec)
	v, ok := variable(s.Var)
	if !ok {
		return bus.Result{Status: labels.StatusUnsupported}
	}
	if math.IsNaN(float64(s.Value)) {
		return bus.Result{Status: labels.StatusError}
	}
	if err := p.writes().set(v, uint32(s.Index), s.Value); err != nil {
		return fail(err)
	}
	return bus.OK
}

// simInc serves SIM_INC. The value is a signed number of steps (a knob
// that turned three detents sends 3); less than one step counts as one.
func (p *Panel) simInc(c bus.Cmd) bus.Result {
	s := labels.DecodeSimSet(c.Rec)
	v, ok := variable(s.Var)
	if !ok {
		return bus.Result{Status: labels.StatusUnsupported}
	}
	if math.IsNaN(float64(s.Value)) {
		return bus.Result{Status: labels.StatusError}
	}
	if err := p.writes().inc(v, uint32(s.Index), steps(s.Value)); err != nil {
		return fail(err)
	}
	return bus.OK
}

func (p *Panel) simSetString(c bus.Cmd) bus.Result {
	s := labels.DecodeSimSetString(c.Rec)
	v, ok := variable(s.Var)
	if !ok {
		return bus.Result{Status: labels.StatusUnsupported}
	}
	if err := p.Sim.FSSetString(v, uint32(s.Index), s.Value); err != nil {
		return fail(err)
	}
	return bus.OK
}
