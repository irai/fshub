package fs

func NewTestPanel(fs FlightSimulatorInterface) *Panel {
	h := &Panel{Name: "TestPanel", fs: fs}
	h.switches = []Switch{
		{Pin: 33, Name: "test 1", Value: 0, On: fs.FSComRadioSwap, Off: NoAction},
	}
	h.pots = []Potentiometer{
		{Pin: 16, Name: "throttle", Max: fs.FSSetThrottleFull, Min: fs.FSSetThrottleCut, Set: fs.FSSetThrotle, value: 0, Step: PotStandardResolution},
	}
	return h
}

func NewKeyboardPanel(fs FlightSimulatorInterface) *Panel {
	h := &Panel{Name: "KeyboardPanel", fs: fs}
	return h
}
