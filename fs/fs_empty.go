package fs

import "time"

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
func (h *FSEmpty) FSSet(variable Variable, index uint32, value float32) error {
	return nil
}
func (h *FSEmpty) FSInc(variable Variable, index uint32, value float32) error {
	return nil
}
func (h *FSEmpty) FSSetString(variable Variable, index uint32, value string) error {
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

func (h *FSEmpty) GetEngines() []Engine {
	return []Engine{}
}

func (h *FSEmpty) GetAutopilot() Autopilot {
	return Autopilot{}
}

func (h *FSEmpty) GetRadio() Radio {
	return Radio{}
}

func (h *FSEmpty) GetNavigation() Navigation {
	return Navigation{}
}

func (h *FSEmpty) GetFlightPlan() FlightPlan {
	return FlightPlan{}
}

func (h *FSEmpty) GetWeather() Weather {
	return Weather{}
}

func (h *FSEmpty) RegisterNotification(id string, notification string, f func() error) error {
	return nil
}
func (h *FSEmpty) IsFlying() bool {
	return false
}

// ListenAndServe is a blocking function that will wait for a connection to the flight simulator.
func (h *FSEmpty) ListenAndServe() error {
	time.Sleep(time.Minute * 500)
	return nil
}
