// Package simple builds button-and-annunciator panels (radios, audio, the
// autopilot controller): a list of touch buttons that light up, text read
// from the bus, and named knobs. The same panel runs on a Pi touch screen,
// in a browser, or behind a hardware bezel sending KEY/KNOB commands.
package simple

import (
	"context"
	"image"
	"image/color"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sensor"
)

// Colors.
var (
	Background = color.RGBA{0x14, 0x16, 0x1a, 0xff}
	ButtonOff  = color.RGBA{0x34, 0x38, 0x40, 0xff}
	ButtonOn   = color.RGBA{0x1f, 0x8f, 0x3a, 0xff}
	TextColor  = color.RGBA{0xee, 0xee, 0xee, 0xff}
	Dim        = color.RGBA{0x90, 0x94, 0x9c, 0xff}
	Green      = color.RGBA{0x40, 0xe0, 0x60, 0xff}
	Cyan       = color.RGBA{0x40, 0xd0, 0xe8, 0xff}
	Amber      = color.RGBA{0xf0, 0xb0, 0x30, 0xff}
)

// Button is a touch button; Name is what a KEY command uses.
type Button struct {
	R     image.Rectangle
	Name  string
	Label string
	Lit   func(p *Panel) bool // nil: never lit
	Press func(p *Panel)
}

// Text is a value drawn from the bus; Y is the top of the text.
type Text struct {
	X, Y  int
	Size  int
	Align int // -1 left, 0 centre, 1 right
	Color color.Color
	Get   func(p *Panel) string
}

// Panel is a simple panel.
type Panel struct {
	Desc    bus.Descriptor
	W, H    int
	Buttons []Button
	Texts   []Text
	Knobs   map[string]func(p *Panel, n int)
	// OnRun runs when the panel joins the bus (extra subscriptions).
	OnRun func(ctx context.Context, p *Panel)
	// Ctl makes the panel a unit of the systems it controls (a COM radio,
	// the autopilot's controls; panels/avsys). SetVar and IncVar then go
	// through it. Nil for a panel that only writes simulator variables.
	Ctl *avsys.Controls

	mu   sync.Mutex
	port bus.Port
	ctx  context.Context
}

// Port returns the bus port (nil before Run).
func (p *Panel) Port() bus.Port {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.port
}

// Descriptor implements bus.Panel.
func (p *Panel) Descriptor() bus.Descriptor { return p.Desc }

// Run implements bus.Panel.
func (p *Panel) Run(ctx context.Context, port bus.Port) error {
	p.mu.Lock()
	p.port, p.ctx = port, ctx
	p.mu.Unlock()
	port.Subscribe(p.Desc.Subscribes...)
	navbus.ServeInput(port, p)
	if p.Ctl != nil {
		p.Ctl.Start(ctx, port)
	}
	if p.OnRun != nil {
		p.OnRun(ctx, p)
	}
	<-ctx.Done()
	return nil
}

// Latest returns the newest value of l.
func (p *Panel) Latest(l labels.Label) (bus.Signal, bool) {
	port := p.Port()
	if port == nil {
		return bus.Signal{}, false
	}
	return sensor.Latest(port, l)
}

// Sim sends a command to the sim panel (in the background).
func (p *Panel) Sim(id labels.Cmd, rec []byte) {
	p.mu.Lock()
	port, ctx := p.port, p.ctx
	p.mu.Unlock()
	if port == nil {
		return
	}
	go func() {
		cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		if _, err := port.Command(cctx, bus.ToRole("sim"), id, rec); err != nil {
			slog.Error("panel: simulator command", "panel", p.Desc.Type, "cmd", labels.CmdName(id), "error", err)
		}
	}()
}

// SetVar is SIM_SET of a named sim variable. A variable of a system the
// panel is a unit of (Ctl) changes that system's state instead.
func (p *Panel) SetVar(name string, index uint8, v float32) {
	if p.Ctl != nil {
		p.Ctl.Set(name, int(index), v)
		return
	}
	num, _ := labels.SimVarByName(name)
	p.Sim(labels.CmdSimSet, labels.SimSetCmd{Var: num, Index: index, Value: v}.Append(nil))
}

// IncVar is SIM_INC of a named sim variable: step is a whole number of
// steps. A variable of a system the panel is a unit of (Ctl) changes that
// system's state instead.
func (p *Panel) IncVar(name string, index uint8, step float32) {
	if p.Ctl != nil {
		p.Ctl.Inc(name, int(index), int(step))
		return
	}
	num, _ := labels.SimVarByName(name)
	p.Sim(labels.CmdSimInc, labels.SimSetCmd{Var: num, Index: index, Value: step}.Append(nil))
}

// Draw implements bus.Screen.
func (p *Panel) Draw() image.Image { return p.DrawScaled(1) }

// DrawScaled renders at s device pixels per panel pixel.
func (p *Panel) DrawScaled(s int) image.Image {
	if s < 1 {
		s = 1
	}
	c := gfx.NewScaled(p.W, p.H, s)
	c.Fill(c.Bounds(), Background)
	for _, b := range p.Buttons {
		col := ButtonOff
		if b.Lit != nil && b.Lit(p) {
			col = ButtonOn
		}
		c.FillRound(b.R, 6, col)
		c.TextC(b.R.Min.X+b.R.Dx()/2, b.R.Min.Y+(b.R.Dy()-gfx.LineH(gfx.Label))/2, b.Label, TextColor, gfx.Label)
	}
	for _, t := range p.Texts {
		col := t.Color
		if col == nil {
			col = TextColor
		}
		s := t.Get(p)
		switch t.Align {
		case -1:
			c.Text(t.X, t.Y, s, col, t.Size)
		case 1:
			c.TextR(t.X, t.Y, s, col, t.Size)
		default:
			c.TextC(t.X, t.Y, s, col, t.Size)
		}
	}
	return c.Img
}

// Touch implements bus.Input.
func (p *Panel) Touch(x, y int) {
	for _, b := range p.Buttons {
		if image.Pt(x, y).In(b.R) && b.Press != nil {
			b.Press(p)
			return
		}
	}
}

// Drag implements bus.Input.
func (p *Panel) Drag(x, y, dx, dy int) {}

// Key implements bus.Input: a button by name.
func (p *Panel) Key(name string, hold bool) {
	for _, b := range p.Buttons {
		if strings.EqualFold(b.Name, name) && b.Press != nil {
			b.Press(p)
			return
		}
	}
}

// Knob implements bus.Input.
func (p *Panel) Knob(name string, n int) {
	if f := p.Knobs[name]; f != nil {
		f(p, n)
	}
}

// Grid returns button rectangles laid out in rows and columns inside r.
func Grid(r image.Rectangle, cols, rows, gap int) []image.Rectangle {
	w := (r.Dx() - gap*(cols-1)) / cols
	h := (r.Dy() - gap*(rows-1)) / rows
	var out []image.Rectangle
	for j := 0; j < rows; j++ {
		for i := 0; i < cols; i++ {
			x, y := r.Min.X+i*(w+gap), r.Min.Y+j*(h+gap)
			out = append(out, image.Rect(x, y, x+w, y+h))
		}
	}
	return out
}
