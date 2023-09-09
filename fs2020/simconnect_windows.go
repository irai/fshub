package fs2020

import (
	"fmt"
	"log/slog"
	"os"

	"github.com/grumpypixel/msfs2020-simconnect-go/simconnect"
)

type SimVar struct {
	DefineID simconnect.DWord
	Name     string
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

type SimConnectHandler struct {
	simConnect        *simconnect.SimConnect
	simVars           map[string]*SimVar   // Pointers to avoid continuous garbage collection for each update
	simEvents         map[string]*SimEvent // Pointers to avoid continuous garbage collection for each update
	notificationGroup simconnect.DWord
	ActiveRadio       commRadio
	comm1Radio        commRadio
	comm2Radio        commRadio
}

type commRadio struct {
	Name     string
	wholeInc *SimEvent
	wholeDec *SimEvent
	fracInc  *SimEvent
	fracDec  *SimEvent
	swap     *SimEvent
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
	if err := simConnect.Open("fsconnect"); err != nil {
		return nil, err
	}

	// Sim variables - A variables
	// These are flight simulator variables and you can retrieve and (in some cases) set them using the SimConnect API. In contrast, L variables are custom to a specific addon
	// and can only be retrieved/set via a wasm module.
	// https://docs.flightsimulator.com/html/Programming_Tools/SimVars/Simulation_Variables.htm
	simVars := make(map[string]*SimVar)
	v := []*SimVar{
		{Name: "AIRSPEED INDICATED", Unit: "knot", DefineID: simconnect.NewDefineID()},
		{Name: "INDICATED ALTITUDE", Unit: "feet", DefineID: simconnect.NewDefineID()},
		{Name: "PLANE ALTITUDE", Unit: "feet", DefineID: simconnect.NewDefineID()},
		{Name: "PLANE ALT ABOVE GROUND", Unit: "feet", DefineID: simconnect.NewDefineID()},
		{Name: "GROUND VELOCITY", Unit: "feet", DefineID: simconnect.NewDefineID()},
		{Name: "PLANE LATITUDE", Unit: "degrees", DefineID: simconnect.NewDefineID()},
		{Name: "PLANE LONGITUDE", Unit: "degrees", DefineID: simconnect.NewDefineID()},
		{Name: "HEADING INDICATOR", Unit: "degrees", DefineID: simconnect.NewDefineID()},
		{Name: "MAGNETIC COMPASS", Unit: "degrees", DefineID: simconnect.NewDefineID()},
		{Name: "PLANE HEADING DEGREES GYRO", Unit: "degrees", DefineID: simconnect.NewDefineID()},
	}
	for _, e := range v {
		simConnect.AddToDataDefinition(e.DefineID, e.Name, e.Unit, simconnect.DataTypeFloat64)
		simVars[e.Name] = e
	}

	// Events = K variables
	// K: variables are events used to trigger actions within the simulator. They are not variables in the traditional sense.
	//
	// https://docs.flightsimulator.com/html/Programming_Tools/Event_IDs/Event_IDs.htm
	simEvents := make(map[string]*SimEvent)
	lightEvents := []*SimEvent{
		{Name: "LANDING_LIGHTS_ON", DefineID: simconnect.NewDefineID()},
		{Name: "LANDING_LIGHTS_OFF", DefineID: simconnect.NewDefineID()},
		{Name: "BEACON_LIGHTS_ON", DefineID: simconnect.NewDefineID()},
		{Name: "BEACON_LIGHTS_OFF", DefineID: simconnect.NewDefineID()},
		{Name: "NAV_LIGHTS_ON", DefineID: simconnect.NewDefineID()},
		{Name: "NAV_LIGHTS_OFF", DefineID: simconnect.NewDefineID()},
		{Name: "STROBES_ON", DefineID: simconnect.NewDefineID()},
		{Name: "STROBES_OFF", DefineID: simconnect.NewDefineID()},
		{Name: "TAXI_LIGHTS_ON", DefineID: simconnect.NewDefineID()},
		{Name: "TAXI_LIGHTS_OFF", DefineID: simconnect.NewDefineID()},
	}
	engineEvents := []*SimEvent{
		{Name: "MIXTURE_SET", DefineID: simconnect.NewDefineID()},
		{Name: "MIXTURE_LEAN", DefineID: simconnect.NewDefineID()},
		{Name: "MIXTURE_RICH", DefineID: simconnect.NewDefineID()},
		{Name: "THROTTLE_SET", DefineID: simconnect.NewDefineID()},
		{Name: "THROTTLE_CUT", DefineID: simconnect.NewDefineID()},
		{Name: "THROTTLE_FULL", DefineID: simconnect.NewDefineID()},
		{Name: "PROP_PITCH_SET", DefineID: simconnect.NewDefineID()},
		{Name: "PROP_PITCH_HI", DefineID: simconnect.NewDefineID()},
		{Name: "PROP_PITCH_LO", DefineID: simconnect.NewDefineID()},
		{Name: "ANTI_ICE_ON", DefineID: simconnect.NewDefineID()},
		{Name: "ANTI_ICE_OFF", DefineID: simconnect.NewDefineID()},
	}
	flightControlEvents := []*SimEvent{
		{Name: "ELEV_TRIM_DN", DefineID: simconnect.NewDefineID()},
		{Name: "ELEV_TRIM_UP", DefineID: simconnect.NewDefineID()},
		{Name: "FLAPS_1", DefineID: simconnect.NewDefineID()},
		{Name: "FLAPS_2", DefineID: simconnect.NewDefineID()},
		{Name: "FLAPS_3", DefineID: simconnect.NewDefineID()},
		{Name: "FLAPS_DOWN", DefineID: simconnect.NewDefineID()},
		{Name: "FLAPS_UP", DefineID: simconnect.NewDefineID()},
		{Name: "GEAR_DOWN", DefineID: simconnect.NewDefineID()},
		{Name: "GEAR_UP", DefineID: simconnect.NewDefineID()},
		{Name: "PARKING_BRAKE_SET", DefineID: simconnect.NewDefineID()},
	}
	fuelEvents := []*SimEvent{
		{Name: "FUEL_SELECTOR_ALL", DefineID: simconnect.NewDefineID()},
		{Name: "FUEL_SELECTOR_LEFT", DefineID: simconnect.NewDefineID()},
		{Name: "FUEL_SELECTOR_RIGHT", DefineID: simconnect.NewDefineID()},
		{Name: "FUEL_SELECTOR_OFF", DefineID: simconnect.NewDefineID()},
		{Name: "FUELSYSTEM_PUMP_ON", DefineID: simconnect.NewDefineID()},
		{Name: "FUELSYSTEM_PUMP_OFF", DefineID: simconnect.NewDefineID()},
	}
	instrumentEvents := []*SimEvent{
		{Name: "HEADING_BUG_DEC", DefineID: simconnect.NewDefineID()},
		{Name: "HEADING_BUG_INC", DefineID: simconnect.NewDefineID()},
		{Name: "HEADING_BUG_SET", DefineID: simconnect.NewDefineID()},
	}
	radioEvents := []*SimEvent{
		{Name: "COM_RADIO_FRACT_DEC", DefineID: simconnect.NewDefineID()},
		{Name: "COM_RADIO_FRACT_INC", DefineID: simconnect.NewDefineID()},
		{Name: "COM_RADIO_WHOLE_DEC", DefineID: simconnect.NewDefineID()},
		{Name: "COM_RADIO_WHOLE_INC", DefineID: simconnect.NewDefineID()},
		{Name: "COM1_RADIO_SWAP", DefineID: simconnect.NewDefineID()},
		{Name: "COM2_RADIO_FRACT_DEC", DefineID: simconnect.NewDefineID()},
		{Name: "COM2_RADIO_FRACT_INC", DefineID: simconnect.NewDefineID()},
		{Name: "COM2_RADIO_WHOLE_DEC", DefineID: simconnect.NewDefineID()},
		{Name: "COM2_RADIO_WHOLE_INC", DefineID: simconnect.NewDefineID()},
		{Name: "COM2_RADIO_SWAP", DefineID: simconnect.NewDefineID()},
	}
	apEvents := []*SimEvent{
		{Name: "AP_ALT_HOLD_OFF", DefineID: simconnect.NewDefineID()},
		{Name: "AP_ALT_HOLD_ON", DefineID: simconnect.NewDefineID()},
		{Name: "AP_HDG_HOLD_OFF", DefineID: simconnect.NewDefineID()},
		{Name: "AP_HDG_HOLD_ON", DefineID: simconnect.NewDefineID()},
		{Name: "AUTOPILOT_ON", DefineID: simconnect.NewDefineID()},
		{Name: "AUTOPILOT_OFF", DefineID: simconnect.NewDefineID()},
	}
	miscEvents := []*SimEvent{
		{Name: "COM_RADIO", DefineID: simconnect.NewDefineID()},
		{Name: "SELECT_1", DefineID: simconnect.NewDefineID()},
		{Name: "SELECT_2", DefineID: simconnect.NewDefineID()},
		{Name: "SELECT_3", DefineID: simconnect.NewDefineID()},
		{Name: "SELECT_4", DefineID: simconnect.NewDefineID()},
	}

	e := []*SimEvent{}
	e = append(e, lightEvents...)
	e = append(e, engineEvents...)
	e = append(e, flightControlEvents...)
	e = append(e, fuelEvents...)
	e = append(e, instrumentEvents...)
	e = append(e, radioEvents...)
	e = append(e, miscEvents...)
	e = append(e, apEvents...)
	for _, event := range e {
		simEvents[event.Name] = event
		simConnect.MapClientEventToSimEvent(event.DefineID, event.Name)
	}

	// Notification group for events we want to receive
	notificationGroup := simconnect.NewDefineID()
	for _, e := range flightControlEvents {
		simConnect.AddClientEventToNotificationGroup(notificationGroup, e.DefineID, false)
	}

	fs := &SimConnectHandler{}
	fs.simConnect = simConnect
	fs.simVars = simVars
	fs.notificationGroup = notificationGroup
	fs.simEvents = simEvents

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

func (s *SimConnectHandler) SetCommRadio(name string) {
	switch name {
	case "COM1":
		s.ActiveRadio = s.comm1Radio
		// TODO: the comms arrow indicator is not working on the 182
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
func (s *SimConnectHandler) getSimEvent(name string) *SimEvent {
	return s.simEvents[name]
}

func (s *SimConnectHandler) RequestDataOnSimObjectType() {
	var simObjectType = simconnect.SimObjectTypeUser
	var radius = simconnect.DWordZero
	for _, simVar := range s.simVars {
		s.simConnect.RequestDataOnSimObjectType(simconnect.NewRequestID(), simVar.DefineID, radius, simObjectType)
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
			return nil, nil
		}
	}

	recv := *(*simconnect.Recv)(ppData)
	switch recv.ID {
	case simconnect.RecvIDOpen:
		fmt.Println("Connected.")

	case simconnect.RecvIDQuit:
		fmt.Println("Disconnected.")

	case simconnect.RecvIDException:
		recvException := *(*simconnect.RecvException)(ppData)
		slog.Error("GetNextDispatch exception", "exception", recvException.Exception, "sendID", recvException.SendID, "index", recvException.Index)

	// case SIMCONNECT_RECV_ID_SIMCONNECT_RECV_ID_SYSTEM_STATE:
	case simconnect.RecvIDSystemState:
		// state := (*SIMCONNECT_RECV_SYSTEM_STATE)(pData)
		// handleStateEvent(state)
		fmt.Println("received system state")

	case simconnect.RecvIDEvent:
		evt := *(*simconnect.RecvEvent)(ppData)
		slog.Info("received event", "id", evt.ID, "data", evt.Data, "group", evt.GroupID, "data", evt.Data)

	case simconnect.RecvIDSimObjectDataByType:
		vars := []SimVar{}
		data := *(*SimObjectValue)(ppData)
		for _, simVar := range s.simVars {
			if simVar.DefineID == data.DefineID {
				simVar.Value = data.Value
				// slog.Debug("variable", "var", simVar)
				break
			}
		}
		return vars, nil
	default:
		slog.Error("GetNextDispatch unexpected msg", "id", recv.ID, "recv", recv)
	}
	return nil, nil
}
