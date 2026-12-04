// Package gtn635 is the GTN 635-style GPS/COM (gtn/unit, model GTN635) as a
// panel on the bus: the GTN 625 navigator with a COM radio, a unit of a COM
// system. Position comes from the sim panel, the solution and steering go
// to the gateway's coupler, and the XPDR window is a unit of a transponder
// system as on the GTN 625. What it shares with the other navigators is in
// panels/garmin/navpanel.
package gtn635

import (
	_ "embed"

	"github.com/irai/fshub/gtn/unit"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/face"
	"github.com/irai/fshub/panels/garmin/navpanel"
	"github.com/irai/fshub/panels/navbus"
)

// Type is the panel type name.
const Type = "garmin.gtn635"

//go:embed index.html
var indexHTML []byte

func init() {
	panels.Register(panels.Info{Type: Type, Title: "GTN 635 GPS/COM", Screen: true, User: true, New: navpanel.Factory("gtn635", New)})
	// the GTN 625's bezel with a working volume knob and the knob push held
	// for the COM flip-flop
	face.Register(Type, func() face.Face { return navpanel.GTNFace(true) })
}

// Panel is a GTN 635 on the bus.
type Panel = navpanel.GTN

// New creates the panel; key names its stored flight plan file (its own,
// so a GTN 625 and a GTN 635 running together do not overwrite each other's).
func New(env *navbus.Env, key string) *Panel {
	return navpanel.NewGTN(env, key, navpanel.GTNModel{
		Type: Type, Name: "gtn635", Plans: "gtn635", Model: unit.GTN635,
		Startup: true, COM: true, XPDR: true,
		Page: indexHTML, Caps: []string{"screen.600x266", "radio.com1"},
	})
}
