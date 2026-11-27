package simconnect

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net"
	"sync/atomic"
	"time"
)

// package simconnect implements the simconnect api in pure go using tcp and simconnect native protocol.
// It does not require the simconnect.dll.
//
// Most events and data apis are implemented however Flights and AI apis are not; of the Facilities apis only
// AddToFacilityDefinition and RequestFacilityData are. These should be easy to add if someone has a need.
//
// The go version was inspired by the typescript implementation by Even Rognlien:
// https://github.com/EvenAR/node-simconnect
//
// and the java implementation by Marko Harjula:
// https://github.com/mharj/jsimconnect
//

var (
	ErrInvalidHeader  = errors.New("invalid header")
	ErrMsgTooLong     = errors.New("message too long")
	ErrInvalidMessage = errors.New("invalid message")
	ErrInvalidLen     = errors.New("invalid length")
	ErrNotImplemented = errors.New("not implemented")
)

// DefaulAddress is the default tcp port address for MSFS 2020 simconnect
var DefaultAddr = "127.0.0.1:500"

type Handler struct {
	socket    net.Conn
	packetID  uint32 // sequential packet id
	defineID  uint32 // sequencial object id
	eventID   uint32 // sequential event id
	requestID uint32 // sequential request id
	proto     uint32 // protocol number in each packet header; 0: the package default

	// traffic counters (Counts)
	rxMsgs, rxBytes, txMsgs, txBytes atomic.Uint64
}

// Open: send a request to the Flight Simulator server to open up communications with a new client.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/General/SimConnect_Open.htm
func Open(name string, addr string) (*Handler, error) {
	return OpenWith(name, addr, KittyHawk)
}

// OpenWith is Open with a given protocol (KittyHawk for MSFS 2020 and
// 2024, SunRise for calls only MSFS 2024 has, such as
// RequestAllFacilities). The protocol also sets how the server lays out
// some answers (SunRise airport idents are 9 characters, not 6).
func OpenWith(name, addr, protoName string) (*Handler, error) {
	proto, ok := protos[protoName]
	if !ok || proto.Number == 0 {
		return nil, fmt.Errorf("simconnect: unknown protocol %q", protoName)
	}
	h := &Handler{proto: proto.Number}
	tcpAddr, err := net.ResolveTCPAddr("tcp", addr)
	if err != nil {
		return nil, err
	}

	if h.socket, err = net.DialTCP("tcp", nil, tcpAddr); err != nil {
		return nil, err
	}

	msg := Message(make([]byte, txHeaderLen+256+4+1+3+4+4+4+4))
	msg.setTxHeader(0x01, h.getNextPacketID())                              // bytes 0-16 : standard header (see above)
	putString256(msg[16:], name)                                            // 16 - char[256] : application name (standard 256 bytes long string, padded with zeros)
	binary.LittleEndian.PutUint32(msg[272:272+4], 0)                        // 272 - int32 : handle to windows object - set to 0 if not used
	msg[276] = 0x00                                                         // 276 - char : 0
	copy(msg[277:277+3], []byte(proto.Alias))                               // 277 - char : 'XSF' (ascii character)
	binary.LittleEndian.PutUint32(msg[280:280+4], uint32(proto.Major))      // 280 - int32 : simconnect version major (eg 11)
	binary.LittleEndian.PutUint32(msg[284:284+4], uint32(proto.Minor))      // 284 - int32 : simconnect version minor (eg 0)
	binary.LittleEndian.PutUint32(msg[288:288+4], uint32(proto.BuildMajor)) // 288 - int32 : simconnect build major (eg 62651)
	binary.LittleEndian.PutUint32(msg[292:292+4], uint32(proto.BuildMinor)) // 292 - int32 : simconnect build minor (eg 0)
	if _, err := h.write(msg); err != nil {
		h.socket.Close()
		return nil, err
	}
	return h, nil
}

// Close: Used to request that the communication with the server is ended.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/General/SimConnect_Close.htm
func (h *Handler) Close() error {
	return h.socket.Close()
}

// SetReadDeadline sets the deadline for GetNextDispatch; the zero time
// clears it. Use it to bound the wait for the server's reply to Open.
func (h *Handler) SetReadDeadline(t time.Time) error {
	return h.socket.SetReadDeadline(t)
}

func (h *Handler) NewDefineID() uint32 {
	return atomic.AddUint32(&h.defineID, 1)
}

func (h *Handler) NewRequestID() uint32 {
	return atomic.AddUint32(&h.requestID, 1)
}

func (h *Handler) NewEventID() uint32 {
	return atomic.AddUint32(&h.eventID, 1)
}

func (s *Handler) getNextPacketID() uint32 {
	return atomic.AddUint32(&s.packetID, 1)
}

// GetNextDispatch: Used to process the next SimConnect message received, without the use of a callback function.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/General/SimConnect_GetNextDispatch.htm
func (h *Handler) GetNextDispatch(b []byte) (msg Message, err error) {
	n, err := h.read(b)
	if err != nil {
		return nil, err
	}
	msg = Message(b[:n])
	if msg.Type() == RECV_EXCEPTION {
		slog.Debug("SimConnectSocket.GetNextDispatch", "exception", msg.ToRecvException())
	}
	return msg, nil
}

