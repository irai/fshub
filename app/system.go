package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/irai/fshub/app/sysui"
	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/display"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/cockpit"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sensor"
	"github.com/irai/fshub/panels/sim/demo"
	xdraw "golang.org/x/image/draw"
)

// The system screen (app/sysui) on this host: the whole cockpit, read from
// the bus, so it is the same on every host. It opens in its own window at
// start, or on the screen of a host without a desktop.

// keySystem names the system screen's window in the store.
const keySystem = "system"

// Timing.
const (
	cmdTimeout   = 4 * time.Second
	newAfter     = 10 * time.Second // hosts heard this soon after the start were there before
	newFor       = 2 * time.Minute  // how long a host is "just joined"
	pictureLocal = time.Second      // how often a panel's small picture is drawn
	picturePeer  = 2 * time.Second  // and fetched from another host
)

// systemState is what the system screen needs kept between readings.
type systemState struct {
	once   sync.Once
	screen *sysui.Screen

	mu    sync.Mutex
	start time.Time
	seen  map[uint64]time.Time // when each host was first heard
	pics  map[picKey]*picState
	win   *display.Window
	home  bool // a host's own screen shows the system, not its panel
}

type picKey struct {
	host uint64
	addr uint8
}

type picState struct {
	img  image.Image
	etag string
	at   time.Time
	busy bool
}

// systemScreen is this instance's system screen.
func (a *App) systemScreen() *sysui.Screen {
	a.sys.once.Do(func() { a.sys.screen = sysui.New(a.system, systemActions{a}) })
	return a.sys.screen
}

// cockpitPort is the port this instance's own screens reach the bus
// through.
func (a *App) cockpitPort() (bus.Port, error) {
	if cp, ok := a.cockpitPanel(); ok {
		if port := cp.Port(); port != nil {
			return port, nil
		}
	}
	return nil, errors.New("not on the bus yet, try again")
}

func (a *App) cmdCtx() (context.Context, context.CancelFunc) {
	ctx := a.runCtx
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithTimeout(ctx, cmdTimeout)
}

// ---- the cockpit as the screen shows it ----

// failItem is a sensor or aircraft system that can be failed: with
// SIM_FAILURE (sim, index), or with FAIL on the panel that publishes it.
type failItem struct {
	group, name string
	reason      string         // what a panel that reads it says: "Pitot blocked"
	reads       []labels.Label // a panel that subscribes to one of these reads it

	sim   string // labels.SimFailureNames, or ""
	index uint8
	addr  bus.Addr // the panel FAIL goes to
	label labels.Label

	failed bool
}

func (f failItem) id() string {
	if f.sim != "" {
		return fmt.Sprintf("sim:%s:%d", f.sim, f.index)
	}
	return fmt.Sprintf("fail:%d:%d", f.addr, f.label)
}

// simItems are the simulator failures the screen offers, when the
// simulator has them.
var simItems = []failItem{
	{group: "Air data", name: "Pitot tube", reason: "Pitot blocked", sim: "PITOT", reads: []labels.Label{labels.AirData}},
	{group: "Air data", name: "Static port", reason: "Static blocked", sim: "STATIC", reads: []labels.Label{labels.AirData}},
	{group: "GPS receiver", name: "Integrity", reason: "GPS integrity", sim: "GPS_INTEGRITY", reads: []labels.Label{labels.GPSPosition}},
	{group: "GPS receiver", name: "SBAS", reason: "No SBAS", sim: "GPS_SBAS", reads: []labels.Label{labels.GPSPosition}},
	{group: "Aircraft", name: "Engine", reason: "Engine failed", sim: "ENGINE", index: 1, reads: []labels.Label{labels.Engines}},
	{group: "Aircraft", name: "Vacuum pump", sim: "VACUUM"},
	{group: "Aircraft", name: "Electrical", sim: "ELECTRICAL"},
}

// sensorItems are the gateway's sensor panels, failed as a whole.
var sensorItems = []struct {
	role string
	failItem
}{
	{sensor.RoleADC, failItem{group: "Air data", name: "Computer", reason: "No air data", reads: []labels.Label{labels.AirData}}},
	{sensor.RoleAHRS, failItem{group: "Attitude and heading", name: "AHRS", reason: "No attitude", reads: []labels.Label{labels.Attitude}}},
	{sensor.RoleGPS, failItem{group: "GPS receiver", name: "Receiver", reason: "No GPS", reads: []labels.Label{labels.GPSPosition}}},
}

