package usbcontrol

import "github.com/irai/fshub/bus/labels"

// Devices are the models known. Append a new one here.
var Devices = []*Device{&bravo}

// bravo is the Honeycomb Bravo throttle quadrant. Its report is the report
// id, six levers of two bytes and 48 buttons. The levers are left to the
// simulator.
var bravo = Device{
	ID: "bravo", Title: "Honeycomb Bravo", VID: 0x294B, PID: 0x1901,
	Buttons: 13, Count: 48,
	Controls: []Control{
		{ID: "hdg", Title: "HDG button", Kind: Button, Press: 1, Usual: "hdg"},
		{ID: "nav", Title: "NAV button", Kind: Button, Press: 2, Usual: "nav"},
		{ID: "apr", Title: "APR button", Kind: Button, Press: 3, Usual: "apr"},
		{ID: "rev", Title: "REV button", Kind: Button, Press: 4}, // no back course command yet
		{ID: "alt", Title: "ALT button", Kind: Button, Press: 5, Usual: "alt"},
		{ID: "vs", Title: "VS button", Kind: Button, Press: 6, Usual: "vs"},
		{ID: "ias", Title: "IAS button", Kind: Button, Press: 7, Usual: "ias"},
		{ID: "ap", Title: "AUTOPILOT button", Kind: Button, Press: 8, Usual: "ap"},
		{ID: "knob-alt", Title: "Knob, selector at ALT", Kind: Knob, Up: 13, Down: 14, While: 21, Usual: "altsel"},
		{ID: "knob-vs", Title: "Knob, selector at VS", Kind: Knob, Up: 13, Down: 14, While: 20, Usual: "vssel"},
		{ID: "knob-hdg", Title: "Knob, selector at HDG", Kind: Knob, Up: 13, Down: 14, While: 19, Usual: "hdgbug"},
		{ID: "knob-crs", Title: "Knob, selector at CRS", Kind: Knob, Up: 13, Down: 14, While: 18, Usual: Course},
		{ID: "knob-ias", Title: "Knob, selector at IAS", Kind: Knob, Up: 13, Down: 14, While: 17, Usual: "iassel"},
		{ID: "flaps", Title: "Flaps lever", Kind: Knob, Up: 15, Down: 16, Usual: "flaps"},
		{ID: "trim", Title: "Trim wheel", Kind: Knob, Up: 23, Down: 22, Usual: "trim"},
		{ID: "gear", Title: "Gear lever", Kind: Switch, On: 32, Off: 31, Usual: "gear"},
		// the switches have no names on the unit
		{ID: "sw1", Title: "Switch 1", Kind: Switch, On: 34, Off: 35, Usual: "battery"},
		{ID: "sw2", Title: "Switch 2", Kind: Switch, On: 36, Off: 37, Usual: "alternator"},
		{ID: "sw3", Title: "Switch 3", Kind: Switch, On: 38, Off: 39, Usual: "avionics"},
		{ID: "sw4", Title: "Switch 4", Kind: Switch, On: 40, Off: 41, Usual: "fuelpump"},
		{ID: "sw5", Title: "Switch 5", Kind: Switch, On: 42, Off: 43, Usual: "landing"},
		{ID: "sw6", Title: "Switch 6", Kind: Switch, On: 44, Off: 45, Usual: "navlights"},
		{ID: "sw7", Title: "Switch 7", Kind: Switch, On: 46, Off: 47, Usual: "strobe"},
	},
	Lights: bravoLights,
}

// bravoLights builds the Bravo's feature report: the report id, then a bit
// for each light. Lights fshub has no sure source for (engine fire, oil
// pressure, doors and so on) stay off: a warning light that guesses is
// worse than none.
func bravoLights(s State, ok bool) []byte {
	b := make([]byte, 5)
	if !ok {
		return b
	}
	for i, m := range []uint16{labels.APModeHDG, labels.APModeNAV, labels.APModeAPR, 0, labels.APModeALT, labels.APModeVS, labels.APModeFLC, labels.APModeMaster} {
		if s.Modes&m != 0 {
			b[1] |= 1 << i
		}
	}
	// left, nose, right: green when down, red while moving
	for i, leg := range []int8{s.Gear.Left, s.Gear.Nose, s.Gear.Right} {
		switch leg {
		case 0:
		case 1:
			b[2] |= 1 << (2 * i)
		default:
			b[2] |= 2 << (2 * i)
		}
	}
	if s.Sys["FUEL_PUMP"] > 0.5 {
		b[4] |= 1 << 0
	}
	if s.Sys["PARKING_BRAKE"] > 0.5 {
		b[4] |= 1 << 1
	}
	return b
}
