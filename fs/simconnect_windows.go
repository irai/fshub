package fs

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"time"

	"github.com/grumpypixel/msfs2020-simconnect-go/simconnect"
)

var (
	ErrSimconnect                = fmt.Errorf("simconnect error")
	ErrQueueIsEmpty              = fmt.Errorf("queue is empty")
	ErrFlightSimulatorTerminated = fmt.Errorf("flight simulator terminated")
)

type simVar struct {
	Name     string
	DataType simconnect.DWord
	Unit     string
	Value    float64
}

type simEvent struct {
	DefineID simconnect.DWord
	Name     string
}

func truncateFloat(f float64) float64 {
	return float64(int(f*100)) / 100
}

// Sim variables - A variables
// These are flight simulator variables and you can retrieve and (in some cases) set them using the SimConnect API.
// In contrast, L variables are custom to a specific addon and can only be retrieved/set via a wasm module.
//
// see: https://docs.flightsimulator.com/html/Programming_Tools/SimVars/Simulation_Variables.htm
var aircraftVars = []*simVar{
	{Name: "NUMBER OF ENGINES", Unit: "number", DataType: simconnect.DataTypeFloat64},
	{Name: "ENGINE TYPE", Unit: "number", DataType: simconnect.DataTypeFloat64},
	{Name: "CARB HEAT AVAILABLE", Unit: "bool", DataType: simconnect.DataTypeFloat64},
	{Name: "NEW FUEL SYSTEM", Unit: "bool", DataType: simconnect.DataTypeFloat64},
	{Name: "AUTOPILOT AVAILABLE", Unit: "bool", DataType: simconnect.DataTypeFloat64}, // Right gear : 2
	{Name: "SPOILER AVAILABLE", Unit: "bool", DataType: simconnect.DataTypeFloat64},
	{Name: "FLAPS NUM HANDLE POSITIONS", Unit: "", DataType: simconnect.DataTypeFloat64},
	{Name: "TITLE", Unit: "", DataType: simconnect.DataTypeString256},
}

type simObjectAircraft struct {
	simconnect.RecvSimObjectDataByType
	NumberOfEngines     float64
	EngineType          float64
	CarbHeatAvailable   float64
	NewFuelSystem       float64
	AutopilotAvailable  float64
	SpoilerAvailable    float64
	NumberFlapPositions float64
	Title               [256]byte
}

var landingGearVars = []*simVar{
	{Name: "GEAR POSITION:0", Unit: "number", DataType: simconnect.DataTypeFloat64}, // Center gear : 0
	{Name: "GEAR POSITION:1", Unit: "number", DataType: simconnect.DataTypeFloat64}, // Left gear : 1
	{Name: "GEAR POSITION:2", Unit: "number", DataType: simconnect.DataTypeFloat64}, // Right gear : 2
}

type simObjectLandingGear struct {
	simconnect.RecvSimObjectDataByType
	nose  float64
	left  float64
	right float64
}

var coreInstrumentsVars = []*simVar{
	{Name: "AIRSPEED INDICATED", Unit: Settings.AirspeedUnit, DataType: simconnect.DataTypeFloat64},
	{Name: "INDICATED ALTITUDE", Unit: Settings.AltitudeUnit, DataType: simconnect.DataTypeFloat64},
	{Name: "ATTITUDE INDICATOR PITCH DEGREES", Unit: "degrees", DataType: simconnect.DataTypeFloat64},
	{Name: "HEADING INDICATOR", Unit: "degrees", DataType: simconnect.DataTypeFloat64},
	{Name: "VERTICAL SPEED", Unit: Settings.VerticalSpeedUnit, DataType: simconnect.DataTypeFloat64},
	{Name: "PLANE BANK DEGREES", Unit: "degrees", DataType: simconnect.DataTypeFloat64},
	{Name: "PLANE LATITUDE", Unit: "degrees", DataType: simconnect.DataTypeFloat64},
	{Name: "PLANE LONGITUDE", Unit: "degrees", DataType: simconnect.DataTypeFloat64},
	{Name: "TURN COORDINATOR BALL", Unit: "Position 128", DataType: simconnect.DataTypeFloat64},
	{Name: "TURN INDICATOR RATE", Unit: "Radians per second", DataType: simconnect.DataTypeFloat64},
}

