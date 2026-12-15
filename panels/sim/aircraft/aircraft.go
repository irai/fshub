// Package aircraft maps fshub's neutral aircraft systems (bus/labels
// SysNames: lights, electrical, fuel pump...) to what each aircraft and
// simulator use: MSFS calculator code (sim variables, key events, local
// variables, all through the fshub bridge) or X-Plane datarefs and
// commands. Panels say "landing light on"; the gateway's aircraft profile
// says how this aircraft does it. Adding an aircraft adds a profile file,
// not a bus number (docs/network-architecture.md, "Aircraft profiles").
//
// Profiles are JSON files in the user's config folder (<config>/aircraft/).
// The built-in Generic profile covers default aircraft; a file's entries
// replace Generic's for the aircraft its Match names. In MSFS 2024, many
// aircraft drive their switches through input events (B: events) named
// their own way; the gateway's /aircraft page lists the loaded aircraft's
// input events for writing its profile. Panels never see those names.
package aircraft

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// MSFS binds a system in MSFS through calculator code (needs the fshub
// bridge). In Write, {v} is the value asked for. Inc is one step, with {n}
// 1 up or -1 down; fshub runs it once per step, all in one frame.
type MSFS struct {
	Read  string `json:"read,omitempty"`  // code whose number is the value, e.g. "(A:LIGHT LANDING, bool)"
	Write string `json:"write,omitempty"` // e.g. "{v} (>K:LANDING_LIGHTS_SET)"
	Inc   string `json:"inc,omitempty"`
}

// XPlane binds a system in X-Plane.
type XPlane struct {
	Dataref  string `json:"dataref,omitempty"`  // read, and written unless ReadOnly
	ReadOnly bool   `json:"readOnly,omitempty"` // set with commands instead
	On       string `json:"on,omitempty"`       // command for a value of 1
	Off      string `json:"off,omitempty"`      // command for 0
	Up       string `json:"up,omitempty"`       // command for one step up
	Down     string `json:"down,omitempty"`     // command for one step down
}

// Binding is one system in a profile.
type Binding struct {
	MSFS   *MSFS   `json:"msfs,omitempty"`
	XPlane *XPlane `json:"xplane,omitempty"`
}

// Profile is an aircraft profile.
type Profile struct {
	Name string `json:"name"`
	// Match lists words of the aircraft titles it is for, any of them,
	// case-insensitive ("Dakota", "PA-28").
	Match   []string           `json:"match"`
	Systems map[string]Binding `json:"systems"` // by SysNames name
}

// Matches reports whether the profile is for an aircraft title.
func (p Profile) Matches(title string) bool {
	t := strings.ToLower(title)
	for _, m := range p.Match {
		if m != "" && strings.Contains(t, strings.ToLower(m)) {
			return true
		}
	}
	return false
}

// Load reads every *.json profile in dir. A missing folder is no
// profiles. A file that does not parse is reported and skipped.
func Load(dir string) ([]Profile, []error) {
	files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
	sort.Strings(files)
	var out []Profile
	var errs []error
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		var p Profile
		if err := json.Unmarshal(b, &p); err != nil {
			errs = append(errs, fmt.Errorf("aircraft: %s: %w", filepath.Base(f), err))
			continue
		}
		if p.Name == "" {
			p.Name = strings.TrimSuffix(filepath.Base(f), ".json")
		}
		out = append(out, p)
	}
	return out, errs
}

// Choose returns the profile for an aircraft title: Generic with the
// entries of the first file profile that matches laid over it.
func Choose(title string, files []Profile) Profile {
	g := Generic()
	for _, p := range files {
		if !p.Matches(title) {
			continue
		}
		out := Profile{Name: p.Name, Match: p.Match, Systems: map[string]Binding{}}
		for k, v := range g.Systems {
			out.Systems[k] = v
		}
		for k, v := range p.Systems {
			out.Systems[k] = v
		}
		return out
	}
	return g
}

// toggle is MSFS code that sends a toggle event only when the state
// differs from the value asked for, for systems with no set event.
func toggle(read, event string) string {
	return read + " {v} != if{ 1 (>K:" + event + ") }"
}

