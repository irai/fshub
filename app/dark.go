package app

import (
	"context"
	"image"
	"sync"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/gns/gfx"
)

// darkPanel stands in for a panel that has failed (FAIL on the whole
// panel): a dark screen of the same size, whose keys and knobs do nothing.
// The panel itself keeps running, so it is back at once when restored.
type darkPanel struct {
	p   bus.Panel
	img *image.RGBA
}

func (d *darkPanel) Descriptor() bus.Descriptor                { return d.p.Descriptor() }
func (d *darkPanel) Run(ctx context.Context, _ bus.Port) error { <-ctx.Done(); return nil }
func (d *darkPanel) Draw() image.Image                         { return d.img }

// darks keeps the stand-in of each failed panel, so a view of it keeps its
// state.
type darks struct {
	mu sync.Mutex
	m  map[string]*darkPanel
}

// asSeen is the panel under key as people see it: itself, or dark while it
// has failed.
func (a *App) asSeen(key string, p bus.Panel) bus.Panel {
	scr, ok := p.(bus.Screen)
	if !ok || !a.Instance.PanelFailed(key) {
		return p
	}
	a.dark.mu.Lock()
	defer a.dark.mu.Unlock()
	if d := a.dark.m[key]; d != nil && d.p == p {
		return d
	}
	b := scr.Draw().Bounds()
	if a.dark.m == nil {
		a.dark.m = map[string]*darkPanel{}
	}
	d := &darkPanel{p: p, img: gfx.New(b.Dx(), b.Dy()).Img}
	a.dark.m[key] = d
	return d
}
