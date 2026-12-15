// Package avsys is the numbered avionics systems of the cockpit: GPS 1,
// GPS 2, AP 1. It settles which panel drives which device of the aircraft
// when several panels do the same job.
//
// A real installation numbers its units by function: a dual-GPS aircraft
// has GPS 1 and GPS 2, told apart by a system ID set at installation (the
// SDI of ARINC 429 data). fshub does the same:
//
//   - Each panel that can drive a function is on one numbered system of it,
//     as if wired to it: a navigator on a GPS system, a flight control
//     system on an AP system. Every panel is on system 1 unless the cockpit
//     profile puts it elsewhere. That is a GA aircraft: one GPS system and
//     one autopilot, and every panel linked to them (GTN#1 and GNS#1 are
//     both GPS 1). An airliner with independent systems moves units to
//     GPS 2 or AP 2 in the profile.
//   - The aircraft has its own systems: MSFS has one GPS the coupler can
//     drive and one autopilot. The sim panel lists them as capabilities
//     ("sys:gps:1:replace"). Each says how fshub can work with it: replace
//     it (fshub drives the device, as the coupler drives the sim GPS and
//     the servos fly in place of the sim autopilot) or sync with it (send
//     the device events and read its state back).
//   - System n of a function drives the aircraft's system n, if the
//     aircraft has one. A system past the aircraft's count stays inside
//     fshub: GPS 2 on an aircraft with one GPS still runs and can be the
//     HSI's source, but does not drive the sim GPS.
//   - Every unit always sends its commands and never knows whether it
//     drives the aircraft. The gateway's sim panel picks, for each of the
//     aircraft's systems, whose input to take: the first unit on the
//     system to send is its active unit and keeps it while it keeps
//     sending. When it stops (switched off, failed, gone), the next unit
//     that is sending takes over. The sim panel publishes its choice as
//     the object "avsys" for pages and displays.
package avsys

import (
	"encoding/json"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/panels/cockpit"
)

// Functions. A panel with several is a unit of each: a GTN 635 is a GPS
// unit and a COM unit, with its own system number and its own primary per
// function.
const (
	GPS = "gps"
	// AP is the autopilot computer: a flight control system that flies
	// through the servos (the GFC 600). With none, the aircraft's own
	// autopilot is AP n's computer.
	AP = "ap"
	// APC is the autopilot's controls: the panels with its mode keys, the
	// heading bug and the selected altitude. APC n controls AP n: the
	// flight control system on AP n takes its modes, and with none the
	// gateway sets the aircraft's own autopilot.
	APC  = "apc"
	COM  = "com"
	NAV  = "nav"
	XPDR = "xpdr"
	// AUDIO is the audio panel: the COM radio the pilot talks on and the
	// receivers the pilot hears.
	AUDIO = "audio"
)

// Functions lists every function, in the order pages show them.
var Functions = []string{GPS, AP, APC, COM, NAV, XPDR, AUDIO}

// Roles that put a panel on a function's systems.
const (
	RoleNavSource = "nav-source"    // navigators (panels/navbus)
	RoleAFCS      = "afcs"          // flight control systems (panels/garmin/gfc600)
	RoleAPC       = "ap-controller" // autopilot control panels
	RoleCOM       = "com"           // COM radio heads
	RoleNAV       = "nav"           // NAV radio heads
	RoleXPDR      = "xpdr"          // transponder controls
	RoleAudio     = "audio"         // audio panels
)

// Role returns the role that makes a panel a unit of a function.
func Role(fn string) string {
	switch fn {
	case GPS:
		return RoleNavSource
	case AP:
		return RoleAFCS
	case APC:
		return RoleAPC
	case COM:
		return RoleCOM
	case NAV:
		return RoleNAV
	case XPDR:
		return RoleXPDR
	case AUDIO:
		return RoleAudio
	}
	return ""
}

// Command returns the label a unit sends to drive its system: the
// navigator's solution, the flight control system's servo command, a radio
// head's frequencies. A unit sending it is in its system.
func Command(fn string) labels.Label {
	switch fn {
	case GPS:
		return labels.NavSolution
	case AP:
		return labels.ServoCmd
	case APC:
		return labels.APCmd
	case COM:
		return labels.ComCmd
	case NAV:
		return labels.NavCmd
	case XPDR:
		return labels.XpdrCmd
	case AUDIO:
		return labels.AudioCmd
	}
	return 0
}

