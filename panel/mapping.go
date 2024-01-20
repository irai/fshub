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

type setAction struct {
	name string
	id   int
}

var setList = []setAction{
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
	{name: "LANDING_GEAR_DOWN", id: fs.LandingGearDownID},
	{name: "CARB_HEAT", id: fs.CarbyHeatID},
	// Autopilot
	{name: "AP_MASTER", id: fs.AutopiloMasterID},
	{name: "AP_HEADING_HOLD", id: fs.AutopilotHeadingHoldID},
	{name: "AP_ALTITUDE_HOLD", id: fs.AutopilotAltitudeHoldID},
	{name: "AP_VERTICAL_SPEED_HOLD", id: fs.AutopilotVerticalSpeedHoldID},
	{name: "AP_NAV_HOLD", id: fs.AutopilotNavHoldID},
	{name: "AP_FLIGHT_DIR_HOLD", id: fs.AutopilotFlightDirHoldID},
	{name: "AP_APPROACH_HOLD", id: fs.AutopilotApproachHoldID},
	// control surfaces
	{name: "FLAPS", id: fs.FlapsID},
	{name: "SPOILERS", id: fs.SpoilersID},
	// Fuel
	{name: "FUEL_PUMP", id: fs.FuelPumpID},
	{name: "FUEL_SHUTOFF_VALVE", id: fs.FuelShutoffValveID},
	{name: "FUEL_TANK_SELECTOR", id: fs.FuelTankID},
	// radio
	{name: "COM_RADIO_ACTIVE_TOGGLE", id: fs.ComRadioActiveToggleID},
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

	for i := 0; i < len(setList); i++ {
		if variable == setList[i].name {
			slog.Info("set", "panel", pnl.Name, "variable", variable, "value", value)
			return handler.FSSet(setList[i].id, float32(value))
		}
	}
	return fmt.Errorf("%w %s", ErrInvalidVariable, variable)
}

var incList = []setAction{
	{name: "HEADING_BUG", id: fs.HeadingBugID},
	{name: "AP_VERTICAL_SPEED", id: fs.AutopilotVerticalSpeedID},
	{name: "ELEVATOR_TRIM", id: fs.ElevatorTrimID},
	{name: "AP_ALTITUDE", id: fs.AltitudeID},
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

	for i := 0; i < len(incList); i++ {
		if variable == incList[i].name {
			slog.Info("set", "panel", pnl.Name, "variable", variable, "value", value)
			return handler.FSInc(incList[i].id, float32(value))
		}
	}
	return fmt.Errorf("%w %s", ErrInvalidVariable, variable)
}

// setIndexList is a list of all actions that can be set with an index
var setIndexList = []setAction{
	{name: "THROTTLE", id: fs.ThrottleID},
	{name: "MIXTURE", id: fs.MixtureID},
	{name: "PROPELLER_PITCH", id: fs.PropellerPitchID},
	{name: "REVERSE_THRUST", id: fs.ReverseThrustID},
	{name: "FUEL_PUMP", id: fs.FuelPumpID},
	// engine
	{name: "MAGNETO_BOTH", id: fs.MagnetoBothID},
	{name: "MAGNETO_RIGHT", id: fs.MagnetoRightID},
	{name: "MAGNETO_LEFT", id: fs.MagnetoLeftID},
	// radios
	{name: "COM_RADIO_STANDBY_SWAP", id: fs.ComRadioSwapID},
}

// ProcessSetIndexAction processes a set msg. All set messages contain at least 3 fields
// msg[0] = "set_n"
// msg[1] = flight simulator action
// msg[2] = index to indicate which control to set (for example, which engine to set throttle)
// msg[3] = value
func ProcessSetIndexAction(handler fs.FlightSimulatorInterface, pnl *Panel, msg []string) error {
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
	for i := 0; i < len(setIndexList); i++ {
		if variable == setIndexList[i].name {
			slog.Info("set_n", "panel", pnl.Name, "variable", variable, "index", index, "value", value)
			return handler.FSSetN(setIndexList[i].id, index, float32(value))
		}
	}
	return fmt.Errorf("%w %s", ErrInvalidVariable, variable)
}

// actionIncNList is a list of all actions that can be incremented with an index
var incIndexList = []setAction{
	{name: "COM_RADIO_FREQ_WHOLE", id: fs.ComRadioWholeID},
	{name: "COM_RADIO_FREQ_FRACT", id: fs.ComRadioFractID},
}

// ProcessIncIndexAction processes a set msg. All set messages contain at least 3 fields
// msg[0] = "inc_n"
// msg[1] = flight simulator action
// msg[2] = index to indicate which control to set (for example, which engine to set throttle)
// msg[3] = value
func ProcessIncIndexAction(handler fs.FlightSimulatorInterface, pnl *Panel, msg []string) error {
	if len(msg) != 4 || strings.ToUpper(msg[0]) != "INC_N" {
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
	for i := 0; i < len(incIndexList); i++ {
		if variable == incIndexList[i].name {
			slog.Info("increase", "panel", pnl.Name, "variable", variable, "index", index, "value", value)
			return handler.FSIncN(incIndexList[i].id, index, float32(value))
		}
	}
	return fmt.Errorf("%w %s", ErrInvalidVariable, variable)
}
