package fs

import (
	"errors"

	"github.com/irai/fshub/comms"
)

// Panel defines the common interface for all panels. Each panel
// must be able to process the 4 types of electronic controls: Button, Switch, Pot and Rotary
type Panel interface {
	ProcessButton(id int, value int) error
	ProcessSwitch(id int, value int) error
	ProcessPot(id int, value int) error
	ProcessRotary(id int, value int) error
	SetName(name string)
	Name() string
	// SetKeyboard(bool)
	IsKeyboard() bool
}

const ON = comms.LOW
const OFF = comms.HIGH

var (
	ErrInvPanel     = errors.New("invalid panel identifier")
	ErrPinNotMapped = errors.New("pin not mapped")
)

const Increment = 0
const Decrement = 1

type pot struct {
	name      string
	value     int
	step      int
	direction int
}

func (p *pot) isMax() bool { return (1000 / p.step) <= p.value } // 1000 maximum reading from debounced pot
func (p *pot) isMin() bool { return p.value <= 1 }

// level value will update the pot with the new value based on the pot steps
func (p *pot) levelValue(value int) (int, bool) {
	previous := p.value
	p.value = value / p.step
	// if min or max; diff is zero.
	// cannot sent any additional keys to FS
	diff := 0
	if p.isMin() || p.isMax() {
		diff = 0
	} else {
		diff = p.value - previous
	}

	changed := false
	// changed direction
	if diff > 0 && p.direction != Increment {
		p.direction = Increment
		changed = true
	} else if diff < 0 && p.direction != Decrement {
		p.direction = Decrement
		changed = true
	}
	return diff, changed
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
