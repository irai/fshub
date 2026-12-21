package fs

import "strings"

type Variable struct {
	Name string
	ID   int
}

var _id = 0 // unique sequential var id
func id() int {
	_id = _id + 1
	return _id
}

func mustFindVar(list []Variable, name string) Variable {
	for _, v := range list {
		if v.Name == name {
			return v
		}
	}
	panic("variable not found " + name)
}

var (
	InvalidVariable = Variable{Name: "INVALID_VARIABLE", ID: 0}
)

var (
	_instrumentsList = []Variable{
		{Name: "HEADING_BUG", ID: id()},
		{Name: "PRESSURE_ALTITUDE", ID: id()},
		{Name: "BARO_SETTING_MB", ID: id()},
		{Name: "NAV_OBS", ID: id()},
		{Name: "NAV_SOURCE", ID: id()},
	}

	InstrumentHeadingBug = mustFindVar(_instrumentsList, "HEADING_BUG")
	PressureAltitude     = mustFindVar(_instrumentsList, "PRESSURE_ALTITUDE")
	BaroSettingMB        = mustFindVar(_instrumentsList, "BARO_SETTING_MB")
	NavObs               = mustFindVar(_instrumentsList, "NAV_OBS")
	NavSource            = mustFindVar(_instrumentsList, "NAV_SOURCE")
)

var (
	_electricalList = []Variable{
		{Name: "MASTER_BATTERY", ID: id()},
		{Name: "ALTERNATOR", ID: id()},
	}

	ElectricalMasterBattery = mustFindVar(_electricalList, "MASTER_BATTERY")
	ElectricalAlternator    = mustFindVar(_electricalList, "ALTERNATOR")
)

// Lights
var (
	_lightsList = []Variable{
		{Name: "STROBE_LIGHTS", ID: id()},
		{Name: "LANDING_LIGHTS", ID: id()},
		{Name: "TAXI_LIGHTS", ID: id()},
		{Name: "BEACON_LIGHTS", ID: id()},
		{Name: "NAV_LIGHTS", ID: id()},
	}

	LightsStrobeLights  = mustFindVar(_lightsList, "STROBE_LIGHTS")
	LightsLandingLights = mustFindVar(_lightsList, "LANDING_LIGHTS")
	LightsTaxiLights    = mustFindVar(_lightsList, "TAXI_LIGHTS")
	LightsBeaconLights  = mustFindVar(_lightsList, "BEACON_LIGHTS")
	LightsNavLights     = mustFindVar(_lightsList, "NAV_LIGHTS")
)

// Autopilot
var (
	_apList = []Variable{
		{Name: "AP_MASTER", ID: id()},
		{Name: "AP_HEADING_HOLD", ID: id()},
		{Name: "AP_ALTITUDE_HOLD", ID: id()},
		{Name: "AP_VERTICAL_SPEED_HOLD", ID: id()},
		{Name: "AP_NAV_HOLD", ID: id()},
		{Name: "AP_FLIGHT_DIR_HOLD", ID: id()},
		{Name: "AP_APPROACH_HOLD", ID: id()},
		{Name: "AP_FLC_HOLD", ID: id()},
		{Name: "AP_VERTICAL_SPEED", ID: id()},
		{Name: "AP_ALTITUDE", ID: id()},
		{Name: "AP_HEADING_ARM", ID: id()},
		{Name: "AP_NAV_ARM", ID: id()},
		{Name: "AP_APPROACH_ARM", ID: id()},
		{Name: "AP_ALTITUDE_ARM", ID: id()},
		{Name: "AP_VS_ARM", ID: id()},
		{Name: "AP_FLC_ARM", ID: id()},
	}

	AutopilotMaster            = mustFindVar(_apList, "AP_MASTER")
	AutopilotHeadingHold       = mustFindVar(_apList, "AP_HEADING_HOLD")
	AutopilotAltitudeHold      = mustFindVar(_apList, "AP_ALTITUDE_HOLD")
	AutopilotVerticalSpeedHold = mustFindVar(_apList, "AP_VERTICAL_SPEED_HOLD")
	AutopilotNavHold           = mustFindVar(_apList, "AP_NAV_HOLD")
	AutopilotFlightDir         = mustFindVar(_apList, "AP_FLIGHT_DIR_HOLD")
	AutopilotApproachHold      = mustFindVar(_apList, "AP_APPROACH_HOLD")
	AutopilotFLC               = mustFindVar(_apList, "AP_FLC_HOLD")
	AutopilotVerticalSpeed     = mustFindVar(_apList, "AP_VERTICAL_SPEED")
	AutopilotAltitude          = mustFindVar(_apList, "AP_ALTITUDE")
	AutopilotHeadingArm        = mustFindVar(_apList, "AP_HEADING_ARM")
	AutopilotNavArm            = mustFindVar(_apList, "AP_NAV_ARM")
	AutopilotApproachArm       = mustFindVar(_apList, "AP_APPROACH_ARM")
	AutopilotAltitudeArm       = mustFindVar(_apList, "AP_ALTITUDE_ARM")
	AutopilotVSArm             = mustFindVar(_apList, "AP_VS_ARM")
	AutopilotFLCArm            = mustFindVar(_apList, "AP_FLC_ARM")
)

