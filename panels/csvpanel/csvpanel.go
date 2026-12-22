// Package csvpanel puts today's CSV hardware panels (Picos on USB serial,
// TCP test panels) on the bus. The adapter runs in whichever instance the
// panel is plugged into: set/inc commands go to the sim panel as SIM_*
// commands, and notification subscriptions are answered from bus labels in
// the same CSV lines the old hub sent. Panel firmware does not change.
package csvpanel

import (
	"context"
	"errors"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/fsconv"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/panel"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/sensor"
)

// Type is the panel type name.
const Type = "fshub.csv-panel"

func init() {
	panels.Register(panels.Info{Type: Type, Title: "CSV hardware panel", New: func(panels.Config) (bus.Panel, error) {
		return nil, errors.New("csvpanel: created when a panel is plugged in")
	}})
}

// Conn is a legacy panel connection (*panel.Panel).
type Conn interface {
	ReadMsg() ([]string, error)
	WriteMsg(msg []string) error
	Close() error
}

// Adapter is a CSV panel on the bus.
type Adapter struct {
	conn    Conn
	name    string
	proto   string
	version string
	done    chan struct{}
	log     *slog.Logger
	// ctl makes the panel a unit of the systems its variables reach
	// (panels/avsys): a CSV panel can send any variable
	ctl *avsys.Controls

	mu    sync.Mutex
	notif map[string]bool   // notifications the panel asked for
	last  map[string]string // last line sent per notification

	input bool // the panel has sent a control; Run's goroutine only
}

// New wraps a legacy panel connection.
func New(p *panel.Panel) *Adapter {
	return NewConn(p, p.Name, p.Protocol, p.Version)
}

// NewConn wraps any Conn (tests).
func NewConn(c Conn, name, proto, version string) *Adapter {
	return &Adapter{conn: c, name: name, proto: proto, version: version, done: make(chan struct{}), ctl: avsys.NewControls("csvpanel", avsys.AllControls...),
		log: slog.Default(), notif: map[string]bool{}, last: map[string]string{}}
}

// Done is closed when the panel disconnects.
func (a *Adapter) Done() <-chan struct{} { return a.done }

// Descriptor implements bus.Panel.
func (a *Adapter) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor(Type, bus.KindHardwareCSV)
	d.Impl = a.name + " " + a.version + " (" + a.proto + ")"
	d.Roles = []string{"csv:" + a.name}
	a.ctl.Describe(&d)
	return d
}

// notification name -> the labels it is built from
var notifLabels = map[string][]labels.Label{
	fs.NotificationCoreInstruments: {labels.GPSPosition, labels.Attitude, labels.AirData, labels.SimInfo},
	fs.NotificationLandingGear:     {labels.LandingGear},
	fs.NotificationEngine:          {labels.Engines},
	fs.NotificationAutoPilot:       {labels.APState},
	fs.NotificationRadio:           {labels.ComNav, labels.Xpdr},
	fs.NotificationWeather:         {labels.AirData, labels.SimInfo},
	fs.NotificationNavigation:      {labels.NavReceiver},
	fs.NotificationFlightPlan:      {labels.SimFlightPlan},
}

// Run implements bus.Panel.
func (a *Adapter) Run(ctx context.Context, port bus.Port) error {
	defer func() {
		select {
		case <-a.done:
		default:
			close(a.done)
		}
	}()
	go func() {
		<-ctx.Done()
		a.conn.Close()
	}()
	a.ctl.Start(ctx, port)
	go a.notifyLoop(ctx, port)
	// The hub before the bus asked a panel to identify itself a second time
	// once it was ready for it, and a panel answers with its subscriptions
	// again. Firmware that is not ready at the first request, which the port
	// scanner makes, needs this one.
	if err := a.conn.WriteMsg([]string{"panel"}); err != nil {
		return nil // disconnected
	}
	for {
		msg, err := a.conn.ReadMsg()
		if err != nil {
			if errors.Is(err, panel.ErrMsgInvalid) {
				continue
			}
			return nil // disconnected
		}
		if len(msg) == 0 {
			continue
		}
		a.handle(ctx, port, msg)
	}
}

