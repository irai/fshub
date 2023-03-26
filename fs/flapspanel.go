package fs

import (
	"fmt"
)

type FlapsPanel struct {
	name     string
	Flags    byte
	fs       *FlightSimulator
	keyboard bool
}

func NewFlapsPanel(fs *FlightSimulator) *FlapsPanel {
	h := &FlapsPanel{name: "FlapsPanel", fs: fs}
	fs.panels = append(fs.panels, h)
	return h
}

func (h *FlapsPanel) SetName(s string)   { h.name = s }
func (h *FlapsPanel) Name() string       { return h.name }
func (h *FlapsPanel) SetKeyboard(b bool) { h.keyboard = b }
func (h *FlapsPanel) IsKeyboard() bool   { return h.keyboard }

func (s *FlapsPanel) ProcessButton(id int, value int) error {
	fmt.Printf("%s button id=%d value=%d\n", s.Name(), id, value)
	return fmt.Errorf("button id=%d value=%d is not mapped: %w", id, value, ErrPinNotMapped)
}

func (s *FlapsPanel) ProcessSwitch(id int, value int) error {
	fmt.Printf("%s switch id=%d value=%d\n", s.Name(), id, value)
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
	return fmt.Errorf("switch id=%d value=%d is not mapped: %w", id, value, ErrPinNotMapped)
}
func (s *FlapsPanel) ProcessPot(id int, value int) error {
	fmt.Printf("pot    id=%d value=%d\n", id, value)
	return fmt.Errorf("pot id=%d value=%d is not mapped: %w", id, value, ErrPinNotMapped)
}

func (s *FlapsPanel) ProcessRotary(id int, value int) error {
	fmt.Printf("%s rotary id=%d value=%d\n", s.Name(), id, value)
	return fmt.Errorf("rotary id=%d value=%d is not mapped: %w", id, value, ErrPinNotMapped)
}
