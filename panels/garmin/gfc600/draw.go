package gfc600

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/gfx"
)

// The screen is the GMC 605 mode controller face, laid out as the unit in
// the guide's equipment figure (PG 1.2) and the controls list (PG 1.4):
//
//   - AP, FD and YD stacked on the left, each with its LED to its left;
//   - the LCD across the top middle: lateral modes on the left, vertical
//     modes and the reference in the centre, messages on the right; active
//     modes large on top, armed modes smaller below (PG 1.5);
//   - HDG, NAV, APR, BC, the photocell, then VNV, IAS, VS in one row under
//     the LCD;
//   - LVL above ALT in a recess right of the LCD;
//   - the NOSE wheel on the far right, DN at the top and UP at the bottom:
//     rolling it up is nose down, as a trim wheel.
//
// AP DISC and CWS are yoke controls on the real aircraft (PG 1.4, external
// controls). They are in a strip under the unit so a desk setup has them.
// The shapes and colours are our own drawing; no Garmin artwork, logo or
// font is used (gns/README.md).

// Screen size in panel pixels: the unit face (faceH) and the yoke strip.
const (
	W     = 800
	H     = 292
	faceH = 248
)

var (
	bodyTop    = color.RGBA{0x2c, 0x2e, 0x32, 0xff}
	bodyBottom = color.RGBA{0x15, 0x16, 0x18, 0xff}
	bodyEdge   = color.RGBA{0x4a, 0x4c, 0x52, 0xff}
	frameLine  = color.RGBA{0x46, 0x48, 0x4e, 0xff}
	recess     = color.RGBA{0x10, 0x11, 0x13, 0xff}
	keyTop     = color.RGBA{0x50, 0x53, 0x5a, 0xff}
	keyBottom  = color.RGBA{0x2a, 0x2c, 0x31, 0xff}
	keyEdge    = color.RGBA{0x0c, 0x0c, 0x0e, 0xff}
	keyShine   = color.RGBA{0x74, 0x77, 0x7e, 0xff}
	keyText    = color.RGBA{0xf0, 0xf0, 0xf0, 0xff}
	lvlTop     = color.RGBA{0x2e, 0x64, 0xc0, 0xff}
	lvlBottom  = color.RGBA{0x16, 0x38, 0x7c, 0xff}
	lvlEdge    = color.RGBA{0x7a, 0xa8, 0xf0, 0xff}
	lcdFrame   = color.RGBA{0x08, 0x09, 0x0a, 0xff}
	lcdBack    = color.RGBA{0x04, 0x05, 0x06, 0xff}
	lcdText    = color.RGBA{0xf2, 0xf2, 0xf2, 0xff}
	lcdRule    = color.RGBA{0x9a, 0x9a, 0x9a, 0xff}
	printText  = color.RGBA{0xd8, 0xd8, 0xd8, 0xff}
	ledOff     = color.RGBA{0x1c, 0x1e, 0x1c, 0xff}
	ledRim     = color.RGBA{0x05, 0x05, 0x05, 0xff}
	ledGreen   = color.RGBA{0x30, 0xe0, 0x50, 0xff}
	ledAmber   = color.RGBA{0xf0, 0xc0, 0x20, 0xff}
	ledRed     = color.RGBA{0xf0, 0x30, 0x30, 0xff}
	slot       = color.RGBA{0x03, 0x03, 0x03, 0xff}
	yokeBack   = color.RGBA{0x0e, 0x0f, 0x10, 0xff}
	discTop    = color.RGBA{0xc8, 0x2a, 0x2a, 0xff}
	discBottom = color.RGBA{0x7a, 0x12, 0x12, 0xff}
	yokeDim    = color.RGBA{0x80, 0x82, 0x88, 0xff}
)

type key struct {
	name, label string
	r           image.Rectangle
}

