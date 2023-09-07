package fs2020

import (
	"fmt"
	"os"

	"github.com/grumpypixel/msfs2020-simconnect-go/simconnect"
)

type SimVar struct {
	DefineID simconnect.DWord
	Name     string
	Unit     string
	Value    float64
}

type SimObjectValue struct {
	simconnect.RecvSimObjectDataByType
	Value float64
}

type SimConnectHandler struct {
	simConnect        *simconnect.SimConnect
	simVars           []*SimVar
	simEvents         []*SimVar
	notificationGroup simconnect.DWord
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

	// https://docs.flightsimulator.com/html/Programming_Tools/SimVars/Aircraft_SimVars/Aircraft_Misc_Variables.htm

	simVars := make([]*SimVar, 0)
	nameUnitMapping := map[string]string{
		"AIRSPEED INDICATED":         "knot",
		"INDICATED ALTITUDE":         "feet",
		"PLANE ALTITUDE":             "feet",
		"PLANE ALT ABOVE GROUND":     "feet",
		"GROUND VELOCITY":            "feet",
		"PLANE LATITUDE":             "degrees",
		"PLANE LONGITUDE":            "degrees",
		"HEADING INDICATOR":          "degrees",
		"MAGNETIC COMPASS":           "degrees",
		"PLANE HEADING DEGREES GYRO": "degrees",
	}
	for name, unit := range nameUnitMapping {
		defineID := simconnect.NewDefineID()
		simConnect.AddToDataDefinition(defineID, name, unit, simconnect.DataTypeFloat64)
		simVars = append(simVars, &SimVar{DefineID: defineID, Name: name, Unit: unit})
	}

	notificationGroup := simconnect.NewDefineID()

	simEvents := []*SimVar{
		{Name: "FLAPS_1"},
		{Name: "FLAPS_DOWN"},
		{Name: "FLAPS_UP"},
		{Name: "LANDING_LIGHTS_ON"},
		{Name: "LANDING_LIGHTS_OFF"},
	}
	for _, event := range simEvents {
		event.DefineID = simconnect.NewEventID()
		simConnect.MapClientEventToSimEvent(event.DefineID, event.Name)
		simConnect.AddClientEventToNotificationGroup(notificationGroup, event.DefineID, false)
	}

	return &SimConnectHandler{
		simConnect:        simConnect,
		simVars:           simVars,
		notificationGroup: notificationGroup,
		simEvents:         simEvents,
	}, nil
}

func (s *SimConnectHandler) Close() error {
	return s.simConnect.Close()
}

func (s *SimConnectHandler) RequestDataOnSimObjectType() {
	var simObjectType = simconnect.SimObjectTypeUser
	var radius = simconnect.DWordZero
	for _, simVar := range s.simVars {
		s.simConnect.RequestDataOnSimObjectType(simconnect.NewRequestID(), simVar.DefineID, radius, simObjectType)
	}
	s.simConnect.RequestNotificationGroup(s.notificationGroup)
}

func (s *SimConnectHandler) GetNextDispatch() ([]SimVar, error) {

	ppData, r1, err := s.simConnect.GetNextDispatch()
	if r1 < 0 {
		if uint32(r1) != simconnect.EFail {
			fmt.Printf("GetNextDispatch error: %d %s\n", r1, err)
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
		// recvException := *(*simconnect.RecvException)(ppData)
		// fmt.Println("Something exceptional happened.", recvException.Exception)

	// case SIMCONNECT_RECV_ID_SIMCONNECT_RECV_ID_SYSTEM_STATE:
	case simconnect.RecvIDSystemState:
		// state := (*SIMCONNECT_RECV_SYSTEM_STATE)(pData)
		// handleStateEvent(state)
		fmt.Println("received system state")

	case simconnect.RecvIDEvent:
		fmt.Println("received event")
	// case SIMCONNECT_RECV_ID_SIMCONNECT_RECV_ID_EVENT:
	// evt := (*SIMCONNECT_RECV_EVENT)(pData)
	// handleIDEvent(evt)

	case simconnect.RecvIDSimObjectDataByType:
		vars := []SimVar{}
		data := *(*SimObjectValue)(ppData)
		for _, simVar := range s.simVars {
			if simVar.DefineID == data.DefineID {
				vars = append(vars, SimVar{DefineID: data.DefineID, Name: simVar.Name, Unit: simVar.Unit, Value: data.Value})
				break
			}
		}
		return vars, nil
	default:
		fmt.Println("received unknown state", recv.ID, recv)
	}
	return nil, nil
}
