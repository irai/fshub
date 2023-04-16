package fs

import (
	"container/list"
	"fmt"
	"sync"
	"time"

	"github.com/irai/fshub/comms"
	"golang.org/x/exp/slog"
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
		// if h.value != 0 {
		now := time.Now()
		fmt.Println("will delete keys", now)
		h.value = 0
		k.Delete(h.increase.Name)
		k.Delete(h.decrease.Name)
		fmt.Println("deleted keys time", time.Since(now))
		k.Push(h.min)
		// }
		return nil
	}

	if value == MaxPotValue {
		// if h.value != MaxPotValue/h.step {
		now := time.Now()
		fmt.Println("will delete keys", now)
		h.value = MaxPotValue / h.step
		k.Delete(h.increase.Name)
		k.Delete(h.decrease.Name)
		fmt.Println("deleted keys time", time.Since(now))
		k.Push(h.max)
		// }
		return nil
	}

	diff, changed := h.getDirection(value)
	fmt.Println("processDirectional", h.value, value, diff)
	if diff == 0 {
		return nil
	}

	if changed {
		k.Delete(h.increase.Name)
		k.Delete(h.decrease.Name)
	}
	if diff > 0 {
		for i := 0; i < diff; i++ {
			fmt.Println("increasin keys", i)
			k.Push(h.increase)
		}
		return nil
	}
	for i := diff; i < 0; i++ {
		fmt.Println("decreasing keys", i)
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
	k.throttle = directional{step: (MaxPotValue + 1) / 100, increase: &throtleIncreaseKeys, decrease: &throtleDecreaseKeys, max: &throtleMaxKeys, min: &throtleCutKeys}
	k.mixture = directional{step: (MaxPotValue + 1) / 64, increase: &mixtureIncreaseKeys, decrease: &mixtureDecreaseKeys, max: &mixtureRichKeys, min: &mixtureLeanKeys}
	k.propeller = directional{step: (MaxPotValue + 1) / 64, increase: &propellerIncreaseKeys, decrease: &propellerDecreaseKeys, max: &propellerHighKeys, min: &propellerLowKeys}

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
	const maxSendAhead = time.Duration(time.Millisecond * 32 * 3)
	const keyPressDelay = time.Duration(time.Millisecond * 32) // arduino hold key pressed for 32 msec
	var timeout time.Time

	for {
		s := k.Pop()
		if s == nil {
			<-k.C
			continue
		}

		t := append([]byte{byte(comms.KEYSTROKES)}, s.Seq...)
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

func (k *Keyboard) FSMasterOn() error {
	return k.Push(&masterOnKeys)
}

func (k *Keyboard) FSMasterOff() error {
	return k.Push(&masterOffKeys)
}

func (k *Keyboard) FSAlternatorOn() error {
	return k.Push(&alternatorOnKeys)
}

func (k *Keyboard) FSAlternatorOff() error {
	return k.Push(&alternatorOffKeys)
}

func (k *Keyboard) FSSetHeadingBug() error {
	// return k.Send(keys)
	return nil
}

func (k *Keyboard) FSIncHeadingBug() error {
	return k.Push(&incHeadingBugKeys)
}

func (k *Keyboard) FSDecHeadingBug() error {
	return k.Push(&decHeadingBugKeys)
}

func (k *Keyboard) FSDecAltitude() error {
	return k.Push(&decreaseAltKeys)
}

func (k *Keyboard) FSIncAltitude() error {
	return k.Push(&increaseAltKeys)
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

func (k *Keyboard) FSStrobeLightOn() error {
	return k.Push(&strobeLightOnKeys)
}
func (k *Keyboard) FSStrobeLightOff() error {
	return k.Push(&strobeLightOffKeys)
}
func (k *Keyboard) FSNavLightOn() error {
	return k.Push(&navLightOnKeys)
}
func (k *Keyboard) FSNavLightOff() error {
	return k.Push(&navLightOffKeys)
}
func (k *Keyboard) FSTaxiLightOn() error {
	return k.Push(&taxiLightOnKeys)
}
func (k *Keyboard) FSTaxiLightOff() error {
	return k.Push(&taxiLightOffKeys)
}
func (k *Keyboard) FSLandingLightOn() error {
	return k.Push(&landingLightOnKeys)
}
func (k *Keyboard) FSLandingLightOff() error {
	return k.Push(&landingLightOffKeys)
}
func (k *Keyboard) FSBeaconLightOn() error {
	return k.Push(&beaconLightOnKeys)
}
func (k *Keyboard) FSBeaconLightOff() error {
	return k.Push(&beaconLightOffKeys)
}
func (k *Keyboard) FSPitotHeatOn() error {
	return k.Push(&pitotHeatOnKeys)
}
func (k *Keyboard) FSPitotHeatOff() error {
	return k.Push(&pitotHeatOffKeys)
}
func (k *Keyboard) FSFuelPumpOn() error {
	return k.Push(&fuelPumpOnKeys)
}
func (k *Keyboard) FSFuelPumpOff() error {
	return k.Push(&fuelPumpOffKeys)
}
func (k *Keyboard) MasterBatteryOn() error {
	return k.Push(&masterOnKeys)
}
func (k *Keyboard) MasterBatteryOff() error {
	return k.Push(&masterOffKeys)
}
func (k *Keyboard) FSAvionicsOn() error {
	return k.Push(&avionics)
}
func (k *Keyboard) FSAvionicsOff() error {
	return k.Push(&avionics)
}
func (k *Keyboard) FSGearUp() error {
	return k.Push(&gearUpKeys)
}
func (k *Keyboard) FSGearDown() error {
	return k.Push(&gearDownKeys)
}
func (k *Keyboard) FSCarbyHeatOn() error {
	return k.Push(&carbHeatOnKeys)
}
func (k *Keyboard) FSCarbyHeatOff() error {
	return k.Push(&carbHeatOffKeys)
}
func (k *Keyboard) FSAtcOn() error {
	return k.Push(&atcToggleKeys)
}
func (k *Keyboard) FSAtcOff() error {
	return k.Push(&atcToggleKeys)
}

func (k *Keyboard) FSSetThrotleMax() error {
	return k.throttle.sendKeys(k, MaxPotValue)
}

func (k *Keyboard) FSSetThrotleMin() error {
	return k.throttle.sendKeys(k, 0)
}

func (k *Keyboard) FSSetThrotle(value int) (err error) {
	return k.throttle.sendKeys(k, value)
}

func (k *Keyboard) FSSetMixtureMax() error {
	return k.mixture.sendKeys(k, MaxPotValue)
}

func (k *Keyboard) FSSetMixtureMin() error {
	return k.mixture.sendKeys(k, 0)
}

func (k *Keyboard) FSSetMixture(value int) error {
	return k.mixture.sendKeys(k, value)
}

func (k *Keyboard) FSSetPropellerPitchMax() error {
	return k.propeller.sendKeys(k, MaxPotValue)
}

func (k *Keyboard) FSSetPropellerPitchMin() error {
	return k.propeller.sendKeys(k, 0)
}

func (k *Keyboard) FSSetPropellerPitch(value int) error {
	return k.propeller.sendKeys(k, value)
}

func (k *Keyboard) FSElevatorTrimUp() error {
	return k.Push(&trimUp)
}
func (k *Keyboard) ElevatorTrimDown() error {
	return k.Push(&trimDown)
}

func (k *Keyboard) FSComRadioSwap(radio *comRadioEvent) error {
	return k.Push(radio.swap)
}

func (k *Keyboard) FSComRadioWholeDec(radio *comRadioEvent) error {
	return k.Push(radio.wholeDec)
}

func (k *Keyboard) FSComRadioWholeInc(radio *comRadioEvent) error {
	return k.Push(radio.wholeInc)
}

func (k *Keyboard) FSComRadioFractDec(radio *comRadioEvent) error {
	return k.Push(radio.fractDec)
}

func (k *Keyboard) FSComRadioFractInc(radio *comRadioEvent) error {
	return k.Push(radio.fractInc)
}
