package app

import (
	"errors"
	"sort"
	"strings"

	"github.com/irai/fshub/app/sysui"
	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/cockpit"
)

// Services (EFB output, FIX Gateway, the X-Plane facade) send the
// simulator's data to other programs. They serve the whole cockpit, so
// their switches are in the cockpit profile, and whichever host is the
// gateway runs them.
//
// Each host also copies the switches to its own store, where they were
// before the profile had them. A choice made then is taken into the
// profile, and one lost when an older fshub edits the profile (it drops
// what it does not know) is put back.

// setService starts the id of a service's switch, on the Services page:
// "service:adapter.efbout".
const setService = "service:"

func onOff(on bool) string {
	if on {
		return "1"
	}
	return "0"
}

// setService switches a service for the whole cockpit.
func (a *App) setService(cp *cockpit.Panel, typ string, on bool) error {
	if cur, set := cp.Profile().Service(typ); !set || cur != on {
		if err := cp.Edit(cockpit.Edit{Op: "service", Service: typ, On: on}); err != nil {
			return err
		}
	}
	a.syncServices()
	return nil
}

// syncServices copies the services' switches from the cockpit profile to
// this host's store, and reports whether one changed. A service the profile
// does not have, but which is on in the gateway's store, goes into the
// profile.
func (a *App) syncServices() (changed bool) {
	cp, ok := a.cockpitPanel()
	if !ok {
		return false
	}
	a.svcMu.Lock()
	defer a.svcMu.Unlock()
	prof := cp.Profile()
	for _, i := range panels.List() {
		if !i.User || i.Viewable() {
			continue
		}
		on, set := prof.Service(i.Type)
		if set {
			if v, _ := a.Opts.Store.Get(enabledKey(i.Type)); v != onOff(on) {
				a.Opts.Store.Set(enabledKey(i.Type), onOff(on))
				changed = true
			}
			continue
		}
		if a.Enabled(i.Type) && a.IsGateway() && profileSettled(cp) {
			if err := cp.Edit(cockpit.Edit{Op: "service", Service: i.Type, On: true}); err != nil {
				a.Opts.Logger.Error("fshub: service to the cockpit profile", "type", i.Type, "error", err)
			}
		}
	}
	return changed
}

// profileSettled reports whether this host has seen every host's copy of
// the cockpit profile and has the newest. Until then an edit nobody asked
// for could replace a newer profile.
func profileSettled(cp *cockpit.Panel) bool {
	port := cp.Port()
	if port == nil {
		return false
	}
	for _, p := range port.Directory().ByRole(cockpit.Role) {
		if _, ok := port.Objects().Get(p.Addr, cockpit.ObjName); !ok {
			return false
		}
	}
	return !cockpit.Current(port).Rev.Newer(cp.Profile().Rev)
}

// servicePage is the Services page.
func (a *App) servicePage() ([]sysui.Section, bool) {
	cp, ok := a.cockpitPanel()
	if !ok || cp.Port() == nil {
		return nil, false
	}
	return []sysui.Section{{Section: a.serviceSettings(cp.Port().Directory(), cp.Profile())}}, true
}

// setServicePage changes a switch of the Services page.
func (a *App) setServicePage(id, value string) error {
	typ, ok := strings.CutPrefix(id, setService)
	if !ok {
		return errors.New("fshub: unknown setting " + id)
	}
	info, err := lookupType(typ)
	if err != nil {
		return err
	}
	if info.Viewable() {
		return errors.New(info.Title + " is a panel, not a service")
	}
	return a.SetEnabled(info.Type, value == "1")
}

// serviceSettings are the services' switches, each with where it runs or
// what it waits for.
func (a *App) serviceSettings(dir bus.Directory, prof cockpit.Profile) cockpit.Section {
	s := cockpit.Section{Title: "Services",
		Note: "Services send the simulator's data to other programs. They run on the gateway, the computer connected to the simulator."}
	gateway := a.Instance.GatewayID() != 0
	for _, i := range panels.List() {
		if !i.User || i.Viewable() {
			continue
		}
		title, what, _ := strings.Cut(strings.TrimSuffix(i.Title, ")"), " (")
		it := cockpit.Setting{ID: setService + i.Type, Kind: cockpit.KindSwitch, Title: title, Note: what}
		on, set := prof.Service(i.Type)
		it.On = on || !set && a.Enabled(i.Type) // not in the profile yet: syncServices
		if it.On {
			it.Value, it.Bad = a.serviceState(dir, i.Type, gateway)
		}
		s.Items = append(s.Items, it)
	}
	sort.Slice(s.Items, func(i, j int) bool { return s.Items[i].Title < s.Items[j].Title })
	return s
}

// serviceState says how a service that is on is doing, and whether that is
// a fault.
func (a *App) serviceState(dir bus.Directory, typ string, gateway bool) (string, bool) {
	if !gateway {
		return "starts with the simulator", false
	}
	for _, p := range dir.List() {
		if p.Desc != nil && p.Desc.Type == typ {
			return "running on " + p.Host, false
		}
	}
	if a.IsGateway() && a.keyOfType(typ) == "" {
		return a.startError(typ), true
	}
	return "starting", false
}
