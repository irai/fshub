// Package hid reads USB game controllers (HID devices) and writes their
// feature reports, which is how such a device's lights are set.
//
// A device is always opened shared: other programs, the simulator among
// them, keep reading it. Nothing here can hide a device from another
// program.
package hid

import "errors"

// ErrUnsupported is returned on systems with no implementation.
var ErrUnsupported = errors.New("hid: not supported on this system")

// Info is what a device says it is.
type Info struct {
	Serial  string // USB serial number, "" when the device has none
	Product string // the name the device gives itself
}
