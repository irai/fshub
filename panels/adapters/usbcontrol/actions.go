package usbcontrol

import (
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/panels/avsys"
)

// Kind is what a control can do, which says which actions it can have.
type Kind int

// The kinds of control.
const (
	Button Kind = iota // pressed
	Switch             // on or off, or up and down for a gear lever
	Knob               // turned either way: a knob, a trim wheel, a spring-loaded lever
)

// target is what actions change: the simulator, through the panel's units
// of its systems (avsys.Controls).
type target interface {
	Set(name string, index int, v float32)
	Inc(name string, index, n int)
	Toggle(name string, index int)
	Send(id labels.Cmd, rec []byte)
}

// Action is something a control can do in the simulator.
type Action struct {
	ID    string // in the settings; never changes meaning
	Title string
	Kind  Kind
	// Var is the simulator variable it changes, which says which systems
	// the device is a unit of. "" for one that is not a variable.
	Var   string
	Index int
	// Fast is how many steps a detent of a fast turn is, 0 for one.
	Fast int
	// do carries the action out: n is 1 for a press, 1 or 0 for a switch,
	// and the steps for a knob. nil: the usual change to Var for the kind.
	do func(t target, n int)
}

// run carries the action out.
func (a Action) run(t target, n int) {
	switch {
	case a.do != nil:
		a.do(t, n)
	case a.Kind == Button:
		t.Toggle(a.Var, a.Index)
	case a.Kind == Switch:
		t.Set(a.Var, a.Index, float32(n))
	default:
		t.Inc(a.Var, a.Index, n)
	}
}

// Course is the NAV 1 course knob's action. The panel carries it out: a
// step needs the course as it is.
const Course = "course1"

// Actions lists what controls can do, in the order the settings show them.
var Actions = []Action{
	{ID: "ap", Title: "Autopilot", Kind: Button, Var: "AP_MASTER"},
	{ID: "fd", Title: "Flight director", Kind: Button, Var: "AP_FLIGHT_DIR_HOLD"},
	{ID: "hdg", Title: "HDG mode", Kind: Button, Var: "AP_HEADING_HOLD"},
	{ID: "nav", Title: "NAV mode", Kind: Button, Var: "AP_NAV_HOLD"},
	{ID: "apr", Title: "APR mode", Kind: Button, Var: "AP_APPROACH_HOLD"},
	{ID: "alt", Title: "ALT mode", Kind: Button, Var: "AP_ALTITUDE_HOLD"},
	{ID: "vs", Title: "VS mode", Kind: Button, Var: "AP_VERTICAL_SPEED_HOLD"},
	{ID: "ias", Title: "IAS (FLC) mode", Kind: Button, Var: "AP_FLC_HOLD"},
	{ID: "com1swap", Title: "COM 1 swap", Kind: Button, Var: "COM_RADIO_STANDBY_SWAP", Index: 1},
	{ID: "com2swap", Title: "COM 2 swap", Kind: Button, Var: "COM_RADIO_STANDBY_SWAP", Index: 2},
	{ID: "nav1swap", Title: "NAV 1 swap", Kind: Button, Var: "NAV_RADIO_STANDBY_SWAP", Index: 1},
	{ID: "nav2swap", Title: "NAV 2 swap", Kind: Button, Var: "NAV_RADIO_STANDBY_SWAP", Index: 2},
	{ID: "ident", Title: "Transponder ident", Kind: Button, Var: "TRANSPONDER_IDENT"},

	{ID: "battery", Title: "Battery", Kind: Switch, Var: "MASTER_BATTERY"},
	{ID: "alternator", Title: "Alternator", Kind: Switch, Var: "ALTERNATOR"},
	{ID: "avionics", Title: "Avionics", Kind: Switch, do: setSystem("AVIONICS_MASTER")},
	{ID: "fuelpump", Title: "Fuel pump", Kind: Switch, Var: "FUEL_PUMP"},
	{ID: "pitot", Title: "Pitot heat", Kind: Switch, Var: "PITOT_HEAT"},
	{ID: "landing", Title: "Landing lights", Kind: Switch, Var: "LANDING_LIGHTS"},
	{ID: "taxi", Title: "Taxi lights", Kind: Switch, Var: "TAXI_LIGHTS"},
	{ID: "navlights", Title: "Nav lights", Kind: Switch, Var: "NAV_LIGHTS"},
	{ID: "beacon", Title: "Beacon", Kind: Switch, Var: "BEACON_LIGHTS"},
	{ID: "strobe", Title: "Strobes", Kind: Switch, Var: "STROBE_LIGHTS"},
	{ID: "carbheat", Title: "Carb heat", Kind: Switch, Var: "CARB_HEAT"},
	{ID: "parkbrake", Title: "Parking brake", Kind: Switch, Var: "PARKING_BRAKE"},
	{ID: "gear", Title: "Landing gear", Kind: Switch, Var: "LANDING_GEAR_DOWN"}, // on is down

	{ID: "hdgbug", Title: "Heading bug", Kind: Knob, Var: "HEADING_BUG", Fast: 5},
	{ID: Course, Title: "NAV 1 course", Kind: Knob, Fast: 5},
	{ID: "altsel", Title: "Selected altitude", Kind: Knob, Var: "AP_ALTITUDE", Fast: 5},
	{ID: "vssel", Title: "Vertical speed", Kind: Knob, Var: "AP_VERTICAL_SPEED"},
	{ID: "iassel", Title: "Airspeed", Kind: Knob, Var: "AP_AIRSPEED"},
	{ID: "baro", Title: "Altimeter setting", Kind: Knob, Var: "PRESSURE_ALTITUDE"},
	{ID: "com1mhz", Title: "COM 1 MHz", Kind: Knob, Var: "COM_RADIO_FREQ_WHOLE", Index: 1},
	{ID: "com1khz", Title: "COM 1 kHz", Kind: Knob, Var: "COM_RADIO_FREQ_FRACT", Index: 1},
	{ID: "nav1mhz", Title: "NAV 1 MHz", Kind: Knob, Var: "NAV_RADIO_FREQ_WHOLE", Index: 1},
	{ID: "nav1khz", Title: "NAV 1 kHz", Kind: Knob, Var: "NAV_RADIO_FREQ_FRACT", Index: 1},
	{ID: "trim", Title: "Elevator trim", Kind: Knob, Var: "ELEVATOR_TRIM"}, // up is nose up
	// The aircraft profile's step, not SIM_SET of FLAPS: that takes a
	// detent past the last one as a percentage.
	{ID: "flaps", Title: "Flaps", Kind: Knob, do: stepSystem("FLAPS_HANDLE")}, // up is more flap
}

