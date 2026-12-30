package app

import (
	"errors"
	"fmt"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/irai/fshub/app/sysui"
	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/cockpit"
	"github.com/irai/fshub/panels/face"
	"github.com/irai/fshub/panels/sim"
)

// The settings, on the system screen (app/sysui). They are in these parts:
//
//   - the cockpit's, which are one profile for every host: home (home.go),
//     the systems (cockpit.go), the data the panels use (data.go) and the
//     services (services.go);
//   - each host's own, which its cockpit panel publishes, so any host shows
//     and changes them (cockpit.HostSettings, this file). A section says
//     which page it is on: the host's own, the simulator's or the status;
//   - the status: what is on the bus, and how each host is doing.

// Ids of a host's settings. Those with a colon are followed by what they
// are about: "bezel:garmin.gtn625".
const (
	setMirrorID     = "mirror"
	setRSG          = "realsimgear:"
	setUSB          = "usb:" // a device's id, "|" and what of it (usbcontrol.go)
	setBezel        = "bezel:"
	setOnTop        = "ontop:"
	setTerrainClear = "terrain:clear"
	setInputEvents  = "inputevents"
	setStop         = "stop"
)

// HostSettings implements cockpit.Host: what can be set on this host, and
// how it is doing.
func (a *App) HostSettings() cockpit.HostSettings {
	var s cockpit.HostSettings
	for _, part := range []func() []cockpit.Section{a.screenSettings, a.panelSettings, a.realSimGearSettings, a.usbSettings,
		a.stopSettings, a.aircraftSettings, a.bridgeSettings, a.figures.get(a)} {
		s.Sections = append(s.Sections, part()...)
	}
	s.Data = a.dataReports()
	s.NavFetch = a.navFetchState()
	return s
}

// SetSetting implements cockpit.Host.
func (a *App) SetSetting(id, value string) (string, error) {
	about := func(prefix string) string { return strings.TrimPrefix(id, prefix) }
	on := value == "1"
	switch {
	case id == setMirrorID:
		if !a.hasScreen {
			return "", errors.New("this host has no screen of its own")
		}
		a.setMirror(value)
		return "", nil
	case strings.HasPrefix(id, setRSG):
		a.SetRealSimGear(about(setRSG), on)
		return "", nil
	case strings.HasPrefix(id, setUSB):
		return "", a.setUSB(about(setUSB), value)
	case strings.HasPrefix(id, setBezel):
		info, err := lookupType(about(setBezel))
		if err != nil {
			return "", err
		}
		a.SetControls(info.Type, on)
		return "", nil
	case strings.HasPrefix(id, setOnTop):
		info, err := lookupType(about(setOnTop))
		if err != nil {
			return "", err
		}
		a.SetOnTop(info.Type, on)
		return "", nil
	case id == setTerrainClear:
		return "", a.clearTerrain()
	case id == setNavFetch:
		return "", a.startNavFetch()
	case id == setInputEvents:
		return a.saveInputEvents()
	case id == setStop:
		if a.stop == nil {
			return "", errors.New("fshub is not running")
		}
		a.Opts.Logger.Info("fshub: stopped from the settings")
		time.AfterFunc(stopDelay, a.stop)
		return "fshub is stopping on " + a.host(), nil
	}
	return "", errors.New("fshub: unknown setting " + id)
}

// stopDelay lets the answer reach the host that asked before this one
// leaves the bus.
const stopDelay = 300 * time.Millisecond

func (a *App) host() string {
	if a.Opts.Host != "" {
		return a.Opts.Host
	}
	return "this host"
}

// The parts of a host's own page.
const (
	groupDisplay  = "Display"
	groupControls = "Controls"
)