// failGroups is the order of the groups.
var failGroups = []string{"Air data", "Attitude and heading", "GPS receiver", "Radios", "Aircraft"}

// failItems lists what can be failed now, and what is.
func (a *App) failItems(port bus.Port, dir []bus.PanelInfo, failed map[hostFail]bool) []failItem {
	var simp *bus.PanelInfo
	for _, p := range dir {
		if p.HasRole("sim") && (simp == nil || p.Instance == a.Instance.GatewayID()) {
			simp = &p
		}
	}
	if simp == nil {
		return nil
	}
	var active labels.SimFailuresRec
	if s, ok := port.Latest(labels.SimFailures, simp.Addr); ok {
		active = labels.DecodeSimFailures(s.Rec)
	}
	var out []failItem
	for _, s := range sensorItems {
		for _, p := range dir {
			if p.HasRole(s.role) && p.Instance == simp.Instance {
				it := s.failItem
				it.addr = p.Addr
				it.failed = failed[hostFail{p.Addr, 0}] || failed[hostFail{p.Addr, it.reads[0]}]
				if p.Unit > 1 {
					it.name += " " + strconv.Itoa(p.Unit)
				}
				out = append(out, it)
			}
		}
	}
	for _, it := range simItems {
		num, ok := labels.SimFailureByName(it.sim)
		if !ok || !slices.Contains(simp.Desc.Caps, navbus.CapSimFailurePrefix+strings.ToLower(it.sim)) {
			continue
		}
		n := uint8(1)
		if it.index > 0 {
			// an engine each, when the engines are known
			if s, ok := a.Instance.Latest(labels.Engines, simp.Addr); ok {
				n = uint8(max(1, min(4, len(s.Items()))))
			}
		}
		for i := uint8(0); i < n; i++ {
			e := it
			if it.index > 0 {
				e.index = i + 1
				if n > 1 {
					e.name = fmt.Sprintf("%s %d", it.name, i+1)
				}
			}
			e.failed = active.Has(num, e.index)
			out = append(out, e)
		}
	}
	for _, l := range simp.Desc.Publishes {
		if l.Label == labels.NavReceiver {
			out = append(out, failItem{group: "Radios", name: "NAV receivers", reason: "No NAV signal", addr: simp.Addr, label: labels.NavReceiver,
				reads: []labels.Label{labels.NavReceiver}, failed: failed[hostFail{simp.Addr, labels.NavReceiver}]})
		}
	}
	return out
}

// hostFail is a failure set with FAIL, as the hosts report them.
type hostFail struct {
	addr  bus.Addr
	label labels.Label
}

// hostStates is what each instance says it can run and has failed.
func (a *App) hostStates(port bus.Port, dir []bus.PanelInfo) (map[uint64]cockpit.HostState, map[hostFail]bool) {
	states := map[uint64]cockpit.HostState{a.Instance.ID(): a.HostState()} // our own without the trip over the bus
	for _, p := range dir {
		if p.Local || !p.HasRole(cockpit.Role) {
			continue
		}
		if s, ok := cockpit.HostOf(port, p); ok {
			states[p.Instance] = s
		}
	}
	failed := map[hostFail]bool{}
	for _, s := range states {
		for _, f := range s.Failed {
			failed[hostFail{bus.Addr(f.Addr), labels.Label(f.Label)}] = true
		}
	}
	return states, failed
}

// simTitles are the simulators' names for people.
var simTitles = map[string]string{"FS2020": "MSFS 2020", "FS2024": "MSFS 2024", "XPLANE12": "X-Plane 12", demo.Name: "Demo aircraft"}

