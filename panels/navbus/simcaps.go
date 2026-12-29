package navbus

// Capabilities of the sim panel's instructor service (panels/sim
// Instructor), here so the instructor panel can look for them without
// importing the sim panel.
const (
	// CapSimPosition: SIM_POSITION moves the user aircraft.
	CapSimPosition = "sim.position"
	// CapSimPause: SIM_PAUSE pauses and resumes the simulator, and SIM_INFO
	// Paused shows whether it is paused.
	CapSimPause = "sim.pause"
	// CapSimDemo: the simulator is the demo aircraft (panels/sim/demo),
	// which fshub flies itself. Its window (panels/flightctl) works with
	// nothing else.
	CapSimDemo = "sim.DEMO"
	// CapSimFailurePrefix + a lower-case failure name
	// ("sim.failure.engine"): SIM_FAILURE works for that failure.
	CapSimFailurePrefix = "sim.failure."
)

// SimTitle is a simulator's name (SIM_INFO Sim) for people.
func SimTitle(sim string) string {
	switch sim {
	case "FS2020":
		return "MSFS 2020"
	case "FS2024":
		return "MSFS 2024"
	case "XPLANE12":
		return "X-Plane 12"
	case "DEMO": // panels/sim/demo
		return "Demo aircraft"
	}
	return sim
}
