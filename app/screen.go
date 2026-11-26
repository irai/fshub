package app

import (
	"context"

	"github.com/irai/fshub/display"
	"github.com/irai/fshub/panels"
)

// ScreenKey is the panel key of the panel shown on this host's own screen.
const ScreenKey = "screen"

func (a *App) useFB() bool {
	switch a.Opts.Display {
	case "fb":
		return true
	case "", "auto":
		return display.Available()
	}
	return false
}

// startScreen shows a panel on this host's framebuffer: the one asked for
// on the command line, else the one chosen before, else the first-boot
// picker. It returns the other panels still to add.
func (a *App) startScreen(ctx context.Context) ([]string, error) {
	dev, err := display.OpenFramebuffer(a.Opts.FB, a.Opts.Touch)
	if err != nil {
		if a.Opts.Display == "fb" {
			return nil, err
		}
		a.Opts.Logger.Info("fshub: no screen to drive; panels are in the browser", "reason", err)
		return a.Opts.Panels, nil
	}
	rest := a.Opts.Panels
	typ, _ := a.Opts.Store.Get("screen.type")
	if len(rest) > 0 {
		typ, rest = rest[0], rest[1:]
	}
	if _, _, ok := a.Instance.Panel(ScreenKey); !ok {
		if typ == "" {
			var choices []display.Choice
			for _, i := range panels.List() {
				if i.Screen && i.User {
					choices = append(choices, display.Choice{Type: i.Type, Title: i.Title})
				}
			}
			a.Opts.Logger.Info("fshub: first start on this screen: pick a panel on the touch screen")
			if typ, err = display.Pick(ctx, dev, choices); err != nil {
				dev.Close()
				return nil, err
			}
		}
		if _, err := a.AddPanel(typ, ScreenKey, nil); err != nil {
			dev.Close()
			return nil, err
		}
		a.Opts.Store.Set("screen.type", typ)
	}
	a.hasScreen = true
	if name, _ := a.Opts.Store.Get(keyMirror); name != "" {
		a.setMirror(name) // it mirrored another host's panel before
	}
	go func() {
		defer dev.Close()
		display.Run(ctx, dev, a.screenShown)
	}()
	return rest, nil
}
