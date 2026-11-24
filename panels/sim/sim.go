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
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/msfs"
	"github.com/irai/fshub/panels"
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
}

// Connect tries MSFS, then X-Plane. Both fail fast when not running.
func (h Hooks) Connect(ctx context.Context) (bus.SimPanel, error) {
	var sim fs.FlightSimulatorInterface
	if m, err := msfs.NewFS2020(); err == nil {
		sim = m
	} else if xplane.XplaneIsRunning() {
		x, err := xplane.NewXplane12Handler()
		if err != nil {
			return nil, err
		}
		sim = x
	} else {
		return nil, errors.New("sim: no simulator running")
	}
	p := New(sim)
	exts := h.Extensions
	if exts == nil {
		exts = DefaultExtensions()
	}
	for _, e := range exts {
		p.AddExtension(e)
	}
	return p, nil
}

// DefaultExtensions are the gateway services every sim panel runs.
func DefaultExtensions() []Extension {
	return []Extension{Coupler{}, Procs{}, EFB{}}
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

	mu      sync.Mutex
	prev    geo.LatLon
	prevT   time.Time
	gs, trk float64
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

// AddExtension adds an extension before the panel joins the bus.
func (p *Panel) AddExtension(e Extension) { p.exts = append(p.exts, e) }

// Descriptor implements bus.Panel.
func (p *Panel) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor(Type, bus.KindSim)
	d.Impl = "fshub sim (" + p.Sim.Name() + ")"
	d.Roles = []string{"sim"}
	for _, l := range []labels.Label{labels.GPSPosition, labels.Attitude, labels.AirData, labels.SimInfo, labels.ComNav,
		labels.Xpdr, labels.NavReceiver, labels.APState, labels.Engines, labels.LandingGear, labels.SimFlightPlan, labels.SimGPSLeg} {
		d.Publishes = append(d.Publishes, bus.LabelRate{Label: l, MaxHz: labels.Info(l).MaxHz})
	}
	d.Accepts = []labels.Cmd{labels.CmdSimSet, labels.CmdSimInc, labels.CmdSimSetString}
	d.Caps = []string{"sim." + p.Sim.Name()}
	for _, e := range p.exts {
		e.Describe(&d)
	}
	return d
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
	port.Serve(labels.CmdSimSet, p.simSet)
	port.Serve(labels.CmdSimInc, p.simInc)
	port.Serve(labels.CmdSimSetString, p.simSetString)
	for _, e := range p.exts {
		go e.Run(ctx, p, port)
	}
	tk := time.NewTicker(20 * time.Millisecond)
	defer tk.Stop()
	n := 0
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-p.done:
			return nil
		case <-tk.C:
		}
		n++
		p.publishFast(port)
		if n%5 == 0 { // 10 Hz
			p.publishSlow(port)
		}
	}
}

// Track returns ground speed (kt) and true track. It uses the simulator's
// flight model values when the handler reports them
// (fs.GroundVelocityReporter): working them out from successive positions
// jumps by several knots and degrees, because positions arrive at uneven
// times and MSFS sends them only after an 11 m change.
func (p *Panel) Track() (gs, trk float64) {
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

func (p *Panel) publishFast(port bus.Port) {
	h := p.Sim
	ci := h.GetCoreInstruments()
	fix := p.updateTrack(ci)
	gs, trk := p.Track()
	st := bus.Normal
	if !fix {
		st = bus.NoComputedData
	}
	w := h.GetWeather()
	port.Publish(labels.Attitude, st, fsconv.ToAttitude(ci).Append(nil))
	port.Publish(labels.AirData, st, fsconv.ToAirData(ci, w).Append(nil))
	port.Publish(labels.GPSPosition, st, fsconv.ToGPSPosition(ci, gs, trk, fix).Append(nil))
}

func (p *Panel) publishSlow(port bus.Port) {
	h := p.Sim
	ci := h.GetCoreInstruments()
	w := h.GetWeather()
	si := fsconv.ToSimInfo(ci, w, h.GetFlight(), h.Name(), h.IsFlying())
	si.EFB = efbUp.Load()
	port.Publish(labels.SimInfo, bus.Normal, si.Append(nil))
	r := h.GetRadio()
	port.Publish(labels.ComNav, bus.Normal, fsconv.ToComNav(r).Append(nil))
	port.Publish(labels.Xpdr, bus.Normal, fsconv.ToXpdr(r).Append(nil))
	port.Publish(labels.NavReceiver, bus.Normal, fsconv.ToNavReceiver(h.GetNavigation()).Append(nil))
	port.Publish(labels.APState, bus.Normal, fsconv.ToAPState(h.GetAutopilot()).Append(nil))
	port.Publish(labels.Engines, bus.Normal, []byte{}, fsconv.ToEngines(h.GetEngines())...)
	port.Publish(labels.LandingGear, bus.Normal, fsconv.ToLandingGear(h.GetLandingGear()).Append(nil))
	rec, legs := fsconv.ToSimFlightPlan(h.GetFlightPlan())
	port.Publish(labels.SimFlightPlan, bus.Normal, rec.Append(nil), legs...)
	if r, ok := h.(fs.GPSLegReporter); ok {
		port.Publish(labels.SimGPSLeg, bus.Normal, fsconv.ToSimGPSLeg(r.GPSLeg()).Append(nil))
	}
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
	return bus.Result{Status: labels.StatusError, Rec: []byte(err.Error())}
}

func (p *Panel) simSet(c bus.Cmd) bus.Result {
	s := labels.DecodeSimSet(c.Rec)
	v, ok := variable(s.Var)
	if !ok {
		return bus.Result{Status: labels.StatusUnsupported}
	}
	if err := p.Sim.FSSet(v, uint32(s.Index), s.Value); err != nil {
		return fail(err)
	}
	return bus.OK
}

func (p *Panel) simInc(c bus.Cmd) bus.Result {
	s := labels.DecodeSimSet(c.Rec)
	v, ok := variable(s.Var)
	if !ok {
		return bus.Result{Status: labels.StatusUnsupported}
	}
	if math.IsNaN(float64(s.Value)) {
		return bus.Result{Status: labels.StatusError}
	}
	if err := p.Sim.FSInc(v, uint32(s.Index), s.Value); err != nil {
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
