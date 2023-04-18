package fs

import (
	"errors"
)

var ErrPanelDescriptor = errors.New("missing or invalid panel descriptor")

func NewG1000(fs *FlightSimulator) *GenericPanel {
	h := &GenericPanel{name: "G1000", fs: fs}
	h.switches = []Switch{
		{Pin: 1, Name: "com 1/2 toggle", Value: 0, On: fs.FSCom1Com2Toggle, Off: NoAction},
		{Pin: 11, Name: "heading bug", Value: 0, On: fs.Keyboard.FSSetHeadingBug, Off: fs.Keyboard.FSSetHeadingBug},
		{Pin: 26, Name: "com swap", Value: 0, On: fs.FSComRadioSwap, Off: NoAction},
	}
	h.rotaries = []Rotary{
		{Pin: 7, Name: "com radio fraction increment", Value: 0, Increment: fs.FSComRadioFractInc, Decrement: fs.FSComRadioFractDec},
		{Pin: 27, Name: "com radio whole increment", Value: 0, Increment: fs.FSComRadioWholeInc, Decrement: fs.FSComRadioWholeDec},
		{Pin: 9, Name: "heading bug", Value: 0, Increment: fs.Keyboard.FSIncHeadingBug, Decrement: fs.Keyboard.FSDecHeadingBug},
		{Pin: 12, Name: "increase altitude", Value: 0, Increment: fs.Keyboard.FSIncAltitude, Decrement: fs.Keyboard.FSDecAltitude},
		{Pin: 14, Name: "increase altitude", Value: 0, Increment: fs.Keyboard.FSIncAltitude, Decrement: fs.Keyboard.FSDecAltitude},
	}
	return h
}

/*
func (s *G1000) ProcessSwitch(id int, value int) error {
	slog.Debug("process switch", slog.String("panel", s.name), slog.Int("pin", id), slog.Int("value", value))
	switch id {
	case 1:
		if value == ON {
			s.fs.FSCom1Com2Toggle()
		}
		return nil
	case 11:
		return s.fs.Keyboard.FSSetHeadingBug()
		// case 16: return s.fs.Keyboard.FSSetAltitude()
	case 26: // push button
		if value == ON {
			return s.fs.FSComRadioSwap()
		}
		return nil
	}
	return ErrPinNotMapped
}

func (s *G1000) ProcessPot(id int, value int) error {
	return ErrPinNotMapped
}

func (s *G1000) ProcessRotary(id int, value int) error {
	switch id {
	case 7, 8:
		if value > 0 {
			return s.fs.FSComRadioFractInc()
		}
		return s.fs.FSComRadioFractDec()
	case 27, 0:
		if value > 0 {
			return s.fs.FSComRadioWholeInc()
		}
		return s.fs.FSComRadioWholeDec()
	case 9, 10:
		if value > 0 {
			return s.fs.Keyboard.FSIncHeadingBug()
		}
		return s.fs.Keyboard.FSDecHeadingBug()
	case 12, 13:
		if value > 0 {
			return s.fs.Keyboard.FSIncAltitude()
		}
		return s.fs.Keyboard.FSDecAltitude()
	case 14, 15:
		if value > 0 {
			return s.fs.Keyboard.FSIncAltitude()
		}
		return s.fs.Keyboard.FSDecAltitude()
	}
	return ErrPinNotMapped
}
*/
