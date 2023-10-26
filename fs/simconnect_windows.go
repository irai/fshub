package fs

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/grumpypixel/msfs2020-simconnect-go/simconnect"
)

var ErrQueueIsEmpty = fmt.Errorf("queue is empty")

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

var positionVars = []*simVar{
	{Name: "AIRSPEED INDICATED", Unit: "knot", DataType: simconnect.DataTypeFloat64},
	{Name: "INDICATED ALTITUDE", Unit: "feet", DataType: simconnect.DataTypeFloat64},
	{Name: "PLANE ALTITUDE", Unit: "feet", DataType: simconnect.DataTypeFloat64},
	{Name: "PLANE ALT ABOVE GROUND", Unit: "feet", DataType: simconnect.DataTypeFloat64},
	{Name: "GROUND VELOCITY", Unit: "feet", DataType: simconnect.DataTypeFloat64},
	{Name: "PLANE LATITUDE", Unit: "degrees", DataType: simconnect.DataTypeFloat64},
	{Name: "PLANE LONGITUDE", Unit: "degrees", DataType: simconnect.DataTypeFloat64},
	{Name: "HEADING INDICATOR", Unit: "degrees", DataType: simconnect.DataTypeFloat64},
	{Name: "PLANE HEADING DEGREES MAGNETIC", Unit: "degrees", DataType: simconnect.DataTypeFloat64},
	{Name: "PLANE HEADING DEGREES TRUE", Unit: "degrees", DataType: simconnect.DataTypeFloat64},
	{Name: "MAGNETIC COMPASS", Unit: "degrees", DataType: simconnect.DataTypeFloat64},
	{Name: "PLANE HEADING DEGREES GYRO", Unit: "degrees", DataType: simconnect.DataTypeFloat64},
}

type simObjectPosition struct {
	simconnect.RecvSimObjectDataByType
	ias               float64
	indicatedAltitute float64
	altituteAMSL      float64
	altitudeAGL       float64
	groundVelocity    float64
	latitude          float64
	longitude         float64
	headingIndicator  float64
	headingMagnetic   float64
	headingTrue       float64
	magneticHeading   float64
	gyroHeading       float64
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
}

type simObjectEngine struct {
	simconnect.RecvSimObjectDataByType
	fuelPump  float64
	antiIce   float64
	fuelValve float64
}
type Engine struct {
	FuelPump  bool
	AntiIce   bool
	FuelValve bool
}

