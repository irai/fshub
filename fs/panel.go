package fs

import (
	"errors"

	"github.com/irai/fshub/comms"
	"golang.org/x/exp/slog"
)

const ON = comms.LOW
const OFF = comms.HIGH

var (
	ErrInvPanel     = errors.New("invalid panel identifier")
	ErrPinNotMapped = errors.New("pin not mapped")
)

func NoAction() error { return nil }

type Switch struct {
	Name  string
	Pin   int
	Value int
	On    func() error
	Off   func() error
}

func (h *Switch) Change(value int) error {
	slog.Debug("switch value", slog.String("name", h.Name), slog.Int("pin", h.Pin), slog.Int("value", value))
	if value == OFF {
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

type Panel struct {
	Name     string
	Flags    byte
	fs       *FlightSimulator
	keyboard bool
	switches []Switch
	pots     []Potentiometer
	rotaries []Rotary
}

func (h *Panel) SetKeyboard(b bool) { h.keyboard = b }
func (h *Panel) IsKeyboard() bool   { return h.keyboard }

func (h *Panel) ProcessSwitch(pin int, value int) error {
	for i := 0; i < len(h.switches); i++ {
		if pin == h.switches[i].Pin {
			return h.switches[i].Change(value)
		}
	}
	return ErrPinNotMapped
}

func (h *Panel) ProcessPot(pin int, value int) (err error) {
	for i := 0; i < len(h.pots); i++ {
		if pin == h.pots[i].Pin {
			return h.pots[i].Change(value)
		}
	}
	return ErrPinNotMapped
}

func (h *Panel) ProcessRotary(pin int, value int) error {
	for i := 0; i < len(h.rotaries); i++ {
		if pin == h.rotaries[i].Pin {
			return h.rotaries[i].Change(value)
		}
	}
	return ErrPinNotMapped
}