// RequestSystemState: Used to request information from a number of Flight Simulator system components.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/General/SimConnect_RequestSystemState.htm
func (h *Handler) RequestSystemState(requestID uint32, state string) error {
	msg := Message(make([]byte, 276))
	msg.setTxHeader(0x35, h.getNextPacketID())
	binary.LittleEndian.PutUint32(msg[16:16+4], requestID)
	putString256(msg[20:20+256], state)
	_, err := h.write(msg)
	return err
}

// MapClientEventToSimEvent: Used to associate a client defined event ID with a Flight Simulator event name.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/General/SimConnect_MapClientEventToSimEvent.htm
func (h *Handler) MapClientEventToSimEvent(eventID uint32, eventName string) error {
	msg := Message(make([]byte, 276))
	msg.setTxHeader(0x04, h.getNextPacketID())
	binary.LittleEndian.PutUint32(msg[16:16+4], eventID)
	putString256(msg[20:20+256], eventName)
	_, err := h.write(msg)
	return err
}

// SubscribeToSystemEvent: Used to request that a specific system event is notified to the client.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/General/SimConnect_SubscribeToSystemEvent.htm
func (h *Handler) SubscribeToSystemEvent(eventID uint32, systemEventName string) error {
	msg := Message(make([]byte, 276))
	msg.setTxHeader(0x17, h.getNextPacketID())
	binary.LittleEndian.PutUint32(msg[16:16+4], eventID)
	putString256(msg[20:20+256], systemEventName)
	_, err := h.write(msg)
	return err
}

// SetSystemEventState: Used to turn requests for event information from the server on and off.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/General/SimConnect_SetSystemEventState.htm
func (h *Handler) SetSystemEventState(eventID, state uint32) error {
	if state != 0 {
		state = 1
	}
	msg := Message(make([]byte, 24))
	msg.setTxHeader(0x06, h.getNextPacketID())
	binary.LittleEndian.PutUint32(msg[16:16+4], eventID)
	binary.LittleEndian.PutUint32(msg[20:20+4], state) // 1 or 0
	_, err := h.write(msg)
	return err
}

// UnsubscribeFromSystemEvent: Used to request that notifications are no longer received for the specified system event.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/General/SimConnect_UnsubscribeFromSystemEvent.htm
func (h *Handler) UnsubscribeFromSystemEvent(eventID uint32) error {
	msg := Message(make([]byte, txHeaderLen+4))
	msg.setTxHeader(0x18, h.getNextPacketID())
	binary.LittleEndian.PutUint32(msg[16:16+4], eventID)
	_, err := h.write(msg)
	return err
}

// SetNotificationGroupPriority: Used to set the priority of a notification group.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/General/SimConnect_SetNotificationGroupPriority.htm
func (h *Handler) SetNotificationGroupPriority(groupID, priority uint32) error {
	msg := Message(make([]byte, 24))
	msg.setTxHeader(0x09, h.getNextPacketID())
	binary.LittleEndian.PutUint32(msg[16:16+4], groupID)
	binary.LittleEndian.PutUint32(msg[20:20+4], priority)
	_, err := h.write(msg)
	return err
}

// Text: Displays text to the user. (This function is not currently available for use.)
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/General/SimConnect_Text.htm
func (h *Handler) Text(text string, textType uint32, timeSeconds float32, eventID uint32) error {
	return ErrNotImplemented
}

// Event And Data functions:

// RequestDataOnSimObject: Used to request when the SimConnect client is to receive data values for a specific object.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/Events_And_Data/SimConnect_RequestDataOnSimObject.htm
func (h *Handler) RequestDataOnSimObject(requestID, defineID, objectID, period, flags, origin, interval, limit uint32) error {
	msg := Message(make([]byte, 48))
	msg.setTxHeader(0x0e, h.getNextPacketID())
	binary.LittleEndian.PutUint32(msg[16:16+4], requestID)
	binary.LittleEndian.PutUint32(msg[20:20+4], defineID)
	binary.LittleEndian.PutUint32(msg[24:24+4], objectID)
	binary.LittleEndian.PutUint32(msg[28:28+4], period)
	binary.LittleEndian.PutUint32(msg[32:32+4], flags)
	binary.LittleEndian.PutUint32(msg[36:36+4], origin)
	binary.LittleEndian.PutUint32(msg[40:40+4], interval)
	binary.LittleEndian.PutUint32(msg[44:44+4], limit)
	_, err := h.write(msg)
	return err
}

// RequestDataOnSimObjectType: Used to retrieve information about simulation objects of a given type that are within a specified radius of the user's aircraft.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/Events_And_Data/SimConnect_RequestDataOnSimObjectType.htm
func (h *Handler) RequestDataOnSimObjectType(requestID, defineID, radius, simobjectType uint32) error {
	msg := Message(make([]byte, 32))
	msg.setTxHeader(0x0f, h.getNextPacketID())
	binary.LittleEndian.PutUint32(msg[16:16+4], requestID)
	binary.LittleEndian.PutUint32(msg[20:20+4], defineID)
	binary.LittleEndian.PutUint32(msg[24:24+4], radius)
	binary.LittleEndian.PutUint32(msg[28:28+4], simobjectType)
	_, err := h.write(msg)
	return err
}

