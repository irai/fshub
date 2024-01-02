package panel

import (
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"github.com/irai/fshub/fs"
)

var (
	ErrPinNotMapped    = errors.New("pin not mapped")
	ErrActionNotMapped = errors.New("action not mapped")
)

const maxPotValue = 1023 // 10 bits

// Potentiometer provides a common structure to handle 10 bits potentiometers.
type Potentiometer struct {
	Name  string
	Pin   int
	value float32
	Set   func(value float32) error
}

// func from10BitsTo14Bits(value int) int {
// 	return value << 4
// }

func (p *Potentiometer) Change(value float32) error {
	if int(value) == int(p.value) {
		slog.Debug("pot discard fluctuation", slog.String("name", p.Name), slog.Int("pin", p.Pin), slog.Any("value", p.value), slog.Any("newvalue", value))
		return nil
	}
	p.value = value

	slog.Debug("pot value", slog.String("name", p.Name), slog.Int("pin", p.Pin), slog.Float64("value", float64(p.value)))
	return p.Set(float32(p.value/maxPotValue) * 100)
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
			return h.Pots[i].Change(float32(value))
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

// ProcessSetAction processes a set msg. All set messages contain at least 3 fields
// msg[0] = "set"
// msg[1] = control id - uniquely identify the panel control (can be used for remapping an action)
// msg[2] = flight simulator action
// msg[3] = value
// msg[4] = checksum
func (h *Mapping) ProcessSetAction(msg []string) error {
	if len(msg) != 5 || msg[0] != "set" {
		return ErrMsgInvalid
	}
	// id, err := strconv.Atoi(msg[1])
	// if err != nil {
	// 	return err
	// }
	action := strings.ToUpper(msg[2])
	value, err := strconv.ParseFloat(msg[3], 32)
	if err != nil {
		return err
	}
	for i := 0; i < len(Actions); i++ {
		if action == Actions[i].Action {
			return Actions[i].Set(float32(value))
		}
	}
	return fmt.Errorf("%w %s", ErrActionNotMapped, msg[2])
}

type SetAction struct {
	Action string
	Set    func(float32) error
}

var Actions = []SetAction{
	{Action: "FLAPS", Set: fs.FSSetFlaps},
	{Action: "SPOILERS", Set: fs.FSSetSpoiler},
	{Action: "THROTTLE", Set: fs.FSSetThrottle},
	{Action: "MIXTURE", Set: fs.FSSetMixture},
	{Action: "PROPELLER_PITCH", Set: fs.FSSetPropellerPitch},
	{Action: "REVERSE_THRUST", Set: fs.FSSetReverseTrust},
}

func DummyAction(value float32) error {
	return nil
}

func ActionON(function func(float32) error) func(float32) error {
	return func(float32) error {
		return function(1)
	}
}

func ActionOFF(function func(float32) error) func(float32) error {
	return func(float32) error {
		return function(0)
	}
}

var IncDecActions = []SetAction{
	{Action: "VERTICAL_SPEED", Set: DummyAction},
}
