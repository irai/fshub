package fs

import (
	"container/list"
	"fmt"
	"sync"
	"time"

	"github.com/irai/fshub/comms"
)

type Keyboard struct {
	serial *comms.Serial
	active string // last active key in FS
	list   *list.List
	C      chan bool
	m      sync.Mutex
}

func NewKeyboard(f *comms.Serial) *Keyboard {
	return &Keyboard{
		serial: f,
		list:   list.New(),
		C:      make(chan bool, 1),
	}
}

func (k *Keyboard) Push(seq *KeySequence) error {
	fmt.Println("keyboard: push", seq)
	k.m.Lock()
	k.list.PushBack(seq)
	k.m.Unlock()
	if len(k.C) == 0 {
		k.C <- true
	}
	return nil
}

func (k *Keyboard) Pop() *KeySequence {
	k.m.Lock()
	defer k.m.Unlock()
	if e := k.list.Front(); e != nil {
		var seq *KeySequence = e.Value.(*KeySequence)
		k.list.Remove(e)
		fmt.Println("keyboard: pop", seq)
		return seq
	}
	return nil
}

func (k *Keyboard) Delete(name string) {
	k.m.Lock()
	defer k.m.Unlock()
	for e := k.list.Front(); e != nil; e = e.Next() {
		s := e.Value.(*KeySequence)
		if s.Name == name {
			tmp := e.Next()
			k.list.Remove(e)
			e = tmp
		}
	}
}

func (k *Keyboard) ServeKeys() error {
	const maxSendAhead = time.Duration(time.Millisecond * 256)
	const keyPressDelay = time.Duration(time.Millisecond * 16)
	var timeout time.Time

	for {
		s := k.Pop()
		if s == nil {
			<-k.C
			continue
		}

		t := append([]byte{byte(comms.KEYSTROKES)}, s.Seq...)
		fmt.Println("keyboard: sending", k.serial.Name, s.Name, t)
		now := time.Now()
		k.serial.Write(t)

		d := time.Duration(keyPressDelay * time.Duration(len(s.Seq)))
		if timeout.Before(now) {
			timeout = now.Add(d)
			continue
		}

		timeout = timeout.Add(d)
		if timeout.Sub(now) > maxSendAhead {
			time.Sleep(d)
		}
	}
}

// func (k *Keyboard) send(b []byte) error {
// err := k.serial.Write(append([]byte{byte(comms.KEYSTROKES)}, b...))
// return err
// }

func (k *Keyboard) FSMasterOn() error {
	// keys := KeySequence{Name: "alternator on", Seq: []byte{KEY_RIGHT_CTRL, 'a'}} // custom
	return k.Push(&masterOnKeys)
}

func (k *Keyboard) FSMasterOff() error {
	// var keys = []byte{KEY_RIGHT_ALT, 'a'} // custom
	return k.Push(&masterOffKeys)
}

func (k *Keyboard) FSAlternatorOn() error {
	// keys := KeySequence{Name: "alternator on", Seq: []byte{KEY_RIGHT_CTRL, 'a'}} // custom
	return k.Push(&alternatorOnKeys)
}

func (k *Keyboard) FSAlternatorOff() error {
	// var keys = []byte{KEY_RIGHT_ALT, 'a'} // custom
	return k.Push(&alternatorOffKeys)
}

func (k *Keyboard) FSSetHeadingBug() error {
	// var keys = []byte{KEY_LEFT_CTRL, 'H'}
	// return k.Send(keys)
	return nil
}

func (k *Keyboard) FSIncHeadingBug() error {
	// var keys = []byte{KEY_LEFT_CTRL, KEY_INSERT}
	return k.Push(&incHeadingBugKeys)
}

func (k *Keyboard) FSDecHeadingBug() error {
	// var keys = []byte{KEY_LEFT_CTRL, KEY_DELETE}
	return k.Push(&decHeadingBugKeys)
}