// MaxAge is how long a unit may go without sending its command label and
// stay in its system. Navigators and flight control systems send several
// times a second; the others twice a second.
func MaxAge(fn string) time.Duration {
	switch fn {
	case GPS, AP:
		return time.Second
	}
	return 3 * time.Second
}

// WasPrimary reads the primary flag of a unit's command record: the unit
// was its system's primary when the gateway last said. A gateway that
// starts takes that unit, so the primary survives a gateway failover.
func WasPrimary(fn string, rec []byte) bool {
	switch fn {
	case GPS:
		return labels.DecodeNavSolution(rec).Primary
	case AP:
		return labels.DecodeServoCmd(rec).Primary
	case APC:
		return labels.DecodeAPCmd(rec).Flags&labels.SysPrimary != 0
	case COM, NAV:
		return labels.DecodeRadioCmd(rec).Flags&labels.SysPrimary != 0
	case XPDR:
		return labels.DecodeXpdrCmd(rec).Flags&labels.SysPrimary != 0
	case AUDIO:
		return labels.DecodeAudioCmd(rec).Flags&labels.SysPrimary != 0
	}
	return false
}

// Name is how a system is shown: "GPS 1", "COM 2", "AP 1 controls".
func Name(fn string, n int) string {
	if fn == APC {
		return "AP " + strconv.Itoa(n) + " controls"
	}
	return strings.ToUpper(fn) + " " + strconv.Itoa(n)
}

// Key is a system's key in the avsys object: "gps.1".
func Key(fn string, n int) string { return fn + "." + strconv.Itoa(n) }

// Mode is how fshub works with one of the aircraft's systems.
type Mode string

// Modes.
const (
	// Replace: fshub drives the device in place of the aircraft's own
	// (the coupler writes the sim GPS; the servos fly with the sim
	// autopilot off).
	Replace Mode = "replace"
	// Sync: fshub sends the device events and reads its state back, so
	// the panel and the aircraft's own device stay the same.
	Sync Mode = "sync"
)

// Aircraft is one of the aircraft's systems and the modes fshub can work
// with it in.
type Aircraft struct {
	Fn    string
	N     int
	Modes []Mode
}

// Can reports whether the system can be worked with in mode m.
func (a Aircraft) Can(m Mode) bool {
	for _, x := range a.Modes {
		if x == m {
			return true
		}
	}
	return false
}

// capPrefix starts a sim panel capability that lists one of the aircraft's
// systems: "sys:ap:1:replace+sync".
const capPrefix = "sys:"

// Cap is the sim panel capability for a.
func (a Aircraft) Cap() string {
	m := make([]string, len(a.Modes))
	for i, x := range a.Modes {
		m[i] = string(x)
	}
	return capPrefix + a.Fn + ":" + strconv.Itoa(a.N) + ":" + strings.Join(m, "+")
}

// ParseCap reads a capability written by Cap.
func ParseCap(c string) (Aircraft, bool) {
	if !strings.HasPrefix(c, capPrefix) {
		return Aircraft{}, false
	}
	f := strings.Split(c[len(capPrefix):], ":")
	if len(f) != 3 {
		return Aircraft{}, false
	}
	n, err := strconv.Atoi(f[1])
	if err != nil || n < 1 {
		return Aircraft{}, false
	}
	a := Aircraft{Fn: f[0], N: n}
	for _, m := range strings.Split(f[2], "+") {
		if m != "" {
			a.Modes = append(a.Modes, Mode(m))
		}
	}
	return a, true
}

// Legacy is what a gateway that lists no systems has: one GPS the coupler
// drives and one autopilot the servos replace.
var Legacy = []Aircraft{{Fn: GPS, N: 1, Modes: []Mode{Replace}}, {Fn: AP, N: 1, Modes: []Mode{Replace}}}

// simPanel returns the sim panel, if there is one.
func simPanel(d bus.Directory) (bus.PanelInfo, bool) {
	for _, p := range d.ByRole("sim") {
		if p.Desc != nil {
			return p, true
		}
	}
	return bus.PanelInfo{}, false
}

