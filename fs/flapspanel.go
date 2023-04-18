package fs

func NewFlapsPanel(fs *FlightSimulator) *GenericPanel {
	h := &GenericPanel{name: "FlapsPanel", fs: fs}
	h.pots = []Potentiometer{}
	h.switches = []Switch{
		{Pin: 2, Name: "mags off", Value: 0, On: fs.Keyboard.FSMagsOff, Off: NoAction},
		{Pin: 3, Name: "right mag", Value: 0, On: fs.Keyboard.FSRightMagON, Off: NoAction},
		{Pin: 4, Name: "left mag", Value: 0, On: fs.Keyboard.FSLeftMagON, Off: NoAction},
		{Pin: 5, Name: "both mags", Value: 0, On: fs.Keyboard.FSBothMags, Off: NoAction},
		{Pin: 6, Name: "start engine", Value: 0, On: fs.Keyboard.FSEngineStart, Off: NoAction},
		{Pin: 7, Name: "flaps retract", Value: 0, On: fs.Keyboard.FSFlapsRetract, Off: NoAction},
		{Pin: 8, Name: "flaps 10%", Value: 0, On: fs.Keyboard.FSFlaps10, Off: NoAction},
		{Pin: 9, Name: "flaps 20%", Value: 0, On: fs.Keyboard.FSFlaps20, Off: NoAction},
		{Pin: 10, Name: "flaps full", Value: 0, On: fs.Keyboard.FSFlapsFull, Off: NoAction},
		{Pin: 11, Name: "park brake toggle", Value: 0, On: fs.Keyboard.FSParkBrakeToggle, Off: fs.Keyboard.FSParkBrakeToggle},
		{Pin: 19, Name: "fuel off/on", Value: 0, On: fs.Keyboard.FSFuelOff, Off: fs.Keyboard.FSFuelOn},
		{Pin: 20, Name: "fuel left tank", Value: 0, On: fs.Keyboard.FSFuelLeftTank, Off: NoAction},
		{Pin: 21, Name: "fuel right tank", Value: 0, On: fs.Keyboard.FSFuelRightTank, Off: NoAction},
	}
	return h
}

/*
func (s *FlapsPanel) ProcessSwitch(id int, value int) error {
	switch id {
	case 2:
		if value == ON {
			return s.fs.Keyboard.FSMagsOff()
		}
		return nil
	case 3:
		if value == ON {
			return s.fs.Keyboard.FSRightMagON()
		}
		return nil
	case 4:
		if value == ON {
			return s.fs.Keyboard.FSLeftMagON()
		}
		return nil
	case 5:
		if value == ON {
			return s.fs.Keyboard.FSBothMags()
		}
		return nil
	case 6:
		if value == ON {
			return s.fs.Keyboard.FSEngineStart()
		}
		return nil
	case 7:
		if value == ON {
			return s.fs.Keyboard.FSFlapsRetract()
		}
		return nil
	case 8:
		if value == ON {
			return s.fs.Keyboard.FSFlaps10()
		}
		return nil
	case 9:
		if value == ON {
			return s.fs.Keyboard.FSFlaps20()
		}
		return nil
	case 10:
		if value == ON {
			return s.fs.Keyboard.FSFlapsFull()
		}
		return nil
	case 11:
		if value == ON {
			return s.fs.Keyboard.FSParkBreakToggle()
		}
		return s.fs.Keyboard.FSParkBreakToggle()
	case 19:
		if value == ON {
			return s.fs.Keyboard.FSFuelOff()
		}
		return s.fs.Keyboard.FSFuelOn()
	case 20:
		if value == ON {
			return s.fs.Keyboard.FSFuelLeftTank()
		}
		return nil
	case 21:
		if value == ON {
			return s.fs.Keyboard.FSFuelRightTank()
		}
		return nil

	}
	return ErrPinNotMapped
}
func (s *FlapsPanel) ProcessPot(id int, value int) error {
	return ErrPinNotMapped
}

func (s *FlapsPanel) ProcessRotary(id int, value int) error {
	return ErrPinNotMapped
}

*/
