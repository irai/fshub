package fs

import (
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"

	"github.com/irai/fshub/simconnect"
)

const ms2020AxisResolution = 16384 // 14 bits

var (
	ErrSimconnect                = fmt.Errorf("simconnect error")
	ErrFlightSimulatorTerminated = fmt.Errorf("flight simulator terminated")
)

// FS2020 implements the FlightSimulatorInterface for Microsoft Flight Simulator 2020 using SimConnect.
type FS2020 struct {
	simConnect            *simconnect.Handler
	fsVersion             string
	txErrorCount          int
	shutdown              bool
	simEvents             map[string]*simEvent
	radioComSelected      msfs2020Radio // G1000 digital selection of com1 or com2
	radioCom1             msfs2020Radio
	radioCom2             msfs2020Radio
	radioNavSelected      msfs2020Radio // G1000 digital selection of nav1 or nav2
	radioNav1             msfs2020Radio
	radioNav2             msfs2020Radio
	flightPlan            string // identify if the main menu flight plan is running
	running               bool
	paused                bool
	notification          *Notification
	coreInstrumentsVarsId uint32
	aircraftVarsID        uint32
	landingGearVarsID     uint32
	autopilotVarsID       uint32
	radioVarsID           uint32
	transponderStateVarID uint32 // single var to setup transponder state
	weatherVarsID         uint32
	engineVarsID          uint32
	engineGroupID         uint32 // engine event group id
	lightsGroupID         uint32 // lights event group id
	autopilotGroupID      uint32 // ap event group id
	radioGroupID          uint32 // radio event group id
	fuelGroupID           uint32 // fuel event group id
	flightControlGroupID  uint32 // flight control event group id
	miscGroupID           uint32 // misc event group id
	aircraft              AircraftDefinition
	coreInstruments       CoreInstruments
	flight                Flight
	aircraftLandingGear   LandingGear
	aircraftAutopilot     Autopilot
	aircraftEngines       [4]Engine
	aircraftRadio         Radio
	weather               Weather
}

type msfs2020Radio struct {
	Name     string
	wholeInc *simEvent
	wholeDec *simEvent
	fracInc  *simEvent
	fracDec  *simEvent
	swap     *simEvent
}

type simVar struct {
	Name     string
	DataType simconnect.SimConnectDataType
	Unit     string
	epsilon  float32 // only send changes greather than epsilon
}

type simEvent struct {
	DefineID uint32
	Name     string
}

// pToAxis converts a percentage to a uint32 axis value
func pToAxis(percentage float32) uint32 {
	return uint32(ms2020AxisResolution * percentage / 100)
}

// A variables
// These are flight simulator variables and you can retrieve and (in some cases) set them using the SimConnect API.
//
//	see: https://docs.flightsimulator.com/html/Programming_Tools/SimVars/Simulation_Variables.htm
//
// L variables
// These are custom to a specific addon. In MSFS 2020, it is possible to get and/or set an RPN "L" variable
// through SimConnect using the SimConnect_AddToDataDefinition function, for example:
//
//		    SimConnect_AddToDataDefinition(hSimConnect, DataDefinitionID, "L:VARIABLE_NAME", "number", SIMCONNECT_DATATYPE_FLOAT64);
//	     see: https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/Events_And_Data/SimConnect_AddToDataDefinition.htm
//
// E variables
// These are environmental variables that are set by the simulator and can be retrieved using the SimConnect API.
//
//	see: https://docs.flightsimulator.com/html/Programming_Tools/Programming_APIs.htm#EnvironmentVariables
//
// During variable registration, we group variables by category using the same define ID. Simconnect will then send all variables in a group
// when any of the variables in the group changes and is much more efficient than requesting each variable individually.
var aircraftVars = []*simVar{
	{Name: "NUMBER OF ENGINES", Unit: "number", DataType: simconnect.INT32},
	{Name: "ENGINE TYPE", Unit: "number", DataType: simconnect.INT32},
	{Name: "CARB HEAT AVAILABLE", Unit: "bool", DataType: simconnect.INT32},
	{Name: "NEW FUEL SYSTEM", Unit: "bool", DataType: simconnect.INT32},
	{Name: "AUTOPILOT AVAILABLE", Unit: "bool", DataType: simconnect.INT32},
	{Name: "SPOILER AVAILABLE", Unit: "bool", DataType: simconnect.INT32},
	{Name: "FLAPS NUM HANDLE POSITIONS", Unit: "", DataType: simconnect.INT32},
	{Name: "DESIGN SPEED VS0", Unit: "number", DataType: simconnect.INT32},
	{Name: "DESIGN SPEED VS1", Unit: "number", DataType: simconnect.INT32},
	{Name: "TRANSPONDER AVAILABLE", Unit: "bool", DataType: simconnect.INT32},
	{Name: "TITLE", Unit: "", DataType: simconnect.STRING256},
}

func (s *FS2020) varsToAircraftDefinition(b []byte) AircraftDefinition {
	ret := AircraftDefinition{
		NumberofEngines:      int(simconnect.ToUint32(b[0 : 0+4])),
		EngineType:           int(simconnect.ToUint32(b[4 : 4+4])),
		CarbHeatAvailable:    simconnect.ToUint32(b[8:8+4]) == 1,
		NewFuelSystem:        simconnect.ToUint32(b[12:12+4]) == 1,
		AutopilotAvailable:   simconnect.ToUint32(b[16:16+4]) == 1,
		SpoilerAvailable:     simconnect.ToUint32(b[20:20+4]) == 1,
		NumberFlapPositions:  int(simconnect.ToUint32(b[24 : 24+4])),
		VS0:                  int(simconnect.ToUint32(b[28 : 28+4])),
		VS1:                  int(simconnect.ToUint32(b[32 : 32+4])),
		TransponderAvailable: simconnect.ToUint32(b[36:36+4]) == 1,
		Title:                simconnect.ToString(b[40 : 40+256]),
	}
	return ret
}

