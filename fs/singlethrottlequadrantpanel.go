package fs

func NewSingleThrottleQuadrantPanel(fs FlightSimulatorInterface) *Panel {
	h := &Panel{Name: "Single Throttle Quadrant", fs: fs}
	h.pots = []Potentiometer{
		{Pin: 26, Name: "throttle", Max: fs.FSSetThrottleFull, Min: fs.FSSetThrottleCut, Set: fs.FSSetThrotle, value: 0, Step: PotStandardResolution},
		{Pin: 27, Name: "mixture", Max: fs.FSSetMixtureRich, Min: fs.FSSetMixtureLean, Set: fs.FSSetMixture, value: 0, Step: PotStandardResolution},
		{Pin: 28, Name: "propeller", Max: fs.FSSetPropellerPitchMax, Min: fs.FSSetPropellerPitchMin, Set: fs.FSSetPropellerPitch, value: 0, Step: PotStandardResolution},
	}
	h.switches = []Switch{}

	h.rotaries = []Rotary{
		{Pin: 2, Name: "elevator trim", Value: 0, Increment: fs.FSElevatorTrimUp, Decrement: fs.ElevatorTrimDown},
	}
	return h
}
