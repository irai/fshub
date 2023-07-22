package fs2020

import "github.com/irai/fshub/fs"

type KeySequence struct {
	Name string
	Seq  []byte
}

// Send single byte code to the controller. These will be converted to
// the final keycode by the teensy/arduino.
const (
	FS_KEY_LEFT_CTRL   = (0 | 0x80)
	FS_KEY_LEFT_SHIFT  = (1 | 0x80)
	FS_KEY_LEFT_ALT    = (2 | 0x80)
	FS_KEY_LEFT_GUI    = (3 | 0x80)
	FS_KEY_RIGHT_CTRL  = (4 | 0x80)
	FS_KEY_RIGHT_SHIFT = (5 | 0x80)
	FS_KEY_RIGHT_ALT   = (6 | 0x80)
	FS_KEY_RIGHT_GUI   = (7 | 0x80)
	FS_KEY_UP_ARROW    = (8 | 0x80)
	FS_KEY_DOWN_ARROW  = (9 | 0x80)
	FS_KEY_LEFT_ARROW  = (10 | 0x80)
	FS_KEY_RIGHT_ARROW = (11 | 0x80)
	FS_KEY_BACKSPACE   = (12 | 0x80)
	FS_KEY_TAB         = (13 | 0x80)
	FS_KEY_RETURN      = (14 | 0x80)
	FS_KEY_ESC         = (15 | 0x80)
	FS_KEY_INSERT      = (16 | 0x80)
	FS_KEY_DELETE      = (17 | 0x80)
	FS_KEY_PAGE_UP     = (18 | 0x80)
	FS_KEY_PAGE_DOWN   = (19 | 0x80)
	FS_KEY_HOME        = (20 | 0x80)
	FS_KEY_END         = (21 | 0x80)
	FS_KEY_CAPS_LOCK   = (22 | 0x80)
	FS_KEY_F1          = (23 | 0x80)
	FS_KEY_F2          = (24 | 0x80)
	FS_KEY_F3          = (25 | 0x80)
	FS_KEY_F4          = (26 | 0x80)
	FS_KEY_F5          = (27 | 0x80)
	FS_KEY_F6          = (28 | 0x80)
	FS_KEY_F7          = (29 | 0x80)
	FS_KEY_F8          = (30 | 0x80)
	FS_KEY_F9          = (31 | 0x80)
	FS_KEY_F10         = (32 | 0x80)
	FS_KEY_F11         = (33 | 0x80)
	FS_KEY_F12         = (34 | 0x80)
	FS_KEY_F13         = (35 | 0x80)
	FS_KEY_F14         = (36 | 0x80)
	FS_KEY_F15         = (37 | 0x80)
	FS_KEY_F16         = (38 | 0x80)
	FS_KEY_F17         = (39 | 0x80)
	FS_KEY_F18         = (40 | 0x80)
	FS_KEY_F19         = (41 | 0x80)
	FS_KEY_AA          = (42 | 0x80) // Marker : 0xAA - do not translate
	FS_KEY_F21         = (43 | 0x80)
	FS_KEY_F22         = (44 | 0x80)
	FS_KEY_F23         = (45 | 0x80)
	FS_KEY_F24         = (46 | 0x80)
	FS_KEY_PRINTSCREEN = (47 | 0x80)
	FS_KEY_SCROLL_LOCK = (48 | 0x80)
	FS_KEY_PAUSE       = (49 | 0x80)
	FS_KEY_RIGHT       = (50 | 0x80)
	FS_KEY_LEFT        = (51 | 0x80)
	FS_KEY_DOWN        = (52 | 0x80)
	FS_KEY_UP          = (53 | 0x80)
	FS_KEY_NUM_LOCK    = (54 | 0x80)
	FS_KEYPAD_SLASH    = (55 | 0x80)
	FS_KEYPAD_ASTERIX  = (56 | 0x80)
	FS_KEYPAD_MINUS    = (57 | 0x80)
	FS_KEYPAD_PLUS     = (58 | 0x80)
	FS_KEYPAD_ENTER    = (59 | 0x80)
	FS_KEYPAD_1        = (60 | 0x80)
	FS_KEYPAD_2        = (61 | 0x80)
	FS_KEYPAD_3        = (62 | 0x80)
	FS_KEYPAD_4        = (63 | 0x80)
	FS_KEYPAD_5        = (64 | 0x80)
	FS_KEYPAD_6        = (65 | 0x80)
	FS_KEYPAD_7        = (66 | 0x80)
	FS_KEYPAD_8        = (67 | 0x80)
	FS_KEYPAD_9        = (68 | 0x80)
	FS_KEYPAD_0        = (69 | 0x80)
	FS_KEYPAD_PERIOD   = (70 | 0x80)
)