// screenSettings lets this host's screen mirror a panel on another host. It
// is there only on a host with a screen of its own.
func (a *App) screenSettings() []cockpit.Section {
	if !a.hasScreen {
		return nil
	}
	cur, _ := a.Opts.Store.Get(keyMirror)
	it := cockpit.Setting{ID: setMirrorID, Kind: cockpit.KindChoice, Title: "Show", Value: cur,
		Options: []cockpit.Option{{Value: "", Title: "This computer's own panels"}}}
	found := cur == ""
	for _, p := range a.Instance.Directory().List() {
		if p.Local || p.Desc == nil {
			continue
		}
		if slices.ContainsFunc(p.Desc.Caps, func(c string) bool { return strings.HasPrefix(c, "screen.") }) {
			it.Options = append(it.Options, cockpit.Option{Value: p.Name(), Title: modelName(p) + " on " + p.Host})
			found = found || p.Name() == cur
		}
	}
	if !found { // its host is off now
		it.Options = append(it.Options, cockpit.Option{Value: cur, Title: cur + " (not on the bus)"})
	}
	return []cockpit.Section{{Title: "This computer's screen", Group: groupDisplay,
		Note: "The screen can be a second display of a panel that runs on another computer.", Items: []cockpit.Setting{it}}}
}

// realSimGearSettings lists the RealSimGear units plugged into this host,
// each with its own switch. It is left out when there are none.
func (a *App) realSimGearSettings() []cockpit.Section {
	units := a.RealSimGearUnits()
	if len(units) == 0 {
		return nil
	}
	s := cockpit.Section{Title: "RealSimGear", Group: groupControls,
		Note: "A unit that is on works the matching navigator. Turn it off to leave its port to RealSimGear's own software."}
	for _, u := range units {
		note := u.Port
		if u.ID != u.Port { // the USB serial number
			note += ", serial number " + u.ID
		}
		if u.Ident.Unit > 0 {
			note += fmt.Sprintf(", unit %d", u.Ident.Unit)
		}
		it := cockpit.Setting{ID: setRSG + u.ID, Kind: cockpit.KindSwitch, Title: u.Title(), Note: note, On: a.RealSimGearEnabled(u.ID)}
		if u.State != "on" && u.State != "off" { // the switch says those
			it.Value = u.State
			it.Bad = u.State != "connecting"
		}
		s.Items = append(s.Items, it)
	}
	return []cockpit.Section{s}
}

// panelSettings is a table of how each panel type is shown, whether it is
// on or not: with its bezel, and, on a host with desktop windows, always on
// top.
func (a *App) panelSettings() []cockpit.Section {
	s := cockpit.Section{Title: "Panels", Group: groupDisplay,
		Note: "The bezel is the frame with the keys and knobs. Untick it for a display behind a hardware bezel."}
	c := &cockpit.Checks{Cols: []string{"Bezel"}}
	windows := a.windowsOK()
	if windows {
		s.Note += " A panel always on top stays over the simulator's window."
		c.Cols = append(c.Cols, "Always on top")
	}
	for _, g := range byGroup(viewablePanels()) {
		for _, i := range g {
			bezel := face.Has(i.Type)
			if !i.Screen || !bezel && !windows {
				continue
			}
			r := cockpit.CheckRow{Title: i.ShortTitle(), Boxes: make([]cockpit.Check, len(c.Cols))}
			if bezel {
				r.Boxes[0] = cockpit.Check{ID: setBezel + i.Type, On: a.Controls(i.Type)}
			}
			if windows {
				r.Boxes[1] = cockpit.Check{ID: setOnTop + i.Type, On: a.OnTop(i.Type)}
			}
			c.Rows = append(c.Rows, r)
		}
	}
	s.Checks = c
	return []cockpit.Section{s}
}

// bridgeSettings is what installing the MSFS bridge at the start said.
func (a *App) bridgeSettings() []cockpit.Section {
	notes := a.BridgeNotes()
	if len(notes) == 0 {
		return nil
	}
	return []cockpit.Section{{Title: "MSFS bridge", Page: cockpit.PageSimulator, Note: strings.Join(notes, "\n")}}
}

