// Package labels is the fsbus registry: label numbers, command numbers,
// panel type codes and sim-variable numbers, plus the fixed-layout records
// each label carries.
//
// Every table here is append-only. A number never changes meaning and is
// never reused, even when its panel or label is removed: registry_test.go
// compares the tables against registry.lock and fails on any change to an
// existing entry. Numbers 0x8000-0xFFFF are for private and experimental use
// and are never allocated here.
//
// Like bus/codec, this package is imported by TinyGo firmware: no fmt,
// reflection or maps.
package labels

// Label identifies the data in a frame (ARINC 429-style label).
type Label uint16

// Instance-level and bus-management labels.
const (
	Heartbeat      Label = 0x0001 // every instance, 2 Hz
	ObjectAnnounce Label = 0x0002 // object owners, 1 Hz and on change
	Claim          Label = 0x0003 // gateway election claim
	Who            Label = 0x0004 // discovery fallback: "who's there"
	Subscribe      Label = 0x0005 // USB link: labels a native panel wants
	DialBack       Label = 0x0006 // "I can't connect to you: connect to me" (reliable requests)
)

// Signal labels.
const (
	GPSPosition   Label = 0x0100
	Attitude      Label = 0x0110
	AirData       Label = 0x0120
	SimInfo       Label = 0x0130 // mag var, wind, time, pause, aircraft
	NavSolution   Label = 0x0200
	VertSolution  Label = 0x0210
	GPSSteering   Label = 0x0220
	ComNav        Label = 0x0300
	Xpdr          Label = 0x0310
	NavReceiver   Label = 0x0320
	APState       Label = 0x0400
	CDISource     Label = 0x0410
	Engines       Label = 0x0420
	LandingGear   Label = 0x0430
	SimFlightPlan Label = 0x0440 // the simulator's own flight plan (legacy panels)
	SimGPSLeg     Label = 0x0450 // active leg of the simulator's own GPS plan
	Traffic       Label = 0x0460 // other aircraft near the user's (simulator AI and multiplayer)
	Airframe      Label = 0x0470 // fuel quantity, electrics and load factor
	Alerts        Label = 0x0500
	SwitchState   Label = 0x0600 // hardware panel switch bitmap
	EncoderState  Label = 0x0610 // hardware panel encoder counters
	PanelLights   Label = 0x0620 // annunciator / backlight state for hardware panels
	SysState      Label = 0x0700 // aircraft systems by neutral name (SysNames), from the aircraft profile
	SimFailures   Label = 0x0480 // the simulator failures that are active (SimFailureNames)
	AFCSState     Label = 0x0490 // a flight control system's modes, references and flight director (garmin.gfc600)
	ServoCmd      Label = 0x04A0 // attitude targets for the servos, from the engaged flight control system
	ServoStatus   Label = 0x04B0 // what the servos on the gateway are doing
	// What a unit of a system wants its system set to (panels/avsys). Every
	// unit of the system sends it; the gateway takes the primary's.
	ComCmd  Label = 0x0330 // a COM radio's active and standby frequency
	NavCmd  Label = 0x0340 // a NAV radio's active and standby frequency
	XpdrCmd Label = 0x0350 // the transponder's code and mode
	APCmd   Label = 0x04C0 // autopilot controls: modes and references
	Stick   Label = 0x04D0 // hand flight controls: aileron and elevator (fshub.flightctl)
	// The audio panel: what its units want, and what the simulator has.
	AudioCmd Label = 0x0360 // the MIC radio and the receivers to hear
	Audio    Label = 0x0370 // the simulator's audio panel and marker receiver
	APShared Label = 0x04E0 // the settings the flight control systems of one AP system share
)

// LabelInfo describes a label's send rules.
type LabelInfo struct {
	Label    Label
	Name     string
	Priority uint8   // 0 highest .. 7
	MaxHz    float32 // ceiling: never sent faster
	MinHz    float32 // floor: resent at least this often (keep-alive)
}

