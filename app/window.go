package app

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/display"
	"github.com/irai/fshub/panels"
)

// Panels in desktop windows (Windows): a panel's screen drawn straight
// into its own window, without a browser. A window is opened from the
// cockpit page. Which windows are open, and where, is saved per panel
// type, so they come back where they were at the next start with no flag.
// A window the user closes stays closed. When Run ends, display.Run
// returns and each window closes but stays wanted.

// windowKey is the store key of a panel type's window: its placement as
// JSON while the window is wanted, "" when not.
func windowKey(typ string) string { return "window." + typ }

// WindowWanted reports whether a panel type is shown in a window here.
func (a *App) WindowWanted(typ string) bool {
	v, _ := a.Opts.Store.Get(windowKey(typ))
	return v != ""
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
	key, err := a.OpenPanel(info.Type)
	if err != nil {
		return err
	}
	a.winMu.Lock()
	defer a.winMu.Unlock()
	if w, open := a.wins[info.Type]; open {
		w.Raise() // opened again: show the one there is
		return nil
	}
	var at display.Placement
	if v, _ := a.Opts.Store.Get(windowKey(info.Type)); v != "" {
		json.Unmarshal([]byte(v), &at) // a bad value just means default placement
	}
	o := display.WindowOptions{
		Title: info.Title + " - fshub",
		At:    at,
		OnPlace: func(p display.Placement) {
			a.saveWindow(info.Type, p)
		},
	}
	if p, ok := a.screenPanel(key); ok {
		// the panel's own screen size, so it opens at 100%
		b := p.(bus.Screen).Draw().Bounds()
		o.W, o.H = b.Dx(), b.Dy()
	}
	win, err := display.OpenWindow(o)
	if err != nil {
		return err
	}
	if a.wins == nil {
		a.wins = map[string]*display.Window{}
	}
	a.wins[info.Type] = win
	win.Raise()                 // in front of the browser the click came from
	a.saveWindow(info.Type, at) // wanted from now on, even before a move
	go func() {
		// the panel is looked up each frame, so a panel reloaded under a
		// new key (new nav data) keeps its window
		get := func() bus.Panel {
			if k := a.keyOfType(info.Type); k != "" {
				p, _, _ := a.Instance.Panel(k)
				return p
			}
			return nil
		}
		if err := display.Run(ctx, win, get); err != nil {
			a.Opts.Logger.Error("fshub: panel window", "type", info.Type, "error", err)
		}
		win.Close()
		a.winMu.Lock()
		if a.wins[info.Type] == win {
			delete(a.wins, info.Type)
		}
		a.winMu.Unlock()
		if win.UserClosed() {
			a.Opts.Store.Set(windowKey(info.Type), "")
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