func (a *App) stopSettings() []cockpit.Section {
	return []cockpit.Section{{Title: "Stop fshub", Items: []cockpit.Setting{{ID: setStop, Kind: cockpit.KindAction,
		Title: "Stop fshub on " + a.host(), Note: "Its panels stop. To start it again, run fshub on that computer.",
		Button: "Stop fshub", Confirm: "Stop it now?"}}}}
}

// ---- figures ----

// figuresEvery is how often the figures are read. They change all the
// time, and each change is sent to every host.
const figuresEvery = 10 * time.Second

// figures keeps the last reading of a host's load and memory.
type figures struct {
	mu   sync.Mutex
	at   time.Time
	gw   bool
	last []cockpit.Section
}

func (f *figures) get(a *App) func() []cockpit.Section {
	return func() []cockpit.Section {
		f.mu.Lock()
		defer f.mu.Unlock()
		if gw := a.IsGateway(); time.Since(f.at) >= figuresEvery || gw != f.gw {
			f.at, f.gw = time.Now(), gw
			f.last = append(a.simLinkFigures(), a.memoryFigures()...)
		}
		return f.last
	}
}

func text(title, format string, v ...any) cockpit.Setting {
	return cockpit.Setting{Title: title, Value: fmt.Sprintf(format, v...)}
}

// simLinkFigures shows fshub's load on the simulator: messages per second
// each way, and data updates per group. Only the gateway has it.
func (a *App) simLinkFigures() []cockpit.Section {
	p, _, ok := a.Instance.Panel(bus.SimPanelKey)
	if !ok {
		return nil
	}
	sp, ok := p.(*sim.Panel)
	if !ok {
		return nil
	}
	lr, ok := sp.LinkRates()
	if !ok {
		return nil
	}
	s := cockpit.Section{Title: "Simulator link", Page: cockpit.PageStatus, Note: "fshub's load on " + sp.Sim.Name() + ".", Items: []cockpit.Setting{
		text("Received", "%.0f messages/s, %.1f KB/s", lr.RxHz, lr.RxKBps),
		text("Sent", "%.0f messages/s, %.1f KB/s", lr.TxHz, lr.TxKBps),
	}}
	groups := make([]string, 0, len(lr.Groups))
	for g := range lr.Groups {
		groups = append(groups, g)
	}
	sort.Strings(groups)
	for _, g := range groups {
		s.Items = append(s.Items, text("Data group "+g, "%.1f updates/s", lr.Groups[g]))
	}
	return []cockpit.Section{s}
}

// memoryFigures shows what this host holds in memory: the process's memory
// use and the navigation data by source. On a Pi it answers whether this
// host can hold its own data or should ask another host for it
// (docs/network-architecture.md, "Data services").
func (a *App) memoryFigures() []cockpit.Section {
	var ms runtime.MemStats
	runtime.ReadMemStats(&ms)
	s := cockpit.Section{Title: "Memory", Page: cockpit.PageStatus, Items: []cockpit.Setting{
		text("In use", "%.0f MB, %.0f MB from the system", float64(ms.HeapInuse)/(1<<20), float64(ms.Sys)/(1<<20)),
		text("Goroutines", "%d", runtime.NumGoroutine()),
	}}
	nav := func(v string) []cockpit.Section {
		s.Items = append(s.Items, text("Navigation data", "%s", v))
		return []cockpit.Section{s}
	}
	if !a.envLoad.mu.TryLock() { // loading takes seconds: don't wait for it
		return nav("loading")
	}
	env := a.envLoad.env
	a.envLoad.mu.Unlock()
	if env == nil || env.DB == nil {
		return nav("not loaded: no navigator is on here")
	}
	counts := env.DB.CountBySource()
	srcs := make([]navdb.Source, 0, len(counts))
	for src := range counts {
		srcs = append(srcs, src)
	}
	slices.Sort(srcs)
	for _, src := range srcs {
		s.Items = append(s.Items, text("Waypoints, "+src.String(), "%d", counts[src]))
	}
	return []cockpit.Section{s}
}

