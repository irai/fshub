package app

import (
	"context"
	"image"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/display"
	"github.com/irai/fshub/gns/gfx"
)

// ScreenKey is the panel key of the panel a host's own screen started with.
const ScreenKey = "screen"

// keyScreenType is the store key of the panel type this host's own screen
// shows, "" for the system screen.
const keyScreenType = "screen.type"

func (a *App) useFB() bool {
	switch a.Opts.Display {
	case "fb":
		return true
	case "", "auto":
		return display.Available()
	}
	return false
}

// startScreen drives this host's own screen, on a device without a desktop.
// It shows the panel asked for on the command line, else the one shown
// before, else the system screen, where its panels are turned on. It
// returns the other panels still to add.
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
	typ, _ := a.Opts.Store.Get(keyScreenType)
	if len(rest) > 0 {
		typ, rest = rest[0], rest[1:]
	}
	if typ != "" {
		if err := a.startScreenPanel(typ); err != nil {
			dev.Close()
			return nil, err
		}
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

// startScreenPanel turns on the panel this host's screen shows.
func (a *App) startScreenPanel(typ string) error {
	info, err := lookupType(typ)
	if err != nil {
		return err
	}
	if a.keyOfType(info.Type) == "" {
		if _, err := a.AddPanel(info.Type, ScreenKey, nil); err != nil {
			return err
		}
	}
	a.Opts.Store.Set(enabledKey(info.Type), "1")
	a.Opts.Store.Set(keyScreenType, info.Type)
	return nil
}

// showOnScreen shows a panel that is on, on this host's own screen.
func (a *App) showOnScreen(typ string) {
	if name, _ := a.Opts.Store.Get(keyMirror); name != "" {
		a.setMirror("")
	}
	a.Opts.Store.Set(keyScreenType, typ)
	a.setHome(false)
}

func (a *App) setHome(on bool) {
	a.sys.mu.Lock()
	a.sys.home = on
	a.sys.mu.Unlock()
}

// screenShown is what this host's own screen shows: the mirror of another
// host's panel, else the panel chosen for it, else the system screen. The
// system screen also comes when someone holds the top left corner.
func (a *App) screenShown() bus.Panel {
	a.sys.mu.Lock()
	home := a.sys.home
	a.sys.mu.Unlock()
	if home {
		return a.systemScreen()
	}
	a.mirrorMu.Lock()
	m := a.mirror
	a.mirrorMu.Unlock()
	if m != nil {
		return a.withCorner(m)
	}
	if typ, _ := a.Opts.Store.Get(keyScreenType); typ != "" {
		if k := a.keyOfType(typ); k != "" {
			if p, _, ok := a.Instance.Panel(k); ok {
				return a.withCorner(a.asSeen(k, p))
			}
		}
	}
	return a.systemScreen()
}

// cornerHold is how long the top left corner of a host's own screen is held
// to go from its panel to the system screen. A panel there fills the
// screen, so there is nowhere for a button. Tests shorten it.
var cornerHold = 3 * time.Second

// corner is a panel on a host's own screen, with the hold in its corner.
// Everything else is the panel's.
type corner struct {
	bus.Panel
	home func()

	mu    sync.Mutex
	size  image.Point
	timer *time.Timer
}

// cornerScaled is corner for a panel that draws at a scale.
type cornerScaled struct{ *corner }

// cornerCache keeps the wrapper of the panel on the screen, so a touch that
// began on it ends on it.
type cornerCache struct {
	mu    sync.Mutex
	inner bus.Panel
	c     bus.Panel
}

// withCorner wraps a panel, the same way each time for the same panel.
func (a *App) withCorner(p bus.Panel) bus.Panel {
	cc := &a.corner
	cc.mu.Lock()
	defer cc.mu.Unlock()
	if cc.inner == p {
		return cc.c
	}
	c := &corner{Panel: p, home: func() { a.setHome(true) }}
	cc.inner, cc.c = p, c
	if _, ok := p.(display.ScaledScreen); ok {
		cc.c = cornerScaled{c}
	}
	return cc.c
}

// Draw implements bus.Screen.
func (c *corner) Draw() image.Image {
	scr, ok := c.Panel.(bus.Screen)
	if !ok {
		return nil
	}
	img := scr.Draw()
	c.mu.Lock()
	c.size = img.Bounds().Size()
	c.mu.Unlock()
	return img
}

// DrawScaled implements display.ScaledScreen.
func (c cornerScaled) DrawScaled(s int) image.Image {
	return c.Panel.(display.ScaledScreen).DrawScaled(s)
}

// Recycle implements gfx.Recycler.
func (c *corner) Recycle(img image.Image) {
	if r, ok := c.Panel.(gfx.Recycler); ok {
		r.Recycle(img)
	}
}

func (c *corner) stop() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.timer != nil {
		c.timer.Stop()
		c.timer = nil
	}
}

// inCorner reports whether a touch is in the top left corner. The panel's
// size is known once it has been drawn.
func (c *corner) inCorner(x, y int) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return x < c.size.X/8 && y < c.size.Y/8
}

// Touch implements bus.Input.
func (c *corner) Touch(x, y int) {
	c.stop()
	if c.inCorner(x, y) {
		c.mu.Lock()
		c.timer = time.AfterFunc(cornerHold, c.home)
		c.mu.Unlock()
	}
	if in, ok := c.Panel.(bus.Input); ok {
		in.Touch(x, y)
	}
}

// Drag implements bus.Input.
func (c *corner) Drag(x, y, dx, dy int) {
	if !c.inCorner(x, y) {
		c.stop()
	}
	if in, ok := c.Panel.(bus.Input); ok {
		in.Drag(x, y, dx, dy)
	}
}

// Release implements display.Releaser.
func (c *corner) Release(x, y int) {
	c.stop()
	if r, ok := c.Panel.(display.Releaser); ok {
		r.Release(x, y)
	}
}

// Key implements bus.Input.
func (c *corner) Key(name string, hold bool) {
	if in, ok := c.Panel.(bus.Input); ok {
		in.Key(name, hold)
	}
}

// Knob implements bus.Input.
func (c *corner) Knob(name string, n int) {
	if in, ok := c.Panel.(bus.Input); ok {
		in.Knob(name, n)
	}
}