var landingGearVars = []*simVar{
	{Name: "GEAR POSITION:0", Unit: "number", DataType: simconnect.INT32}, // Center gear : 0
	{Name: "GEAR POSITION:1", Unit: "number", DataType: simconnect.INT32}, // Left gear : 1
	{Name: "GEAR POSITION:2", Unit: "number", DataType: simconnect.INT32}, // Right gear : 2
}

func (s *FS2020) varsToLandingGear(b []byte) LandingGear {
	return LandingGear{
		Left:  int(simconnect.ToUint32(b[0:4])),
		Right: int(simconnect.ToUint32(b[4:8])),
		Nose:  int(simconnect.ToUint32(b[8:12])),
	}
}

var coreInstrumentsVars = []*simVar{
	{Name: "AIRSPEED INDICATED", Unit: Settings.AirspeedUnit, DataType: simconnect.FLOAT64, epsilon: 1.00},  // notify changes greather than 1.0 knot
	{Name: "INDICATED ALTITUDE", Unit: Settings.AltitudeUnit, DataType: simconnect.FLOAT64, epsilon: 1.00},  // notify changes greather than 1.0 knot
	{Name: "ATTITUDE INDICATOR PITCH DEGREES", Unit: "degrees", DataType: simconnect.FLOAT64, epsilon: 0.3}, // notify changes greather than 0.3 degrees
	{Name: "PLANE HEADING DEGREES MAGNETIC", Unit: "degrees", DataType: simconnect.FLOAT64, epsilon: 1},     // notify changes greather than 1 degree
	{Name: "VERTICAL SPEED", Unit: Settings.VerticalSpeedUnit, DataType: simconnect.FLOAT64, epsilon: 10},   // notify changes greather than 10 feet/minute
	{Name: "PLANE BANK DEGREES", Unit: "degrees", DataType: simconnect.FLOAT64, epsilon: 0.3},               // notify changes greather than 0.3 degrees
	{Name: "PLANE LATITUDE", Unit: "degrees", DataType: simconnect.FLOAT64, epsilon: 0.0001},                // notify changes greather than 0.0001 degrees
	{Name: "PLANE LONGITUDE", Unit: "degrees", DataType: simconnect.FLOAT64, epsilon: 0.0001},               // notify changes greather than 0.0001 degrees
	{Name: "TURN COORDINATOR BALL", Unit: "Position 128", DataType: simconnect.FLOAT64, epsilon: 1},         //nofity changes greather than 1 position
	{Name: "TURN INDICATOR RATE", Unit: "Radians per second", DataType: simconnect.FLOAT64, epsilon: 1},     //nofity changes greather than 1 radian/second
	{Name: "KOHLSMAN SETTING MB:1", Unit: "Millibars", DataType: simconnect.INT32, epsilon: 1},              //nofity changes greather than 1 radian/second
}

func (s *FS2020) varsToCoreInstruments(b []byte) CoreInstruments {
	return CoreInstruments{
		IAS:               simconnect.ToFloat64(b[0 : 0+8]),
		IndicatedAltitute: simconnect.ToFloat64(b[8 : 8+8]),
		PitchDegrees:      simconnect.ToFloat64(b[16 : 16+8]),
		HeadingIndicator:  simconnect.ToFloat64(b[24 : 24+8]),
		VSI:               simconnect.ToFloat64(b[32 : 32+8]),
		RollDegrees:       simconnect.ToFloat64(b[40 : 40+8]),
		Latitude:          simconnect.ToFloat64(b[48 : 48+8]),
		Longitude:         simconnect.ToFloat64(b[56 : 56+8]),
		TurnCoordinator:   simconnect.ToFloat64(b[64 : 64+8]),
		TurnRate:          simconnect.ToFloat64(b[72 : 72+8]),
		PressureAltitude:  simconnect.ToUint32(b[80 : 80+8]),
	}
}

var autopilotVars = []*simVar{
	{Name: "AUTOPILOT MASTER", Unit: "bool", DataType: simconnect.INT32},
	{Name: "AUTOPILOT AIRSPEED HOLD", Unit: "bool", DataType: simconnect.INT32},
	{Name: "AUTOPILOT ALTITUDE LOCK", Unit: "bool", DataType: simconnect.INT32},
	{Name: "AUTOPILOT ATTITUDE HOLD", Unit: "bool", DataType: simconnect.INT32},
	{Name: "AUTOPILOT HEADING LOCK", Unit: "bool", DataType: simconnect.INT32},
	{Name: "AUTOPILOT VERTICAL HOLD", Unit: "bool", DataType: simconnect.INT32},
	{Name: "AUTOPILOT NAV1 LOCK", Unit: "bool", DataType: simconnect.INT32},
	{Name: "AUTOPILOT HEADING LOCK DIR", Unit: "degrees", DataType: simconnect.INT32}, // same as heading bug
	{Name: "AUTOPILOT ALTITUDE LOCK VAR", Unit: "feet", DataType: simconnect.INT32},
	{Name: "AUTOPILOT VERTICAL HOLD VAR", Unit: "feet/minute", DataType: simconnect.INT32},
	{Name: "AUTOPILOT FLIGHT LEVEL CHANGE", Unit: "bool", DataType: simconnect.INT32},
}

func (s *FS2020) varsToAutopilot(b []byte) Autopilot {
	return Autopilot{
		Master:           simconnect.ToUint32(b[0:4]) == 1,
		AirspeedHold:     simconnect.ToUint32(b[4:8]) == 1,
		AltitudeHold:     simconnect.ToUint32(b[8:12]) == 1,
		AttitudeHold:     simconnect.ToUint32(b[12:16]) == 1,
		HeadingHold:      simconnect.ToUint32(b[16:20]) == 1,
		VsHold:           simconnect.ToUint32(b[20:24]) == 1,
		NavHold:          simconnect.ToUint32(b[24:28]) == 1,
		HeadingLock:      simconnect.ToUint32(b[28:32]),
		AltitudeLock:     simconnect.ToUint32(b[32:36]),
		VerticalHoldLock: int32(simconnect.ToUint32(b[36:40])), // fs2020 is sending this in hundreds
		FLC:              simconnect.ToUint32(b[40:44]) == 1,
	}
}

