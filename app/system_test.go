package app

import (
	"context"
	"fmt"
	"image"
	"io"
	"log/slog"
	"net"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/irai/fshub/app/sysui"
	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/msfs"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/cockpit"
	"github.com/irai/fshub/panels/navbus"
)

// twoHosts is a cockpit of two instances on one network: sim-pc, which can
// fly the demo aircraft, and tablet.
func twoHosts(t *testing.T) (simPC, tablet *App) {
	t.Helper()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	mem := bus.NewMemNet()
	mk := func(name string) *App {
		store := bus.NewMemStore()
		store.Set(keyTerrainDownload, "0")
		a := &App{Opts: Options{Store: store, Logger: quiet, NoSim: true, Display: "none", Host: name, Env: navbus.EnvOptions{PlansDir: t.TempDir()},
			TerrainCache: t.TempDir(), NavCache: "-", ServoCache: "-", NavDataDir: filepath.Join(t.TempDir(), "navdata"), NavDataURL: "http://127.0.0.1:1/",
			VFRFile: filepath.Join(t.TempDir(), "vfr-waypoints.csv")}}
		t.Cleanup(a.closeTerrain)
		in, err := bus.New(bus.Config{Transport: mem.Endpoint(name), Store: store, App: "fshub test", Host: name,
			Timing: bus.FastTiming(), Logger: quiet, Sim: a.simHooks()})
		if err != nil {
			t.Fatal(err)
		}
		a.Instance = in
		cp := cockpit.New(store)
		cp.SetHost(a)
		in.AddPanel(CockpitKey, cp)
		ctx, cancel := context.WithCancel(context.Background())
		t.Cleanup(cancel)
		go in.Run(ctx)
		go a.watchGateway(ctx)
		return a
	}
	return mk("sim-pc"), mk("tablet")
}

func hostNamed(s sysui.System, name string) sysui.Host {
	for _, h := range s.Hosts {
		if h.Name == name {
			return h
		}
	}
	return sysui.Host{}
}

func unitNamed(h sysui.Host, name string) (sysui.Unit, bool) {
	for _, u := range h.Units {
		if u.Name == name {
			return u, true
		}
	}
	return sysui.Unit{}, false
}

func itemOf(s sysui.System, name string) (sysui.Item, bool) {
	for _, g := range s.Groups {
		for _, i := range g.Items {
			if i.Name == name {
				return i, true
			}
		}
	}
	return sysui.Item{}, false
}

// X-Plane at its menu on one host shows on every host, until there is a
// gateway.
func TestSimWaitOnAnyHost(t *testing.T) {
	simPC, tablet := twoHosts(t)
	both := []*App{simPC, tablet}
	shown := func(w sysui.Wait, host string) func() bool {
		return func() bool {
			for _, a := range both {
				if s := a.system(); s.Wait != w || s.WaitHost != host {
					return false
				}
			}
			return true
		}
	}
	simPC.setSimWait(cockpit.SimWaitFlight)
	waitFor(t, "waiting for a flight on both screens", shown(sysui.WaitFlight, "sim-pc"))
	simPC.setSimWait(cockpit.SimWaitAnswer)
	waitFor(t, "no answer on both screens", shown(sysui.WaitAnswer, "sim-pc"))
	// X-Plane runs, so no host can fly the demo
	for _, a := range both {
		if err := (systemActions{a}).Demo(true); err == nil || !strings.Contains(err.Error(), "X-Plane is running on sim-pc") || a.DemoOn() {
			t.Fatalf("demo with X-Plane running: %v, on %t", err, a.DemoOn())
		}
	}
	simPC.setSimWait("")
	waitFor(t, "X-Plane closed on both screens", shown(sysui.WaitNone, ""))
	simPC.setSimWait("newsim.answer") // a simulator only a newer fshub knows
	if err := (systemActions{simPC}).Demo(true); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "a gateway ends the waiting", func() bool { return simPC.IsGateway() && shown(sysui.WaitNone, "")() })
	if s := simPC.HostState().SimWait; s != "" {
		t.Fatalf("connected, but still waiting: %q", s)
	}
}

