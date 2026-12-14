package simple

import (
	"image"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels"
)

// The generic COM/NAV radio (fshub.radio) and autopilot controller
// (fshub.ap) were removed: fshub trains real pilots, so those functions
// come from the panels that model real units (GTN, GNC, GNS for COM and
// NAV; GFC 600 and GDU 1210 for the autopilot). Their type codes stay in
// the labels registry, which is append-only, and a hardware Pico may still
// describe itself as fshub.radio. The audio panel stays until there is a
// real audio panel to replace it.

func init() {
	panels.Register(panels.Info{Type: "fshub.audio", Title: "Audio panel", Group: panels.GroupRadios, Screen: true, User: true,
		New: func(panels.Config) (bus.Panel, error) { return NewAudio(), nil }})
}

func comNav(p *Panel) labels.ComNavRec {
	if s, ok := p.Latest(labels.ComNav); ok {
		return labels.DecodeComNav(s.Rec)
	}
	return labels.ComNavRec{}
}

// NewAudio is a minimal audio panel: COM1/COM2 transmit selection (the
// simulator's active COM toggle) with the selected radio lit.
func NewAudio() *Panel {
	d := bus.NewDescriptor("fshub.audio", bus.KindSoftware)
	d.Impl = "fshub audio panel"
	d.Roles = []string{"audio"}
	d.Subscribes = []labels.Label{labels.ComNav}
	d.Accepts = []labels.Cmd{labels.CmdKey, labels.CmdTouch}
	g := Grid(image.Rect(20, 60, 380, 140), 2, 1, 20)
	sel := func(name string) func(*Panel) bool {
		return func(p *Panel) bool { return comNav(p).ComName == name }
	}
	toggle := func(want string) func(*Panel) {
		return func(p *Panel) {
			if comNav(p).ComName != want {
				p.SetVar("COM_RADIO_ACTIVE_TOGGLE", 0, 1)
			}
		}
	}
	p := &Panel{Desc: d, W: 400, H: 160}
	p.Buttons = []Button{
		{R: g[0], Name: "COM1", Label: "COM1 MIC", Lit: sel("COM1"), Press: toggle("COM1")},
		{R: g[1], Name: "COM2", Label: "COM2 MIC", Lit: sel("COM2"), Press: toggle("COM2")},
	}
	p.Texts = []Text{{X: 200, Y: 18, Size: gfx.Label, Color: Dim, Get: func(*Panel) string { return "AUDIO" }}}
	return p
}
