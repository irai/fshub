package avsys

import (
	"context"
	"log/slog"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
)

// Controls is how a panel changes the simulator's radios, transponder,
// audio panel and autopilot. A panel calls Set, Inc and SetString with a simulator variable
// name, as it would send SIM_SET and SIM_INC. Controls sorts the calls:
//
//   - a variable of a function the panel is a unit of (COM, NAV, XPDR, the
//     autopilot's controls) becomes a change to that system's shared state,
//     which reaches the simulator through the system's primary;
//   - any other variable goes to the sim panel as a SIM_* command, in the
//     order sent.
//
// So a panel written against simulator variables is a proper unit of its
// systems without knowing the rules. The panel lists its functions in
// NewControls, adds them to its descriptor with Describe, and calls Start
// from Run.
type Controls struct {
	// Name prefixes log messages ("gtn635").
	Name string

	com   *Unit[Radio]
	nav   *Unit[Radio]
	xpdr  *Unit[Xpdr]
	apc   *Unit[APCtl]
	audio *Unit[Audio]

	mu   sync.Mutex
	port bus.Port
	q    chan simCmd
}

type simCmd struct {
	id  labels.Cmd
	rec []byte
}

// tickEvery is how often the units adopt, follow and send.
const tickEvery = 100 * time.Millisecond

// NewControls returns the controls of a panel that is a unit of the given
// functions (COM, NAV, XPDR, APC, AUDIO).
func NewControls(name string, fns ...string) *Controls {
	c := &Controls{Name: name}
	for _, fn := range fns {
		switch fn {
		case COM:
			c.com = NewComUnit()
		case NAV:
			c.nav = NewNavUnit()
		case XPDR:
			c.xpdr = NewXpdrUnit()
		case APC:
			c.apc = NewAPCUnit()
		case AUDIO:
			c.audio = NewAudioUnit()
		}
	}
	return c
}

// Describe adds the roles and labels of the panel's units to its
// descriptor.
func (c *Controls) Describe(d *bus.Descriptor) {
	if c.com != nil {
		c.com.Describe(d)
	}
	if c.nav != nil {
		c.nav.Describe(d)
	}
	if c.xpdr != nil {
		c.xpdr.Describe(d)
	}
	if c.apc != nil {
		c.apc.Describe(d)
	}
	if c.audio != nil {
		c.audio.Describe(d)
	}
}

// Start connects the controls to the bus and runs them until ctx ends.
// Calls made before Start are dropped.
func (c *Controls) Start(ctx context.Context, port bus.Port) {
	q := make(chan simCmd, 64)
	c.mu.Lock()
	c.port, c.q = port, q
	c.mu.Unlock()
	if c.com != nil {
		c.com.Start(port)
	}
	if c.nav != nil {
		c.nav.Start(port)
	}
	if c.xpdr != nil {
		c.xpdr.Start(port)
	}
	if c.apc != nil {
		c.apc.Start(port)
	}
	if c.audio != nil {
		c.audio.Start(port)
	}
	go func() {
		var lastErr time.Time
		for {
			select {
			case <-ctx.Done():
				return
			case m := <-q:
				cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
				// a knob the simulator has no use for would log every detent
				if _, err := port.Command(cctx, bus.ToRole("sim"), m.id, m.rec); err != nil && time.Since(lastErr) > 10*time.Second {
					lastErr = time.Now()
					slog.Error(c.Name+": simulator command", "cmd", labels.CmdName(m.id), "error", err)
				}
				cancel()
			}
		}
	}()
	go func() {
		tk := time.NewTicker(tickEvery)
		defer tk.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case now := <-tk.C:
				c.Tick(now)
			}
		}
	}()
}

// Tick runs the units once. Start does this ten times a second; tests call
// it directly.
func (c *Controls) Tick(now time.Time) {
	if c.com != nil {
		c.com.Tick(now)
	}
	if c.nav != nil {
		c.nav.Tick(now)
	}
	if c.xpdr != nil {
		c.xpdr.Tick(now)
	}
	if c.apc != nil {
		c.apc.Tick(now)
	}
	if c.audio != nil {
		c.audio.Tick(now)
	}
}

// Send queues a command for the sim panel. Commands go out in order, on
// one goroutine, without blocking the caller.
func (c *Controls) Send(id labels.Cmd, rec []byte) {
	c.mu.Lock()
	q := c.q
	c.mu.Unlock()
	if q == nil {
		return
	}
	select {
	case q <- simCmd{id, rec}:
	default:
		slog.Warn(c.Name+": simulator command queue full", "cmd", labels.CmdName(id))
	}
}

