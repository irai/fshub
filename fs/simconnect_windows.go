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

type SimVar struct {
	DefineID simconnect.DWord
	Name     string
	DataType simconnect.DWord
	Unit     string
	Value    float64
}

type SimEvent struct {
	DefineID simconnect.DWord
	Name     string
}

type SimObjectValue struct {
	simconnect.RecvSimObjectDataByType
	Value float64
}

type SimObjectStringValue struct {
	simconnect.RecvSimObjectDataByType
	Value [256]byte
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

type AircraftDefinition struct {
	Title             string
	EngineType        int
	NumberofEngines   int
	CarbHeatAvailable bool
	NewFuelSystem     bool
}

type SimConnectHandler struct {
	simConnect        *simconnect.SimConnect
	aircraftVars      map[string]*SimVar // keep one off aircraft variables
	simVars           map[string]*SimVar
	simEvents         map[string]*SimEvent
	notificationGroup simconnect.DWord
	ActiveRadio       commRadio
	comm1Radio        commRadio
	comm2Radio        commRadio
	Running           bool
	Paused            bool
	landingGear       LandingGear
	notification      map[string]map[string]notificationHolder
	Aircraft          AircraftDefinition
}

type commRadio struct {
	Name     string
	wholeInc *SimEvent
	wholeDec *SimEvent
	fracInc  *SimEvent
	fracDec  *SimEvent
	swap     *SimEvent
}

type LandingGear struct {
	Left  int
	Right int
	Nose  int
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

	fs := &SimConnectHandler{aircraftVars: make(map[string]*SimVar), simVars: make(map[string]*SimVar), simEvents: make(map[string]*SimEvent)}
	fs.simConnect = simConnect

	// Sim variables - A variables
	// These are flight simulator variables and you can retrieve and (in some cases) set them using the SimConnect API.
	// In contrast, L variables are custom to a specific addon and can only be retrieved/set via a wasm module.
	//
	// see: https://docs.flightsimulator.com/html/Programming_Tools/SimVars/Simulation_Variables.htm
	v := []*SimVar{
		{Name: "AIRSPEED INDICATED", Unit: "knot", DataType: simconnect.DataTypeFloat64, DefineID: simconnect.NewDefineID()},
		{Name: "INDICATED ALTITUDE", Unit: "feet", DataType: simconnect.DataTypeFloat64, DefineID: simconnect.NewDefineID()},
		{Name: "PLANE ALTITUDE", Unit: "feet", DataType: simconnect.DataTypeFloat64, DefineID: simconnect.NewDefineID()},
		{Name: "PLANE ALT ABOVE GROUND", Unit: "feet", DataType: simconnect.DataTypeFloat64, DefineID: simconnect.NewDefineID()},
		{Name: "GROUND VELOCITY", Unit: "feet", DataType: simconnect.DataTypeFloat64, DefineID: simconnect.NewDefineID()},
		{Name: "PLANE LATITUDE", Unit: "degrees", DataType: simconnect.DataTypeFloat64, DefineID: simconnect.NewDefineID()},
		{Name: "PLANE LONGITUDE", Unit: "degrees", DataType: simconnect.DataTypeFloat64, DefineID: simconnect.NewDefineID()},
		{Name: "HEADING INDICATOR", Unit: "degrees", DataType: simconnect.DataTypeFloat64, DefineID: simconnect.NewDefineID()},
		{Name: "PLANE HEADING DEGREES MAGNETIC", Unit: "degrees", DataType: simconnect.DataTypeFloat64, DefineID: simconnect.NewDefineID()},
		{Name: "PLANE HEADING DEGREES TRUE", Unit: "degrees", DataType: simconnect.DataTypeFloat64, DefineID: simconnect.NewDefineID()},
		{Name: "MAGNETIC COMPASS", Unit: "degrees", DataType: simconnect.DataTypeFloat64, DefineID: simconnect.NewDefineID()},
		{Name: "PLANE HEADING DEGREES GYRO", Unit: "degrees", DataType: simconnect.DataTypeFloat64, DefineID: simconnect.NewDefineID()},
		{Name: "GEAR POSITION:0", Unit: "number", DataType: simconnect.DataTypeFloat64, DefineID: simconnect.NewDefineID()}, // Center gear : 0
		{Name: "GEAR POSITION:1", Unit: "number", DataType: simconnect.DataTypeFloat64, DefineID: simconnect.NewDefineID()}, // Left gear : 1
		{Name: "GEAR POSITION:2", Unit: "number", DataType: simconnect.DataTypeFloat64, DefineID: simconnect.NewDefineID()}, // Right gear : 2
	}

	for _, e := range v {
		simConnect.AddToDataDefinition(e.DefineID, e.Name, e.Unit, e.DataType)
		fs.simVars[e.Name] = e
	}

	aircraftVars := []*SimVar{
		{Name: "NUMBER OF ENGINES", Unit: "number", DataType: simconnect.DataTypeFloat64, DefineID: simconnect.NewDefineID()},
		{Name: "ENGINE TYPE", Unit: "number", DataType: simconnect.DataTypeFloat64, DefineID: simconnect.NewDefineID()},
		{Name: "CARB HEAT AVAILABLE", Unit: "bool", DataType: simconnect.DataTypeFloat64, DefineID: simconnect.NewDefineID()},
		{Name: "NEW FUEL SYSTEM", Unit: "bool", DataType: simconnect.DataTypeFloat64, DefineID: simconnect.NewDefineID()},
		{Name: "TITLE", Unit: "", DataType: simconnect.DataTypeString256, DefineID: simconnect.NewDefineID()},
	}

	for _, e := range aircraftVars {
		simConnect.AddToDataDefinition(e.DefineID, e.Name, e.Unit, e.DataType)
		fs.aircraftVars[e.Name] = e
	}

	// Events - K variables
	// These are events used to trigger actions within the simulator. They are not variables in the traditional sense.
	//
	// see: https://docs.flightsimulator.com/html/Programming_Tools/Event_IDs/Event_IDs.htm
	simEvents := make(map[string]*SimEvent)
	lightEvents := []*SimEvent{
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
	engineEvents := []*SimEvent{
		{Name: "MIXTURE_SET", DefineID: simconnect.NewEventID()},
		{Name: "MIXTURE_LEAN", DefineID: simconnect.NewEventID()},
		{Name: "MIXTURE_RICH", DefineID: simconnect.NewEventID()},
		{Name: "THROTTLE_SET", DefineID: simconnect.NewEventID()},
		{Name: "THROTTLE_CUT", DefineID: simconnect.NewEventID()},
		{Name: "THROTTLE_FULL", DefineID: simconnect.NewEventID()},
		{Name: "PROP_PITCH_SET", DefineID: simconnect.NewEventID()},
		{Name: "PROP_PITCH_HI", DefineID: simconnect.NewEventID()},
		{Name: "PROP_PITCH_LO", DefineID: simconnect.NewEventID()},
		{Name: "ANTI_ICE_ON", DefineID: simconnect.NewEventID()},
		{Name: "ANTI_ICE_OFF", DefineID: simconnect.NewEventID()},
		{Name: "ANTI_ICE_SET", DefineID: simconnect.NewEventID()},
	}
	flightControlEvents := []*SimEvent{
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
	fuelEvents := []*SimEvent{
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
	instrumentEvents := []*SimEvent{
		{Name: "HEADING_BUG_DEC", DefineID: simconnect.NewEventID()},
		{Name: "HEADING_BUG_INC", DefineID: simconnect.NewEventID()},
		{Name: "HEADING_BUG_SET", DefineID: simconnect.NewEventID()},
		{Name: "PITOT_HEAT_ON", DefineID: simconnect.NewEventID()},
		{Name: "PITOT_HEAT_OFF", DefineID: simconnect.NewEventID()},
	}
	radioEvents := []*SimEvent{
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
	apEvents := []*SimEvent{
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
	miscEvents := []*SimEvent{
		{Name: "COM_RADIO", DefineID: simconnect.NewEventID()},
		{Name: "SELECT_1", DefineID: simconnect.NewEventID()},
		{Name: "SELECT_2", DefineID: simconnect.NewEventID()},
		{Name: "SELECT_3", DefineID: simconnect.NewEventID()},
		{Name: "SELECT_4", DefineID: simconnect.NewEventID()},
	}

	events := []*SimEvent{}
	events = append(events, lightEvents...)
	events = append(events, engineEvents...)
	events = append(events, flightControlEvents...)
	events = append(events, fuelEvents...)
	events = append(events, instrumentEvents...)
	events = append(events, radioEvents...)
	events = append(events, miscEvents...)
	events = append(events, apEvents...)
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

	simulationEvents := []*SimEvent{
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

func (s *SimConnectHandler) getSimVar(name string) *SimVar {
	return s.simVars[name]
}
func (s *SimConnectHandler) getSimVarById(id simconnect.DWord) *SimVar {
	for e := range s.simVars {
		if s.simVars[e].DefineID == id {
			return s.simVars[e]
		}
	}

	for e := range s.aircraftVars {
		if s.aircraftVars[e].DefineID == id {
			return s.aircraftVars[e]
		}
	}
	return nil
}

func (s *SimConnectHandler) getSimEvent(name string) *SimEvent {
	return s.simEvents[name]
}
func (s *SimConnectHandler) getSimEventById(id simconnect.DWord) *SimEvent {
	for e := range s.simEvents {
		if s.simEvents[e].DefineID == id {
			return s.simEvents[e]
		}
	}
	return nil
}

func (s *SimConnectHandler) RequestDataOnSimObjectType(vars map[string]*SimVar) {
	var simObjectType = simconnect.SimObjectTypeUser
	var radius = simconnect.DWordZero
	for _, simVar := range vars {
		id := simconnect.NewRequestID()
		s.simConnect.RequestDataOnSimObjectType(id, simVar.DefineID, radius, simObjectType)
		// var rid simconnect.DWord
		// simconnect.NewSimConnect().GetLastSentPacketID(&rid)
		// slog.Info("request id", "id", id, "var", simVar.Name, "packetid", rid)
	}
}

func (s *SimConnectHandler) RequestNotificationGroup(groupID simconnect.DWord) {
	s.simConnect.RequestNotificationGroup(groupID)
}

func (s *SimConnectHandler) TransmitClientEvent(simEvent *SimEvent, value simconnect.DWord) error {
	slog.Debug("TransmitClientEvent called", "name", simEvent.Name, "id", simEvent.DefineID)
	err := s.simConnect.TransmitClientEvent(uint32(simconnect.ObjectIDUser), uint32(simEvent.DefineID), value, simconnect.GroupPriorityHighest, simconnect.EventFlagGroupIDIsPriority)
	if err != nil {
		slog.Error("TransmitClientEvent failed", "error", err)
	}
	return err
}

func (s *SimConnectHandler) GetNextDispatch() ([]SimVar, error) {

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

	// case SIMCONNECT_RECV_ID_SIMCONNECT_RECV_ID_SYSTEM_STATE:
	case simconnect.RecvIDSystemState:
		// state := (*SIMCONNECT_RECV_SYSTEM_STATE)(pData)
		// handleStateEvent(state)
		fmt.Println("received system state")

	case simconnect.RecvIDEvent:
		evt := *(*simconnect.RecvEvent)(ppData)
		e := s.getSimEventById(evt.EventID)
		if e == nil {
			slog.Error("received unknown event", "id", evt.EventID, "data", evt.Data, "group", evt.GroupID)
			return nil, nil
		}
		switch e.Name {
		case "SimStart":
			slog.Info("Flight started")
			s.RequestDataOnSimObjectType(s.aircraftVars)
			s.Running = true

		case "SimStop":
			slog.Info("Flight stopped")
			s.Running = false

		case "Pause":
			s.RequestDataOnSimObjectType(s.aircraftVars)
			if evt.Data == 1 {
				slog.Info("Flight paused")
				s.Paused = true
			} else {
				slog.Info("Flight unpaused")
				s.Running = true
				s.Paused = false
			}
		case "GEAR_SET":
			// var simObjectType = simconnect.SimObjectTypeUser
			// var radius = simconnect.DWordZero
			slog.Info("gear event", "name", e.Name, "data", evt.Data, "group", evt.GroupID)
			// for _, simVar := range []*SimVar{s.getSimVar("GEAR POSITION:0"), s.getSimVar("GEAR POSITION:1"), s.getSimVar("GEAR POSITION:2")} {
			// id := simconnect.NewRequestID()
			// s.simConnect.RequestDataOnSimObjectType(id, simVar.DefineID, simconnect.DWordZero, simconnect.SimObjectTypeUser)
			// }

		default:
			slog.Info("received event", "name", e.Name, "data", evt.Data, "group", evt.GroupID)
		}

	case simconnect.RecvIDSimObjectDataByType:
		vars := []SimVar{}
		data := *(*SimObjectValue)(ppData)
		e := s.getSimVarById(data.DefineID)
		if e == nil {
			slog.Error("received unknown simvar", "id", data.DefineID, "data", data.Value)
			return vars, nil
		}
		e.Value = data.Value
		// slog.Debug("got simvar", "var", e)
		switch e.Name {
		case "GEAR POSITION:0":
			if s.landingGear.Nose != int(data.Value) {
				s.landingGear.Nose = int(data.Value)
				s.notify("LANDING_GEAR")
			}
		case "GEAR POSITION:1":
			if s.landingGear.Left != int(data.Value) {
				s.landingGear.Left = int(data.Value)
				s.notify("LANDING_GEAR")
			}
		case "GEAR POSITION:2":
			if s.landingGear.Right != int(data.Value) {
				s.landingGear.Right = int(data.Value)
				s.notify("LANDING_GEAR")
			}
		case "NUMBER OF ENGINES":
			s.Aircraft.NumberofEngines = int(data.Value)
			slog.Info("updated aircraft", "aircraft", s.Aircraft)
		case "ENGINE TYPE":
			s.Aircraft.EngineType = int(data.Value)
			slog.Info("updated aircraft", "aircraft", s.Aircraft)
		case "CARB HEAT AVAILABLE":
			if int(data.Value) == 1 {
				s.Aircraft.CarbHeatAvailable = true
			} else {
				s.Aircraft.CarbHeatAvailable = false
			}
			slog.Info("updated aircraft", "aircraft", s.Aircraft)
		case "NEW FUEL SYSTEM":
			if int(data.Value) == 1 {
				s.Aircraft.NewFuelSystem = true
			} else {
				s.Aircraft.NewFuelSystem = false
			}
			slog.Info("updated aircraft", "aircraft", s.Aircraft)
		case "TITLE":
			data := *(*SimObjectStringValue)(ppData) // override data
			s.Aircraft.Title = cstringToString(data.Value[:])
			slog.Info("got aircraft", "title", data, "aircraft", s.Aircraft.Title)
			// s.Aircraft.Title = simconnect.ValueToString((data.Value))
		}

		return vars, nil
	default:
		slog.Error("GetNextDispatch unexpected msg", "id", recv.ID, "recv", recv)
	}
	return nil, nil
}

func (s *SimConnectHandler) ListenAndServe() {
	requestDataInterval := time.Millisecond * 1000
	reqDataTicker := time.NewTicker(requestDataInterval)
	defer reqDataTicker.Stop()

	// msg receive polling interval
	// It is important to call GetNextDispatch sufficiently frequently
	// that the queue of information received from the server is processed.
	receiveDataInterval := time.Millisecond * 16
	recvDataTicker := time.NewTicker(receiveDataInterval)
	defer recvDataTicker.Stop()

	for {
		select {
		case <-reqDataTicker.C:
			s.RequestDataOnSimObjectType(s.simVars)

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
