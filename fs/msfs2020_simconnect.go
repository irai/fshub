package fs

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"strconv"
	"time"

	"github.com/irai/fshub/simconnect"
)

var (
	ErrSimconnect                = fmt.Errorf("simconnect error")
	ErrFlightSimulatorTerminated = fmt.Errorf("flight simulator terminated")
)

type simVar struct {
	Name     string
	DataType simconnect.SimConnectDataType
	Unit     string
}

type simEvent struct {
	DefineID uint32
	Name     string
}

func toFloat64(b []byte) float64 {
	return math.Float64frombits(binary.LittleEndian.Uint64(b))
}

// Sim variables - A variables
// These are flight simulator variables and you can retrieve and (in some cases) set them using the SimConnect API.
// In contrast, L variables are custom to a specific addon and can only be retrieved/set via a wasm module.
//
// https://docs.flightsimulator.com/html/Additional_Information/Reverse_Polish_Notation.htm#EnvironmentVariables
//
// We group variables by category and use the same ID for each variable. This allows us to request all variables in a category
// with a single call to RequestDataOnSimOBjectType.
//
// see: https://docs.flightsimulator.com/html/Programming_Tools/SimVars/Simulation_Variables.htm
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
	{Name: "TITLE", Unit: "", DataType: simconnect.STRING256},
}

func MessageToAircraftDefinition(b []byte) AircraftDefinition {
	return AircraftDefinition{
		NumberofEngines:     int(binary.LittleEndian.Uint32(b[0 : 0+4])),
		EngineType:          int(binary.LittleEndian.Uint32(b[4 : 4+4])),
		CarbHeatAvailable:   binary.LittleEndian.Uint32(b[8:8+4]) == 1,
		NewFuelSystem:       binary.LittleEndian.Uint32(b[12:12+4]) == 1,
		AutopilotAvailable:  binary.LittleEndian.Uint32(b[16:16+4]) == 1,
		SpoilerAvailable:    binary.LittleEndian.Uint32(b[20:20+4]) == 1,
		NumberFlapPositions: int(binary.LittleEndian.Uint32(b[24 : 24+4])),
		VS0:                 int(binary.LittleEndian.Uint32(b[28 : 28+4])),
		VS1:                 int(binary.LittleEndian.Uint32(b[32 : 32+4])),
		Title:               cstringToString(b[36 : 36+256]),
	}
}

var landingGearVars = []*simVar{
	{Name: "GEAR POSITION:0", Unit: "number", DataType: simconnect.INT32}, // Center gear : 0
	{Name: "GEAR POSITION:1", Unit: "number", DataType: simconnect.INT32}, // Left gear : 1
	{Name: "GEAR POSITION:2", Unit: "number", DataType: simconnect.INT32}, // Right gear : 2
}

func MessageToLandingGear(b []byte) LandingGear {
	return LandingGear{
		Left:  int(binary.LittleEndian.Uint32(b[0:4])),
		Right: int(binary.LittleEndian.Uint32(b[4:8])),
		Nose:  int(binary.LittleEndian.Uint32(b[8:12])),
	}
}

var coreInstrumentsVars = []*simVar{
	{Name: "AIRSPEED INDICATED", Unit: Settings.AirspeedUnit, DataType: simconnect.FLOAT64},
	{Name: "INDICATED ALTITUDE", Unit: Settings.AltitudeUnit, DataType: simconnect.FLOAT64},
	{Name: "ATTITUDE INDICATOR PITCH DEGREES", Unit: "degrees", DataType: simconnect.FLOAT64},
	{Name: "HEADING INDICATOR", Unit: "degrees", DataType: simconnect.FLOAT64},
	{Name: "VERTICAL SPEED", Unit: Settings.VerticalSpeedUnit, DataType: simconnect.FLOAT64},
	{Name: "PLANE BANK DEGREES", Unit: "degrees", DataType: simconnect.FLOAT64},
	{Name: "PLANE LATITUDE", Unit: "degrees", DataType: simconnect.FLOAT64},
	{Name: "PLANE LONGITUDE", Unit: "degrees", DataType: simconnect.FLOAT64},
	{Name: "TURN COORDINATOR BALL", Unit: "Position 128", DataType: simconnect.FLOAT64},
	{Name: "TURN INDICATOR RATE", Unit: "Radians per second", DataType: simconnect.FLOAT64},
}