// ListsSystems reports whether the sim panel lists the aircraft's systems
// and publishes the avsys object. A gateway from before avsys does not:
// panels then keep their old rules.
func ListsSystems(d bus.Directory) bool {
	sp, ok := simPanel(d)
	if !ok {
		return false
	}
	for _, o := range sp.Desc.Owns {
		if o.Name == ObjName {
			return true
		}
	}
	return false
}

// AircraftSystems returns the aircraft's systems from the sim panel's
// capabilities. With no sim panel, or one that lists none, it is Legacy.
func AircraftSystems(d bus.Directory) []Aircraft {
	sp, ok := simPanel(d)
	if !ok || !ListsSystems(d) {
		return Legacy
	}
	var out []Aircraft
	for _, c := range sp.Desc.Caps {
		if a, ok := ParseCap(c); ok {
			out = append(out, a)
		}
	}
	return out
}

// AircraftSystem returns the aircraft's system n of a function.
func AircraftSystem(d bus.Directory, fn string, n int) (Aircraft, bool) {
	for _, a := range AircraftSystems(d) {
		if a.Fn == fn && a.N == n {
			return a, true
		}
	}
	return Aircraft{}, false
}

// Number returns the system of a function a panel is on: the cockpit
// profile's choice, else system 1.
func Number(prof cockpit.Profile, p bus.PanelInfo, fn string) int {
	return NumberOf(prof, p.Name(), fn)
}

// NumberOf is Number for a panel by name. A COM or NAV unit with no system
// set is on the radio the profile's older radio binding gives it, so saved
// profiles keep their meaning. A function with one system
// (cockpit.MaxSystemOf, the transponder) is on system 1 whatever an older
// profile says.
func NumberOf(prof cockpit.Profile, panel, fn string) int {
	if cockpit.MaxSystemOf(fn) == 1 {
		return 1
	}
	if n := prof.SystemOf(panel, fn); n > 0 {
		return n
	}
	switch fn {
	case COM:
		return prof.ComIndex(panel)
	case NAV:
		return prof.NavIndex(panel)
	}
	return 1
}

// Units returns the confirmed panels on system n of a function, by
// address.
func Units(d bus.Directory, prof cockpit.Profile, fn string, n int) []bus.PanelInfo {
	var out []bus.PanelInfo
	for _, p := range d.ByRole(Role(fn)) {
		if p.Confirmed && Number(prof, p, fn) == n {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Addr < out[j].Addr })
	return out
}

// ObjName and Schema of the object the sim panel publishes: the active
// unit of each of the aircraft's systems.
const (
	ObjName = "avsys"
	Schema  = 1
)

// Active maps a system's Key to its active unit's address. A system with
// no unit sending has no entry.
type Active map[string]bus.Addr

// Encode writes the object.
func (a Active) Encode() []byte {
	b, _ := json.Marshal(a)
	return b
}

// Decode reads the object.
func Decode(b []byte) (Active, error) {
	var a Active
	err := json.Unmarshal(b, &a)
	return a, err
}

// ActiveUnits returns the active unit of each of the aircraft's systems,
// as the sim panel last published them. Panels on other instances must
// Watch the object first, so their instance fetches it.
func ActiveUnits(port bus.Port) Active {
	sp, ok := simPanel(port.Directory())
	if !ok {
		return nil
	}
	var o bus.Object
	if sp.Addr == port.Addr() {
		o, ok = port.Objects().Own(ObjName)
	} else {
		o, ok = port.Objects().Get(sp.Addr, ObjName)
	}
	if !ok {
		return nil
	}
	a, err := Decode(o.Data)
	if err != nil {
		return nil
	}
	return a
}

// ActiveUnit returns the active unit of system n of a function.
func ActiveUnit(port bus.Port, fn string, n int) (bus.Addr, bool) {
	addr, ok := ActiveUnits(port)[Key(fn, n)]
	return addr, ok && addr != 0
}

// Watch makes this panel's instance fetch the avsys object as it changes.
func Watch(port bus.Port) {
	port.Objects().Watch(ObjName, Schema, func(bus.Object) {})
}