// AddClientEventToNotificationGroup: Used to add an individual client defined event to a notification group.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/Events_And_Data/SimConnect_AddClientEventToNotificationGroup.htm
func (h *Handler) AddClientEventToNotificationGroup(groupID, eventID uint32, maskable bool) error {
	_maskable := 0
	if maskable {
		_maskable = 1
	}
	msg := Message(make([]byte, 28))
	msg.setTxHeader(0x07, h.getNextPacketID())
	binary.LittleEndian.PutUint32(msg[16:16+4], groupID)
	binary.LittleEndian.PutUint32(msg[20:20+4], eventID)
	binary.LittleEndian.PutUint32(msg[24:24+4], uint32(_maskable))
	_, err := h.write(msg)
	return err
}

// RemoveClientEvent: Used to remove a client defined event from a notification group.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/Events_And_Data/SimConnect_RemoveClientEvent.htm
func (h *Handler) RemoveClientEvent(groupID, eventID uint32) error {
	msg := Message(make([]byte, 24))
	msg.setTxHeader(0x08, h.getNextPacketID())
	binary.LittleEndian.PutUint32(msg[16:16+4], groupID)
	binary.LittleEndian.PutUint32(msg[20:20+4], eventID)
	_, err := h.write(msg)
	return err
}

// TransmitClientEvent: Used to request that the Flight Simulator server transmit to all SimConnect clients the specified client event.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/Events_And_Data/SimConnect_TransmitClientEvent.htm
func (h *Handler) TransmitClientEvent(objectID uint32, eventID uint32, data uint32, groupID uint32, flags uint32) error {
	msg := Message(make([]byte, 36))
	msg.setTxHeader(0x05, h.getNextPacketID())
	binary.LittleEndian.PutUint32(msg[16:16+4], objectID)
	binary.LittleEndian.PutUint32(msg[20:20+4], eventID)
	binary.LittleEndian.PutUint32(msg[24:24+4], data)
	binary.LittleEndian.PutUint32(msg[28:28+4], groupID)
	binary.LittleEndian.PutUint32(msg[32:32+4], flags)
	_, err := h.write(msg)
	return err
}

// TransmitClientEventEx1: This function is specifically designed to permit the sending of multiple parameters for the key event (up to five),
// unlike the SimConnect_TransmitClientEvent which only permits one.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/Events_And_Data/SimConnect_TransmitClientEvent_EX1.htm
func (h *Handler) TransmitClientEventEx1(objectID uint32, eventID uint32, groupID uint32, flags uint32, data1, data2, data3, data4, data5 uint32) error {
	msg := Message(make([]byte, 52))
	msg.setTxHeader(0x44, h.getNextPacketID())
	binary.LittleEndian.PutUint32(msg[16:16+4], objectID)
	binary.LittleEndian.PutUint32(msg[20:20+4], eventID)
	binary.LittleEndian.PutUint32(msg[24:24+4], groupID)
	binary.LittleEndian.PutUint32(msg[28:28+4], flags)
	binary.LittleEndian.PutUint32(msg[32:32+4], data1)
	binary.LittleEndian.PutUint32(msg[36:36+4], data2)
	binary.LittleEndian.PutUint32(msg[40:40+4], data3)
	binary.LittleEndian.PutUint32(msg[44:44+4], data4)
	binary.LittleEndian.PutUint32(msg[48:48+4], data5)
	_, err := h.write(msg)
	return err
}

// MapClientDataNameToID: Used to associate an ID with a named client date area.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/Events_And_Data/SimConnect_MapClientDataNameToID.htm
func (h *Handler) MapClientDataNameToID(clientDataName string, clientDataID uint32) error {
	msg := Message(make([]byte, 16+256+4))
	msg.setTxHeader(0x37, h.getNextPacketID())
	putString256(msg[16:16+256], clientDataName)
	binary.LittleEndian.PutUint32(msg[16+256:16+256+4], clientDataID)
	_, err := h.write(msg)
	return err
}

// RequestClientData: Used to request that the data in an area created by another client be sent to this client.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/Events_And_Data/SimConnect_RequestClientData.htm
func (h *Handler) RequestClientData(clientDataID, requestID, defineID, period, flags, origin, interval, limit uint32) error {
	msg := Message(make([]byte, 48))
	msg.setTxHeader(0x3b, h.getNextPacketID())
	binary.LittleEndian.PutUint32(msg[16:16+4], clientDataID)
	binary.LittleEndian.PutUint32(msg[20:20+4], requestID)
	binary.LittleEndian.PutUint32(msg[24:24+4], defineID)
	binary.LittleEndian.PutUint32(msg[28:28+4], period)
	binary.LittleEndian.PutUint32(msg[32:32+4], flags)
	binary.LittleEndian.PutUint32(msg[36:36+4], origin)
	binary.LittleEndian.PutUint32(msg[40:40+4], interval)
	binary.LittleEndian.PutUint32(msg[44:44+4], limit)
	_, err := h.write(msg)
	return err
}

// CreateClientData: Used to request the creation of a reserved data area for this client.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/Events_And_Data/SimConnect_CreateClientData.htm
func (h *Handler) CreateClientData(clientDataID, size, flags uint32) error {
	if flags != 0 {
		flags = 1
	}
	msg := Message(make([]byte, 28))
	msg.setTxHeader(0x38, h.getNextPacketID())
	binary.LittleEndian.PutUint32(msg[16:16+4], clientDataID)
	binary.LittleEndian.PutUint32(msg[20:20+4], size)
	binary.LittleEndian.PutUint32(msg[24:24+4], flags) // readonly 1 or zero
	_, err := h.write(msg)
	return err
}

