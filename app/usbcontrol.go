package app

import (
	"context"
	"errors"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/irai/fshub/hid"
	"github.com/irai/fshub/panels/adapters/usbcontrol"
	"github.com/irai/fshub/panels/cockpit"
)

// usbHost finds the control devices of usbcontrol.Devices on USB and keeps
// them on the bus. Every control does what it is labelled for from the
// start, in whichever simulator is running. The simulator reads the same
// devices, so a control can be left to it in the settings.
type usbHost struct {
	mu    sync.Mutex
	units map[string]*usbUnit // by path
	kick  chan struct{}

	// list, describe and open are the USB calls; tests replace them.
	list     func(vid, pid uint16) ([]string, error)
	describe func(path string) (hid.Info, error)
	open     func(path string) (usbcontrol.Conn, error)
}

// usbUnit is one device seen on USB.
type usbUnit struct {
	id     string // the model and the serial number: what its settings are kept under
	dev    *usbcontrol.Device
	state  string            // why it is not working, "" when it is
	used   string            // the last control worked
	panel  *usbcontrol.Panel // nil while it is not on the bus
	cancel context.CancelFunc
	gone   bool // running has ended: open it again
}

func usbKey(id, what string) string { return "usbcontrol." + id + "." + what }

// usbMapping reads what a device's controls do from the settings: the usual
// action until one is chosen, and none for "", left to the simulator.
func (a *App) usbMapping(id string, d *usbcontrol.Device) usbcontrol.Mapping {
	m := d.Usual()
	for _, c := range d.Controls {
		switch v, ok := a.Opts.Store.Get(usbKey(id, "do."+c.ID)); {
		case ok && v != "":
			m[c.ID] = v
		case ok:
			delete(m, c.ID)
		}
	}
	return m
}

// usbOn reports whether fshub uses a device at all. It does unless that is
// turned off; the actions are kept meanwhile.
func (a *App) usbOn(id string) bool {
	v, ok := a.Opts.Store.Get(usbKey(id, "on"))
	return !ok || v == "1"
}

// usbLights reports whether fshub sets a device's lights. It does unless
// that is turned off.
func (a *App) usbLights(id string) bool {
	v, ok := a.Opts.Store.Get(usbKey(id, "lights"))
	return !ok || v == "1"
}

// startUSB looks for devices every 5 s until ctx ends.
func (a *App) startUSB(ctx context.Context) {
	h := &a.usb
	h.mu.Lock()
	if h.units == nil {
		h.units = map[string]*usbUnit{}
	}
	if h.kick == nil {
		h.kick = make(chan struct{}, 1)
	}
	if h.list == nil {
		h.list, h.describe = hid.List, hid.Describe
		h.open = func(path string) (usbcontrol.Conn, error) { return hid.Open(path) }
	}
	h.mu.Unlock()
	tk := time.NewTicker(5 * time.Second)
	defer tk.Stop()
	for {
		a.scanUSB(ctx)
		select {
		case <-ctx.Done():
			return
		case <-h.kick:
		case <-tk.C:
		}
	}
}

