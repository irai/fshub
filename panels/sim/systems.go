package sim

import (
	"context"
	"errors"
	"log/slog"
	"math"
	"sort"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/msfs/bridge"
	"github.com/irai/fshub/panels/sim/aircraft"
)

// Systems publishes the aircraft's systems by neutral name (SYS_STATE) and
// serves SYS_SET and SYS_INC, through the aircraft profile that matches
// the loaded aircraft (panels/sim/aircraft). MSFS needs the fshub bridge
// (calculator code); X-Plane uses datarefs and commands. The profile is
// picked again when the aircraft changes. Like the rest of the gateway it
// keeps nothing that can't be rebuilt.
type Systems struct {
	// Dir holds the user's profile files; "" for the built-in only.
	Dir string
}

// CapSystems is advertised when the simulator can run aircraft profiles.
const CapSystems = "sim.systems"

// Describe implements Extension.
func (Systems) Describe(d *bus.Descriptor) {
	d.Publishes = append(d.Publishes, bus.LabelRate{Label: labels.SysState, MaxHz: labels.Info(labels.SysState).MaxHz})
	d.Accepts = append(d.Accepts, labels.CmdSysSet, labels.CmdSysInc)
}

// DescribeSim implements SimDescriber.
func (s Systems) DescribeSim(p *Panel, d *bus.Descriptor) {
	s.Describe(d)
	if _, ok := p.Sim.(calcSim); ok {
		d.Caps = append(d.Caps, CapSystems)
	} else if _, ok := p.Sim.(fs.DatarefIO); ok {
		d.Caps = append(d.Caps, CapSystems)
	}
}

// sysWriter is how a system is read and written in one simulator.
type sysWriter interface {
	watch(name string, b aircraft.Binding, fn func(float64)) (func(), bool)
	set(b aircraft.Binding, v float64) error
	inc(b aircraft.Binding, n int) error
}

var errNoBinding = errors.New("sim: the aircraft profile does not bind this system here")

type msfsSys struct{ cs calcSim }

func (m msfsSys) watch(name string, b aircraft.Binding, fn func(float64)) (func(), bool) {
	if b.MSFS == nil || b.MSFS.Read == "" {
		return nil, false
	}
	id, err := m.cs.WatchCalc(b.MSFS.Read, bridge.CalcNumber, 0.01, func(v bridge.CalcValue) { fn(v.Number) })
	if err != nil {
		slog.Debug("sim: system watch", "system", name, "error", err)
		return nil, false
	}
	return func() { m.cs.UnwatchCalc(id) }, true
}

func (m msfsSys) set(b aircraft.Binding, v float64) error {
	if b.MSFS == nil || b.MSFS.Write == "" {
		return errNoBinding
	}
	return m.cs.ExecCalc(aircraft.Code(b.MSFS.Write, v))
}

func (m msfsSys) inc(b aircraft.Binding, n int) error {
	if b.MSFS == nil || b.MSFS.Inc == "" {
		return errNoBinding
	}
	step := 1.0
	if n < 0 {
		step, n = -1, -n
	}
	codes := make([]string, n)
	for i := range codes {
		codes[i] = aircraft.Code(b.MSFS.Inc, step)
	}
	return m.cs.ExecCalc(codes...)
}

type xpSys struct{ io fs.DatarefIO }

func (x xpSys) watch(name string, b aircraft.Binding, fn func(float64)) (func(), bool) {
	if b.XPlane == nil || b.XPlane.Dataref == "" {
		return nil, false
	}
	id, err := x.io.WatchDataref(b.XPlane.Dataref, 5, func(v float32) { fn(float64(v)) })
	if err != nil {
		slog.Debug("sim: system watch", "system", name, "error", err)
		return nil, false
	}
	return func() { x.io.UnwatchDataref(id) }, true
}

func (x xpSys) set(b aircraft.Binding, v float64) error {
	xb := b.XPlane
	switch {
	case xb == nil:
		return errNoBinding
	case v >= 0.5 && xb.On != "":
		return x.io.RunCommand(xb.On)
	case v < 0.5 && xb.Off != "":
		return x.io.RunCommand(xb.Off)
	case xb.Dataref != "" && !xb.ReadOnly:
		return x.io.WriteDataref(xb.Dataref, float32(v))
	}
	return errNoBinding
}

func (x xpSys) inc(b aircraft.Binding, n int) error {
	xb := b.XPlane
	if xb == nil {
		return errNoBinding
	}
	cmd := xb.Up
	if n < 0 {
		cmd, n = xb.Down, -n
	}
	if cmd == "" {
		return errNoBinding
	}
	for i := 0; i < n; i++ {
		if err := x.io.RunCommand(cmd); err != nil {
			return err
		}
	}
	return nil
}

// sysState is the systems service while it runs.
type sysState struct {
	w     sysWriter
	files []aircraft.Profile

	mu      sync.Mutex
	prof    aircraft.Profile
	title   string
	stops   []func()
	values  map[uint16]float32
	changed bool
}