// system reads the whole cockpit from the bus.
func (a *App) system() sysui.System {
	in := a.Instance
	self := in.Self()
	hosts := append([]bus.PeerInfo{self}, in.Peers()...)
	var sys sysui.System
	gw := in.GatewayID()
	for _, h := range hosts {
		if gw != 0 && h.ID == gw {
			sys.Gateway = h.Host
			sys.Link = sysui.LinkUp
			if h.Sim == bus.SimDisconnected {
				sys.Link = sysui.LinkLost
			}
		}
	}
	port, err := a.cockpitPort()
	if err != nil { // starting: the bus comes up in a moment
		sys.Hosts = []sysui.Host{{ID: self.ID, Name: self.Host, This: true}}
		return sys
	}
	dir := port.Directory().List()
	states, failed := a.hostStates(port, dir)
	if sys.Link != sysui.LinkNone {
		for _, p := range dir {
			if p.Instance == gw && p.HasRole("sim") {
				if s, ok := port.Latest(labels.SimInfo, p.Addr); ok {
					i := labels.DecodeSimInfo(s.Rec)
					sys.Sim, sys.Aircraft = i.Sim, i.Aircraft
				}
			}
		}
		sys.Demo = sys.Sim == demo.Name
		if t := simTitles[sys.Sim]; t != "" {
			sys.Sim = t
		}
	}

	items := a.failItems(port, dir, failed)
	for _, g := range failGroups {
		grp := sysui.Group{Name: g}
		for _, it := range items {
			if it.group == g {
				grp.Items = append(grp.Items, sysui.Item{ID: it.id(), Name: it.name, Failed: it.failed})
				if it.failed {
					sys.Failures++
				}
			}
		}
		if len(grp.Items) > 0 {
			sys.Groups = append(sys.Groups, grp)
		}
	}

	prof := cockpit.Current(port)
	several := map[string]int{} // panels of one numbering, to tell them apart
	for _, p := range dir {
		several[p.Short]++
	}
	for _, h := range hosts {
		st, canSwitch := states[h.ID]
		host := sysui.Host{ID: h.ID, Name: h.Host, Gateway: h.ID == gw && gw != 0, This: h.ID == self.ID, New: a.justJoined(h.ID), Switch: canSwitch}
		for _, t := range st.Panels {
			host.Types = append(host.Types, sysui.Type{Type: t.Type, Title: t.Title, Group: t.Group, On: t.On, Err: t.Err})
		}
		for _, p := range dir {
			if p.Instance != h.ID {
				continue
			}
			if u, ok := unitOf(p, st, prof, items, failed); ok {
				if several[p.Short] > 1 {
					u.Name += " #" + strconv.Itoa(p.Unit)
				}
				if u.Failed {
					sys.Failures++
				}
				host.Units = append(host.Units, u)
			}
		}
		sort.SliceStable(host.Units, func(i, j int) bool { return host.Units[i].Name < host.Units[j].Name })
		sys.Hosts = append(sys.Hosts, host)
	}
	sort.SliceStable(sys.Hosts, func(i, j int) bool {
		x, y := sys.Hosts[i], sys.Hosts[j]
		if x.Gateway != y.Gateway {
			return x.Gateway
		}
		if x.Name != y.Name {
			return strings.ToLower(x.Name) < strings.ToLower(y.Name)
		}
		return x.ID < y.ID
	})
	return sys
}

// unitOf is a panel as the screen shows it, or false for one nobody looks
// at: the sensors, the cockpit profile, services.
func unitOf(p bus.PanelInfo, st cockpit.HostState, prof cockpit.Profile, items []failItem, failed map[hostFail]bool) (sysui.Unit, bool) {
	if p.Desc == nil || !p.Confirmed {
		return sysui.Unit{}, false
	}
	u := sysui.Unit{Addr: uint8(p.Addr), Type: p.Desc.Type, Failed: failed[hostFail{p.Addr, 0}]}
	known := false
	for _, t := range st.Panels {
		if t.Type == p.Desc.Type {
			u.Name, known = t.Title, true
		}
	}
	info, have := panels.Lookup(p.Desc.Type)
	switch {
	case p.Desc.Kind == bus.KindHardwareNative || p.Desc.Kind == bus.KindHardwareCSV || p.Desc.Type == "adapter.realsimgear":
		u.Hardware = true
		if have {
			u.Name = shortTitle(info.Title)
		}
	case known:
	case have && info.User && info.Viewable(): // an older fshub, which does not list its panels
		u.Name = shortTitle(info.Title)
	default:
		return sysui.Unit{}, false
	}
	if u.Name == "" {
		u.Name = p.Short
	}
	u.Page = have && info.Page && !info.Screen
	var uses []string
	for _, fn := range avsys.Functions {
		if fn != avsys.APC && p.HasRole(avsys.Role(fn)) {
			uses = append(uses, avsys.Name(fn, avsys.Number(prof, p, fn)))
		}
	}
	u.Uses = strings.Join(uses, ", ")
	for _, it := range items {
		if !slices.ContainsFunc(it.reads, func(l labels.Label) bool { return slices.Contains(p.Desc.Subscribes, l) }) {
			continue
		}
		u.Items = append(u.Items, it.id())
		if it.failed && u.Reason == "" {
			u.Reason = it.reason
		}
	}
	return u, true
}