var (
	lcd       = image.Rect(142, 18, 604, 148)
	lcdBezel  = image.Rect(134, 10, 612, 156)
	leftFrame = image.Rect(10, 12, 124, 236)
	rowFrames = []image.Rectangle{image.Rect(134, 164, 402, 230), image.Rect(424, 164, 626, 230)}
	photocell = image.Pt(413, 197)
	recessBox = image.Rect(632, 10, 700, 156)
	wheelBox  = image.Rect(728, 14, 788, 234)
	yokeStrip = image.Rect(0, faceH+4, W, H)
	keys      = func() []key {
		ks := []key{
			{"AP", "AP", image.Rect(46, 22, 114, 76)},
			{"FD", "FD", image.Rect(46, 97, 114, 151)},
			{"YD", "YD", image.Rect(46, 172, 114, 226)},
			{"LVL", "LVL", image.Rect(640, 22, 692, 72)},
			{"ALT", "ALT", image.Rect(640, 94, 692, 144)},
			{"DISC", "AP DISC / TRIM INT", image.Rect(72, faceH+10, 262, H-6)},
			{"CWS", "CWS", image.Rect(276, faceH+10, 376, H-6)},
		}
		row := func(x0 int, names ...string) {
			for i, n := range names {
				x := x0 + i*66
				ks = append(ks, key{n, n, image.Rect(x, 172, x+58, 222)})
			}
		}
		row(140, "HDG", "NAV", "APR", "BC")
		row(430, "VNV", "IAS", "VS")
		return ks
	}()
)

