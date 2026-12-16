// Package g5 is a G5-style electronic flight instrument (G5#n): a 3.5"
// portrait colour screen with one selection knob that turns and pushes,
// and a power button. It is two panel types, as the real unit is
// installed in two ways: the attitude indicator (garmin.g5), which starts
// on the PFD page (its HSI page is off unless the installer enables it),
// and the HSI (garmin.g5hsi), which starts on the HSI page and can show
// the PFD page, so it is the standby attitude indicator too.
//
// The behaviour follows the G5 Electronic Flight Instrument Pilot's Guide
// for Certified Aircraft (190-01112-12 Rev. M, software 8.70), cited as
// "PG n.n" by section, and the installer's settings follow the G5 Part 23
// AML STC Installation Manual (190-01112-10 Rev. 32), cited as "IM n.n".
// It is a clean-room panel: everything is drawn with
// our own simple shapes and the Go fonts; nothing is copied from the
// guide's figures or from Garmin's software (gns/README.md). The guide
// was read as text: its figures could not be viewed, so where they alone
// show something, README.md says what fshub chose.
//
// The panel reads labels, sends SIM_SET for the altimeter setting and NAV
// 1's course, and sets the heading bug and the selected altitude as a unit
// of the AP 1 controls (panels/avsys), so two G5s, or a G5 and any other
// display, keep the same bugs (PG 1.6.1: crossfill of baro, heading and
// altitude bugs). Attitude, air data and GPS come from the sensors the
// cockpit profile binds (panels/sensor); the drawing helpers, the CDI
// source and bearing reading, the flight director and the air data maths
// are shared with the other Garmin displays (panels/garmin/efis).
package g5

import (
	"context"
	"image"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/garmin/efis"
	"github.com/irai/fshub/panels/navbus"
)

// Panel type names. People pick one when they turn a G5 on: Type is the
// attitude indicator, TypeHSI the HSI (PG 1: "installed as an attitude
// display indicator (ADI) and/or horizontal situation indicator (HSI)").
const (
	Type    = "garmin.g5"
	TypeHSI = "garmin.g5hsi"
)

// Screen size in panel pixels: the G5's 3.5" display is 320 x 240 pixels,
// mounted upright (the unit is 3.42" wide and 3.60" tall, IM 1.7.1).
const (
	W = 240
	H = 320
)

// The two pages (PG 1.5.1).
const (
	pagePFD = "PFD"
	pageHSI = "HSI"
)

func init() {
	panels.Register(panels.Info{Type: Type, Title: "G5 ADI", Group: panels.GroupDisplays, Screen: true, User: true,
		New: factory(Type)})
	panels.Register(panels.Info{Type: TypeHSI, Title: "G5 HSI", Group: panels.GroupDisplays, Screen: true, User: true,
		New: factory(TypeHSI)})
}

// factory makes panels of type typ.
func factory(typ string) panels.Factory {
	return func(cfg panels.Config) (bus.Panel, error) {
		in := installFrom(cfg.Options)
		if typ == TypeHSI {
			in.startHSI, in.hsiPage = true, true
		}
		p := NewWith(in)
		p.typ = typ
		p.loadSettings(cfg.Store, cfg.Options["key"])
		return p, nil
	}
}

// Battery Status display (PG 2.1.7, an installation setting).
const (
	battAlways    = "always"    // always shown at the top left
	battOnBattery = "onbattery" // shown on battery power, or with a press of the power button
	battNone      = "none"      // no battery: never shown
)

// install is what the installer configures on the real unit, in its
// configuration mode (IM 6.3.6; PG 1.5.1, 2.1.2.1, 2.1.7, 3.5.1, 4.1,
// 4.2). The pilot cannot change it; panel options set it (installFrom).
// The defaults are the Installation Manual's settings for an attitude
// indicator (IM 5.3.1) and for a DG/HSI (IM 5.9.2).
type install struct {
	startHSI   bool    // Power Up Page HSI: the unit starts on the HSI page (the G5 HSI)
	hsiPage    bool    // Display, HSI Page: Disabled on an attitude indicator, Enabled on an HSI
	skyPointer bool    // Roll Display: the sky pointer (else the ground pointer, the default, PG 2.1.2.1)
	stdTurn    bool    // Standard Turn Roll Reference: Show marks the standard rate bank on the roll scale
	battery    string  // Show Battery Status: battAlways, battOnBattery, or battNone (no battery)
	autoOff    bool    // Automatic Power Off: On Ground Only (else never)
	gpsData    bool    // GPS Data Field: Show the ground speed
	baro       string  // Units, Pressure: unitInHg, unitHPa or unitMB
	gad13      bool    // a GAD 13: OAT, TAS and the wind (PG 4.2)
	gpss       bool    // a GAD 29B/29D with an analog autopilot: the GPSS menu item (PG 4.1)
	unusualPFD bool    // back to the PFD page at an unusual attitude (PG 1.5.1 note)
	espBank    float64 // the ESP roll limit, 45 to 60° (PG 3.5.1)
	hdgSync    bool    // Heading Bug Auto Sync Mode available (PG 3.3.5.2.1)
	tone       bool    // the altitude alert tone is wired to the audio panel (PG 2.1.3.2)
}