func simVar(name string) uint16 { v, _ := labels.SimVarByName(name); return v }

// Set sets a simulator variable (SIM_SET), through the panel's unit when
// the variable belongs to one of its systems.
func (c *Controls) Set(name string, index int, v float32) {
	if c.set(name, index, v) {
		return
	}
	c.Send(labels.CmdSimSet, labels.SimSetCmd{Var: simVar(name), Index: uint8(index), Value: v}.Append(nil))
}

// Inc steps a simulator variable n times, negative down (SIM_INC), through
// the panel's unit when the variable belongs to one of its systems.
func (c *Controls) Inc(name string, index, n int) {
	if n == 0 || c.inc(name, index, n) {
		return
	}
	c.Send(labels.CmdSimInc, labels.SimSetCmd{Var: simVar(name), Index: uint8(index), Value: float32(n)}.Append(nil))
}

// SetString sets a string simulator variable (SIM_SET_STRING), through the
// panel's unit when the variable belongs to one of its systems.
func (c *Controls) SetString(name string, index int, v string) {
	if name == "TRANSPONDER_STATE" && managed(c.xpdr, index) {
		c.xpdr.Edit(func(x Xpdr) Xpdr { x.Mode = v; return x })
		return
	}
	c.Send(labels.CmdSimSetString, labels.SimSetStringCmd{Var: simVar(name), Index: uint8(index), Value: v}.Append(nil))
}

// Take hands Controls a SIM_SET, SIM_INC or SIM_SET_STRING command the
// panel was about to send. It reports whether a unit took it: the variable
// belongs to one of the panel's systems and became a change to that
// system's state. When it reports false the panel sends the command itself.
// This is how a panel or an adapter that builds raw commands (CSV hardware,
// MobiFlight boards) becomes a proper unit.
func (c *Controls) Take(id labels.Cmd, rec []byte) bool {
	switch id {
	case labels.CmdSimSet:
		s := labels.DecodeSimSet(rec)
		name, ok := labels.SimVarName(s.Var)
		return ok && c.set(name, int(s.Index), s.Value)
	case labels.CmdSimInc:
		s := labels.DecodeSimSet(rec)
		name, ok := labels.SimVarName(s.Var)
		n := int(math.Round(float64(s.Value)))
		switch {
		case n == 0 && s.Value > 0:
			n = 1
		case n == 0 && s.Value < 0:
			n = -1
		}
		return ok && n != 0 && c.inc(name, int(s.Index), n)
	case labels.CmdSimSetString:
		s := labels.DecodeSimSetString(rec)
		name, ok := labels.SimVarName(s.Var)
		if ok && name == "TRANSPONDER_STATE" && managed(c.xpdr, int(s.Index)) {
			c.xpdr.Edit(func(x Xpdr) Xpdr { x.Mode = s.Value; return x })
			return true
		}
	}
	return false
}

// Toggle presses an autopilot mode key: the mode goes on if it is off and
// off if it is on. For a variable that is not an autopilot mode of one of
// the panel's systems it is Set with 1, which the simulators take as a
// press.
func (c *Controls) Toggle(name string, index int) {
	if bit, ok := apModeVars[name]; ok && managed(c.apc, 0) {
		if c.apc.Known() {
			c.apc.Edit(func(a APCtl) APCtl { a.Modes ^= bit; return a })
		}
		return
	}
	c.Set(name, index, 1)
}

// managed reports whether a unit takes a variable with this index: the
// panel has the unit, the gateway runs systems for its function, and the
// index is the unit's system or 0 ("the panel's own", for functions whose
// variables carry no system number).
func managed[T State[T]](u *Unit[T], index int) bool {
	if u == nil || u.getPort() == nil || u.Direct() {
		return false
	}
	return index == 0 || index == u.System()
}

// FunctionsOf returns the functions whose variables appear in names, in
// the order of Functions: what a panel that writes those variables is a
// unit of.
func FunctionsOf(names ...string) []string {
	has := map[string]bool{}
	for _, n := range names {
		if fn, ok := VarFunction(strings.ToUpper(strings.TrimSpace(n))); ok {
			has[fn] = true
		}
	}
	var out []string
	for _, fn := range Functions {
		if has[fn] {
			out = append(out, fn)
		}
	}
	return out
}

// AllControls are the functions a panel that can write any simulator
// variable (CSV hardware, the X-Plane UDP facade) is a unit of. They are no
// audio panel: their one audio variable, COM_RADIO_ACTIVE_TOGGLE, goes to the
// simulator as the pilot's hand there, and the audio panels follow.
var AllControls = []string{APC, COM, NAV, XPDR}

