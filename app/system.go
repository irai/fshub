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
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/irai/fshub/app/sysui"
	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/display"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/cockpit"
	"github.com/irai/fshub/panels/failures"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim"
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

// failItems lists what can be failed on the gateway now, and what is.
func (a *App) failItems(port bus.Port, dir []bus.PanelInfo, set failures.Set) []failures.Item {
	sp, ok := failures.SimPanel(dir, a.Instance.GatewayID())
	if !ok {
		return nil
	}
	engines := 0
	// from the instance: asking through the port would subscribe to them
	if s, ok := a.Instance.Latest(labels.Engines, sp.Addr); ok {
		engines = len(s.Items())
	}
	return failures.Items(port, dir, sp, set, engines)
}

// hostStates is what each instance says it can run and has failed.
func (a *App) hostStates(port bus.Port, dir []bus.PanelInfo) (map[uint64]cockpit.HostState, failures.Set) {
	// our own without the trip over the bus
	return failures.Hosts(port, dir, map[uint64]cockpit.HostState{a.Instance.ID(): a.HostState()})
}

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
		sys.Sim = navbus.SimTitle(sys.Sim)
	}

	items := a.failItems(port, dir, failed)
	for _, g := range failures.Groups {
		grp := sysui.Group{Name: g}
		for _, it := range items {
			if it.Group == g {
				grp.Items = append(grp.Items, sysui.Item{ID: it.ID, Name: it.Name, Failed: it.Failed})
				if it.Failed {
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
			host.Types = append(host.Types, sysui.Type{Type: t.Type, Title: t.Title, Group: t.Group, On: t.On, Err: t.Err, Window: t.Window, OnTop: t.OnTop})
		}
		for _, p := range dir {
			if p.Instance != h.ID {
				continue
			}
			if fu, ok := failures.UnitOf(p, st, prof, items, failed); ok {
				u := sysui.Unit{Addr: uint8(fu.Addr), Type: fu.Type, Name: fu.Name, Uses: fu.Uses, Items: fu.Items, Failed: fu.Failed, Reason: fu.Reason, Hardware: fu.Hardware}
				if several[p.Short] > 1 {
					u.Name += " #" + strconv.Itoa(p.Unit)
				}
				if u.Failed {
					sys.Failures++
				}
				host.Units = append(host.Units, u)
			}
		}
		if sys.Link == sysui.LinkNone && sys.Wait == sysui.WaitNone {
			if s, state, ok := sim.ParseWait(st.SimWait); ok {
				sys.Wait, sys.WaitHost, sys.WaitSim, sys.WaitLink = sysui.WaitAnswer, h.Host, s.Title, s.Link
				if state == fs.SimNoFlight {
					sys.Wait = sysui.WaitFlight
				}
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

// OnTop implements sysui.Actions. It is one of the host's settings.
func (s systemActions) OnTop(host uint64, typ string, on bool) error {
	v := "0"
	if on {
		v = "1"
	}
	_, err := s.Set(sysui.Page{Kind: sysui.PageHost, Host: host}, setOnTop+typ, v)
	return err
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

// FailItem implements sysui.Actions, by the ids of package failures.
func (s systemActions) FailItem(id string, failed bool) error {
	return s.a.withPort(func(ctx context.Context, port bus.Port) error { return failures.Fail(ctx, port, id, failed) })
}

func (s systemActions) FailUnit(addr uint8, failed bool) error {
	st := bus.Normal
	if failed {
		st = bus.FailureWarning
	}
	return s.a.withPort(func(ctx context.Context, port bus.Port) error {
		return failures.Force(ctx, port, failures.Target{Addr: bus.Addr(addr)}, st)
	})
}

// RestoreAll restores every failure any host reports, also those this
// screen has no button for.
func (s systemActions) RestoreAll() error {
	return s.a.withPort(func(ctx context.Context, port bus.Port) error {
		_, set := s.a.hostStates(port, port.Directory().List())
		return failures.RestoreAll(ctx, port, set)
	})
}

// withPort runs a command through the cockpit panel's port.
func (a *App) withPort(fn func(context.Context, bus.Port) error) error {
	port, err := a.cockpitPort()
	if err != nil {
		return err
	}
	ctx, cancel := a.cmdCtx()
	defer cancel()
	return fn(ctx, port)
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
