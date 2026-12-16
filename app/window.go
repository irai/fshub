package app

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"net"
	"net/http"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/display"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/face"
	"github.com/irai/fshub/sound"
)

// Panels in desktop windows (Windows, and Linux desktops through X11): a
// panel drawn straight into its own
// window, without a browser, with its bezel keys and knobs (panels/face)
// unless "Show controls" is off. Opening a panel from the cockpit page on
// this computer opens its window; the browser is the alternative. Which
// windows are open, and where, is saved per panel type, so they come back
// where they were at the next start with no flag. A window the user
// closes stays closed. When Run ends, display.Run returns and each window
// closes but stays wanted.

// The window menu's ticks: "Screen only" (the bezel off, Controls false),
// and "Sound" for a panel with sounds (SoundOn).
const (
	menuScreenOnly = 1
	menuSound      = 2
)

// soundKey is the store key of a panel type's "Sound" setting: "0" when
// off. Sound is on by default.
func soundKey(typ string) string { return "sound." + typ }

// SoundOn reports whether a panel type's window plays the panel's sounds.
func (a *App) SoundOn(typ string) bool {
	v, _ := a.Opts.Store.Get(soundKey(typ))
	return v != "0"
}

// SetSound turns a panel type's window sounds on or off.
func (a *App) SetSound(typ string, on bool) {
	v := "1"
	if !on {
		v = "0"
	}
	a.Opts.Store.Set(soundKey(typ), v)
}

// soundPoll is how often a window asks its panel for new sounds.
const soundPoll = 250 * time.Millisecond

// soundOut plays sounds on this computer: a sound.Player, made on first
// use, or a test's recorder.
type soundOut interface {
	Tone()
	Say(text string)
}

func (a *App) speaker() soundOut {
	a.soundOnce.Do(func() {
		if a.sound == nil {
			a.sound = sound.New(a.Opts.Logger)
		}
	})
	return a.sound
}

// windowSounds plays the sounds of the panel shown in typ's window until
// ctx ends (the window closes). Sounds from before the window opened, or
// before a new panel took the type's place, are not played: only those
// that come while it is shown. With "Sound" off they are skipped.
func (a *App) windowSounds(ctx context.Context, typ string) {
	tk := time.NewTicker(soundPoll)
	defer tk.Stop()
	var shown bus.Panel
	seq := -1 // not started
	for {
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
		}
		p, _, _ := a.Instance.Panel(a.keyOfType(typ))
		sp, ok := p.(bus.Speaker)
		if !ok {
			shown, seq = nil, -1
			continue
		}
		last, msgs := sp.Sounds(max(seq, 0))
		if p != shown || seq < 0 || last < seq {
			shown, seq = p, last // start from now
			continue
		}
		seq = last
		if !a.SoundOn(typ) {
			continue
		}
		out := a.speaker()
		for _, m := range msgs {
			if m.Tone {
				out.Tone()
			}
			if m.Text != "" {
				out.Say(m.Text)
			}
		}
	}
}

// windowKey is the store key of a panel type's window: its placement as
// JSON while the window is wanted, "" when not.
func windowKey(typ string) string { return "window." + typ }

// controlsKey is the store key of a panel type's "Show controls" setting:
// "0" when off. Controls are on by default.
func controlsKey(typ string) string { return "controls." + typ }

// WindowWanted reports whether a panel type is shown in a window here.
func (a *App) WindowWanted(typ string) bool {
	v, _ := a.Opts.Store.Get(windowKey(typ))
	return v != ""
}

// Controls reports whether a panel type shows its bezel keys and knobs, in
// its window and on its browser page; off is "screen only". Panels without
// a face (they draw their whole front) have none.
func (a *App) Controls(typ string) bool {
	v, _ := a.Opts.Store.Get(controlsKey(typ))
	return v != "0" && face.Has(typ)
}