// justJoined reports whether a host came a moment ago, while this one was
// already running.
func (a *App) justJoined(id uint64) bool {
	s := &a.sys
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	if s.seen == nil {
		s.seen, s.start = map[uint64]time.Time{}, now
	}
	at, ok := s.seen[id]
	if !ok {
		at = now
		s.seen[id] = now
	}
	return at.Sub(s.start) > newAfter && now.Sub(at) < newFor
}

// ---- what the screen does ----

// systemActions implements sysui.Actions.
type systemActions struct{ a *App }

func (s systemActions) Power(host uint64, typ string, on bool) error {
	return s.a.hostCommand(host, labels.CmdPanelPower, typ, on)
}

func (s systemActions) Raise(host uint64, typ string) error {
	return s.a.hostCommand(host, labels.CmdPanelRaise, typ, true)
}

// Demo starts the demo aircraft on this host, and stops it on the gateway,
// which is the one flying it.
func (s systemActions) Demo(on bool) error {
	host := s.a.Instance.ID()
	if gw := s.a.Instance.GatewayID(); !on && gw != 0 {
		host = gw
	}
	return s.a.hostCommand(host, labels.CmdDemoAircraft, "", on)
}

func (s systemActions) Settings() error { return s.a.openPage("/setup") }

// FailItem implements sysui.Actions, by the ids failItem.id makes.
func (s systemActions) FailItem(id string, failed bool) error {
	f := strings.Split(id, ":")
	if len(f) != 3 {
		return errors.New("fshub: unknown sensor " + id)
	}
	n, err := strconv.Atoi(f[2])
	if err != nil {
		return err
	}
	if f[0] == "sim" {
		num, ok := labels.SimFailureByName(f[1])
		if !ok {
			return errors.New("fshub: unknown failure " + f[1])
		}
		return s.a.sendSimFailure(labels.SimFailureCmd{Failure: num, Index: uint8(n), Failed: failed})
	}
	addr, err := strconv.Atoi(f[1])
	if err != nil {
		return err
	}
	return s.a.sendFail(bus.Addr(addr), labels.Label(n), failed)
}

func (s systemActions) FailUnit(addr uint8, failed bool) error {
	return s.a.sendFail(bus.Addr(addr), 0, failed)
}

// RestoreAll restores every failure any host reports, also those this
// screen has no button for.
func (s systemActions) RestoreAll() error {
	port, err := s.a.cockpitPort()
	if err != nil {
		return err
	}
	_, failed := s.a.hostStates(port, port.Directory().List())
	var errs []error
	for f := range failed {
		errs = append(errs, s.a.sendFail(f.addr, f.label, false))
	}
	if sig, ok := port.Latest(labels.SimFailures, 0); ok {
		for _, f := range labels.DecodeSimFailures(sig.Rec).Active {
			f.Failed = false
			errs = append(errs, s.a.sendSimFailure(f))
		}
	}
	return errors.Join(errs...)
}

func (a *App) sendFail(addr bus.Addr, l labels.Label, failed bool) error {
	st := bus.Normal
	if failed {
		st = bus.FailureWarning
	}
	return a.sendCommand(bus.To(addr), labels.CmdFail, labels.FailCmd{Label: uint16(l), Status: uint8(st)}.Append(nil))
}

func (a *App) sendSimFailure(f labels.SimFailureCmd) error {
	return a.sendCommand(bus.ToRole("sim"), labels.CmdSimFailure, f.Append(nil))
}

// sendCommand sends a command through the cockpit panel and turns a
// refusal into an error.
func (a *App) sendCommand(to bus.Selector, id labels.Cmd, rec []byte) error {
	port, err := a.cockpitPort()
	if err != nil {
		return err
	}
	ctx, cancel := a.cmdCtx()
	defer cancel()
	r, err := port.Command(ctx, to, id, rec)
	if err == nil && r.Status != labels.StatusOK {
		err = errors.New(labels.CmdName(id) + " was refused")
		if len(r.Rec) > 0 {
			err = errors.New(string(r.Rec))
		}
	}
	return err
}

// ---- small pictures of the panels ----

// pictureMax is the largest a kept picture is: a tile on a 2x screen.
var pictureMax = image.Pt(208, 84)

