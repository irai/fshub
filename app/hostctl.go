package app

import (
	"errors"
	"fmt"
	"net"
	"os/exec"
	"runtime"
	"sort"
	"strings"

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
	for _, g := range byGroup(viewablePanels()) {
		for _, i := range g {
			p := cockpit.HostPanel{Type: i.Type, Title: shortTitle(i.Title), Group: i.GroupOf(), On: a.isOn(i.Type)}
			if p.On && a.keyOfType(i.Type) == "" {
				p.Err = a.startError(i.Type)
			}
			s.Panels = append(s.Panels, p)
		}
	}
	for _, f := range a.Instance.Failures() {
		s.Failed = append(s.Failed, cockpit.HostFailure{Addr: uint8(f.Addr), Label: uint16(f.Label)})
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

// shortTitle is a panel type's title without what its group already says:
// "GTN 625 navigator" is "GTN 625".
func shortTitle(t string) string {
	if i := strings.Index(t, " ("); i > 0 {
		t = t[:i]
	}
	for _, s := range []string{" navigator", " GPS/COM", " autopilot"} {
		t = strings.TrimSuffix(t, s)
	}
	return t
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
		return fmt.Errorf("%s did not start: %s", shortTitle(info.Title), a.startError(info.Type))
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
		return errors.New(shortTitle(info.Title) + " is off")
	}
	return a.show(info)
}

// show puts a panel that is on in front of whoever sits at this host: in
// its window, on the screen of a host without a desktop, or, for a panel
// that is a page, in the browser. A host that has none of these only runs
// it.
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
	case info.Page:
		if k := a.keyOfType(info.Type); k != "" {
			return a.openPage("/panel/" + k + "/")
		}
	}
	return nil
}

// PowerDemo implements cockpit.Host. The demo is flown from the flight test
// panel, so turning it on turns that on too.
func (a *App) PowerDemo(on bool) error {
	a.SetDemo(on)
	if on {
		return a.PowerPanel(flightctl.Type, true)
	}
	return nil
}

// openPage opens one of this instance's pages in the browser.
func (a *App) openPage(path string) error {
	if a.webPort == "" {
		return errors.New("the web pages are turned off on this host")
	}
	if !a.windowsOK() {
		host := lanIP()
		if host == "" {
			host = a.host()
		}
		return fmt.Errorf("Open http://%s%s in a browser on another computer", net.JoinHostPort(host, a.webPort), path)
	}
	return openBrowser("http://localhost:" + a.webPort + path)
}

// openBrowser opens a URL in the desktop's browser. Tests replace it.
var openBrowser = func(url string) error {
	cmd := exec.Command("xdg-open", url)
	if runtime.GOOS == "windows" {
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("fshub: opening the browser: %w", err)
	}
	go cmd.Wait()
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
