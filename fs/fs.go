package fs

import (
	"fmt"

	"github.com/irai/fshub/comms"
)

type FlightSimulator struct {
	Keyboard *Keyboard
	// Simconnect *SimConnect
	G1000     *G1000
	TestPanel *TestPanel
	panels    []Panel
}

func NewFlightSimulator() (*FlightSimulator, error) {
	h := &FlightSimulator{}
	h.G1000 = NewG1000(h)
	h.TestPanel = NewTestPanel(h)
	h.Keyboard = h.AttachKeyboard(comms.DebugSerialPort())
	return h, nil
}

func (h *FlightSimulator) AttachKeyboard(comm *comms.Serial) *Keyboard {
	h.Keyboard = NewKeyboard(comm)
	go func() {
		if err := h.Keyboard.ServeKeys(); err != nil {
			fmt.Println("keyboard serve keys died ", err)
			h.Keyboard = NewKeyboard(comms.DebugSerialPort())
		}
	}()
	return h.Keyboard
}