// Picture implements sysui.Actions: the last picture of a unit, and a new
// one started when it is old.
func (s systemActions) Picture(host uint64, addr uint8) image.Image {
	a := s.a
	every := picturePeer
	if host == a.Instance.ID() {
		every = pictureLocal
	}
	k := picKey{host, addr}
	a.sys.mu.Lock()
	defer a.sys.mu.Unlock()
	if a.sys.pics == nil {
		a.sys.pics = map[picKey]*picState{}
	}
	p := a.sys.pics[k]
	if p == nil {
		p = &picState{}
		a.sys.pics[k] = p
	}
	if !p.busy && time.Since(p.at) >= every {
		p.busy = true
		etag := p.etag
		go func() {
			img, tag := a.takePicture(k, etag)
			a.sys.mu.Lock()
			defer a.sys.mu.Unlock()
			p.busy, p.at = false, time.Now()
			if img != nil {
				p.img, p.etag = img, tag
			}
		}()
	}
	return p.img
}

// takePicture draws a local panel small, or fetches another host's. nil
// means no change, or no picture.
func (a *App) takePicture(k picKey, etag string) (image.Image, string) {
	if k.host == a.Instance.ID() {
		for _, key := range a.Instance.LocalKeys() {
			p, port, ok := a.Instance.Panel(key)
			if !ok || uint8(port.Addr()) != k.addr {
				continue
			}
			scr, ok := p.(bus.Screen)
			if !ok {
				return nil, ""
			}
			img := scr.Draw()
			small := shrink(img)
			if r, ok := p.(gfx.Recycler); ok {
				r.Recycle(img)
			}
			return small, ""
		}
		return nil, ""
	}
	web := a.peerWeb(k.host)
	if web == "" {
		return nil, ""
	}
	ctx, cancel := a.cmdCtx()
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("http://%s/addr/%d/screen.png?v=%s", web, k.addr, url.QueryEscape(etag)), nil)
	if err != nil {
		return nil, ""
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, ""
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, ""
	}
	img, err := png.Decode(bytes.NewReader(b))
	if err != nil {
		return nil, ""
	}
	return shrink(img), resp.Header.Get("ETag")
}

// shrink makes a picture no larger than pictureMax, keeping its shape.
func shrink(img image.Image) image.Image {
	b := img.Bounds()
	if b.Empty() {
		return nil
	}
	r := display.Fit(b.Dx(), b.Dy(), pictureMax.X, pictureMax.Y)
	out := image.NewRGBA(image.Rect(0, 0, max(1, r.Dx()), max(1, r.Dy())))
	xdraw.CatmullRom.Scale(out, out.Rect, img, b, xdraw.Src, nil)
	return out
}

// ---- its window ----

// openSystem opens the system screen's window, or brings it to the front.
// Closing it leaves fshub running, as panels here and the gateway may be in
// use; running fshub again brings it back.
func (a *App) openSystem() error {
	if !a.windowsOK() || a.runCtx == nil {
		return errors.New("fshub: no desktop windows on this host")
	}
	a.sys.mu.Lock()
	defer a.sys.mu.Unlock()
	if a.sys.win != nil {
		a.sys.win.Raise()
		return nil
	}
	var at display.Placement
	if v, _ := a.Opts.Store.Get(windowKey(keySystem)); v != "" {
		json.Unmarshal([]byte(v), &at) // a bad value just means default placement
	}
	win, err := display.OpenWindow(display.WindowOptions{Title: "fshub", W: 1024, H: 768, At: at,
		OnPlace: func(p display.Placement) { a.saveWindow(keySystem, p) }})
	if err != nil {
		return err
	}
	a.sys.win = win
	go func() {
		scr := a.systemScreen()
		if err := display.Run(a.runCtx, win, func() bus.Panel { return scr }); err != nil {
			a.Opts.Logger.Error("fshub: system window", "error", err)
		}
		win.Close()
		a.sys.mu.Lock()
		a.sys.win = nil
		a.sys.mu.Unlock()
	}()
	return nil
}

// showSystem serves POST /system: a second fshub started on this computer
// asks the one already running to show itself.
func (a *App) showSystem(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || !isLocal(r) {
		http.Error(w, "POST from this computer only", http.StatusMethodNotAllowed)
		return
	}
	if err := a.openSystem(); err != nil {
		http.Error(w, err.Error(), http.StatusConflict)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// askRunning asks an fshub already running on this computer to show its
// system screen, and reports whether it did.
func askRunning(port string) bool {
	c := http.Client{Timeout: 3 * time.Second}
	resp, err := c.Post("http://127.0.0.1:"+port+"/system", "text/plain", nil)
	if err != nil {
		return false
	}
	resp.Body.Close()
	return resp.StatusCode == http.StatusNoContent
}