type simObjectCoreInstruments struct {
	simconnect.RecvSimObjectDataByType
	CoreInstruments
}

var otherInstrumentsVars = []*simVar{
	{Name: "PLANE ALTITUDE", Unit: Settings.AltitudeUnit, DataType: simconnect.DataTypeFloat64},
	{Name: "PLANE ALT ABOVE GROUND", Unit: Settings.AltitudeUnit, DataType: simconnect.DataTypeFloat64},
	{Name: "GROUND VELOCITY", Unit: Settings.AirspeedUnit, DataType: simconnect.DataTypeFloat64},
	{Name: "PLANE HEADING DEGREES MAGNETIC", Unit: "degrees", DataType: simconnect.DataTypeFloat64},
	{Name: "PLANE HEADING DEGREES TRUE", Unit: "degrees", DataType: simconnect.DataTypeFloat64},
	{Name: "MAGNETIC COMPASS", Unit: "degrees", DataType: simconnect.DataTypeFloat64},
	{Name: "PLANE HEADING DEGREES GYRO", Unit: "degrees", DataType: simconnect.DataTypeFloat64},
}

var autopilotVars = []*simVar{
	{Name: "AUTOPILOT MASTER", Unit: "bool", DataType: simconnect.DataTypeFloat64},        // Right gear : 2
	{Name: "AUTOPILOT AIRSPEED HOLD", Unit: "bool", DataType: simconnect.DataTypeFloat64}, // Center gear : 0
	{Name: "AUTOPILOT ALTITUDE LOCK", Unit: "bool", DataType: simconnect.DataTypeFloat64}, // Left gear : 1
	{Name: "AUTOPILOT ATTITUDE HOLD", Unit: "bool", DataType: simconnect.DataTypeFloat64}, // Right gear : 2
	{Name: "AUTOPILOT HEADING LOCK", Unit: "bool", DataType: simconnect.DataTypeFloat64},  // Right gear : 2
	{Name: "AUTOPILOT VERTICAL HOLD", Unit: "bool", DataType: simconnect.DataTypeFloat64}, // Right gear : 2
	{Name: "AUTOPILOT NAV1 LOCK", Unit: "bool", DataType: simconnect.DataTypeFloat64},     // Right gear : 2
}

type simObjectAutopilot struct {
	simconnect.RecvSimObjectDataByType
	Master       float64
	AirspeedHold float64
	AltitudeHold float64
	AttitudeHold float64
	HeadingHold  float64
	VsHold       float64
	NavHold      float64
}

var engine1Vars = []*simVar{
	{Name: "GENERAL ENG FUEL PUMP ON:1", Unit: "bool", DataType: simconnect.DataTypeFloat64},
	{Name: "GENERAL ENG ANTI ICE POSITION:1", Unit: "bool", DataType: simconnect.DataTypeFloat64},
	{Name: "GENERAL ENG FUEL VALVE:1", Unit: "bool", DataType: simconnect.DataTypeFloat64},
	{Name: "GENERAL ENG RPM:1", Unit: "rpm", DataType: simconnect.DataTypeFloat64},
	// {Name: "PROP RPM:1", Unit: "rpm", DataType: simconnect.DataTypeFloat64},
}

type simObjectEngine struct {
	simconnect.RecvSimObjectDataByType
	fuelPump  float64
	antiIce   float64
	fuelValve float64
	rpm       float64
}
type Engine struct {
	FuelPump  bool
	AntiIce   bool
	FuelValve bool
	RPM       int
}

var radioVars = []*simVar{
	{Name: "COM ACTIVE FREQUENCY:1", Unit: "Frequency BCD16", DataType: simconnect.DataTypeInt32},
	{Name: "COM STANDBY FREQUENCY:1", Unit: "Frequency BCD16", DataType: simconnect.DataTypeInt32},
	{Name: "COM ACTIVE FREQUENCY:2", Unit: "Frequency BCD16", DataType: simconnect.DataTypeInt32},
	{Name: "COM STANDBY FREQUENCY:2", Unit: "Frequency BCD16", DataType: simconnect.DataTypeInt32},
	{Name: "COM ACTIVE FREQ IDENT:1", Unit: "string", DataType: simconnect.DataTypeString256},
	{Name: "COM ACTIVE FREQ TYPE:1", Unit: "string", DataType: simconnect.DataTypeString256},
	{Name: "COM STANDBY FREQ IDENT:1", Unit: "string", DataType: simconnect.DataTypeString256},
	{Name: "COM STANDBY FREQ TYPE:1", Unit: "string", DataType: simconnect.DataTypeString256},
}

