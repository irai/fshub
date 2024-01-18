package simconnect

import (
	"encoding/binary"
	"log/slog"
	"testing"
)

func TestSimConnectSocket_Connect(t *testing.T) {
	type args struct {
		address string
	}
	tests := []struct {
		name    string
		args    args
		wantErr bool
	}{
		{name: "TestConnect", args: args{address: "127.0.0.1:500"}, wantErr: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := Open(tt.name, tt.args.address)
			if err != nil {
				t.Errorf("SimConnectSocket.Connect() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			defer s.Close()
			b := make([]byte, 1024)
			message, err := s.GetNextDispatch(b)
			if err != nil {
				t.Errorf("SimConnectSocket.GetNextDispatch() error = %v", err)
			}
			if message.Type() != RECV_ID_OPEN {
				t.Errorf("SimConnectSocket.GetNextDispatch() error = %v", message.Type())
			}
			msg := message.ToRecvOpen()
			if msg.ApplicationName != "KittyHawk" {
				t.Errorf("SimConnectSocket.GetNextDispatch() invalid application name = %v", msg.ApplicationName)
			}
			proto := protos[KittyHawk]
			if msg.SimConnectVersionMajor != proto.Major || msg.SimConnectVersionMinor != proto.Minor {
				t.Errorf("SimConnectSocket.GetNextDispatch() invalid simconnect version = %v", msg)
			}

		})
	}
}

func TestSimConnectSocket_Conversion(t *testing.T) {
	b := make([]byte, 4)
	value := int32(-1)
	binary.LittleEndian.PutUint32(b[0:4], uint32(value))
	value2 := int32(binary.LittleEndian.Uint32(b[0:4]))
	if value != value2 {
		t.Errorf("SimConnectSocket.Conversion() error = %v, %v != %v", b, value, value2)
	}
}

func openSimconnect(t *testing.T) *Handler {
	// simconnectAddr := "127.0.0.1:500"
	h, err := Open("test", DefaultAddr)
	if err != nil {
		t.Errorf("SimConnectSocket.Connect() error = %v", err)
		return nil
	}
	b := make([]byte, 1024)
	msg, err := h.GetNextDispatch(b)
	if err != nil {
		t.Errorf("SimConnectSocket.GetNextDispatch() error = %v", err)
		return nil
	}
	if msg.Type() != RECV_ID_OPEN {
		t.Errorf("unexpected packet type  want = %v got = %v", RECV_ID_OPEN, msg.Type())
		return nil
	}
	return h
}

func getFloat64Variable(h *Handler, name string, unit string) (float64, error) {
	id := h.NewDefineID()
	if err := h.AddToDataDefinition(id, name, unit, FLOAT64, 0, SIMCONNECT_UNUSED); err != nil {
		slog.Info("AddToDataDefinition", "error", err)
		return 0, err
	}
	requestID := h.NewRequestID()
	if err := h.RequestDataOnSimObjectType(requestID, id, 0, SIMCONNECT_SIMOBJECT_TYPE_USER); err != nil {
		slog.Info("RequestDataOnSimObjectType", "error", err)
		return 0, err
	}
	b := make([]byte, 1024)
	msg, err := h.GetNextDispatch(b)
	if err != nil {
		slog.Info("GetNextDispatch", "error", err)
		return 0, err
	}
	if msg.Type() != RECV_ID_SIMOBJECT_DATA_BYTYPE {
		slog.Info("unexpected packet type", "want", RECV_ID_SIMOBJECT_DATA_BYTYPE, "got", msg.Type())
		return 0, ErrInvalidMessage
	}
	recv, data := msg.ToRecvSimObjectData()
	if recv.RequestID != requestID {
		return 0, ErrInvalidMessage
	}
	if recv.DefineID != id {
		return 0, ErrInvalidMessage
	}
	f := ToFloat64(data)
	return f, nil
}

func TestSimConnectSocket_CustomObjectDefinition(t *testing.T) {
	h := openSimconnect(t)
	if h == nil {
		return
	}
	objectID := h.NewDefineID()
	type args struct {
		defineID  uint32
		datumName string
		unitName  string
		datumType SimConnectDataType
	}
	tests := []struct {
		name           string
		args           args
		wantErr        bool
		wantPacketType RECV_ID
		wantDefineID   uint32
	}{
		{name: "TestAddToDataDefinition", args: args{defineID: objectID, datumName: "Plane Latitude", unitName: "degrees", datumType: FLOAT64}, wantErr: false, wantPacketType: RECV_ID_SIMOBJECT_DATA_BYTYPE},
		{name: "TestAddToDataDefinition", args: args{defineID: objectID, datumName: "Plane Longitude", unitName: "degrees", datumType: FLOAT64}, wantErr: false, wantPacketType: RECV_ID_SIMOBJECT_DATA_BYTYPE},
		{name: "TestAddToDataDefinition", args: args{defineID: objectID, datumName: "Plane Altitude", unitName: "feet", datumType: FLOAT64}, wantErr: false, wantPacketType: RECV_ID_SIMOBJECT_DATA_BYTYPE},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := h.AddToDataDefinition(tt.args.defineID, tt.args.datumName, tt.args.unitName, tt.args.datumType, 0, SIMCONNECT_UNUSED); (err != nil) != tt.wantErr {
				t.Errorf("SimConnectSocket.AddToDataDefinition() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
	requestID := h.NewRequestID()
	if err := h.RequestDataOnSimObjectType(requestID, objectID, 0, SIMCONNECT_SIMOBJECT_TYPE_USER); err != nil {
		t.Errorf("SimConnectSocket.RequestDataOnSimObjectType() error = %v", err)
	}
	b := make([]byte, 1024)
	msg, err := h.GetNextDispatch(b)
	if err != nil {
		t.Errorf("SimConnectSocket.GetNextDispatch() error = %v", err)
	}
	if msg.Type() != RECV_ID_SIMOBJECT_DATA_BYTYPE {
		t.Errorf("unexpected packet type  got %v want = %v", msg.Type(), RECV_ID_SIMOBJECT_DATA_BYTYPE)
	}
	recv, _ := msg.ToRecvSimObjectData()
	if recv.RequestID != requestID {
		t.Errorf("unexpected define id  got %v want = %v", recv.RequestID, requestID)
	}
	if recv.DefineID != objectID {
		t.Errorf("unexpected groupid  got %v want = %v", recv.DefineID, objectID)
	}
	if recv.DefineCount != 3 {
		t.Errorf("unexpected groupid  got %v want = %v", recv.DefineCount, 3)
	}
}

func TestSimConnectSocket_AddToDataDefinition(t *testing.T) {
	type args struct {
		defineID  uint32
		datumName string
		unitName  string
		datumType SimConnectDataType
	}
	tests := []struct {
		name           string
		args           args
		wantErr        bool
		wantPacketType RECV_ID
		wantDefineID   uint32
	}{
		{name: "Plane Latitude", args: args{defineID: 1, datumName: "Plane Latitude", unitName: "degrees", datumType: FLOAT64}, wantErr: false, wantPacketType: RECV_ID_SIMOBJECT_DATA_BYTYPE},
		{name: "Plane Longitude", args: args{defineID: 2, datumName: "Plane Longitude", unitName: "degrees", datumType: FLOAT64}, wantErr: false, wantPacketType: RECV_ID_SIMOBJECT_DATA_BYTYPE},
		{name: "Plane Altitude", args: args{defineID: 3, datumName: "Plane Altitude", unitName: "feet", datumType: FLOAT64}, wantErr: false, wantPacketType: RECV_ID_SIMOBJECT_DATA_BYTYPE},
		// environment variables
		// https://docs.flightsimulator.com/html/Programming_Tools/Programming_APIs.htm#EnvironmentVariables
		{name: "E variable", args: args{defineID: 4, datumName: "ZULU TIME", unitName: "seconds", datumType: FLOAT64}, wantErr: false, wantPacketType: RECV_ID_SIMOBJECT_DATA_BYTYPE},
		{name: "E variable", args: args{defineID: 5, datumName: "ZULU YEAR", unitName: "number", datumType: FLOAT64}, wantErr: false, wantPacketType: RECV_ID_SIMOBJECT_DATA_BYTYPE},
		{name: "E variable", args: args{defineID: 6, datumName: "ZULU DAY OF WEEK", unitName: "number", datumType: FLOAT64}, wantErr: false, wantPacketType: RECV_ID_SIMOBJECT_DATA_BYTYPE},
		// {name: "E variable", args: args{defineID: 7, datumName: "P:ZULU DAY", unitName: "number", datumType: FLOAT64}, wantErr: false, wantPacketType: RECV_ID_SIMOBJECT_DATA_BYTYPE},
	}
	h := openSimconnect(t)
	if h == nil {
		return
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := h.AddToDataDefinition(tt.args.defineID, tt.args.datumName, tt.args.unitName, tt.args.datumType, 0, SIMCONNECT_UNUSED); (err != nil) != tt.wantErr {
				t.Errorf("SimConnectSocket.AddToDataDefinition() error = %v, wantErr %v", err, tt.wantErr)
			}
			requestID := h.NewRequestID()
			if err := h.RequestDataOnSimObjectType(requestID, tt.args.defineID, 0, SIMCONNECT_SIMOBJECT_TYPE_USER); (err != nil) != tt.wantErr {
				t.Errorf("SimConnectSocket.RequestDataOnSimObjectType() error = %v, wantErr %v", err, tt.wantErr)
			}
			b := make([]byte, 1024)
			msg, err := h.GetNextDispatch(b)
			if err != nil {
				t.Errorf("SimConnectSocket.GetNextDispatch() error = %v", err)
			}
			if msg.Type() != tt.wantPacketType {
				t.Errorf("unexpected packet type  got %v want = %v", msg.Type(), tt.wantPacketType)
			}
			recv, _ := msg.ToRecvSimObjectData()
			if recv.RequestID != requestID {
				t.Errorf("unexpected define id  got %v want = %v", recv.RequestID, requestID)
			}
			if recv.DefineID != tt.args.defineID {
				t.Errorf("unexpected define id  got %v want = %v", recv.DefineID, tt.args.defineID)
			}
			// t.Logf("SimConnectSocket.GetNextDispatch() msg = %v", msg)
		})
	}
}

func TestSimConnectSocket_SubscribeToSystemEvent(t *testing.T) {
	type args struct {
		eventID         uint32
		systemEventName string
	}
	tests := []struct {
		name    string
		args    args
		wantErr bool
	}{
		{name: "SimStart", args: args{eventID: 1, systemEventName: "SimStart"}, wantErr: false},
		{name: "SimStop", args: args{eventID: 2, systemEventName: "SimStop"}, wantErr: false},
		{name: "Pause", args: args{eventID: 3, systemEventName: "Pause"}, wantErr: false},
		{name: "Crashed", args: args{eventID: 4, systemEventName: "Crashed"}, wantErr: false},
		{name: "PositionChanged", args: args{eventID: 5, systemEventName: "PositionChanged"}, wantErr: false},
	}
	h := openSimconnect(t)
	if h == nil {
		return
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := h.SubscribeToSystemEvent(tt.args.eventID, tt.args.systemEventName); (err != nil) != tt.wantErr {
				t.Errorf("SimConnectSocket.SubscribeToSystemEvent() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := h.UnsubscribeFromSystemEvent(tt.args.eventID); (err != nil) != tt.wantErr {
				t.Errorf("SimConnectSocket.UnsubscribeFromSystemEvent() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
	b := make([]byte, 1024)
	msg, err := h.GetNextDispatch(b)
	if err != nil {
		t.Errorf("SimConnectSocket.GetNextDispatch() error = %v", err)
	}
	if msg.Type() != RECV_ID_EVENT {
		t.Errorf("unexpected packet type  got %v want = %v", msg.Type(), RECV_ID_EVENT)
	}
	if _, err := getFloat64Variable(h, "Plane Latitude", "degrees"); err != nil {
		t.Errorf("SimConnectSocket.GetFloat64Variable() error = %v", err)
	}

}

func TestSimConnectSocket_TransmitClientEvent(t *testing.T) {
	type args struct {
		eventID uint32
		event   string
		groupID uint32
		value   uint32
	}
	tests := []struct {
		name    string
		args    args
		wantErr bool
	}{
		{name: "FuelSelector", args: args{eventID: 1, event: "FUEL_SELECTOR_LEFT", value: 1, groupID: 1}, wantErr: false},
		{name: "HeadingBug", args: args{eventID: 2, event: "HEADING_BUG_DEC", value: 1, groupID: 1}, wantErr: false},
		{name: "BeaconLights", args: args{eventID: 3, event: "BEACON_LIGHTS_ON", value: 1, groupID: 1}, wantErr: false},
	}
	h := openSimconnect(t)
	if h == nil {
		return
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := h.MapClientEventToSimEvent(tt.args.eventID, tt.args.event); err != nil {
				t.Errorf("SimConnectSocket.MapClientEventToSimEvent() error = %v, wantErr %v", err, tt.wantErr)
			}
			if err := h.TransmitClientEvent(SIMCONNECT_OBJECT_ID_USER, tt.args.eventID, tt.args.value, GROUP_PRIORITY_HIGHEST, EVENT_FLAG_GROUPID_IS_PRIORITY); (err != nil) != tt.wantErr {
				t.Errorf("SimConnectSocket.TransmitClientEvent() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
	if _, err := getFloat64Variable(h, "Plane Latitude", "degrees"); err != nil {
		t.Errorf("SimConnectSocket.GetFloat64Variable() error = %v", err)
	}
}

func TestSimConnectSocket_NotificationGroupPriority(t *testing.T) {
	h := openSimconnect(t)
	if h == nil {
		return
	}
	groupID := h.NewDefineID()
	type args struct {
		eventID  uint32
		event    string
		groupID  uint32
		value    uint32
		priority uint32
	}
	tests := []struct {
		name    string
		h       *Handler
		args    args
		wantErr bool
	}{
		{name: "FuelSelector", args: args{eventID: h.NewEventID(), event: "FUEL_SELECTOR_LEFT", value: 1, groupID: groupID}, wantErr: false},
		{name: "HeadingBug", args: args{eventID: h.NewEventID(), event: "HEADING_BUG_DEC", value: 1, groupID: groupID}, wantErr: false},
		{name: "BeaconLights", args: args{eventID: h.NewEventID(), event: "BEACON_LIGHTS_ON", value: 1, groupID: groupID}, wantErr: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := h.MapClientEventToSimEvent(tt.args.eventID, tt.args.event); err != nil {
				t.Errorf("SimConnectSocket.MapClientEventToSimEvent() error = %v, wantErr %v", err, tt.wantErr)
			}
			if err := h.AddClientEventToNotificationGroup(groupID, tt.args.eventID, false); err != nil {
				t.Errorf("SimConnectSocket.AddClientEventToNotificationGroup() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
	if err := h.SetNotificationGroupPriority(groupID, GROUP_PRIORITY_HIGHEST); err != nil {
		t.Errorf("SimConnectSocket.SetNotificationGroupPriority() error = %v", err)
	}

	if _, err := getFloat64Variable(h, "Plane Latitude", "degrees"); err != nil {
		t.Errorf("SimConnectSocket.GetFloat64Variable() error = %v", err)
	}
}

func TestHandler_RequestSystemState(t *testing.T) {
	h := openSimconnect(t)
	if h == nil {
		return
	}
	type args struct {
		requestID uint32
		state     string
	}
	tests := []struct {
		name    string
		args    args
		wantErr bool
	}{
		{name: "Sim", args: args{requestID: h.NewRequestID(), state: "Sim"}, wantErr: false},
		{name: "FlightPlan", args: args{requestID: h.NewRequestID(), state: "FlightPlan"}, wantErr: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := h.RequestSystemState(tt.args.requestID, tt.args.state); (err != nil) != tt.wantErr {
				t.Errorf("Handler.RequestSystemState() error = %v, wantErr %v", err, tt.wantErr)
			}
			b := make([]byte, 1024)
			msg, err := h.GetNextDispatch(b)
			if err != nil {
				t.Errorf("SimConnectSocket.GetNextDispatch() error = %v", err)
			}
			if msg.Type() != RECV_ID_SYSTEM_STATE {
				t.Errorf("unexpected packet type  got %v want = %v", msg.Type(), RECV_ID_SYSTEM_STATE)
			}
		})
	}
}
