// Package xplaneudp answers X-Plane's UDP protocol from the bus, so tools
// written for X-Plane (RREF dataref subscriptions, DREF writes, CMND
// commands) also work with MSFS through fshub. It runs as an adapter
// panel (XPUDP#n) listening on UDP 49000 by default. It does not start on
// that port while X-Plane runs on the same host (ErrXPlaneHere).
//
// Only the datarefs and commands in the tables below are supported;
// others are ignored (RREF answers 0 for unknown datarefs, like X-Plane
// does for ones it lacks). fshub's own X-Plane probe relies on that: it
// takes only a version above 0 as X-Plane (xplane.XplaneIsRunning), so the
// gateway doesn't mistake this facade for a running X-Plane. The facade
// sends no BECN beacon (the EFB output does): point tools at this host's
// address.
package xplaneudp

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"log/slog"
	"math"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/sensor"
)

// Type is the panel type name.
const Type = "adapter.xplaneudp"

func init() {
	panels.Register(panels.Info{Type: Type, Title: "X-Plane UDP facade (RREF/DREF/CMND)", User: true,
		New: func(cfg panels.Config) (bus.Panel, error) { return New(cfg.Options["addr"]), nil }})
}

type reader func(port bus.Port) float32

func latest(port bus.Port, l labels.Label) ([]byte, bool) {
	s, ok := sensor.Latest(port, l)
	return s.Rec, ok
}

func pos(f func(labels.GPSPositionRec) float32) reader {
	return func(p bus.Port) float32 {
		if b, ok := latest(p, labels.GPSPosition); ok {
			return f(labels.DecodeGPSPosition(b))
		}
		return 0
	}
}

func att(f func(labels.AttitudeRec) float32) reader {
	return func(p bus.Port) float32 {
		if b, ok := latest(p, labels.Attitude); ok {
			return f(labels.DecodeAttitude(b))
		}
		return 0
	}
}

func air(f func(labels.AirDataRec) float32) reader {
	return func(p bus.Port) float32 {
		if b, ok := latest(p, labels.AirData); ok {
			return f(labels.DecodeAirData(b))
		}
		return 0
	}
}

func radio(f func(labels.ComNavRec) string, scale float64) reader {
	return func(p bus.Port) float32 {
		if b, ok := latest(p, labels.ComNav); ok {
			v, _ := strconv.ParseFloat(f(labels.DecodeComNav(b)), 64)
			return float32(math.Round(v * scale))
		}
		return 0
	}
}

func apState(f func(labels.APStateRec) float32) reader {
	return func(p bus.Port) float32 {
		if b, ok := latest(p, labels.APState); ok {
			return f(labels.DecodeAPState(b))
		}
		return 0
	}
}