var engineVars = []*simVar{
	{Name: "GENERAL ENG FUEL PUMP ON:1", Unit: "bool", DataType: simconnect.INT32},
	{Name: "GENERAL ENG ANTI ICE POSITION:1", Unit: "bool", DataType: simconnect.INT32},
	{Name: "GENERAL ENG FUEL VALVE:1", Unit: "bool", DataType: simconnect.INT32},
	{Name: "GENERAL ENG RPM:1", Unit: "rpm", DataType: simconnect.INT32},
	{Name: "GENERAL ENG FUEL PUMP ON:2", Unit: "bool", DataType: simconnect.INT32},
	{Name: "GENERAL ENG ANTI ICE POSITION:2", Unit: "bool", DataType: simconnect.INT32},
	{Name: "GENERAL ENG FUEL VALVE:2", Unit: "bool", DataType: simconnect.INT32},
	{Name: "GENERAL ENG RPM:2", Unit: "rpm", DataType: simconnect.INT32},
	{Name: "GENERAL ENG FUEL PUMP ON:3", Unit: "bool", DataType: simconnect.INT32},
	{Name: "GENERAL ENG ANTI ICE POSITION:3", Unit: "bool", DataType: simconnect.INT32},
	{Name: "GENERAL ENG FUEL VALVE:3", Unit: "bool", DataType: simconnect.INT32},
	{Name: "GENERAL ENG RPM:3", Unit: "rpm", DataType: simconnect.INT32},
	{Name: "GENERAL ENG FUEL PUMP ON:4", Unit: "bool", DataType: simconnect.INT32},
	{Name: "GENERAL ENG ANTI ICE POSITION:4", Unit: "bool", DataType: simconnect.INT32},
	{Name: "GENERAL ENG FUEL VALVE:4", Unit: "bool", DataType: simconnect.INT32},
	{Name: "GENERAL ENG RPM:4", Unit: "rpm", DataType: simconnect.INT32},
}

func (s *FS2020) varsToEngines(b []byte) (e [4]Engine) {
	for i := 0; i < 4; i++ {
		e[i].FuelPump = simconnect.ToUint32(b[i*16:i*16+4]) == 1
		e[i].AntiIce = simconnect.ToUint32(b[i*16+4:i*16+8]) == 1
		e[i].FuelValve = simconnect.ToUint32(b[i*16+8:i*16+12]) == 1
		e[i].RPM = simconnect.ToUint32(b[i*16+12 : i*16+16])
	}
	return e
}

var radioTransponderStateVar = &simVar{Name: "TRANSPONDER STATE:1", Unit: "number", DataType: simconnect.INT32} // 0 = off, 1 = standby, 2 = test, 3 = on, 4 = altitude, 5 = ground

var radioVars = []*simVar{
	{Name: "COM ACTIVE FREQUENCY:1", Unit: "Frequency BCD16", DataType: simconnect.INT32},
	{Name: "COM STANDBY FREQUENCY:1", Unit: "Frequency BCD16", DataType: simconnect.INT32},
	{Name: "COM ACTIVE FREQUENCY:2", Unit: "Frequency BCD16", DataType: simconnect.INT32},
	{Name: "COM STANDBY FREQUENCY:2", Unit: "Frequency BCD16", DataType: simconnect.INT32},
	{Name: "TRANSPONDER CODE:1", Unit: "BCO16", DataType: simconnect.INT32}, // use BCO16 instead of BCD16 which is wrongly documented
	radioTransponderStateVar,
	// {Name: "TRANSPONDER STATE:1", Unit: "number", DataType: simconnect.INT32}, // 0 = off, 1 = standby, 2 = test, 3 = on, 4 = altitude, 5 = ground
	{Name: "NAV ACTIVE FREQUENCY:1", Unit: "Frequency BCD16", DataType: simconnect.INT32},
	{Name: "NAV STANDBY FREQUENCY:1", Unit: "Frequency BCD16", DataType: simconnect.INT32},
	{Name: "NAV ACTIVE FREQUENCY:2", Unit: "Frequency BCD16", DataType: simconnect.INT32},
	{Name: "NAV STANDBY FREQUENCY:2", Unit: "Frequency BCD16", DataType: simconnect.INT32},
}

func (s *FS2020) varsToRadio(b []byte) (r Radio) {
	return Radio{
		Com1ActiveFreq:   simconnect.Bcd16ToRadioString(b[0 : 0+4]),
		Com1StandbyFreq:  simconnect.Bcd16ToRadioString(b[4 : 4+4]),
		Com2ActiveFreq:   simconnect.Bcd16ToRadioString(b[8 : 8+4]),
		Com2StandbyFreq:  simconnect.Bcd16ToRadioString(b[12 : 12+4]),
		Transponder:      simconnect.Bcd16ToString(b[16 : 16+4]),
		TransponderState: simconnect.ToUint32(b[20 : 20+4]),
		Nav1ActiveFreq:   simconnect.Bcd16ToRadioString(b[24 : 24+4]),
		Nav1StandbyFreq:  simconnect.Bcd16ToRadioString(b[28 : 28+4]),
		Nav2ActiveFreq:   simconnect.Bcd16ToRadioString(b[32 : 32+4]),
		Nav2StandbyFreq:  simconnect.Bcd16ToRadioString(b[36 : 36+4]),
	}
}

var weatherVars = []*simVar{
	// integers are sufficient for these values; they do not need to be very precise
	{Name: "AMBIENT WIND DIRECTION", Unit: "Degrees", DataType: simconnect.INT32, epsilon: 1},
	{Name: "AMBIENT WIND VELOCITY", Unit: "knots", DataType: simconnect.INT32, epsilon: 1},
	{Name: "AMBIENT TEMPERATURE", Unit: "celsius", DataType: simconnect.INT32, epsilon: 1},
}

func (s *FS2020) varsToWeather(b []byte) (w Weather) {
	w.WindDirection = int32(simconnect.ToUint32(b[0 : 0+4]))
	w.WindSpeed = int32(simconnect.ToUint32(b[4 : 4+4]))
	w.OutsideAirTemperature = int32(simconnect.ToUint32(b[8 : 8+4]))
	return w
}