// apModeVars are the autopilot mode variables and their control bits.
var apModeVars = map[string]uint16{
	"AP_MASTER": labels.APModeMaster, "AP_FLIGHT_DIR_HOLD": labels.APModeFD, "AP_HEADING_HOLD": labels.APModeHDG,
	"AP_NAV_HOLD": labels.APModeNAV, "AP_APPROACH_HOLD": labels.APModeAPR, "AP_ALTITUDE_HOLD": labels.APModeALT,
	"AP_VERTICAL_SPEED_HOLD": labels.APModeVS, "AP_FLC_HOLD": labels.APModeFLC,
}

// VarFunction returns the function a simulator variable belongs to: the
// variables a unit of that function changes through its system, never with
// a SIM_* command. ok is false for a variable that belongs to no system
// (switches, lights, levers).
func VarFunction(name string) (fn string, ok bool) {
	switch name {
	case "COM_RADIO_STANDBY_SWAP", "COM_RADIO_STANDBY_SET", "COM_RADIO_FREQ_WHOLE", "COM_RADIO_FREQ_FRACT":
		return COM, true
	case "NAV_RADIO_STANDBY_SWAP", "NAV_RADIO_STANDBY_SET", "NAV_RADIO_FREQ_WHOLE", "NAV_RADIO_FREQ_FRACT":
		return NAV, true
	case "TRANSPONDER", "TRANSPONDER_STATE", "TRANSPONDER_IDENT",
		"TRANSPONDER_DIGIT_1", "TRANSPONDER_DIGIT_2", "TRANSPONDER_DIGIT_3", "TRANSPONDER_DIGIT_4":
		return XPDR, true
	case "HEADING_BUG", "AP_ALTITUDE", "AP_VERTICAL_SPEED", "AP_AIRSPEED":
		return APC, true
	case "COM_RADIO_ACTIVE_TOGGLE":
		return AUDIO, true
	}
	if _, ok := apModeVars[name]; ok {
		return APC, true
	}
	return "", false
}

func (c *Controls) set(name string, index int, v float32) bool {
	val := int(math.Round(float64(v)))
	switch name {
	case "COM_RADIO_STANDBY_SWAP":
		return stepRadio(c.com, index, func(r Radio) Radio { r.Active, r.Standby = r.Standby, r.Active; return r })
	case "COM_RADIO_STANDBY_SET":
		return editRadio(c.com, index, func(r Radio) Radio { r.Standby = val; return r })
	case "NAV_RADIO_STANDBY_SWAP":
		return stepRadio(c.nav, index, func(r Radio) Radio { r.Active, r.Standby = r.Standby, r.Active; return r })
	case "NAV_RADIO_STANDBY_SET":
		return editRadio(c.nav, index, func(r Radio) Radio { r.Standby = val; return r })
	case "TRANSPONDER":
		if !managed(c.xpdr, index) {
			return false
		}
		c.xpdr.Edit(func(x Xpdr) Xpdr { x.Code = val; return x })
		return true
	case "TRANSPONDER_IDENT":
		if !managed(c.xpdr, index) {
			return false
		}
		c.xpdr.Edit(func(x Xpdr) Xpdr { x.Ident++; return x })
		return true
	case "COM_RADIO_ACTIVE_TOGGLE":
		if !managed(c.audio, 0) {
			return false
		}
		if c.audio.Known() {
			c.audio.Edit(func(a Audio) Audio {
				if a.Transmitter() == 1 {
					return a.SelectMic(2)
				}
				return a.SelectMic(1)
			})
		}
		return true
	}
	if !managed(c.apc, 0) {
		return false
	}
	if bit, ok := apModeVars[name]; ok {
		c.apc.Edit(func(a APCtl) APCtl {
			a.Modes &^= bit
			if v > 0 {
				a.Modes |= bit
			}
			return a
		})
		return true
	}
	switch name {
	case "HEADING_BUG":
		c.apc.Edit(func(a APCtl) APCtl { a.Heading = ((val % 360) + 360) % 360; return a })
	case "AP_ALTITUDE":
		c.apc.Edit(func(a APCtl) APCtl { a.Altitude = max(0, val); return a })
	case "AP_VERTICAL_SPEED":
		c.apc.Edit(func(a APCtl) APCtl { a.VS = val; return a })
	case "AP_AIRSPEED":
		c.apc.Edit(func(a APCtl) APCtl { a.IAS = max(0, val); return a })
	default:
		return false
	}
	return true
}

// Steps of the autopilot references, as the simulators step them.
const (
	altStepFt = 100
	vsStepFPM = 100
)

