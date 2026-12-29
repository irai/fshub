package app

import (
	"errors"
	"fmt"
	"sort"

	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/cockpit"
	"github.com/irai/fshub/panels/flightctl"
)

// Turning this host's panels on and off, from its own screen or from any
// other host (cockpit.Host). A panel is on or off, as in an aircraft: on,
// it runs and its window is open; off, neither. Closing its window turns it
// off.

// HostState implements cockpit.Host: every panel people can turn on here,
// and what is on.
func (a *App) HostState() cockpit.HostState {
	s := cockpit.HostState{Demo: a.DemoOn()}
	s.SimWait, _ = a.simWait.Load().(string)
	windows := a.windowsOK()
	for _, g := range byGroup(viewablePanels()) {
		for _, i := range g {
			p := cockpit.HostPanel{Type: i.Type, Title: i.ShortTitle(), Group: i.GroupOf(), On: a.isOn(i.Type)}
			if i.Screen && windows {
				p.Window, p.OnTop = true, a.OnTop(i.Type)
			}
			if p.On && a.keyOfType(i.Type) == "" {
				p.Err = a.startError(i.Type)
			}
			s.Panels = append(s.Panels, p)
		}
	}
	for _, f := range a.Instance.Failures() {
		s.Failed = append(s.Failed, cockpit.HostFailure{Addr: uint8(f.Addr), Label: uint16(f.Label), Status: uint8(f.Status)})
	}
	return s
}

// viewablePanels lists the panel types people look at, not the services.
func viewablePanels() []panels.Info {
	var out []panels.Info
	for _, i := range panels.List() {
		if i.User && i.Viewable() {
			out = append(out, i)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Title < out[j].Title })
	return out
}

// byGroup sorts panel types into their groups, in panels.Groups order,
// each by title. Empty groups are left out.
func byGroup(list []panels.Info) [][]panels.Info {
	m := map[string][]panels.Info{}
	for _, i := range list {
		m[i.GroupOf()] = append(m[i.GroupOf()], i)
	}
	var out [][]panels.Info
	for _, g := range panels.Groups {
		l := m[g]
		if len(l) == 0 {
			continue
		}
		sort.Slice(l, func(i, j int) bool { return l[i].Title < l[j].Title })
		out = append(out, l)
	}
	return out
}

// isOn reports whether a panel type is on here: turned on, or running.
func (a *App) isOn(typ string) bool {
	return a.Enabled(typ) || a.keyOfType(typ) != ""
}

// startError is why a panel type that is on does not run.
func (a *App) startError(typ string) string {
	a.syncMu.Lock()
	defer a.syncMu.Unlock()
	if e := a.syncErr[typ]; e != "" {
		return e
	}
	return "not running"
}

// PowerPanel implements cockpit.Host: it turns a panel type on, with its
// window, or off.
func (a *App) PowerPanel(typ string, on bool) error {
	info, err := lookupType(typ)
	if err != nil {
		return err
	}
	if !on {
		if v, _ := a.Opts.Store.Get(keyScreenType); v == info.Type {
			a.Opts.Store.Set(keyScreenType, "") // this host's screen goes back to the system
		}
		return a.SetEnabled(info.Type, false)
	}
	if err := a.SetEnabled(info.Type, true); err != nil {
		return err
	}
	if info.Viewable() && a.keyOfType(info.Type) == "" {
		return fmt.Errorf("%s did not start: %s", info.ShortTitle(), a.startError(info.Type))
	}
	return a.show(info)
}

// RaisePanel implements cockpit.Host.
func (a *App) RaisePanel(typ string) error {
	info, err := lookupType(typ)
	if err != nil {
		return err
	}
	if !a.isOn(info.Type) {
		return errors.New(info.ShortTitle() + " is off")
	}
	return a.show(info)
}

// show puts a panel that is on in front of whoever sits at this host: in
// its window, or on the screen of a host without a desktop. A host that has
// neither only runs it.
func (a *App) show(info panels.Info) error {
	switch {
	case a.runCtx == nil:
		return nil
	case a.hasScreen && info.Screen:
		a.showOnScreen(info.Type)
		return nil
	case !a.windowsOK():
		return nil
	case info.Screen:
		return a.OpenWindow(info.Type)
	}
	return nil
}

// PowerDemo implements cockpit.Host. The demo is flown from its own
// window, Demo Aircraft, so turning it on opens that too.
func (a *App) PowerDemo(on bool) error {
	if err := a.SetDemo(on); err != nil {
		return err
	}
	if on {
		return a.PowerPanel(flightctl.Type, true)
	}
	return nil
}

// hostCommand switches something on a host: here directly, elsewhere
// through its cockpit panel.
func (a *App) hostCommand(host uint64, id labels.Cmd, typ string, on bool) error {
	if host == a.Instance.ID() {
		switch id {
		case labels.CmdPanelPower:
			return a.PowerPanel(typ, on)
		case labels.CmdPanelRaise:
			return a.RaisePanel(typ)
		case labels.CmdDemoAircraft:
			return a.PowerDemo(on)
		}
		return nil
	}
	port, err := a.cockpitPort()
	if err != nil {
		return err
	}
	for _, p := range port.Directory().ByRole(cockpit.Role) {
		if p.Instance == host {
			ctx, cancel := a.cmdCtx()
			defer cancel()
			if err := cockpit.SendHost(ctx, port, p.Addr, id, typ, on); err != nil {
				return fmt.Errorf("%s: %w", p.Host, err)
			}
			return nil
		}
	}
	return errors.New("that host has left the network")
}
