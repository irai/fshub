package simconnect

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
)

const (
	txHeaderLen = 16
	rxHeaderLen = 12
)

// Message provides access to 12 byte simconnect packet using a slice to prevent copying.
type Message []byte

func (m Message) Size() uint32  { return uint32(binary.LittleEndian.Uint32(m[:4])) }
func (m Message) Proto() uint32 { return uint32(binary.LittleEndian.Uint32(m[4:8])) }
func (m Message) Type() RECV_ID { return RECV_ID(binary.LittleEndian.Uint32(m[8:12])) & 0x0fffffff }
func (m Message) Data() []byte  { return m[rxHeaderLen:] }

func (m Message) String() string {
	return fmt.Sprintf("SimConnectMessage{Size: %d, ProtocolVersion: %d, Type: %d, dataLen %v, Data: %v}", m.Size(), m.Proto(), m.Type(), len(m.Data()), m.Data())
}

func (m Message) setTxHeader(typeID uint32, packetID uint32) {
	binary.LittleEndian.PutUint32(m[:4], uint32(len(m)))          // 0 - int32 : total size in bytes of the packet (including header)
	binary.LittleEndian.PutUint32(m[4:8], protocol)               // 4 - int32 : protocol version. 0x2 for FSX original release; 0x3 for SP1, 0x4 for SP2
	binary.LittleEndian.PutUint32(m[8:12], (0xf0000000 | typeID)) // 8 - int32 : packet type ID. Each function of the library has a predefined type, usually numbered from 1 to 0x3F. The type is sent OR'ed with 0xF0000000 (unknown meaning).
	binary.LittleEndian.PutUint32(m[12:16], packetID)             // 12 - int32 : each packet has an unique identifier, which is used to identify erroneous requests when the server sends back an exception. Generally a sequence number.
}

// cstringToString converts a null terminated C string to a go string
func cstringToString(cstr []byte) string {
	b, _, _ := bytes.Cut(cstr, []byte{0x00})
	return string(b)
}

func putString256(buf []byte, str string) {
	copy(buf, str)
	for i := len(str); i < 256; i++ {
		buf[i] = 0
	}
}

// Header is the base header for all messages exchanged with the simconnect server.
type Header struct {
	Size  uint32 // record size
	Proto uint32 // protocol version
	Type  uint32 // see SIMCONNECT_RECV_ID
}

func msgToHeader(b []byte) Header {
	return Header{
		Size:  binary.LittleEndian.Uint32(b[:4]),
		Proto: binary.LittleEndian.Uint32(b[4:8]),
		Type:  binary.LittleEndian.Uint32(b[8:12]),
	}
}

// RecvException is used with the SIMCONNECT_EXCEPTION enumeration type to return information on an error that has occurred.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/Structures_And_Enumerations/SIMCONNECT_RECV_EXCEPTION.htm
type RecvException struct {
	Header
	Exception uint32 // SIMCONNECT_EXCEPTION
	SendID    uint32 // SimConnect_GetLastSentPacketID
	Index     uint32 // index of parameter that was source of error
}

func MessageToRecvException(b []byte) RecvException {
	return RecvException{
		Header:    msgToHeader(b),
		Exception: uint32(binary.LittleEndian.Uint32(b[12 : 12+4])),
		SendID:    uint32(binary.LittleEndian.Uint32(b[16 : 16+4])),
		Index:     uint32(binary.LittleEndian.Uint32(b[20 : 20+4])),
	}
}

// RecvSimObjectData will be received by the client after a successful call to SimConnect_RequestDataOnSimObject or SimConnect_RequestDataOnSimObjectType.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/Structures_And_Enumerations/SIMCONNECT_RECV_SIMOBJECT_DATA.htm
type RecvSimObjectData struct {
	Header
	RequestID   uint32
	ObjectID    uint32
	DefineID    uint32
	Flags       uint32 // SIMCONNECT_DATA_REQUEST_FLAG
	EntryNumber uint32 // if multiple objects returned, this is number <entrynumber> out of <outof>
	OutOf       uint32 // note: starts with 1, not 0
	DefineCount uint32 // data count (number of datums, *not* byte count)
	// SIMCONNECT_DATAV(dwData, dwDefineID); // data begins here, dwDefineCount data items
}