func MessageToCoreInstruments(b []byte) CoreInstruments {
	return CoreInstruments{
		IAS:               toFloat64(b[0 : 0+8]),
		IndicatedAltitute: toFloat64(b[8 : 8+8]),
		PitchDegrees:      toFloat64(b[16 : 16+8]),
		HeadingIndicator:  toFloat64(b[24 : 24+8]),
		VSI:               toFloat64(b[32 : 32+8]),
		RollDegrees:       toFloat64(b[40 : 40+8]),
		Latitude:          toFloat64(b[48 : 48+8]),
		Longitude:         toFloat64(b[56 : 56+8]),
		TurnCoordinator:   toFloat64(b[64 : 64+8]),
		TurnRate:          toFloat64(b[72 : 72+8]),
	}
}

// var otherInstrumentsVars = []*simVar{
// 	{Name: "PLANE ALTITUDE", Unit: Settings.AltitudeUnit, DataType: simconnect.FLOAT64},
// 	{Name: "PLANE ALT ABOVE GROUND", Unit: Settings.AltitudeUnit, DataType: simconnect.FLOAT64},
// 	{Name: "GROUND VELOCITY", Unit: Settings.AirspeedUnit, DataType: simconnect.FLOAT64},
// 	{Name: "PLANE HEADING DEGREES MAGNETIC", Unit: "degrees", DataType: simconnect.FLOAT64},
// 	{Name: "PLANE HEADING DEGREES TRUE", Unit: "degrees", DataType: simconnect.FLOAT64},
// 	{Name: "MAGNETIC COMPASS", Unit: "degrees", DataType: simconnect.FLOAT64},
// 	{Name: "PLANE HEADING DEGREES GYRO", Unit: "degrees", DataType: simconnect.FLOAT64},
// }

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
}

func MessageToAutopilot(b []byte) Autopilot {
	return Autopilot{
		Master:       binary.LittleEndian.Uint32(b[0:4]) == 1,
		AirspeedHold: binary.LittleEndian.Uint32(b[4:8]) == 1,
		AltitudeHold: binary.LittleEndian.Uint32(b[8:12]) == 1,
		AttitudeHold: binary.LittleEndian.Uint32(b[12:16]) == 1,
		HeadingHold:  binary.LittleEndian.Uint32(b[16:20]) == 1,
		VsHold:       binary.LittleEndian.Uint32(b[20:24]) == 1,
		NavHold:      binary.LittleEndian.Uint32(b[24:28]) == 1,
		HeadingLock:  binary.LittleEndian.Uint32(b[28:32]),
	}
}

var engine1Vars = []*simVar{
	{Name: "GENERAL ENG FUEL PUMP ON:1", Unit: "bool", DataType: simconnect.INT32},
	{Name: "GENERAL ENG ANTI ICE POSITION:1", Unit: "bool", DataType: simconnect.INT32},
	{Name: "GENERAL ENG FUEL VALVE:1", Unit: "bool", DataType: simconnect.INT32},
	{Name: "GENERAL ENG RPM:1", Unit: "rpm", DataType: simconnect.INT32},
}

func MessageToEngine(b []byte) (e Engine) {
	e.FuelPump = binary.LittleEndian.Uint32(b[0:4]) == 1
	e.AntiIce = binary.LittleEndian.Uint32(b[4:4+4]) == 1
	e.FuelValve = binary.LittleEndian.Uint32(b[8:8+4]) == 1
	e.RPM = binary.LittleEndian.Uint32(b[12 : 12+4])
	return e
}

var radioVars = []*simVar{
	{Name: "COM ACTIVE FREQUENCY:1", Unit: "Frequency BCD16", DataType: simconnect.INT32},
	{Name: "COM STANDBY FREQUENCY:1", Unit: "Frequency BCD16", DataType: simconnect.INT32},
	{Name: "COM ACTIVE FREQUENCY:2", Unit: "Frequency BCD16", DataType: simconnect.INT32},
	{Name: "COM STANDBY FREQUENCY:2", Unit: "Frequency BCD16", DataType: simconnect.INT32},
	// {Name: "COM ACTIVE FREQ IDENT:1", Unit: "string", DataType: simconnect.STRING256},
	// {Name: "COM ACTIVE FREQ TYPE:1", Unit: "string", DataType: simconnect.STRING256},
	// {Name: "COM STANDBY FREQ IDENT:1", Unit: "string", DataType: simconnect.STRING256},
	// {Name: "COM STANDBY FREQ TYPE:1", Unit: "string", DataType: simconnect.STRING256},
}

