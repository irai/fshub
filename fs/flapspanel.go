package fs

func NewFlapsPanel(fs FlightSimulatorInterface) *Panel {
	h := &Panel{Name: "FlapsPanel", fs: fs}
	h.Pots = []Potentiometer{}
	h.Switches = []Switch{
		{Pin: 2, Name: "mags off", Value: 0, On: fs.FSMagsOff, Off: NoAction},
		{Pin: 3, Name: "right mag", Value: 0, On: fs.FSRightMagON, Off: NoAction},
		{Pin: 4, Name: "left mag", Value: 0, On: fs.FSLeftMagON, Off: NoAction},
		{Pin: 5, Name: "both mags", Value: 0, On: fs.FSBothMags, Off: NoAction},
		{Pin: 6, Name: "start engine", Value: 0, On: fs.FSEngineStart, Off: NoAction},
		{Pin: 7, Name: "flaps retract", Value: 0, On: fs.FSFlapsRetract, Off: NoAction},
		{Pin: 8, Name: "flaps 10%", Value: 0, On: fs.FSFlaps10, Off: NoAction},
		{Pin: 9, Name: "flaps 20%", Value: 0, On: fs.FSFlaps20, Off: NoAction},
		{Pin: 10, Name: "flaps full", Value: 0, On: fs.FSFlapsFull, Off: NoAction},
		{Pin: 11, Name: "park brake toggle", Value: 0, On: fs.FSParkBrakeOff, Off: fs.FSParkBrakeOn},
		{Pin: 12, Name: "carby heat", Value: 0, Off: fs.FSCarbyHeatOff, On: fs.FSCarbyHeatOn},
		{Pin: 13, Name: "gear", Value: 0, Off: fs.FSGearUp, On: fs.FSGearDown},
		{Pin: 19, Name: "fuel off/on", Value: 0, On: fs.FSFuelOff, Off: NoAction},
		{Pin: 20, Name: "fuel left tank", Value: 0, On: fs.FSFuelLeftTank, Off: NoAction},
		{Pin: 21, Name: "fuel right tank", Value: 0, On: fs.FSFuelRightTank, Off: NoAction},
	}
	return h
}
