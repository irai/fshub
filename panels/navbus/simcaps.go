package navbus

// Capabilities of the sim panel's instructor service (panels/sim
// Instructor), here so the instructor station can look for them without
// importing the sim panel.
const (
	// CapSimPosition: SIM_POSITION moves the user aircraft.
	CapSimPosition = "sim.position"
	// CapSimFailurePrefix + a lower-case failure name
	// ("sim.failure.engine"): SIM_FAILURE works for that failure.
	CapSimFailurePrefix = "sim.failure."
)