// control surfaces
var (
	_controlList = []Variable{
		{Name: "FLAPS", ID: id()},
		{Name: "SPOILERS", ID: id()},
		{Name: "ELEVATOR_TRIM", ID: id()},
		{Name: "PITOT_HEAT", ID: id()},
		{Name: "PARKING_BRAKE", ID: id()},
		{Name: "LANDING_GEAR_DOWN", ID: id()},
	}
	ControlFlaps           = mustFindVar(_controlList, "FLAPS")
	ControlSpoilers        = mustFindVar(_controlList, "SPOILERS")
	ControlElevatorTrim    = mustFindVar(_controlList, "ELEVATOR_TRIM")
	ControlPitotHeat       = mustFindVar(_controlList, "PITOT_HEAT")
	ControlParkingBrake    = mustFindVar(_controlList, "PARKING_BRAKE")
	ControlLandingGearDown = mustFindVar(_controlList, "LANDING_GEAR_DOWN")
)

// Fuel
var (
	_fuelList = []Variable{
		{Name: "FUEL_PUMP", ID: id()},
		{Name: "FUEL_SHUTOFF_VALVE", ID: id()},
		{Name: "FUEL_TANK_SELECTOR", ID: id()},
	}
	FuelPump         = mustFindVar(_fuelList, "FUEL_PUMP")
	FuelShutoffValve = mustFindVar(_fuelList, "FUEL_SHUTOFF_VALVE")
	FuelTankSelector = mustFindVar(_fuelList, "FUEL_TANK_SELECTOR")
)

// engine variables
var (
	_engineList = []Variable{
		{Name: "THROTTLE", ID: id()},
		{Name: "MIXTURE", ID: id()},
		{Name: "PROPELLER_PITCH", ID: id()},
		{Name: "REVERSE_THRUST", ID: id()},
		{Name: "MAGNETO_BOTH", ID: id()},
		{Name: "MAGNETO_RIGHT", ID: id()},
		{Name: "MAGNETO_LEFT", ID: id()},
		{Name: "CARB_HEAT", ID: id()},
	}

	EngineThrottle       = mustFindVar(_engineList, "THROTTLE")
	EngineMixture        = mustFindVar(_engineList, "MIXTURE")
	EnginePropellerPitch = mustFindVar(_engineList, "PROPELLER_PITCH")
	EngineReverseThrust  = mustFindVar(_engineList, "REVERSE_THRUST")
	EngineMagnetoBoth    = mustFindVar(_engineList, "MAGNETO_BOTH")
	EngineMagnetoRight   = mustFindVar(_engineList, "MAGNETO_RIGHT")
	EngineMagnetoLeft    = mustFindVar(_engineList, "MAGNETO_LEFT")
	EngineCarbHeat       = mustFindVar(_engineList, "CARB_HEAT")
)