// A simulator that starts on one host turns off the demo aircraft flying
// from another, before it is connected, and the demo stays off when the
// simulator closes.
func TestSimulatorEndsDemoOnAnotherHost(t *testing.T) {
	simPC, tablet := twoHosts(t)
	if err := (systemActions{tablet}).Demo(true); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the demo from the tablet", tablet.IsGateway)
	simPC.setSimWait(cockpit.SimWaitFlight)
	waitFor(t, "the demo off", func() bool { return !tablet.DemoOn() })
	simPC.setSimWait("")
	waitFor(t, "no gateway", func() bool { return tablet.Instance.GatewayID() == 0 && simPC.system().Wait == sysui.WaitNone })
	time.Sleep(300 * time.Millisecond)
	if tablet.DemoOn() || tablet.IsGateway() {
		t.Fatal("the demo came back by itself")
	}
}

// Any host shows the whole cockpit and can change all of it: the demo// aircraft, panels on other hosts, and failures. Every host shows the same.
func TestWholeCockpitFromAnyHost(t *testing.T) {
	simPC, tablet := twoHosts(t)
	both := []*App{simPC, tablet}

	waitFor(t, "both hosts on both screens", func() bool {
		for _, a := range both {
			s := a.system()
			if len(s.Hosts) != 2 || !hostNamed(s, "sim-pc").Switch || !hostNamed(s, "tablet").Switch || s.Link != sysui.LinkNone {
				return false
			}
		}
		return true
	})
	s := tablet.system()
	if !hostNamed(s, "tablet").This || hostNamed(s, "sim-pc").This {
		t.Fatalf("which host is this one: %+v", s.Hosts)
	}
	pc := hostNamed(s, "sim-pc")
	if len(pc.Types) < 10 || len(pc.Units) != 0 {
		t.Fatalf("sim-pc offers %d panels and has %d on", len(pc.Types), len(pc.Units))
	}

	// the demo aircraft makes its host the gateway
	if err := (systemActions{simPC}).Demo(true); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the demo on both screens", func() bool {
		for _, a := range both {
			s := a.system()
			_, pitot := itemOf(s, "Pitot tube")
			_, adc := itemOf(s, "Computer")
			if s.Link != sysui.LinkUp || s.Gateway != "sim-pc" || !s.Demo || !hostNamed(s, "sim-pc").Gateway || !pitot || !adc {
				return false
			}
		}
		return true
	})

	// the tablet turns a panel on on the PC
	act := systemActions{tablet}
	if err := act.Power(pc.ID, "garmin.g5", true); err != nil {
		t.Fatal(err)
	}
	if !simPC.Enabled("garmin.g5") {
		t.Fatal("the G5 is not on on sim-pc")
	}
	g5 := func(a *App) sysui.Unit {
		u, _ := unitNamed(hostNamed(a.system(), "sim-pc"), "G5 ADI")
		return u
	}
	waitFor(t, "the G5 on both screens", func() bool { return g5(simPC).Addr != 0 && g5(tablet).Addr != 0 })
	if err := act.Raise(pc.ID, "garmin.g5"); err != nil {
		t.Fatal(err)
	}
	if err := act.Raise(pc.ID, "garmin.g5hsi"); err == nil || !strings.Contains(err.Error(), "is off") {
		t.Fatalf("bringing a panel that is off forward: %v", err)
	}

	// a blocked pitot shows on both, and on the panel that reads air data
	pitot, _ := itemOf(tablet.system(), "Pitot tube")
	if err := act.FailItem(pitot.ID, true); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the blocked pitot on both screens", func() bool {
		for _, a := range both {
			s := a.system()
			i, _ := itemOf(s, "Pitot tube")
			fm, _ := unitNamed(hostNamed(s, "sim-pc"), "G5 ADI")
			if !i.Failed || s.Failures != 1 || fm.Reason != "Pitot blocked" {
				return false
			}
		}
		return true
	})

	// a failed unit goes dark, on its host too
	key := simPC.keyOfType("garmin.g5")
	p, _, _ := simPC.Instance.Panel(key)
	if simPC.asSeen(key, p) != p {
		t.Fatal("a working panel is dark")
	}
	if err := act.FailUnit(g5(tablet).Addr, true); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the failed G5 on both screens", func() bool {
		return g5(simPC).Failed && g5(tablet).Failed && tablet.system().Failures == 2
	})
	d, ok := simPC.asSeen(key, p).(*darkPanel)
	if !ok || d.Draw().Bounds().Size() != p.(bus.Screen).Draw().Bounds().Size() {
		t.Fatal("the failed panel still shows")
	}
	if simPC.asSeen(key, p) != bus.Panel(d) {
		t.Fatal("a new stand-in each time: its window would lose its state")
	}

	// a whole sensor
	adc, _ := itemOf(tablet.system(), "Computer")
	if err := act.FailItem(adc.ID, true); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the failed air data computer on both screens", func() bool {
		x, _ := itemOf(simPC.system(), "Computer")
		y, _ := itemOf(tablet.system(), "Computer")
		return x.Failed && y.Failed
	})

	if err := act.RestoreAll(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "everything restored", func() bool {
		return simPC.system().Failures == 0 && tablet.system().Failures == 0 && g5(tablet).Reason == "" && simPC.asSeen(key, p) == p
	})

	if err := act.Power(pc.ID, "garmin.g5", false); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the G5 off on both screens", func() bool { return g5(simPC).Addr == 0 && g5(tablet).Addr == 0 })
	if err := act.Power(pc.ID, "garmin.nosuch", true); err == nil {
		t.Fatal("an unknown panel turned on")
	}

	// and the tablet stops the demo on the PC
	if err := act.Demo(false); err != nil {
		t.Fatal(err)
	}
	if simPC.DemoOn() {
		t.Fatal("the demo still flies")
	}
}