// MessageToRecvSimObjectData converts a byte slice to a RecvSimObjectData struct and
// return a slice to the variable data output.
func MessageToRecvSimObjectData(b []byte) (m RecvSimObjectData, data []byte) {
	m = RecvSimObjectData{
		Header:      msgToHeader(b),
		RequestID:   binary.LittleEndian.Uint32(b[12 : 12+4]),
		ObjectID:    binary.LittleEndian.Uint32(b[16 : 16+4]),
		DefineID:    binary.LittleEndian.Uint32(b[20 : 20+4]),
		Flags:       binary.LittleEndian.Uint32(b[24 : 24+4]),
		EntryNumber: binary.LittleEndian.Uint32(b[28 : 28+4]),
		OutOf:       binary.LittleEndian.Uint32(b[32 : 32+4]),
		DefineCount: binary.LittleEndian.Uint32(b[36 : 36+4]),
	}
	return m, b[40:]
}

// SIMCONNECT_RECV_SIMOBJECT_DATA_BYTYPE: when dwID == SIMCONNECT_RECV_ID_SIMOBJECT_DATA_BYTYPE
// Will be received by the client after a successful call to SimConnect_RequestDataOnSimObjectType. The structure is identical to SIMCONNECT_RECV_SIMOBJECT_DATA.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/Structures_And_Enumerations/SIMCONNECT_RECV_SIMOBJECT_DATA_BYTYPE.htm
type RecvSimObjectDataByType RecvSimObjectData

// RecvEvent is used to return an event ID to the client.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/Structures_And_Enumerations/SIMCONNECT_RECV_EVENT.htm
type RecvEvent struct {
	Header
	GroupID uint32
	EventID uint32
	Data    uint32 // uEventID-dependent context
}

func MessageToRecvEvent(b []byte) (e RecvEvent, data []byte) {
	e = RecvEvent{
		Header:  msgToHeader(b),
		GroupID: binary.LittleEndian.Uint32(b[12 : 12+4]),
		EventID: binary.LittleEndian.Uint32(b[16 : 16+4]),
		Data:    binary.LittleEndian.Uint32(b[20 : 20+4]),
	}
	return e, b[24:]
}

const (
	E_FAIL            uint32  = 0x80004005      // E_FAIL
	UNUSED            uint32  = 0xffffffff      // SIMCONNECT_UNUSED
	OBJECT_ID_USER    uint32  = 0               // SIMCONNECT_OBJECT_ID_USER
	CameraIgnoreField float32 = math.MaxFloat32 // SIMCONNECT_CAMERA_IGNORE_FIELD: Used to tell the Camera API to NOT modify the value in this part of the argument.
	ClientDataMaxSize uint32  = 8192            // SIMCONNECT_CLIENTDATA_MAX_SIZE: maximum value for SimConnect_CreateClientData dwSize parameter
	WmUserSimConnect  uint32  = 0x0402          // WM_USER_SIMCONNECT
)

// RecvOpen is received by the client after a successful call to SimConnect_Open.
// https://docs.flightsimulator.com/html/Programming_Tools/SimConnect/API_Reference/Structures_And_Enumerations/SIMCONNECT_RECV_OPEN.htm
type RecvOpen struct {
	Header
	ApplicationName         string
	ApplicationVersionMajor uint32
	ApplicationVersionMinor uint32
	ApplicationBuildMajor   uint32
	ApplicationBuildMinor   uint32
	SimConnectVersionMajor  uint32
	SimConnectVersionMinor  uint32
	SimConnectBuildMajor    uint32
	SimConnectBuildMinor    uint32
	Reserved1               uint32
	Reserved2               uint32
}

func MessageToRecvOpen(b []byte) RecvOpen {
	return RecvOpen{
		Header:                  msgToHeader(b),
		ApplicationName:         cstringToString(b[12 : 12+256]), // 256 bytes
		ApplicationVersionMajor: binary.LittleEndian.Uint32(b[268 : 268+4]),
		ApplicationVersionMinor: binary.LittleEndian.Uint32(b[272 : 272+4]),
		ApplicationBuildMajor:   binary.LittleEndian.Uint32(b[276 : 276+4]),
		ApplicationBuildMinor:   binary.LittleEndian.Uint32(b[280 : 280+4]),
		SimConnectVersionMajor:  binary.LittleEndian.Uint32(b[284 : 284+4]),
		SimConnectVersionMinor:  binary.LittleEndian.Uint32(b[288 : 288+4]),
		SimConnectBuildMajor:    binary.LittleEndian.Uint32(b[292 : 292+4]),
		SimConnectBuildMinor:    binary.LittleEndian.Uint32(b[296 : 296+4]),
		Reserved1:               binary.LittleEndian.Uint32(b[300 : 300+4]),
		Reserved2:               binary.LittleEndian.Uint32(b[304 : 304+4]),
	}
}