// Datarefs maps X-Plane dataref names to bus values.
var Datarefs = map[string]reader{
	"sim/flightmodel/position/latitude":                           pos(func(r labels.GPSPositionRec) float32 { return float32(r.Lat) }),
	"sim/flightmodel/position/longitude":                          pos(func(r labels.GPSPositionRec) float32 { return float32(r.Lon) }),
	"sim/flightmodel/position/elevation":                          pos(func(r labels.GPSPositionRec) float32 { return r.AltFt * 0.3048 }),
	"sim/flightmodel/position/hpath":                              pos(func(r labels.GPSPositionRec) float32 { return r.TrackTrue }),
	"sim/flightmodel/position/groundspeed":                        pos(func(r labels.GPSPositionRec) float32 { return r.GSKt * 0.514444 }),
	"sim/flightmodel/position/psi":                                att(func(r labels.AttitudeRec) float32 { return r.HeadingTrue }),
	"sim/flightmodel/position/theta":                              att(func(r labels.AttitudeRec) float32 { return r.Pitch }),
	"sim/flightmodel/position/phi":                                att(func(r labels.AttitudeRec) float32 { return r.Roll }),
	"sim/cockpit2/gauges/indicators/heading_AHARS_deg_mag_pilot":  att(func(r labels.AttitudeRec) float32 { return r.HeadingMag }),
	"sim/cockpit2/gauges/indicators/turn_rate_heading_deg_pilot":  att(func(r labels.AttitudeRec) float32 { return r.TurnRate }),
	"sim/cockpit2/gauges/indicators/airspeed_kts_pilot":           air(func(r labels.AirDataRec) float32 { return r.IAS }),
	"sim/cockpit2/gauges/indicators/altitude_ft_pilot":            air(func(r labels.AirDataRec) float32 { return r.AltIndFt }),
	"sim/cockpit2/gauges/indicators/vvi_fpm_pilot":                air(func(r labels.AirDataRec) float32 { return r.VSFPM }),
	"sim/cockpit2/radios/actuators/com1_frequency_hz_833":         radio(func(r labels.ComNavRec) string { return r.Com1A }, 1000),
	"sim/cockpit2/radios/actuators/com1_standby_frequency_hz_833": radio(func(r labels.ComNavRec) string { return r.Com1S }, 1000),
	"sim/cockpit2/radios/actuators/com2_frequency_hz_833":         radio(func(r labels.ComNavRec) string { return r.Com2A }, 1000),
	"sim/cockpit2/radios/actuators/nav1_frequency_hz":             radio(func(r labels.ComNavRec) string { return r.Nav1A }, 100),
	"sim/cockpit2/radios/actuators/nav1_standby_frequency_hz":     radio(func(r labels.ComNavRec) string { return r.Nav1S }, 100),
	"sim/cockpit/autopilot/heading_mag":                           apState(func(r labels.APStateRec) float32 { return float32(r.HeadingLock) }),
	"sim/cockpit/autopilot/altitude":                              apState(func(r labels.APStateRec) float32 { return float32(r.AltitudeTarget) }),
	"sim/cockpit/autopilot/vertical_velocity":                     apState(func(r labels.APStateRec) float32 { return float32(r.VerticalHoldLock) }),
}

// SimAction is a SIM_SET or SIM_INC of a sim variable. Toggle is a key
// press of an autopilot mode: on if it is off, off if it is on, as X-Plane's
// mode commands are.
type SimAction struct {
	Inc    bool
	Toggle bool
	Var    string
	Index  uint8
	Value  float32
}

// Writes maps writable datarefs (DREF) to sim variables; the DREF value is
// the value set.
var Writes = map[string]SimAction{
	"sim/cockpit/autopilot/heading_mag":   {Var: "HEADING_BUG"},
	"sim/cockpit/autopilot/altitude":      {Var: "AP_ALTITUDE"},
	"sim/cockpit/radios/transponder_code": {Var: "TRANSPONDER", Index: 1},
	"sim/cockpit2/controls/flap_ratio":    {Var: "FLAPS"},
}

// Commands maps X-Plane commands (CMND) to sim actions.
var Commands = map[string]SimAction{
	"sim/radios/com1_standy_flip":           {Var: "COM_RADIO_STANDBY_SWAP", Index: 1, Value: 1},
	"sim/radios/nav1_standy_flip":           {Var: "NAV_RADIO_STANDBY_SWAP", Index: 1, Value: 1},
	"sim/radios/stby_com1_coarse_up":        {Inc: true, Var: "COM_RADIO_FREQ_WHOLE", Index: 1, Value: 1},
	"sim/radios/stby_com1_coarse_down":      {Inc: true, Var: "COM_RADIO_FREQ_WHOLE", Index: 1, Value: -1},
	"sim/radios/stby_com1_fine_up":          {Inc: true, Var: "COM_RADIO_FREQ_FRACT", Index: 1, Value: 1},
	"sim/radios/stby_com1_fine_down":        {Inc: true, Var: "COM_RADIO_FREQ_FRACT", Index: 1, Value: -1},
	"sim/autopilot/heading_up":              {Inc: true, Var: "HEADING_BUG", Value: 1},
	"sim/autopilot/heading_down":            {Inc: true, Var: "HEADING_BUG", Value: -1},
	"sim/autopilot/altitude_up":             {Inc: true, Var: "AP_ALTITUDE", Value: 1},
	"sim/autopilot/altitude_down":           {Inc: true, Var: "AP_ALTITUDE", Value: -1},
	"sim/autopilot/servos_on":               {Var: "AP_MASTER", Value: 1},
	"sim/autopilot/servos_toggle":           {Toggle: true, Var: "AP_MASTER", Value: 1}, // X-Plane has no servos_off
	"sim/autopilot/heading":                 {Toggle: true, Var: "AP_HEADING_HOLD", Value: 1},
	"sim/autopilot/NAV":                     {Toggle: true, Var: "AP_NAV_HOLD", Value: 1},
	"sim/autopilot/approach":                {Toggle: true, Var: "AP_APPROACH_HOLD", Value: 1},
	"sim/autopilot/altitude_hold":           {Toggle: true, Var: "AP_ALTITUDE_HOLD", Value: 1},
	"sim/lights/landing_lights_on":          {Var: "LANDING_LIGHTS", Value: 1},
	"sim/lights/landing_lights_off":         {Var: "LANDING_LIGHTS", Value: 0},
	"sim/lights/beacon_lights_on":           {Var: "BEACON_LIGHTS", Value: 1},
	"sim/lights/beacon_lights_off":          {Var: "BEACON_LIGHTS", Value: 0},
	"sim/electrical/battery_1_on":           {Var: "MASTER_BATTERY", Value: 1},
	"sim/electrical/battery_1_off":          {Var: "MASTER_BATTERY", Value: 0},
	"sim/flight_controls/landing_gear_down": {Var: "LANDING_GEAR_DOWN", Value: 1},
	"sim/flight_controls/landing_gear_up":   {Var: "LANDING_GEAR_DOWN", Value: 0},
}