// AddToClientDataDefinition: Used to add an offset and a size in bytes, or a type, to a client data definition.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/Events_And_Data/SimConnect_AddToClientDataDefinition.htm
func (h *Handler) AddToClientDataDefinition(defineID, offset, sizeOrType uint32, epsilon float32, datumID uint32) error {
	msg := Message(make([]byte, 36))
	msg.setTxHeader(0x39, h.getNextPacketID())
	binary.LittleEndian.PutUint32(msg[16:16+4], defineID)
	binary.LittleEndian.PutUint32(msg[20:20+4], offset)
	binary.LittleEndian.PutUint32(msg[24:24+4], sizeOrType)
	binary.LittleEndian.PutUint32(msg[28:28+4], math.Float32bits(epsilon))
	binary.LittleEndian.PutUint32(msg[32:32+4], datumID)
	_, err := h.write(msg)
	return err

}

// AddToDataDefinition: Used to add a Flight Simulator simulation variable name to a client defined object definition.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/Events_And_Data/SimConnect_AddToDataDefinition.htm
func (h *Handler) AddToDataDefinition(defineID uint32, datumName string, unitName string, datumType SimConnectDataType, fEpisolon float32, datumID uint32) error {
	msg := Message(make([]byte, 544))
	msg.setTxHeader(0x0c, h.getNextPacketID())
	binary.LittleEndian.PutUint32(msg[16:16+4], defineID)
	putString256(msg[20:20+256], datumName)
	putString256(msg[276:276+256], unitName)
	binary.LittleEndian.PutUint32(msg[532:532+4], uint32(datumType))
	binary.LittleEndian.PutUint32(msg[536:536+4], math.Float32bits(fEpisolon))
	binary.LittleEndian.PutUint32(msg[540:540+4], datumID)
	_, err := h.write(msg)
	return err

}

// SetClientData: Used to write one or more units of data to a client data area.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/Events_And_Data/SimConnect_SetClientData.htm
func (h *Handler) SetClientData(clientDataID, defineID, flags uint32, b []byte) error {
	msg := Message(make([]byte, 16+20+uint32(len(b))))
	msg.setTxHeader(0x3c, h.getNextPacketID())
	binary.LittleEndian.PutUint32(msg[16:16+4], clientDataID)
	binary.LittleEndian.PutUint32(msg[20:20+4], defineID)
	binary.LittleEndian.PutUint32(msg[24:24+4], flags)
	binary.LittleEndian.PutUint32(msg[28:28+4], 0)
	binary.LittleEndian.PutUint32(msg[32:32+4], uint32(len(b)))
	copy(msg[36:], b)
	_, err := h.write(msg)
	return err

}

// SetDataOnSimObject: Used to make changes to the data properties of an object.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/Events_And_Data/SimConnect_SetDataOnSimObject.htm
func (h *Handler) SetDataOnSimObject(defineID, objectID, flags, arrayCount, cbUnitSize uint32, b []byte) error {
	if arrayCount*cbUnitSize != uint32(len(b)) {
		return ErrInvalidLen
	}
	msg := Message(make([]byte, 16+20+uint32(len(b))))
	msg.setTxHeader(0x10, h.getNextPacketID())
	binary.LittleEndian.PutUint32(msg[16:16+4], defineID)
	binary.LittleEndian.PutUint32(msg[20:20+4], objectID)
	binary.LittleEndian.PutUint32(msg[24:24+4], DATA_REQUEST_FLAG_DEFAULT)
	binary.LittleEndian.PutUint32(msg[28:28+4], arrayCount)
	binary.LittleEndian.PutUint32(msg[32:32+4], cbUnitSize)
	copy(msg[36:], b)
	_, err := h.write(msg)
	return err
}

// ClearClientDataDefinition: Used to clear the definition of the specified client data.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/Events_And_Data/SimConnect_ClearClientDataDefinition.htm
func (h *Handler) ClearClientDataDefinition(defineID uint32) error {
	// SimConnect_ClearClientDataDefinition(
	//  HANDLE hSimConnect,
	//  SIMCONNECT_CLIENT_DATA_DEFINITION_ID DefineID)

	return ErrNotImplemented

}

// ClearDataDefinition: Used to remove all simulation variables from a client defined object.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/Events_And_Data/SimConnect_ClearDataDefinition.htm
func (h *Handler) ClearDataDefinition(defineID uint32) error {
	msg := Message(make([]byte, 20))
	msg.setTxHeader(0x3a, h.getNextPacketID())
	binary.LittleEndian.PutUint32(msg[16:16+4], defineID)
	_, err := h.write(msg)
	return err
}

