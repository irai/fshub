// Package g1000 is a G1000-style integrated flight deck: the primary
// flight display (PFD#n, garmin.g1000pfd) and the multi-function display
// (MFD#n, garmin.g1000mfd), each a 1024 x 768 GDU with the same bezel.
//
// The behaviour follows Garmin's published G1000 Pilot's Guide for Cessna
// Nav III (190-00498-08 Rev. A, "PG" below): the bezel controls (PG 1.3),
// the softkeys (PG 1.6), the MFD page groups (PG 1.7), Direct-To (PG 5.5),
// flight planning (PG 5.6) and procedures (PG 5.8). It is a clean-room
// panel: our own drawing and the Go fonts, nothing from Garmin's software
// or databases (gns/README.md).
//
// Each display is a navigator on the bus (panels/garmin/navpanel) with its
// own FMS built on the shared engine (gns/nav). The real G1000's two GDUs
// share their integrated avionics units; here the two FMSs are units of
// GPS 1 and stay in step through crossfill (panels/navbus), so a flight
// plan edited on either display is the plan on both. Each display is also
// a unit of COM 1, NAV 1, XPDR 1 and the autopilot controls (panels/avsys),
// so either bezel tunes the radios and works the autopilot. COM 2 and
// NAV 2 are tuned with SIM_* commands at index 2.
package g1000

import (
	"context"
	"strings"
	"sync"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/garmin/navpanel"
	"github.com/irai/fshub/panels/navbus"
)

// Panel type names.
const (
	TypePFD = "garmin.g1000pfd"
	TypeMFD = "garmin.g1000mfd"
)

// Screen size in pixels: the GDU 1040's 10.4 inch XGA display.
const (
	W = 1024
	H = 768
)

// Role is which display a GDU is.
type Role int

// The two displays.
const (
	PFD Role = iota
	MFD
)

func (r Role) String() string {
	if r == MFD {
		return "MFD"
	}
	return "PFD"
}

func init() {
	panels.Register(panels.Info{Type: TypePFD, Title: "G1000 PFD", Group: panels.GroupDisplays, Screen: true, User: true,
		Data: []string{panels.DataAirports, panels.DataNavaids, panels.DataFixes, panels.DataVFR, panels.DataProcedures, panels.DataAirspace, panels.DataTerrain, panels.DataTraffic},
		New:  navpanel.Factory("g1000pfd", func(env *navbus.Env, key string) *Panel { return New(env, key, PFD) })})
	panels.Register(panels.Info{Type: TypeMFD, Title: "G1000 MFD", Group: panels.GroupDisplays, Screen: true, User: true,
		Data: []string{panels.DataAirports, panels.DataNavaids, panels.DataFixes, panels.DataVFR, panels.DataProcedures, panels.DataAirspace, panels.DataTerrain, panels.DataTraffic},
		New:  navpanel.Factory("g1000mfd", func(env *navbus.Env, key string) *Panel { return New(env, key, MFD) })})
}

// Panel is one G1000 display on the bus. Its methods are safe for
// concurrent use.
type Panel struct {
	*navpanel.Base
	U *Unit

	ctl  *avsys.Controls
	mu   sync.Mutex
	port bus.Port
}

// New returns a display of the given role; key names its stored flight
// plan file.
func New(env *navbus.Env, key string, role Role) *Panel {
	typ, name := TypePFD, "g1000pfd"
	if role == MFD {
		typ, name = TypeMFD, "g1000mfd"
	}
	ctl := avsys.NewControls(name, avsys.COM, avsys.NAV, avsys.XPDR, avsys.APC)
	u := NewUnit(env, role, ctl)
	p := &Panel{U: u, ctl: ctl}
	p.Base = navpanel.NewBase(env, key, navpanel.Config{
		Type: typ, Name: name, Plans: "g1000",
		Unit: u, Procs: &u.Procs, Input: p,
		Subscribes: []labels.Label{labels.NavSolution, labels.NavReceiver, labels.ComNav, labels.APState, labels.AFCSState,
			labels.Engines, labels.Airframe, labels.Traffic, labels.Xpdr, labels.VertSolution, labels.SysState},
		Caps: []string{"screen.1024x768", "keys.g1000"},
		Describe: func(d *bus.Descriptor) {
			d.Roles = append(d.Roles, "display", strings.ToLower(role.String()))
			ctl.Describe(d)
		},
		Start: p.start,
		Sense: u.sense,
		Tick:  u.tick,
	})
	return p
}

// Controls returns the display's units of the radios, transponder and
// autopilot controls.
func (p *Panel) Controls() *avsys.Controls { return p.ctl }

func (p *Panel) start(ctx context.Context, port bus.Port) {
	p.mu.Lock()
	p.port = port
	p.mu.Unlock()
	p.ctl.Start(ctx, port)
	p.U.setPort(ctx, port)
}

// Key implements bus.Input: the bezel keys and knob pushes (keys.go).
func (p *Panel) Key(name string, hold bool) { p.U.Key(name, hold) }

// Knob implements bus.Input: the bezel knobs (keys.go).
func (p *Panel) Knob(name string, n int) { p.U.Knob(name, n) }