// Generic is the built-in profile for the simulators' default aircraft,
// with the standard MSFS sim variables and key events and the standard
// X-Plane datarefs and commands. It has not been checked against every
// default aircraft; an aircraft that differs gets a profile file.
func Generic() Profile {
	m := func(read, write string) *MSFS { return &MSFS{Read: read, Write: write} }
	x := func(dref string) *XPlane { return &XPlane{Dataref: dref} }
	const (
		battery = "(A:ELECTRICAL MASTER BATTERY, bool)"
		avion   = "(A:AVIONICS MASTER SWITCH, bool)"
		gen     = "(A:GENERAL ENG MASTER ALTERNATOR:1, bool)"
		pump    = "(A:GENERAL ENG FUEL PUMP SWITCH:1, bool)"
	)
	return Profile{Name: "Generic", Systems: map[string]Binding{
		"BATTERY_MASTER":  {MSFS: m(battery, toggle(battery, "TOGGLE_MASTER_BATTERY")), XPlane: x("sim/cockpit2/electrical/battery_on[0]")},
		"AVIONICS_MASTER": {MSFS: m(avion, "{v} (>K:AVIONICS_MASTER_SET)"), XPlane: x("sim/cockpit2/switches/avionics_power_on")},
		"GENERATOR":       {MSFS: m(gen, toggle(gen, "TOGGLE_MASTER_ALTERNATOR")), XPlane: x("sim/cockpit2/electrical/generator_on[0]")},
		"LIGHT_LANDING":   {MSFS: m("(A:LIGHT LANDING, bool)", "{v} (>K:LANDING_LIGHTS_SET)"), XPlane: x("sim/cockpit2/switches/landing_lights_on")},
		"LIGHT_TAXI":      {MSFS: m("(A:LIGHT TAXI, bool)", "{v} (>K:TAXI_LIGHTS_SET)"), XPlane: x("sim/cockpit2/switches/taxi_light_on")},
		"LIGHT_NAV":       {MSFS: m("(A:LIGHT NAV, bool)", "{v} (>K:NAV_LIGHTS_SET)"), XPlane: x("sim/cockpit2/switches/navigation_lights_on")},
		"LIGHT_BEACON":    {MSFS: m("(A:LIGHT BEACON, bool)", "{v} (>K:BEACON_LIGHTS_SET)"), XPlane: x("sim/cockpit2/switches/beacon_on")},
		"LIGHT_STROBE":    {MSFS: m("(A:LIGHT STROBE, bool)", "{v} (>K:STROBES_SET)"), XPlane: x("sim/cockpit2/switches/strobe_lights_on")},
		"LIGHT_PANEL":     {MSFS: m("(A:LIGHT PANEL, bool)", "{v} (>K:PANEL_LIGHTS_SET)")},
		"FUEL_PUMP":       {MSFS: m(pump, toggle(pump, "TOGGLE_ELECT_FUEL_PUMP1")), XPlane: x("sim/cockpit2/engine/actuators/fuel_pump_on[0]")},
		"PITOT_HEAT":      {MSFS: m("(A:PITOT HEAT, bool)", "{v} (>K:PITOT_HEAT_SET)"), XPlane: x("sim/cockpit2/ice/ice_pitot_heat_on_pilot")},
		"PARKING_BRAKE":   {MSFS: m("(A:BRAKE PARKING POSITION, bool)", "{v} (>K:PARKING_BRAKE_SET)"), XPlane: x("sim/cockpit2/controls/parking_brake_ratio")},
		"BUS_VOLTS":       {MSFS: &MSFS{Read: "(A:ELECTRICAL MAIN BUS VOLTAGE, volts)"}, XPlane: &XPlane{Dataref: "sim/cockpit2/electrical/bus_volts[0]", ReadOnly: true}},
		"FLAPS_HANDLE": {MSFS: &MSFS{Read: "(A:FLAPS HANDLE INDEX, number)", Inc: "{n} 0 > if{ (>K:FLAPS_INCR) } els{ (>K:FLAPS_DECR) }"},
			XPlane: &XPlane{Dataref: "sim/cockpit2/controls/flap_ratio", ReadOnly: true, Up: "sim/flight_controls/flaps_down", Down: "sim/flight_controls/flaps_up"}},
		"GEAR_HANDLE": {MSFS: m("(A:GEAR HANDLE POSITION, bool)", "{v} (>K:GEAR_SET)"), XPlane: x("sim/cockpit2/controls/gear_handle_down")},
		// ADF 1. MSFS sets frequencies as BCD32 Hz; adfBCD builds it from kHz.
		"ADF_ACTIVE_KHZ":  {MSFS: m("(A:ADF ACTIVE FREQUENCY:1, KHz)", adfBCD+" (>K:ADF_ACTIVE_SET)"), XPlane: x("sim/cockpit2/radios/actuators/adf1_frequency_hz")},
		"ADF_STANDBY_KHZ": {MSFS: m("(A:ADF STANDBY FREQUENCY:1, KHz)", adfBCD+" (>K:ADF_STBY_SET)"), XPlane: x("sim/cockpit2/radios/actuators/adf1_standby_frequency_hz")},
		"ADF_BEARING":     {MSFS: &MSFS{Read: "(A:ADF RADIAL:1, degrees)"}, XPlane: &XPlane{Dataref: "sim/cockpit2/radios/indicators/adf1_relative_bearing_deg", ReadOnly: true}},
		"ADF_SIGNAL":      {MSFS: &MSFS{Read: "(A:ADF SIGNAL:1, number) 0 > if{ 1 } els{ 0 }"}},
	}}
}

// adfBCD is MSFS code that turns {v}, a frequency in kHz (190 to 1799.5),
// into the BCD32 Hz value ADF_ACTIVE_SET and ADF_STBY_SET take: each
// decimal digit of the frequency in Hz in its own hexadecimal digit, so
// 379.5 kHz is 0x379500.
const adfBCD = "{v} 1000 / int 16777216 * " +
	"{v} 100 / int 10 % 1048576 * + " +
	"{v} 10 / int 10 % 65536 * + " +
	"{v} int 10 % 4096 * + " +
	"{v} 10 * int 10 % 256 * +"

// Code fills a template's {v} or {n}.
func Code(tmpl string, v float64) string {
	s := trimFloat(v)
	return strings.NewReplacer("{v}", s, "{n}", s).Replace(tmpl)
}

func trimFloat(v float64) string {
	s := fmt.Sprintf("%.4f", v)
	s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	if s == "-0" || s == "" {
		return "0"
	}
	return s
}