const protocol = 0x05 // kittyhawk msfs 2020

const (
	FSX_RTM   = "FSX_RTM"
	FSX_SP1   = "FSX_SP1"
	FSX_SP2   = "FSX_SP2"
	KittyHawk = "KittyHawk"
)

type Protocol struct {
	Major      uint32
	Minor      uint32
	BuildMajor uint32
	BuildMinor uint32
	Alias      string
}

var protos = map[string]Protocol{
	FSX_RTM: {
		Major:      0,
		Minor:      0,
		BuildMajor: 60905,
		BuildMinor: 0,
		Alias:      "XSF",
	},
	FSX_SP1: {
		Major:      10,
		Minor:      0,
		BuildMajor: 61355,
		BuildMinor: 0,
		Alias:      "XSF",
	},
	FSX_SP2: {
		Major:      10,
		Minor:      0,
		BuildMajor: 61259,
		BuildMinor: 0,
		Alias:      "XSF",
	},
	KittyHawk: {
		Major:      11,
		Minor:      0,
		BuildMajor: 62651,
		BuildMinor: 3,
		Alias:      "HK",
	},
}

const (
	SIMCONNECT_SIMOBJECT_TYPE_USER = 0 // used in RequestDataOnSimObjectType
	SIMCONNECT_OBJECT_ID_USER      = 0 // used in RequestDataOnSimObject
)

type SimConnectDataType int

const (
	INVALID SimConnectDataType = iota
	INT32
	INT64
	FLOAT32
	FLOAT64
	STRING8
	STRING32
	STRING64
	STRING128
	STRING256
	STRING260
	STRINGV
	INITPOSITION
	MARKERSTATE
	WAYPOINT
	LATLONALT
	XYZ
	MAX
)

//go:generate stringer -type=RECV_ID
type RECV_ID uint32

const (
	RECV_ID_NULL RECV_ID = iota
	RECV_ID_EXCEPTION
	RECV_ID_OPEN
	RECV_ID_QUIT
	RECV_ID_EVENT
	RECV_ID_EVENT_OBJECT_ADDREMOVE
	RECV_ID_EVENT_FILENAME
	RECV_ID_EVENT_FRAME
	RECV_ID_SIMOBJECT_DATA
	RECV_ID_SIMOBJECT_DATA_BYTYPE
	RECV_ID_WEATHER_OBSERVATION
	RECV_ID_CLOUD_STATE
	RECV_ID_ASSIGNED_OBJECT_ID
	RECV_ID_RESERVED_KEY
	RECV_ID_CUSTOM_ACTION
	RECV_ID_SYSTEM_STATE
	RECV_ID_CLIENT_DATA
	RECV_ID_EVENT_WEATHER_MODE
	RECV_ID_AIRPORT_LIST
	RECV_ID_VOR_LIST
	RECV_ID_NDB_LIST
	RECV_ID_WAYPOINT_LIST
	RECV_ID_EVENT_MULTIPLAYER_SERVER_STARTED
	RECV_ID_EVENT_MULTIPLAYER_CLIENT_STARTED
	RECV_ID_EVENT_MULTIPLAYER_SESSION_ENDED
	RECV_ID_EVENT_RACE_END
	RECV_ID_EVENT_RACE_LAP
	// KittyHawk:
	RECV_ID_EVENT_EX1
	RECV_ID_FACILITY_DATA
	RECV_ID_FACILITY_DATA_END
	RECV_ID_FACILITY_MINIMAL_LIST
	RECV_ID_JETWAY_DATA
	RECV_ID_CONTROLLERS_LIST
	RECV_ID_ACTION_CALLBACK
	RECV_ID_ENUMERATE_INPUT_EVENTS
	RECV_ID_GET_INPUT_EVENT
	RECV_ID_SUBSCRIBE_INPUT_EVENT
	RECV_ID_ENUMERATE_INPUT_EVENT_PARAMS
)

