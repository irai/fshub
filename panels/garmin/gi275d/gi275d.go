// Package gi275d is a GI 275D-style standby attitude indicator (GI#n): a
// round 3.125" touch screen with one dual concentric knob, showing
// attitude, airspeed and altitude (the "3-1" configuration), with heading
// below them in the "4-1" configuration, and the VOR/LOC deviation of the
// NAV receiver on the attitude display.
//
// The layout and behaviour follow the GI 275D Pilot's Guide (190-03060-00
// Rev. C, software 3.40, "PG" below). It is a clean-room panel: everything
// is drawn with our own simple shapes and the Go fonts; nothing is copied
// from the guide's figures or from Garmin's software (gns/README.md). The
// attitude display, the air data maths, the aircraft profiles and the bus
// reading are shared with the GDU 1210 (panels/garmin/efis).
//
// The panel reads labels and sends SIM_SET commands for the altimeter
// setting and the course, so it works the same with MSFS, X-Plane and the
// demo aircraft, on the gateway or on any other fshub host. Its attitude,
// air data and GPS come from the sensors the cockpit profile binds
// (panels/sensor), so failing AHRS#1 fails only the attitude. README.md
// says what is built and what differs from the real unit.
package gi275d

import (
	"context"
	"image"
	"log/slog"
	"strconv"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/navbus"
)

// Type is the panel type name.
const Type = "garmin.gi275d"

// Screen size in panel pixels. The unit's screen is round, 3.125" across
// (PG 1-2); fshub draws it on a 480 x 480 square, black outside the
// circle.
const (
	W = 480
	H = 480
	R = 240 // the screen's radius
)

func init() {
	panels.Register(panels.Info{Type: Type, Title: "GI 275D (standby ADI)", Screen: true, User: true,
		New: func(cfg panels.Config) (bus.Panel, error) { return NewWith(installFrom(cfg.Options)), nil }})
}

// install is what the installer configures on the real unit (PG 1-1,
// 2-9 to 2-15, 2-18 to 2-20). The pilot cannot change it; panel options
// set it (installFrom).
type install struct {
	heading    bool    // 4-1: the heading card below the attitude display (else 3-1)
	skyPointer bool    // the roll pointer turns with the sky (else fixed)
	rollArc    bool    // the roll arc line between the ticks
	symbolCol  string  // "yellow" or "white"
	vsiRange   float64 // ±fpm: 2000, 3000 or 4000; it sets the tapes' ranges
	alive      float64 // airspeed "come alive" speed: 20, 30 or 40 kt
	minorTicks bool    // the tapes' minor tick marks
	gsl        bool    // GSL altitude from GPS when the ADC fails
	stdPrev    bool    // a second push of the knob returns to the setting before STD (else 29.92)
	upPitch    float64 // extreme pitch chevrons from this far above the horizon
	downPitch  float64 // and this far below
	fov        float64 // the pitch scale's 2.5° lines out to this pitch
}

// defaultInstall is a 4-1 installation with the common choices.
var defaultInstall = install{heading: true, rollArc: true, symbolCol: "yellow", vsiRange: 2000, alive: 20,
	minorTicks: true, gsl: true, stdPrev: true, upPitch: 40, downPitch: 20, fov: 20}

// installFrom reads the installation from panel options:
//
//	config=3-1           no heading card
//	pointer=sky          the sky pointer (default fixed)
//	rollarc=off          no roll arc line
//	symbol=white         a white aircraft symbol (default yellow)
//	vsi=3000             VSI range ±3000 (or 4000) fpm
//	alive=30             airspeed alive at 30 (or 40) kt
//	ticks=off            no minor tick marks on the tapes
//	gsl=off              no GSL altitude when the ADC fails
//	baro=std             a push from STD sets 29.92, not the setting before
//	extreme=50           extreme pitch chevrons at 50° up and 30° down
func installFrom(opts map[string]string) install {
	in := defaultInstall
	in.heading = opts["config"] != "3-1"
	in.skyPointer = opts["pointer"] == "sky"
	in.rollArc = opts["rollarc"] != "off"
	if opts["symbol"] == "white" {
		in.symbolCol = "white"
	}
	if v, err := strconv.Atoi(opts["vsi"]); err == nil && (v == 3000 || v == 4000) {
		in.vsiRange = float64(v)
	}
	if v, err := strconv.Atoi(opts["alive"]); err == nil && (v == 30 || v == 40) {
		in.alive = float64(v)
	}
	in.minorTicks = opts["ticks"] != "off"
	in.gsl = opts["gsl"] != "off"
	in.stdPrev = opts["baro"] != "std"
	if opts["extreme"] == "50" {
		in.upPitch, in.downPitch = 50, 30
	}
	return in
}