type Radio struct {
	Name            string
	Com1ActiveFreq  string
	Com1StandbyFreq string
	Com2ActiveFreq  string
	Com2StandbyFreq string
	// Com1ActiveFreqId    string
	// Com1ActiveFreqType  string
	// Com1StandbyFreqId   string
	// Com1StandbyFreqType string
}

func MessageToRadio(b []byte) (r Radio) {
	return Radio{
		// ActiveCom:
		Com1ActiveFreq:  bcd16ToString(b[0 : 0+4]),
		Com1StandbyFreq: bcd16ToString(b[4 : 4+4]),
		Com2ActiveFreq:  bcd16ToString(b[8 : 8+4]),
		Com2StandbyFreq: bcd16ToString(b[12 : 12+4]),
	}
}

// cstringToString converts a null terminated C string to a go string
func cstringToString(cstr []byte) string {
	b, _, _ := bytes.Cut(cstr, []byte{0x00})
	return string(b)
}

func bcd16ToString(bcd16 []byte) string {
	r := "1" +
		strconv.Itoa(int(bcd16[1]>>4)) +
		strconv.Itoa(int(bcd16[1]&0xf)) +
		"." +
		strconv.Itoa(int(bcd16[0]>>4)) +
		strconv.Itoa(int(bcd16[0]&0xf))
	return r
}

const (
	EngineTypePiston = iota
	EngineTypeJet
	EngineTypeNone
	EngineTypeHelo
	EngineTypeUnsupported
	EngineTypeTurboprop
)

type SimConnectHandler struct {
	simConnect            *simconnect.Handler
	txErrorCount          int
	shutdown              bool
	simEvents             map[string]*simEvent
	notificationGroup     uint32
	ActiveRadio           commRadio
	comm1Radio            commRadio
	comm2Radio            commRadio
	Running               bool
	Paused                bool
	notification          *Notification
	coreInstrumentsVarsId uint32
	aircraftVarsID        uint32
	landingGearVarsID     uint32
	autopilotVarsID       uint32
	engine1VarsID         uint32
	// engine2VarsID         uint32
	// engine3VarsID         uint32
	// engine4VarsID         uint32
	radioVarsID          uint32
	autopilotGroupID     uint32 // ap event group id
	radioGroupID         uint32 // radio event group id
	fuelGroupID          uint32 // fuel event group id
	flightControlGroupID uint32 // flight control event group id
	miscGroupID          uint32 // misc event group id
	aircraft             AircraftDefinition
	coreInstruments      CoreInstruments
	flight               Flight
	aircraftLandingGear  LandingGear
	aircraftAutopilot    Autopilot
	aircraftEngine1      Engine
	// aircraftEngine2       Engine
	// aircraftEngine3       Engine
	// aircraftEngine4       Engine
	aircraftRadio Radio
}

type commRadio struct {
	Name     string
	wholeInc *simEvent
	wholeDec *simEvent
	fracInc  *simEvent
	fracDec  *simEvent
	swap     *simEvent
}