// Table lists every allocated label. Append only.
var Table = []LabelInfo{
	{Heartbeat, "HEARTBEAT", 6, 2, 2},
	{ObjectAnnounce, "OBJECT_ANNOUNCE", 6, 10, 1},
	{Claim, "CLAIM", 0, 10, 0},
	{Who, "WHO", 7, 1, 0},
	{Subscribe, "SUBSCRIBE", 6, 1, 0.2},
	{DialBack, "DIAL_BACK", 7, 2, 0},
	{GPSPosition, "GPS_POSITION", 2, 10, 1},
	{Attitude, "ATTITUDE", 1, 50, 1},
	{AirData, "AIR_DATA", 2, 20, 1},
	{SimInfo, "SIM_INFO", 5, 1, 1},
	{NavSolution, "NAV_SOLUTION", 3, 5, 1},
	{VertSolution, "VERT_SOLUTION", 3, 5, 1},
	{GPSSteering, "GPS_STEERING", 2, 10, 1},
	{ComNav, "COM_NAV", 4, 5, 1},
	{Xpdr, "XPDR", 4, 5, 1},
	{NavReceiver, "NAV_RECEIVER", 3, 10, 1},
	{APState, "AP_STATE", 3, 10, 1},
	{CDISource, "CDI_SOURCE", 3, 5, 1},
	{Engines, "ENGINES", 4, 5, 1},
	{LandingGear, "LANDING_GEAR", 4, 5, 1},
	{SimFlightPlan, "SIM_FLIGHT_PLAN", 5, 1, 0.2},
	{Alerts, "ALERTS", 4, 5, 1},
	{SwitchState, "SWITCH_STATE", 3, 50, 1},
	{EncoderState, "ENCODER_STATE", 3, 50, 1},
	{PanelLights, "PANEL_LIGHTS", 4, 20, 1},
	{SimGPSLeg, "SIM_GPS_LEG", 5, 1, 1},
	{Traffic, "TRAFFIC", 5, 2, 0.5},
	{SysState, "SYS_STATE", 4, 10, 1},
	{Airframe, "AIRFRAME", 4, 5, 1},
	{SimFailures, "SIM_FAILURES", 4, 2, 1},
	{AFCSState, "AFCS_STATE", 3, 10, 1},
	// SERVO_CMD is resent at least 10 times a second: the servos release the
	// controls when it stops (panels/sim servo.go)
	{ServoCmd, "SERVO_CMD", 1, 50, 10},
	{ServoStatus, "SERVO_STATUS", 2, 20, 2},
	// resent twice a second: a unit that stops for three seconds has left
	// its system (panels/avsys MaxAge)
	{ComCmd, "COM_CMD", 3, 10, 2},
	{NavCmd, "NAV_CMD", 3, 10, 2},
	{XpdrCmd, "XPDR_CMD", 3, 10, 2},
	{APCmd, "AP_CMD", 3, 10, 2},
	// STICK is resent at least 10 times a second: the sim panel lets go of
	// the controls when it stops (panels/sim servo.go)
	{Stick, "STICK", 1, 20, 10},
	{AudioCmd, "AUDIO_CMD", 3, 10, 2}, // resent like COM_CMD
	{Audio, "AUDIO", 4, 10, 1},
	{APShared, "AP_SHARED", 3, 10, 2}, // resent like COM_CMD
}

// Info returns the send rules for l. Unknown labels (from newer hosts) get
// conservative defaults, so they are still forwarded and timed out.
func Info(l Label) LabelInfo {
	for _, li := range Table {
		if li.Label == l {
			return li
		}
	}
	return LabelInfo{Label: l, Name: "UNKNOWN", Priority: 5, MaxHz: 10, MinHz: 1}
}

// Cmd identifies a command.
type Cmd uint16