// What each host says of the simulator and of how it is doing is on the
// Simulator and Status pages, and is not on its own page. A setting there
// goes to its host.
func TestHostsSectionsOnOtherPages(t *testing.T) {
	simPC, tablet := twoHosts(t)
	if err := simPC.SetDemo(true); err != nil {
		t.Fatal(err)
	}
	act := systemActions{tablet}
	titles := func(p sysui.Page) (out []string) {
		secs, _ := act.Settings(p)
		for _, s := range secs {
			out = append(out, s.Title)
		}
		return out
	}
	waitFor(t, "the aircraft of sim-pc on the tablet's Simulator page", func() bool {
		return slices.Contains(titles(sysui.Page{Kind: sysui.PageSimulator}), "Aircraft profile on sim-pc")
	})
	status := titles(sysui.Page{Kind: sysui.PageStatus})
	for _, want := range []string{"Computers", "On the bus", "Memory on sim-pc", "Memory on tablet"} {
		if !slices.Contains(status, want) {
			t.Errorf("no %q in the status: %v", want, status)
		}
	}
	for _, s := range titles(sysui.Page{Kind: sysui.PageHost, Host: simPC.Instance.ID()}) {
		if strings.HasPrefix(s, "Aircraft") || strings.HasPrefix(s, "Memory") {
			t.Errorf("%q is on the computer's page too", s)
		}
	}
	id := fmt.Sprintf("%x|%s", simPC.Instance.ID(), setBezel+"garmin.gtn625")
	if _, err := act.Set(sysui.Page{Kind: sysui.PageSimulator}, id, "0"); err != nil {
		t.Fatal(err)
	}
	if simPC.Controls("garmin.gtn625") || !tablet.Controls("garmin.gtn625") {
		t.Fatal("the setting went to the wrong host")
	}
	if _, err := act.Set(sysui.Page{Kind: sysui.PageStatus}, "nosuch", "0"); err == nil {
		t.Fatal("a setting of no host taken")
	}
}

