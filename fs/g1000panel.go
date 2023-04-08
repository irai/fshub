package fs

import (
	"errors"
)

type G1000 struct {
	name      string
	Flags     byte
	fs        *FlightSimulator
	activeCom *comRadioEvent
	keyboard  bool
}

var ErrPanelDescriptor = errors.New("missing or invalid panel descriptor")

func NewG1000(fs *FlightSimulator) *G1000 {
	h := &G1000{name: "G1000", fs: fs, activeCom: &com1Active}
	fs.panels = append(fs.panels, h)
	return h
}

func (h *G1000) SetName(s string)   { h.name = s }
func (h *G1000) Name() string       { return h.name }
func (h *G1000) SetKeyboard(b bool) { h.keyboard = b }
func (h *G1000) IsKeyboard() bool   { return h.keyboard }

func (h *G1000) swapComRadio() {
	if h.activeCom == &com1Active {
		h.activeCom = &com2Active
		return
	}
	h.activeCom = &com1Active
}

func (s *G1000) ProcessSwitch(id int, value int) error {
	switch id {
	case 1:
		if value == ON {
			s.swapComRadio()
		}
		return nil
	case 11:
		return s.fs.Keyboard.FSSetHeadingBug()
		// case 16: return s.fs.Keyboard.FSSetAltitude()
	case 26: // push button
		if value == ON {
			return s.fs.Keyboard.FSComRadioSwap(s.activeCom)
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
			return s.fs.Keyboard.FSComRadioFractInc(s.activeCom)
		}
		return s.fs.Keyboard.FSComRadioFractDec(s.activeCom)
	case 27, 0:
		if value > 0 {
			return s.fs.Keyboard.FSComRadioWholeInc(s.activeCom)
		}
		return s.fs.Keyboard.FSComRadioWholeDec(s.activeCom)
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