// keyAt returns the key at a point: a key name, "DN" or "UP" on the
// wheel's upper or lower half (the labels beside it), or "".
func keyAt(x, y int) string {
	pt := image.Pt(x, y)
	for _, k := range keys {
		if pt.In(k.r) {
			return k.name
		}
	}
	if pt.In(wheelBox) {
		if y < wheelBox.Min.Y+wheelBox.Dy()/2 {
			return "DN"
		}
		return "UP"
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
	c.Fill(c.Bounds(), color.Black)
	drawBody(c)
	for _, k := range keys {
		drawKey(c, k)
		if led := ledFor(k.name, st, blink); led != nil {
			drawLED(c, 28, k.r.Min.Y+k.r.Dy()/2, led)
		}
	}
	p.drawLCD(c, st, blink)
	drawWheel(c)
	return c.Img
}

// drawBody draws the unit's case, the frames printed around the key
// groups, the photocell, the recess for LVL and ALT, and the yoke strip.
func drawBody(c *gfx.Canvas) {
	face := image.Rect(0, 0, W, faceH)
	c.FillRoundGrad(face, 14, bodyTop, bodyBottom)
	c.RoundRect(face, 14, 1, bodyEdge)
	c.HLine(14, W-14, 1, keyShine)
	c.RoundRect(leftFrame, 8, 1, frameLine)
	for _, r := range rowFrames {
		c.RoundRect(r, 8, 1, frameLine)
	}
	c.FillRound(recessBox, 6, recess)
	c.RoundRect(recessBox, 6, 1, frameLine)
	c.Disc(photocell.X, photocell.Y, 5, recess)
	c.Ring(photocell.X, photocell.Y, 5, 1, frameLine)

	c.FillRound(yokeStrip, 8, yokeBack)
	c.RoundRect(yokeStrip, 8, 1, frameLine)
	c.Text(16, yokeStrip.Min.Y+(yokeStrip.Dy()-gfx.LineH(gfx.Label))/2, "YOKE", yokeDim, gfx.Label)
}

// drawKey draws a key: a rounded cap shaded from the top, with a thin
// highlight on its top edge. LVL is blue (PG 1.2 figure), AP DISC red as
// on most yokes.
func drawKey(c *gfx.Canvas, k key) {
	top, bottom, edge := keyTop, keyBottom, keyEdge
	switch k.name {
	case "LVL":
		top, bottom, edge = lvlTop, lvlBottom, lvlEdge
	case "DISC":
		top, bottom = discTop, discBottom
	}
	rad := 7
	if k.name == "DISC" || k.name == "CWS" {
		rad = k.r.Dy() / 2
	}
	sh := k.r.Add(image.Pt(0, 2))
	c.FillRound(sh, rad, color.RGBA{0, 0, 0, 0x90})
	c.FillRoundGrad(k.r, rad, top, bottom)
	c.RoundRect(k.r, rad, 1, edge)
	c.HLine(k.r.Min.X+rad, k.r.Max.X-rad, k.r.Min.Y+1, keyShine)
	size := gfx.BoldBody
	if gfx.TextW(k.label, size) > k.r.Dx()-10 {
		size = gfx.BoldLabel
	}
	ty := k.r.Min.Y + (k.r.Dy()-gfx.LineH(size))/2
	c.TextC(k.r.Min.X+k.r.Dx()/2, ty, k.label, keyText, size)
}

// drawLED draws a key light: a lens in a dark rim, lit with a brighter
// centre.
func drawLED(c *gfx.Canvas, x, y int, col color.Color) {
	c.Disc(x, y, 8, ledRim)
	if col == ledOff {
		c.Disc(x, y, 6, ledOff)
		c.Disc(x-2, y-2, 1, color.RGBA{0x3a, 0x3c, 0x3a, 0xff})
		return
	}
	rgba := color.RGBAModel.Convert(col).(color.RGBA)
	c.Disc(x, y, 6, rgba)
	hi := color.RGBA{lighten(rgba.R), lighten(rgba.G), lighten(rgba.B), 0xff}
	c.Disc(x-1, y-1, 3, hi)
}

func lighten(v uint8) uint8 { return uint8(int(v) + (255-int(v))*6/10) }

// drawWheel draws the NOSE wheel in its slot, with DN, NOSE and UP printed
// beside it as on the unit (PG 1.2 figure, PG 1.4 item 14).
func drawWheel(c *gfx.Canvas) {
	lx := (recessBox.Max.X + wheelBox.Min.X) / 2
	lh := gfx.LineH(gfx.BoldLabel)
	c.TextC(lx, wheelBox.Min.Y+4, "DN", printText, gfx.BoldLabel)
	arrow(c, lx, wheelBox.Min.Y+lh+12, -1)
	word := "NOSE"
	y0 := wheelBox.Min.Y + (wheelBox.Dy()-len(word)*lh)/2
	for i, r := range word {
		c.TextC(lx, y0+i*lh, string(r), printText, gfx.BoldLabel)
	}
	arrow(c, lx, wheelBox.Max.Y-lh-12, 1)
	c.TextC(lx, wheelBox.Max.Y-4-lh, "UP", printText, gfx.BoldLabel)

	c.FillRound(wheelBox, 8, slot)
	c.RoundRect(wheelBox, 8, 1, frameLine)
	// the cylinder: lit in the middle, falling off toward the slot's ends,
	// with knurled ridges
	in := image.Rect(wheelBox.Min.X+8, wheelBox.Min.Y+8, wheelBox.Max.X-8, wheelBox.Max.Y-8)
	cy, half := float64(in.Min.Y+in.Max.Y)/2, float64(in.Dy())/2
	for y := in.Min.Y; y < in.Max.Y; y++ {
		t := (float64(y) + 0.5 - cy) / half
		l := math.Sqrt(math.Max(0, 1-t*t))
		l = math.Pow(l, 1.5)
		v := uint8(0x0c + 0x5c*l)
		if (y-in.Min.Y)%6 == 0 {
			v = uint8(0x04 + 0x18*l)
		}
		c.HLine(in.Min.X, in.Max.X-1, y, color.RGBA{v, v, v + 2, 0xff})
	}
}

// arrow draws a small triangle pointing up (dir -1) or down (dir 1).
func arrow(c *gfx.Canvas, x, y, dir int) {
	fx, fy, d := float64(x)+0.5, float64(y), float64(dir)
	c.FillPoly([][2]float64{{fx - 5, fy - 4*d}, {fx + 5, fy - 4*d}, {fx, fy + 4*d}}, printText)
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

// drawLCD draws the display (PG 1.5): the active lateral mode, the active
// vertical mode and its reference large on the top line; the armed modes
// smaller below; the messages on the right.
func (p *Panel) drawLCD(c *gfx.Canvas, st labels.AFCSStateRec, blink bool) {
	c.FillRound(lcdBezel, 6, lcdFrame)
	c.RoundRect(lcdBezel, 6, 1, frameLine)
	c.Fill(lcd, lcdBack)
	latX, vertX, refR, msgX := lcd.Min.X+10, lcd.Min.X+132, lcd.Min.X+334, lcd.Min.X+354
	top, low := lcd.Min.Y+14, lcd.Min.Y+80
	c.VLine(vertX-10, lcd.Min.Y+12, lcd.Max.Y-12, lcdRule)
	c.VLine(msgX-10, lcd.Min.Y+12, lcd.Max.Y-12, lcdRule)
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
		c.Text(latX, low, st.LatArmed, lcdText, gfx.Ident)
		mode(vertX, st.VertActive, st.VertFlash)
		if val, unit, dir := reference(st); val != "" {
			c.TextR(refR, top, val, lcdText, gfx.Value)
			c.TextR(refR, top+gfx.LineH(gfx.Value)-2, unit, lcdText, gfx.Label)
			if dir != 0 {
				ax := refR - gfx.TextW(val, gfx.Value) - 9
				refArrow(c, ax, top+gfx.Ascent(gfx.Value)-gfx.CapHeight(gfx.Value), gfx.CapHeight(gfx.Value), dir)
			}
		}
		c.Text(vertX, low, st.VertArm1, lcdText, gfx.Ident)
		c.TextR(refR, low, st.VertArm2, lcdText, gfx.Ident)
	}
	for i, m := range strings.Split(st.Message, "\n") {
		if i >= 4 || m == "" {
			continue
		}
		c.Text(msgX, lcd.Min.Y+10+i*28, m, lcdText, gfx.Label)
	}
}

// refArrow draws the vertical speed's direction beside it: a stem and a
// head, h pixels tall from y, pointing up (dir 1) or down (dir -1).
func refArrow(c *gfx.Canvas, x, y, h, dir int) {
	fx := float64(x) + 0.5
	t, b := float64(y), float64(y+h)
	if dir > 0 {
		c.FillPoly([][2]float64{{fx - 6, t + 8}, {fx + 6, t + 8}, {fx, t}}, lcdText)
		c.FillPoly([][2]float64{{fx - 1.5, t + 7}, {fx + 1.5, t + 7}, {fx + 1.5, b}, {fx - 1.5, b}}, lcdText)
		return
	}
	c.FillPoly([][2]float64{{fx - 6, b - 8}, {fx + 6, b - 8}, {fx, b}}, lcdText)
	c.FillPoly([][2]float64{{fx - 1.5, t}, {fx + 1.5, t}, {fx + 1.5, b - 7}, {fx - 1.5, b - 7}}, lcdText)
}

// reference is the vertical reference shown beside the mode (PG 2.3), for
// ALT, VS and IAS only: the value, its unit printed under it, and for VS
// the direction (1 up, -1 down) drawn as an arrow, with the value unsigned.
func reference(st labels.AFCSStateRec) (val, unit string, dir int) {
	switch st.VertActive {
	case ALT:
		return strconv.Itoa(int(st.SelAltFt)), "FT", 0
	case VS:
		v := int(st.VSRefFPM)
		switch {
		case v > 0:
			dir = 1
		case v < 0:
			dir, v = -1, -v
		}
		return strconv.Itoa(v), "FPM", dir
	case IAS:
		return strconv.Itoa(int(st.IASRefKt + 0.5)), "KT", 0
	}
	return "", "", 0
}