// Panel is the facade.
type Panel struct {
	addr string
	log  *slog.Logger
	mu   sync.Mutex
	subs map[string]map[int32]*sub // client -> index -> subscription
	conn *net.UDPConn
	// ctl makes the facade a unit of the systems its writes reach
	// (panels/avsys): a tool that tunes COM 1 through it tunes COM 1's
	// shared state, like any other radio head
	ctl *avsys.Controls
}

type sub struct {
	ref  string
	freq int32
	last time.Time
}

// xplanePort is X-Plane's own UDP port, the facade's default.
const xplanePort = 49000

// ErrXPlaneHere is why the facade does not start on X-Plane's port while
// X-Plane runs on the same host. Windows lets the facade bind IPv4 port
// 49000 beside X-Plane's IPv6 socket, and then both get the gateway's
// X-Plane traffic: the facade answered the gateway's RREF subscriptions
// with its own values and took its AP writes for pilot input, so the
// autopilot didn't work (2026-12-05).
var ErrXPlaneHere = errors.New("xplaneudp: X-Plane runs on this host and uses UDP port 49000; the facade is for making MSFS look like X-Plane, so it is not started. Turn it off on the gateway's page")

// xplaneHere reports whether X-Plane runs on this host (a test sets it).
var xplaneHere = runsHere

// New listens on addr ("" = :49000).
func New(addr string) *Panel {
	if addr == "" {
		addr = ":49000"
	}
	return &Panel{addr: addr, log: slog.Default(), subs: map[string]map[int32]*sub{}, ctl: avsys.NewControls("xplaneudp", avsys.AllControls...)}
}

// Controls returns the facade's units of the systems its writes reach.
func (p *Panel) Controls() *avsys.Controls { return p.ctl }

// Addr returns the bound address (after Run started).
func (p *Panel) Addr() net.Addr {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.conn == nil {
		return nil
	}
	return p.conn.LocalAddr()
}

// Descriptor implements bus.Panel.
func (p *Panel) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor(Type, bus.KindAdapter)
	d.Impl = "fshub x-plane udp facade"
	d.Roles = []string{"xplane-udp"}
	d.Subscribes = []labels.Label{labels.GPSPosition, labels.Attitude, labels.AirData, labels.ComNav, labels.APState}
	p.ctl.Describe(&d)
	return d
}

func cstr(b []byte) string {
	if i := bytes.IndexByte(b, 0); i >= 0 {
		b = b[:i]
	}
	return string(b)
}

