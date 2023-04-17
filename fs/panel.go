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

func (h *Switch) Change(value int) error {
	slog.Debug("switch value", slog.String("name", h.Name), slog.Int("pin", h.Pin), slog.Int("value", h.Value))
	if value == OFF {
		return h.On()
	}
	return h.Off()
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
