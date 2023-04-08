package fs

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

func (s *TestPanel) ProcessSwitch(id int, value int) error {
	switch id {
	case 33:
		return s.fs.Keyboard.FSComRadioSwap(&com1Active)
	case 39:
		if value == ON {
			return s.fs.Keyboard.FSComRadioWholeDec(&com1Active)
		}
		return nil
	default:
	}
	return ErrPinNotMapped
}

func (s *TestPanel) ProcessPot(id int, value int) error {
	switch id {
	case 16:
		if value >= 500 {
			return s.fs.Keyboard.FSComRadioFractInc(&com1Active)
		}
		return s.fs.Keyboard.FSComRadioFractDec(&com1Active)
	}
	return ErrPinNotMapped
}

func (s *TestPanel) ProcessRotary(id int, value int) error {
	return ErrPinNotMapped
}
