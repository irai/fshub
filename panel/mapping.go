package panel

import (
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"

	"github.com/irai/fshub/fs"
)

var (
	ErrPinNotMapped    = errors.New("pin not mapped")
	ErrActionNotMapped = errors.New("action not mapped")
)

const maxPotValue = 1023 // 10 bits

// Potentiometer provides a common structure to handle 10 bits potentiometers.
type Potentiometer struct {
	Name string
	Pin  int
	// value float32
	// Set   func(value float32) error
	ID int
}

type Switch struct {
	Name  string
	Pin   int
	Value int
	On    func() error
	Off   func() error
}

func (h *Switch) Change(value int) error {
	slog.Debug("switch value", slog.String("name", h.Name), slog.Int("pin", h.Pin), slog.Int("value", value))
	if value == ON {
		return h.On()
	}
	return h.Off()
}

type Rotary struct {
	Name      string
	Pin       int
	Value     int
	Increment func() error
	Decrement func() error
}

func (h *Rotary) Change(value int) error {
	slog.Debug("rotary value", slog.String("name", h.Name), slog.Int("pin", h.Pin), slog.Int("value", value))
	if value > 0 {
		return h.Increment()
	}
	return h.Decrement()
}

type Mapping struct {
	Name     string
	Panel    *Panel
	Switches []Switch
	Pots     []Potentiometer
	Rotaries []Rotary
}

// GetPinValue returns pin and value from a message if the msg is a valid switch, pot or rotary message
func (panel *Mapping) GetPinValue(msg []string) (pin int, value int, err error) {
	if len(msg) != 3 || (msg[0] != "rotary" && msg[0] != "switch" && msg[0] != "pot") {
		return 0, 0, ErrMsgInvalid
	}
	if pin, err = strconv.Atoi(msg[1]); err != nil {
		return 0, 0, err
	}
	if value, err = strconv.Atoi(msg[2]); err != nil {
		return 0, 0, err
	}
	return pin, value, nil
}

func (h *Mapping) ProcessSwitch(msg []string) error {
	pin, value, err := h.GetPinValue(msg)
	if err != nil {
		return err
	}
	for i := 0; i < len(h.Switches); i++ {
		if pin == h.Switches[i].Pin {
			return h.Switches[i].Change(value)
		}
	}
	return ErrPinNotMapped
}

func (h *Mapping) ProcessPot(handler fs.FlightSimulatorInterface, msg []string) (err error) {
	pin, value, err := h.GetPinValue(msg)
	if err != nil {
		return err
	}
	for i := 0; i < len(h.Pots); i++ {
		if pin == h.Pots[i].Pin {
			return handler.FSSetN(h.Pots[i].ID, 0, float32(value)/maxPotValue*100)
		}
	}
	return ErrPinNotMapped
}

func (h *Mapping) ProcessRotary(msg []string) error {
	pin, value, err := h.GetPinValue(msg)
	if err != nil {
		return err
	}
	for i := 0; i < len(h.Rotaries); i++ {
		if pin == h.Rotaries[i].Pin {
			return h.Rotaries[i].Change(value)
		}
	}
	return ErrPinNotMapped
}

// ProcessSetAction processes a set msg. All set messages contain at least 3 fields
// msg[0] = "set"
// msg[1] = control id - uniquely identify the panel control (can be used for remapping an action)
// msg[2] = flight simulator action
// msg[3] = value
// msg[4] = optional index to indicate which control to set (for example, which engine to set throttle)
// msg[5] = checksum
func ProcessSetAction(handler fs.FlightSimulatorInterface, pnl *Panel, msg []string) error {
	if len(msg) != 4 || strings.ToUpper(msg[0]) != "SET" {
		return ErrMsgInvalid
	}
	// id, err := strconv.Atoi(msg[1])
	// if err != nil {
	// 	return err
	// }

	action := strings.ToUpper(msg[2])
	value, err := strconv.ParseFloat(msg[3], 32)
	if err != nil {
		return err
	}
	// for i := 0; i < len(Actions); i++ {
	// 	if action == Actions[i].Name {
	// 		return Actions[i].Set(float32(value))
	// 	}
	// }
	for i := 0; i < len(actionsList); i++ {
		if action == actionsList[i].Name {
			slog.Info("FSSet", "variable", action, "value", value)
			return handler.FSSet(actionsList[i].ID, float32(value))
		}
	}
	return fmt.Errorf("%w %s", ErrActionNotMapped, msg[2])
}

// ProcessIncAction processes an inc msg.
// msg[0] = "inc"
// msg[1] = control id - uniquely identify the panel control (can be used for remapping an action)
// msg[2] = flight simulator action
// msg[3] = value
// msg[4] = checksum
func ProcessIncAction(handler fs.FlightSimulatorInterface, pnl *Panel, msg []string) error {
	if len(msg) != 4 || strings.ToLower(msg[0]) != "inc" {
		return ErrMsgInvalid
	}

	action := strings.ToUpper(msg[2])
	value, err := strconv.ParseFloat(msg[3], 32)
	if err != nil {
		return err
	}
	// for i := 0; i < len(ActionsInc); i++ {
	// 	if action == ActionsInc[i].Name {
	// 		return ActionsInc[i].Set(float32(value))
	// 	}
	// }

	for i := 0; i < len(actionsIncList); i++ {
		if action == actionsIncList[i].Name {
			slog.Info("FSInc", "variable", action, "value", value)
			return handler.FSInc(actionsIncList[i].ID, float32(value))
		}
	}
	return fmt.Errorf("%w %s", ErrActionNotMapped, msg[2])
}

