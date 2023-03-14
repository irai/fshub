package fs

import (
	"fmt"

	"github.com/irai/fshub/comms"
)

type G1000 struct {
	Name string
	k    *Keyboard
}

func NewG1000(k *Keyboard) *G1000 {
	return &G1000{Name: "G1000", k: k}
}

func (g *G1000) ProcessMsg(buf []byte) error {
	switch comms.MsgType(buf[0]) {
	case comms.CONFIG:

	case comms.BUTTON:
		msg := comms.Button(buf)
		if err := msg.IsValid(); err != nil {
			return err
		}
		return g.processButton(msg.ID(), msg.Value())

	case comms.SWITCH:
		msg := comms.Switch(buf)
		if err := msg.IsValid(); err != nil {
			return err
		}
		return g.processSwitch(msg.ID(), msg.Value())

	case comms.POT:
		msg := comms.Pot(buf)
		if err := msg.IsValid(); err != nil {
			return err
		}
		return g.processPot(msg.ID(), msg.Value())

	case comms.ROTARY:
		msg := comms.Rotary(buf)
		if err := msg.IsValid(); err != nil {
			return err
		}
		return g.processRotary(msg.ID(), msg.Value())

	case comms.SYNC:
		msg := comms.Sync(buf)
		if err := msg.IsValid(); err != nil {
			return err
		}
	default:
		fmt.Printf("ignore msg=%v\n", buf)
	}

	return nil
}

// { "com 1/2 switch", 1, { &com1StbSwapKeys, &com1StbSwapKeys, &com1StbSwapKeys, &com1StbSwapKeys }, 0, 0, 0, 1 },
// { "set heading bug", 11, { &setHeadingBugKeys, NULL, &setHeadingBugKeys, NULL }, 0, 0, 0, 1 },
// { "set altitude", 16, { &setHeadingBugKeys, NULL, &setHeadingBugKeys, NULL }, 0, 0, 0, 1 },
// { "swap com stdby", 26, { &com1StbSwapKeys, NULL, NULL, NULL }, 0, 0, 0, 1 }
func (s *G1000) processButton(id int, value int) error {
	fmt.Printf("%s button id=%d value=%d\n", s.Name, id, value)
	switch id {
	case 1:
		return s.k.FSCom1Swap()
	case 11:
		return s.k.FSSetHeadingBug()
	// case 16: return s.k.FSSetAltitude()
	case 26:
		return s.k.FSCom1Swap()
	}
	return fmt.Errorf("button id=%d value=%d is not mapped: %w", id, value, ErrPinNotMapped)
}

func (s *G1000) processSwitch(id int, value int) error {
	fmt.Printf("switch id=%d value=%d\n", id, value)
	return fmt.Errorf("switch id=%d value=%d is not mapped: %w", id, value, ErrPinNotMapped)
}
func (s *G1000) processPot(id int, value int) error {
	fmt.Printf("pot    id=%d value=%d\n", id, value)
	return fmt.Errorf("pot id=%d value=%d is not mapped: %w", id, value, ErrPinNotMapped)
}

// { "com freq", &focusFrequency, 27, &com1StbFreqUpKeys, 0, &com1StbFreqDownKeys, 1, &com1StbSwapKeys, 0, 0, 0 },
// { "com freq dec", &focusFrequencyDec, 7, &com1StbFreqDecUpKeys, 8, &com1StbFreqDecDownKeys, 1, NULL, 0, 0, 0 },
// { "heading bug", &focusReset, 9, &incHeadingBugKeys, 10, &decHeadingBugKeys, 11, &setHeadingBugKeys, 0, 0, 0 },
// { "altitude", &focusReset, 12, &increaseAltKeys, 13, &decreaseAltKeys, 16, NULL, 0, 0, 0 },
// { "altitude dec", &focusReset, 14, &increaseAltKeys, 15, &decreaseAltKeys, 16, NULL, 0, 0, 0 }
func (s *G1000) processRotary(id int, value int) error {
	fmt.Printf("rotary id=%d value=%d\n", id, value)
	switch id {
	case 27, 0:
		if value > 1 {
			return s.k.FSCom1IncFreq()
		}
		return s.k.FSCom1DecFreq()
	case 7, 8:
		if value > 1 {
			return s.k.FSCom1IncDecimalFreq()
		}
		return s.k.FSCom1DecDecimalFreq()
	case 9, 10:
		if value > 1 {
			return s.k.FSIncHeadingBug()
		}
		return s.k.FSDecHeadingBug()
	case 12, 13:
		if value > 1 {
			return s.k.FSIncAltitude()
		}
		return s.k.FSDecAltitude()
	case 14, 15:
		if value > 1 {
			return s.k.FSIncAltitude()
		}
		return s.k.FSDecAltitude()
	}
	return fmt.Errorf("rotary id=%d value=%d is not mapped: %w", id, value, ErrPinNotMapped)
}