// Commands. Append only.
const (
	CmdSimSet           Cmd = 0x0001
	CmdSimInc           Cmd = 0x0002
	CmdSimSetString     Cmd = 0x0003
	CmdSimCalc          Cmd = 0x0004 // run or evaluate gauge calculator code
	CmdSimCalcWatch     Cmd = 0x0005 // the sender's whole set of calculator watches (a lease)
	CmdSimPosition      Cmd = 0x0006 // move the user aircraft (instructor)
	CmdSimFailure       Cmd = 0x0007 // fail or restore a simulated aircraft system (instructor)
	CmdSimPause         Cmd = 0x0008 // pause or resume the simulator (instructor)
	CmdNavSourceSelect  Cmd = 0x0010
	CmdProcFetch        Cmd = 0x0011
	CmdWaypointFind     Cmd = 0x0013 // look an ident up in the gateway's navigation data (JSON navbus.WaypointQuery)
	CmdEFBRouteResponse Cmd = 0x0012
	CmdEFBRouteOffer    Cmd = 0x0020
	CmdEFBRouteRequest  Cmd = 0x0021
	CmdMessage          Cmd = 0x0022
	CmdSimCalcValues    Cmd = 0x0023 // changed watch values, sim panel to the watcher
	CmdKey              Cmd = 0x0030
	CmdKnob             Cmd = 0x0031
	CmdTouch            Cmd = 0x0032
	CmdDrag             Cmd = 0x0033
	CmdTouchHold        Cmd = 0x0034 // a touch held in place (after its TOUCH)
	CmdPanelSetup       Cmd = 0x0040
	CmdCockpitEdit      Cmd = 0x0041 // one change to the cockpit profile (panels/cockpit)
	// switching panels from any host, served by each instance's cockpit
	// panel (panels/cockpit, capability CapHost)
	CmdPanelPower   Cmd = 0x0042 // turn a panel type on or off (TextCmd: type name, on)
	CmdPanelRaise   Cmd = 0x0043 // bring a panel type to the front (TextCmd: type name)
	CmdDemoAircraft Cmd = 0x0044 // fly the demo aircraft on that host, or stop it (TextCmd: on)
	CmdHostSetting  Cmd = 0x0045 // change a setting of that host (JSON cockpit.SettingEdit)
	CmdFail         Cmd = 0x0050
	CmdSysSet       Cmd = 0x0060 // set an aircraft system by neutral name (SysNames)
	CmdSysInc       Cmd = 0x0061 // step an aircraft system by neutral name
)

// CmdInfo names a command.
type CmdInfo struct {
	Cmd  Cmd
	Name string
}

// Commands lists every allocated command. Append only.
var Commands = []CmdInfo{
	{CmdSimSet, "SIM_SET"},
	{CmdSimInc, "SIM_INC"},
	{CmdSimSetString, "SIM_SET_STRING"},
	{CmdNavSourceSelect, "NAV_SOURCE_SELECT"},
	{CmdProcFetch, "PROC_FETCH"},
	{CmdWaypointFind, "WAYPOINT_FIND"},
	{CmdEFBRouteResponse, "EFB_ROUTE_RESPONSE"},
	{CmdEFBRouteOffer, "EFB_ROUTE_OFFER"},
	{CmdEFBRouteRequest, "EFB_ROUTE_REQUEST"},
	{CmdMessage, "MESSAGE"},
	{CmdKey, "KEY"},
	{CmdKnob, "KNOB"},
	{CmdTouch, "TOUCH"},
	{CmdDrag, "DRAG"},
	{CmdPanelSetup, "PANEL_SETUP"},
	{CmdFail, "FAIL"},
	{CmdSimCalc, "SIM_CALC"},
	{CmdSimCalcWatch, "SIM_CALC_WATCH"},
	{CmdSimCalcValues, "SIM_CALC_VALUES"},
	{CmdCockpitEdit, "COCKPIT_EDIT"},
	{CmdSysSet, "SYS_SET"},
	{CmdSysInc, "SYS_INC"},
	{CmdSimPosition, "SIM_POSITION"},
	{CmdSimFailure, "SIM_FAILURE"},
	{CmdSimPause, "SIM_PAUSE"},
	{CmdTouchHold, "TOUCH_HOLD"},
	{CmdPanelPower, "PANEL_POWER"},
	{CmdPanelRaise, "PANEL_RAISE"},
	{CmdDemoAircraft, "DEMO_AIRCRAFT"},
	{CmdHostSetting, "HOST_SETTING"},
}