// Any host shows every host's settings and changes them; a refusal comes
// back with its reason.
func TestSettingsFromAnyHost(t *testing.T) {
	simPC, tablet := twoHosts(t)
	act := systemActions{tablet}
	page := sysui.Page{Kind: sysui.PageHost, Host: simPC.Instance.ID()}
	const gtn = setBezel + "garmin.gtn625"
	find := func(p sysui.Page, id string) (cockpit.Setting, bool) {
		secs, _ := act.Settings(p)
		for _, s := range secs {
			if it, ok := settingIn([]cockpit.Section{s.Section}, id); ok {
				return it, true
			}
		}
		return cockpit.Setting{}, false
	}
	waitFor(t, "sim-pc's settings on the tablet", func() bool { it, ok := find(page, gtn); return ok && it.On })
	if _, err := act.Set(page, gtn, "0"); err != nil {
		t.Fatal(err)
	}
	if simPC.Controls("garmin.gtn625") || !tablet.Controls("garmin.gtn625") {
		t.Fatal("the bezel went off on the wrong host")
	}
	waitFor(t, "the change on the tablet", func() bool { it, _ := find(page, gtn); return !it.On })
	if err := act.OnTop(page.Host, "garmin.gtn625", true); err != nil {
		t.Fatal(err)
	}
	if !simPC.OnTop("garmin.gtn625") || tablet.OnTop("garmin.gtn625") {
		t.Fatal("always on top went on on the wrong host")
	}
	if _, ok := find(page, setService+"adapter.efbout"); ok {
		t.Fatal("a service, which is the cockpit's, on a host's page")
	}
	if it, ok := find(sysui.Page{Kind: sysui.PageHost, Host: tablet.Instance.ID()}, gtn); !ok || !it.On {
		t.Fatalf("the tablet's own: %+v %t", it, ok)
	}
	if _, ok := act.Settings(sysui.Page{Kind: sysui.PageHost, Host: 12345}); ok {
		t.Fatal("settings of a host that is not there")
	}

	// stopping another host: it answers before it goes
	stopped := make(chan struct{})
	simPC.stop = func() { close(stopped) }
	if said, err := act.Set(page, setStop, ""); err != nil || !strings.Contains(said, "stopping on sim-pc") {
		t.Fatalf("%q %v", said, err)
	}
	<-stopped
}

// The guide to writing a profile has the aircraft's input events.
func TestProfileGuide(t *testing.T) {
	g := profileGuide("Cessna 172", []msfs.InputEvent{{Name: "LIGHTING_LANDING", Params: ";FLOAT64"}})
	for _, want := range []string{`"match": ["Cessna"]`, "LIGHT_LANDING\n", "Input events (1)", "LIGHTING_LANDING  number  ;FLOAT64"} {
		if !strings.Contains(g, want) {
			t.Errorf("the guide lacks %q:\n%s", want, g)
		}
	}
}

// A panel's small picture comes from this host, or from the host it runs
// on.
func TestPictures(t *testing.T) {
	simPC, tablet := twoHosts(t)
	if err := simPC.PowerPanel("garmin.g5", true); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the G5 on the tablet's screen", func() bool {
		_, ok := unitNamed(hostNamed(tablet.system(), "sim-pc"), "G5 ADI")
		return ok
	})
	u, _ := unitNamed(hostNamed(tablet.system(), "sim-pc"), "G5 ADI")
	fits := func(img image.Image) bool {
		return img != nil && img.Bounds().Dx() <= pictureMax.X && img.Bounds().Dy() <= pictureMax.Y
	}
	act := systemActions{simPC}
	waitFor(t, "a local picture", func() bool { return fits(act.Picture(simPC.Instance.ID(), u.Addr)) })

	// the in-process network has no web addresses: ask the server directly
	srv := httptest.NewServer(simPC.Handler())
	defer srv.Close()
	res, err := srv.Client().Get(srv.URL + "/addr/" + strconv.Itoa(int(u.Addr)) + "/screen.png")
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != 200 {
		t.Fatalf("the G5's screen for other hosts: %s", res.Status)
	}
}

