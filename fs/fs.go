package fs

import (
	"fmt"

	"github.com/irai/fshub/comms"
	"golang.org/x/exp/slog"
)

type FlightSimulator struct {
	Keyboard *Keyboard
	// Simconnect *SimConnect
	activeCom *comRadioEvent
}

func NewFlightSimulator() (*FlightSimulator, error) {
	h := &FlightSimulator{activeCom: &com1Active}
	h.Keyboard = h.AttachKeyboard(comms.DebugSerialPort())
	return h, nil
}

func (h *FlightSimulator) AttachKeyboard(comm *comms.Serial) *Keyboard {
	slog.Info("attaching keyboard", "dev", comm.Name)
	h.Keyboard = NewKeyboard(comm)
	go func() {
		if err := h.Keyboard.ServeKeys(); err != nil {
			fmt.Println("keyboard serve keys died ", err)
			h.Keyboard = NewKeyboard(comms.DebugSerialPort())
		}
	}()
	return h.Keyboard
}

func (h *FlightSimulator) FSCom1Com2Toggle() error {
	if h.activeCom == &com1Active {
		h.activeCom = &com2Active
		return nil
	}
	h.activeCom = &com1Active
	return nil
}

func (h *FlightSimulator) FSComRadioSwap() error {
	return h.Keyboard.Push(h.activeCom.swap)
}

func (h *FlightSimulator) FSComRadioWholeDec() error {
	return h.Keyboard.Push(h.activeCom.wholeDec)
}

func (h *FlightSimulator) FSComRadioWholeInc() error {
	return h.Keyboard.Push(h.activeCom.wholeInc)
}

func (h *FlightSimulator) FSComRadioFractDec() error {
	return h.Keyboard.Push(h.activeCom.fractDec)
}

func (h *FlightSimulator) FSComRadioFractInc() error {
	return h.Keyboard.Push(h.activeCom.fractInc)
}