// defaultInstall is an attitude indicator as the Installation Manual sets
// one up (IM 5.3.1), with a GAD 13.
var defaultInstall = install{battery: battOnBattery, autoOff: true, gpsData: true, baro: unitInHg, gad13: true,
	unusualPFD: true, espBank: 45, tone: true}

// installFrom reads the installation from panel options:
//
//	hsi=on           the HSI page on the attitude indicator
//	pointer=sky      the sky pointer (default the ground pointer)
//	stdturn=show     the standard rate turn roll reference
//	battery=always   the battery status always shown (or none: no battery)
//	autooff=never    no automatic power off on the ground
//	gpsdata=hide     no ground speed field
//	baro=hpa         altimeter setting units: inhg (default), hpa or mb
//	gad13=off        no GAD 13: no OAT, TAS or wind
//	gpss=on          a GAD 29B/29D: the GPSS menu item
//	unusual=off      stay on the HSI page at an unusual attitude
//	espbank=60       the ESP roll limit, 45 to 60°
//	hdgsync=on       Heading Bug Auto Sync Mode
//	tone=off         no altitude alert tone
func installFrom(opts map[string]string) install {
	in := defaultInstall
	in.hsiPage = opts["hsi"] == "on"
	in.skyPointer = opts["pointer"] == "sky"
	in.stdTurn = opts["stdturn"] == "show"
	switch opts["battery"] {
	case battAlways, battNone:
		in.battery = opts["battery"]
	}
	in.autoOff = opts["autooff"] != "never"
	in.gpsData = opts["gpsdata"] != "hide"
	switch strings.ToLower(opts["baro"]) {
	case "hpa":
		in.baro = unitHPa
	case "mb":
		in.baro = unitMB
	}
	in.gad13 = opts["gad13"] != "off"
	in.gpss = opts["gpss"] == "on"
	in.unusualPFD = opts["unusual"] != "off"
	if v, err := strconv.Atoi(opts["espbank"]); err == nil && v >= 45 && v <= 60 {
		in.espBank = float64(v)
	}
	in.hdgSync = opts["hdgsync"] == "on"
	in.tone = opts["tone"] != "off"
	return in
}

// Altimeter setting units (PG 2.1.3.1, IM Units page).
const (
	unitInHg = "inHg"
	unitHPa  = "hPa"
	unitMB   = "mb"
)

// Bearing pointer sources (PG 2.2.1.1).
const (
	brgNone = "None"
	brgGPS  = "GPS"
	brgVLOC = "VLOC"
)

// settings are the pilot's choices.
type settings struct {
	page      string    // pagePFD or pageHSI
	brg       [2]string // Bearing Pointer 1 and 2: brgNone, brgGPS, brgVLOC
	backlight int       // the manual backlight level, 1 to 100 % (PG 1.4.2)
	blAuto    bool      // the backlight follows the ambient light
	esp       bool      // Electronic Stability & Protection enabled (PG 3.5)
	gpssOn    bool      // GPSS selected (PG 4.1.1)
}

// defaultSettings are a new unit's.
var defaultSettings = settings{page: pagePFD, brg: [2]string{brgNone, brgNone},
	backlight: 100, blAuto: true, esp: true}