// cstringToString converts a null terminated C string to a go string
func cstringToString(cstr []byte) string {
	b, _, _ := bytes.Cut(cstr, []byte{0x00})
	return string(b)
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
	simConnect          *simconnect.SimConnect
	simEvents           map[string]*simEvent
	notificationGroup   simconnect.DWord
	ActiveRadio         commRadio
	comm1Radio          commRadio
	comm2Radio          commRadio
	Running             bool
	Paused              bool
	notification        map[string]map[string]notificationHolder
	positionVarsID      simconnect.DWord
	aircraftVarsID      simconnect.DWord
	landingGearVarsID   simconnect.DWord
	autopilotVarsID     simconnect.DWord
	engine1VarsID       simconnect.DWord
	engine2VarsID       simconnect.DWord
	engine3VarsID       simconnect.DWord
	engine4VarsID       simconnect.DWord
	autopilotGroupID    simconnect.DWord // ap event group id
	fuelGroupID         simconnect.DWord // fuel event group id
	aircraft            AircraftDefinition
	aircraftPosition    PlanePosition
	aircraftLandingGear LandingGear
	aircraftAutopilot   Autopilot
	aircraftEngine1     Engine
	aircraftEngine2     Engine
	aircraftEngine3     Engine
	aircraftEngine4     Engine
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

	fs.positionVarsID = simconnect.NewDefineID()
	for _, e := range positionVars {
		simConnect.AddToDataDefinition(fs.positionVarsID, e.Name, e.Unit, e.DataType)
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
		{Name: "MIXTURE_LEAN", DefineID: simconnect.NewEventID()},
		{Name: "MIXTURE_RICH", DefineID: simconnect.NewEventID()},
		{Name: "THROTTLE_SET", DefineID: simconnect.NewEventID()}, // original event but still used
		// {Name: "AXIS_THROTTLE_SET", DefineID: simconnect.NewEventID()},     // not sure when to use this. it does not work with tbm930
		{Name: "THROTTLE_CUT", DefineID: simconnect.NewEventID()},
		{Name: "THROTTLE_FULL", DefineID: simconnect.NewEventID()},
		{Name: "PROP_PITCH_SET", DefineID: simconnect.NewEventID()},
		{Name: "PROP_PITCH_HI", DefineID: simconnect.NewEventID()},
		{Name: "PROP_PITCH_LO", DefineID: simconnect.NewEventID()},
		{Name: "ANTI_ICE_ON", DefineID: simconnect.NewEventID()},
		{Name: "ANTI_ICE_OFF", DefineID: simconnect.NewEventID()},
		{Name: "ANTI_ICE_SET", DefineID: simconnect.NewEventID()},
		{Name: "SET_REVERSE_THRUST_OFF", DefineID: simconnect.NewEventID()},
		{Name: "SET_REVERSE_THRUST_ON", DefineID: simconnect.NewEventID()},
	}
	flightControlEvents := []*simEvent{
		{Name: "ELEV_TRIM_DN", DefineID: simconnect.NewEventID()},
		{Name: "ELEV_TRIM_UP", DefineID: simconnect.NewEventID()},
		{Name: "FLAPS_1", DefineID: simconnect.NewEventID()},
		{Name: "FLAPS_2", DefineID: simconnect.NewEventID()},
		{Name: "FLAPS_3", DefineID: simconnect.NewEventID()},
		{Name: "FLAPS_DOWN", DefineID: simconnect.NewEventID()},
		{Name: "FLAPS_UP", DefineID: simconnect.NewEventID()},
		{Name: "FLAPS_SET", DefineID: simconnect.NewEventID()}, // used for event notifications
		{Name: "GEAR_DOWN", DefineID: simconnect.NewEventID()},
		{Name: "GEAR_UP", DefineID: simconnect.NewEventID()},
		{Name: "GEAR_TOGGLE", DefineID: simconnect.NewEventID()},
		{Name: "GEAR_SET", DefineID: simconnect.NewEventID()},
		{Name: "PARKING_BRAKE_SET", DefineID: simconnect.NewEventID()},
	}
	instrumentEvents := []*simEvent{
		{Name: "HEADING_BUG_DEC", DefineID: simconnect.NewEventID()},
		{Name: "HEADING_BUG_INC", DefineID: simconnect.NewEventID()},
		{Name: "HEADING_BUG_SET", DefineID: simconnect.NewEventID()},
		{Name: "PITOT_HEAT_ON", DefineID: simconnect.NewEventID()},
		{Name: "PITOT_HEAT_OFF", DefineID: simconnect.NewEventID()},
	}
	radioEvents := []*simEvent{
		{Name: "COM_RADIO_FRACT_DEC", DefineID: simconnect.NewEventID()},
		{Name: "COM_RADIO_FRACT_INC", DefineID: simconnect.NewEventID()},
		{Name: "COM_RADIO_WHOLE_DEC", DefineID: simconnect.NewEventID()},
		{Name: "COM_RADIO_WHOLE_INC", DefineID: simconnect.NewEventID()},
		{Name: "COM1_RADIO_SWAP", DefineID: simconnect.NewEventID()},
		{Name: "COM2_RADIO_FRACT_DEC", DefineID: simconnect.NewEventID()},
		{Name: "COM2_RADIO_FRACT_INC", DefineID: simconnect.NewEventID()},
		{Name: "COM2_RADIO_WHOLE_DEC", DefineID: simconnect.NewEventID()},
		{Name: "COM2_RADIO_WHOLE_INC", DefineID: simconnect.NewEventID()},
		{Name: "COM2_RADIO_SWAP", DefineID: simconnect.NewEventID()},
	}
	miscEvents := []*simEvent{
		{Name: "COM_RADIO", DefineID: simconnect.NewEventID()},
		{Name: "SELECT_1", DefineID: simconnect.NewEventID()},
		{Name: "SELECT_2", DefineID: simconnect.NewEventID()},
		{Name: "SELECT_3", DefineID: simconnect.NewEventID()},
		{Name: "SELECT_4", DefineID: simconnect.NewEventID()},
	}

	events := []*simEvent{}
	events = append(events, lightEvents...)
	events = append(events, engineEvents...)
	events = append(events, flightControlEvents...)
	events = append(events, instrumentEvents...)
	events = append(events, radioEvents...)
	events = append(events, miscEvents...)
	for _, e := range events {
		simEvents[e.Name] = e
		simConnect.MapClientEventToSimEvent(e.DefineID, e.Name)
	}

	// Notification group for events we want to receive
	notificationGroup := simconnect.NewDefineID()
	for _, e := range events {
		simConnect.AddClientEventToNotificationGroup(notificationGroup, e.DefineID, false)
	}
	simConnect.SetNotificationGroupPriority(notificationGroup, simconnect.GroupPriorityHighest)

	apEvents := []*simEvent{
		{Name: "AP_ALT_HOLD", DefineID: simconnect.NewEventID()}, // toggle
		{Name: "AP_HDG_HOLD", DefineID: simconnect.NewEventID()}, // toggle
		{Name: "AP_MASTER", DefineID: simconnect.NewEventID()},   // toggle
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
	fs.notificationGroup = notificationGroup
	fs.simEvents = simEvents

	// setup notification callbacks
	fs.notification = make(map[string]map[string]notificationHolder)
	fs.notification["LANDING_GEAR"] = make(map[string]notificationHolder, 0)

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
	return s.simConnect.Close()
}

type notificationHolder struct {
	id           string
	notification string
	f            func() error
}

func (s *SimConnectHandler) registerNotification(id string, notification string, f func() error) error {
	switch notification {
	case "LANDING_GEAR":
		if f == nil {
			slog.Debug("remove notification", "id", id, "notification", notification)
			delete(s.notification["LANDING_GEAR"], id+notification)
			return nil
		}
		slog.Debug("register notification", "id", id, "notification", notification)
		s.notification["LANDING_GEAR"][id+notification] = notificationHolder{id: id, notification: notification, f: f}

	default:
		return ErrInvalidNotification
	}
	return nil
}

func (s *SimConnectHandler) notify(name string) {
	for _, e := range s.notification[name] {
		if err := e.f(); err != nil {
			slog.Error("notification failed", "error", err)
			delete(s.notification, e.id)
		}
	}
}

func (s *SimConnectHandler) SetCommRadio(name string) {
	switch name {
	case "COM1":
		s.ActiveRadio = s.comm1Radio
		// TODO: the panel arrow indicator is not working on the 182
		// s.TransmitClientEvent(s.simEvents["COM_RADIO"], 1)
		// s.TransmitClientEvent(s.simEvents["SELECT_1"], 1)
	case "COM2":
		s.ActiveRadio = s.comm2Radio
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
		slog.Error("TransmitClientEvent failed", "error", err)
	}
	return err
}

func (s *SimConnectHandler) GetNextDispatch() ([]simVar, error) {

	ppData, r1, err := s.simConnect.GetNextDispatch()
	if r1 < 0 {
		if uint32(r1) != simconnect.EFail {
			slog.Error("GetNextDispatch failed", "r1", r1, "error", err)
			return nil, err
		}
		if ppData == nil {
			return nil, ErrQueueIsEmpty
		}
	}

	recv := *(*simconnect.Recv)(ppData)
	switch recv.ID {
	case simconnect.RecvIDOpen:
		slog.Info("Connected to Flight Simulator")

	case simconnect.RecvIDQuit:
		slog.Info("Flight Simulator terminated")

	case simconnect.RecvIDException:
		recvException := *(*simconnect.RecvException)(ppData)
		slog.Error("GetNextDispatch exception", "exception", recvException.Exception, "sendID", recvException.SendID, "index", recvException.Index)
		var rid simconnect.DWord
		simconnect.NewSimConnect().GetLastSentPacketID(&rid)
		slog.Info("request id", "packetid", rid)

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
			return nil, nil

		case s.fuelGroupID:
			slog.Debug("received fuel event", "id", evt.EventID, "data", evt.Data, "group", evt.GroupID)
			s.requestVarsByID(s.engine1VarsID)
			return nil, nil
		}

		e := s.getSimEventById(evt.EventID)
		if e == nil {
			slog.Error("received unknown event", "id", evt.EventID, "data", evt.Data, "group", evt.GroupID)
			return nil, nil
		}
		switch e.Name {
		case "SimStart":
			slog.Info("Flight started")
			s.requestVarsByID(s.aircraftVarsID)
			s.requestVarsByID(s.landingGearVarsID)
			s.requestVarsByID(s.autopilotVarsID)
			s.Running = true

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
		case s.positionVarsID:
			data := *(*simObjectPosition)(ppData) // override data
			s.aircraftPosition.Altitude = data.altituteAMSL
			s.aircraftPosition.Heading = data.headingIndicator
			s.aircraftPosition.Latitude = data.latitude
			s.aircraftPosition.Longitude = data.longitude

		case s.engine1VarsID:
			data := *(*simObjectEngine)(ppData) // override data
			var notify bool
			if b := (int(data.fuelPump) == 1); s.aircraftEngine1.FuelPump != b {
				s.aircraftEngine1.FuelPump = b
				notify = true
			}
			if b := (int(data.antiIce) == 1); s.aircraftEngine1.AntiIce != b {
				s.aircraftEngine1.AntiIce = b
				notify = true
			}
			if b := (int(data.fuelValve) == 1); s.aircraftEngine1.FuelValve != b {
				s.aircraftEngine1.FuelValve = b
				notify = true
			}
			if notify {
				slog.Info("updated engine1", "engine", s.aircraftEngine1)
			}

		case s.autopilotVarsID:
			data := *(*simObjectAutopilot)(ppData) // override data
			s.aircraftAutopilot.Master = (int(data.Master) == 1)
			s.aircraftAutopilot.AltitudeHold = (int(data.AltitudeHold) == 1)
			s.aircraftAutopilot.AttitudeHold = (int(data.AttitudeHold) == 1)
			s.aircraftAutopilot.HeadingHold = (int(data.HeadingHold) == 1)
			s.aircraftAutopilot.VsHold = (int(data.VsHold) == 1)
			s.aircraftAutopilot.NavHold = (int(data.NavHold) == 1)
			// slog.Info("updated autopilot", "autopilot", s.aircraftAutopilot)

		case s.aircraftVarsID:
			data := *(*simObjectAircraft)(ppData) // override data
			s.aircraft.Title = cstringToString(data.Title[:])
			s.aircraft.NumberofEngines = int(data.NumberOfEngines)
			s.aircraft.EngineType = int(data.EngineType)
			s.aircraft.CarbHeatAvailable = (int(data.CarbHeatAvailable) == 1)
			s.aircraft.NewFuelSystem = (int(data.NewFuelSystem) == 1)
			s.aircraft.AutopilotAvailable = (int(data.AutopilotAvailable) == 1)
			s.aircraft.SpoilerAvailable = (int(data.SpoilerAvailable) == 1)
			s.aircraft.NumberFlapPositions = int(data.NumberFlapPositions)
			slog.Info("updated aircraft", "aircraft", s.aircraft)

		case s.landingGearVarsID:
			data := *(*simObjectLandingGear)(ppData) // override data
			var notify bool
			if s.aircraftLandingGear.Nose != int(data.nose) {
				s.aircraftLandingGear.Nose = int(data.nose)
				notify = true
			}
			if s.aircraftLandingGear.Left != int(data.left) {
				s.aircraftLandingGear.Left = int(data.left)
				notify = true
			}
			if s.aircraftLandingGear.Right != int(data.left) {
				s.aircraftLandingGear.Right = int(data.left)
				notify = true
			}
			if notify {
				s.notify("LANDING_GEAR")
			}
		default:
			slog.Error("received unknown simvar", "id", data.DefineID, "data", data)
		}

		return nil, nil
	default:
		slog.Error("GetNextDispatch unexpected msg", "id", recv.ID, "recv", recv)
	}
	return nil, nil
}

func (s *SimConnectHandler) ListenAndServe() {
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
		case <-oneSecTicker.C:
			s.requestVarsByID(s.positionVarsID)
			s.requestVarsByID(s.landingGearVarsID)

		case <-sixSecTicker.C:
			s.requestVarsByID(s.autopilotVarsID)
			s.requestVarsByID(s.engine1VarsID)

		case <-recvDataTicker.C:
			for {
				_, err := s.GetNextDispatch()
				if err != nil {
					if errors.Is(err, ErrQueueIsEmpty) {
						break
					}
					slog.Error("GetNextDispatch error", "error", err)
					return
				}
			}
		}
	}
}
