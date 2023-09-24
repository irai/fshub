package fs2020

import (
	"container/list"
	"fmt"
	"sync"
	"time"

	"log/slog"

	"github.com/irai/fshub/comms"
	"github.com/irai/fshub/fs"
)

// directional emulates a directional control via the keyboard.
// this is useful to control sliding and rotary controls such as
// throttle and radio where we need to change direction quickly depending
// on user input.
type directional struct {
	value     int
	direction int
	increase  *KeySequence
	decrease  *KeySequence
	max       *KeySequence
	min       *KeySequence
	step      int
}

func (h *directional) getDirection(value int) (diff int, changed bool) {
	changed = false
	value = value / h.step
	diff = value - h.value
	if diff == 0 {
		return 0, false
	}
	if (diff < 0 && h.direction >= 0) || (diff > 0 && h.direction <= 0) {
		changed = true
		fmt.Println("change direction", h.value, value)
	}
	h.value = value
	h.direction = diff
	return diff, changed
}

// sendKeys is a helper function to handle controls that change direction
// and increase and decrease
func (h *directional) sendKeys(k *Keyboard, value int) (err error) {
	if value == 0 {
		now := time.Now()
		fmt.Println("will delete keys", now)
		h.value = 0
		k.Delete(h.increase.Name)
		k.Delete(h.decrease.Name)
		fmt.Println("deleted keys time", time.Since(now))
		k.Push(&resetKeyboardKeys)
		k.Push(h.min)
		return nil
	}

	if value == fs.MaxPotValue {
		now := time.Now()
		fmt.Println("will delete keys", now)
		h.value = fs.MaxPotValue / h.step
		k.Delete(h.increase.Name)
		k.Delete(h.decrease.Name)
		fmt.Println("deleted keys time", time.Since(now))
		k.Push(&resetKeyboardKeys)
		k.Push(h.max)
		return nil
	}

	diff, changed := h.getDirection(value)
	if diff == 0 {
		return nil
	}

	if changed {
		k.Delete(h.increase.Name)
		k.Delete(h.decrease.Name)
		fmt.Println("changed direction")
		k.Push(&resetKeyboardKeys)
	}
	if diff > 0 {
		for i := 0; i < diff; i++ {
			k.Push(h.increase)
		}
		return nil
	}
	for i := diff; i < 0; i++ {
		k.Push(h.decrease)
	}
	return nil
}

type Keyboard struct {
	serial    *comms.Serial
	list      *list.List
	C         chan bool
	m         sync.Mutex
	throttle  directional
	mixture   directional
	propeller directional
}

func NewKeyboard(f *comms.Serial) *Keyboard {
	k := &Keyboard{
		serial: f,
		list:   list.New(),
		C:      make(chan bool, 1),
	}

	// TODO: step is aircraft dependent
	k.throttle = directional{step: (fs.MaxPotValue + 1) / 100, increase: &throtleIncreaseKeys, decrease: &throtleDecreaseKeys, max: &throtleMaxKeys, min: &throtleCutKeys}
	k.mixture = directional{step: (fs.MaxPotValue + 1) / 64, increase: &mixtureIncreaseKeys, decrease: &mixtureDecreaseKeys, max: &mixtureRichKeys, min: &mixtureLeanKeys}
	k.propeller = directional{step: (fs.MaxPotValue + 1) / 64, increase: &propellerIncreaseKeys, decrease: &propellerDecreaseKeys, max: &propellerHighKeys, min: &propellerLowKeys}

	return k

}

func (k *Keyboard) Push(seq *KeySequence) error {
	// slog.Debug("keyboard: push", "seq", seq)
	k.m.Lock()
	k.list.PushBack(seq)
	k.m.Unlock()
	if len(k.C) == 0 { // wakeup reader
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
		// slog.Debug("keyboard: pop", "seq", seq)
		return seq
	}
	return nil
}

func (k *Keyboard) Delete(name string) {
	k.m.Lock()
	defer k.m.Unlock()
	var next *list.Element
	for e := k.list.Front(); e != nil; e = next {
		next = e.Next()
		s := e.Value.(*KeySequence)
		if s.Name == name {
			fmt.Println("deleting key ", name)
			k.list.Remove(e)
		}
	}
	fmt.Println("queue size after delete", k.list.Len())
}

func (k *Keyboard) ServeKeys() error {
	const KEYSTROKES = 6
	const maxSendAhead = time.Duration(time.Millisecond * 32 * 3)
	const keyPressDelay = time.Duration(time.Millisecond * 32) // arduino hold key pressed for 32 msec
	var timeout time.Time

	for {
		s := k.Pop()
		if s == nil {
			<-k.C
			continue
		}

		t := append([]byte{byte(KEYSTROKES)}, s.Seq...)
		slog.Debug("keyboard: sending keys", slog.String("port", k.serial.Name), slog.String("seq", s.Name), "keys", t)
		now := time.Now()
		k.serial.Write(t)

		d := time.Duration((keyPressDelay * time.Duration(len(s.Seq))) + keyPressDelay)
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
