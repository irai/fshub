package panel

import (
	"errors"
	"log/slog"
	"strconv"
)

var (
	ErrPinNotMapped = errors.New("pin not mapped")
)

const maxPotValue = 1023 // 10 bits

// Potentiometer provides a common structure to handle 10 bits potentiometers.
type Potentiometer struct {
	Name  string
	Pin   int
	value int
	Set   func(value int) error
}

func from10BitsTo14Bits(value int) int {
	return value << 4
}

func (p *Potentiometer) Change(value int) error {
	diff := value - p.value
	p.value = value

	if diff == 0 {
		slog.Debug("pot discard fluctuation", slog.String("name", p.Name), slog.Int("pin", p.Pin), slog.Int("value", p.value), slog.Int("newvalue", value))
		return nil
	}
	slog.Debug("pot value", slog.String("name", p.Name), slog.Int("pin", p.Pin), slog.Int("value", p.value))
	return p.Set(from10BitsTo14Bits(p.value))
}

type Switch struct {
	Name  string
	Pin   int
	Value int
	On    func() error
	Off   func() error
}

func (h *Switch) Change(value int) error {
	slog.Debug("switch value", slog.String("name", h.Name), slog.Int("pin", h.Pin), slog.Int("value", value))
	if value == ON {
		return h.On()
	}
	return h.Off()
}

type Rotary struct {
	Name      string
	Pin       int
	Value     int
	Increment func() error
	Decrement func() error
}

func (h *Rotary) Change(value int) error {
	slog.Debug("rotary value", slog.String("name", h.Name), slog.Int("pin", h.Pin), slog.Int("value", value))
	if value > 0 {
		return h.Increment()
	}
	return h.Decrement()
}

type Mapping struct {
	Name     string
	Panel    *Panel
	Switches []Switch
	Pots     []Potentiometer
	Rotaries []Rotary
	err      error
}

// GetPinValue returns pin and value from a message if the msg is a valid switch, pot or rotary message
func (panel *Mapping) GetPinValue(msg []string) (pin int, value int, err error) {
	if len(msg) != 4 || (msg[0] != "rotary" && msg[0] != "switch" && msg[0] != "pot") {
		return 0, 0, ErrMsgInvalid
	}
	if pin, err = strconv.Atoi(msg[1]); err != nil {
		return 0, 0, err
	}
	if value, err = strconv.Atoi(msg[2]); err != nil {
		return 0, 0, err
	}
	return pin, value, nil
}

func (h *Mapping) ProcessSwitch(msg []string) error {
	pin, value, err := h.GetPinValue(msg)
	if err != nil {
		return err
	}
	for i := 0; i < len(h.Switches); i++ {
		if pin == h.Switches[i].Pin {
			return h.Switches[i].Change(value)
		}
	}
	return ErrPinNotMapped
}

func (h *Mapping) ProcessPot(msg []string) (err error) {
	pin, value, err := h.GetPinValue(msg)
	if err != nil {
		return err
	}
	for i := 0; i < len(h.Pots); i++ {
		if pin == h.Pots[i].Pin {
			return h.Pots[i].Change(value)
		}
	}
	return ErrPinNotMapped
}

func (h *Mapping) ProcessRotary(msg []string) error {
	pin, value, err := h.GetPinValue(msg)
	if err != nil {
		return err
	}
	for i := 0; i < len(h.Rotaries); i++ {
		if pin == h.Rotaries[i].Pin {
			return h.Rotaries[i].Change(value)
		}
	}
	return ErrPinNotMapped
}
