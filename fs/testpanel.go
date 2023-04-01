package fs

import (
	"fmt"
)

type TestPanel struct {
	name  string
	Flags byte
	fs    *FlightSimulator
}

func NewTestPanel(fs *FlightSimulator) *TestPanel {
	h := &TestPanel{name: "TestPanel", fs: fs}
	fs.panels = append(fs.panels, h)
	return h
}

func (h *TestPanel) SetName(s string) { h.name = s }
func (h *TestPanel) Name() string     { return h.name }
func (h *TestPanel) IsKeyboard() bool { return (h.Flags & 0x80) == 0x80 }

func (s *TestPanel) ProcessButton(id int, value int) error {
	fmt.Printf("%s button id=%d value=%d\n", s.Name(), id, value)
	switch id {
	case 33:
		return s.fs.Keyboard.FSComRadioSwap(&com1Active)
	}
	return fmt.Errorf("button id=%d value=%d is not mapped: %w", id, value, ErrPinNotMapped)
}

func (s *TestPanel) ProcessSwitch(id int, value int) error {
	fmt.Printf("%s switch id=%d value=%d\n", s.Name(), id, value)
	switch id {
	case 39:
		if value == ON {
			return s.fs.Keyboard.FSComRadioWholeDec(&com1Active)
		}
		return nil
	default:
	}
	return fmt.Errorf("switch id=%d value=%d is not mapped: %w", id, value, ErrPinNotMapped)
}

func (s *TestPanel) ProcessPot(id int, value int) error {
	fmt.Printf("%s pot id=%d value=%d\n", s.Name(), id, value)
	switch id {
	case 16:
		if value >= 500 {
			return s.fs.Keyboard.FSComRadioFractInc(&com1Active)
		}
		return s.fs.Keyboard.FSComRadioFractDec(&com1Active)
	}
	return fmt.Errorf("pot id=%d value=%d is not mapped: %w", id, value, ErrPinNotMapped)
}

// { "com freq", &focusFrequency, 27, &com1StbFreqUpKeys, 0, &com1StbFreqDownKeys, 1, &com1StbSwapKeys, 0, 0, 0 },
// { "com freq dec", &focusFrequencyDec, 7, &com1StbFreqDecUpKeys, 8, &com1StbFreqDecDownKeys, 1, NULL, 0, 0, 0 },
// { "heading bug", &focusReset, 9, &incHeadingBugKeys, 10, &decHeadingBugKeys, 11, &setHeadingBugKeys, 0, 0, 0 },
// { "altitude", &focusReset, 12, &increaseAltKeys, 13, &decreaseAltKeys, 16, NULL, 0, 0, 0 },
// { "altitude dec", &focusReset, 14, &increaseAltKeys, 15, &decreaseAltKeys, 16, NULL, 0, 0, 0 }
func (s *TestPanel) ProcessRotary(id int, value int) error {
	fmt.Printf("%s rotary id=%d value=%d\n", s.Name(), id, value)
	return fmt.Errorf("rotary id=%d value=%d is not mapped: %w", id, value, ErrPinNotMapped)
}