// SetControls turns a panel type's bezel on or off ("screen only"), and
// resizes an open window so the panel keeps its size on the screen. An
// open browser page follows by itself (SizeHeader).
func (a *App) SetControls(typ string, on bool) {
	if !face.Has(typ) || a.Controls(typ) == on {
		return
	}
	old := a.windowNative(typ)
	v := "1"
	if !on {
		v = "0"
	}
	a.Opts.Store.Set(controlsKey(typ), v)
	a.winMu.Lock()
	win := a.wins[typ]
	a.winMu.Unlock()
	if win == nil {
		return
	}
	win.Check(menuScreenOnly, !on)
	if nw := a.windowNative(typ); old.X > 0 && old.Y > 0 && nw.X > 0 {
		cw, ch := win.Size()
		k := min(float64(cw)/float64(old.X), float64(ch)/float64(old.Y))
		win.SetClientSize(int(float64(nw.X)*k), int(float64(nw.Y)*k))
	}
}

// windowNative is the size a panel type's window shows at 100%: the
// panel's own screen, at the unit's pixel size, plus its bezel around it
// when controls are on. The screen is the same size either way; only the
// window grows by the bezel. Zero if the panel is not running.
func (a *App) windowNative(typ string) image.Point {
	p, ok := a.screenPanel(a.keyOfType(typ))
	if !ok {
		return image.Point{}
	}
	b := p.(bus.Screen).Draw().Bounds()
	scr := image.Pt(b.Dx(), b.Dy())
	if a.Controls(typ) {
		if f, ok := face.For(typ); ok {
			return f.PixelSize(scr)
		}
	}
	return scr
}

// windowsOK reports whether panels may open in desktop windows here:
// Windows, and not -display none (browser only).
func (a *App) windowsOK() bool {
	return a.Opts.Display != "none" && display.WindowsAvailable()
}

// startWindows reopens the windows that were open when fshub last ran.
func (a *App) startWindows() {
	if !a.windowsOK() {
		return
	}
	for _, i := range panels.List() {
		if i.User && i.Screen && a.WindowWanted(i.Type) {
			if err := a.OpenWindow(i.Type); err != nil {
				a.Opts.Logger.Error("fshub: reopening panel window", "type", i.Type, "error", err)
			}
		}
	}
}

// OpenWindow shows a panel type in a desktop window on this host, starting
// the panel if it is off, and brings it to the front. A window that is
// already open is brought to the front.
func (a *App) OpenWindow(typ string) error {
	info, err := lookupType(typ)
	if err != nil {
		return err
	}
	if !info.Screen {
		return fmt.Errorf("fshub: %s has no screen", info.Title)
	}
	if !a.windowsOK() {
		return fmt.Errorf("fshub: no desktop windows on this host")
	}
	ctx := a.runCtx
	if ctx == nil {
		return fmt.Errorf("fshub: not running")
	}
	if _, err := a.OpenPanel(info.Type); err != nil {
		return err
	}
	typ = info.Type
	a.winMu.Lock()
	defer a.winMu.Unlock()
	if w, open := a.wins[typ]; open {
		w.Raise() // opened again: show the one there is
		return nil
	}
	var at display.Placement
	if v, _ := a.Opts.Store.Get(windowKey(typ)); v != "" {
		json.Unmarshal([]byte(v), &at) // a bad value just means default placement
	}
	o := display.WindowOptions{
		Title:   info.Title + " - fshub",
		At:      at,
		OnPlace: func(p display.Placement) { a.saveWindow(typ, p) },
	}
	if n := a.windowNative(typ); n.X > 0 {
		o.W, o.H = n.X, n.Y // opens at 100%
	}
	if face.Has(typ) {
		o.Items = append(o.Items, display.MenuItem{ID: menuScreenOnly, Text: "Screen only", Checked: !a.Controls(typ)})
	}
	if p, _, _ := a.Instance.Panel(a.keyOfType(typ)); p != nil {
		if _, ok := p.(bus.Speaker); ok {
			o.Items = append(o.Items, display.MenuItem{ID: menuSound, Text: "Sound", Checked: a.SoundOn(typ)})
		}
	}
	o.OnItem = func(id int, on bool) {
		switch id {
		case menuScreenOnly:
			a.SetControls(typ, !on)
		case menuSound:
			a.SetSound(typ, on)
		}
	}
	win, err := display.OpenWindow(o)
	if err != nil {
		return err
	}
	if a.wins == nil {
		a.wins = map[string]*display.Window{}
	}
	a.wins[typ] = win
	win.Raise()           // in front of the browser the click came from
	a.saveWindow(typ, at) // wanted from now on, even before a move
	go func() {
		// The panel is looked up each frame, so a panel reloaded under a
		// new key (new nav data) keeps its window. With controls it is
		// shown inside its face; the wrapper keeps the bezel's state (a
		// key held down), so it is made again only for a new panel.
		var shown *face.Panel
		get := func() bus.Panel {
			k := a.keyOfType(typ)
			if k == "" {
				return nil
			}
			p, _, _ := a.Instance.Panel(k)
			if p == nil || !a.Controls(typ) {
				return p
			}
			if shown == nil || shown.Inner() != p {
				f, ok := face.For(typ)
				if !ok {
					return p
				}
				shown = face.New(p, f)
			}
			return shown
		}
		sctx, stopSounds := context.WithCancel(ctx)
		go a.windowSounds(sctx, typ)
		if err := display.Run(ctx, win, get); err != nil {
			a.Opts.Logger.Error("fshub: panel window", "type", typ, "error", err)
		}
		stopSounds()
		win.Close()
		a.winMu.Lock()
		if a.wins[typ] == win {
			delete(a.wins, typ)
		}
		a.winMu.Unlock()
		if win.UserClosed() {
			a.Opts.Store.Set(windowKey(typ), "")
		}
	}()
	return nil
}

