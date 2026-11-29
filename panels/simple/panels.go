package simple

import (
	"image"
	"strconv"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/avsys"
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

// khzText writes a frequency in kHz as MHz with the given decimals
// ("118.100", "110.30"), empty when not known.
func khzText(khz, decimals int) string {
	if khz <= 0 {
		return ""
	}
	return strconv.FormatFloat(float64(khz)/1000, 'f', decimals, 64)
}

// comIndex is the COM system the radio panel is a unit of (1 unless the
// cockpit profile sets another).
func comIndex(p *Panel) int { return max(1, p.Ctl.System(avsys.COM)) }

// navIndex is the NAV system the radio panel is a unit of.
func navIndex(p *Panel) int { return max(1, p.Ctl.System(avsys.NAV)) }

// navFreqs returns the radio's NAV frequencies, as comFreqs does for COM.
func navFreqs(p *Panel) (active, standby string) {
	if r, ok := p.Ctl.Nav(); ok && r.Active != 0 {
		return khzText(r.Active, 2), khzText(r.Standby, 2)
	}
	r := comNav(p)
	if navIndex(p) == 2 {
		return r.Nav2A, r.Nav2S
	}
	return r.Nav1A, r.Nav1S
}

// comFreqs returns the radio's COM frequencies: its COM system's state,
// which every unit of the system shows, else the simulator's read-back.
func comFreqs(p *Panel) (active, standby string) {
	if r, ok := p.Ctl.Com(); ok && r.Active != 0 {
		return khzText(r.Active, 3), khzText(r.Standby, 3)
	}
	r := comNav(p)
	if comIndex(p) == 2 {
		return r.Com2A, r.Com2S
	}
	return r.Com1A, r.Com1S
}

// NewRadio is a COM and NAV radio: frequencies, swap buttons, and
// whole/fraction knobs for the standby frequency ("ComWhole", "ComFract",
// "NavWhole", "NavFract"). It is a unit of a COM system and of a NAV system
// (panels/avsys): COM 1 and NAV 1 unless the cockpit profile sets others. A
// second radio panel on the same system shows the same frequencies, and
// tuning either tunes both.
func NewRadio() *Panel {
	d := bus.NewDescriptor("fshub.radio", bus.KindSoftware)
	d.Impl = "fshub radio"
	d.Roles = []string{"radio"}
	d.Subscribes = []labels.Label{labels.ComNav}
	d.Accepts = []labels.Cmd{labels.CmdKey, labels.CmdKnob, labels.CmdTouch}
	ctl := avsys.NewControls("radio", avsys.COM, avsys.NAV)
	ctl.Describe(&d)
	g := Grid(image.Rect(380, 20, 460, 220), 1, 2, 20)
	p := &Panel{Desc: d, W: 480, H: 240, Ctl: ctl}
	p.Buttons = []Button{
		{R: g[0], Name: "COMSWAP", Label: "<->", Press: func(p *Panel) { p.SetVar("COM_RADIO_STANDBY_SWAP", uint8(comIndex(p)), 1) }},
		{R: g[1], Name: "NAVSWAP", Label: "<->", Press: func(p *Panel) { p.SetVar("NAV_RADIO_STANDBY_SWAP", uint8(navIndex(p)), 1) }},
	}
	p.Texts = []Text{
		{X: 20, Y: 18, Size: gfx.Label, Align: -1, Color: Dim, Get: func(p *Panel) string { return "COM" + strconv.Itoa(comIndex(p)) }},
		{X: 20, Y: 48, Size: gfx.Value, Align: -1, Color: Green, Get: func(p *Panel) string { a, _ := comFreqs(p); return dash(a) }},
		{X: 360, Y: 48, Size: gfx.Value, Align: 1, Color: Cyan, Get: func(p *Panel) string { _, s := comFreqs(p); return dash(s) }},
		{X: 20, Y: 128, Size: gfx.Label, Align: -1, Color: Dim, Get: func(p *Panel) string { return "NAV" + strconv.Itoa(navIndex(p)) }},
		{X: 20, Y: 158, Size: gfx.Value, Align: -1, Color: Green, Get: func(p *Panel) string { a, _ := navFreqs(p); return dash(a) }},
		{X: 360, Y: 158, Size: gfx.Value, Align: 1, Color: Cyan, Get: func(p *Panel) string { _, s := navFreqs(p); return dash(s) }},
	}
	// one SIM_INC of n steps: the sim panel sends one event per step
	step := func(name string, index func(*Panel) int) func(p *Panel, n int) {
		return func(p *Panel, n int) { p.IncVar(name, uint8(index(p)), float32(n)) }
	}
	p.Knobs = map[string]func(*Panel, int){
		"ComWhole": step("COM_RADIO_FREQ_WHOLE", comIndex), "ComFract": step("COM_RADIO_FREQ_FRACT", comIndex),
		"NavWhole": step("NAV_RADIO_FREQ_WHOLE", navIndex), "NavFract": step("NAV_RADIO_FREQ_FRACT", navIndex),
	}
	return p
}

// apCtl is what the autopilot controller shows: the state of the autopilot
// controls of its AP system, which every unit of them shows, else the
// simulator's read-back.
func apCtl(p *Panel) avsys.APCtl {
	if c, ok := p.Ctl.APC(); ok {
		return c
	}
	a := ap(p)
	return avsys.APCtl{Modes: avsys.APStateModes(a), Heading: int(a.HeadingLock), Altitude: int(a.AltitudeTarget), VS: int(a.VerticalHoldLock)}
}

// NewAP is an autopilot controller: lit mode buttons, and "HDG", "ALT" and
// "VS" knobs. It is a unit of the controls of an AP system (panels/avsys;
// AP 1 unless the cockpit profile sets another): a second controller shows
// the same modes and references, and a key on either reaches the autopilot
// once. The autopilot is the flight control system on that AP system (a
// GFC 600) when there is one, else the aircraft's own.
func NewAP() *Panel {
	d := bus.NewDescriptor("fshub.ap", bus.KindSoftware)
	d.Impl = "fshub autopilot controller"
	d.Subscribes = []labels.Label{labels.APState, labels.AFCSState}
	d.Accepts = []labels.Cmd{labels.CmdKey, labels.CmdKnob, labels.CmdTouch}
	ctl := avsys.NewControls("ap", avsys.APC)
	ctl.Describe(&d)
	g := Grid(image.Rect(10, 70, 590, 190), 7, 1, 8)
	modes := []struct {
		name, v string
		bit     uint16
	}{
		{"AP", "AP_MASTER", labels.APModeMaster},
		{"HDG", "AP_HEADING_HOLD", labels.APModeHDG},
		{"NAV", "AP_NAV_HOLD", labels.APModeNAV},
		{"APR", "AP_APPROACH_HOLD", labels.APModeAPR},
		{"ALT", "AP_ALTITUDE_HOLD", labels.APModeALT},
		{"VS", "AP_VERTICAL_SPEED_HOLD", labels.APModeVS},
		{"FLC", "AP_FLC_HOLD", labels.APModeFLC},
	}
	p := &Panel{Desc: d, W: 600, H: 200, Ctl: ctl}
	for i, m := range modes {
		p.Buttons = append(p.Buttons, Button{R: g[i], Name: m.name, Label: m.name,
			Lit: func(p *Panel) bool { return apCtl(p).Modes&m.bit != 0 },
			// a key press: on if the mode is off, off if it is on
			Press: func(p *Panel) {
				v := float32(1)
				if apCtl(p).Modes&m.bit != 0 {
					v = 0
				}
				p.SetVar(m.v, 0, v)
			}})
	}
	p.Texts = []Text{
		{X: 100, Y: 14, Size: gfx.Value, Color: Cyan, Get: func(p *Panel) string { return "HDG " + pad3(apCtl(p).Heading) }},
		{X: 300, Y: 14, Size: gfx.Value, Color: Cyan, Get: func(p *Panel) string { return "ALT " + strconv.Itoa(apCtl(p).Altitude) }},
		{X: 500, Y: 14, Size: gfx.Value, Color: Cyan, Get: func(p *Panel) string { return "VS " + strconv.Itoa(apCtl(p).VS) }},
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