// ---- the settings for the screen ----

// Settings implements sysui.Actions.
func (s systemActions) Settings(p sysui.Page) ([]sysui.Section, bool) {
	a := s.a
	switch p.Kind {
	case sysui.PageHome:
		return a.homePage()
	case sysui.PageSystems:
		return a.systemsPage()
	case sysui.PageSimulator:
		return a.simulatorPage()
	case sysui.PageData:
		return a.dataPage()
	case sysui.PageServices:
		return a.servicePage()
	case sysui.PageStatus:
		return append(a.busStatus(), a.hostsSections(cockpit.PageStatus)...), true
	}
	if p.Host == a.Instance.ID() {
		return ownSections(a.HostSettings()), true
	}
	port, err := a.cockpitPort()
	if err != nil {
		return nil, false
	}
	for _, c := range port.Directory().ByRole(cockpit.Role) {
		if c.Instance == p.Host {
			hs, ok := cockpit.SettingsOf(port, c)
			return ownSections(hs), ok
		}
	}
	return nil, false
}

// ownSections are the sections of a host's own page. One for a page this
// fshub does not know is there too.
func ownSections(hs cockpit.HostSettings) []sysui.Section {
	var out []sysui.Section
	for _, s := range hs.Sections {
		if s.Page == cockpit.PageSimulator || s.Page == cockpit.PageStatus {
			continue
		}
		if s.Lists != nil {
			items := slices.Clone(s.Items) // the host's own are left as they are
			for j := range items {
				if items[j].List != "" {
					items[j].Options = s.Lists[items[j].List]
				}
			}
			s.Items = items
		}
		out = append(out, sysui.Section{Section: s})
	}
	return out
}

// hostSettings are the settings of one host.
type hostSettings struct {
	id   uint64
	host string
	cockpit.HostSettings
}

// everyHost is the settings of every host, this one first.
func (a *App) everyHost(port bus.Port) []hostSettings {
	out := []hostSettings{{a.Instance.ID(), a.host(), a.HostSettings()}}
	for _, c := range port.Directory().ByRole(cockpit.Role) {
		if c.Instance != a.Instance.ID() {
			hs, _ := cockpit.SettingsOf(port, c)
			out = append(out, hostSettings{c.Instance, c.Host, hs})
		}
	}
	return out
}

// hostsSections are the sections every host has for a page. The heading
// names the host when there are several, and an item's id starts with its
// host's (setHostsPage).
func (a *App) hostsSections(page string) []sysui.Section {
	port, err := a.cockpitPort()
	if err != nil {
		return nil
	}
	var out []sysui.Section
	hosts := a.everyHost(port)
	for _, h := range hosts {
		for _, s := range h.Sections {
			if s.Page != page {
				continue
			}
			if len(hosts) > 1 {
				s.Title += " on " + h.host
			}
			s.Items = slices.Clone(s.Items)
			for i := range s.Items {
				if id := &s.Items[i].ID; *id != "" {
					*id = strconv.FormatUint(h.id, 16) + "|" + *id
				}
			}
			out = append(out, sysui.Section{Section: s})
		}
	}
	return out
}

// setHostsPage changes a setting of hostsSections.
func (a *App) setHostsPage(id, value string) (string, error) {
	h, id, _ := strings.Cut(id, "|")
	host, err := strconv.ParseUint(h, 16, 64)
	if err != nil {
		return "", errors.New("fshub: nothing to set here")
	}
	return a.setOnHost(host, id, value)
}