func NewSimConnectHandler() (*SimConnectHandler, error) {
	var err error

	fs := &SimConnectHandler{simEvents: make(map[string]*simEvent)}
	if fs.simConnect, err = simconnect.Open("fshub", simconnect.DefaultAddr); err != nil {
		return nil, err
	}

	fs.coreInstrumentsVarsId = fs.simConnect.NewDefineID()
	for _, e := range coreInstrumentsVars {
		fs.simConnect.AddToDataDefinition(fs.coreInstrumentsVarsId, e.Name, e.Unit, e.DataType, 0, simconnect.UNUSED)
		slog.Info("added core instrument var: ", "packetID", fs.simConnect.GetLastSentPacketID(), "name", e.Name, "unit", e.Unit, "dataType", e.DataType)
	}

	fs.aircraftVarsID = fs.simConnect.NewDefineID()
	for _, e := range aircraftVars {
		fs.simConnect.AddToDataDefinition(fs.aircraftVarsID, e.Name, e.Unit, e.DataType, 0, simconnect.UNUSED)
	}

	fs.landingGearVarsID = fs.simConnect.NewDefineID()
	for _, e := range landingGearVars {
		fs.simConnect.AddToDataDefinition(fs.landingGearVarsID, e.Name, e.Unit, e.DataType, 0, simconnect.UNUSED)
	}

	fs.autopilotVarsID = fs.simConnect.NewDefineID()
	for _, e := range autopilotVars {
		fs.simConnect.AddToDataDefinition(fs.autopilotVarsID, e.Name, e.Unit, e.DataType, 0, simconnect.UNUSED)
	}

	fs.engine1VarsID = fs.simConnect.NewDefineID()
	for _, e := range engine1Vars {
		fs.simConnect.AddToDataDefinition(fs.engine1VarsID, e.Name, e.Unit, e.DataType, 0, simconnect.UNUSED)
	}

	fs.radioVarsID = fs.simConnect.NewDefineID()
	for _, e := range radioVars {
		fs.simConnect.AddToDataDefinition(fs.radioVarsID, e.Name, e.Unit, e.DataType, 0, simconnect.UNUSED)
	}

	// Events - K variables
	// These are events used to trigger actions within the simulator. They are not variables in the traditional sense.
	//
	// see: https://docs.flightsimulator.com/html/Programming_Tools/Event_IDs/Event_IDs.htm
	simEvents := make(map[string]*simEvent)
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

	events := []*simEvent{}
	events = append(events, lightEvents...)
	events = append(events, engineEvents...)

	fs.notificationGroup = fs.simConnect.NewDefineID()
	for _, e := range events {
		simEvents[e.Name] = e
		fs.simConnect.MapClientEventToSimEvent(e.DefineID, e.Name)
		fs.simConnect.AddClientEventToNotificationGroup(fs.notificationGroup, e.DefineID, false)
	}
	fs.simConnect.SetNotificationGroupPriority(fs.notificationGroup, simconnect.GROUP_PRIORITY_HIGHEST)

	instrumentEvents := []*simEvent{
		{Name: "HEADING_BUG_DEC", DefineID: fs.simConnect.NewEventID()},
		{Name: "HEADING_BUG_INC", DefineID: fs.simConnect.NewEventID()},
		{Name: "HEADING_BUG_SET", DefineID: fs.simConnect.NewEventID()},
		{Name: "PITOT_HEAT_ON", DefineID: fs.simConnect.NewEventID()},
		{Name: "PITOT_HEAT_OFF", DefineID: fs.simConnect.NewEventID()},
	}
	fs.miscGroupID = fs.simConnect.NewDefineID()
	for _, e := range instrumentEvents {
		simEvents[e.Name] = e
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
		simEvents[e.Name] = e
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
	}
	fs.autopilotGroupID = fs.simConnect.NewDefineID()
	for _, e := range apEvents {
		simEvents[e.Name] = e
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
	}
	fs.radioGroupID = fs.simConnect.NewDefineID()
	for _, e := range radioEvents {
		simEvents[e.Name] = e
		fs.simConnect.MapClientEventToSimEvent(e.DefineID, e.Name)
		fs.simConnect.AddClientEventToNotificationGroup(fs.radioGroupID, e.DefineID, false)
	}
	fs.simConnect.SetNotificationGroupPriority(fs.radioGroupID, simconnect.GROUP_PRIORITY_HIGHEST)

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
		simEvents[e.Name] = e
		fs.simConnect.MapClientEventToSimEvent(e.DefineID, e.Name)
		fs.simConnect.AddClientEventToNotificationGroup(fs.fuelGroupID, e.DefineID, false)
	}
	fs.simConnect.SetNotificationGroupPriority(fs.fuelGroupID, simconnect.GROUP_PRIORITY_HIGHEST)

	simulationEvents := []*simEvent{
		{Name: "SimStart", DefineID: fs.simConnect.NewEventID()},
		{Name: "SimStop", DefineID: fs.simConnect.NewEventID()},
		{Name: "Pause", DefineID: fs.simConnect.NewEventID()},
		{Name: "PositionChanged", DefineID: fs.simConnect.NewEventID()},
		// {Name: "1sec", DefineID: fs.simConnect.NewEventID()},
	}
	for _, event := range simulationEvents {
		simEvents[event.Name] = event
		fs.simConnect.SubscribeToSystemEvent(event.DefineID, event.Name)
	}
	fs.simEvents = simEvents
	fs.notification = NewNotification()

	fs.comm1Radio = commRadio{
		Name:     "COM1",
		wholeInc: simEvents["COM_RADIO_WHOLE_INC"],
		wholeDec: simEvents["COM_RADIO_WHOLE_DEC"],
		fracInc:  simEvents["COM_RADIO_FRACT_INC"],
		fracDec:  simEvents["COM_RADIO_FRACT_DEC"],
		swap:     simEvents["COM1_RADIO_SWAP"],
	}
	fs.comm2Radio = commRadio{
		Name:     "COM2",
		wholeInc: simEvents["COM2_RADIO_WHOLE_INC"],
		wholeDec: simEvents["COM2_RADIO_WHOLE_DEC"],
		fracInc:  simEvents["COM2_RADIO_FRACT_INC"],
		fracDec:  simEvents["COM2_RADIO_FRACT_DEC"],
		swap:     simEvents["COM2_RADIO_SWAP"],
	}
	fs.ActiveRadio = fs.comm1Radio

	return fs, nil
}

