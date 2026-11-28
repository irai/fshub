package gfc600

import (
	"image"
	"image/color"
	"strconv"
	"strings"
	"time"

	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/gfx"
)

// The screen is the whole mode controller face: our own simple layout in
// the spirit of the GMC 605 (PG 1.4, 1.5): AP, FD and YD keys with their
// lights on the left, the display with the lateral modes, the vertical
// modes and reference, and the messages, the mode keys below it, LVL, and
// the NOSE UP/DN wheel on the right. AP DISC and CWS are yoke controls on
// the real aircraft; they are on the screen so a desk setup has them.
// Nothing is copied from Garmin artwork (gns/README.md).

// Screen size in panel pixels.
const (
	W = 800
	H = 220
)

var (
	bezel    = color.RGBA{0x2a, 0x2c, 0x30, 0xff}
	keyFace  = color.RGBA{0x40, 0x43, 0x48, 0xff}
	keyText  = color.RGBA{0xe8, 0xe8, 0xe8, 0xff}
	yokeKey  = color.RGBA{0x30, 0x32, 0x36, 0xff}
	lvlFace  = color.RGBA{0x1e, 0x5a, 0xb4, 0xff}
	lcdBack  = color.RGBA{0x08, 0x0a, 0x0c, 0xff}
	lcdText  = color.RGBA{0xf2, 0xf2, 0xf2, 0xff}
	lcdDim   = color.RGBA{0xa8, 0xa8, 0xa8, 0xff}
	ledOff   = color.RGBA{0x20, 0x20, 0x20, 0xff}
	ledGreen = color.RGBA{0x30, 0xe0, 0x50, 0xff}
	ledAmber = color.RGBA{0xf0, 0xc0, 0x20, 0xff}
	ledRed   = color.RGBA{0xf0, 0x30, 0x30, 0xff}
	wheelCol = color.RGBA{0x1c, 0x1d, 0x20, 0xff}
	ridge    = color.RGBA{0x50, 0x52, 0x58, 0xff}
)

type key struct {
	name, label string
	r           image.Rectangle
}

var (
	lcd      = image.Rect(100, 10, 600, 122)
	wheelBox = image.Rect(706, 10, 790, 210)
	keys     = func() []key {
		ks := []key{
			{"AP", "AP", image.Rect(10, 10, 90, 70)},
			{"FD", "FD", image.Rect(10, 80, 90, 140)},
			{"YD", "YD", image.Rect(10, 150, 90, 210)},
			{"DISC", "AP DISC", image.Rect(610, 10, 696, 62)},
			{"CWS", "CWS", image.Rect(610, 70, 696, 122)},
			{"LVL", "LVL", image.Rect(610, 134, 696, 210)},
		}
		names := []string{"HDG", "NAV", "APR", "BC", "VNV", "ALT", "VS", "IAS"}
		w := (lcd.Dx() - 6*(len(names)-1)) / len(names)
		for i, n := range names {
			x := lcd.Min.X + i*(w+6)
			ks = append(ks, key{n, n, image.Rect(x, 134, x+w, 210)})
		}
		return ks
	}()
)

// keyAt returns the key at a point: a key name, "UP" or "DN" on the
// wheel, or "".
func keyAt(x, y int) string {
	pt := image.Pt(x, y)
	for _, k := range keys {
		if pt.In(k.r) {
			return k.name
		}
	}
	if pt.In(wheelBox) {
		if y < wheelBox.Min.Y+wheelBox.Dy()/2 {
			return "UP"
		}
		return "DN"
	}
	return ""
}

func inWheel(x, y int) bool { return image.Pt(x, y).In(wheelBox) }

// Draw implements bus.Screen.
func (p *Panel) Draw() image.Image { return p.DrawScaled(1) }