// simulatorPage is the Simulator page: the connection, and what the hosts
// have to say about the simulator and its aircraft.
func (a *App) simulatorPage() ([]sysui.Section, bool) {
	if _, err := a.cockpitPort(); err != nil {
		return nil, false
	}
	it := cockpit.Setting{Title: "Connection", Value: "No simulator", Note: "fshub connects by itself when a simulator runs with an aircraft loaded."}
	if sys := a.system(); sys.Link != sysui.LinkNone {
		it.Note = ""
		if it.Value = sys.Sim; it.Value == "" {
			it.Value = "Connected"
		}
		it.Value += " on " + sys.Gateway
		if sys.Link == sysui.LinkLost {
			it.Value, it.Bad = it.Value+": lost, trying again", true
		}
	}
	out := []sysui.Section{{Section: cockpit.Section{Title: "Simulator", Items: []cockpit.Setting{it}}}}
	return append(out, a.hostsSections(cockpit.PageSimulator)...), true
}

// Set implements sysui.Actions.
func (s systemActions) Set(p sysui.Page, id, value string) (string, error) {
	a := s.a
	switch {
	case p.Kind == sysui.PageHome && id == setHome:
		return a.setHomeAirport(value)
	case p.Kind == sysui.PageHome || p.Kind == sysui.PageSystems:
		return "", a.setWiring(id, value)
	case p.Kind == sysui.PageServices:
		return "", a.setServicePage(id, value)
	case p.Kind == sysui.PageData && id == setNavFetch:
		return a.pressNavFetch()
	case p.Kind == sysui.PageData && id == setVFRImport:
		return a.pressVFRImport()
	case p.Kind == sysui.PageData && strings.HasPrefix(id, setTerrain):
		return a.setTerrainPage(id, value)
	case p.Kind == sysui.PageData:
		return "", a.setDataSwitch(strings.TrimPrefix(id, setData), value == "1")
	case p.Kind != sysui.PageHost:
		return a.setHostsPage(id, value)
	}
	return a.setOnHost(p.Host, id, value)
}

// setOnHost changes a setting of a host, and returns what the host says.
func (a *App) setOnHost(host uint64, id, value string) (string, error) {
	if host == a.Instance.ID() {
		return a.SetSetting(id, value)
	}
	port, err := a.cockpitPort()
	if err != nil {
		return "", err
	}
	for _, c := range port.Directory().ByRole(cockpit.Role) {
		if c.Instance == host {
			ctx, cancel := a.cmdCtx()
			defer cancel()
			said, err := cockpit.SendSetting(ctx, port, c.Addr, cockpit.SettingEdit{ID: id, Value: value})
			if err != nil {
				return "", fmt.Errorf("%s: %w", c.Host, err)
			}
			return said, nil
		}
	}
	return "", errors.New("that computer has left the network")
}

// busStatus lists the hosts and everything on the bus, for finding faults.
func (a *App) busStatus() []sysui.Section {
	in := a.Instance
	hosts := sysui.Section{Section: cockpit.Section{Title: "Computers"}, Table: &sysui.Table{Head: []string{"Computer", "App", "Protocol", "Role"}}}
	for _, p := range append([]bus.PeerInfo{in.Self()}, in.Peers()...) {
		hosts.Table.Rows = append(hosts.Table.Rows, []string{p.Host, p.App, fmt.Sprintf("%d.%d", p.ProtoMajor, p.ProtoMinor), p.Role.String()})
	}
	list := sysui.Section{Section: cockpit.Section{Title: "On the bus",
		Note: "Every panel on every computer: software panels, hardware on USB, services and the simulator connection."},
		Table: &sysui.Table{Head: []string{"Panel", "Type", "Computer", "Roles"}}}
	for _, p := range in.Directory().List() {
		typ, roles := "?", ""
		if p.Desc != nil {
			typ, roles = p.Desc.Type, strings.Join(p.Desc.Roles, ", ")
		}
		name := modelName(p)
		if !p.Confirmed {
			name += " (joining)"
		}
		list.Table.Rows = append(list.Table.Rows, []string{name, typ, p.Host, roles})
	}
	return []sysui.Section{hosts, list}
}