// MapInputEventToClientEvent: Used to connect input events (such as keystrokes, joystick or mouse movements) with the sending of appropriate event notifications.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/Events_And_Data/SimConnect_MapInputEventToClientEvent.htm
func (h *Handler) MapInputEventToClientEvent(groupID uint32, inputDefinition string, downEventID, downValue, upEventID, upValue, maskable uint32) error {
	if maskable != 0 {
		maskable = 1
	}
	msg := Message(make([]byte, 296))
	msg.setTxHeader(0x4d, h.getNextPacketID())
	binary.LittleEndian.PutUint32(msg[16:16+4], groupID)
	putString256(msg[20:20+256], inputDefinition)
	binary.LittleEndian.PutUint32(msg[276:276+4], downEventID)
	binary.LittleEndian.PutUint32(msg[280:280+4], downValue)
	binary.LittleEndian.PutUint32(msg[284:284+4], upEventID)
	binary.LittleEndian.PutUint32(msg[288:288+4], upValue)
	binary.LittleEndian.PutUint32(msg[292:292+4], maskable)
	_, err := h.write(msg)
	return err

}

// RequestNotificationGroup: Used to request events from a notification group when the simulation is in Dialog Mode.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/Events_And_Data/SimConnect_RequestNotificationGroup.htm
func (h *Handler) RequestNotificationGroup(groupID, reserved, flags uint32) error {
	msg := Message(make([]byte, 28))
	msg.setTxHeader(0x0b, h.getNextPacketID())
	binary.LittleEndian.PutUint32(msg[16:16+4], groupID)
	binary.LittleEndian.PutUint32(msg[20:20+4], reserved)
	binary.LittleEndian.PutUint32(msg[24:24+4], flags)
	_, err := h.write(msg)
	return err

}

// ClearInputGroup: Used to remove all the input events from a specified input group object.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/Events_And_Data/SimConnect_ClearInputGroup.htm
func (h *Handler) ClearInputGroup(groupID uint32) error {
	// SimConnect_ClearInputGroup(
	//  HANDLE hSimConnect,
	//  SIMCONNECT_INPUT_GROUP_ID GroupID)

	return ErrNotImplemented
}

// ClearNotificationGroup: Used to remove all the client defined events from a notification group.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/Events_And_Data/SimConnect_ClearNotificationGroup.htm
func (h *Handler) ClearNotificationGroup(groupID uint32) error {
	msg := Message(make([]byte, 20))
	msg.setTxHeader(0x0a, h.getNextPacketID())
	binary.LittleEndian.PutUint32(msg[16:16+4], groupID)
	_, err := h.write(msg)
	return err
}

// RequestReservedKey: Used to request a specific keyboard TAB-key combination applies only to this client.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/Events_And_Data/SimConnect_RequestReservedKey.htm
func (h *Handler) RequestReservedKey(eventID uint32, keyChoice1, keyChoice2, keyChoice3 string) error {
	// SimConnect_RequestReservedKey(
	//  HANDLE hSimConnect,
	//  SIMCONNECT_CLIENT_EVENT_ID EventID,
	//  const char * szKeyChoice1 = "",
	//  const char * szKeyChoice2 = "",
	//  const char * szKeyChoice3 = "")
	return ErrNotImplemented
}

// SimConnect_SetInputGroupPriority: Used to set the priority for a specified input group object.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/Events_And_Data/SimConnect_SetInputGroupPriority.htm
func (h *Handler) SetInputGroupPriority(groupID, priority uint32) error {
	// SimConnect_SetInputGroupPriority(
	//  HANDLE hSimConnect,
	//  SIMCONNECT_INPUT_GROUP_ID GroupID,
	//  uint32 uPriority)

	return ErrNotImplemented
}

// SimConnect_SetInputGroupState: Used to turn requests for input event information from the server on and off.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/Events_And_Data/SimConnect_SetInputGroupState.htm
func (h *Handler) SetInputGroupState(groupID, state uint32) error {
	// SimConnect_SetInputGroupState(
	//  HANDLE hSimConnect,
	//  SIMCONNECT_INPUT_GROUP_ID GroupID,
	//  uint32 dwState)

	return ErrNotImplemented

}

// SimConnect_RemoveInputEvent: Used to remove an input event from a specified input group object.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/Events_And_Data/SimConnect_RemoveInputEvent.htm
func (h *Handler) RemoveInputEvent(groupID uint32, inputDefinition string) error {
	// SimConnect_RemoveInputEvent(
	//  HANDLE hSimConnect,
	//  SIMCONNECT_INPUT_GROUP_ID GroupID,
	//  const char * szInputDefinition)
	return ErrNotImplemented
}

// AI Object functions:

// SimConnect_AICreateEnrouteATCAircraft: Used to create an AI controlled aircraft that is about to start or is already underway on its flight plan.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/AI_Object/SimConnect_AICreateEnrouteATCAircraft.htm
func (h *Handler) AICreateEnrouteATCAircraft(containerTitle, tailNumber string, flightNumber int, flightPlanPath string, flightPlanPosition float64, touchAndGo bool, requestID uint32) error {
	// SimConnect_AICreateEnrouteATCAircraft(
	//  HANDLE hSimConnect,
	//  const char * szContainerTitle,
	//  const char * szTailNumber,
	//  int iFlightNumber,
	//  const char * szFlightPlanPath,
	//  double dFlightPlanPosition,
	//  BOOL bTouchAndGo,
	//  SIMCONNECT_DATA_REQUEST_ID RequestID)
	return ErrNotImplemented
}

