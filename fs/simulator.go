package fs

import "context"

// Simulator is how fshub finds and connects to one flight simulator. Each
// simulator link describes itself with one (msfs.Simulator,
// xplane.Simulator), and one line in panels/sim/simulators.go adds it. What
// the simulator can do comes from the connection: a
// FlightSimulatorInterface, and the optional interfaces it implements.
type Simulator struct {
	// ID names the simulator between hosts and in the logs: lower case, no
	// dots. It never changes meaning.
	ID string
	// Title is what people see: "X-Plane".
	Title string
	// Link is what fshub talks to, for the message that nothing answers:
	// "UDP port 49000".
	Link string
	// State looks for the simulator on this host. It must return within a
	// second or two and leave no connection open.
	State func(ctx context.Context) SimState
	// Connect connects to the simulator. It is called when State says
	// SimReady.
	Connect func(ctx context.Context) (FlightSimulatorInterface, error)
}

// SimState is whether a simulator runs on this host, and can be connected.
type SimState int

// Simulator states.
const (
	SimNotRunning SimState = iota
	SimNoFlight            // it runs, with no flight loaded
	SimNoAnswer            // it runs, but does not answer
	SimReady               // it can be connected
)