// Run implements bus.Panel.
func (p *Panel) Run(ctx context.Context, port bus.Port) error {
	ua, err := net.ResolveUDPAddr("udp4", p.addr)
	if err != nil {
		return err
	}
	if ua.Port == xplanePort && xplaneHere() {
		return ErrXPlaneHere
	}
	c, err := net.ListenUDP("udp4", ua)
	if err != nil {
		return err // X-Plane itself is probably on this host
	}
	p.ctl.Start(ctx, port)
	p.mu.Lock()
	p.conn = c
	p.mu.Unlock()
	// X-Plane may start after the facade: stop then, as at the start
	var beside atomic.Bool
	go func() {
		tk := time.NewTicker(recheck)
		defer tk.Stop()
		for {
			select {
			case <-ctx.Done():
				c.Close()
				return
			case <-tk.C:
			}
			if ua.Port == xplanePort && xplaneHere() {
				beside.Store(true)
				c.Close()
				return
			}
		}
	}()
	port.Subscribe(p.Descriptor().Subscribes...)
	go p.sendLoop(ctx, port)
	buf := make([]byte, 2048)
	for {
		n, from, err := c.ReadFromUDP(buf)
		if err != nil {
			if beside.Load() {
				return ErrXPlaneHere
			}
			return nil
		}
		p.handle(ctx, port, from, buf[:n])
	}
}

func (p *Panel) handle(ctx context.Context, port bus.Port, from *net.UDPAddr, b []byte) {
	if len(b) < 5 {
		return
	}
	switch string(b[:4]) {
	case "RREF":
		if len(b) < 13 {
			return
		}
		freq := int32(binary.LittleEndian.Uint32(b[5:]))
		idx := int32(binary.LittleEndian.Uint32(b[9:]))
		ref := cstr(b[13:])
		p.mu.Lock()
		m := p.subs[from.String()]
		if m == nil {
			m = map[int32]*sub{}
			p.subs[from.String()] = m
		}
		if freq <= 0 {
			delete(m, idx)
		} else {
			m[idx] = &sub{ref: ref, freq: freq}
		}
		p.mu.Unlock()
	case "DREF":
		if len(b) < 9 {
			return
		}
		v := math.Float32frombits(binary.LittleEndian.Uint32(b[5:]))
		if a, ok := Writes[cstr(b[9:])]; ok {
			a.Value = v
			p.do(ctx, port, a)
		}
	case "CMND":
		if a, ok := Commands[cstr(b[5:])]; ok {
			p.do(ctx, port, a)
		}
	}
}

func (p *Panel) do(ctx context.Context, port bus.Port, a SimAction) {
	num, ok := labels.SimVarByName(a.Var)
	if !ok {
		return
	}
	if a.Toggle {
		p.ctl.Toggle(a.Var, int(a.Index))
		return
	}
	id := labels.CmdSimSet
	if a.Inc {
		id = labels.CmdSimInc
	}
	rec := labels.SimSetCmd{Var: num, Index: a.Index, Value: a.Value}.Append(nil)
	if p.ctl.Take(id, rec) {
		return // a change to one of the facade's systems
	}
	go func() {
		cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		if _, err := port.Command(cctx, bus.ToRole("sim"), id, rec); err != nil {
			p.log.Error("xplaneudp: simulator command", "var", a.Var, "error", err)
		}
	}()
}

// sendLoop answers subscriptions at their rates: "RREF," then (index,
// value) pairs, little-endian.
func (p *Panel) sendLoop(ctx context.Context, port bus.Port) {
	tk := time.NewTicker(20 * time.Millisecond)
	defer tk.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-tk.C:
			p.mu.Lock()
			for client, m := range p.subs {
				out := []byte("RREF,")
				for idx, s := range m {
					if now.Sub(s.last) < time.Second/time.Duration(s.freq) {
						continue
					}
					s.last = now
					var v float32
					if r, ok := Datarefs[s.ref]; ok {
						v = r(port)
					}
					out = binary.LittleEndian.AppendUint32(out, uint32(idx))
					out = binary.LittleEndian.AppendUint32(out, math.Float32bits(v))
					if len(out) > 1400 {
						p.send(client, out)
						out = []byte("RREF,")
					}
				}
				if len(out) > 5 {
					p.send(client, out)
				}
			}
			p.mu.Unlock()
		}
	}
}

func (p *Panel) send(client string, b []byte) {
	if a, err := net.ResolveUDPAddr("udp4", client); err == nil && p.conn != nil {
		p.conn.WriteToUDP(b, a)
	}
}