// Panel is a G5. Its methods are safe for concurrent use.
type Panel struct {
	in  install
	typ string // the panel type: Type or TypeHSI

	mu       sync.Mutex
	port     bus.Port
	ctlOnce  sync.Once
	controls *avsys.Controls // ctl()
	trend    efis.Trends     // the airspeed and turn rate trends
	alert    efis.AltAlert   // selected altitude alerting
	now      func() time.Time
	set      settings
	menu     menuState
	power    powerState
	// pend holds the altimeter setting and course the panel just sent,
	// shown until the simulator reports them, so a fast knob builds on its
	// own steps
	pend map[string]pending
	// msgAck is the set of messages the pilot last saw; a different set
	// flashes the [!] indicator again (PG 1.6)
	msgAck string
	// syncing: Heading Bug Auto Sync Mode is active (PG 3.3.5.2.1); it is
	// not saved, as it ends with the autopilot
	syncing bool
	aural   aural // the altitude alert tone (sound.go)
	// the settings as last saved in the instance's store (settings.go)
	store bus.Store
	key   string
	saved string
}

// pending is a value the panel sent and when.
type pending struct {
	v  float64
	at time.Time
}

// pendingFor is how long a value the panel sent is shown instead of what
// the simulator reports.
const pendingFor = 1500 * time.Millisecond

// New returns a G5 attitude indicator in the default installation.
func New() *Panel { return NewWith(defaultInstall) }

// NewHSI returns a G5 HSI in the default installation.
func NewHSI() *Panel {
	in := defaultInstall
	in.startHSI, in.hsiPage = true, true // IM 5.9.2: HSI Page Enabled, Power Up Page HSI
	p := NewWith(in)
	p.typ = TypeHSI
	return p
}

// NewWith returns a G5 with the given installation.
func NewWith(in install) *Panel {
	p := &Panel{in: in, typ: Type, now: time.Now, set: defaultSettings, pend: map[string]pending{}}
	if in.startHSI && in.hsiPage {
		p.set.page = pageHSI // PG 1.5.1 note: the page shown at power on
	}
	p.power = powerState{on: true, battPct: 100}
	return p
}

// Descriptor implements bus.Panel.
func (p *Panel) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor(p.typ, bus.KindSoftware)
	d.Impl = "fshub g5"
	d.Roles = []string{"display", "adi"}
	if p.typ == TypeHSI {
		d.Roles = []string{"display", "hsi", "adi"}
	}
	d.Subscribes = []labels.Label{labels.Attitude, labels.AirData, labels.GPSPosition, labels.SimInfo, labels.NavReceiver,
		labels.CDISource, labels.NavSolution, labels.VertSolution, labels.APState, labels.AFCSState, labels.Airframe}
	d.Accepts = []labels.Cmd{labels.CmdKey, labels.CmdKnob}
	d.Caps = []string{"screen.240x320"}
	p.ctl().Describe(&d)
	return d
}

// ctl returns the unit's controls of the autopilot system: the heading
// bug and the selected altitude (panels/avsys).
func (p *Panel) ctl() *avsys.Controls {
	p.ctlOnce.Do(func() { p.controls = avsys.NewControls("g5", avsys.APC) })
	return p.controls
}

// Run implements bus.Panel. Commands go out through the autopilot
// controls (ctl), one at a time, in the order the controls were moved.
// The battery is charged or drained every second whether the screen is
// drawn or not.
func (p *Panel) Run(ctx context.Context, port bus.Port) error {
	p.mu.Lock()
	p.port = port
	p.mu.Unlock()
	port.Subscribe(p.Descriptor().Subscribes...)
	navbus.ServeInput(port, p)
	avsys.Watch(port) // AP 1's active unit: the autopilot whose modes are shown
	p.ctl().Start(ctx, port)
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	sync := time.NewTicker(250 * time.Millisecond) // Heading Bug Auto Sync
	defer sync.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-tick.C:
			p.tickPower(port)
		case <-sync.C:
			p.autoSync()
		}
	}
}

// pendingOr returns the value last sent for name if it is recent, else
// cur.
func (p *Panel) pendingOr(name string, cur float64) float64 {
	p.mu.Lock()
	defer p.mu.Unlock()
	if pv, ok := p.pend[name]; ok && p.now().Sub(pv.at) < pendingFor {
		return pv.v
	}
	return cur
}

func (p *Panel) setPending(name string, v float64) {
	p.mu.Lock()
	p.pend[name] = pending{v, p.now()}
	p.mu.Unlock()
}

// Draw implements bus.Screen.
func (p *Panel) Draw() image.Image { return p.DrawScaled(1) }

// DrawScaled renders the display at s device pixels per panel pixel.
func (p *Panel) DrawScaled(s int) image.Image {
	c := gfx.NewScaled(W, H, s)
	render(c, p.snapshot())
	return c.Img
}

// round rounds v to the nearest multiple of step.
func round(v, step float64) float64 { return math.Round(v/step) * step }
