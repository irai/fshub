package msfs

import (
	"context"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/simconnect"
)

// Simulator is MSFS as fshub finds it: running when its SimConnect port
// answers, at its menu too.
var Simulator = fs.Simulator{ID: "msfs", Title: "MSFS", Link: "SimConnect",
	State: func(context.Context) fs.SimState {
		c, err := simconnect.Open("fshub probe", simconnect.DefaultAddr)
		if err != nil {
			return fs.SimNotRunning
		}
		c.Close()
		return fs.SimReady
	},
	Connect: func(context.Context) (fs.FlightSimulatorInterface, error) {
		h, err := NewFS2020()
		if err != nil {
			return nil, err // not h: a nil *FS2020 is not a nil interface
		}
		return h, nil
	},
}