func setSystem(name string) func(target, int) {
	num, _ := labels.SysByName(name)
	return func(t target, n int) {
		t.Send(labels.CmdSysSet, labels.SysSetCmd{Num: num, Value: float32(n)}.Append(nil))
	}
}

func stepSystem(name string) func(target, int) {
	num, _ := labels.SysByName(name)
	return func(t target, n int) {
		t.Send(labels.CmdSysInc, labels.SysSetCmd{Num: num, Value: float32(n)}.Append(nil))
	}
}

// ActionByID returns an action of a kind.
func ActionByID(k Kind, id string) (Action, bool) {
	for _, a := range Actions {
		if a.ID == id && a.Kind == k {
			return a, true
		}
	}
	return Action{}, false
}

// Mapping is what a device's controls do: control id to action id. A
// control that is not in it is left to the simulator: fshub does nothing.
type Mapping map[string]string

// functions returns the systems a mapping makes the device a unit of. It
// is a unit of those only, so a device that changes no radio is never a
// radio's primary.
func (m Mapping) functions(d *Device) []string {
	var vars []string
	for _, c := range d.Controls {
		if a, ok := ActionByID(c.Kind, m[c.ID]); ok && a.Var != "" {
			vars = append(vars, a.Var)
		}
	}
	return avsys.FunctionsOf(vars...)
}

// SameSystems reports whether two mappings make the device a unit of the
// same systems. When they do not, the panel must join the bus again: a
// panel's roles are fixed while it is on it.
func (d *Device) SameSystems(a, b Mapping) bool {
	x, y := a.functions(d), b.functions(d)
	if len(x) != len(y) {
		return false
	}
	for i := range x {
		if x[i] != y[i] {
			return false
		}
	}
	return true
}
