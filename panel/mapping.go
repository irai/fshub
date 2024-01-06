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
// msg[4] = optional index to indicate which control to set (for example, which engine to set throttle)
// msg[5] = checksum
func (h *Mapping) ProcessSetAction(msg []string) error {
	if len(msg) != 5 || strings.ToUpper(msg[0]) != "SET" {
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
		if action == Actions[i].Name {
			return Actions[i].Set(float32(value))
		}
	}
	return fmt.Errorf("%w %s", ErrActionNotMapped, msg[2])
}

// ProcessIncAction processes an inc msg.
// msg[0] = "inc"
// msg[1] = control id - uniquely identify the panel control (can be used for remapping an action)
// msg[2] = flight simulator action
// msg[3] = value
// msg[4] = checksum
func (h *Mapping) ProcessIncAction(msg []string) error {
	if len(msg) != 5 || strings.ToLower(msg[0]) != "inc" {
		return ErrMsgInvalid
	}

	action := strings.ToUpper(msg[2])
	value, err := strconv.ParseFloat(msg[3], 32)
	if err != nil {
		return err
	}
	for i := 0; i < len(ActionsInc); i++ {
		if action == ActionsInc[i].Name {
			return ActionsInc[i].Set(float32(value))
		}
	}
	return fmt.Errorf("%w %s", ErrActionNotMapped, msg[2])
}

// ProcessSetAction processes a set msg. All set messages contain at least 3 fields
// msg[0] = "set_n"
// msg[1] = control id - uniquely identify the panel control (can be used for remapping an action)
// msg[2] = flight simulator action
// msg[3] = index to indicate which control to set (for example, which engine to set throttle)
// msg[4] = value
// msg[5] = checksum
func (h *Mapping) ProcessSetActionN(msg []string) error {
	if len(msg) != 6 || strings.ToUpper(msg[0]) != "SET_N" {
		return ErrMsgInvalid
	}
	// id, err := strconv.Atoi(msg[1])
	// if err != nil {
	// 	return err
	// }

	action := strings.ToUpper(msg[2])
	index := uint32(0)
	if v, err := strconv.Atoi(msg[3]); err == nil {
		index = uint32(v)
	}
	if index > 4 {
		index = 4
	}
	value, err := strconv.ParseFloat(msg[4], 32)
	if err != nil {
		return err
	}
	for i := 0; i < len(ActionsN); i++ {
		if action == ActionsN[i].Name {
			return ActionsN[i].SetN(index, float32(value))
		}
	}
	return fmt.Errorf("%w %s", ErrActionNotMapped, msg[2])
}

type SetAction struct {
	Name string
	Set  func(float32) error
}

// Actions is a list of all actions that can be set
var Actions = []SetAction{
	{Name: "HEADING_BUG", Set: fs.FSSetHeadingBug},
	{Name: "FLAPS", Set: fs.FSSetFlaps},
	{Name: "SPOILERS", Set: fs.FSSetSpoiler},
	{Name: "PARK_BRAKE", Set: fs.FSSetParkBrake},
	{Name: "PITOT_HEAT", Set: fs.FSSetPitotHeat},
	{Name: "AP_ON_OFF", Set: fs.FSAPSet},
	{Name: "AP_HEADING_HOLD", Set: fs.FSAPSetHeadingHold},
	{Name: "AP_ALTITUDE_HOLD", Set: fs.FSAPSetAltitudeHold},
	{Name: "AP_VERTICAL_SPEED_HOLD", Set: fs.FSAPSetVerticalSpeedHold},
	{Name: "AP_NAV_HOLD", Set: fs.FSAPSetNavHold},
	{Name: "AP_FLIGHT_DIR_HOLD", Set: fs.FSAPSetFlightDirector},
}

// ActionsInc is a list of all actions that can be incremented
var ActionsInc = []SetAction{
	{Name: "HEADING_BUG", Set: fs.FSIncHeadingBug},
	{Name: "ELEVATOR_TRIM", Set: fs.FSSetElevatorTrim},
	{Name: "AP_VERTICAL_SPEED", Set: fs.FSAPIncVerticalSpeed},
}

// ActionsN is a list of all actions that can be set with an index
var ActionsN = []SetActionN{
	{Name: "THROTTLE", SetN: fs.FSSetThrottle},
	{Name: "MIXTURE", SetN: fs.FSSetMixture},
	{Name: "PROPELLER_PITCH", SetN: fs.FSSetPropellerPitch},
	{Name: "REVERSE_THRUST", SetN: fs.FSSetReverseTrust},
	{Name: "FUEL_PUMP", SetN: fs.FSSetFuelPump},
}

type SetActionN struct {
	Name string
	SetN func(uint32, float32) error
}

func DummyAction(value float32) error {
	return nil
}

func ActionValue(function func(float32) error, value float32) func() error {
	return func() error {
		value := value
		return function(value)
	}
}

func ActionIndexValue(function func(uint32, float32) error, index uint32, value float32) func() error {
	return func() error {
		index := index
		value := value
		return function(index, value)
	}
}

func ActionIndex(function func(uint32, float32) error, index uint32) func(value float32) error {
	return func(value float32) error {
		index := index
		return function(index, value)
	}
}
