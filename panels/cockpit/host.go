package cockpit

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
)

// Switching panels from any host. Each instance's cockpit panel publishes
// what its host can run and what is on, as the object "host", and serves
// PANEL_POWER, PANEL_RAISE and DEMO_AIRCRAFT. So every host shows the whole
// cockpit and can change all of it. The app does the work (Host).

// Object name, schema and capability of a host's panels.
const (
	HostObjName = "host"
	HostSchema  = 1
	// CapHost marks a cockpit panel that publishes "host" and serves the
	// commands. An instance older than it is shown, but not switched.
	CapHost = "host.panels"
)

// Timing of the "host" object: how often it is compared with what was
// sent, and how often it is sent with no change. The second keeps a host
// that restarted from being held at its old state: its version counter
// starts low again, and the others take only a newer version.
var (
	hostCheck  = 200 * time.Millisecond
	hostResend = 10 * time.Second
)

// Host is the app, as the cockpit panel needs it.
type Host interface {
	// HostState is what this host can run and what is on.
	HostState() HostState
	// PowerPanel turns a panel type on, with its window, or off.
	PowerPanel(typ string, on bool) error
	// RaisePanel brings a panel type that is on to the front.
	RaisePanel(typ string) error
	// PowerDemo flies the demo aircraft from this host, or stops it.
	PowerDemo(on bool) error
	// HostSettings is what can be set on this host (settings.go).
	HostSettings() HostSettings
	// SetSetting changes one setting, and may say what it did.
	SetSetting(id, value string) (string, error)
}

// HostState is the object "host": one instance's panels. Fields are only
// added; a reader ignores the ones it does not know.
type HostState struct {
	Panels []HostPanel `json:"panels"`
	// Failed lists the failures set on this host's panels (FAIL), so every
	// host shows them.
	Failed []HostFailure `json:"failed,omitempty"`
	// Demo: this host flies the demo aircraft while no simulator runs.
	Demo bool `json:"demo,omitempty"`
	// SimWait is why a simulator that runs on this host is not connected:
	// its id (fs.Simulator) and the reason, such as SimWaitFlight, or ""
	// for none (sim.ParseWait). A reader ignores a value
	// it does not know.
	SimWait string `json:"simWait,omitempty"`
}

// Values of HostState.SimWait. They never change meaning.
const (
	SimWaitFlight = "xplane.flight" // X-Plane runs with no flight loaded
	SimWaitAnswer = "xplane.answer" // X-Plane has a flight, but does not answer on UDP
)

// HostPanel is a panel type a host can turn on.
type HostPanel struct {
	Type  string `json:"type"`
	Title string `json:"title"`
	Group string `json:"group"`
	On    bool   `json:"on,omitempty"`
	Err   string `json:"err,omitempty"` // why it does not run although it is on
	// Window: the panel opens in a desktop window on this host, so it can be
	// kept on top (OnTop). An older host does not say, and has it only in
	// its settings.
	Window bool `json:"window,omitempty"`
	OnTop  bool `json:"onTop,omitempty"`
}

// HostFailure is a failure set on a panel: the label whose status is
// forced, 0 for the whole panel.
type HostFailure struct {
	Addr  uint8  `json:"addr"`
	Label uint16 `json:"label,omitempty"`
	// Status is the status forced (bus.Status), 0 from a host that does not
	// say.
	Status uint8 `json:"status,omitempty"`
}

// SetHost gives the panel the app that switches this host's panels. Call
// it before the panel goes on the bus.
func (p *Panel) SetHost(h Host) { p.host = h }

func describeHost(d *bus.Descriptor) {
	d.Accepts = append(d.Accepts, labels.CmdPanelPower, labels.CmdPanelRaise, labels.CmdDemoAircraft)
	d.Owns = append(d.Owns, bus.ObjectSchema{Name: HostObjName, Min: HostSchema, Max: HostSchema})
	d.Caps = append(d.Caps, CapHost)
}

// runHost serves the commands and keeps the object up to date until ctx
// ends.
func (p *Panel) runHost(ctx context.Context, port bus.Port) {
	port.Objects().Watch(HostObjName, HostSchema, func(bus.Object) {}) // keep the other hosts' copies
	changed := make(chan struct{}, 1)
	serve := func(id labels.Cmd, do func(labels.TextCmd) error) {
		port.Serve(id, func(c bus.Cmd) bus.Result {
			err := do(labels.DecodeText(c.Rec))
			select {
			case changed <- struct{}{}:
			default:
			}
			if err != nil {
				return bus.Result{Status: labels.StatusError, Rec: []byte(err.Error())}
			}
			return bus.OK
		})
	}
	serve(labels.CmdPanelPower, func(t labels.TextCmd) error { return p.host.PowerPanel(t.Text, t.Flag) })
	serve(labels.CmdPanelRaise, func(t labels.TextCmd) error { return p.host.RaisePanel(t.Text) })
	serve(labels.CmdDemoAircraft, func(t labels.TextCmd) error { return p.host.PowerDemo(t.Flag) })

	var last []byte
	var sent time.Time
	tk := time.NewTicker(hostCheck)
	defer tk.Stop()
	for {
		b, err := json.Marshal(p.host.HostState())
		if err == nil && (!bytes.Equal(b, last) || time.Since(sent) >= hostResend) {
			port.Objects().Put(HostObjName, HostSchema, b)
			last, sent = b, time.Now()
		}
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
		case <-changed:
		}
	}
}

// HostOf returns what the instance of a cockpit panel can run, as last
// heard, and false for one that does not say.
func HostOf(port bus.Port, owner bus.PanelInfo) (HostState, bool) {
	var s HostState
	if owner.Desc == nil || !owner.Desc.HasCap(CapHost) {
		return s, false
	}
	o, ok := port.Objects().Get(owner.Addr, HostObjName)
	if !ok || json.Unmarshal(o.Data, &s) != nil {
		return HostState{}, false
	}
	return s, true
}

// SendHost sends PANEL_POWER, PANEL_RAISE or DEMO_AIRCRAFT to the cockpit
// panel at addr, and returns the error it answers with.
func SendHost(ctx context.Context, port bus.Port, addr bus.Addr, id labels.Cmd, typ string, on bool) error {
	r, err := port.Command(ctx, bus.To(addr), id, labels.TextCmd{Text: typ, Flag: on}.Append(nil))
	if err == nil && r.Status != labels.StatusOK {
		err = errors.New("cockpit: " + labels.CmdName(id) + " failed")
		if len(r.Rec) > 0 {
			err = errors.New(string(r.Rec))
		}
	}
	return err
}
