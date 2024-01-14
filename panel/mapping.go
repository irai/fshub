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
	ErrInvalidVariable = errors.New("invalid variable")
)

const maxPotValue = 1023 // 10 bits

// Potentiometer provides a common structure to handle 10 bits potentiometers.
type Potentiometer struct {
	Name string
	Pin  int
	ID   int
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

type setAction struct {
	name string
	id   int
}

var actionsList = []setAction{
	{name: "HEADING_BUG", id: fs.HeadingBugID},
	{name: "MASTER_BATTERY", id: fs.MasterBatteryID},
	{name: "ALTERNATOR", id: fs.AlternatorID},
	{name: "STROBE_LIGHTS", id: fs.StrobeLightsID},
	{name: "LANDING_LIGHTS", id: fs.LandingLightsID},
	{name: "TAXI_LIGHTS", id: fs.TaxiLightsID},
	{name: "BEACON_LIGHTS", id: fs.BeaconLightsID},
	{name: "NAV_LIGHTS", id: fs.NavLightsID},
	{name: "PARKING_BRAKE", id: fs.ParkingBrakeID},
	{name: "PITOT_HEAT", id: fs.PitotHeatID},
	{name: "LANDING_GEAR_DOWN", id: fs.LandingGearID},
	{name: "CARB_HEAT", id: fs.CarbyHeatID},
	// Autopilot
	{name: "AP_ON_OFF", id: fs.AutopiloMasterID},
	{name: "AP_HEADING_HOLD", id: fs.AutopilotHeadingHoldID},
	{name: "AP_ALTITUDE_HOLD", id: fs.AutopilotAltitudeHoldID},
	{name: "AP_VERTICAL_SPEED_HOLD", id: fs.AutopilotVerticalSpeedHoldID},
	{name: "AP_NAV_HOLD", id: fs.AutopilotNavHoldID},
	{name: "AP_FLIGHT_DIR_HOLD", id: fs.AutopilotFlightDirHoldID},
	{name: "AP_APPROACH_HOLD", id: fs.AutopilotApproachHoldID},
	{name: "AP_ALTITUDE", id: fs.AltitudeID},
	// control surfaces
	{name: "FLAPS", id: fs.FlapsID},
	{name: "SPOILERS", id: fs.SpoilersID},
	// Fuel
	{name: "FUEL_PUMP", id: fs.FuelPumpID},
	{name: "FUEL_SHUTOFF_VALVE", id: fs.FuelShutoffValveID},
	{name: "FUEL_TANK_SELECTOR", id: fs.FuelTankID},
}

// ProcessSetAction processes a set msg. All set messages contain at least 3 fields
// msg[0] = "set"
// msg[1] = flight simulator action
// msg[2] = value
func ProcessSetAction(handler fs.FlightSimulatorInterface, pnl *Panel, msg []string) error {
	if len(msg) != 3 || strings.ToUpper(msg[0]) != "SET" {
		return ErrMsgInvalid
	}
	variable := strings.ToUpper(msg[1])
	value, err := strconv.ParseFloat(msg[2], 32)
	if err != nil {
		return err
	}

	for i := 0; i < len(actionsList); i++ {
		if variable == actionsList[i].name {
			slog.Info("set", "panel", pnl.Name, "variable", variable, "value", value)
			return handler.FSSet(actionsList[i].id, float32(value))
		}
	}
	return fmt.Errorf("%w %s", ErrInvalidVariable, variable)
}

var actionsIncList = []setAction{
	{name: "HEADING_BUG", id: fs.HeadingBugID},
	{name: "AP_VERTICAL_SPEED", id: fs.AutopilotVerticalSpeedID},
	{name: "ELEVATOR_TRIM", id: fs.ElevatorTrimID},
}

// ProcessIncAction processes an inc msg.
// msg[0] = "inc"
// msg[1] = flight simulator action
// msg[2] = value
func ProcessIncAction(handler fs.FlightSimulatorInterface, pnl *Panel, msg []string) error {
	if len(msg) != 3 || strings.ToLower(msg[0]) != "inc" {
		return ErrMsgInvalid
	}

	variable := strings.ToUpper(msg[1])
	value, err := strconv.ParseFloat(msg[2], 32)
	if err != nil {
		return err
	}

	for i := 0; i < len(actionsIncList); i++ {
		if variable == actionsIncList[i].name {
			slog.Info("set", "panel", pnl.Name, "variable", variable, "value", value)
			return handler.FSInc(actionsIncList[i].id, float32(value))
		}
	}
	return fmt.Errorf("%w %s", ErrInvalidVariable, variable)
}

// ActionsN is a list of all actions that can be set with an index
var ActionsN = []setAction{
	{name: "THROTTLE", id: fs.ThrottleID},
	{name: "MIXTURE", id: fs.MixtureID},
	{name: "PROPELLER_PITCH", id: fs.PropellerPitchID},
	{name: "REVERSE_THRUST", id: fs.ReverseThrustID},
	{name: "FUEL_PUMP", id: fs.FuelPumpID},
	// engine
	{name: "MAGNETO_BOTH", id: fs.MagnetoBothID},
	{name: "MAGNETO_RIGHT", id: fs.MagnetoRightID},
	{name: "MAGNETO_LEFT", id: fs.MagnetoLeftID},
}

// ProcessSetAction processes a set msg. All set messages contain at least 3 fields
// msg[0] = "set_n"
// msg[1] = flight simulator action
// msg[2] = index to indicate which control to set (for example, which engine to set throttle)
// msg[3] = value
func ProcessSetActionN(handler fs.FlightSimulatorInterface, pnl *Panel, msg []string) error {
	if len(msg) != 4 || strings.ToUpper(msg[0]) != "SET_N" {
		return ErrMsgInvalid
	}

	variable := strings.ToUpper(msg[1])
	index := uint32(0)
	if v, err := strconv.Atoi(msg[2]); err == nil {
		index = uint32(v)
	}
	if index > 4 {
		index = 0
	}
	value, err := strconv.ParseFloat(msg[3], 32)
	if err != nil {
		return err
	}
	for i := 0; i < len(ActionsN); i++ {
		if variable == ActionsN[i].name {
			slog.Info("increase", "panel", pnl.Name, "variable", variable, "index", index, "value", value)
			return handler.FSSetN(ActionsN[i].id, index, float32(value))
		}
	}
	return fmt.Errorf("%w %s", ErrInvalidVariable, variable)
}