// SimFailureNames lists the failures the simulator can be told to inject
// (SIM_FAILURE). Like SysNames they are independent of simulator and
// aircraft: the sim panel maps each to what its simulator uses. Append
// only.
var SimFailureNames = []SysName{
	{1, "ENGINE"}, // index: engine number, from 1
	{2, "VACUUM"},
	{3, "PITOT"},  // pitot tube blocked
	{4, "STATIC"}, // static port blocked
	{5, "ELECTRICAL"},
	// failures of the GPS receiver the gateway's GPS sensor panel reports,
	// for integrity training: the simulators have no such failure
	{6, "GPS_SBAS"},      // SBAS lost: no LPV, LP or vertical guidance
	{7, "GPS_INTEGRITY"}, // integrity lost: the position can't be assured
}

// SimFailureByName returns a failure's number.
func SimFailureByName(name string) (uint16, bool) {
	for _, s := range SimFailureNames {
		if s.Name == name {
			return s.Num, true
		}
	}
	return 0, false
}

// SimFailureNameOf returns a failure's name.
func SimFailureNameOf(num uint16) (string, bool) {
	for _, s := range SimFailureNames {
		if s.Num == num {
			return s.Name, true
		}
	}
	return "", false
}

// SysName is a frozen number for an aircraft system, independent of
// simulator and aircraft: the aircraft profile on the gateway maps it to
// what each aircraft uses (a sim variable, an event, a local variable, a
// dataref). New systems get new numbers. Append only.
type SysName struct {
	Num  uint16
	Name string
}

// SysNames lists the aircraft systems. Values: switches 0 off, 1 on;
// FLAPS_HANDLE the detent index; BUS_VOLTS volts.
var SysNames = []SysName{
	{1, "BATTERY_MASTER"},
	{2, "AVIONICS_MASTER"},
	{3, "GENERATOR"},
	{4, "LIGHT_LANDING"},
	{5, "LIGHT_TAXI"},
	{6, "LIGHT_NAV"},
	{7, "LIGHT_BEACON"},
	{8, "LIGHT_STROBE"},
	{9, "LIGHT_PANEL"},
	{10, "FUEL_PUMP"},
	{11, "PITOT_HEAT"},
	{12, "PARKING_BRAKE"},
	{13, "BUS_VOLTS"},
	{14, "FLAPS_HANDLE"},
	{15, "GEAR_HANDLE"},
	// the ADF receiver (the G1000's ADF/DME window): frequencies in kHz;
	// ADF_BEARING is the relative bearing to the station in degrees, read
	// only; ADF_SIGNAL is 1 while a station is received, read only
	{16, "ADF_ACTIVE_KHZ"},
	{17, "ADF_STANDBY_KHZ"},
	{18, "ADF_BEARING"},
	{19, "ADF_SIGNAL"},
}

// SysByName returns a system's number.
func SysByName(name string) (uint16, bool) {
	for _, s := range SysNames {
		if s.Name == name {
			return s.Num, true
		}
	}
	return 0, false
}

// SysNameOf returns a system's name.
func SysNameOf(num uint16) (string, bool) {
	for _, s := range SysNames {
		if s.Num == num {
			return s.Name, true
		}
	}
	return "", false
}

// CmdName returns a command's name, or "UNKNOWN".
func CmdName(c Cmd) string {
	for _, ci := range Commands {
		if ci.Cmd == c {
			return ci.Name
		}
	}
	return "UNKNOWN"
}

// Command result status.
const (
	StatusOK          uint8 = 0
	StatusError       uint8 = 1
	StatusUnsupported uint8 = 2
	StatusNoTarget    uint8 = 3
	StatusBusy        uint8 = 4
	// StatusRefused: the sender is a unit of the system the command writes
	// to, and a unit reaches its system through its command label, not by
	// writing to the simulator (panels/sim gate.go).
	StatusRefused uint8 = 5
)

// TypeCode identifies a panel type.
type TypeCode uint16