func (fs *FS2020) setupVars() error {

	fs.coreInstrumentsVarsId = fs.simConnect.NewDefineID()
	for _, e := range coreInstrumentsVars {
		fs.simConnect.AddToDataDefinition(fs.coreInstrumentsVarsId, e.Name, e.Unit, e.DataType, e.epsilon, simconnect.UNUSED)
		// slog.Info("added core instrument var: ", "packetID", fs.simConnect.GetLastSentPacketID(), "name", e.Name, "unit", e.Unit, "dataType", e.DataType)
	}

	fs.aircraftVarsID = fs.simConnect.NewDefineID()
	for _, e := range aircraftVars {
		fs.simConnect.AddToDataDefinition(fs.aircraftVarsID, e.Name, e.Unit, e.DataType, e.epsilon, simconnect.UNUSED)
		// slog.Info("added core instrument var: ", "packetID", fs.simConnect.GetLastSentPacketID(), "name", e.Name, "unit", e.Unit, "dataType", e.DataType)
	}

	fs.landingGearVarsID = fs.simConnect.NewDefineID()
	for _, e := range landingGearVars {
		fs.simConnect.AddToDataDefinition(fs.landingGearVarsID, e.Name, e.Unit, e.DataType, e.epsilon, simconnect.UNUSED)
	}

	fs.autopilotVarsID = fs.simConnect.NewDefineID()
	for _, e := range autopilotVars {
		fs.simConnect.AddToDataDefinition(fs.autopilotVarsID, e.Name, e.Unit, e.DataType, e.epsilon, simconnect.UNUSED)
	}

	fs.engineVarsID = fs.simConnect.NewDefineID()
	for _, e := range engineVars {
		fs.simConnect.AddToDataDefinition(fs.engineVarsID, e.Name, e.Unit, e.DataType, e.epsilon, simconnect.UNUSED)
	}

	fs.radioVarsID = fs.simConnect.NewDefineID()
	for _, e := range radioVars {
		fs.simConnect.AddToDataDefinition(fs.radioVarsID, e.Name, e.Unit, e.DataType, e.epsilon, simconnect.UNUSED)
	}

	fs.weatherVarsID = fs.simConnect.NewDefineID()
	for _, e := range weatherVars {
		fs.simConnect.AddToDataDefinition(fs.weatherVarsID, e.Name, e.Unit, e.DataType, e.epsilon, simconnect.UNUSED)
	}

	// single var required to set state
	fs.transponderStateVarID = fs.simConnect.NewDefineID()
	fs.simConnect.AddToDataDefinition(fs.transponderStateVarID, radioTransponderStateVar.Name,
		radioTransponderStateVar.Unit,
		radioTransponderStateVar.DataType, radioTransponderStateVar.epsilon, simconnect.UNUSED)
	return nil
}