// settings are the pilot's choices, from the menu (menu.go).
type settings struct {
	misc      string  // Misc. Field: "TAS", "GS", "OAT" or "" (off) (PG 2-15)
	crsDevs   bool    // NAV > CRS DEVS: the CDI and VDI (PG 2-16)
	crsSelect bool    // NAV > CRS Select: the selected course shown (PG 2-16)
	backCrs   bool    // NAV > Mode: BC, the back course (PG 2-17)
	backlight int     // display brightness offset, -5..+5 (PG 1-6)
	hPa       bool    // System > Units > BARO in hPa (else inHg) (PG 1-5)
	metres    bool    // System > Units > ALT/VS in metres and m/s (PG 1-5)
	overlay   bool    // System > Overlay: the altitude in the other unit (PG 2-12)
	standard  bool    // System > Symbol: Standard (else Chevron) (PG 2-10)
	std       bool    // STD BARO selected with the knob (PG 2-13)
	prevBaro  float64 // the setting before STD BARO, hPa
}

// defaultSettings are a new unit's: TAS in the misc field, course
// deviations and the selected course shown, inHg and feet, and the metres
// overlay on, as the guide's pictures show it.
var defaultSettings = settings{misc: "TAS", crsDevs: true, crsSelect: true, overlay: true, prevBaro: 1013.25}

// Panel is a GI 275D. Its methods are safe for concurrent use.
type Panel struct {
	in install

	mu   sync.Mutex
	port bus.Port
	cmds chan simCmd
	now  func() time.Time
	set  settings
	menu menuState
	// pend holds values the panel just sent, shown until the simulator
	// reports them, so a fast knob builds on its own steps
	pend map[string]pending
	// msgAck is the set of messages the pilot last saw on the Messages
	// page; a different set flashes the indicator again (PG 1-3)
	msgAck string
	webState
}

type simCmd struct {
	id  labels.Cmd
	to  bus.Selector
	rec []byte
}

// pending is a value the panel sent and when.
type pending struct {
	v  float64
	at time.Time
}

// pendingFor is how long a value the panel sent is shown instead of what
// the simulator reports.
const pendingFor = 1500 * time.Millisecond

// New returns a GI 275D in the default 4-1 installation.
func New() *Panel { return NewWith(defaultInstall) }

// NewWith returns a GI 275D with the given installation.
func NewWith(in install) *Panel {
	return &Panel{in: in, cmds: make(chan simCmd, 64), now: time.Now, set: defaultSettings,
		pend: map[string]pending{}}
}

// Descriptor implements bus.Panel.
func (p *Panel) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor(Type, bus.KindSoftware)
	d.Impl = "fshub gi275d"
	d.Roles = []string{"display", "adi"}
	d.Subscribes = []labels.Label{labels.Attitude, labels.AirData, labels.GPSPosition, labels.SimInfo, labels.NavReceiver}
	d.Accepts = []labels.Cmd{labels.CmdKey, labels.CmdKnob, labels.CmdTouch, labels.CmdDrag}
	d.Caps = []string{"screen.480x480"}
	return d
}

// Run implements bus.Panel. Commands go out one at a time, in the order
// the controls were moved.
func (p *Panel) Run(ctx context.Context, port bus.Port) error {
	p.mu.Lock()
	p.port = port
	p.mu.Unlock()
	port.Subscribe(p.Descriptor().Subscribes...)
	navbus.ServeInput(port, p)
	var lastErr time.Time
	for {
		select {
		case <-ctx.Done():
			return nil
		case c := <-p.cmds:
			cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
			_, err := port.Command(cctx, c.to, c.id, c.rec)
			cancel()
			if err != nil && time.Since(lastErr) > 10*time.Second {
				lastErr = time.Now()
				slog.Error("gi275d: command", "cmd", labels.CmdName(c.id), "error", err)
			}
		}
	}
}

// simSet sets a simulator variable through the sim panel. The altimeter
// setting and the course belong to no system (panels/avsys), so a SIM_SET
// is the way, as on the GDU 1210. A full queue drops it: controls are
// moved by hand, so that only happens with no sim panel to take them.
func (p *Panel) simSet(name string, index uint8, v float64) {
	num, _ := labels.SimVarByName(name)
	select {
	case p.cmds <- simCmd{labels.CmdSimSet, bus.ToRole("sim"), labels.SimSetCmd{Var: num, Index: index, Value: float32(v)}.Append(nil)}:
	default:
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
