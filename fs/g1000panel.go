package fs

import (
	"errors"
	"fmt"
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

// { "com 1/2 switch", 1, { &com1StbSwapKeys, &com1StbSwapKeys, &com1StbSwapKeys, &com1StbSwapKeys }, 0, 0, 0, 1 },
// { "set heading bug", 11, { &setHeadingBugKeys, NULL, &setHeadingBugKeys, NULL }, 0, 0, 0, 1 },
// { "set altitude", 16, { &setHeadingBugKeys, NULL, &setHeadingBugKeys, NULL }, 0, 0, 0, 1 },
// { "swap com stdby", 26, { &com1StbSwapKeys, NULL, NULL, NULL }, 0, 0, 0, 1 }
func (s *G1000) ProcessButton(id int, value int) error {
	fmt.Printf("%s button id=%d value=%d\n", s.Name(), id, value)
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
	return fmt.Errorf("button id=%d value=%d is not mapped: %w", id, value, ErrPinNotMapped)
}

func (s *G1000) ProcessSwitch(id int, value int) error {
	fmt.Printf("%s switch id=%d value=%d\n", s.Name(), id, value)
	return fmt.Errorf("switch id=%d value=%d is not mapped: %w", id, value, ErrPinNotMapped)
}
func (s *G1000) ProcessPot(id int, value int) error {
	fmt.Printf("pot    id=%d value=%d\n", id, value)
	return fmt.Errorf("pot id=%d value=%d is not mapped: %w", id, value, ErrPinNotMapped)
}

// { "com freq", &focusFrequency, 27, &com1StbFreqUpKeys, 0, &com1StbFreqDownKeys, 1, &com1StbSwapKeys, 0, 0, 0 },
// { "com freq dec", &focusFrequencyDec, 7, &com1StbFreqDecUpKeys, 8, &com1StbFreqDecDownKeys, 1, NULL, 0, 0, 0 },
// { "heading bug", &focusReset, 9, &incHeadingBugKeys, 10, &decHeadingBugKeys, 11, &setHeadingBugKeys, 0, 0, 0 },
// { "altitude", &focusReset, 12, &increaseAltKeys, 13, &decreaseAltKeys, 16, NULL, 0, 0, 0 },
// { "altitude dec", &focusReset, 14, &increaseAltKeys, 15, &decreaseAltKeys, 16, NULL, 0, 0, 0 }
func (s *G1000) ProcessRotary(id int, value int) error {
	fmt.Printf("%s rotary id=%d value=%d\n", s.Name(), id, value)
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
	return fmt.Errorf("rotary id=%d value=%d is not mapped: %w", id, value, ErrPinNotMapped)
}