func (fs *FS2020) setupEvents() error {
	// Events - K variables
	// These are events used to trigger actions within the simulator. They are not variables in the traditional sense.
	//
	// see: https://docs.flightsimulator.com/html/Programming_Tools/Event_IDs/Event_IDs.htm
	fs.simEvents = make(map[string]*simEvent)

	lightEvents := []*simEvent{
		{Name: "LANDING_LIGHTS_ON", DefineID: fs.simConnect.NewEventID()},
		{Name: "LANDING_LIGHTS_OFF", DefineID: fs.simConnect.NewEventID()},
		{Name: "BEACON_LIGHTS_ON", DefineID: fs.simConnect.NewEventID()},
		{Name: "BEACON_LIGHTS_OFF", DefineID: fs.simConnect.NewEventID()},
		{Name: "NAV_LIGHTS_ON", DefineID: fs.simConnect.NewEventID()},
		{Name: "NAV_LIGHTS_OFF", DefineID: fs.simConnect.NewEventID()},
		{Name: "STROBES_ON", DefineID: fs.simConnect.NewEventID()},
		{Name: "STROBES_OFF", DefineID: fs.simConnect.NewEventID()},
		{Name: "TAXI_LIGHTS_ON", DefineID: fs.simConnect.NewEventID()},
		{Name: "TAXI_LIGHTS_OFF", DefineID: fs.simConnect.NewEventID()},
	}

	fs.lightsGroupID = fs.simConnect.NewDefineID()
	for _, e := range lightEvents {
		fs.simEvents[e.Name] = e
		fs.simConnect.MapClientEventToSimEvent(e.DefineID, e.Name)
		fs.simConnect.AddClientEventToNotificationGroup(fs.lightsGroupID, e.DefineID, false)
	}
	fs.simConnect.SetNotificationGroupPriority(fs.lightsGroupID, simconnect.GROUP_PRIORITY_HIGHEST)

	engineEvents := []*simEvent{
		{Name: "MIXTURE_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "MIXTURE1_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "MIXTURE2_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "MIXTURE3_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "MIXTURE4_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "THROTTLE_SET", DefineID: fs.simConnect.NewEventID()}, // original event that accept negative value for reverse thrust
		// {Name: "AXIS_THROTTLE_SET", DefineID: fs.simConnect.NewEventID()},     // not sure when to use this. it does not work with tbm930
		{Name: "THROTTLE1_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "THROTTLE2_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "THROTTLE3_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "THROTTLE4_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "PROP_PITCH_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "PROP_PITCH1_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "PROP_PITCH2_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "PROP_PITCH3_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "PROP_PITCH4_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "ANTI_ICE_ON", DefineID: fs.simConnect.NewEventID()},
		{Name: "ANTI_ICE_OFF", DefineID: fs.simConnect.NewEventID()},
		{Name: "ANTI_ICE_SET", DefineID: fs.simConnect.NewEventID()},
	}

	fs.engineGroupID = fs.simConnect.NewDefineID()
	for _, e := range engineEvents {
		fs.simEvents[e.Name] = e
		fs.simConnect.MapClientEventToSimEvent(e.DefineID, e.Name)
		// fs.simConnect.AddClientEventToNotificationGroup(fs.engineGroupID, e.DefineID, false)
	}
	// fs.simConnect.SetNotificationGroupPriority(fs.engineGroupID, simconnect.GROUP_PRIORITY_HIGHEST)

	instrumentEvents := []*simEvent{
		{Name: "HEADING_BUG_DEC", DefineID: fs.simConnect.NewEventID()},
		{Name: "HEADING_BUG_INC", DefineID: fs.simConnect.NewEventID()},
		{Name: "HEADING_BUG_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "PITOT_HEAT_ON", DefineID: fs.simConnect.NewEventID()},
		{Name: "PITOT_HEAT_OFF", DefineID: fs.simConnect.NewEventID()},
		{Name: "KOHLSMAN_INC", DefineID: fs.simConnect.NewEventID()},
		{Name: "KOHLSMAN_DEC", DefineID: fs.simConnect.NewEventID()},
	}
	fs.miscGroupID = fs.simConnect.NewDefineID()
	for _, e := range instrumentEvents {
		fs.simEvents[e.Name] = e
		fs.simConnect.MapClientEventToSimEvent(e.DefineID, e.Name)
		fs.simConnect.AddClientEventToNotificationGroup(fs.miscGroupID, e.DefineID, false)
	}
	fs.simConnect.SetNotificationGroupPriority(fs.miscGroupID, simconnect.GROUP_PRIORITY_HIGHEST)

	flightControlEvents := []*simEvent{
		{Name: "ELEV_TRIM_DN", DefineID: fs.simConnect.NewEventID()},
		{Name: "ELEV_TRIM_UP", DefineID: fs.simConnect.NewEventID()},
		{Name: "FLAPS_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "FLAPS_DOWN", DefineID: fs.simConnect.NewEventID()},
		{Name: "FLAPS_UP", DefineID: fs.simConnect.NewEventID()},
		{Name: "SPOILERS_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "GEAR_DOWN", DefineID: fs.simConnect.NewEventID()},
		{Name: "GEAR_UP", DefineID: fs.simConnect.NewEventID()},
		{Name: "GEAR_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "PARKING_BRAKE_SET", DefineID: fs.simConnect.NewEventID()},
	}
	fs.flightControlGroupID = fs.simConnect.NewDefineID()
	for _, e := range flightControlEvents {
		fs.simEvents[e.Name] = e
		fs.simConnect.MapClientEventToSimEvent(e.DefineID, e.Name)
		fs.simConnect.AddClientEventToNotificationGroup(fs.flightControlGroupID, e.DefineID, false)
	}
	fs.simConnect.SetNotificationGroupPriority(fs.flightControlGroupID, simconnect.GROUP_PRIORITY_HIGHEST)

	apEvents := []*simEvent{
		{Name: "AP_ALT_HOLD", DefineID: fs.simConnect.NewEventID()},           // toggle
		{Name: "AP_HDG_HOLD", DefineID: fs.simConnect.NewEventID()},           // toggle   - does not work on C172
		{Name: "AP_PANEL_HEADING_HOLD", DefineID: fs.simConnect.NewEventID()}, // toggle   - works on C172
		{Name: "AP_MASTER", DefineID: fs.simConnect.NewEventID()},             // toggle
		{Name: "TOGGLE_FLIGHT_DIRECTOR", DefineID: fs.simConnect.NewEventID()},
		{Name: "AP_VS_HOLD", DefineID: fs.simConnect.NewEventID()}, // toggle
		{Name: "AP_VS_VAR_DEC", DefineID: fs.simConnect.NewEventID()},
		{Name: "AP_VS_VAR_INC", DefineID: fs.simConnect.NewEventID()},
		{Name: "AP_NAV1_HOLD", DefineID: fs.simConnect.NewEventID()}, // toggle
		{Name: "AP_APR_HOLD", DefineID: fs.simConnect.NewEventID()},  // toggle
		{Name: "AP_ALT_VAR_DEC", DefineID: fs.simConnect.NewEventID()},
		{Name: "AP_ALT_VAR_INC", DefineID: fs.simConnect.NewEventID()},
		{Name: "FLIGHT_LEVEL_CHANGE", DefineID: fs.simConnect.NewEventID()}, // toggle
	}
	fs.autopilotGroupID = fs.simConnect.NewDefineID()
	for _, e := range apEvents {
		fs.simEvents[e.Name] = e
		fs.simConnect.MapClientEventToSimEvent(e.DefineID, e.Name)
		fs.simConnect.AddClientEventToNotificationGroup(fs.autopilotGroupID, e.DefineID, false)
	}
	fs.simConnect.SetNotificationGroupPriority(fs.autopilotGroupID, simconnect.GROUP_PRIORITY_HIGHEST)

	radioEvents := []*simEvent{
		// {Name: "COM_RADIO", DefineID: fs.simConnect.NewEventID()},
		{Name: "COM_RADIO_FRACT_DEC", DefineID: fs.simConnect.NewEventID()},
		{Name: "COM_RADIO_FRACT_INC", DefineID: fs.simConnect.NewEventID()},
		{Name: "COM_RADIO_WHOLE_DEC", DefineID: fs.simConnect.NewEventID()},
		{Name: "COM_RADIO_WHOLE_INC", DefineID: fs.simConnect.NewEventID()},
		{Name: "COM1_RADIO_SWAP", DefineID: fs.simConnect.NewEventID()},     // does not work on C172
		{Name: "COM_STBY_RADIO_SWAP", DefineID: fs.simConnect.NewEventID()}, // works on C172
		{Name: "COM2_RADIO_FRACT_DEC", DefineID: fs.simConnect.NewEventID()},
		{Name: "COM2_RADIO_FRACT_INC", DefineID: fs.simConnect.NewEventID()},
		{Name: "COM2_RADIO_WHOLE_DEC", DefineID: fs.simConnect.NewEventID()},
		{Name: "COM2_RADIO_WHOLE_INC", DefineID: fs.simConnect.NewEventID()},
		{Name: "COM2_RADIO_SWAP", DefineID: fs.simConnect.NewEventID()},

		{Name: "NAV1_RADIO_FRACT_DEC", DefineID: fs.simConnect.NewEventID()},
		{Name: "NAV1_RADIO_FRACT_INC", DefineID: fs.simConnect.NewEventID()},
		{Name: "NAV1_RADIO_WHOLE_DEC", DefineID: fs.simConnect.NewEventID()},
		{Name: "NAV1_RADIO_WHOLE_INC", DefineID: fs.simConnect.NewEventID()},
		{Name: "NAV1_RADIO_SWAP", DefineID: fs.simConnect.NewEventID()},
		{Name: "NAV2_RADIO_FRACT_DEC", DefineID: fs.simConnect.NewEventID()},
		{Name: "NAV2_RADIO_FRACT_INC", DefineID: fs.simConnect.NewEventID()},
		{Name: "NAV2_RADIO_WHOLE_DEC", DefineID: fs.simConnect.NewEventID()},
		{Name: "NAV2_RADIO_WHOLE_INC", DefineID: fs.simConnect.NewEventID()},
		{Name: "NAV2_RADIO_SWAP", DefineID: fs.simConnect.NewEventID()},

		{Name: "XPNDR_1_DEC", DefineID: fs.simConnect.NewEventID()},
		{Name: "XPNDR_1_INC", DefineID: fs.simConnect.NewEventID()},
		{Name: "XPNDR_10_DEC", DefineID: fs.simConnect.NewEventID()},
		{Name: "XPNDR_10_INC", DefineID: fs.simConnect.NewEventID()},
		{Name: "XPNDR_100_DEC", DefineID: fs.simConnect.NewEventID()},
		{Name: "XPNDR_100_INC", DefineID: fs.simConnect.NewEventID()},
		{Name: "XPNDR_1000_DEC", DefineID: fs.simConnect.NewEventID()},
		{Name: "XPNDR_1000_INC", DefineID: fs.simConnect.NewEventID()},
		{Name: "XPNDR_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "XPNDR_IDENT_ON", DefineID: fs.simConnect.NewEventID()},
	}
	fs.radioGroupID = fs.simConnect.NewDefineID()
	for _, e := range radioEvents {
		fs.simEvents[e.Name] = e
		fs.simConnect.MapClientEventToSimEvent(e.DefineID, e.Name)
		// fs.simConnect.AddClientEventToNotificationGroup(fs.radioGroupID, e.DefineID, false)
	}
	// fs.simConnect.SetNotificationGroupPriority(fs.radioGroupID, simconnect.GROUP_PRIORITY_HIGHEST)

	fuelEvents := []*simEvent{
		{Name: "FUEL_SELECTOR_ALL", DefineID: fs.simConnect.NewEventID()},
		{Name: "FUEL_SELECTOR_LEFT", DefineID: fs.simConnect.NewEventID()},
		{Name: "FUEL_SELECTOR_RIGHT", DefineID: fs.simConnect.NewEventID()},
		{Name: "FUEL_SELECTOR_OFF", DefineID: fs.simConnect.NewEventID()},
		{Name: "FUEL_PUMP", DefineID: fs.simConnect.NewEventID()}, // legacy event but still used
		{Name: "SHUTOFF_VALVE_TOGGLE", DefineID: fs.simConnect.NewEventID()},
		{Name: "SHUTOFF_VALVE_ON", DefineID: fs.simConnect.NewEventID()},
		{Name: "SHUTOFF_VALVE_OFF", DefineID: fs.simConnect.NewEventID()},
		{Name: "FUELSYSTEM_PUMP_ON", DefineID: fs.simConnect.NewEventID()},
		{Name: "FUELSYSTEM_PUMP_OFF", DefineID: fs.simConnect.NewEventID()},
	}
	fs.fuelGroupID = fs.simConnect.NewDefineID()
	for _, e := range fuelEvents {
		fs.simEvents[e.Name] = e
		fs.simConnect.MapClientEventToSimEvent(e.DefineID, e.Name)
		fs.simConnect.AddClientEventToNotificationGroup(fs.fuelGroupID, e.DefineID, false)
	}
	fs.simConnect.SetNotificationGroupPriority(fs.fuelGroupID, simconnect.GROUP_PRIORITY_HIGHEST)

	simulationEvents := []*simEvent{
		{Name: "SimStart", DefineID: fs.simConnect.NewEventID()},
		{Name: "SimStop", DefineID: fs.simConnect.NewEventID()},
		{Name: "Pause", DefineID: fs.simConnect.NewEventID()},
		{Name: "PositionChanged", DefineID: fs.simConnect.NewEventID()},
		{Name: "FlightLoaded", DefineID: fs.simConnect.NewEventID()},
	}
	for _, event := range simulationEvents {
		fs.simEvents[event.Name] = event
		fs.simConnect.SubscribeToSystemEvent(event.DefineID, event.Name)
	}

	fs.radioCom1 = msfs2020Radio{
		Name:     "COM1",
		wholeInc: fs.simEvents["COM_RADIO_WHOLE_INC"],
		wholeDec: fs.simEvents["COM_RADIO_WHOLE_DEC"],
		fracInc:  fs.simEvents["COM_RADIO_FRACT_INC"],
		fracDec:  fs.simEvents["COM_RADIO_FRACT_DEC"],
		swap:     fs.simEvents["COM1_RADIO_SWAP"],
	}
	fs.radioCom2 = msfs2020Radio{
		Name:     "COM2",
		wholeInc: fs.simEvents["COM2_RADIO_WHOLE_INC"],
		wholeDec: fs.simEvents["COM2_RADIO_WHOLE_DEC"],
		fracInc:  fs.simEvents["COM2_RADIO_FRACT_INC"],
		fracDec:  fs.simEvents["COM2_RADIO_FRACT_DEC"],
		swap:     fs.simEvents["COM2_RADIO_SWAP"],
	}
	fs.radioComSelected = fs.radioCom1

	fs.radioNav1 = msfs2020Radio{
		Name:     "NAV1",
		wholeInc: fs.simEvents["NAV1_RADIO_WHOLE_INC"],
		wholeDec: fs.simEvents["NAV1_RADIO_WHOLE_DEC"],
		fracInc:  fs.simEvents["NAV1_RADIO_FRACT_INC"],
		fracDec:  fs.simEvents["NAV1_RADIO_FRACT_DEC"],
		swap:     fs.simEvents["NAV1_RADIO_SWAP"],
	}
	fs.radioNav2 = msfs2020Radio{
		Name:     "NAV2",
		wholeInc: fs.simEvents["NAV2_RADIO_WHOLE_INC"],
		wholeDec: fs.simEvents["NAV2_RADIO_WHOLE_DEC"],
		fracInc:  fs.simEvents["NAV2_RADIO_FRACT_INC"],
		fracDec:  fs.simEvents["NAV2_RADIO_FRACT_DEC"],
		swap:     fs.simEvents["NAV2_RADIO_SWAP"],
	}
	fs.radioNavSelected = fs.radioNav1

	return nil
}

func (s *FS2020) SetComRadio(name string) {
	// G1000 hack to set the active com on the G1000 as there is no event/var to show the selected com
	switch name {
	case "COM1":
		s.radioComSelected = s.radioCom1
		// s.requestVarsByID(s.radioVarsID)
		// TODO: the panel arrow indicator is not working on the 182
		// s.TransmitClientEvent(s.simEvents["COM_RADIO"], 1)
		// s.TransmitClientEvent(s.simEvents["SELECT_1"], 1)
	case "COM2":
		s.radioComSelected = s.radioCom2
		// s.requestVarsByID(s.radioVarsID)
		// s.TransmitClientEvent(s.simEvents["COM_RADIO"], 1)
		// s.TransmitClientEvent(s.simEvents["SELECT_2"], 1)
	default:
		s.radioComSelected = s.radioCom1
	}
}

func (s *FS2020) SetNavRadio(name string) {
	// G1000 hack to set the active nav on the G1000 as there is no event/var to show the selected com
	switch name {
	case "NAV1":
		s.radioNavSelected = s.radioNav1
		// s.requestVarsByID(s.radioVarsID)
		// TODO: the panel arrow indicator is not working on the 182
		// s.TransmitClientEvent(s.simEvents["COM_RADIO"], 1)
		// s.TransmitClientEvent(s.simEvents["SELECT_1"], 1)
	case "NAV2":
		s.radioNavSelected = s.radioNav2
		// s.requestVarsByID(s.radioVarsID)
		// s.TransmitClientEvent(s.simEvents["COM_RADIO"], 1)
		// s.TransmitClientEvent(s.simEvents["SELECT_2"], 1)
	default:
		s.radioComSelected = s.radioCom1
	}
}

func (s *FS2020) getSimEventById(id uint32) *simEvent {
	for e := range s.simEvents {
		if s.simEvents[e].DefineID == id {
			return s.simEvents[e]
		}
	}
	return nil
}

func (s *FS2020) requestVarsForUserAircraf(id uint32, period uint32, flags uint32, interval uint32) {
	rid := s.simConnect.NewRequestID()
	if err := s.simConnect.RequestDataOnSimObject(rid, id, simconnect.OBJECT_ID_USER, period, flags, 0, interval, 0); err != nil {
		slog.Error("RequestDataOnSimObject error", "error", err)
	}
}

func (s *FS2020) transmitClientEvent(event *simEvent, value uint32) error {
	// slog.Debug("TransmitClientEvent called", "name", event.Name, "id", event.DefineID)
	err := s.simConnect.TransmitClientEvent(uint32(simconnect.OBJECT_ID_USER), uint32(event.DefineID), value, simconnect.GROUP_PRIORITY_HIGHEST, simconnect.EVENT_FLAG_GROUPID_IS_PRIORITY)
	if err != nil {
		err = errors.Join(ErrSimconnect, err)
		s.txErrorCount++
		slog.Error("TransmitClientEvent error", "error", err)
	}
	return err
}

func (s *FS2020) setClientData(id uint32, value uint32) error {
	buf := make([]byte, 4)
	binary.LittleEndian.PutUint32(buf, value)
	err := s.simConnect.SetDataOnSimObject(id, simconnect.OBJECT_ID_USER, 0, 1, 4, buf)
	if err != nil {
		err = errors.Join(ErrSimconnect, err)
		s.txErrorCount++
		slog.Error("SetDataOnSimObject error", "error", err)
	}
	return err
}

func (s *FS2020) ListenAndServe() error {

	s.requestVarsForUserAircraf(s.aircraftVarsID, simconnect.SIMOBJECT_PERIOD_SECOND, simconnect.DATA_REQUEST_FLAG_CHANGED, 0)
	s.requestVarsForUserAircraf(s.coreInstrumentsVarsId, simconnect.SIMOBJECT_PERIOD_VISUAL_FRAME, simconnect.DATA_REQUEST_FLAG_CHANGED, 4)
	s.requestVarsForUserAircraf(s.engineVarsID, simconnect.SIMOBJECT_PERIOD_VISUAL_FRAME, simconnect.DATA_REQUEST_FLAG_CHANGED, 4)
	s.requestVarsForUserAircraf(s.radioVarsID, simconnect.SIMOBJECT_PERIOD_VISUAL_FRAME, simconnect.DATA_REQUEST_FLAG_CHANGED, 8)
	s.requestVarsForUserAircraf(s.autopilotVarsID, simconnect.SIMOBJECT_PERIOD_VISUAL_FRAME, simconnect.DATA_REQUEST_FLAG_CHANGED, 8)
	s.requestVarsForUserAircraf(s.landingGearVarsID, simconnect.SIMOBJECT_PERIOD_VISUAL_FRAME, simconnect.DATA_REQUEST_FLAG_CHANGED, 8)
	s.requestVarsForUserAircraf(s.weatherVarsID, simconnect.SIMOBJECT_PERIOD_VISUAL_FRAME, simconnect.DATA_REQUEST_FLAG_CHANGED, 8)

	flpReqID := s.simConnect.NewRequestID()
	s.simConnect.RequestSystemState(flpReqID, "FlightLoaded")

	b := make([]byte, 1024*10)

	// loop forever processing messages from the server
	for {
		msg, err := s.simConnect.GetNextDispatch(b)
		if err != nil {
			if s.shutdown {
				return nil
			}
			slog.Error("GetNextDispatch error", "error", err)
			return err
		}
		if s.txErrorCount > 10 {
			slog.Error("too many simconnect errors, exiting")
			return errors.Join(ErrSimconnect, errors.New("too many tx errors"))
		}

		switch msg.Type() {
		case simconnect.RECV_OPEN:
			data := msg.ToRecvOpen()
			slog.Debug("recv_id_open from simconnect", "data", data)

		case simconnect.RECV_QUIT:
			slog.Debug("Flight Simulator terminated")
			return ErrFlightSimulatorTerminated

		case simconnect.RECV_EXCEPTION:
			excp := msg.ToRecvException()
			slog.Error("GetNextDispatch exception", "exception", excp)

		case simconnect.RECV_EVENT:
			s.processEvent(msg)

		case simconnect.RECV_SIMOBJECT_DATA_BYTYPE:
			s.processData(msg)

		case simconnect.RECV_SIMOBJECT_DATA:
			s.processData(msg)

		case simconnect.RECV_SYSTEM_STATE:
			// at the moment we only request the flight plan
			// the first time we start
			_, data := msg.ToRecvEvent()
			s.flightPlan = simconnect.ToString(data)
			slog.Debug("Flight loaded", "name", s.flightPlan)

		case simconnect.RECV_EVENT_FILENAME:
			// this occurs when the flight plan changes after initial start
			_, data := msg.ToRecvEvent()
			s.flightPlan = simconnect.ToString(data)
			slog.Debug("Flight loaded", "name", s.flightPlan)

		default:
			slog.Error("GetNextDispatch unexpected msg", "msg", msg.Type(), "msg", msg)
		}
	}

}

func (s *FS2020) processEvent(msg simconnect.Message) error {
	evt, _ := msg.ToRecvEvent()

	e := s.getSimEventById(evt.EventID)
	if e == nil {
		slog.Error("received unknown event", "id", evt.EventID, "data", evt.Data, "group", evt.GroupID)
		return nil
	}

	switch evt.GroupID {
	case s.autopilotGroupID:
		slog.Debug("received autopilot event", "name", e.Name, "data", evt.Data, "group", evt.GroupID)
		return nil

	case s.fuelGroupID:
		slog.Debug("received fuel event", "name", e.Name, "data", evt.Data, "group", evt.GroupID)
		return nil

	case s.radioGroupID:
		slog.Debug("received radio event", "name", e.Name, "data", evt.Data, "group", evt.GroupID)
		return nil

	case s.flightControlGroupID:
		slog.Debug("received flight control event", "name", e.Name, "data", evt.Data, "group", evt.GroupID)
		return nil

	case s.lightsGroupID:
		slog.Debug("received lights event", "name", e.Name, "data", evt.Data, "group", evt.GroupID)
		return nil

	case s.miscGroupID:
		slog.Debug("received misc event", "name", e.Name, "data", evt.Data, "group", evt.GroupID)
		return nil
	}

	switch e.Name {
	case "SimStart":
		slog.Debug("Flight started")
		s.running = true
		s.flight.OriginLatitude = 0
		s.flight.OriginLongitude = 0

	case "SimStop":
		slog.Debug("Flight stopped")
		s.running = false

	case "Pause":
		if evt.Data == 1 {
			slog.Debug("Flight paused")
			s.paused = true
		} else {
			slog.Debug("Flight unpaused")
			s.running = true
			s.paused = false
		}

	default:
		slog.Error("received unexpected event", "name", e.Name, "data", evt.Data, "group", evt.GroupID)
	}
	return nil
}

func (s *FS2020) processData(msg simconnect.Message) error {
	obj, data := msg.ToRecvSimObjectData()

	switch obj.DefineID {
	case s.coreInstrumentsVarsId:
		previous := s.coreInstruments
		s.coreInstruments = s.varsToCoreInstruments(data)

		// ignore updates if the aircraft is not flying
		if s.IsFlying() && previous != s.coreInstruments {
			// slog.Debug("updated core instruments", "instruments", s.coreInstruments)
			s.notification.notify("CORE_INSTRUMENTS")
		}

	case s.engineVarsID:
		previous := s.aircraftEngines
		s.aircraftEngines = s.varsToEngines(data)
		if previous != s.aircraftEngines {
			s.notification.notify("ENGINES")
		}

	case s.autopilotVarsID:
		previous := s.aircraftAutopilot
		s.aircraftAutopilot = s.varsToAutopilot(data)
		if previous != s.aircraftAutopilot {
			slog.Debug("updated autopilot", "autopilot", s.aircraftAutopilot)
			s.notification.notify("AUTOPILOT")
		}

	case s.aircraftVarsID:
		data := s.varsToAircraftDefinition(data) // override data
		previous := s.aircraft
		s.aircraft = data
		if previous != s.aircraft {
			slog.Debug("updated aircraft", "aircraft", s.aircraft)
			s.notification.notify("AIRCRAFT")
		}

	case s.landingGearVarsID:
		previous := s.aircraftLandingGear
		s.aircraftLandingGear = s.varsToLandingGear(data)
		if previous != s.aircraftLandingGear {
			slog.Debug("updated landing gear", "landinggear", s.aircraftLandingGear)
			s.notification.notify("LANDING_GEAR")
		}

	case s.radioVarsID:
		previous := s.aircraftRadio
		s.aircraftRadio = s.varsToRadio(data)
		s.aircraftRadio.ComName = s.radioComSelected.Name
		s.aircraftRadio.NavName = s.radioNavSelected.Name
		if previous != s.aircraftRadio {
			slog.Debug("updated radio", "radio", s.aircraftRadio)
			s.notification.notify("RADIO")
		}

	case s.weatherVarsID:
		previous := s.weather
		s.weather = s.varsToWeather(data)
		hw, xw := calculateCrosswindComponent(float64(s.weather.WindSpeed), float64(s.weather.WindDirection), s.coreInstruments.HeadingIndicator)
		s.weather.WindNorthSouthSpeed, s.weather.WindEastWestSpeed = int32(hw), int32(xw)
		if previous != s.weather {
			slog.Debug("updated weather", "weather", s.weather)
			s.notification.notify("WEATHER")
		}

	default:
		slog.Error("received unknown simvar", "msg", obj, "data", data)
	}

	return nil
}