// SimConnect_AICreateNonATCAircraft: Used to create an aircraft that is not flying under ATC control (so is typically flying under VFR rules).
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/AI_Object/SimConnect_AICreateNonATCAircraft.htm
func (h *Handler) AICreateNonATCAircraft(containerTitle, tailNumber string, initPos InitPosition, requestID uint32) error {
	// SimConnect_AICreateNonATCAircraft(
	//  HANDLE hSimConnect,
	//  const char * szContainerTitle,
	//  const char * szTailNumber,
	//  SIMCONNECT_DATA_INITPOSITION InitPos,
	//  SIMCONNECT_DATA_REQUEST_ID RequestID)
	return ErrNotImplemented
}

// SimConnect_AICreateParkedATCAircraft: Used to create an AI controlled aircraft that is currently parked and does not have a flight plan.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/AI_Object/SimConnect_AICreateParkedATCAircraft.htm
func (h *Handler) AICreateParkedATCAircraft(containerTitle, tailNumber, airportID string, requestID uint32) error {
	// TODO: SimConnect_AICreateParkedATCAircraft(
	//  HANDLE hSimConnect,
	//  const char * szContainerTitle,
	//  const char * szTailNumber,
	//  const char * szAirportID,
	//  SIMCONNECT_DATA_REQUEST_ID RequestID)
	return ErrNotImplemented
}

type InitPosition struct {
	TBD float64 // to be done
}

// SimConnect_AICreateSimulatedObject: Used to create AI controlled objects other than aircraft.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/AI_Object/SimConnect_AICreateSimulatedObject.htm
func (h *Handler) AICreateSimulatedObject(containerTitle string, initPos InitPosition, requestID uint32) error {
	// SimConnect_AICreateSimulatedObject(
	//  HANDLE hSimConnect,
	//  const char * szContainerTitle,
	//  SIMCONNECT_DATA_INITPOSITION InitPos,
	//  SIMCONNECT_DATA_REQUEST_ID RequestID)
	return ErrNotImplemented
}

// SimConnect_AIReleaseControl: Used to clear the AI control of a simulated object, typically an aircraft, in order for it to be controlled by a SimConnect client.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/AI_Object/SimConnect_AIReleaseControl.htm
func (h *Handler) AIReleaseControl(objectID, requestID uint32) error {
	// SimConnect_AIReleaseControl(
	//  HANDLE hSimConnect,
	//  SIMCONNECT_OBJECT_ID ObjectID,
	//  SIMCONNECT_DATA_REQUEST_ID RequestID)
	return ErrNotImplemented
}

// SimConnect_AIRemoveObject: Used to remove any object created by the client using one of the AI creation functions.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/AI_Object/SimConnect_AIRemoveObject.htm
func (h *Handler) AIRemoveObject(objectID, requestID uint32) error {
	// SimConnect_AIRemoveObject(
	//  HANDLE hSimConnect,
	//  SIMCONNECT_OBJECT_ID ObjectID,
	//  SIMCONNECT_DATA_REQUEST_ID RequestID)
	return ErrNotImplemented
}

// SimConnect_AISetAircraftFlightPlan: Used to set or change the flight plan of an AI controlled aircraft.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/AI_Object/SimConnect_AISetAircraftFlightPlan.htm
func (h *Handler) AISetAircraftFlightPlan(objectID, requestID uint32, flightPlanPath string) error {
	// SimConnect_AISetAircraftFlightPlan(
	//  HANDLE hSimConnect,
	//  SIMCONNECT_OBJECT_ID ObjectID,
	//  const char * szFlightPlanPath,
	//  SIMCONNECT_DATA_REQUEST_ID RequestID)
	return ErrNotImplemented
}

// Flights functions:

// SimConnect_FlightLoad: Used to load an existing flight file.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/Flights/SimConnect_FlightLoad.htm
func (h *Handler) FlightLoad(fileName string) error {
	// SimConnect_FlightLoad(
	//  HANDLE hSimConnect,
	//  const char * szFileName)
	return ErrNotImplemented
}

// SimConnect_FlightSave: Used to save the current state of a flight to a flight file.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/Flights/SimConnect_FlightSave.htm
func (h *Handler) FlightSave(fileName, title, description string, flags uint32) error {
	// SimConnect_FlightSave(
	//  HANDLE hSimConnect,
	//  const char * szFileName,
	//  const char * szTitle,
	//  const char * szDescription,
	//  uint32 Flags)
	return ErrNotImplemented
}

// SimConnect_FlightPlanLoad: Used to load an existing flight plan.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/Flights/SimConnect_FlightPlanLoad.htm
// (fileName: .PLN file format, no extension)
func (h *Handler) FlightPlanLoad(fileName string) error {
	// SimConnect_FlightPlanLoad(
	// HANDLE hSimConnect,
	// const char * szFileName)  MAX_PATH (260) chars
	if len(fileName) >= 260 {
		return fmt.Errorf("simconnect: flight plan path longer than 259 bytes: %q", fileName)
	}
	msg := Message(make([]byte, 16+260))
	msg.setTxHeader(0x3f, h.getNextPacketID())
	copy(msg[16:16+260], fileName)
	_, err := h.write(msg)
	return err
}

// SimConnect_GetLastSentPacketID: Returns the ID of the last packet sent to the SimConnect server.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/Debug/SimConnect_GetLastSentPacketID.htm
func (h *Handler) GetLastSentPacketID() uint32 {
	return atomic.LoadUint32(&h.packetID)
}