func (c *Controls) inc(name string, index, n int) bool {
	switch name {
	case "COM_RADIO_FREQ_WHOLE":
		return stepRadio(c.com, index, func(r Radio) Radio { r.Standby = ComStep(r.Standby, n, true); return r })
	case "COM_RADIO_FREQ_FRACT":
		return stepRadio(c.com, index, func(r Radio) Radio { r.Standby = ComStep(r.Standby, n, false); return r })
	case "NAV_RADIO_FREQ_WHOLE":
		return stepRadio(c.nav, index, func(r Radio) Radio { r.Standby = NavStep(r.Standby, n, true); return r })
	case "NAV_RADIO_FREQ_FRACT":
		return stepRadio(c.nav, index, func(r Radio) Radio { r.Standby = NavStep(r.Standby, n, false); return r })
	case "TRANSPONDER_DIGIT_1", "TRANSPONDER_DIGIT_2", "TRANSPONDER_DIGIT_3", "TRANSPONDER_DIGIT_4":
		if !managed(c.xpdr, index) {
			return false
		}
		digit, _ := strconv.Atoi(name[len(name)-1:])
		if c.xpdr.Known() {
			c.xpdr.Edit(func(x Xpdr) Xpdr { x.Code = StepDigit(x.Code, digit, n); return x })
		}
		return true
	}
	if !managed(c.apc, 0) {
		return false
	}
	if _, ok := VarFunction(name); ok && !c.apc.Known() {
		return true // a step from a reference not known yet: dropped
	}
	switch name {
	case "HEADING_BUG":
		c.apc.Edit(func(a APCtl) APCtl { a.Heading = (((a.Heading + n) % 360) + 360) % 360; return a })
	case "AP_ALTITUDE":
		c.apc.Edit(func(a APCtl) APCtl { a.Altitude = max(0, a.Altitude+n*altStepFt); return a })
	case "AP_VERTICAL_SPEED":
		c.apc.Edit(func(a APCtl) APCtl { a.VS += n * vsStepFPM; return a })
	case "AP_AIRSPEED":
		c.apc.Edit(func(a APCtl) APCtl { a.IAS = max(0, a.IAS+n); return a })
	default:
		return false
	}
	return true
}

// editRadio changes a radio unit's state. The index must name the unit's
// own system: with index 0 the simulators take "the radio the audio panel
// has selected", and a radio of another system is not this unit's. Both go
// to the simulator as the pilot's hand would there, and the units follow
// the read-back.
func editRadio(u *Unit[Radio], index int, f func(Radio) Radio) bool {
	if index == 0 || !managed(u, index) {
		return false
	}
	u.Edit(f)
	return true
}

// stepRadio is editRadio for a change relative to the radio's state (a
// step, a swap): dropped until the unit has that state.
func stepRadio(u *Unit[Radio], index int, f func(Radio) Radio) bool {
	if index == 0 || !managed(u, index) {
		return false
	}
	if u.Known() {
		u.Edit(f)
	}
	return true
}

// Com returns the panel's COM radio as its system has it, for display. ok
// is false when the panel has no COM unit or the gateway runs no COM
// systems; the panel then shows the simulator's read-back.
func (c *Controls) Com() (Radio, bool) { return shown(c.com) }

// Nav returns the panel's NAV radio as its system has it.
func (c *Controls) Nav() (Radio, bool) { return shown(c.nav) }

// Xpdr returns the transponder as the panel's system has it.
func (c *Controls) Xpdr() (Xpdr, bool) { return shown(c.xpdr) }

// APC returns the autopilot controls as the panel's system has them. ok is
// also false until the unit has its system's state (Known), so a display
// shows the simulator's read-back rather than a zero heading bug while it
// joins.
func (c *Controls) APC() (APCtl, bool) {
	a, ok := shown(c.apc)
	return a, ok && c.apc.Known()
}

// System returns the number of the system of a function this panel is on,
// 0 when it is no unit of that function.
func (c *Controls) System(fn string) int {
	switch {
	case fn == COM && c.com != nil:
		return c.com.System()
	case fn == NAV && c.nav != nil:
		return c.nav.System()
	case fn == XPDR && c.xpdr != nil:
		return c.xpdr.System()
	case fn == APC && c.apc != nil:
		return c.apc.System()
	case fn == AUDIO && c.audio != nil:
		return c.audio.System()
	}
	return 0
}

func shown[T State[T]](u *Unit[T]) (T, bool) {
	var zero T
	if !managed(u, 0) {
		return zero, false
	}
	return u.State(), true
}