// DrawScaled renders the controller at s device pixels per panel pixel.
func (p *Panel) DrawScaled(s int) image.Image {
	if s < 1 {
		s = 1
	}
	st := p.State()
	blink := time.Now().UnixMilli()/300%2 == 0
	c := gfx.NewScaled(W, H, s)
	c.Fill(c.Bounds(), bezel)
	for _, k := range keys {
		face, txt := keyFace, keyText
		switch k.name {
		case "LVL":
			face = lvlFace
		case "DISC", "CWS":
			face = yokeKey
		}
		c.FillRound(k.r, 6, face)
		ty := k.r.Min.Y + (k.r.Dy()-gfx.LineH(gfx.Label))/2
		cx := k.r.Min.X + k.r.Dx()/2
		if led := ledFor(k.name, st, blink); led != nil {
			c.Disc(k.r.Min.X+14, k.r.Min.Y+k.r.Dy()/2, 6, led)
			cx += 8
		}
		c.TextC(cx, ty, k.label, txt, gfx.Label)
	}
	p.drawLCD(c, st, blink)
	// the wheel: ridges, NOSE UP above, DN below
	c.FillRound(wheelBox, 10, wheelCol)
	for y := wheelBox.Min.Y + 30; y < wheelBox.Max.Y-30; y += 9 {
		c.HLine(wheelBox.Min.X+14, wheelBox.Max.X-14, y, ridge)
	}
	c.TextC(wheelBox.Min.X+wheelBox.Dx()/2, wheelBox.Min.Y+6, "NOSE UP", lcdDim, gfx.Label)
	c.TextC(wheelBox.Min.X+wheelBox.Dx()/2, wheelBox.Max.Y-6-gfx.LineH(gfx.Label), "DN", lcdDim, gfx.Label)
	return c.Img
}

// ledFor is a key's light (PG 1.5): nil for keys without one.
func ledFor(name string, st labels.AFCSStateRec, blink bool) color.Color {
	switch name {
	case "AP":
		switch {
		case st.Alert == "AP" && st.AlertLevel == labels.AlertWarning:
			if blink {
				return ledRed
			}
		case st.Alert == "AP" && st.Flash:
			if blink {
				return ledAmber
			}
		case st.AP && strings.Contains(st.Message, "CWS ON"):
			if blink {
				return ledGreen
			}
		case st.AP && (strings.Contains(st.Message, "ELE TRM")):
			return ledAmber
		case st.AP:
			return ledGreen
		}
		return ledOff
	case "FD":
		if st.FD {
			return ledGreen
		}
		return ledOff
	case "YD":
		if st.YD {
			return ledGreen
		}
		return ledOff
	}
	return nil
}

func (p *Panel) drawLCD(c *gfx.Canvas, st labels.AFCSStateRec, blink bool) {
	c.FillRound(lcd, 4, lcdBack)
	latX, vertX, msgX := lcd.Min.X+12, lcd.Min.X+150, lcd.Min.X+372
	c.VLine(vertX-12, lcd.Min.Y+8, lcd.Max.Y-8, lcdDim)
	c.VLine(msgX-10, lcd.Min.Y+8, lcd.Max.Y-8, lcdDim)
	top, low := lcd.Min.Y+12, lcd.Min.Y+70
	mode := func(x int, text string, flash bool) {
		if text == "" {
			return
		}
		if flash && !blink {
			c.TextInv(x, top, text, lcdText, gfx.Value)
			return
		}
		c.Text(x, top, text, lcdText, gfx.Value)
	}
	if st.FD || st.AP {
		mode(latX, st.LatActive, st.LatFlash)
		c.Text(latX, low, st.LatArmed, lcdDim, gfx.Label)
		mode(vertX, st.VertActive, st.VertFlash)
		if ref := reference(st); ref != "" {
			c.TextR(msgX-18, top+10, ref, lcdText, gfx.Label)
		}
		armed := strings.TrimSpace(st.VertArm1 + "  " + st.VertArm2)
		c.Text(vertX, low, armed, lcdDim, gfx.Label)
	}
	for i, m := range strings.Split(st.Message, "\n") {
		if i >= 4 || m == "" {
			continue
		}
		c.Text(msgX, lcd.Min.Y+8+i*25, m, lcdText, gfx.Label)
	}
}

// reference is the vertical reference shown beside the mode (PG 2.3):
// ALT, VS and IAS only.
func reference(st labels.AFCSStateRec) string {
	switch st.VertActive {
	case ALT:
		return strconv.Itoa(int(st.SelAltFt)) + "FT"
	case VS:
		return strconv.Itoa(int(st.VSRefFPM)) + "FPM"
	case IAS:
		return strconv.Itoa(int(st.IASRefKt+0.5)) + "KT"
	}
	return ""
}
