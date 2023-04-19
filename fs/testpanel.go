package fs

func NewTestPanel(fs *FlightSimulator) *Panel {
	h := &Panel{Name: "TestPanel", fs: fs}
	h.switches = []Switch{
		{Pin: 33, Name: "test 1", Value: 0, On: fs.FSComRadioSwap, Off: NoAction},
	}
	h.pots = []Potentiometer{
		{Pin: 16, Name: "throttle", Max: fs.FSSetThrotleMax, Min: fs.FSSetThrotleMin, Set: fs.FSSetThrotle, value: 0, Step: PotStandardResolution},
	}
	return h
}