const (
	GROUP_PRIORITY_HIGHEST          = 0x00000001 // highest priority
	GROUP_PRIORITY_HIGHEST_MASKABLE = 0x00989680 // highest priority that allows events to be masked
	GROUP_PRIORITY_STANDARD         = 0x713fb300 // standard priority
	GROUP_PRIORITY_DEFAULT          = 0x77359400 // default priority
	GROUP_PRIORITY_LOWEST           = 0xee6b2800 // priorities lower than this will be ignored
)

const (
	EVENT_FLAG_DEFAULT             = 0x00000000
	EVENT_FLAG_FAST_REPEAT_TIMER   = 0x00000001 // set event repeat timer to simulate fast repeat
	EVENT_FLAG_SLOW_REPEAT_TIMER   = 0x00000002 // set event repeat timer to simulate slow repeat
	EVENT_FLAG_GROUPID_IS_PRIORITY = 0x00000010 // interpret GroupID parameter as priority value
)

const (
	SIMOBJECT_PERIOD_NEVER        = 0 // never
	SIMOBJECT_PERIOD_ONCE         = 1 // once
	SIMOBJECT_PERIOD_VISUAL_FRAME = 2 // once per visual frame
	SIMOBJECT_PERIOD_SIM_FRAME    = 3 // once per simulation frame
	SIMOBJECT_PERIOD_SECOND       = 4 // once per second
)

const (
	SIMCONNECT_DATA_REQUEST_FLAG_DEFAULT = 0x00000000 // default
	SIMCONNECT_DATA_REQUEST_FLAG_CHANGED = 0x00000001 // send requested data when value(s) change
	SIMCONNECT_DATA_REQUEST_FLAG_TAGGED  = 0x00000002 // send requested data in tagged format
)

const (
	EXCEPTION_NONE = iota
	EXCEPTION_ERROR
	EXCEPTION_SIZE_MISMATCH
	EXCEPTION_UNRECOGNIZED_ID
	EXCEPTION_UNOPENED
	EXCEPTION_VERSION_MISMATCH
	EXCEPTION_TOO_MANY_GROUPS
	EXCEPTION_NAME_UNRECOGNIZED
	EXCEPTION_TOO_MANY_EVENT_NAMES
	EXCEPTION_EVENT_ID_DUPLICATE
	EXCEPTION_TOO_MANY_MAPS
	EXCEPTION_TOO_MANY_OBJECTS
	EXCEPTION_TOO_MANY_REQUESTS
	EXCEPTION_WEATHER_INVALID_PORT
	EXCEPTION_WEATHER_INVALID_METAR
	EXCEPTION_WEATHER_UNABLE_TO_GET_OBSERVATION
	EXCEPTION_WEATHER_UNABLE_TO_CREATE_STATION
	EXCEPTION_WEATHER_UNABLE_TO_REMOVE_STATION
	EXCEPTION_INVALID_DATA_TYPE
	EXCEPTION_INVALID_DATA_SIZE
	EXCEPTION_DATA_ERROR
	EXCEPTION_INVALID_ARRAY
	EXCEPTION_CREATE_OBJECT_FAILED
	EXCEPTION_LOAD_FLIGHTPLAN_FAILED
	EXCEPTION_OPERATION_INVALID_FOR_OJBECT_TYPE
	EXCEPTION_ILLEGAL_OPERATION
	EXCEPTION_ALREADY_SUBSCRIBED
	EXCEPTION_INVALID_ENUM
	EXCEPTION_DEFINITION_ERROR
	EXCEPTION_DUPLICATE_ID
	EXCEPTION_DATUM_ID
	EXCEPTION_OUT_OF_BOUNDS
	EXCEPTION_ALREADY_CREATED
	EXCEPTION_OBJECT_OUTSIDE_REALITY_BUBBLE
	EXCEPTION_OBJECT_CONTAINER
	EXCEPTION_OBJECT_AI
	EXCEPTION_OBJECT_ATC
	EXCEPTION_OBJECT_SCHEDULE
	EXCEPTION_JETWAY_DATA
	EXCEPTION_ACTION_NOT_FOUND
	EXCEPTION_NOT_AN_ACTION
	EXCEPTION_INCORRECT_ACTION_PARAMS
	EXCEPTION_GET_INPUT_EVENT_FAILED
	EXCEPTION_SET_INPUT_EVENT_FAILED
)