type simObjectRadio struct {
	simconnect.RecvSimObjectDataByType
	Com1ActiveFreq  [4]byte
	Com1StandbyFreq [4]byte
	Com2ActiveFreq  [4]byte
	Com2StandbyFreq [4]byte
	ActiveFreqId    [256]byte
	// ActiveFreqType  [256]byte
	// StandbyFreqId   [256]byte
	// StandbyFreqType [256]byte
}

type Radio struct {
	ActiveCom       string
	Com1ActiveFreq  string
	Com1StandbyFreq string
	Com2ActiveFreq  string
	Com2StandbyFreq string
	// Com1ActiveFreqId    string
	// Com1ActiveFreqType  string
	// Com1StandbyFreqId   string
	// Com1StandbyFreqType string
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
	simConnect            *simconnect.SimConnect
	simconnectErrorCount  int
	shutdown              bool
	simEvents             map[string]*simEvent
	notificationGroup     simconnect.DWord
	ActiveRadio           commRadio
	comm1Radio            commRadio
	comm2Radio            commRadio
	Running               bool
	Paused                bool
	notification          *Notification
	coreInstrumentsVarsId simconnect.DWord
	aircraftVarsID        simconnect.DWord
	landingGearVarsID     simconnect.DWord
	autopilotVarsID       simconnect.DWord
	engine1VarsID         simconnect.DWord
	engine2VarsID         simconnect.DWord
	engine3VarsID         simconnect.DWord
	engine4VarsID         simconnect.DWord
	radioVarsID           simconnect.DWord
	autopilotGroupID      simconnect.DWord // ap event group id
	radioGroupID          simconnect.DWord // radio event group id
	fuelGroupID           simconnect.DWord // fuel event group id
	flightControlGroupID  simconnect.DWord // flight control event group id
	aircraft              AircraftDefinition
	coreInstruments       CoreInstruments
	flight                Flight
	aircraftLandingGear   LandingGear
	aircraftAutopilot     Autopilot
	aircraftEngine1       Engine
	aircraftEngine2       Engine
	aircraftEngine3       Engine
	aircraftEngine4       Engine
	aircraftRadio         Radio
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
	additionalSearchPath := ""
	args := os.Args
	if len(args) > 1 {
		additionalSearchPath = args[1]
		fmt.Println("searchpath", additionalSearchPath)
	}

	if err := simconnect.Initialize(additionalSearchPath); err != nil {
		return nil, err
	}

	simConnect := simconnect.NewSimConnect()
	if err := simConnect.Open("fshub"); err != nil {
		return nil, err
	}

	fs := &SimConnectHandler{simEvents: make(map[string]*simEvent)}
	fs.simConnect = simConnect

	fs.coreInstrumentsVarsId = simconnect.NewDefineID()
	for _, e := range coreInstrumentsVars {
		simConnect.AddToDataDefinition(fs.coreInstrumentsVarsId, e.Name, e.Unit, e.DataType)
	}

	fs.aircraftVarsID = simconnect.NewDefineID()
	for _, e := range aircraftVars {
		simConnect.AddToDataDefinition(fs.aircraftVarsID, e.Name, e.Unit, e.DataType)
	}

	fs.landingGearVarsID = simconnect.NewDefineID()
	for _, e := range landingGearVars {
		simConnect.AddToDataDefinition(fs.landingGearVarsID, e.Name, e.Unit, e.DataType)
	}

	fs.autopilotVarsID = simconnect.NewDefineID()
	for _, e := range autopilotVars {
		simConnect.AddToDataDefinition(fs.autopilotVarsID, e.Name, e.Unit, e.DataType)
	}

	fs.engine1VarsID = simconnect.NewDefineID()
	for _, e := range engine1Vars {
		simConnect.AddToDataDefinition(fs.engine1VarsID, e.Name, e.Unit, e.DataType)
	}

	fs.radioVarsID = simconnect.NewDefineID()
	for _, e := range radioVars {
		simConnect.AddToDataDefinition(fs.radioVarsID, e.Name, e.Unit, e.DataType)
	}

	// Events - K variables
	// These are events used to trigger actions within the simulator. They are not variables in the traditional sense.
	//
	// see: https://docs.flightsimulator.com/html/Programming_Tools/Event_IDs/Event_IDs.htm
	simEvents := make(map[string]*simEvent)
	lightEvents := []*simEvent{
		{Name: "LANDING_LIGHTS_ON", DefineID: simconnect.NewEventID()},
		{Name: "LANDING_LIGHTS_OFF", DefineID: simconnect.NewEventID()},
		{Name: "BEACON_LIGHTS_ON", DefineID: simconnect.NewEventID()},
		{Name: "BEACON_LIGHTS_OFF", DefineID: simconnect.NewEventID()},
		{Name: "NAV_LIGHTS_ON", DefineID: simconnect.NewEventID()},
		{Name: "NAV_LIGHTS_OFF", DefineID: simconnect.NewEventID()},
		{Name: "STROBES_ON", DefineID: simconnect.NewEventID()},
		{Name: "STROBES_OFF", DefineID: simconnect.NewEventID()},
		{Name: "TAXI_LIGHTS_ON", DefineID: simconnect.NewEventID()},
		{Name: "TAXI_LIGHTS_OFF", DefineID: simconnect.NewEventID()},
	}
	engineEvents := []*simEvent{
		{Name: "MIXTURE_SET", DefineID: simconnect.NewEventID()},
		{Name: "THROTTLE_SET", DefineID: simconnect.NewEventID()}, // original event that accept negative value for reverse thrust
		// {Name: "AXIS_THROTTLE_SET", DefineID: simconnect.NewEventID()},     // not sure when to use this. it does not work with tbm930
		{Name: "PROP_PITCH_SET", DefineID: simconnect.NewEventID()},
		{Name: "ANTI_ICE_ON", DefineID: simconnect.NewEventID()},
		{Name: "ANTI_ICE_OFF", DefineID: simconnect.NewEventID()},
		{Name: "ANTI_ICE_SET", DefineID: simconnect.NewEventID()},
	}
	instrumentEvents := []*simEvent{
		{Name: "HEADING_BUG_DEC", DefineID: simconnect.NewEventID()},
		{Name: "HEADING_BUG_INC", DefineID: simconnect.NewEventID()},
		{Name: "HEADING_BUG_SET", DefineID: simconnect.NewEventID()},
		{Name: "PITOT_HEAT_ON", DefineID: simconnect.NewEventID()},
		{Name: "PITOT_HEAT_OFF", DefineID: simconnect.NewEventID()},
	}

	events := []*simEvent{}
	events = append(events, lightEvents...)
	events = append(events, engineEvents...)
	events = append(events, instrumentEvents...)

	fs.notificationGroup = simconnect.NewDefineID()
	for _, e := range events {
		simEvents[e.Name] = e
		simConnect.MapClientEventToSimEvent(e.DefineID, e.Name)
		simConnect.AddClientEventToNotificationGroup(fs.notificationGroup, e.DefineID, false)
	}
	simConnect.SetNotificationGroupPriority(fs.notificationGroup, simconnect.GroupPriorityHighest)

	flightControlEvents := []*simEvent{
		{Name: "ELEV_TRIM_DN", DefineID: simconnect.NewEventID()},
		{Name: "ELEV_TRIM_UP", DefineID: simconnect.NewEventID()},
		{Name: "FLAPS_SET", DefineID: simconnect.NewEventID()},
		{Name: "FLAPS_DOWN", DefineID: simconnect.NewEventID()},
		{Name: "FLAPS_UP", DefineID: simconnect.NewEventID()},
		{Name: "SPOILERS_SET", DefineID: simconnect.NewEventID()},
		{Name: "GEAR_DOWN", DefineID: simconnect.NewEventID()},
		{Name: "GEAR_UP", DefineID: simconnect.NewEventID()},
		{Name: "GEAR_SET", DefineID: simconnect.NewEventID()},
		{Name: "PARKING_BRAKE_SET", DefineID: simconnect.NewEventID()},
	}
	fs.flightControlGroupID = simconnect.NewDefineID()
	for _, e := range flightControlEvents {
		simEvents[e.Name] = e
		simConnect.MapClientEventToSimEvent(e.DefineID, e.Name)
		simConnect.AddClientEventToNotificationGroup(fs.flightControlGroupID, e.DefineID, false)
	}
	simConnect.SetNotificationGroupPriority(fs.flightControlGroupID, simconnect.GroupPriorityHighest)

	apEvents := []*simEvent{
		{Name: "AP_ALT_HOLD", DefineID: simconnect.NewEventID()},           // toggle
		{Name: "AP_HDG_HOLD", DefineID: simconnect.NewEventID()},           // toggle   - does not work on C172
		{Name: "AP_PANEL_HEADING_HOLD", DefineID: simconnect.NewEventID()}, // toggle   - works on C172
		{Name: "AP_MASTER", DefineID: simconnect.NewEventID()},             // toggle
		{Name: "TOGGLE_FLIGHT_DIRECTOR", DefineID: simconnect.NewEventID()},
		{Name: "AP_VS_HOLD", DefineID: simconnect.NewEventID()}, // toggle
		{Name: "AP_VS_VAR_DEC", DefineID: simconnect.NewEventID()},
		{Name: "AP_VS_VAR_INC", DefineID: simconnect.NewEventID()},
		{Name: "AP_NAV1_HOLD", DefineID: simconnect.NewEventID()}, // toggle
		{Name: "AP_APR_HOLD", DefineID: simconnect.NewEventID()},  // toggle
		{Name: "AP_ALT_VAR_DEC", DefineID: simconnect.NewEventID()},
		{Name: "AP_ALT_VAR_INC", DefineID: simconnect.NewEventID()},
	}
	fs.autopilotGroupID = simconnect.NewDefineID()
	for _, e := range apEvents {
		simEvents[e.Name] = e
		simConnect.MapClientEventToSimEvent(e.DefineID, e.Name)
		simConnect.AddClientEventToNotificationGroup(fs.autopilotGroupID, e.DefineID, false)
	}
	simConnect.SetNotificationGroupPriority(fs.autopilotGroupID, simconnect.GroupPriorityHighest)

	radioEvents := []*simEvent{
		// {Name: "COM_RADIO", DefineID: simconnect.NewEventID()},
		{Name: "COM_RADIO_FRACT_DEC", DefineID: simconnect.NewEventID()},
		{Name: "COM_RADIO_FRACT_INC", DefineID: simconnect.NewEventID()},
		{Name: "COM_RADIO_WHOLE_DEC", DefineID: simconnect.NewEventID()},
		{Name: "COM_RADIO_WHOLE_INC", DefineID: simconnect.NewEventID()},
		{Name: "COM1_RADIO_SWAP", DefineID: simconnect.NewEventID()},     // does not work on C172
		{Name: "COM_STBY_RADIO_SWAP", DefineID: simconnect.NewEventID()}, // works on C172
		{Name: "COM2_RADIO_FRACT_DEC", DefineID: simconnect.NewEventID()},
		{Name: "COM2_RADIO_FRACT_INC", DefineID: simconnect.NewEventID()},
		{Name: "COM2_RADIO_WHOLE_DEC", DefineID: simconnect.NewEventID()},
		{Name: "COM2_RADIO_WHOLE_INC", DefineID: simconnect.NewEventID()},
		{Name: "COM2_RADIO_SWAP", DefineID: simconnect.NewEventID()},
	}
	fs.radioGroupID = simconnect.NewDefineID()
	for _, e := range radioEvents {
		simEvents[e.Name] = e
		simConnect.MapClientEventToSimEvent(e.DefineID, e.Name)
		simConnect.AddClientEventToNotificationGroup(fs.radioGroupID, e.DefineID, false)
	}
	simConnect.SetNotificationGroupPriority(fs.radioGroupID, simconnect.GroupPriorityHighest)

	fuelEvents := []*simEvent{
		{Name: "FUEL_SELECTOR_ALL", DefineID: simconnect.NewEventID()},
		{Name: "FUEL_SELECTOR_LEFT", DefineID: simconnect.NewEventID()},
		{Name: "FUEL_SELECTOR_RIGHT", DefineID: simconnect.NewEventID()},
		{Name: "FUEL_SELECTOR_OFF", DefineID: simconnect.NewEventID()},
		{Name: "FUEL_PUMP", DefineID: simconnect.NewEventID()}, // legacy event but still used
		{Name: "SHUTOFF_VALVE_TOGGLE", DefineID: simconnect.NewEventID()},
		{Name: "SHUTOFF_VALVE_ON", DefineID: simconnect.NewEventID()},
		{Name: "SHUTOFF_VALVE_OFF", DefineID: simconnect.NewEventID()},
		{Name: "FUELSYSTEM_PUMP_ON", DefineID: simconnect.NewEventID()},
		{Name: "FUELSYSTEM_PUMP_OFF", DefineID: simconnect.NewEventID()},
	}
	fs.fuelGroupID = simconnect.NewDefineID()
	for _, e := range fuelEvents {
		simEvents[e.Name] = e
		simConnect.MapClientEventToSimEvent(e.DefineID, e.Name)
		simConnect.AddClientEventToNotificationGroup(fs.fuelGroupID, e.DefineID, false)
	}
	simConnect.SetNotificationGroupPriority(fs.fuelGroupID, simconnect.GroupPriorityHighest)

	simulationEvents := []*simEvent{
		{Name: "SimStart", DefineID: simconnect.NewEventID()},
		{Name: "SimStop", DefineID: simconnect.NewEventID()},
		{Name: "Pause", DefineID: simconnect.NewEventID()},
		{Name: "PositionChanged", DefineID: simconnect.NewEventID()},
		// {Name: "1sec", DefineID: simconnect.NewEventID()},
	}
	for _, event := range simulationEvents {
		simEvents[event.Name] = event
		simConnect.SubscribeToSystemEvent(event.DefineID, event.Name)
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

func (s *SimConnectHandler) getSimEvent(name string) *simEvent {
	return s.simEvents[name]
}
func (s *SimConnectHandler) getSimEventById(id simconnect.DWord) *simEvent {
	for e := range s.simEvents {
		if s.simEvents[e].DefineID == id {
			return s.simEvents[e]
		}
	}
	return nil
}

func (s *SimConnectHandler) requestVarsByID(id simconnect.DWord) {
	rid := simconnect.NewRequestID()
	s.simConnect.RequestDataOnSimObjectType(rid, id, simconnect.DWordZero, simconnect.SimObjectTypeUser)
}

func (s *SimConnectHandler) RequestNotificationGroup(groupID simconnect.DWord) {
	s.simConnect.RequestNotificationGroup(groupID)
}

func (s *SimConnectHandler) TransmitClientEvent(event *simEvent, value simconnect.DWord) error {
	slog.Debug("TransmitClientEvent called", "name", event.Name, "id", event.DefineID)
	err := s.simConnect.TransmitClientEvent(uint32(simconnect.ObjectIDUser), uint32(event.DefineID), value, simconnect.GroupPriorityHighest, simconnect.EventFlagGroupIDIsPriority)
	if err != nil {
		// slog.Error("TransmitClientEvent failed", "error", err)
		err = errors.Join(ErrSimconnect, err)
		s.simconnectErrorCount++
	}
	return err
}

func (s *SimConnectHandler) GetNextDispatch() error {

	ppData, r1, err := s.simConnect.GetNextDispatch()
	if r1 < 0 {
		if uint32(r1) != simconnect.EFail {
			slog.Error("GetNextDispatch failed", "r1", r1, "error", err)
			return err
		}
		if ppData == nil {
			return ErrQueueIsEmpty
		}
	}

	recv := *(*simconnect.Recv)(ppData)
	switch recv.ID {
	case simconnect.RecvIDOpen:
		slog.Info("Connected to Flight Simulator")

	case simconnect.RecvIDQuit:
		slog.Info("Flight Simulator terminated")
		return ErrFlightSimulatorTerminated

	case simconnect.RecvIDException:
		recvException := *(*simconnect.RecvException)(ppData)
		var rid simconnect.DWord
		simconnect.NewSimConnect().GetLastSentPacketID(&rid)
		slog.Error("GetNextDispatch exception", "exception", recvException.Exception, "sendID", recvException.SendID, "index", recvException.Index, "requestid", rid)

	case simconnect.RecvIDSystemState:
		// state := (*SIMCONNECT_RECV_SYSTEM_STATE)(pData)
		// handleStateEvent(state)
		slog.Info("received system state")

	case simconnect.RecvIDEvent:
		evt := *(*simconnect.RecvEvent)(ppData)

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

	case simconnect.RecvIDSimObjectDataByType:
		data := *(*simconnect.RecvSimObjectDataByType)(ppData)

		switch data.DefineID {
		case s.coreInstrumentsVarsId:
			data := *(*simObjectCoreInstruments)(ppData) // override data
			previous := s.coreInstruments
			s.coreInstruments.IAS = truncateFloat(data.IAS)
			s.coreInstruments.IndicatedAltitute = truncateFloat(data.IndicatedAltitute)
			s.coreInstruments.AttitudeIndicator = truncateFloat(data.AttitudeIndicator)
			s.coreInstruments.HeadingIndicator = truncateFloat(data.HeadingIndicator)
			s.coreInstruments.VSI = truncateFloat(data.VSI)
			s.coreInstruments.PlaneBank = truncateFloat(data.PlaneBank)
			s.coreInstruments.Latitude = truncateFloat(data.Latitude)
			s.coreInstruments.Longitude = truncateFloat(data.Longitude)
			s.coreInstruments.TurnCoordinator = truncateFloat(data.TurnCoordinator)
			s.coreInstruments.TurnRate = truncateFloat(data.TurnRate)
			if s.flight.OriginLatitude == 0 {
				s.flight.OriginLatitude = s.coreInstruments.Latitude
				s.flight.OriginLongitude = s.coreInstruments.Longitude
			}
			if *(&previous) != *(&s.coreInstruments) {
				s.notification.notify("CORE_INSTRUMENTS")
			}

		case s.engine1VarsID:
			data := *(*simObjectEngine)(ppData) // override data
			previous := s.aircraftEngine1
			s.aircraftEngine1.FuelPump = (int(data.fuelPump) == 1)
			s.aircraftEngine1.AntiIce = (int(data.antiIce) == 1)
			s.aircraftEngine1.FuelValve = (int(data.fuelValve) == 1)
			s.aircraftEngine1.RPM = int(data.rpm)
			if *(&previous) != *(&s.aircraftEngine1) {
				s.notification.notify("ENGINE1")
			}

		case s.autopilotVarsID:
			data := *(*simObjectAutopilot)(ppData) // override data
			previous := s.aircraftAutopilot
			s.aircraftAutopilot.Master = (int(data.Master) == 1)
			s.aircraftAutopilot.AltitudeHold = (int(data.AltitudeHold) == 1)
			s.aircraftAutopilot.AttitudeHold = (int(data.AttitudeHold) == 1)
			s.aircraftAutopilot.HeadingHold = (int(data.HeadingHold) == 1)
			s.aircraftAutopilot.VsHold = (int(data.VsHold) == 1)
			s.aircraftAutopilot.NavHold = (int(data.NavHold) == 1)
			if *(&previous) != *(&s.aircraftAutopilot) {
				slog.Debug("updated autopilot", "autopilot", s.aircraftAutopilot)
				s.notification.notify("AUTOPILOT")
			}

		case s.aircraftVarsID:
			data := *(*simObjectAircraft)(ppData) // override data
			previous := s.aircraft
			s.aircraft.Title = cstringToString(data.Title[:])
			s.aircraft.NumberofEngines = int(data.NumberOfEngines)
			s.aircraft.EngineType = int(data.EngineType)
			s.aircraft.CarbHeatAvailable = (int(data.CarbHeatAvailable) == 1)
			s.aircraft.NewFuelSystem = (int(data.NewFuelSystem) == 1)
			s.aircraft.AutopilotAvailable = (int(data.AutopilotAvailable) == 1)
			s.aircraft.SpoilerAvailable = (int(data.SpoilerAvailable) == 1)
			s.aircraft.NumberFlapPositions = int(data.NumberFlapPositions)
			if *(&previous) != *(&s.aircraft) {
				slog.Info("updated aircraft", "aircraft", s.aircraft)
				s.notification.notify("AIRCRAFT")
			}

		case s.landingGearVarsID:
			data := *(*simObjectLandingGear)(ppData) // override data
			previous := s.aircraftLandingGear
			s.aircraftLandingGear.Nose = int(data.nose)
			s.aircraftLandingGear.Left = int(data.left)
			s.aircraftLandingGear.Right = int(data.right)
			if *(&previous) != *(&s.aircraftLandingGear) {
				slog.Debug("updated landing gear", "landinggear", s.aircraftLandingGear)
				s.notification.notify("LANDING_GEAR")
			}

		case s.radioVarsID:
			data := *(*simObjectRadio)(ppData) // override data
			// slog.Debug("received radio update", "buffer", fmt.Sprintf("% x ", data.ActiveFreqId[:]))
			previous := s.aircraftRadio
			s.aircraftRadio.Com1ActiveFreq = bcd16ToString(data.Com1ActiveFreq[:])
			s.aircraftRadio.Com1StandbyFreq = bcd16ToString(data.Com1StandbyFreq[:])
			s.aircraftRadio.Com2ActiveFreq = bcd16ToString(data.Com2ActiveFreq[:])
			s.aircraftRadio.Com2StandbyFreq = bcd16ToString(data.Com2StandbyFreq[:])
			s.aircraftRadio.ActiveCom = s.ActiveRadio.Name

			// n := 0
			// s.aircraftRadio.Com1ActiveFreqId = cstringToString(data.ActiveFreqId[n:])
			// n += len(s.aircraftRadio.Com1ActiveFreqId) + 1
			// s.aircraftRadio.Com1ActiveFreqType = cstringToString(data.ActiveFreqId[n:])
			// n += len(s.aircraftRadio.Com1ActiveFreqType) + 1
			// s.aircraftRadio.Com1StandbyFreqId = cstringToString(data.ActiveFreqId[n:])
			// n += len(s.aircraftRadio.Com1StandbyFreqId) + 1
			// s.aircraftRadio.Com1StandbyFreqType = cstringToString(data.ActiveFreqId[n:])

			if *(&previous) != *(&s.aircraftRadio) {
				slog.Debug("updated radio", "radio", s.aircraftRadio)
				s.notification.notify("RADIO")
			}

		default:
			slog.Error("received unknown simvar", "id", data.DefineID, "data", data)
		}

		return nil
	default:
		slog.Error("GetNextDispatch unexpected msg", "id", recv.ID, "recv", recv)
	}
	return nil
}

func (s *SimConnectHandler) ListenAndServe() error {
	milli100Ticker := time.NewTicker(time.Millisecond * 100)
	defer milli100Ticker.Stop()
	oneSecTicker := time.NewTicker(time.Second)
	defer oneSecTicker.Stop()
	sixSecTicker := time.NewTicker(time.Second * 6)
	defer sixSecTicker.Stop()

	// msg receive polling interval
	// It is important to call GetNextDispatch sufficiently frequently
	// that the queue of information received from the server is processed.
	receiveDataInterval := time.Millisecond * 16
	recvDataTicker := time.NewTicker(receiveDataInterval)
	defer recvDataTicker.Stop()

	for {
		select {
		case <-milli100Ticker.C:
			s.requestVarsByID(s.coreInstrumentsVarsId)
			s.requestVarsByID(s.engine1VarsID)

		case <-oneSecTicker.C:
			s.requestVarsByID(s.landingGearVarsID)

		case <-sixSecTicker.C:
			s.requestVarsByID(s.autopilotVarsID)
			s.requestVarsByID(s.radioVarsID)

		case <-recvDataTicker.C:
			for {
				if s.shutdown {
					return nil
				}
				err := s.GetNextDispatch()
				if err != nil {
					if errors.Is(err, ErrQueueIsEmpty) {
						break
					}
					if errors.Is(err, ErrFlightSimulatorTerminated) {
						return nil
					}
					slog.Debug("GetNextDispatch error", "error", err)
					return err
				}
			}
		}

		if s.simconnectErrorCount > 10 {
			slog.Error("too many simconnect errors, exiting")
			return errors.Join(ErrSimconnect, errors.New("too many errors"))
		}
	}
}
