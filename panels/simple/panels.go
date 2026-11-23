package simple

import (
	"image"
	"strconv"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels"
)

func init() {
	panels.Register(panels.Info{Type: "fshub.radio", Title: "COM/NAV radio", Screen: true, User: true,
		New: func(panels.Config) (bus.Panel, error) { return NewRadio(), nil }})
	panels.Register(panels.Info{Type: "fshub.ap", Title: "Autopilot controller", Screen: true, User: true,
		New: func(panels.Config) (bus.Panel, error) { return NewAP(), nil }})
	panels.Register(panels.Info{Type: "fshub.audio", Title: "Audio panel", Screen: true, User: true,
		New: func(panels.Config) (bus.Panel, error) { return NewAudio(), nil }})
}

func comNav(p *Panel) labels.ComNavRec {
	if s, ok := p.Latest(labels.ComNav); ok {
		return labels.DecodeComNav(s.Rec)
	}
	return labels.ComNavRec{}
}

func ap(p *Panel) labels.APStateRec {
	if s, ok := p.Latest(labels.APState); ok {
		return labels.DecodeAPState(s.Rec)
	}
	return labels.APStateRec{}
}

func dash(s string) string {
	if s == "" {
		return "---.---"
	}
	return s
}

// NewRadio is a COM1/NAV1 radio: frequencies from the sim, swap buttons,
// and whole/fraction knobs for the standby frequency ("ComWhole",
// "ComFract", "NavWhole", "NavFract").
func NewRadio() *Panel {
	d := bus.NewDescriptor("fshub.radio", bus.KindSoftware)
	d.Impl = "fshub radio"
	d.Roles = []string{"radio"}
	d.Subscribes = []labels.Label{labels.ComNav}
	d.Accepts = []labels.Cmd{labels.CmdKey, labels.CmdKnob, labels.CmdTouch}
	g := Grid(image.Rect(380, 20, 460, 220), 1, 2, 20)
	p := &Panel{Desc: d, W: 480, H: 240}
	p.Buttons = []Button{
		{R: g[0], Name: "COMSWAP", Label: "<->", Press: func(p *Panel) { p.SetVar("COM_RADIO_STANDBY_SWAP", 1, 1) }},
		{R: g[1], Name: "NAVSWAP", Label: "<->", Press: func(p *Panel) { p.SetVar("NAV_RADIO_STANDBY_SWAP", 1, 1) }},
	}
	p.Texts = []Text{
		{X: 20, Y: 18, Size: gfx.Label, Align: -1, Color: Dim, Get: func(*Panel) string { return "COM1" }},
		{X: 20, Y: 48, Size: gfx.Value, Align: -1, Color: Green, Get: func(p *Panel) string { return dash(comNav(p).Com1A) }},
		{X: 360, Y: 48, Size: gfx.Value, Align: 1, Color: Cyan, Get: func(p *Panel) string { return dash(comNav(p).Com1S) }},
		{X: 20, Y: 128, Size: gfx.Label, Align: -1, Color: Dim, Get: func(*Panel) string { return "NAV1" }},
		{X: 20, Y: 158, Size: gfx.Value, Align: -1, Color: Green, Get: func(p *Panel) string { return dash(comNav(p).Nav1A) }},
		{X: 360, Y: 158, Size: gfx.Value, Align: 1, Color: Cyan, Get: func(p *Panel) string { return dash(comNav(p).Nav1S) }},
	}
	step := func(name string) func(p *Panel, n int) {
		return func(p *Panel, n int) {
			s := float32(1)
			if n < 0 {
				s, n = -1, -n
			}
			for i := 0; i < n; i++ {
				p.IncVar(name, 1, s)
			}
		}
	}
	p.Knobs = map[string]func(*Panel, int){
		"ComWhole": step("COM_RADIO_FREQ_WHOLE"), "ComFract": step("COM_RADIO_FREQ_FRACT"),
		"NavWhole": step("NAV_RADIO_FREQ_WHOLE"), "NavFract": step("NAV_RADIO_FREQ_FRACT"),
	}
	return p
}

// NewAP is an autopilot controller: mode buttons lit from AP_STATE, and
// "HDG", "ALT" and "VS" knobs.
func NewAP() *Panel {
	d := bus.NewDescriptor("fshub.ap", bus.KindSoftware)
	d.Impl = "fshub autopilot controller"
	d.Roles = []string{"ap-controller"}
	d.Subscribes = []labels.Label{labels.APState}
	d.Accepts = []labels.Cmd{labels.CmdKey, labels.CmdKnob, labels.CmdTouch}
	g := Grid(image.Rect(10, 70, 590, 190), 7, 1, 8)
	toggle := func(v string, on func(labels.APStateRec) bool) func(*Panel) {
		return func(p *Panel) {
			val := float32(1)
			if on(ap(p)) {
				val = 0
			}
			p.SetVar(v, 0, val)
		}
	}
	lit := func(on func(labels.APStateRec) bool) func(*Panel) bool {
		return func(p *Panel) bool { return on(ap(p)) }
	}
	modes := []struct {
		name, v string
		on      func(labels.APStateRec) bool
	}{
		{"AP", "AP_MASTER", func(a labels.APStateRec) bool { return a.Master }},
		{"HDG", "AP_HEADING_HOLD", func(a labels.APStateRec) bool { return a.HeadingHold }},
		{"NAV", "AP_NAV_HOLD", func(a labels.APStateRec) bool { return a.NavHold }},
		{"APR", "AP_APPROACH_HOLD", func(a labels.APStateRec) bool { return a.ApproachHold }},
		{"ALT", "AP_ALTITUDE_HOLD", func(a labels.APStateRec) bool { return a.AltitudeHold }},
		{"VS", "AP_VERTICAL_SPEED_HOLD", func(a labels.APStateRec) bool { return a.VsHold }},
		{"FLC", "AP_FLC_HOLD", func(a labels.APStateRec) bool { return a.FLC }},
	}
	p := &Panel{Desc: d, W: 600, H: 200}
	for i, m := range modes {
		p.Buttons = append(p.Buttons, Button{R: g[i], Name: m.name, Label: m.name, Lit: lit(m.on), Press: toggle(m.v, m.on)})
	}
	p.Texts = []Text{
		{X: 100, Y: 14, Size: gfx.Value, Color: Cyan, Get: func(p *Panel) string { return "HDG " + pad3(int(ap(p).HeadingLock)) }},
		{X: 300, Y: 14, Size: gfx.Value, Color: Cyan, Get: func(p *Panel) string { return "ALT " + strconv.Itoa(int(ap(p).AltitudeTarget)) }},
		{X: 500, Y: 14, Size: gfx.Value, Color: Cyan, Get: func(p *Panel) string { return "VS " + strconv.Itoa(int(ap(p).VerticalHoldLock)) }},
	}
	inc := func(v string) func(*Panel, int) {
		return func(p *Panel, n int) { p.IncVar(v, 0, float32(n)) }
	}
	p.Knobs = map[string]func(*Panel, int){"HDG": inc("HEADING_BUG"), "ALT": inc("AP_ALTITUDE"), "VS": inc("AP_VERTICAL_SPEED")}
	return p
}

func pad3(v int) string {
	s := strconv.Itoa(((v % 360) + 360) % 360)
	for len(s) < 3 {
		s = "0" + s
	}
	return s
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
