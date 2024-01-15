package fs

import (
	"time"

	"github.com/irai/fshub/simconnect"
)

// FSEmpty is a dummy implementation of the FlightSimulatorInterface used for testing whitout a flight simulator instance running.
type FSEmpty struct {
}

var _ FlightSimulatorInterface = &FSEmpty{}

func NewEmptyHandler() *FSEmpty {
	h := &FSEmpty{}
	return h
}

func (h *FSEmpty) Close() error {
	return nil
}
func (h *FSEmpty) FSSet(variable int, value float32) error {
	return nil
}
func (h *FSEmpty) FSSetN(variable int, index uint32, value float32) error {
	return nil
}
func (h *FSEmpty) FSIncN(variable int, index uint32, value float32) error {
	return nil
}
func (h *FSEmpty) FSInc(variable int, value float32) error {
	return nil
}

func (h *FSEmpty) Name() string {
	return "dummy connection"
}

func (h *FSEmpty) GetCoreInstruments() CoreInstruments {
	return CoreInstruments{}
}

func (h *FSEmpty) GetFlight() Flight {
	return Flight{}
}

func (h *FSEmpty) GetLandingGear() LandingGear {
	return LandingGear{}
}

func (h *FSEmpty) GetEngine(number int) Engine {
	return Engine{}
}

func (h *FSEmpty) GetAutopilot() Autopilot {
	return Autopilot{}
}
func (h *FSEmpty) GetRadio() Radio {
	return Radio{}
}

func (h *FSEmpty) RegisterNotification(id string, notification string, f func() error) error {
	return nil
}
func (h *FSEmpty) IsFlying() bool {
	return false
}

// ListenAndServe is a blocking function that will wait for a connection to the flight simulator.
func (h *FSEmpty) ListenAndServe() error {
	for {
		time.Sleep(time.Second * 3)
		simConnect, err := simconnect.Open("test", simconnect.DefaultAddr)
		if err == nil {
			simConnect.Close()
			return nil
		}
		if xplaneIsRunning() {
			return nil
		}
	}
}

func (h *FSEmpty) FSCom1Com2Toggle() error {
	return nil
}

func (h *FSEmpty) FSComRadioSwap() error {
	return nil
}

func (h *FSEmpty) FSComRadioWholeDec() error {
	return nil
}

func (h *FSEmpty) FSComRadioWholeInc() error {
	return nil
}

func (h *FSEmpty) FSComRadioFractDec() error {
	return nil
}

func (h *FSEmpty) FSComRadioFractInc() error {
	return nil
}
