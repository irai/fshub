package fs

type KeySequence struct {
	Name string
	Seq  []byte
}

// Arduino keyboard constants
const (
	KEY_LEFT_CTRL   = 0x80
	KEY_LEFT_SHIFT  = 0x81
	KEY_LEFT_ALT    = 0x82
	KEY_LEFT_GUI    = 0x83
	KEY_RIGHT_CTRL  = 0x84
	KEY_RIGHT_SHIFT = 0x85
	KEY_RIGHT_ALT   = 0x86
	KEY_RIGHT_GUI   = 0x87

	KEY_UP_ARROW    = 0xDA
	KEY_DOWN_ARROW  = 0xD9
	KEY_LEFT_ARROW  = 0xD8
	KEY_RIGHT_ARROW = 0xD7
	KEY_BACKSPACE   = 0xB2
	KEY_TAB         = 0xB3
	KEY_RETURN      = 0xB0
	KEY_ESC         = 0xB1
	KEY_INSERT      = 0xD1
	KEY_DELETE      = 0xD4
	KEY_PAGE_UP     = 0xD3
	KEY_PAGE_DOWN   = 0xD6
	KEY_HOME        = 0xD2
	KEY_END         = 0xD5
	KEY_CAPS_LOCK   = 0xC1
	KEY_F1          = 0xC2
	KEY_F2          = 0xC3
	KEY_F3          = 0xC4
	KEY_F4          = 0xC5
	KEY_F5          = 0xC6
	KEY_F6          = 0xC7
	KEY_F7          = 0xC8
	KEY_F8          = 0xC9
	KEY_F9          = 0xCA
	KEY_F10         = 0xCB
	KEY_F11         = 0xCC
	KEY_F12         = 0xCD
	KEY_F13         = 0xF0
	KEY_F14         = 0xF1
	KEY_F15         = 0xF2
	KEY_F16         = 0xF3
	KEY_F17         = 0xF4
	KEY_F18         = 0xF5
	KEY_F19         = 0xF6
	KEY_F20         = 0xF7
	KEY_F21         = 0xF8
	KEY_F22         = 0xF9
	KEY_F23         = 0xFA
	KEY_F24         = 0xFB
)

// Define missing keys for Arduino. These are already defined in Teensy.
const (
	nonprinting     = 136 // it's a non-printing key (not a modifier)
	KEY_PRINTSCREEN = 70 + nonprinting
	KEY_SCROLL_LOCK = 71 + nonprinting
	KEY_PAUSE       = 72 + nonprinting
	KEY_RIGHT       = 79 + nonprinting
	KEY_LEFT        = 80 + nonprinting
	KEY_DOWN        = 81 + nonprinting
	KEY_UP          = 82 + nonprinting
	KEY_NUM_LOCK    = 83 + nonprinting
	KEYPAD_SLASH    = 84 + nonprinting
	KEYPAD_ASTERIX  = 85 + nonprinting
	KEYPAD_MINUS    = 86 + nonprinting
	KEYPAD_PLUS     = 87 + nonprinting
	KEYPAD_ENTER    = 88 + nonprinting
	KEYPAD_1        = 89 + nonprinting
	KEYPAD_2        = 90 + nonprinting
	KEYPAD_3        = 91 + nonprinting
	KEYPAD_4        = 92 + nonprinting
	KEYPAD_5        = 93 + nonprinting
	KEYPAD_6        = 94 + nonprinting
	KEYPAD_7        = 95 + nonprinting
	KEYPAD_8        = 96 + nonprinting
	KEYPAD_9        = 97 + nonprinting
	KEYPAD_0        = 98 + nonprinting
	KEYPAD_PERIOD   = 99 + nonprinting
)