// CloseWindow closes a panel type's window and forgets it. The panel keeps
// running.
func (a *App) CloseWindow(typ string) {
	info, err := lookupType(typ)
	if err != nil {
		return
	}
	a.Opts.Store.Set(windowKey(info.Type), "")
	a.winMu.Lock()
	win := a.wins[info.Type]
	delete(a.wins, info.Type)
	a.winMu.Unlock()
	if win != nil {
		win.Close()
	}
}

// windowOpen reports whether a panel type's window is open now.
func (a *App) windowOpen(typ string) bool {
	a.winMu.Lock()
	defer a.winMu.Unlock()
	_, ok := a.wins[typ]
	return ok
}

// saveWindow records where a panel type's window is. The value is never
// "", so a saved window is a wanted window.
func (a *App) saveWindow(typ string, p display.Placement) {
	b, _ := json.Marshal(p)
	a.Opts.Store.Set(windowKey(typ), string(b))
}

// windowSetting serves POST /window?type=<type>&on=1|0.
func (a *App) windowSetting(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	typ := r.FormValue("type")
	if r.FormValue("on") == "1" {
		if err := a.OpenWindow(typ); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
	} else {
		a.CloseWindow(typ)
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// screenOnlySetting serves POST /screenonly?type=<type>[&on=1]: the
// cockpit page's "screen only" tick. An unticked box sends no "on".
func (a *App) screenOnlySetting(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	info, err := lookupType(r.FormValue("type"))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	a.SetControls(info.Type, r.FormValue("on") != "1")
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// windowsFor reports whether a request should open panels in windows:
// windows work here and the request comes from this computer. From another
// device the window would open on this host, not where the person is, so
// the browser stays the way in.
func (a *App) windowsFor(r *http.Request) bool {
	return a.windowsOK() && isLocal(r)
}

// isLocal reports whether a request comes from this computer.
func isLocal(r *http.Request) bool {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return false
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	if ip.IsLoopback() {
		return true
	}
	addrs, _ := net.InterfaceAddrs()
	for _, ad := range addrs {
		if n, ok := ad.(*net.IPNet); ok && n.IP.Equal(ip) {
			return true
		}
	}
	return false
}