// Run implements Extension.
func (s Systems) Run(ctx context.Context, p *Panel, port bus.Port) {
	st := &sysState{values: map[uint16]float32{}}
	if cs, ok := p.Sim.(calcSim); ok {
		st.w = msfsSys{cs}
	} else if io, ok := p.Sim.(fs.DatarefIO); ok {
		st.w = xpSys{io}
	}
	if st.w == nil {
		unsupported := func(bus.Cmd) bus.Result { return bus.Result{Status: labels.StatusUnsupported} }
		port.Serve(labels.CmdSysSet, unsupported)
		port.Serve(labels.CmdSysInc, unsupported)
		<-ctx.Done()
		return
	}
	var errs []error
	if s.Dir != "" {
		st.files, errs = aircraft.Load(s.Dir)
		for _, err := range errs {
			slog.Warn("sim: aircraft profile", "error", err)
		}
	}
	title := func() string {
		if t, ok := p.Sim.(fs.AircraftTitler); ok {
			return t.AircraftTitle()
		}
		return ""
	}
	st.pick(title()) // before serving: commands need a profile
	port.Serve(labels.CmdSysSet, func(c bus.Cmd) bus.Result { return st.serve(c, false) })
	port.Serve(labels.CmdSysInc, func(c bus.Cmd) bus.Result { return st.serve(c, true) })
	defer st.unwatch()
	tk := time.NewTicker(100 * time.Millisecond)
	defer tk.Stop()
	lastPick := time.Now()
	for {
		select {
		case <-ctx.Done():
			return
		case <-p.done:
			return
		case now := <-tk.C:
			if now.Sub(lastPick) >= time.Second {
				lastPick = now
				st.pick(title())
			}
			st.publish(port)
		}
	}
}

// pick chooses the profile for the aircraft and watches its systems.
func (st *sysState) pick(title string) {
	st.mu.Lock()
	if st.prof.Systems != nil && title == st.title {
		st.mu.Unlock()
		return
	}
	st.mu.Unlock()
	st.unwatch()
	prof := aircraft.Choose(title, st.files)
	var stops []func()
	for name, b := range prof.Systems {
		num, ok := labels.SysByName(name)
		if !ok {
			continue
		}
		if stop, ok := st.w.watch(name, b, func(v float64) { st.update(num, v) }); ok {
			stops = append(stops, stop)
		}
	}
	st.mu.Lock()
	st.prof, st.title, st.stops = prof, title, stops
	st.values, st.changed = map[uint16]float32{}, true
	st.mu.Unlock()
	slog.Info("sim: aircraft profile", "profile", prof.Name, "aircraft", title, "systems", len(stops))
}

func (st *sysState) unwatch() {
	st.mu.Lock()
	stops := st.stops
	st.stops = nil
	st.mu.Unlock()
	for _, stop := range stops {
		stop()
	}
}

func (st *sysState) update(num uint16, v float64) {
	st.mu.Lock()
	defer st.mu.Unlock()
	if old, ok := st.values[num]; !ok || math.Abs(float64(old)-v) > 1e-3 {
		st.values[num] = float32(v)
		st.changed = true
	}
}

// publish sends the values when they changed (the bus adds the 1 Hz floor).
func (st *sysState) publish(port bus.Port) {
	st.mu.Lock()
	if !st.changed {
		st.mu.Unlock()
		return
	}
	nums := make([]uint16, 0, len(st.values))
	for n := range st.values {
		nums = append(nums, n)
	}
	sort.Slice(nums, func(i, j int) bool { return nums[i] < nums[j] })
	items := make([][]byte, len(nums))
	for i, n := range nums {
		items[i] = labels.SysItemRec{Num: n, Value: st.values[n]}.Append(nil)
	}
	name := st.prof.Name
	st.changed = false
	st.mu.Unlock()
	if name == "" {
		return
	}
	port.Publish(labels.SysState, bus.Normal, labels.SysStateRec{Profile: name}.Append(nil), items...)
}

func (st *sysState) serve(c bus.Cmd, inc bool) bus.Result {
	cmd := labels.DecodeSysSet(c.Rec)
	name, ok := labels.SysNameOf(cmd.Num)
	if !ok {
		return bus.Result{Status: labels.StatusUnsupported}
	}
	st.mu.Lock()
	b, ok := st.prof.Systems[name]
	st.mu.Unlock()
	if !ok {
		return bus.Result{Status: labels.StatusUnsupported}
	}
	var err error
	if inc {
		err = st.w.inc(b, steps(cmd.Value))
	} else {
		err = st.w.set(b, float64(cmd.Value))
	}
	if errors.Is(err, errNoBinding) {
		return bus.Result{Status: labels.StatusUnsupported}
	}
	if err != nil {
		return fail(err)
	}
	return bus.OK
}