// Facilities

// SimConnect_RequestFacilitesList: Request a list of all the facilities of a given type currently held in the facilities cache.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/Facilities/SimConnect_RequestFacilitesList.htm
func (h *Handler) RequestFacilitiesList(facilityListType, requestID uint32) error {
	// SimConnect_RequestFacilitiesList(
	// 	HANDLE hSimConnect,
	// 	SIMCONNECT_FACILITY_LIST_TYPE type,
	// 	SIMCONNECT_DATA_REQUEST_ID RequestID)
	return ErrNotImplemented
}

// RequestAllFacilities asks for every facility of a type in the world
// (FACILITY_LIST_TYPE_AIRPORT ...), whatever its distance. MSFS 2024 only:
// open the handler with the SunRise protocol. The answer comes as several
// RECV_AIRPORT_LIST (VOR, NDB, WAYPOINT) messages; see ToRecvAirportList.
// The packet type (0x5e) and field order follow node-simconnect (MIT).
// https://docs.flightsimulator.com/msfs2024/retail/programming-apis/simconnect/api-reference/facilities/simconnect_requestallfacilities/
func (h *Handler) RequestAllFacilities(listType, requestID uint32) error {
	msg := Message(make([]byte, txHeaderLen+4+4))
	msg.setTxHeader(0x5e, h.getNextPacketID())
	binary.LittleEndian.PutUint32(msg[16:16+4], listType)
	binary.LittleEndian.PutUint32(msg[20:20+4], requestID)
	_, err := h.write(msg)
	return err
}

// Input events

// EnumerateInputEvents asks for the user aircraft's input events (the B:
// events of its MSFS 2024 behaviours). They come as one or more
// RECV_ENUMERATE_INPUT_EVENTS messages; see ToRecvInputEvents. The packet
// type (0x4f) is the call's place in the SDK's SimConnect.h minus 4, as for
// the calls above from RequestSystemState on; checked live in MSFS 2024.
// https://docs.flightsimulator.com/msfs2024/html/6_Programming_APIs/SimConnect/API_Reference/InputEvents/SimConnect_EnumerateInputEvents.htm
func (h *Handler) EnumerateInputEvents(requestID uint32) error {
	msg := Message(make([]byte, txHeaderLen+4))
	msg.setTxHeader(0x4f, h.getNextPacketID())
	binary.LittleEndian.PutUint32(msg[16:16+4], requestID)
	_, err := h.write(msg)
	return err
}

// EnumerateInputEventParams asks for the parameters of the input event with
// hash (from ToRecvInputEvents). The answer is a
// RECV_ENUMERATE_INPUT_EVENT_PARAMS message; see ToRecvInputEventParams.
// Packet type 0x54, found as for EnumerateInputEvents.
func (h *Handler) EnumerateInputEventParams(hash uint64) error {
	msg := Message(make([]byte, txHeaderLen+8))
	msg.setTxHeader(0x54, h.getNextPacketID())
	binary.LittleEndian.PutUint64(msg[16:16+8], hash)
	_, err := h.write(msg)
	return err
}

// SimConnect_SubscribeToFacilities: Used to request notifications when a facility of a certain type is added to the facilities cache.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/Facilities/SimConnect_SubscribeToFacilities.htm
func (h *Handler) SubscribeToFacilities(facilityListType, requestID uint32) error {
	// SimConnect_SubscribeToFacilities(
	// 	HANDLE hSimConnect,
	// 	SIMCONNECT_FACILITY_LIST_TYPE type,
	// 	SIMCONNECT_DATA_REQUEST_ID RequestID)
	return ErrNotImplemented
}

// SimConnect_UnsubscribeToFacilities: Used to request that notifications of additions to the facilities cache are not longer sent.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/Facilities/SimConnect_UnsubscribeToFacilities.htm
func (h *Handler) UnsubscribeToFacilities(facilityListType uint32) error {
	// SimConnect_UnsubscribeToFacilities(
	// 	HANDLE hSimConnect,
	// 	SIMCONNECT_FACILITY_LIST_TYPE type)
	return ErrNotImplemented
}

// AddToFacilityDefinition: adds a field (or an "OPEN X" / "CLOSE X" marker
// for a child struct) to a facility data definition.
// https://docs.flightsimulator.com/msfs2024/retail/programming-apis/simconnect/api-reference/facilities/simconnect_addtofacilitydefinition/
func (h *Handler) AddToFacilityDefinition(defineID uint32, fieldName string) error {
	msg := Message(make([]byte, txHeaderLen+4+256))
	msg.setTxHeader(0x45, h.getNextPacketID())
	binary.LittleEndian.PutUint32(msg[16:16+4], defineID)
	putString256(msg[20:20+256], fieldName)
	_, err := h.write(msg)
	return err
}

// RequestFacilityData: requests the data of one facility (airport, VOR, NDB
// or waypoint ICAO ident, optional region) using a facility definition. The
// server answers with one RECV_FACILITY_DATA per struct, then
// RECV_FACILITY_DATA_END.
// https://docs.flightsimulator.com/msfs2024/retail/programming-apis/simconnect/api-reference/facilities/simconnect_requestfacilitydata/
func (h *Handler) RequestFacilityData(defineID, requestID uint32, icao, region string) error {
	msg := Message(make([]byte, txHeaderLen+4+4+16+4))
	msg.setTxHeader(0x46, h.getNextPacketID())
	binary.LittleEndian.PutUint32(msg[16:16+4], defineID)
	binary.LittleEndian.PutUint32(msg[20:20+4], requestID)
	copy(msg[24:24+15], icao)  // char[16], zero terminated
	copy(msg[40:40+3], region) // char[4]
	_, err := h.write(msg)
	return err
}

