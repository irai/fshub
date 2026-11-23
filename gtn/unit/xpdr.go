package unit

import (
	"image"

	"github.com/irai/fshub/gns/gfx"
)

// ---- transponder (CRG "Transponder Control") ----

// XPDR modes shown in the XPDR window, and the names on the mode list.
var xpdrModes = []string{"STBY", "ON", "ALT"}
var xpdrModeNames = []string{"Standby", "On", "Altitude Reporting"}

// XPDRControl sends transponder changes to the simulator. Any field may be
// nil. code is four octal digits, mode one of STBY, ON or ALT.
type XPDRControl struct {
	Code  func(code string)
	Mode  func(mode string)
	Ident func()
}

// SetXPDRControl connects the XPDR page to the simulator.
func (u *Unit) SetXPDRControl(x XPDRControl) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.xpdrCtl = x
}

// later queues a simulator call to run after the unit's lock is released.
func (u *Unit) later(f func()) { u.pending = append(u.pending, f) }

func (u *Unit) setXPDRCode(code string) {
	u.xpdrCode = code
	if f := u.xpdrCtl.Code; f != nil {
		u.later(func() { f(code) })
	}
}

func (u *Unit) setXPDRMode(mode string) {
	u.xpdrMode = mode
	if f := u.xpdrCtl.Mode; f != nil {
		u.later(func() { f(mode) })
	}
}

// xpdrPage: the code with Backspace, octal keys 0-7, VFR (1200), Mode, and
// in the right column IDENT and Enter (trainer; hint "XPDR Code / Psh
// Enter"). The code is sent on Enter, VFR and Mode act at once.
type xpdrPage struct {
	digits []byte
	typed  bool
}

func (p *xpdrPage) title() string { return "XPDR" }

func (p *xpdrPage) keys(u *Unit) frameKeys {
	identOK := u.xpdrMode == "ON" || u.xpdrMode == "ALT"
	return frameKeys{
		right: []*softKey{{label: "Enter", disabled: len(p.digits) != 4, fn: func() { p.enter(u) }}},
		hint:  "XPDR Code / Psh Enter",
		xpdr: &softKey{label: "IDENT", disabled: !identOK, fn: func() {
			if f := u.xpdrCtl.Ident; f != nil {
				u.later(f)
			}
		}},
	}
}

func (p *xpdrPage) enter(u *Unit) {
	if len(p.digits) != 4 {
		return
	}
	u.setXPDRCode(string(p.digits))
	u.back()
}

func (p *xpdrPage) push(u *Unit) { p.enter(u) }

func (p *xpdrPage) shown(u *Unit) string {
	if p.typed {
		return string(p.digits)
	}
	return u.xpdrCode
}

func (p *xpdrPage) key(d byte) {
	if !p.typed {
		p.digits, p.typed = nil, true
	}
	if len(p.digits) < 4 {
		p.digits = append(p.digits, d)
	}
}

// knob: the small knob steps the last digit typed (or adds one), the large
// knob removes one.
func (p *xpdrPage) knob(u *Unit, k Knob, n int) {
	if !p.typed {
		p.digits, p.typed = []byte(u.xpdrCode), true
	}
	if k == Large {
		if n < 0 && len(p.digits) > 0 {
			p.digits = p.digits[:len(p.digits)-1]
		} else if n > 0 && len(p.digits) < 4 {
			p.digits = append(p.digits, '0')
		}
		return
	}
	if len(p.digits) == 0 {
		p.digits = []byte{'0'}
	}
	i := len(p.digits) - 1
	d := int(p.digits[i]-'0') + n
	p.digits[i] = byte('0' + ((d%8)+8)%8)
}

// geometry (trainer, scaled)
var (
	xpCode = image.Rect(209, 16, 336, 62)
	xpBksp = image.Rect(357, 8, 466, 72)
	xpX    = [4]int{110, 190, 272, 353}
	xpY    = [2]int{123, 203}
	xpVFR  = image.Rect(404, 88, 472, 153)
	xpMode = image.Rect(404, 168, 472, 232)
)

const xpR = 34

func xpKeyCentre(d byte) image.Point {
	i := int(d - '0')
	return image.Pt(xpX[i%4], xpY[i/4])
}

func (p *xpdrPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	c.Text(r.Min.X+20, xpCode.Min.Y+10, "XPDR", white, gfx.Ident)
	c.FillRound(xpCode, 3, entryBg)
	s := p.shown(u)
	if p.typed {
		for len(s) < 4 {
			s += "_"
		}
	}
	tx := xpCode.Min.X + (xpCode.Dx()-gfx.TextW(s, gfx.Value))/2
	ty := xpCode.Min.Y + (xpCode.Dy()-gfx.LineH(gfx.Value))/2
	if !p.typed {
		// trainer: the current code highlighted until a key is touched
		c.Fill(image.Rect(tx-2, ty+3, tx+gfx.TextW(s, gfx.Value)+2, ty+gfx.LineH(gfx.Value)-2), cyan)
		c.Text(tx, ty, s, black, gfx.Value)
	} else {
		c.Text(tx, ty, s, white, gfx.Value)
	}
	u.drawKey(c, xpBksp, &softKey{label: "Backspace", fn: func() {
		if !p.typed {
			p.digits, p.typed = []byte(u.xpdrCode), true
		}
		if len(p.digits) > 0 {
			p.digits = p.digits[:len(p.digits)-1]
		}
	}})
	for d := byte('0'); d <= '7'; d++ {
		ctr := xpKeyCentre(d)
		kr := image.Rect(ctr.X-xpR, ctr.Y-xpR, ctr.X+xpR, ctr.Y+xpR)
		c.FillRoundGrad(kr, xpR, keyTop, keyBot)
		c.RoundRect(kr, xpR, 1, keyRim)
		c.TextC(ctr.X, ctr.Y-gfx.LineH(gfx.Value)/2, string(d), white, gfx.Value)
		d := d
		u.hit(kr, func() { p.key(d) })
	}
	u.drawKey(c, xpVFR, &softKey{label: "VFR", fn: func() {
		u.setXPDRCode("1200")
		p.digits, p.typed = nil, false
	}})
	mode := u.xpdrMode
	if mode == "" {
		mode = "____"
	}
	u.valueKey(c, xpMode, "Mode", mode, "", true, func() {
		l := &listPage{heading: "Select Transponder Mode", sel: -1}
		for i, name := range xpdrModeNames {
			m := xpdrModes[i]
			l.items = append(l.items, listItem{text: name, fn: func() { u.setXPDRMode(m) }})
			if m == u.xpdrMode {
				l.sel = i
			}
		}
		u.push(l)
	})
}