func (a *Adapter) handle(ctx context.Context, port bus.Port, msg []string) {
	switch strings.ToUpper(msg[0]) {
	case "SET", "SET_N", "INC", "INC_N", "SET_S":
		if !a.input {
			a.input = true
			a.log.Info("csvpanel: first input", "panel", a.name, "msg", msg)
		}
		id, rec, err := Translate(msg)
		if err != nil {
			a.log.Error("csvpanel: bad message", "panel", a.name, "msg", msg, "error", err)
			return
		}
		if a.ctl.Take(id, rec) {
			return // a change to one of the panel's systems
		}
		go func() {
			cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
			defer cancel()
			if _, err := port.Command(cctx, bus.ToRole("sim"), id, rec); err != nil {
				a.log.Error("csvpanel: action failed", "panel", a.name, "msg", msg, "error", err)
			}
		}()
	case "NOTIFICATION":
		if len(msg) < 2 {
			return
		}
		name := strings.ToLower(msg[1])
		ls, ok := notifLabels[name]
		if !ok {
			a.log.Error("csvpanel: unknown notification", "panel", a.name, "notification", name)
			return
		}
		port.Subscribe(ls...)
		a.mu.Lock()
		known := a.notif[name]
		a.notif[name] = true
		a.mu.Unlock()
		if !known {
			a.log.Info("csvpanel: panel subscribed", "panel", a.name, "notification", name)
		}
	case "PANEL":
		a.log.Info("csvpanel: panel identified", "panel", a.name)
	case "ERROR":
		a.log.Error("csvpanel: panel error", "panel", a.name, "msg", msg)
	default:
		a.log.Error("csvpanel: invalid action", "panel", a.name, "msg", msg)
	}
}

// Translate turns a CSV set/inc message into a SIM_* command.
//
//	set,<var>,<value>          set_n,<var>,<index>,<value>
//	inc,<var>,<value>          inc_n,<var>,<index>,<value>
//	set_s,<var>,<index>,<string>
func Translate(msg []string) (labels.Cmd, []byte, error) {
	kind := strings.ToUpper(msg[0])
	var varName, idx, val string
	switch {
	case (kind == "SET" || kind == "INC") && len(msg) == 3:
		varName, idx, val = msg[1], "0", msg[2]
	case (kind == "SET_N" || kind == "INC_N" || kind == "SET_S") && len(msg) == 4:
		varName, idx, val = msg[1], msg[2], msg[3]
	default:
		return 0, nil, errors.New("wrong number of fields")
	}
	v := fs.FindVariable(varName)
	if v == fs.InvalidVariable {
		return 0, nil, errors.New("unknown variable " + varName)
	}
	num, ok := labels.SimVarByName(v.Name)
	if !ok {
		return 0, nil, errors.New("variable has no bus number: " + v.Name)
	}
	i, err := strconv.Atoi(idx)
	if err != nil || i < 0 || i > 4 {
		return 0, nil, errors.New("index out of range")
	}
	if kind == "SET_S" {
		return labels.CmdSimSetString, labels.SimSetStringCmd{Var: num, Index: uint8(i), Value: val}.Append(nil), nil
	}
	f, err := strconv.ParseFloat(val, 64)
	if err != nil {
		return 0, nil, errors.New("invalid value " + val)
	}
	id := labels.CmdSimSet
	if kind == "INC" || kind == "INC_N" {
		id = labels.CmdSimInc
	}
	return id, labels.SimSetCmd{Var: num, Index: uint8(i), Value: float32(f)}.Append(nil), nil
}

// notifyLoop sends each requested notification when its line changes.
func (a *Adapter) notifyLoop(ctx context.Context, port bus.Port) {
	tk := time.NewTicker(50 * time.Millisecond)
	defer tk.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
		}
		a.mu.Lock()
		var names []string
		for n := range a.notif {
			names = append(names, n)
		}
		a.mu.Unlock()
		for _, n := range names {
			line, ok := Notification(n, port)
			if !ok {
				continue
			}
			key := strings.Join(line, ",")
			a.mu.Lock()
			same := a.last[n] == key
			a.last[n] = key
			a.mu.Unlock()
			if same {
				continue
			}
			if err := a.conn.WriteMsg(line); err != nil {
				return
			}
		}
	}
}

func latest(port bus.Port, l labels.Label) (bus.Signal, bool) { return sensor.Latest(port, l) }