// Menu functions:

// SimConnect_MenuAddItem is mentioned in the docs but there is no further description
// see https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/SimConnect_API_Reference.htm
func (h *Handler) MenuAddItem(menuItem string, menuEventID, data uint32) error {
	// SimConnect_MenuAddItem(
	//  HANDLE hSimConnect,
	//  const char * szMenuItem,
	//  SIMCONNECT_CLIENT_EVENT_ID MenuEventID,
	//  uint32 dwData)
	return ErrNotImplemented
}

// SimConnect_MenuAddSubItem is mentioned in the docs but there is no further description
// see https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/SimConnect_API_Reference.htm
func (h *Handler) MenuAddSubItem(menuEventID uint32, menuItem string, subMenuEventID, data uint32) error {
	// SimConnect_MenuAddSubItem(
	//  HANDLE hSimConnect,
	//  SIMCONNECT_CLIENT_EVENT_ID MenuEventID,
	//  const char * szMenuItem,
	//  SIMCONNECT_CLIENT_EVENT_ID SubMenuEventID,
	//  uint32 dwData)
	return ErrNotImplemented
}

// SimConnect_MenuDeleteItem is mentioned in the docs but there is no further description
// see https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/SimConnect_API_Reference.htm
func (h *Handler) MenuDeleteItem(menuEventID uint32) error {
	// SimConnect_MenuDeleteItem(
	//  HANDLE hSimConnect,
	//  SIMCONNECT_CLIENT_EVENT_ID MenuEventID)
	return ErrNotImplemented
}

// SimConnect_MenuDeleteSubItem is mentioned in the docs but there is no further description
// see https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/SimConnect_API_Reference.htm
func (h *Handler) MenuDeleteSubItem(menuEventID, subMenuEventID uint32) error {
	// SimConnect_MenuDeleteSubItem(
	//  HANDLE hSimConnect,
	//  SIMCONNECT_CLIENT_EVENT_ID MenuEventID,
	//  const SIMCONNECT_CLIENT_EVENT_ID SubMenuEventID)
	return ErrNotImplemented
}

// SimConnect_CameraSetRelative6DOF is not documented (see SimConnect.h)
func (h *Handler) CameraSetRelative6DOF(deltaX, deltaY, deltaZ, pitchDeg, bankDeg, headingDeg float64) error {
	// SimConnect_CameraSetRelative6DOF(
	// 	HANDLE hSimConnect,
	// 	float fDeltaX,
	// 	float fDeltaY,
	// 	float fDeltaZ,
	// 	float fPitchDeg,
	// 	float fBankDeg,
	// 	float fHeadingDeg)
	return ErrNotImplemented
}

// SimConnect_SetSystemState is not documented (see SimConnect.h)
func (h *Handler) SetSystemState(state string, integerValue uint32, floatValue float32, stringValue string) error {
	// SimConnect_SetSystemState(
	//  HANDLE hSimConnect,
	//  const char * szState,
	//  uint32 dwInteger,
	//  float fFloat,
	//  const char * szString)

	return ErrNotImplemented
}

func (s *Handler) read(b []byte) (n int, err error) {
	if len(b) < rxHeaderLen {
		return 0, ErrMsgTooLong
	}

	// TCP may deliver a message in several pieces (facility data comes in
	// bursts of hundreds of messages): read whole header and body.
	if n, err = io.ReadFull(s.socket, b[:rxHeaderLen]); err != nil {
		return n, err
	}

	msg := Message(b)
	if msg.Size() < rxHeaderLen {
		return n, ErrInvalidHeader
	}
	if len(b) < int(msg.Size()) {
		return n, ErrMsgTooLong
	}

	if n, err = io.ReadFull(s.socket, b[rxHeaderLen:msg.Size()]); err != nil {
		return n, err
	}

	if n+rxHeaderLen != int(msg.Size()) {
		return n, ErrInvalidMessage
	}
	msg = Message(b[:msg.Size()])
	s.rxMsgs.Add(1)
	s.rxBytes.Add(uint64(msg.Size()))
	return int(msg.Size()), nil
}

// Counts returns the messages and bytes received from and sent to the
// simulator since Open. fshub shows them as rates, to measure its load on
// the simulator.
func (s *Handler) Counts() (rxMsgs, rxBytes, txMsgs, txBytes uint64) {
	return s.rxMsgs.Load(), s.rxBytes.Load(), s.txMsgs.Load(), s.txBytes.Load()
}

func (s *Handler) write(b []byte) (n int, err error) {
	msg := Message(b)
	if len(b) < txHeaderLen || msg.Size() != uint32(len(b)) {
		return 0, ErrInvalidLen
	}
	if s.proto != 0 {
		binary.LittleEndian.PutUint32(msg[4:8], s.proto)
	}
	s.txMsgs.Add(1)
	s.txBytes.Add(uint64(len(b)))
	return s.socket.Write(msg)
}