// PanelType is a registered panel type.
type PanelType struct {
	Code  TypeCode
	Name  string // stable dotted name
	Short string // shown with the unit number: GTN#1
}

// Panel types. Append only; removed types stay reserved.
var PanelTypes = []PanelType{
	{0x0001, "fshub.sim", "SIM"},
	{0x0101, "garmin.gns530", "GNS"},
	{0x0102, "garmin.gtn625", "GTN"},
	{0x0103, "garmin.gdu", "GDU"},
	{0x0201, "fshub.csv-panel", "CSV"},
	{0x0202, "fshub.switches", "SW"},
	{0x0203, "fshub.audio", "AUDIO"},
	{0x0204, "fshub.radio", "RADIO"},
	{0x0205, "fshub.ap", "AP"},
	{0x0301, "fshub.instructor", "IOS"},
	{0x0401, "adapter.efbout", "EFB"},
	{0x0402, "adapter.xplaneudp", "XPUDP"},
	{0x0403, "adapter.mobiflight", "MF"},
	{0x0404, "adapter.fixgw", "FIX"},
	{0x0302, "fshub.navdata", "DATA"},
	{0x0405, "adapter.realsimgear", "RSG"},
	{0x0303, "fshub.flightctl", "FLT"},
	{0x0104, "garmin.gnc355", "GNC"},
	{0x0105, "garmin.gtn635", "GTN"},  // shares the GTN unit numbering: GTN#1, GTN#2
	{0x0002, "fshub.gps", "GPS"},      // the simulator's GPS receiver, on the gateway
	{0x0003, "fshub.adc", "ADC"},      // the simulator's air data computer
	{0x0004, "fshub.ahrs", "AHRS"},    // the simulator's attitude and heading reference
	{0x0304, "fshub.cockpit", "CKPT"}, // keeps the cockpit profile, one per instance
	{0x0106, "garmin.gdu1210", "GDU"}, // shares the GDU unit numbering
	{0x0107, "garmin.gfc600", "GFC"},  // automatic flight control system: mode controller and flight director
	// the flight instructor: runs a lesson and checks the flying
	{0x0305, "fshub.aiinstructor", "AI"},
	{0x0108, "garmin.gi275", "GI"}, // standby ADI: attitude, airspeed, altitude, heading
	// the gateway's MCP endpoint: code agents reading the bus and driving
	// panels and the simulator (app/mcp.go)
	{0x0306, "fshub.mcp", "MCP"},
	// a two-axis rate autopilot (roll and altitude hold) with a GPS
	// steering switch, flying through the servos like the GFC 600
	{0x0501, "stec.system50", "STEC"},
	// the G1000 integrated flight deck's two displays, each with its own
	// FMS (crossfilled) and its units of the radios, transponder and
	// autopilot controls
	{0x0109, "garmin.g1000pfd", "PFD"},
	{0x010A, "garmin.g1000mfd", "MFD"},
	// a GI 275 in the primary ADI configuration; garmin.gi275 is the
	// standby ADI / MFD. Both share the GI unit numbering: GI#1, GI#2
	{0x010B, "garmin.gi275pfd", "GI"},
	// a G5 electronic flight instrument as the attitude indicator, and
	// one set up as the HSI. Both share the G5 unit numbering: G5#1, G5#2
	{0x010C, "garmin.g5", "G5"},
	{0x010D, "garmin.g5hsi", "G5"},
	{0x010E, "garmin.gma340", "GMA"},      // audio panel
	{0x0406, "adapter.usbcontrol", "USB"}, // a throttle quadrant, switch box or other USB game controller
}

// TypeByName returns the panel type with the given name.
func TypeByName(name string) (PanelType, bool) {
	for _, t := range PanelTypes {
		if t.Name == name {
			return t, true
		}
	}
	return PanelType{}, false
}

// TypeByCode returns the panel type with the given code.
func TypeByCode(c TypeCode) (PanelType, bool) {
	for _, t := range PanelTypes {
		if t.Code == c {
			return t, true
		}
	}
	return PanelType{}, false
}

