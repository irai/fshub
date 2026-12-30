// Package gtn625 is the GTN 625-style navigator (gtn/unit) as a panel on
// the bus: position from the sim panel, its solution and steering out to
// the gateway's coupler, its XPDR window a unit of a transponder system,
// and its screen in a window, a browser or on a Pi. What it shares with the
// other navigators is in panels/garmin/navpanel.
package gtn625

import (
	"github.com/irai/fshub/gtn/unit"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/face"
	"github.com/irai/fshub/panels/garmin/navpanel"
	"github.com/irai/fshub/panels/navbus"
)

// Type is the panel type name.
const Type = "garmin.gtn625"

func init() {
	panels.Register(panels.Info{Type: Type, Title: "GTN 625 navigator", Group: panels.GroupNavigators, Screen: true, User: true,
		Data: []string{panels.DataAirports, panels.DataNavaids, panels.DataFixes, panels.DataVFR, panels.DataProcedures, panels.DataAirspace, panels.DataTerrain, panels.DataTraffic},
		New:  navpanel.Factory("gtn625", New)})
	// the volume knob is power only on the GTN 625
	face.Register(Type, func() face.Face { return navpanel.GTNFace(false) })
}

// Panel is a GTN 625 on the bus.
type Panel = navpanel.GTN

// New creates the panel; key names its stored flight plan file.
func New(env *navbus.Env, key string) *Panel {
	return navpanel.NewGTN(env, key, navpanel.GTNModel{
		Type: Type, Name: "gtn625", Plans: "gtn", Model: unit.GTN625,
		Startup: true, XPDR: true,
		Caps: []string{"screen.600x266"},
	})
}