// radios
var (
	_radioList = []Variable{
		{Name: "COM_RADIO_ACTIVE_TOGGLE", ID: id()},
		{Name: "COM_RADIO_STANDBY_SWAP", ID: id()},
		{Name: "COM_RADIO_FREQ_WHOLE", ID: id()},
		{Name: "COM_RADIO_FREQ_FRACT", ID: id()},
		{Name: "NAV_RADIO_ACTIVE_TOGGLE", ID: id()},
		{Name: "NAV_RADIO_STANDBY_SWAP", ID: id()},
		{Name: "NAV_RADIO_FREQ_WHOLE", ID: id()},
		{Name: "NAV_RADIO_FREQ_FRACT", ID: id()},
		{Name: "TRANSPONDER_DIGIT_1", ID: id()},
		{Name: "TRANSPONDER_DIGIT_2", ID: id()},
		{Name: "TRANSPONDER_DIGIT_3", ID: id()},
		{Name: "TRANSPONDER_DIGIT_4", ID: id()},
		{Name: "TRANSPONDER_STATE", ID: id()},
		{Name: "TRANSPONDER", ID: id()},
		{Name: "TRANSPONDER_IDENT", ID: id()},
		{Name: "COM_RADIO_STANDBY_SET", ID: id()}, // the standby frequency in kHz
	}

	ComRadioActiveToggle = mustFindVar(_radioList, "COM_RADIO_ACTIVE_TOGGLE") // G1000 digital selector push knob
	ComRadioStandbySwap  = mustFindVar(_radioList, "COM_RADIO_STANDBY_SWAP")
	ComRadioFreqWhole    = mustFindVar(_radioList, "COM_RADIO_FREQ_WHOLE")
	ComRadioFreqFract    = mustFindVar(_radioList, "COM_RADIO_FREQ_FRACT")
	NavRadioActiveToggle = mustFindVar(_radioList, "NAV_RADIO_ACTIVE_TOGGLE") // G1000 digital selector push knob
	NavRadioStandbySwap  = mustFindVar(_radioList, "NAV_RADIO_STANDBY_SWAP")
	NavRadioFreqWhole    = mustFindVar(_radioList, "NAV_RADIO_FREQ_WHOLE")
	NavRadioFreqFract    = mustFindVar(_radioList, "NAV_RADIO_FREQ_FRACT")
	TransponderDigit1    = mustFindVar(_radioList, "TRANSPONDER_DIGIT_1")
	TransponderDigit2    = mustFindVar(_radioList, "TRANSPONDER_DIGIT_2")
	TransponderDigit3    = mustFindVar(_radioList, "TRANSPONDER_DIGIT_3")
	TransponderDigit4    = mustFindVar(_radioList, "TRANSPONDER_DIGIT_4")
	TransponderState     = mustFindVar(_radioList, "TRANSPONDER_STATE")
	Transponder          = mustFindVar(_radioList, "TRANSPONDER")
	TransponderIdent     = mustFindVar(_radioList, "TRANSPONDER_IDENT")
	ComRadioStandbySet   = mustFindVar(_radioList, "COM_RADIO_STANDBY_SET")

	TransponderStateValidation = map[int]string{
		0: "OFF",
		1: "STBY",
		2: "ON",
		3: "TEST",
		4: "ALT",
	}
)

// Variables added later go in their own list, appended after the others in
// init, so the IDs above keep their order.
var (
	_apSpeedList = []Variable{
		{Name: "AP_AIRSPEED", ID: id()}, // autopilot / selected airspeed, knots
	}

	// AutopilotAirspeed sets the selected airspeed in knots (SIM_SET).
	AutopilotAirspeed = mustFindVar(_apSpeedList, "AP_AIRSPEED")

	_navSetList = []Variable{
		{Name: "NAV_RADIO_STANDBY_SET", ID: id()}, // the standby frequency in kHz
	}

	// NavRadioStandbySet sets a NAV standby frequency in kHz (SIM_SET; index
	// 2 for NAV 2).
	NavRadioStandbySet = mustFindVar(_navSetList, "NAV_RADIO_STANDBY_SET")
)

var allVariables []Variable

func init() {
	allVariables = append(allVariables, []Variable{InvalidVariable}...)
	allVariables = append(allVariables, _instrumentsList...)
	allVariables = append(allVariables, _electricalList...)
	allVariables = append(allVariables, _lightsList...)
	allVariables = append(allVariables, _apList...)
	allVariables = append(allVariables, _controlList...)
	allVariables = append(allVariables, _fuelList...)
	allVariables = append(allVariables, _engineList...)
	allVariables = append(allVariables, _radioList...)
	allVariables = append(allVariables, _apSpeedList...)
	allVariables = append(allVariables, _navSetList...)
	// ID must match index in slice to allow for fast lookup so
	// run a quick check to make sure all IDs are sequential during startup
	for i := 0; i < len(allVariables); i++ {
		if allVariables[i].ID != i {
			panic("variable id not sequential " + allVariables[i].Name)
		}
	}
}

// Variables returns every variable, in ID order, without InvalidVariable.
func Variables() []Variable {
	return append([]Variable(nil), allVariables[1:]...)
}

// FindVariable returns the variable with the given name or InvalidVariable if it does not exist.
func FindVariable(name string) Variable {
	for _, v := range allVariables {
		if v.Name == strings.ToUpper(strings.TrimSpace(name)) {
			return v
		}
	}
	return InvalidVariable
}