// A host with a screen of its own shows the system until a panel is turned
// on, shows that panel, and comes back when its corner is held or the panel
// is turned off.
func TestOwnScreen(t *testing.T) {
	a, _ := twoHosts(t)
	a.runCtx, a.hasScreen = context.Background(), true
	old := cornerHold
	cornerHold = 20 * time.Millisecond
	t.Cleanup(func() { cornerHold = old })
	home := func() bool { return a.screenShown() == bus.Panel(a.systemScreen()) }
	if !home() {
		t.Fatal("the first start does not show the system")
	}
	if err := a.PowerPanel("garmin.gtn625", true); err != nil {
		t.Fatal(err)
	}
	p := a.screenShown()
	if home() || p.Descriptor().Type != "garmin.gtn625" {
		t.Fatalf("the screen shows %s", p.Descriptor().Type)
	}
	if p != a.screenShown() {
		t.Fatal("a new wrapper each frame: a held touch would be lost")
	}
	p.(bus.Screen).Draw()
	p.(bus.Input).Touch(300, 150) // the middle: the GTN's own
	time.Sleep(60 * time.Millisecond)
	if home() {
		t.Fatal("holding the middle of the screen left the panel")
	}
	p.(bus.Input).Touch(5, 5)
	waitFor(t, "the system after the corner is held", home)
	if err := a.RaisePanel("garmin.gtn625"); err != nil || home() {
		t.Fatalf("the panel did not come back: %v", err)
	}
	if err := a.PowerPanel("garmin.gtn625", false); err != nil || !home() {
		t.Fatalf("turning the panel off left the screen on it: %v", err)
	}
}

// A second fshub on this computer asks the first to show itself; another
// computer can't.
func TestShowSystemIsLocal(t *testing.T) {
	a := newTestApp(t, bus.NewMemStore(), false)
	a.Opts.Display = "none"
	srv := httptest.NewServer(a.Handler())
	defer srv.Close()
	_, port, _ := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	if askRunning(port) {
		t.Fatal("a host with no windows said it showed one")
	}
	req := httptest.NewRequest("POST", "/system", nil) // from 192.0.2.1
	rec := httptest.NewRecorder()
	a.Handler().ServeHTTP(rec, req)
	if rec.Code != 405 {
		t.Fatalf("from another computer: %d", rec.Code)
	}
}

func TestShortTitle(t *testing.T) {
	for in, want := range map[string]string{
		"GTN 625 navigator": "GTN 625", "GTN 635 GPS/COM": "GTN 635", "S-TEC System 50 autopilot": "S-TEC System 50",
		"GDU 1210 (TXi PFD/MFD/EIS)": "GDU 1210", "Audio panel": "Audio panel",
	} {
		if got := (panels.Info{Title: in}).ShortTitle(); got != want {
			t.Errorf("shortTitle(%q) = %q, want %q", in, got, want)
		}
	}
}

// A host that ran the flight instructor, or the instructor station as a
// page, has the instructor panel in a window after an update. It happens
// once: a window the user closes later stays closed.
func TestMoveOldPanels(t *testing.T) {
	const old, now = "fshub.aiinstructor", "fshub.instructor"
	get := func(st bus.Store, k string) string { v, _ := st.Get(k); return v }
	for _, c := range []struct{ name, old, now, want, window string }{
		{"flight instructor", "1", "", "1", "{}"},
		{"instructor station", "", "1", "1", "{}"},
		{"both", "1", "1", "1", "{}"},
		{"turned off", "0", "", "", ""},
		{"neither", "", "", "", ""},
	} {
		st := bus.NewMemStore()
		if c.old != "" {
			st.Set(enabledKey(old), c.old)
		}
		if c.now != "" {
			st.Set(enabledKey(now), c.now)
		}
		a := &App{Opts: Options{Store: st}}
		a.moveOldPanels()
		if e, w := get(st, enabledKey(now)), get(st, windowKey(now)); e != c.want || w != c.window || get(st, enabledKey(old)) != "" {
			t.Errorf("%s: enabled %q, window %q, old %q", c.name, e, w, get(st, enabledKey(old)))
		}
		st.Set(windowKey(now), "")
		if a.moveOldPanels(); get(st, windowKey(now)) != "" {
			t.Errorf("%s: the window came back", c.name)
		}
	}
}
