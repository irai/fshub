package fs

import (
	"errors"

	"github.com/irai/fshub/comms"
	"golang.org/x/exp/slog"
)

// Panel defines the common interface for all panels. Each panel
// must be able to process the 4 types of electronic controls: Button, Switch, Pot and Rotary
type Panel interface {
	ProcessSwitch(id int, value int) error
	ProcessPot(id int, value int) error
	ProcessRotary(id int, value int) error
	SetName(name string)
	Name() string
	IsKeyboard() bool
}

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

func (h *Switch) ChangePin(value int) error {
	if value == OFF {
		return h.On()
	}
	return h.Off()
}

const MaxPotValue = 1023

type Potentiometer struct {
	Name  string
	Pin   int
	value int
	step  int
	Max   func() error
	Min   func() error
	Set   func(value int) error
}

func (p *Potentiometer) Change(value int) error {
	diff := p.filter(value)
	if diff == 0 {
		// slog.Debug("pot discard fluctuation", slog.String("name", p.Name), slog.Int("pin", p.Pin), slog.Int("value", p.value), slog.Int("newvalue", value))
		return nil
	}
	if p.isMax() {
		slog.Debug("pot set to maximum", slog.String("name", p.Name), slog.Int("pin", p.Pin), slog.Int("value", p.value))
		return p.Max()
	}
	if p.isMin() {
		slog.Debug("pot set to minimum", slog.String("name", p.Name), slog.Int("pin", p.Pin), slog.Int("value", p.value))
		return p.Min()
	}
	slog.Debug("pot value", slog.String("name", p.Name), slog.Int("pin", p.Pin), slog.Int("value", p.value))
	return p.Set(p.value)
}

func (p *Potentiometer) isMax() bool { return p.value > MaxPotValue-p.step }
func (p *Potentiometer) isMin() bool { return p.value < p.step }

// filter update the pot with the new value based on the pot steps
func (p *Potentiometer) filter(value int) (diff int) {
	value = (value + p.value) / 2 // average last two values
	if value >= MaxPotValue-p.step && !p.isMax() {
		p.value = value
		return 1
	}
	if value <= p.step && !p.isMin() {
		p.value = value
		return -1
	}
	diff = (value - p.value) / p.step
	if diff == 0 {
		return diff
	}
	p.value = value
	return diff
}

type DummyPanel struct {
	Flags      byte
	fs         *FlightSimulator
	name       string
	isKeyboard bool
}

func (h *DummyPanel) ProcessButton(id int, value int) error { return nil }
func (h *DummyPanel) ProcessSwitch(id int, value int) error { return nil }
func (h *DummyPanel) ProcessPot(id int, value int) error    { return nil }
func (h *DummyPanel) ProcessRotary(id int, value int) error { return nil }
func (h *DummyPanel) SetName(name string)                   { h.name = name }
func (h *DummyPanel) Name() string                          { return h.name }
func (h *DummyPanel) SetKeyboard(b bool)                    { h.isKeyboard = b }
func (h *DummyPanel) IsKeyboard() bool                      { return h.isKeyboard }

func NewDummyPanel(fs *FlightSimulator) *DummyPanel {
	h := DummyPanel{fs: fs}
	return &h
}
