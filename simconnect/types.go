package simconnect

import (
	"encoding/binary"
	"fmt"
	"math"
)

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

func (m Message) ToRecvException() RecvException {
	return RecvException{
		Header:    msgToHeader(m),
		Exception: uint32(binary.LittleEndian.Uint32(m[12 : 12+4])),
		SendID:    uint32(binary.LittleEndian.Uint32(m[16 : 16+4])),
		Index:     uint32(binary.LittleEndian.Uint32(m[20 : 20+4])),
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

// ToRecvSimObjectData converts a byte slice to a RecvSimObjectData struct and
// return a slice to the variable data output.
func (m Message) ToRecvSimObjectData() (r RecvSimObjectData, data []byte) {
	r = RecvSimObjectData{
		Header:      msgToHeader(m),
		RequestID:   binary.LittleEndian.Uint32(m[12 : 12+4]),
		ObjectID:    binary.LittleEndian.Uint32(m[16 : 16+4]),
		DefineID:    binary.LittleEndian.Uint32(m[20 : 20+4]),
		Flags:       binary.LittleEndian.Uint32(m[24 : 24+4]),
		EntryNumber: binary.LittleEndian.Uint32(m[28 : 28+4]),
		OutOf:       binary.LittleEndian.Uint32(m[32 : 32+4]),
		DefineCount: binary.LittleEndian.Uint32(m[36 : 36+4]),
	}
	return r, m[40:]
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

func (m Message) ToRecvEvent() (e RecvEvent, data []byte) {
	e = RecvEvent{
		Header:  msgToHeader(m),
		GroupID: binary.LittleEndian.Uint32(m[12 : 12+4]),
		EventID: binary.LittleEndian.Uint32(m[16 : 16+4]),
		Data:    binary.LittleEndian.Uint32(m[20 : 20+4]),
	}
	return e, m[24:]
}

type RecvEventEx1 struct {
	Header
	GroupID uint32
	EventID uint32
	Data    [5]uint32
}

func (m Message) ToRecvEventEx1() (e RecvEventEx1, data []byte) {
	e = RecvEventEx1{
		Header:  msgToHeader(m),
		GroupID: binary.LittleEndian.Uint32(m[12 : 12+4]),
		EventID: binary.LittleEndian.Uint32(m[16 : 16+4]),
	}
	e.Data[0] = binary.LittleEndian.Uint32(m[20 : 20+4])
	e.Data[1] = binary.LittleEndian.Uint32(m[24 : 24+4])
	e.Data[2] = binary.LittleEndian.Uint32(m[28 : 28+4])
	e.Data[3] = binary.LittleEndian.Uint32(m[32 : 32+4])
	e.Data[4] = binary.LittleEndian.Uint32(m[36 : 36+4])
	return e, m[40:]
}

// RecvFacilityData is one struct of a SimConnect_RequestFacilityData answer.
// Data holds the fields of that struct, packed in definition order.
// https://docs.flightsimulator.com/msfs2024/retail/programming-apis/simconnect/api-reference/structures-and-enumerations/simconnect_recv_facility_data/
type RecvFacilityData struct {
	Header
	UserRequestID   uint32
	UniqueRequestID uint32 // id of this struct
	ParentRequestID uint32 // UniqueRequestID of the parent struct
	Type            FacilityDataType
	IsListItem      bool
	ItemIndex       uint32
	ListSize        uint32
	Data            []byte
}

// ToRecvFacilityData decodes a RECV_FACILITY_DATA message.
func (m Message) ToRecvFacilityData() (RecvFacilityData, error) {
	if len(m) < 40 {
		return RecvFacilityData{}, ErrInvalidLen
	}
	return RecvFacilityData{
		Header:          msgToHeader(m),
		UserRequestID:   binary.LittleEndian.Uint32(m[12:16]),
		UniqueRequestID: binary.LittleEndian.Uint32(m[16:20]),
		ParentRequestID: binary.LittleEndian.Uint32(m[20:24]),
		Type:            FacilityDataType(binary.LittleEndian.Uint32(m[24:28])),
		IsListItem:      binary.LittleEndian.Uint32(m[28:32]) != 0,
		ItemIndex:       binary.LittleEndian.Uint32(m[32:36]),
		ListSize:        binary.LittleEndian.Uint32(m[36:40]),
		Data:            m[40:],
	}, nil
}

// ToRecvFacilityDataEnd returns the request id of a RECV_FACILITY_DATA_END message.
func (m Message) ToRecvFacilityDataEnd() uint32 {
	if len(m) < 16 {
		return 0
	}
	return binary.LittleEndian.Uint32(m[12:16])
}

// SIMCONNECT_FACILITY_LIST_TYPE values.
const (
	FACILITY_LIST_TYPE_AIRPORT  = 0
	FACILITY_LIST_TYPE_WAYPOINT = 1
	FACILITY_LIST_TYPE_NDB      = 2
	FACILITY_LIST_TYPE_VOR      = 3
)

// FacilityListAirport is one SIMCONNECT_DATA_FACILITY_AIRPORT.
type FacilityListAirport struct {
	Ident     string
	Region    string
	Lat, Lon  float64
	AltitudeM float64

	FreqHz uint32 // of a navaid list
	Flags  uint32 // of a VOR list: VOR_LIST_HAS_...
}

// What a station of the VOR list has (SIMCONNECT_RECV_ID_VOR_LIST_HAS_...).
const (
	VOR_LIST_HAS_NAV_SIGNAL  = 1
	VOR_LIST_HAS_LOCALIZER   = 2
	VOR_LIST_HAS_GLIDE_SLOPE = 4
	VOR_LIST_HAS_DME         = 8
)

// RecvAirportList is SIMCONNECT_RECV_AIRPORT_LIST: one packet of a list
// split over OutOf packets (EntryNumber counts from 0).
type RecvAirportList struct {
	RequestID   uint32
	EntryNumber uint32
	OutOf       uint32
	Airports    []FacilityListAirport
}

// ToRecvAirportList decodes a RECV_AIRPORT_LIST message. Entries are 36
// bytes with MSFS 2024's protocol (9-character ident) and 33 before it (6);
// each is the ident, a 3-character region and latitude, longitude, altitude
// (metres) as doubles, packed. MSFS 2024 was seen sending room for one
// entry more than the count, so the size is taken as 36 whenever the
// packet holds that many bytes.
func (m Message) ToRecvAirportList() (RecvAirportList, error) {
	return m.toFacilityList(0)
}

// ToRecvWaypointList decodes a RECV_WAYPOINT_LIST message into the same
// form. A SIMCONNECT_DATA_FACILITY_WAYPOINT is an airport entry followed by
// a float magnetic variation (40 bytes with MSFS 2024's protocol, 37
// before), which is left out: its sign convention has not been checked
// against the simulator, and navigators model magnetic variation anyway.
// Airports holds the waypoints, with AltitudeM as the simulator gives it.
func (m Message) ToRecvWaypointList() (RecvAirportList, error) {
	return m.toFacilityList(4)
}

// ToRecvNDBList decodes a RECV_NDB_LIST message into the same form. A
// SIMCONNECT_DATA_FACILITY_NDB is a waypoint entry followed by the frequency
// in Hz.
func (m Message) ToRecvNDBList() (RecvAirportList, error) {
	return m.toFacilityList(4 + 4)
}

// ToRecvVORList decodes a RECV_VOR_LIST message into the same form. A
// SIMCONNECT_DATA_FACILITY_VOR is an NDB entry followed by flags and the
// localizer and glide slope, which are left out. The list has the
// localizers of ILSs too: see Flags.
func (m Message) ToRecvVORList() (RecvAirportList, error) {
	return m.toFacilityList(4 + 4 + 4 + 4 + 3*8 + 4)
}

// toFacilityList decodes a facility list whose entries are an airport entry
// and extra more bytes.
func (m Message) toFacilityList(extra int) (RecvAirportList, error) {
	const hdr = 28
	if len(m) < hdr {
		return RecvAirportList{}, ErrInvalidMessage
	}
	l := RecvAirportList{
		RequestID:   binary.LittleEndian.Uint32(m[12:16]),
		EntryNumber: binary.LittleEndian.Uint32(m[20:24]),
		OutOf:       binary.LittleEndian.Uint32(m[24:28]),
	}
	n := int(binary.LittleEndian.Uint32(m[16:20]))
	if n == 0 {
		return l, nil
	}
	size := 36 + extra
	if len(m)-hdr < n*size {
		size = 33 + extra
	}
	if len(m)-hdr < n*size {
		return l, fmt.Errorf("simconnect: facility list of %d entries in %d bytes: %w", n, len(m)-hdr, ErrInvalidMessage)
	}
	identLen := size - extra - 3 - 24
	for i := 0; i < n; i++ {
		e := m[hdr+i*size : hdr+(i+1)*size]
		f := func(o int) float64 { return math.Float64frombits(binary.LittleEndian.Uint64(e[o : o+8])) }
		a := FacilityListAirport{
			Ident:  ToString(e[:identLen]),
			Region: ToString(e[identLen : identLen+3]),
			Lat:    f(identLen + 3), Lon: f(identLen + 11), AltitudeM: f(identLen + 19),
		}
		if more := e[size-extra:]; extra >= 8 { // after the magnetic variation
			a.FreqHz = binary.LittleEndian.Uint32(more[4:])
			if extra >= 12 {
				a.Flags = binary.LittleEndian.Uint32(more[8:])
			}
		}
		l.Airports = append(l.Airports, a)
	}
	return l, nil
}

// InputEvent is one SIMCONNECT_INPUT_EVENT_DESCRIPTOR: an input event of
// the user aircraft. Type is SIMCONNECT_INPUT_EVENT_TYPE: 0 a number, 1 a
// string.
type InputEvent struct {
	Name string
	Hash uint64
	Type uint32
}

// RecvInputEvents is SIMCONNECT_RECV_ENUMERATE_INPUT_EVENTS: one packet of
// a list split over OutOf packets (EntryNumber counts from 0).
type RecvInputEvents struct {
	RequestID   uint32
	EntryNumber uint32
	OutOf       uint32
	Events      []InputEvent
}

// ToRecvInputEvents decodes a RECV_ENUMERATE_INPUT_EVENTS message. Each
// entry is 76 bytes, packed: the name (64), the hash (8) and the type (4).
func (m Message) ToRecvInputEvents() (RecvInputEvents, error) {
	const hdr, size = 28, 76
	if len(m) < hdr {
		return RecvInputEvents{}, ErrInvalidMessage
	}
	l := RecvInputEvents{
		RequestID:   binary.LittleEndian.Uint32(m[12:16]),
		EntryNumber: binary.LittleEndian.Uint32(m[20:24]),
		OutOf:       binary.LittleEndian.Uint32(m[24:28]),
	}
	n := int(binary.LittleEndian.Uint32(m[16:20]))
	if len(m)-hdr < n*size {
		return l, fmt.Errorf("simconnect: input event list of %d entries in %d bytes: %w", n, len(m)-hdr, ErrInvalidMessage)
	}
	for i := 0; i < n; i++ {
		e := m[hdr+i*size : hdr+(i+1)*size]
		l.Events = append(l.Events, InputEvent{
			Name: ToString(e[:64]),
			Hash: binary.LittleEndian.Uint64(e[64:72]),
			Type: binary.LittleEndian.Uint32(e[72:76]),
		})
	}
	return l, nil
}

// ToRecvInputEventParams decodes a RECV_ENUMERATE_INPUT_EVENT_PARAMS
// message: the event's hash and its parameters as one string.
func (m Message) ToRecvInputEventParams() (hash uint64, params string, err error) {
	if len(m) < 20 {
		return 0, "", ErrInvalidMessage
	}
	return binary.LittleEndian.Uint64(m[12:20]), ToString(m[20:]), nil
}

// FacilityDataType is SIMCONNECT_FACILITY_DATA_TYPE: the struct carried by a
// RECV_FACILITY_DATA message.
type FacilityDataType uint32

const (
	FACILITY_DATA_AIRPORT FacilityDataType = iota
	FACILITY_DATA_RUNWAY
	FACILITY_DATA_START
	FACILITY_DATA_FREQUENCY
	FACILITY_DATA_HELIPAD
	FACILITY_DATA_APPROACH
	FACILITY_DATA_APPROACH_TRANSITION
	FACILITY_DATA_APPROACH_LEG
	FACILITY_DATA_FINAL_APPROACH_LEG
	FACILITY_DATA_MISSED_APPROACH_LEG
	FACILITY_DATA_DEPARTURE
	FACILITY_DATA_ARRIVAL
	FACILITY_DATA_RUNWAY_TRANSITION
	FACILITY_DATA_ENROUTE_TRANSITION
	FACILITY_DATA_TAXI_POINT
	FACILITY_DATA_TAXI_PARKING
	FACILITY_DATA_TAXI_PATH
	FACILITY_DATA_TAXI_NAME
	FACILITY_DATA_JETWAY
	FACILITY_DATA_VOR
	FACILITY_DATA_NDB
	FACILITY_DATA_WAYPOINT
	FACILITY_DATA_ROUTE
	FACILITY_DATA_PAVEMENT
	FACILITY_DATA_APPROACH_LIGHTS
	FACILITY_DATA_VASI
	FACILITY_DATA_VDGS
	FACILITY_DATA_HOLDING_PATTERN
	FACILITY_DATA_TAXI_PARKING_AIRLINE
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

// ToRecvOpen converts a simconnect Message to a RecvOpen struct.
func (m Message) ToRecvOpen() RecvOpen {
	return RecvOpen{
		Header:                  msgToHeader(m),
		ApplicationName:         ToString(m[12 : 12+256]), // 256 bytes
		ApplicationVersionMajor: binary.LittleEndian.Uint32(m[268 : 268+4]),
		ApplicationVersionMinor: binary.LittleEndian.Uint32(m[272 : 272+4]),
		ApplicationBuildMajor:   binary.LittleEndian.Uint32(m[276 : 276+4]),
		ApplicationBuildMinor:   binary.LittleEndian.Uint32(m[280 : 280+4]),
		SimConnectVersionMajor:  binary.LittleEndian.Uint32(m[284 : 284+4]),
		SimConnectVersionMinor:  binary.LittleEndian.Uint32(m[288 : 288+4]),
		SimConnectBuildMajor:    binary.LittleEndian.Uint32(m[292 : 292+4]),
		SimConnectBuildMinor:    binary.LittleEndian.Uint32(m[296 : 296+4]),
		Reserved1:               binary.LittleEndian.Uint32(m[300 : 300+4]),
		Reserved2:               binary.LittleEndian.Uint32(m[304 : 304+4]),
	}
}

func (m RecvOpen) Version() string {
	if proto, ok := protos[m.ApplicationName]; ok {
		return proto.UserName
	}
	return "unknown"
}

const protocol = 0x05 // kittyhawk msfs 2020

const (
	FSX_RTM   = "FSX_RTM"
	FSX_SP1   = "FSX_SP1"
	FSX_SP2   = "FSX_SP2"
	KittyHawk = "KittyHawk"
	SunRise   = "SunRise"
)

type Protocol struct {
	Number     uint32 // in each packet header (0x05 KittyHawk, 0x06 SunRise)
	Major      uint32
	Minor      uint32
	BuildMajor uint32
	BuildMinor uint32
	Alias      string
	UserName   string
}

var protos = map[string]Protocol{
	FSX_RTM: {
		Major:      0,
		Minor:      0,
		BuildMajor: 60905,
		BuildMinor: 0,
		Alias:      "XSF",
		UserName:   "XSF",
	},
	FSX_SP1: {
		Major:      10,
		Minor:      0,
		BuildMajor: 61355,
		BuildMinor: 0,
		Alias:      "XSF",
		UserName:   "XSF.SP1",
	},
	FSX_SP2: {
		Major:      10,
		Minor:      0,
		BuildMajor: 61259,
		BuildMinor: 0,
		Alias:      "XSF",
		UserName:   "XSF.SP2",
	},
	KittyHawk: {
		Number:     0x05,
		Major:      11,
		Minor:      0,
		BuildMajor: 62651,
		BuildMinor: 3,
		Alias:      "HK",
		UserName:   "FS2020",
	},
	// SunRise (MSFS 2024): the version node-simconnect (MIT) opens with
	SunRise: {
		Number:     0x06,
		Major:      12,
		Minor:      2,
		BuildMajor: 282174,
		BuildMinor: 999,
		Alias:      "RS",
		UserName:   "FS2024",
	},
}

const (
	E_FAIL                    uint32  = 0x80004005      // E_FAIL
	UNUSED                    uint32  = 0xffffffff      // SIMCONNECT_UNUSED
	SIMOBJECT_TYPE_USER               = 0               // used in RequestDataOnSimObjectType
	SIMOBJECT_TYPE_ALL                = 1               // SIMCONNECT_SIMOBJECT_TYPE_ALL
	SIMOBJECT_TYPE_AIRCRAFT           = 2               // SIMCONNECT_SIMOBJECT_TYPE_AIRCRAFT
	SIMOBJECT_TYPE_HELICOPTER         = 3               // SIMCONNECT_SIMOBJECT_TYPE_HELICOPTER
	OBJECT_ID_USER                    = 0               // used in RequestDataOnSimObject
	CAMERA_IGNORE_FIELD       float32 = math.MaxFloat32 // SIMCONNECT_CAMERA_IGNORE_FIELD: Used to tell the Camera API to NOT modify the value in this part of the argument.
	CLIENTDATA_MAX_SIZE       uint32  = 8192            // SIMCONNECT_CLIENTDATA_MAX_SIZE: maximum value for SimConnect_CreateClientData dwSize parameter
	WM_USER_SIMCONNECT        uint32  = 0x0402          // WM_USER_SIMCONNECT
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
	RECV_NULL RECV_ID = iota
	RECV_EXCEPTION
	RECV_OPEN
	RECV_QUIT
	RECV_EVENT
	RECV_EVENT_OBJECT_ADDREMOVE
	RECV_EVENT_FILENAME
	RECV_EVENT_FRAME
	RECV_SIMOBJECT_DATA
	RECV_SIMOBJECT_DATA_BYTYPE
	RECV_WEATHER_OBSERVATION
	RECV_CLOUD_STATE
	RECV_ASSIGNED_OBJECT_ID
	RECV_RESERVED_KEY
	RECV_CUSTOM_ACTION
	RECV_SYSTEM_STATE
	RECV_CLIENT_DATA
	RECV_EVENT_WEATHER_MODE
	RECV_AIRPORT_LIST
	RECV_VOR_LIST
	RECV_NDB_LIST
	RECV_WAYPOINT_LIST
	RECV_EVENT_MULTIPLAYER_SERVER_STARTED
	RECV_EVENT_MULTIPLAYER_CLIENT_STARTED
	RECV_EVENT_MULTIPLAYER_SESSION_ENDED
	RECV_EVENT_RACE_END
	RECV_EVENT_RACE_LAP
	// KittyHawk:
	RECV_EVENT_EX1
	RECV_FACILITY_DATA
	RECV_FACILITY_DATA_END
	RECV_FACILITY_MINIMAL_LIST
	RECV_JETWAY_DATA
	RECV_CONTROLLERS_LIST
	RECV_ACTION_CALLBACK
	RECV_ENUMERATE_INPUT_EVENTS
	RECV_GET_INPUT_EVENT
	RECV_SUBSCRIBE_INPUT_EVENT
	RECV_ENUMERATE_INPUT_EVENT_PARAMS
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
	DATA_REQUEST_FLAG_DEFAULT = 0x00000000 // default
	DATA_REQUEST_FLAG_CHANGED = 0x00000001 // send requested data when value(s) change
	DATA_REQUEST_FLAG_TAGGED  = 0x00000002 // send requested data in tagged format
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