// scanUSB opens the devices that are new and forgets those unplugged.
func (a *App) scanUSB(ctx context.Context) {
	h := &a.usb
	present := map[string]bool{}
	for _, d := range usbcontrol.Devices {
		paths, err := h.list(d.VID, d.PID)
		if err != nil {
			a.Opts.Logger.Debug("usbcontrol: listing devices", "error", err)
			return
		}
		for _, path := range paths {
			present[path] = true
			h.mu.Lock()
			u := h.units[path]
			h.mu.Unlock()
			if u == nil {
				info, err := h.describe(path)
				if err != nil {
					continue // it is just being plugged in, most likely
				}
				u = &usbUnit{id: d.ID, dev: d, gone: true}
				if info.Serial != "" {
					u.id += "." + info.Serial
				}
				h.mu.Lock()
				h.units[path] = u
				h.mu.Unlock()
			}
			h.mu.Lock()
			start := u.gone && a.usbOn(u.id)
			if start {
				u.gone = false
			}
			h.mu.Unlock()
			if start {
				uctx, cancel := context.WithCancel(ctx)
				h.mu.Lock()
				u.cancel = cancel
				h.mu.Unlock()
				go a.hostUSB(uctx, u, path)
			}
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for path, u := range h.units {
		if !present[path] && u.gone {
			delete(h.units, path)
		}
	}
}

// hostUSB keeps one device on the bus until it is unplugged, or until it
// has to join again (setUSBMapping).
func (a *App) hostUSB(ctx context.Context, u *usbUnit, path string) {
	h, log := &a.usb, a.Opts.Logger
	again := false
	defer func() {
		h.mu.Lock()
		u.cancel()
		u.panel, u.gone = nil, true
		h.mu.Unlock()
		if again {
			select {
			case h.kick <- struct{}{}:
			default:
			}
		}
	}()
	c, err := h.open(path)
	h.mu.Lock()
	if err != nil {
		if u.state == "" {
			log.Warn("usbcontrol: cannot open the device", "device", u.dev.ID, "error", err)
		}
		u.state = "can't be opened: another program holds it"
		h.mu.Unlock()
		return
	}
	p := usbcontrol.New(u.dev, c, a.usbMapping(u.id, u.dev), a.usbLights(u.id), func(c usbcontrol.Control) {
		h.mu.Lock()
		u.used = c.Title
		h.mu.Unlock()
	})
	u.state, u.panel = "", p
	h.mu.Unlock()
	key := "usb:" + u.id
	log.Info("usbcontrol: device connected", "device", u.dev.ID)
	a.Instance.AddPanel(key, p)
	select {
	case <-p.Closed():
	case <-ctx.Done():
		again = true
	}
	a.Instance.RemovePanel(key)
	p.Close()
	log.Info("usbcontrol: device disconnected", "device", u.dev.ID)
}

// setUSBMapping saves what a device's controls do and has it do so from
// now on. h.mu is held.
func (a *App) setUSBMapping(u *usbUnit, edit func(usbcontrol.Mapping)) {
	was, now := a.usbMapping(u.id, u.dev), a.usbMapping(u.id, u.dev)
	edit(now)
	for _, c := range u.dev.Controls {
		if now[c.ID] != was[c.ID] {
			a.Opts.Store.Set(usbKey(u.id, "do."+c.ID), now[c.ID])
		}
	}
	switch {
	case u.panel == nil: // it reads the settings when it opens
	case u.dev.SameSystems(was, now):
		u.panel.SetMapping(now)
	default:
		u.cancel() // its roles on the bus change: join again
	}
}

// setUSB changes a setting of a device: its id, "|", and "on", "lights",
// "usual", "none", or "do." and a control's id.
func (a *App) setUSB(id, value string) error {
	id, what, _ := strings.Cut(id, "|")
	h := &a.usb
	h.mu.Lock()
	defer h.mu.Unlock()
	var u *usbUnit
	for _, x := range h.units {
		if x.id == id {
			u = x
		}
	}
	if u == nil {
		return errors.New("that device is not plugged in")
	}
	switch control, isControl := strings.CutPrefix(what, "do."); {
	case what == "on":
		a.Opts.Store.Set(usbKey(u.id, what), onOff(value == "1"))
		if value != "1" {
			u.state, u.used = "", ""
			if u.cancel != nil {
				u.cancel() // it leaves the bus and is closed, its lights off
			}
			return nil
		}
		select { // open it now
		case h.kick <- struct{}{}:
		default:
		}
		return nil
	case what == "lights":
		a.Opts.Store.Set(usbKey(u.id, what), onOff(value == "1"))
		if u.panel != nil {
			u.panel.SetLights(value == "1")
		}
		return nil
	case what == "usual":
		a.setUSBMapping(u, func(m usbcontrol.Mapping) {
			for c, act := range u.dev.Usual() {
				m[c] = act
			}
		})
		return nil
	case what == "none":
		a.setUSBMapping(u, func(m usbcontrol.Mapping) { clear(m) })
		return nil
	case isControl:
		c, ok := u.dev.Control(control)
		if !ok {
			break
		}
		if _, ok := usbcontrol.ActionByID(c.Kind, value); !ok && value != "" {
			return errors.New("the " + c.Title + " can't do that")
		}
		a.setUSBMapping(u, func(m usbcontrol.Mapping) { m[c.ID] = value })
		return nil
	}
	return errors.New("fshub: unknown setting " + what)
}

// The lists of actions, by the kind of control.
var usbListNames = map[usbcontrol.Kind]string{usbcontrol.Button: "button", usbcontrol.Switch: "switch", usbcontrol.Knob: "knob"}

// usbLists are the actions each kind of control can have.
func usbLists() map[string][]cockpit.Option {
	out := map[string][]cockpit.Option{}
	for _, n := range usbListNames {
		out[n] = []cockpit.Option{{Value: "", Title: "Not used"}}
	}
	for _, act := range usbcontrol.Actions {
		n := usbListNames[act.Kind]
		out[n] = append(out[n], cockpit.Option{Value: act.ID, Title: act.Title})
	}
	return out
}

// usbSettings is a section for each device plugged in: what each of its
// controls does.
func (a *App) usbSettings() []cockpit.Section {
	h := &a.usb
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []cockpit.Section
	for _, u := range h.units {
		pre := setUSB + u.id + "|"
		on := cockpit.Setting{ID: pre + "on", Kind: cockpit.KindSwitch, Title: "Use this device in fshub",
			Note: "Off, fshub ignores it and turns its lights off. The actions of its controls are kept.", On: a.usbOn(u.id), Value: u.state, Bad: u.state != ""}
		used := cockpit.Setting{Title: "Last control used", Value: u.used}
		if u.used == "" {
			used.Value = "none yet"
		}
		s := cockpit.Section{Title: u.dev.Title, Group: groupControls, Lists: usbLists(), Items: []cockpit.Setting{on,
			{ID: pre + "controls", Kind: cockpit.KindFold, Title: "Buttons and switches", Value: strconv.Itoa(len(u.dev.Controls)),
				Note: "Each control does the action below in the simulator that is running. X-Plane and MSFS read this device too: if a control acts twice, clear it in the simulator, or set it to Not used here. fshub never changes the simulator's settings."},
			used}}
		if u.dev.Lights != nil {
			s.Items = append(s.Items, cockpit.Setting{ID: pre + "lights", Kind: cockpit.KindSwitch, Title: "Lights show the aircraft",
				Note: "Turn it off if another program sets this device's lights.", On: a.usbLights(u.id)})
		}
		s.Items = append(s.Items,
			cockpit.Setting{ID: pre + "usual", Kind: cockpit.KindAction, Title: "Give every control its usual action",
				Note: "What the device is labelled for.", Button: "Use all", Confirm: "Replace the actions below?"},
			cockpit.Setting{ID: pre + "none", Kind: cockpit.KindAction, Title: "Use none of the controls",
				Note:   "fshub ignores them. The simulator's own settings still work.",
				Button: "Clear all", Confirm: "Remove the actions below?"})
		m := a.usbMapping(u.id, u.dev)
		for _, c := range u.dev.Controls {
			s.Items = append(s.Items, cockpit.Setting{ID: pre + "do." + c.ID, Kind: cockpit.KindPick, Title: c.Title, Value: m[c.ID], List: usbListNames[c.Kind]})
		}
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Items[0].ID < out[j].Items[0].ID }) // the map has no order
	return out
}