func (k *Keyboard) FSDecAltitude() error {
	// var keys = []byte{KEY_LEFT_CTRL, KEY_PAGE_DOWN}
	return k.Push(&decreaseAltKeys)
}

func (k *Keyboard) FSIncAltitude() error {
	// var keys = []byte{KEY_LEFT_CTRL, KEY_PAGE_UP}
	return k.Push(&increaseAltKeys)
}

func (k *Keyboard) setCom1Active() {
	if k.active == "com1" {
		return
	}
	// var keys = []byte{'c'}
	k.Push(&com1StbFreqFocusKeys)
	k.active = "com1"
}

func (k *Keyboard) setCom1DecimalActive() {
	if k.active == "com1dec" {
		return
	}
	// var keys = []byte{'t', 'c', 'c'}
	k.Push(&com1StbFreqDecFocusKeys)
	k.active = "com1dec"
}

func (k *Keyboard) FSCom1Swap() error {
	// var keys = []byte{KEY_LEFT_ALT, 'u'}
	return k.Push(&com1StbSwapKeys)
}

func (k *Keyboard) FSCom1DecDecimalFreq() error {
	k.setCom1DecimalActive()
	// var keys = []byte{KEY_LEFT_CTRL, KEYPAD_MINUS}
	return k.Push(&com1StbFreqDecDownKeys)
}

func (k *Keyboard) FSCom1IncDecimalFreq() error {
	k.setCom1DecimalActive()
	// var keys = []byte{KEY_LEFT_CTRL, KEYPAD_PLUS}
	return k.Push(&com1StbFreqDecUpKeys)
}
func (k *Keyboard) FSCom1DecFreq() error {
	k.setCom1Active()
	// var keys = []byte{KEY_LEFT_CTRL, KEYPAD_MINUS}
	return k.Push(&com1StbFreqDownKeys)
}
func (k *Keyboard) FSCom1IncFreq() error {
	k.setCom1Active()
	// var keys = []byte{KEY_LEFT_CTRL, KEYPAD_PLUS}
	return k.Push(&com1StbFreqUpKeys)
}
func (k *Keyboard) FSFlapsFull() error {
	// var keys = []byte{KEY_F8}
	return k.Push(&flapsFullKeys)
}

func (k *Keyboard) FSFlaps10() error {
	// var keys = []byte{KEY_LEFT_ALT, 'f'} // not available - set custom key in FS - Flaps 1
	return k.Push(&flaps10Keys)
}

func (k *Keyboard) FSFlaps20() error {
	// var keys = []byte{KEY_LEFT_ALT, 'g'} // not available - set custom key in FS - Flaps 2
	return k.Push(&flaps20Keys)
}

func (k *Keyboard) FSFlapsRetract() error {
	return k.Push(&flapsRetractKeys)
}

func (k *Keyboard) FSMagsOff() error {
	return k.Push(&magnetoOffKeys)
}

func (k *Keyboard) FSRightMagON() error {
	return k.Push(&magnetoRightKeys)
}
func (k *Keyboard) FSLeftMagON() error {
	return k.Push(&magnetoLeftKeys)
}
func (k *Keyboard) FSBothMags() error {
	return k.Push(&magnetoBothKeys)
}
func (k *Keyboard) FSEngineStart() error {
	return k.Push(&magnetoStartKeys)
}
func (k *Keyboard) FSParkBreakToggle() error {
	return k.Push(&parkingBreakKeys)
}
func (k *Keyboard) FSFuelBothTanks() error {
	return nil
}

func (k *Keyboard) FSFuelOff() error {
	return k.Push(&fuelTankOffToggle)
}

func (k *Keyboard) FSFuelOn() error {
	return k.Push(&fuelTankOffToggle)
}

func (k *Keyboard) FSFuelLeftTank() error {
	return k.Push(&fuelTankLeft)
}
func (k *Keyboard) FSFuelRightTank() error {
	return k.Push(&fuelTankRight)
}
