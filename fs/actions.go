package fs

import (
	"errors"
	"fmt"

	"github.com/irai/fshub/comms"
)

var (
	ErrPinNotMapped = errors.New("pin not mapped")
)

type FlightSimulator struct {
	Keyboard  *Keyboard
	G1000     *G1000
	TestPanel *TestPanel
}

func NewFlightSimulator() (*FlightSimulator, error) {
	h := FlightSimulator{}
	// h.Keyboard = NewKeyboard(bytes.NewBuffer(nil))
	h.G1000 = NewG1000(&h)
	h.TestPanel = NewTestPanel(&h)
	return &h, nil
}

type Keyboard struct {
	serial *comms.Serial
	active string // last active key in FS
}

func NewKeyboard(f *comms.Serial) *Keyboard {
	return &Keyboard{
		serial: f,
	}
}

func (k *Keyboard) Send(b []byte) error {
	err := k.serial.Write(append([]byte{byte(comms.KEYSTROKES)}, b...))
	return err
}

func (k *Keyboard) FSAlternatorOn() error {
	var keys = []byte{KEY_RIGHT_CTRL, 'a'} // custom
	return k.Send(keys)

}

func (k *Keyboard) FSAlternatorOff() error {
	var keys = []byte{KEY_RIGHT_ALT, 'a'} // custom
	return k.Send(keys)
}

func (k *Keyboard) FSSetHeadingBug() error {
	var keys = []byte{KEY_LEFT_CTRL, 'H'}
	return k.Send(keys)
}

func (k *Keyboard) FSIncHeadingBug() error {
	var keys = []byte{KEY_LEFT_CTRL, KEY_INSERT}
	return k.Send(keys)
}
func (k *Keyboard) FSDecHeadingBug() error {
	var keys = []byte{KEY_LEFT_CTRL, KEY_DELETE}
	return k.Send(keys)
}
func (k *Keyboard) FSDecAltitude() error {
	var keys = []byte{KEY_LEFT_CTRL, KEY_PAGE_DOWN}
	return k.Send(keys)
}

func (k *Keyboard) FSIncAltitude() error {
	var keys = []byte{KEY_LEFT_CTRL, KEY_PAGE_UP}
	return k.Send(keys)
}

func (k *Keyboard) setCom1Active() {
	if k.active == "com1" {
		return
	}
	var keys = []byte{'c'}
	k.Send(keys)
	k.active = "com1"
}
func (k *Keyboard) setCom1DecimalActive() {
	if k.active == "com1dec" {
		return
	}
	var keys = []byte{'t', 'c', 'c'}
	k.Send(keys)
	k.active = "com1dec"
}
func (k *Keyboard) FSCom1Swap() error {
	fmt.Println("tx com1 swap")
	var keys = []byte{KEY_LEFT_ALT, 'u'}
	return k.Send(keys)
}

func (k *Keyboard) FSCom1DecDecimalFreq() error {
	fmt.Println("tx com1 decrement decimal frequency")
	k.setCom1DecimalActive()
	var keys = []byte{KEY_LEFT_CTRL, KEYPAD_MINUS}
	return k.Send(keys)
}
func (k *Keyboard) FSCom1IncDecimalFreq() error {
	k.setCom1DecimalActive()
	var keys = []byte{KEY_LEFT_CTRL, KEYPAD_PLUS}
	return k.Send(keys)
}
func (k *Keyboard) FSCom1DecFreq() error {
	k.setCom1Active()
	var keys = []byte{KEY_LEFT_CTRL, KEYPAD_MINUS}
	return k.Send(keys)
}
func (k *Keyboard) FSCom1IncFreq() error {
	k.setCom1Active()
	var keys = []byte{KEY_LEFT_CTRL, KEYPAD_PLUS}
	return k.Send(keys)
}
func (k *Keyboard) FSFlapsFull() error {
	var keys = []byte{KEY_F8}
	return k.Send(keys)
}

func (k *Keyboard) FSFlaps10() error {
	var keys = []byte{KEY_LEFT_ALT, 'f'} // not available - set custom key in FS - Flaps 1
	return k.Send(keys)
}
func (k *Keyboard) FSFlaps20() error {
	var keys = []byte{KEY_LEFT_ALT, 'g'} // not available - set custom key in FS - Flaps 2
	return k.Send(keys)
}
func (k *Keyboard) FSFlapsRetract() error {
	var keys = []byte{KEY_F5}
	return k.Send(keys)
}