func (s *SimConnectHandler) Close() error {
	s.shutdown = true
	time.Sleep(500 * time.Millisecond)
	return s.simConnect.Close()
}

func (s *SimConnectHandler) SetCommRadio(name string) {
	// hack to set the active com on the G1000 as there is no event/var to show the active com
	switch name {
	case "COM1":
		s.ActiveRadio = s.comm1Radio
		s.requestVarsByID(s.radioVarsID)
		// TODO: the panel arrow indicator is not working on the 182
		// s.TransmitClientEvent(s.simEvents["COM_RADIO"], 1)
		// s.TransmitClientEvent(s.simEvents["SELECT_1"], 1)
	case "COM2":
		s.ActiveRadio = s.comm2Radio
		s.requestVarsByID(s.radioVarsID)
		// s.TransmitClientEvent(s.simEvents["COM_RADIO"], 1)
		// s.TransmitClientEvent(s.simEvents["SELECT_2"], 1)
	default:
		s.ActiveRadio = s.comm1Radio
	}
}

func (s *SimConnectHandler) getSimEventById(id uint32) *simEvent {
	for e := range s.simEvents {
		if s.simEvents[e].DefineID == id {
			return s.simEvents[e]
		}
	}
	return nil
}

func (s *SimConnectHandler) requestVarsByID(id uint32) {
	rid := s.simConnect.NewRequestID()
	s.simConnect.RequestDataOnSimObjectType(rid, id, 0, simconnect.SIMCONNECT_SIMOBJECT_TYPE_USER)
}

func (s *SimConnectHandler) TransmitClientEvent(event *simEvent, value uint32) error {
	slog.Debug("TransmitClientEvent called", "name", event.Name, "id", event.DefineID)
	err := s.simConnect.TransmitClientEvent(uint32(simconnect.OBJECT_ID_USER), uint32(event.DefineID), value, simconnect.GROUP_PRIORITY_HIGHEST, simconnect.EVENT_FLAG_GROUPID_IS_PRIORITY)
	if err != nil {
		err = errors.Join(ErrSimconnect, err)
		s.txErrorCount++
	}
	return err
}