// SimVar is a frozen number for a simulator variable. fs.Variable IDs come
// from declaration order and must never go on the wire; these do.
type SimVar struct {
	Num  uint16
	Name string // fs.Variable name
}

// SimVars lists the frozen sim-variable numbers. Append only.
var SimVars = []SimVar{
	{1, "HEADING_BUG"},
	{2, "PRESSURE_ALTITUDE"},
	{3, "BARO_SETTING_MB"},
	{4, "NAV_OBS"},
	{5, "NAV_SOURCE"},
	{6, "MASTER_BATTERY"},
	{7, "ALTERNATOR"},
	{8, "STROBE_LIGHTS"},
	{9, "LANDING_LIGHTS"},
	{10, "TAXI_LIGHTS"},
	{11, "BEACON_LIGHTS"},
	{12, "NAV_LIGHTS"},
	{13, "AP_MASTER"},
	{14, "AP_HEADING_HOLD"},
	{15, "AP_ALTITUDE_HOLD"},
	{16, "AP_VERTICAL_SPEED_HOLD"},
	{17, "AP_NAV_HOLD"},
	{18, "AP_FLIGHT_DIR_HOLD"},
	{19, "AP_APPROACH_HOLD"},
	{20, "AP_FLC_HOLD"},
	{21, "AP_VERTICAL_SPEED"},
	{22, "AP_ALTITUDE"},
	{23, "AP_HEADING_ARM"},
	{24, "AP_NAV_ARM"},
	{25, "AP_APPROACH_ARM"},
	{26, "AP_ALTITUDE_ARM"},
	{27, "AP_VS_ARM"},
	{28, "AP_FLC_ARM"},
	{29, "FLAPS"},
	{30, "SPOILERS"},
	{31, "ELEVATOR_TRIM"},
	{32, "PITOT_HEAT"},
	{33, "PARKING_BRAKE"},
	{34, "LANDING_GEAR_DOWN"},
	{35, "FUEL_PUMP"},
	{36, "FUEL_SHUTOFF_VALVE"},
	{37, "FUEL_TANK_SELECTOR"},
	{38, "THROTTLE"},
	{39, "MIXTURE"},
	{40, "PROPELLER_PITCH"},
	{41, "REVERSE_THRUST"},
	{42, "MAGNETO_BOTH"},
	{43, "MAGNETO_RIGHT"},
	{44, "MAGNETO_LEFT"},
	{45, "CARB_HEAT"},
	{46, "COM_RADIO_ACTIVE_TOGGLE"},
	{47, "COM_RADIO_STANDBY_SWAP"},
	{48, "COM_RADIO_FREQ_WHOLE"},
	{49, "COM_RADIO_FREQ_FRACT"},
	{50, "NAV_RADIO_ACTIVE_TOGGLE"},
	{51, "NAV_RADIO_STANDBY_SWAP"},
	{52, "NAV_RADIO_FREQ_WHOLE"},
	{53, "NAV_RADIO_FREQ_FRACT"},
	{54, "TRANSPONDER_DIGIT_1"},
	{55, "TRANSPONDER_DIGIT_2"},
	{56, "TRANSPONDER_DIGIT_3"},
	{57, "TRANSPONDER_DIGIT_4"},
	{58, "TRANSPONDER_STATE"},
	{59, "TRANSPONDER"},
	{60, "TRANSPONDER_IDENT"},
	{61, "AP_AIRSPEED"},
	{62, "COM_RADIO_STANDBY_SET"}, // value: kHz
	{63, "NAV_RADIO_STANDBY_SET"}, // value: kHz
}

// SimVarByName returns the frozen number for an fs.Variable name.
func SimVarByName(name string) (uint16, bool) {
	for _, v := range SimVars {
		if v.Name == name {
			return v.Num, true
		}
	}
	return 0, false
}

// SimVarName returns the fs.Variable name for a frozen number.
func SimVarName(num uint16) (string, bool) {
	for _, v := range SimVars {
		if v.Num == num {
			return v.Name, true
		}
	}
	return "", false
}