// ProcessSetAction processes a set msg. All set messages contain at least 3 fields
// msg[0] = "set_n"
// msg[1] = control id - uniquely identify the panel control (can be used for remapping an action)
// msg[2] = flight simulator action
// msg[3] = index to indicate which control to set (for example, which engine to set throttle)
// msg[4] = value
// msg[5] = checksum
func ProcessSetActionN(handler fs.FlightSimulatorInterface, pnl *Panel, msg []string) error {
	if len(msg) != 5 || strings.ToUpper(msg[0]) != "SET_N" {
		return ErrMsgInvalid
	}

	action := strings.ToUpper(msg[2])
	index := uint32(0)
	if v, err := strconv.Atoi(msg[3]); err == nil {
		index = uint32(v)
	}
	if index > 4 {
		index = 4
	}
	value, err := strconv.ParseFloat(msg[4], 32)
	if err != nil {
		return err
	}
	for i := 0; i < len(ActionsN); i++ {
		if action == ActionsN[i].Name {
			slog.Info("FSIncN", "variable", action, "index", index, "value", value)
			return handler.FSSetN(ActionsN[i].ID, index, float32(value))
		}
	}
	return fmt.Errorf("%w %s", ErrActionNotMapped, msg[2])
}

type SetAction struct {
	Name string
	ID   int
	Set  func(float32) error
}

var actionsList = []SetAction{
	{Name: "HEADING_BUG", ID: fs.HeadingBugID},
	{Name: "MASTER_BATTERY", ID: fs.MasterBatteryID},
	{Name: "ALTERNATOR", ID: fs.AlternatorID},
	{Name: "STROBE_LIGHTS", ID: fs.StrobeLightsID},
	{Name: "LANDING_LIGHTS", ID: fs.LandingLightsID},
	{Name: "TAXI_LIGHTS", ID: fs.TaxiLightsID},
	{Name: "BEACON_LIGHTS", ID: fs.BeaconLightsID},
	{Name: "NAV_LIGHTS", ID: fs.NavLightsID},
	{Name: "PARKING_BRAKE", ID: fs.ParkingBrakeID},
	{Name: "PITOT_HEAT", ID: fs.PitotHeatID},
	{Name: "LANDING_GEAR", ID: fs.LandingGearID},
	{Name: "CARB_HEAT", ID: fs.CarbyHeatID},
	// Autopilot
	{Name: "AP_ON_OFF", ID: fs.AutopiloMasterID},
	{Name: "AP_HEADING_HOLD", ID: fs.AutopilotHeadingHoldID},
	{Name: "AP_ALTITUDE_HOLD", ID: fs.AutopilotAltitudeHoldID},
	{Name: "AP_VERTICAL_SPEED_HOLD", ID: fs.AutopilotVerticalSpeedHoldID},
	{Name: "AP_NAV_HOLD", ID: fs.AutopilotNavHoldID},
	{Name: "AP_FLIGHT_DIR_HOLD", ID: fs.AutopilotFlightDirHoldID},
	{Name: "AP_APPROACH_HOLD", ID: fs.AutopilotApproachHoldID},
	{Name: "AP_ALTITUDE", ID: fs.AltitudeID},
	// control surfaces
	{Name: "FLAPS", ID: fs.FlapsID},
	{Name: "SPOILERS", ID: fs.SpoilersID},
	// Fuel
	{Name: "FUEL_PUMP", ID: fs.FuelPumpID},
	{Name: "FUEL_SHUTOFF_VALVE", ID: fs.FuelShutoffValveID},
	{Name: "FUEL_TANK_SELECTOR", ID: fs.FuelTankID},
}

var actionsIncList = []SetAction{
	{Name: "HEADING_BUG", ID: fs.HeadingBugID},
	{Name: "AP_VERTICAL_SPEED", ID: fs.AutopilotVerticalSpeedID},
	{Name: "ELEVATOR_TRIM", ID: fs.ElevatorTrimID},
}

// ActionsN is a list of all actions that can be set with an index
var ActionsN = []SetAction{
	{Name: "THROTTLE", ID: fs.ThrottleID},
	{Name: "MIXTURE", ID: fs.MixtureID},
	{Name: "PROPELLER_PITCH", ID: fs.PropellerPitchID},
	{Name: "REVERSE_THRUST", ID: fs.ReverseThrustID},
	{Name: "FUEL_PUMP", ID: fs.FuelPumpID},
	// engine
	{Name: "MAGNETO_BOTH", ID: fs.MagnetoBothID},
	{Name: "MAGNETO_RIGHT", ID: fs.MagnetoRightID},
	{Name: "MAGNETO_LEFT", ID: fs.MagnetoLeftID},
}

func DummyAction(value float32) error {
	return nil
}
