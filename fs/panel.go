package fs

import (
	"errors"

	"github.com/irai/fshub/comms"
)

type Panel interface {
	ProcessButton(id int, value int) error
	ProcessSwitch(id int, value int) error
	ProcessPot(id int, value int) error
	ProcessRotary(id int, value int) error
	SetName(string)
	Name() string
	SetKeyboard(bool)
	IsKeyboard() bool
}

const ON = comms.LOW
const OFF = comms.HIGH

var (
	ErrInvPanel     = errors.New("invalid panel identifier")
	ErrPinNotMapped = errors.New("pin not mapped")
)