// Notification builds today's CSV notification line from bus labels.
func Notification(name string, port bus.Port) ([]string, bool) {
	head := []string{fs.ProtoNotification, name}
	switch name {
	case fs.NotificationCoreInstruments:
		pos, ok1 := latest(port, labels.GPSPosition)
		att, ok2 := latest(port, labels.Attitude)
		ad, ok3 := latest(port, labels.AirData)
		si, _ := latest(port, labels.SimInfo)
		if !ok1 || !ok2 || !ok3 {
			return nil, false
		}
		ci := fsconv.CoreInstruments(labels.DecodeGPSPosition(pos.Rec), labels.DecodeAttitude(att.Rec), labels.DecodeAirData(ad.Rec), labels.DecodeSimInfo(si.Rec))
		return append(head, ci.ToMsg()...), true
	case fs.NotificationLandingGear:
		s, ok := latest(port, labels.LandingGear)
		if !ok {
			return nil, false
		}
		return append(head, fsconv.LandingGear(labels.DecodeLandingGear(s.Rec)).ToMsg()...), true
	case fs.NotificationEngine:
		s, ok := latest(port, labels.Engines)
		if !ok {
			return nil, false
		}
		return append(head, enginesMsg(fsconv.Engines(s.Items()))...), true
	case fs.NotificationAutoPilot:
		s, ok := latest(port, labels.APState)
		if !ok {
			return nil, false
		}
		return append(head, fsconv.Autopilot(labels.DecodeAPState(s.Rec)).ToMsg()...), true
	case fs.NotificationRadio:
		c, ok := latest(port, labels.ComNav)
		x, _ := latest(port, labels.Xpdr)
		if !ok {
			return nil, false
		}
		return append(head, csvRadio(fsconv.Radio(labels.DecodeComNav(c.Rec), labels.DecodeXpdr(x.Rec))).ToMsg()...), true
	case fs.NotificationWeather:
		ad, ok := latest(port, labels.AirData)
		si, ok2 := latest(port, labels.SimInfo)
		if !ok || !ok2 {
			return nil, false
		}
		return append(head, fsconv.Weather(labels.DecodeAirData(ad.Rec), labels.DecodeSimInfo(si.Rec)).ToMsg()...), true
	case fs.NotificationNavigation:
		s, ok := latest(port, labels.NavReceiver)
		if !ok {
			return nil, false
		}
		return append(head, fsconv.Navigation(labels.DecodeNavReceiver(s.Rec)).ToMsg()...), true
	case fs.NotificationFlightPlan:
		s, ok := latest(port, labels.SimFlightPlan)
		if !ok {
			return nil, false
		}
		return append(head, fsconv.SimFlightPlan(labels.DecodeSimFlightPlan(s.Rec), s.Items()).ToMsg()...), true
	}
	return nil, false
}

// enginesMsg is the old hub's engines notification body.
func enginesMsg(es []fs.Engine) []string {
	msg := []string{strconv.Itoa(len(es))}
	for _, e := range es {
		msg = append(msg, strconv.FormatBool(e.FuelPump), strconv.FormatBool(e.AntiIce), strconv.FormatBool(e.FuelValve),
			strconv.Itoa(int(e.RPM)), strconv.FormatFloat(e.OilPressure, 'f', -1, 64), strconv.FormatFloat(e.OilTemperature, 'f', -1, 64),
			strconv.FormatFloat(e.FuelFlow, 'f', -1, 64), strconv.FormatFloat(e.EGT, 'f', -1, 64), strconv.FormatFloat(e.Vacuum, 'f', -1, 64))
	}
	return msg
}

// csvRadio writes the frequencies the way the old hub did from MSFS (BCD,
// "123.45"): CSV panel firmware rejects longer strings ("frequency too
// long"). An 8.33 kHz channel such as X-Plane's "134.805" loses its last
// digit, which these 25 kHz radios cannot show anyway.
func csvRadio(r fs.Radio) fs.Radio {
	for _, f := range []*string{&r.Com1ActiveFreq, &r.Com1StandbyFreq, &r.Com2ActiveFreq, &r.Com2StandbyFreq,
		&r.Nav1ActiveFreq, &r.Nav1StandbyFreq, &r.Nav2ActiveFreq, &r.Nav2StandbyFreq} {
		if i := strings.IndexByte(*f, '.'); i >= 0 && len(*f) > i+3 {
			*f = (*f)[:i+3]
		}
	}
	return r
}