const ResetKeyboardCmd = 0xAB // magic value to reset keyboard buffer

var (
	resetKeyboardKeys = KeySequence{Name: fs.NameResetKeyboard, Seq: []byte{ResetKeyboardCmd}} // magic sequence to reset buffer queue
	// masterBatteryKeys    = KeySequence{Name: "master switch", Seq: []byte{KEY_LEFT_ALT, 'b'}}
	// masterKeys       = KeySequence{Name: "master keys", Seq: []byte{'M'}}
	masterOnKeys  = KeySequence{Name: fs.NameMasterOn, Seq: []byte{FS_KEY_RIGHT_CTRL, 'b'}} // custom Key
	masterOffKeys = KeySequence{Name: fs.NameMasterOff, Seq: []byte{FS_KEY_RIGHT_ALT, 'b'}} // custom Key
	// alternatorKeys    = KeySequence{Name: "master alternator on", Seq: []byte{KEY_LEFT_ALT, 'a'}}
	alternatorOnKeys  = KeySequence{Name: fs.NameMasterAndAlternatorOn, Seq: []byte{FS_KEY_RIGHT_CTRL, 'a'}} // custom
	alternatorOffKeys = KeySequence{Name: fs.NameMasterAndAlternatorOff, Seq: []byte{FS_KEY_RIGHT_ALT, 'a'}} // custom
	avionics          = KeySequence{Name: fs.NameAvionicsSwitch, Seq: []byte{FS_KEY_PAGE_UP}}
	avionicsOnKeys    = KeySequence{Name: fs.NameAvionicsOn, Seq: []byte{FS_KEY_RIGHT_CTRL, FS_KEY_PAGE_UP}} // custom Key
	avionicsOffKeys   = KeySequence{Name: fs.NameAvionicsOff, Seq: []byte{FS_KEY_RIGHT_ALT, FS_KEY_PAGE_UP}} // custom Key
	atcToggleKeys     = KeySequence{Name: "atc toggle", Seq: []byte{FS_KEY_SCROLL_LOCK, FS_KEY_HOME}}
	gearDownKeys      = KeySequence{Name: "gear down", Seq: []byte{FS_KEY_LEFT_CTRL, 'g'}}
	gearUpKeys        = KeySequence{Name: "gear up", Seq: []byte{FS_KEY_RIGHT_ALT, 'g'}}
	carbHeatKeys      = KeySequence{Name: "", Seq: []byte{'h'}}
	carbHeatOnKeys    = KeySequence{Name: "carb heat on", Seq: []byte{FS_KEY_RIGHT_CTRL, 'i'}} // anti ice in cesna 152
	carbHeatOffKeys   = KeySequence{Name: "carb heat off", Seq: []byte{FS_KEY_RIGHT_ALT, 'i'}} // anti ice in cesna 152
	pitotHeatKeys     = KeySequence{Name: "", Seq: []byte{'H'}}
	pitotHeatOnKeys   = KeySequence{Name: "pitot heat on", Seq: []byte{FS_KEY_RIGHT_CTRL, 'h'}}
	pitotHeatOffKeys  = KeySequence{Name: "pitot heat off", Seq: []byte{FS_KEY_RIGHT_ALT, 'h'}}
	// keys mixtureIncreaseDefaultKeys =[]byte { KEY_LEFT_SHIFT, KEY_LEFT_CTRL, KEY_F3 }
	mixtureIncreaseKeys = KeySequence{Name: "mixture increase", Seq: []byte{FS_KEY_RIGHT_CTRL, FS_KEY_F3}} // custom key
	// keys mixtureDecreaseDefaultKeys =[]byte { FS_KEY_LEFT_SHIFT, FS_KEY_LEFT_CTRL, FS_KEY_F2 }
	mixtureDecreaseKeys = KeySequence{Name: "mixture decrease", Seq: []byte{FS_KEY_RIGHT_ALT, FS_KEY_F3}} // custom key
	mixtureLeanKeys     = KeySequence{Name: "mixture lean", Seq: []byte{FS_KEY_LEFT_SHIFT, FS_KEY_LEFT_CTRL, FS_KEY_F1}}
	mixtureRichKeys     = KeySequence{Name: "mixture rich", Seq: []byte{FS_KEY_LEFT_SHIFT, FS_KEY_LEFT_CTRL, FS_KEY_F4}}
	fuelPumpToggleKeys  = KeySequence{Name: "fuel pump toggle", Seq: []byte{FS_KEY_LEFT_ALT, 'p'}}
	fuelPumpOnKeys      = KeySequence{Name: "fuel pump on", Seq: []byte{FS_KEY_RIGHT_CTRL, 'p'}} // custom key
	fuelPumpOffKeys     = KeySequence{Name: "fuel pump off", Seq: []byte{FS_KEY_RIGHT_ALT, 'p'}} // custom key
	// fuelValveKeys           = KeySequence{Name: "", Seq: []byte{FS_KEY_LEFT_ALT, 'v'}}
	fuelTankOffToggle      = KeySequence{Name: "fuel tank off toggle", Seq: []byte{FS_KEY_LEFT_ALT, 'v'}}
	fuelTankLeft           = KeySequence{Name: "fuel tank left", Seq: []byte{FS_KEY_RIGHT_CTRL, 'o'}} // custom key
	fuelTankRight          = KeySequence{Name: "fuel tank right", Seq: []byte{FS_KEY_RIGHT_ALT, 'o'}} // custom key
	taxiLightToggleh       = KeySequence{Name: "taxi light toggle", Seq: []byte{FS_KEY_LEFT_ALT, 'j'}}
	taxiLightOnKeys        = KeySequence{Name: "taxi light on", Seq: []byte{FS_KEY_RIGHT_CTRL, 't'}} // custom key
	taxiLightOffKeys       = KeySequence{Name: "taxi light off", Seq: []byte{FS_KEY_RIGHT_ALT, 't'}} // custom key
	navLightToggleKeys     = KeySequence{Name: "nav light toggle", Seq: []byte{FS_KEY_LEFT_ALT, 'n'}}
	navLightOnKeys         = KeySequence{Name: "nav light on", Seq: []byte{FS_KEY_RIGHT_CTRL, 'n'}} // custom key
	navLightOffKeys        = KeySequence{Name: "nav light off", Seq: []byte{FS_KEY_RIGHT_ALT, 'n'}} // custom key
	strobeLightToggleKeys  = KeySequence{Name: "strobe light toggle", Seq: []byte{'o'}}
	strobeLightOnKeys      = KeySequence{Name: "strobe light on", Seq: []byte{FS_KEY_RIGHT_CTRL, 's'}} // custom key
	strobeLightOffKeys     = KeySequence{Name: "strobe light off", Seq: []byte{FS_KEY_RIGHT_ALT, 's'}} // custom key
	beaconLightToggleKeys  = KeySequence{Name: "beacon light toggle", Seq: []byte{FS_KEY_LEFT_ALT, 'h'}}
	beaconLightOnKeys      = KeySequence{Name: "beacon light on", Seq: []byte{FS_KEY_RIGHT_CTRL, 'b'}} // custom key
	beaconLightOffKeys     = KeySequence{Name: "beacon light off", Seq: []byte{FS_KEY_RIGHT_ALT, 'b'}} // custom key
	landingLightToggleKeys = KeySequence{Name: "landing light toggle", Seq: []byte{FS_KEY_LEFT_CTRL, 'l'}}
	landingLightOnKeys     = KeySequence{Name: "landing light on", Seq: []byte{FS_KEY_RIGHT_CTRL, 'l'}} // custom key
	landingLightOffKeys    = KeySequence{Name: "landing light off", Seq: []byte{FS_KEY_RIGHT_ALT, 'l'}} // custom key
	viewDashboardFirstKeys = KeySequence{Name: "thottle increase", Seq: []byte{FS_KEY_LEFT_CTRL, '1'}}
	throtleIncreaseKeys    = KeySequence{Name: "thottle increase", Seq: []byte{FS_KEY_F3}}
	throtleDecreaseKeys    = KeySequence{Name: "thottle decrease", Seq: []byte{FS_KEY_F2}}
	throtleMaxKeys         = KeySequence{Name: "thottle fully open", Seq: []byte{FS_KEY_LEFT_SHIFT, '0'}} // no max key available - set a custom key in FS - Throtle 1 Full
	throtleCutKeys         = KeySequence{Name: "thottle iddle cut off", Seq: []byte{FS_KEY_F1}}
	viewDashboardNextKeys  = KeySequence{Name: "", Seq: []byte{'a'}}
	trimDown               = KeySequence{Name: "trim down", Seq: []byte{FS_KEYPAD_7}}
	trimUp                 = KeySequence{Name: "trim up", Seq: []byte{FS_KEYPAD_1}}
	propellerHighKeys      = KeySequence{Name: "propeller max", Seq: []byte{FS_KEY_LEFT_CTRL, FS_KEY_F1}}
	propellerLowKeys       = KeySequence{Name: "propeller min", Seq: []byte{FS_KEY_LEFT_CTRL, FS_KEY_F4}}
	propellerIncreaseKeys  = KeySequence{Name: "propeller increase", Seq: []byte{FS_KEY_LEFT_CTRL, FS_KEY_F3}}
	propellerDecreaseKeys  = KeySequence{Name: "propeller decrease", Seq: []byte{FS_KEY_LEFT_CTRL, FS_KEY_F2}}
	parkingBreakKeys       = KeySequence{Name: "parking brake toggle", Seq: []byte{FS_KEY_LEFT_CTRL, FS_KEYPAD_PERIOD}}
	magnetoStartKeys       = KeySequence{Name: "magnetos start", Seq: []byte{FS_KEY_LEFT_ALT, 'G'}}
	magnetoLeftKeys        = KeySequence{Name: "magnetos left", Seq: []byte{FS_KEY_LEFT_ALT, 'S'}}
	magnetoRightKeys       = KeySequence{Name: "magnetos right", Seq: []byte{FS_KEY_LEFT_ALT, 'D'}}
	magnetoBothKeys        = KeySequence{Name: "magnetos both", Seq: []byte{FS_KEY_LEFT_ALT, 'F'}}
	magnetoOffKeys         = KeySequence{Name: "magnetos off", Seq: []byte{FS_KEY_LEFT_ALT, 'Q'}}
	flapsRetractKeys       = KeySequence{Name: "flaps retracted", Seq: []byte{FS_KEY_F5}}
	flaps10Keys            = KeySequence{Name: "flaps 10%", Seq: []byte{FS_KEY_LEFT_ALT, 'f'}} // not available - set custom key in FS - Flaps 1
	flaps20Keys            = KeySequence{Name: "flaps 20%", Seq: []byte{FS_KEY_LEFT_ALT, 'g'}} // not available - set custom key in FS - Flaps 2
	flapsFullKeys          = KeySequence{Name: "flaps full", Seq: []byte{FS_KEY_F8}}
	// default comm key maps
	com1StbFreqFocusKeys    = KeySequence{Name: "com1 focus", Seq: []byte{'c'}} // pre condition to set focus
	com1StbFreqUpKeys       = KeySequence{Name: "com1 freq up", Seq: []byte{FS_KEY_LEFT_CTRL, FS_KEYPAD_PLUS}}
	com1StbFreqDownKeys     = KeySequence{Name: "com1 freq down", Seq: []byte{FS_KEY_LEFT_CTRL, FS_KEYPAD_MINUS}}
	com1StbFreqDecFocusKeys = KeySequence{Name: "com1 decimal focus", Seq: []byte{'t', 'c', 'c'}} // pre condition to set focus
	com1StbFreqDecUpKeys    = KeySequence{Name: "com1 decimal freq up", Seq: []byte{FS_KEY_LEFT_CTRL, FS_KEYPAD_PLUS}}
	com1StbFreqDecDownKeys  = KeySequence{Name: "com1 decimal freq down", Seq: []byte{FS_KEY_LEFT_CTRL, FS_KEYPAD_MINUS}}
	// com1StbSwapKeys         = KeySequence{Name: "com1 swap", Seq: []byte{FS_KEY_LEFT_ALT, 'u'}}
	com1RadioSwap     = KeySequence{Name: "com1 swap", Seq: []byte{FS_KEY_LEFT_ALT, 'u'}}                   // custom key
	com1RadioWholeInc = KeySequence{Name: "com1 whole freq increment", Seq: []byte{FS_KEY_LEFT_CTRL, '.'}}  // custom key
	com1RadioWholeDec = KeySequence{Name: "com1 whole freq decrement", Seq: []byte{FS_KEY_LEFT_ALT, '.'}}   // custom key
	com1RadioFractInc = KeySequence{Name: "com1 fract freq increment", Seq: []byte{FS_KEY_RIGHT_CTRL, '.'}} // custom key
	com1RadioFractDec = KeySequence{Name: "com1 fract freq decrement", Seq: []byte{FS_KEY_RIGHT_ALT, '.'}}  // custom key
	com2RadioSwap     = KeySequence{Name: "com2 swap", Seq: []byte{FS_KEY_LEFT_SHIFT, ';'}}                 // custom key
	com2RadioWholeInc = KeySequence{Name: "com2 whole freq increment", Seq: []byte{FS_KEY_LEFT_CTRL, ';'}}  // custom key
	com2RadioWholeDec = KeySequence{Name: "com2 whole freq decrement", Seq: []byte{FS_KEY_LEFT_ALT, ';'}}   // custom key
	com2RadioFractInc = KeySequence{Name: "com2 fract freq increment", Seq: []byte{FS_KEY_RIGHT_CTRL, ';'}} // custom key
	com2RadioFractDec = KeySequence{Name: "com2 fract freq decrement", Seq: []byte{FS_KEY_RIGHT_ALT, ';'}}  // custom key
	increaseAltKeys   = KeySequence{Name: "altitute increase", Seq: []byte{FS_KEY_LEFT_CTRL, FS_KEY_PAGE_UP}}
	decreaseAltKeys   = KeySequence{Name: "altitude decrease", Seq: []byte{FS_KEY_LEFT_CTRL, FS_KEY_PAGE_DOWN}}
	SetHeadingBugKeys = KeySequence{Name: fs.NameSetHeadingBug, Seq: []byte{}}
	IncHeadingBugKeys = KeySequence{Name: fs.NameIncHeadingBug, Seq: []byte{FS_KEY_LEFT_CTRL, FS_KEY_INSERT}}
	DecHeadingBugKeys = KeySequence{Name: fs.NameDecHeadingBug, Seq: []byte{FS_KEY_LEFT_CTRL, FS_KEY_DELETE}}

	autoPilotOnKeys             = KeySequence{Name: "auto pilot on", Seq: []byte{FS_KEY_LEFT_ALT, 'z'}}
	autoPilotOffKeys            = KeySequence{Name: "auto pilot off", Seq: []byte{FS_KEY_LEFT_SHIFT, FS_KEY_LEFT_ALT, 'z'}}
	autoPilotHdgOnKeys          = KeySequence{Name: "ap heading hold on", Seq: []byte{FS_KEY_RIGHT_CTRL, 'z'}}  // custom key
	autoPilotHdgOffKeys         = KeySequence{Name: "ap heading hold off", Seq: []byte{FS_KEY_RIGHT_ALT, 'z'}}  // custom key
	autoPilotAltOnKeys          = KeySequence{Name: "ap altitude hold on", Seq: []byte{FS_KEY_RIGHT_CTRL, 'x'}} // custom key
	autoPilotAltOffKeys         = KeySequence{Name: "ap altitude hold off", Seq: []byte{FS_KEY_RIGHT_ALT, 'x'}} // custom key
	autoPilotApproachToggleKeys = KeySequence{Name: "ap approach hold toggle", Seq: []byte{FS_KEY_LEFT_CTRL, 'a'}}
)