var (
	// masterOnKeys     = KeySequence{Name: "", Seq: []byte{KEY_RIGHT_CTRL, 'M'}} // custom Key
	// masterOffKeys    = KeySequence{Name: "", Seq: []byte{KEY_RIGHT_ALT, 'M'}}  // custom Key
	// masterBatteryKeys    = KeySequence{Name: "master switch", Seq: []byte{KEY_LEFT_ALT, 'b'}}
	// masterKeys       = KeySequence{Name: "master keys", Seq: []byte{'M'}}
	masterOnKeys  = KeySequence{Name: "master on", Seq: []byte{KEY_RIGHT_CTRL, 'b'}} // custom Key
	masterOffKeys = KeySequence{Name: "master off", Seq: []byte{KEY_RIGHT_ALT, 'b'}} // custom Key
	// alternatorKeys    = KeySequence{Name: "master alternator on", Seq: []byte{KEY_LEFT_ALT, 'a'}}
	alternatorOnKeys  = KeySequence{Name: "master and alternator on", Seq: []byte{KEY_RIGHT_CTRL, 'a'}} // custom
	alternatorOffKeys = KeySequence{Name: "master and alternator off", Seq: []byte{KEY_RIGHT_ALT, 'a'}} // custom
	avionics          = KeySequence{Name: "avionics switch", Seq: []byte{KEY_PAGE_UP}}
	avionicsOnKeys    = KeySequence{Name: "avionics on", Seq: []byte{KEY_RIGHT_CTRL, KEY_PAGE_UP}} // custom Key
	avionicsOffKeys   = KeySequence{Name: "avionics off", Seq: []byte{KEY_RIGHT_ALT, KEY_PAGE_UP}} // custom Key
	atcKeys           = KeySequence{Name: "", Seq: []byte{KEY_SCROLL_LOCK, KEY_HOME}}
	gearDownKeys      = KeySequence{Name: "gear down", Seq: []byte{KEY_LEFT_CTRL, 'g'}}
	gearUpKeys        = KeySequence{Name: "gear up", Seq: []byte{KEY_RIGHT_ALT, 'g'}}
	carbHeatKeys      = KeySequence{Name: "", Seq: []byte{'h'}}
	carbHeatOnKeys    = KeySequence{Name: "carb heat on", Seq: []byte{KEY_RIGHT_CTRL, 'i'}} // anti ice in cesna 152
	carbHeatOffKeys   = KeySequence{Name: "carb heat off", Seq: []byte{KEY_RIGHT_ALT, 'i'}} // anti ice in cesna 152
	pitotHeatKeys     = KeySequence{Name: "", Seq: []byte{'H'}}
	pitotHeatOnKeys   = KeySequence{Name: "pitot heat on", Seq: []byte{KEY_RIGHT_CTRL, 'h'}}
	pitotHeatOffKeys  = KeySequence{Name: "pitot heat off", Seq: []byte{KEY_RIGHT_ALT, 'h'}}
	// keys mixtureIncreaseDefaultKeys =[]byte { KEY_LEFT_SHIFT, KEY_LEFT_CTRL, KEY_F3 }
	mixtureIncreaseKeys = []byte{KEY_RIGHT_CTRL, KEY_F3} // custom key
	// keys mixtureDecreaseDefaultKeys =[]byte { KEY_LEFT_SHIFT, KEY_LEFT_CTRL, KEY_F2 }
	mixtureDecreaseKeys     = KeySequence{Name: "", Seq: []byte{KEY_RIGHT_ALT, KEY_F3}} // custom key
	mixtureLeanKeys         = KeySequence{Name: "", Seq: []byte{KEY_LEFT_SHIFT, KEY_LEFT_CTRL, KEY_F1}}
	mixtureRichKeys         = KeySequence{Name: "", Seq: []byte{KEY_LEFT_SHIFT, KEY_LEFT_CTRL, KEY_F4}}
	fuelPumpKeys            = KeySequence{Name: "", Seq: []byte{KEY_LEFT_ALT, 'p'}}
	fuelPumpOnKeys          = KeySequence{Name: "", Seq: []byte{KEY_RIGHT_CTRL, 'p'}} // custom key
	fuelPumpOffKeys         = KeySequence{Name: "", Seq: []byte{KEY_RIGHT_ALT, 'p'}}  // custom key
	fuelValveKeys           = KeySequence{Name: "", Seq: []byte{KEY_LEFT_ALT, 'v'}}
	fuelTankOff             = KeySequence{Name: "", Seq: []byte{KEY_LEFT_ALT, 'v'}}
	fuelTankLeft            = KeySequence{Name: "", Seq: []byte{KEY_RIGHT_CTRL, 'o'}} // custom key
	fuelTankRight           = KeySequence{Name: "", Seq: []byte{KEY_RIGHT_ALT, 'o'}}  // custom key
	taxiLightToggleh        = KeySequence{Name: "", Seq: []byte{KEY_LEFT_ALT, 'j'}}
	taxiLightOnKeys         = KeySequence{Name: "", Seq: []byte{KEY_RIGHT_CTRL, 't'}} // custom key
	taxiLightOffKeys        = KeySequence{Name: "", Seq: []byte{KEY_RIGHT_ALT, 't'}}  // custom key
	navLightToggleKeys      = KeySequence{Name: "", Seq: []byte{KEY_LEFT_ALT, 'n'}}
	navLightOnKeys          = KeySequence{Name: "", Seq: []byte{KEY_RIGHT_CTRL, 'n'}} // custom key
	navLightOffKeys         = KeySequence{Name: "", Seq: []byte{KEY_RIGHT_ALT, 'n'}}  // custom key
	strobeLightToggleKeys   = KeySequence{Name: "", Seq: []byte{'o'}}
	strobeLightOnKeys       = KeySequence{Name: "", Seq: []byte{KEY_RIGHT_CTRL, 's'}} // custom key
	strobeLightOffKeys      = KeySequence{Name: "", Seq: []byte{KEY_RIGHT_ALT, 's'}}  // custom key
	beaconLightToggleKeys   = KeySequence{Name: "", Seq: []byte{KEY_LEFT_ALT, 'h'}}
	beaconLightOnKeys       = KeySequence{Name: "", Seq: []byte{KEY_RIGHT_CTRL, 'b'}} // custom key
	beaconLightOffKeys      = KeySequence{Name: "", Seq: []byte{KEY_RIGHT_ALT, 'b'}}  // custom key
	landingLightToggleKeys  = KeySequence{Name: "", Seq: []byte{KEY_LEFT_CTRL, 'l'}}
	landingLightOnKeys      = KeySequence{Name: "", Seq: []byte{KEY_RIGHT_CTRL, 'l'}} // custom key
	landingLightOffKeys     = KeySequence{Name: "", Seq: []byte{KEY_RIGHT_ALT, 'l'}}  // custom key
	viewDashboardFirstKeys  = KeySequence{Name: "", Seq: []byte{KEY_LEFT_CTRL, '1'}}
	throtleIncreaseKeys     = KeySequence{Name: "", Seq: []byte{KEY_F3}}
	throtleDecreaseKeys     = KeySequence{Name: "", Seq: []byte{KEY_F2}}
	throtleMaxKeys          = KeySequence{Name: "", Seq: []byte{KEY_LEFT_SHIFT, '0'}} // no max key available - set a custom key in FS - Throtle 1 Full
	throtleCutKeys          = KeySequence{Name: "", Seq: []byte{KEY_F1}}
	viewDashboardNextKeys   = KeySequence{Name: "", Seq: []byte{'a'}}
	trimDown                = KeySequence{Name: "", Seq: []byte{KEYPAD_7}}
	trimUp                  = KeySequence{Name: "", Seq: []byte{KEYPAD_1}}
	propellerHiKeys         = KeySequence{Name: "", Seq: []byte{KEY_LEFT_CTRL, KEY_F1}}
	propellerLowKeys        = KeySequence{Name: "", Seq: []byte{KEY_LEFT_CTRL, KEY_F4}}
	propellerIncreaseKeys   = KeySequence{Name: "", Seq: []byte{KEY_LEFT_CTRL, KEY_F3}}
	propellerDecreaseKeys   = KeySequence{Name: "", Seq: []byte{KEY_LEFT_CTRL, KEY_F2}}
	parkingBreakKeys        = KeySequence{Name: "", Seq: []byte{KEY_LEFT_CTRL, KEYPAD_PERIOD}}
	magnetoStartKeys        = KeySequence{Name: "", Seq: []byte{KEY_LEFT_ALT, 'G'}}
	magnetoLeftKeys         = KeySequence{Name: "", Seq: []byte{KEY_LEFT_ALT, 'S'}}
	magnetoRightKeys        = KeySequence{Name: "", Seq: []byte{KEY_LEFT_ALT, 'D'}}
	magnetoBothKeys         = KeySequence{Name: "", Seq: []byte{KEY_LEFT_ALT, 'F'}}
	magnetoOffKeys          = KeySequence{Name: "", Seq: []byte{KEY_LEFT_ALT, 'Q'}}
	flapsRetractKeys        = KeySequence{Name: "flaps retracted", Seq: []byte{KEY_F5}}
	flaps10Keys             = KeySequence{Name: "flaps 10%", Seq: []byte{KEY_LEFT_ALT, 'f'}} // not available - set custom key in FS - Flaps 1
	flaps20Keys             = KeySequence{Name: "flaps 20%", Seq: []byte{KEY_LEFT_ALT, 'g'}} // not available - set custom key in FS - Flaps 2
	flapsFullKeys           = KeySequence{Name: "flaps full", Seq: []byte{KEY_F8}}
	com1StbFreqFocusKeys    = KeySequence{Name: "com1 focus", Seq: []byte{'c'}} // pre condition to set focus
	com1StbFreqUpKeys       = KeySequence{Name: "com1 freq up", Seq: []byte{KEY_LEFT_CTRL, KEYPAD_PLUS}}
	com1StbFreqDownKeys     = KeySequence{Name: "com1 frew down", Seq: []byte{KEY_LEFT_CTRL, KEYPAD_MINUS}}
	com1StbFreqDecFocusKeys = KeySequence{Name: "com1 decimal focus", Seq: []byte{'t', 'c', 'c'}} // pre condition to set focus
	com1StbFreqDecUpKeys    = KeySequence{Name: "com1 decimal freq up", Seq: []byte{KEY_LEFT_CTRL, KEYPAD_PLUS}}
	com1StbFreqDecDownKeys  = KeySequence{Name: "com1 decimal freq down", Seq: []byte{KEY_LEFT_CTRL, KEYPAD_MINUS}}
	com1StbSwapKeys         = KeySequence{Name: "com1 swap", Seq: []byte{KEY_LEFT_ALT, 'u'}}
	increaseAltKeys         = KeySequence{Name: "altitute increase", Seq: []byte{KEY_LEFT_CTRL, KEY_PAGE_UP}}
	decreaseAltKeys         = KeySequence{Name: "altitude decrease", Seq: []byte{KEY_LEFT_CTRL, KEY_PAGE_DOWN}}
	incHeadingBugKeys       = KeySequence{Name: "heading bug increase", Seq: []byte{KEY_LEFT_CTRL, KEY_INSERT}}
	decHeadingBugKeys       = KeySequence{Name: "heading bug decrease", Seq: []byte{KEY_LEFT_CTRL, KEY_DELETE}}
)
