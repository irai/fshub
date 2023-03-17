package fs

import (
	"fmt"

	"github.com/irai/fshub/comms"
)

type TestPanel struct {
	Name string
	fs   *FlightSimulator
}

func NewTestPanel(fs *FlightSimulator) *TestPanel {
	return &TestPanel{Name: "TestPanel", fs: fs}
}

func (h *TestPanel) ProcessMsg(buf []byte) error {
	switch comms.MsgType(buf[0]) {
	case comms.CONFIG:

	case comms.BUTTON:
		msg := comms.Button(buf)
		if err := msg.IsValid(); err != nil {
			return err
		}
		return h.processButton(msg.ID(), msg.Value())

	case comms.SWITCH:
		msg := comms.Switch(buf)
		if err := msg.IsValid(); err != nil {
			return err
		}
		return h.processSwitch(msg.ID(), msg.Value())

	case comms.POT:
		msg := comms.Pot(buf)
		if err := msg.IsValid(); err != nil {
			return err
		}
		return h.processPot(msg.ID(), msg.Value())

	case comms.ROTARY:
		msg := comms.Rotary(buf)
		if err := msg.IsValid(); err != nil {
			return err
		}
		return h.ProcessRotary(msg.ID(), msg.Value())

	case comms.PANEL:
		msg := comms.Panel(buf)
		if err := msg.IsValid(); err != nil {
			return err
		}
		h.Name = string(msg.Name())
		fmt.Printf("received panel name=%v\n", h.Name)
		return nil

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
func (s *TestPanel) processButton(id int, value int) error {
	fmt.Printf("%s button id=%d value=%d\n", s.Name, id, value)
	switch id {
	case 13:
		return s.fs.Keyboard.FSCom1Swap()
	}
	return fmt.Errorf("button id=%d value=%d is not mapped: %w", id, value, ErrPinNotMapped)
}

func (s *TestPanel) processSwitch(id int, value int) error {
	fmt.Printf("%s switch id=%d value=%d\n", s.Name, id, value)
	switch id {
	case 2:
		if value == comms.HIGH {
			return s.fs.Keyboard.FSCom1DecDecimalFreq()
		}
		return nil
	default:
	}
	return fmt.Errorf("switch id=%d value=%d is not mapped: %w", id, value, ErrPinNotMapped)
}
func (s *TestPanel) processPot(id int, value int) error {
	fmt.Printf("%s pot id=%d value=%d\n", s.Name, id, value)
	switch id {
	case 56:
		if value >= 500 {
			return s.fs.Keyboard.FSCom1IncFreq()
		}
		return s.fs.Keyboard.FSCom1DecFreq()
	}
	return fmt.Errorf("pot id=%d value=%d is not mapped: %w", id, value, ErrPinNotMapped)
}

// { "com freq", &focusFrequency, 27, &com1StbFreqUpKeys, 0, &com1StbFreqDownKeys, 1, &com1StbSwapKeys, 0, 0, 0 },
// { "com freq dec", &focusFrequencyDec, 7, &com1StbFreqDecUpKeys, 8, &com1StbFreqDecDownKeys, 1, NULL, 0, 0, 0 },
// { "heading bug", &focusReset, 9, &incHeadingBugKeys, 10, &decHeadingBugKeys, 11, &setHeadingBugKeys, 0, 0, 0 },
// { "altitude", &focusReset, 12, &increaseAltKeys, 13, &decreaseAltKeys, 16, NULL, 0, 0, 0 },
// { "altitude dec", &focusReset, 14, &increaseAltKeys, 15, &decreaseAltKeys, 16, NULL, 0, 0, 0 }
func (s *TestPanel) ProcessRotary(id int, value int) error {
	fmt.Printf("%s rotary id=%d value=%d\n", s.Name, id, value)
	return fmt.Errorf("rotary id=%d value=%d is not mapped: %w", id, value, ErrPinNotMapped)
}
