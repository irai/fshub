// Package sensor finds the sensor a panel reads: the GPS receiver for
// GPS_POSITION, the air data computer for AIR_DATA, the attitude and
// heading reference for ATTITUDE. Panels read a named sensor, never "the
// newest value from anyone", so with two of a kind in the cockpit each
// display shows its own, and failing one sensor fails only the displays
// that use it (docs/network-architecture.md, "Cockpit profile").
package sensor

import (
	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
)

// Roles of the sensor panels (panels/sim sensors).
const (
	RoleGPS  = "gps"
	RoleADC  = "adc"
	RoleAHRS = "ahrs"
)

// Role returns the sensor role that publishes l, or false when l is not a
// sensor label.
func Role(l labels.Label) (string, bool) {
	switch l {
	case labels.GPSPosition:
		return RoleGPS, true
	case labels.AirData:
		return RoleADC, true
	case labels.Attitude:
		return RoleAHRS, true
	}
	return "", false
}

// Binding picks the unit of a sensor role a panel uses. The cockpit profile
// sets it (panels/cockpit); nil means unit 1.
type Binding func(port bus.Port, role string) int

var binding Binding

// SetBinding installs the binding lookup. It is set once, at start-up.
func SetBinding(b Binding) { binding = b }

// Source returns the address of the sensor panel this panel reads l from:
// the bound unit of l's role, else the lowest unit. It returns 0 for labels
// that are not sensor labels, and when no sensor panel of that role exists
// (a gateway older than sensor panels publishes them from its sim panel):
// 0 means any source to Port.Latest.
func Source(port bus.Port, l labels.Label) bus.Addr {
	role, ok := Role(l)
	if !ok {
		return 0
	}
	list := port.Directory().ByRole(role)
	if len(list) == 0 {
		return 0
	}
	unit := 1
	if binding != nil {
		if u := binding(port, role); u > 0 {
			unit = u
		}
	}
	best := list[0]
	for _, p := range list {
		if p.Unit == unit {
			return p.Addr
		}
		if p.Unit < best.Unit {
			best = p
		}
	}
	return best.Addr
}

// Latest returns the newest value of a label from the sensor this panel
// reads (Source), or from any producer for other labels.
func Latest(port bus.Port, l labels.Label) (bus.Signal, bool) {
	return port.Latest(l, Source(port, l))
}