func (s *SimConnectHandler) GetNextDispatch() error {
	b := make([]byte, 1024*10)
	msg, err := s.simConnect.GetNextDispatch(b)
	if err != nil {
		return err
	}

	switch msg.Type() {
	case simconnect.RECV_ID_OPEN:
		slog.Info("Connected to Flight Simulator")

	case simconnect.RECV_ID_QUIT:
		slog.Info("Flight Simulator terminated")
		return ErrFlightSimulatorTerminated

	case simconnect.RECV_ID_EXCEPTION:
		excp := simconnect.MessageToRecvException(msg)
		slog.Error("GetNextDispatch exception", "exception", excp)

	case simconnect.RECV_ID_SYSTEM_STATE:
		// state := (*SIMCONNECT_RECV_SYSTEM_STATE)(pData)
		// handleStateEvent(state)
		slog.Info("received system state")

	case simconnect.RECV_ID_EVENT:
		evt, _ := simconnect.MessageToRecvEvent(msg)

		switch evt.GroupID {
		case s.autopilotGroupID:
			slog.Debug("received autopilot event", "id", evt.EventID, "data", evt.Data, "group", evt.GroupID)
			s.requestVarsByID(s.autopilotVarsID)
			return nil

		case s.fuelGroupID:
			slog.Debug("received fuel event", "id", evt.EventID, "data", evt.Data, "group", evt.GroupID)
			s.requestVarsByID(s.engine1VarsID)
			return nil

		case s.radioGroupID:
			slog.Debug("received radio event", "id", evt.EventID, "data", evt.Data, "group", evt.GroupID)
			s.requestVarsByID(s.radioVarsID)
			return nil

		case s.flightControlGroupID:
			slog.Debug("received flight control event", "id", evt.EventID, "data", evt.Data, "group", evt.GroupID)
			return nil

		case s.miscGroupID:
			slog.Debug("received misc event", "id", evt.EventID, "data", evt.Data, "group", evt.GroupID)
			s.requestVarsByID(s.autopilotVarsID) // to get heading bug changes
			return nil

		}

		e := s.getSimEventById(evt.EventID)
		if e == nil {
			slog.Error("received unknown event", "id", evt.EventID, "data", evt.Data, "group", evt.GroupID)
			return nil
		}
		switch e.Name {
		case "SimStart":
			slog.Info("Flight started")
			s.requestVarsByID(s.aircraftVarsID)
			s.requestVarsByID(s.landingGearVarsID)
			s.requestVarsByID(s.autopilotVarsID)
			s.Running = true
			s.flight.OriginLatitude = 0
			s.flight.OriginLongitude = 0

		case "SimStop":
			slog.Info("Flight stopped")
			s.Running = false

		case "Pause":
			s.requestVarsByID(s.aircraftVarsID)
			s.requestVarsByID(s.landingGearVarsID)
			s.requestVarsByID(s.autopilotVarsID)
			if evt.Data == 1 {
				slog.Info("Flight paused")
				s.Paused = true
			} else {
				slog.Info("Flight unpaused")
				s.Running = true
				s.Paused = false
			}
		case "GEAR_SET":
			s.requestVarsByID(s.landingGearVarsID)
			slog.Info("gear event", "name", e.Name, "data", evt.Data, "group", evt.GroupID)

		default:
			slog.Info("received event", "name", e.Name, "data", evt.Data, "group", evt.GroupID)
		}

	case simconnect.RECV_ID_SIMOBJECT_DATA_BYTYPE:
		msg, data := simconnect.MessageToRecvSimObjectData(msg)

		switch msg.DefineID {
		case s.coreInstrumentsVarsId:
			data := MessageToCoreInstruments(data) // override data
			previous := s.coreInstruments
			s.coreInstruments = data
			// slog.Info("temp got core instruments", "core", s.coreInstruments, "previous", previous)
			// s.coreInstruments.IAS = truncateFloat(data.IAS)
			// s.coreInstruments.IndicatedAltitute = truncateFloat(data.IndicatedAltitute)
			// s.coreInstruments.PitchDegrees = truncateFloat(data.PitchDegrees)
			// s.coreInstruments.HeadingIndicator = truncateFloat(data.HeadingIndicator)
			// s.coreInstruments.VSI = truncateFloat(data.VSI)
			// s.coreInstruments.RollDegrees = truncateFloat(data.RollDegrees)
			// s.coreInstruments.Latitude = data.Latitude
			// s.coreInstruments.Longitude = data.Longitude
			// s.coreInstruments.TurnCoordinator = truncateFloat(data.TurnCoordinator)
			// s.coreInstruments.TurnRate = truncateFloat(data.TurnRate)
			if previous != s.coreInstruments {
				s.notification.notify("CORE_INSTRUMENTS")
			}

		case s.engine1VarsID:
			data := MessageToEngine(data) // override data
			previous := s.aircraftEngine1
			s.aircraftEngine1 = data
			if previous != s.aircraftEngine1 {
				s.notification.notify("ENGINE1")
			}

		case s.autopilotVarsID:
			data := MessageToAutopilot(data) //override data
			previous := s.aircraftAutopilot
			s.aircraftAutopilot = data
			if previous != s.aircraftAutopilot {
				slog.Info("updated autopilot", "autopilot", s.aircraftAutopilot)
				s.notification.notify("AUTOPILOT")
			}

		case s.aircraftVarsID:
			data := MessageToAircraftDefinition(data) // override data
			previous := s.aircraft
			s.aircraft = data
			if previous != s.aircraft {
				slog.Info("updated aircraft", "aircraft", s.aircraft)
				s.notification.notify("AIRCRAFT")
			}

		case s.landingGearVarsID:
			data := MessageToLandingGear(data) // override data
			previous := s.aircraftLandingGear
			s.aircraftLandingGear = data
			// s.aircraftLandingGear.Nose = int(data.nose)
			// s.aircraftLandingGear.Left = int(data.left)
			// s.aircraftLandingGear.Right = int(data.right)
			if previous != s.aircraftLandingGear {
				slog.Debug("updated landing gear", "landinggear", s.aircraftLandingGear)
				s.notification.notify("LANDING_GEAR")
			}

		case s.radioVarsID:
			data := MessageToRadio(data) // override data
			// slog.Debug("received radio update", "buffer", fmt.Sprintf("% x ", data.ActiveFreqId[:]))
			previous := s.aircraftRadio
			// s.aircraftRadio.Com1ActiveFreq = bcd16ToString(data.Com1ActiveFreq[:])
			// s.aircraftRadio.Com1StandbyFreq = bcd16ToString(data.Com1StandbyFreq[:])
			// s.aircraftRadio.Com2ActiveFreq = bcd16ToString(data.Com2ActiveFreq[:])
			// s.aircraftRadio.Com2StandbyFreq = bcd16ToString(data.Com2StandbyFreq[:])
			s.aircraftRadio = data
			s.aircraftRadio.Name = s.ActiveRadio.Name

			// n := 0
			// s.aircraftRadio.Com1ActiveFreqId = cstringToString(data.ActiveFreqId[n:])
			// n += len(s.aircraftRadio.Com1ActiveFreqId) + 1
			// s.aircraftRadio.Com1ActiveFreqType = cstringToString(data.ActiveFreqId[n:])
			// n += len(s.aircraftRadio.Com1ActiveFreqType) + 1
			// s.aircraftRadio.Com1StandbyFreqId = cstringToString(data.ActiveFreqId[n:])
			// n += len(s.aircraftRadio.Com1StandbyFreqId) + 1
			// s.aircraftRadio.Com1StandbyFreqType = cstringToString(data.ActiveFreqId[n:])

			if previous != s.aircraftRadio {
				slog.Debug("updated radio", "radio", s.aircraftRadio)
				s.notification.notify("RADIO")
			}

		default:
			slog.Error("received unknown simvar", "msg", msg, "data", data)
		}

		return nil
	default:
		slog.Error("GetNextDispatch unexpected msg", "msg", msg)
	}
	return nil
}

func (s *SimConnectHandler) requester() {
	milli100Ticker := time.NewTicker(time.Millisecond * 100)
	defer milli100Ticker.Stop()
	oneSecTicker := time.NewTicker(time.Second)
	defer oneSecTicker.Stop()
	sixSecTicker := time.NewTicker(time.Second * 6)
	defer sixSecTicker.Stop()

	s.requestVarsByID(s.aircraftVarsID)
	s.requestVarsByID(s.autopilotVarsID)
	s.requestVarsByID(s.radioVarsID)

	for {
		if s.shutdown {
			return
		}
		select {
		case <-milli100Ticker.C:
			s.requestVarsByID(s.coreInstrumentsVarsId)
			s.requestVarsByID(s.engine1VarsID)

		case <-oneSecTicker.C:
			s.requestVarsByID(s.landingGearVarsID)

		case <-sixSecTicker.C:
			s.requestVarsByID(s.radioVarsID)
			s.requestVarsByID(s.autopilotVarsID)
		}

	}
}

func (s *SimConnectHandler) ListenAndServe() error {

	go s.requester()

	// loop forever processing messages from the server
	for {
		err := s.GetNextDispatch()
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
	}

}
