package xplane

import (
	"context"

	"github.com/irai/fshub/fs"
)

// Simulator is X-Plane as fshub finds it: ready when it answers on UDP, and
// otherwise its web API says whether it runs (WhyIdle).
var Simulator = fs.Simulator{ID: "xplane", Title: "X-Plane", Link: "UDP port 49000",
	State: func(ctx context.Context) fs.SimState {
		if XplaneIsRunning() {
			return fs.SimReady
		}
		switch WhyIdle(ctx) {
		case NoFlight:
			return fs.SimNoFlight
		case NoAnswer:
			return fs.SimNoAnswer
		}
		return fs.SimNotRunning
	},
	Connect: func(context.Context) (fs.FlightSimulatorInterface, error) {
		h, err := NewXplane12Client()
		if err != nil {
			return nil, err // not h: a nil *XPlane12 is not a nil interface
		}
		return h, nil
	},
}
