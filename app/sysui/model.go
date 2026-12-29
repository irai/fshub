// Package sysui draws fshub's main screen: the whole cockpit on one page,
// the same on every host. From the top down it shows the simulator, the
// gateway with its sensors, the bus, and each host on a row of its own with
// the panels that are on. Clicking a host opens its panels' switches,
// clicking a panel brings it to the front, and clicking a sensor fails or
// restores it.
//
// The screen knows nothing of the bus. It draws a System and acts through
// Actions, which the app provides (app/system.go), so it is tested with
// made-up cockpits. It is an app screen, not a panel: it is never on the
// bus.
package sysui

import "image"

// Link is the state of the connection to the simulator.
type Link int

// Link states.
const (
	LinkNone Link = iota // no gateway: no host has a simulator
	LinkUp               // the gateway is connected
	LinkLost             // the gateway lost the simulator and tries again
)

// Wait is why a simulator that runs on a host is not connected.
type Wait int

// Wait states.
const (
	WaitNone   Wait = iota
	WaitFlight      // it has no flight yet: at its menu, or loading
	WaitAnswer      // it has a flight, but does not answer
)

// System is the cockpit as the screen shows it.
type System struct {
	Link     Link
	Sim      string // "MSFS 2024"; "" when not known
	Aircraft string
	Gateway  string // the gateway's host name
	// Wait is set with LinkNone when the simulator WaitSim ("X-Plane") runs
	// on WaitHost. WaitLink is what does not answer: "UDP port 49000".
	Wait     Wait
	WaitHost string
	WaitSim  string
	WaitLink string
	// Demo: the simulator is the demo aircraft.
	Demo   bool
	Groups []Group // the gateway's sensors and systems that can fail
	Hosts  []Host
	// Failures is how many failures are active, on sensors and panels.
	Failures int
}

// Group is a card of things that fail: the air data computer's probes.
type Group struct {
	Name  string
	Items []Item
}

// Item is one thing that can be failed and restored.
type Item struct {
	ID     string
	Name   string
	Failed bool
}

// Host is a computer running fshub.
type Host struct {
	ID      uint64
	Name    string
	Gateway bool
	This    bool // the one this screen is on
	New     bool // it joined a moment ago
	// Switch: its panels can be switched from here. False for an older
	// fshub.
	Switch bool
	Units  []Unit // the panels that are on
	Types  []Type // every panel it can turn on
}

// Unit is a panel that is on.
type Unit struct {
	Addr   uint8
	Type   string
	Name   string
	Uses   string   // "GPS 1, COM 1"
	Items  []string // the sensors it reads, by Item.ID
	Failed bool     // the unit itself has failed
	Reason string   // what is wrong with it: "Pitot blocked"
	// Hardware is a physical panel on USB: it has no picture and no switch.
	Hardware bool
}

// Type is a panel type a host can turn on.
type Type struct {
	Type  string
	Title string
	Group string
	On    bool
	Err   string // why it is not running although it is on
	// Window: it opens in a desktop window on its host, which OnTop keeps
	// above the other programs' windows.
	Window bool
	OnTop  bool
}

// Actions is what the screen can do. The calls may wait for another host,
// so the screen makes them on their own goroutine, and shows the error.
type Actions interface {
	// Power turns a panel type on a host on or off.
	Power(host uint64, typ string, on bool) error
	// OnTop keeps a panel type's window on a host above other programs'
	// windows, or lets them cover it. The panel may be off.
	OnTop(host uint64, typ string, on bool) error
	// Raise brings a panel that is on to the front, on its host's screen.
	Raise(host uint64, typ string) error
	// FailItem fails or restores a sensor.
	FailItem(id string, failed bool) error
	// FailUnit fails or restores a panel.
	FailUnit(addr uint8, failed bool) error
	// RestoreAll restores everything that has failed.
	RestoreAll() error
	// Demo flies the demo aircraft, or stops it.
	Demo(on bool) error
	// Settings is what a settings page shows, and false while its host has
	// not said. It must return at once.
	Settings(p Page) ([]Section, bool)
	// Set changes a setting on a page, by its ID. The host may say what it
	// did.
	Set(p Page, id, value string) (string, error)
	// Picture is a small picture of a unit's screen, nil while there is
	// none. It must return at once.
	Picture(host uint64, addr uint8) image.Image
}
