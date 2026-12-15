package gma340

import (
	"image"
	"image/color"
	"math"
	"time"

	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/avsys"
)

// The screen is the whole front of the unit, laid out from the guide's
// front panel figure (PG 2, "GMA 340"), left to right:
//
//   - the three marker lamps over the pilot's dual knob;
//   - MKR/MUTE, the HI and LO lights, SENS;
//   - COM 1, 2 and 3 over their MIC keys;
//   - the photocell and the locking screw;
//   - NAV 1, NAV 2, DME, ADF across the top; COM 1/2 under NAV 1; SPKR over
//     PA; PILOT over CREW;
//   - TEST over the copilot's dual knob.
//
// Every key has a green light: along its top edge, or left of the label on
// the four wide keys. The shapes are our own drawing; no Garmin artwork,
// logo or font is used (gns/README.md).

// Screen size in panel pixels, the proportions of the figure (5 to 1).
const (
	W = 960
	H = 192
)

var (
	bodyTop    = color.RGBA{0x2c, 0x2e, 0x32, 0xff}
	bodyBottom = color.RGBA{0x15, 0x16, 0x18, 0xff}
	bodyEdge   = color.RGBA{0x4a, 0x4c, 0x52, 0xff}
	keyTop     = color.RGBA{0x50, 0x53, 0x5a, 0xff}
	keyBottom  = color.RGBA{0x2a, 0x2c, 0x31, 0xff}
	keyEdge    = color.RGBA{0x0c, 0x0c, 0x0e, 0xff}
	keyShine   = color.RGBA{0x74, 0x77, 0x7e, 0xff}
	keyText    = color.RGBA{0xf0, 0xf0, 0xf0, 0xff}
	printText  = color.RGBA{0xc8, 0xc8, 0xc8, 0xff}
	lampRim    = color.RGBA{0x06, 0x06, 0x07, 0xff}
	lampText   = color.RGBA{0x08, 0x08, 0x0a, 0xff}
	lightOff   = color.RGBA{0x1a, 0x20, 0x18, 0xff}
	lightOn    = color.RGBA{0x58, 0xf0, 0x48, 0xff}
	knobRing   = color.RGBA{0x24, 0x25, 0x29, 0xff}
	knobCap    = color.RGBA{0x3c, 0x3e, 0x44, 0xff}
	knobMark   = color.RGBA{0xe8, 0xe8, 0xe8, 0xff}
	knobShade  = color.RGBA{0x0a, 0x0a, 0x0c, 0xff}
	hole       = color.RGBA{0x04, 0x04, 0x05, 0xff}
)

// lamp is a marker beacon lamp: blue outer, amber middle, white airway and
// inner (PG 8).
type lamp struct {
	letter  string
	r       image.Rectangle
	on, off color.RGBA
	bit     uint8
}

var lamps = []lamp{
	{"A", image.Rect(16, 24, 54, 64), color.RGBA{0xff, 0xff, 0xff, 0xff}, color.RGBA{0x56, 0x58, 0x5c, 0xff}, labels.AudioStateInner},
	{"O", image.Rect(58, 24, 96, 64), color.RGBA{0x48, 0x9c, 0xff, 0xff}, color.RGBA{0x1c, 0x32, 0x52, 0xff}, labels.AudioStateOuter},
	{"M", image.Rect(100, 24, 138, 64), color.RGBA{0xff, 0xb4, 0x20, 0xff}, color.RGBA{0x54, 0x3e, 0x14, 0xff}, labels.AudioStateMiddle},
}

// key is a key of the panel: its name (Key), the one or two lines on it,
// and whether its light is left of the label.
type key struct {
	name   string
	lines  []string
	r      image.Rectangle
	side   bool
	noLamp bool
}

var keys = []key{
	{name: KeyMKR, lines: []string{"MKR", "MUTE"}, r: image.Rect(152, 14, 214, 72)},
	{name: KeySENS, lines: []string{"SENS"}, r: image.Rect(152, 142, 214, 180), noLamp: true},

	{name: "COM1", lines: []string{"COM 1"}, r: image.Rect(240, 14, 304, 72)},
	{name: "COM2", lines: []string{"COM 2"}, r: image.Rect(318, 14, 382, 72)},
	{name: "COM3", lines: []string{"COM 3"}, r: image.Rect(396, 14, 460, 72)},
	{name: "COM1MIC", lines: []string{"COM 1", "MIC"}, r: image.Rect(240, 84, 304, 180)},
	{name: "COM2MIC", lines: []string{"COM 2", "MIC"}, r: image.Rect(318, 84, 382, 180)},
	{name: "COM3MIC", lines: []string{"COM 3", "MIC"}, r: image.Rect(396, 84, 460, 180)},

	{name: KeyNAV1, lines: []string{"NAV 1"}, r: image.Rect(508, 14, 572, 72)},
	{name: KeyNAV2, lines: []string{"NAV 2"}, r: image.Rect(588, 14, 652, 72)},
	{name: KeyDME, lines: []string{"DME"}, r: image.Rect(668, 14, 732, 72)},
	{name: KeyADF, lines: []string{"ADF"}, r: image.Rect(748, 14, 812, 72)},

	{name: KeySplit, lines: []string{"COM", "1/2"}, r: image.Rect(508, 84, 572, 180)},
	{name: KeySPKR, lines: []string{"SPKR"}, r: image.Rect(588, 84, 692, 120), side: true},
	{name: KeyPA, lines: []string{"PA"}, r: image.Rect(588, 144, 692, 180), side: true},
	{name: KeyPILOT, lines: []string{"PILOT"}, r: image.Rect(708, 84, 812, 120), side: true},
	{name: KeyCREW, lines: []string{"CREW"}, r: image.Rect(708, 144, 812, 180), side: true},
	{name: KeyTEST, lines: []string{"TEST"}, r: image.Rect(864, 24, 936, 60), noLamp: true},
}

// The dual knobs: a small knob on a large ring.
var (
	leftKnob  = image.Pt(68, 120)
	rightKnob = image.Pt(898, 120)
)

const (
	capR  = 27
	ringR = 44
)

var (
	photocell = image.Pt(484, 72)
	screw     = image.Pt(484, 116)
	hiLight   = image.Rect(154, 92, 186, 102)
	loLight   = image.Rect(154, 116, 186, 126)
)

// keyAt returns the key at a point, or "".
func keyAt(x, y int) string {
	for _, k := range keys {
		if image.Pt(x, y).In(k.r) {
			return k.name
		}
	}
	return ""
}

// knobAt returns the knob at a point, the small one or its ring, or "".
func knobAt(x, y int) string {
	for _, k := range []struct {
		c          image.Point
		cap_, ring string
	}{{leftKnob, KnobPilotVol, KnobPilotSq}, {rightKnob, KnobCopilotVol, KnobCopilotSq}} {
		switch d := math.Hypot(float64(x-k.c.X), float64(y-k.c.Y)); {
		case d <= capR:
			return k.cap_
		case d <= ringR:
			return k.ring
		}
	}
	return ""
}

// look is everything the front shows.
type look struct {
	lights map[string]bool // keys, "HI" and "LO"
	lamps  uint8           // labels.AudioState* bits
	knobs  map[string]int
	pulled bool
}

// lookOf works out the lights from the panel's state and the simulator's
// report. blink is the phase of the MIC light while transmitting, about
// once a second (PG 4).
func lookOf(a avsys.Audio, rec labels.AudioRec, test, blink bool) look {
	l := look{lights: map[string]bool{}}
	if a.Off {
		return l
	}
	if test { // every light (installation manual, TEST)
		for _, k := range keys {
			l.lights[k.name] = true
		}
		l.lights["HI"], l.lights["LO"], l.lamps = true, true, 0xff
		return l
	}
	heard := a.Heard()
	l.lights["COM1"], l.lights["COM2"], l.lights["COM3"] = heard&labels.ListenCOM1 != 0, heard&labels.ListenCOM2 != 0, heard&labels.ListenCOM3 != 0
	mic := []string{"COM1MIC", "COM2MIC", "COM3MIC"}[max(1, min(3, a.Transmitter()))-1]
	l.lights[mic] = rec.State&labels.AudioStateTransmitting == 0 || blink
	for k, bit := range listenKeys {
		l.lights[k] = heard&bit != 0
	}
	l.lights[KeyMKR] = heard&labels.ListenMKR != 0 // lit while muted too (PG 8)
	l.lights["HI"], l.lights["LO"] = a.SensHigh, !a.SensHigh
	l.lights[KeySplit], l.lights[KeySPKR], l.lights[KeyPA] = a.Split, a.Speaker, a.PA
	l.lights[KeyPILOT], l.lights[KeyCREW] = a.ICS == labels.ICSPilot, a.ICS == labels.ICSCrew
	l.lamps = rec.State // whatever the audio selection (PG 8)
	return l
}

// look is the front as it is now.
func (p *Panel) look(now time.Time) look {
	a, _ := p.ctl.Audio()
	rec := p.simAudio()
	p.mu.Lock()
	defer p.mu.Unlock()
	l := lookOf(a, rec, now.Before(p.testEnd), now.UnixMilli()/500%2 == 0)
	l.knobs, l.pulled = map[string]int{}, p.passKnob
	for k, v := range p.knobs {
		l.knobs[k] = v
	}
	if a.Off {
		l.knobs[KnobPilotVol] = 0
	}
	return l
}

// Draw implements bus.Screen.
func (p *Panel) Draw() image.Image { return p.DrawScaled(1) }

// DrawScaled renders the front at s device pixels per panel pixel.
func (p *Panel) DrawScaled(s int) image.Image {
	c := gfx.NewScaled(W, H, max(1, s))
	draw(c, p.look(time.Now()))
	return c.Img
}

func draw(c *gfx.Canvas, l look) {
	c.Fill(c.Bounds(), color.Black)
	face := image.Rect(0, 0, W, H)
	c.FillRoundGrad(face, 10, bodyTop, bodyBottom)
	c.RoundRect(face, 10, 1, bodyEdge)
	c.HLine(10, W-10, 1, keyShine)

	for _, m := range lamps {
		drawLamp(c, m, l.lamps&m.bit != 0)
	}
	for _, k := range keys {
		drawKey(c, k, l.lights[k.name])
	}
	drawLight(c, hiLight, l.lights["HI"])
	drawLight(c, loLight, l.lights["LO"])
	mid := func(r image.Rectangle) int { return (r.Min.Y + r.Max.Y - gfx.LineH(gfx.BoldSmall)) / 2 }
	c.Text(hiLight.Max.X+6, mid(hiLight), "HI", printText, gfx.BoldSmall)
	c.Text(loLight.Max.X+6, mid(loLight), "LO", printText, gfx.BoldSmall)

	between := func(left, right, text string) {
		a, b := keyRect(left), keyRect(right)
		y := (a.Max.Y+b.Min.Y-gfx.LineH(gfx.BoldTiny))/2 + 1
		c.TextC((a.Min.X+a.Max.X)/2, y, text, printText, gfx.BoldTiny)
	}
	between(KeySPKR, KeyPA, "CABIN AUDIO")
	between(KeyPILOT, KeyCREW, "ICS ISOLATION")

	c.Disc(photocell.X, photocell.Y, 8, lampRim)
	c.Disc(photocell.X, photocell.Y, 5, color.RGBA{0x58, 0x5a, 0x60, 0xff})
	c.Disc(screw.X, screw.Y, 8, hole)
	c.Ring(screw.X, screw.Y, 8, 1, bodyEdge)

	drawKnob(c, leftKnob, l.knobs[KnobPilotVol], l.knobs[KnobPilotSq], false)
	vol := l.knobs[KnobCopilotVol]
	if l.pulled {
		vol = l.knobs[knobPassVol]
	}
	drawKnob(c, rightKnob, vol, l.knobs[KnobCopilotSq], l.pulled)
	c.TextC(leftKnob.X, H-gfx.LineH(gfx.BoldSmall)-5, "PILOT", printText, gfx.BoldSmall)
	c.TextC(rightKnob.X, H-gfx.LineH(gfx.BoldSmall)-5, "COPILOT", printText, gfx.BoldSmall)
	// what the knobs do: the ring is the squelch, the cap the volume
	stack := func(x int, words ...string) {
		h := gfx.LineH(gfx.BoldTiny)
		for i, w := range words {
			c.TextC(x, leftKnob.Y-len(words)*h/2+i*h, w, printText, gfx.BoldTiny)
		}
	}
	stack(129, "SQ", "OFF/", "VOL")
	stack(834, "SQ", "VOL", "PULL", "PASS")
}

func keyRect(name string) image.Rectangle {
	for _, k := range keys {
		if k.name == name {
			return k.r
		}
	}
	return image.Rectangle{}
}

// drawLamp draws a marker lamp: a coloured lens with its letter.
func drawLamp(c *gfx.Canvas, m lamp, on bool) {
	c.FillRound(m.r, 5, lampRim)
	col := m.off
	if on {
		col = m.on
	}
	c.FillRound(m.r.Inset(2), 4, col)
	c.TextC((m.r.Min.X+m.r.Max.X)/2, (m.r.Min.Y+m.r.Max.Y-gfx.LineH(gfx.BoldIdent))/2, m.letter, lampText, gfx.BoldIdent)
}

// drawKey draws a key cap with its light and label.
func drawKey(c *gfx.Canvas, k key, on bool) {
	const rad = 6
	c.FillRound(k.r.Add(image.Pt(0, 2)), rad, color.RGBA{0, 0, 0, 0x90})
	c.FillRoundGrad(k.r, rad, keyTop, keyBottom)
	c.RoundRect(k.r, rad, 1, keyEdge)
	c.HLine(k.r.Min.X+rad, k.r.Max.X-rad, k.r.Min.Y+1, keyShine)

	text := k.r
	switch {
	case k.noLamp:
	case k.side:
		y := (k.r.Min.Y + k.r.Max.Y) / 2
		light := image.Rect(k.r.Min.X+7, y-5, k.r.Min.X+37, y+5)
		drawLight(c, light, on)
		text.Min.X = light.Max.X
	default:
		light := image.Rect(k.r.Min.X+13, k.r.Min.Y+7, k.r.Max.X-13, k.r.Min.Y+17)
		drawLight(c, light, on)
		text.Min.Y = light.Max.Y
		if k.r.Dy() > 80 { // a tall key has its label in the upper half
			text.Max.Y -= 18
		}
	}
	h := gfx.LineH(gfx.BoldSmall)
	y := (text.Min.Y + text.Max.Y - h*len(k.lines)) / 2
	for i, s := range k.lines {
		c.TextC((text.Min.X+text.Max.X)/2, y+i*h, s, keyText, gfx.BoldSmall)
	}
}

// drawLight draws a bar light.
func drawLight(c *gfx.Canvas, r image.Rectangle, on bool) {
	c.FillRound(r, 2, lampRim)
	col := lightOff
	if on {
		col = lightOn
	}
	c.FillRound(r.Inset(1), 2, col)
}

// drawKnob draws a dual knob with a mark on each part showing where it is
// turned to.
func drawKnob(c *gfx.Canvas, at image.Point, cap_, ring int, pulled bool) {
	c.Disc(at.X+1, at.Y+3, ringR, knobShade)
	c.Disc(at.X, at.Y, ringR, knobRing)
	c.Ring(at.X, at.Y, ringR, 1, keyShine)
	mark(c, at, ring, capR+5, ringR-4)
	if pulled { // stands out from the ring
		c.Disc(at.X+2, at.Y+5, capR+1, knobShade)
	}
	c.Disc(at.X, at.Y, capR, knobCap)
	c.Ring(at.X, at.Y, capR, 1, keyShine)
	mark(c, at, cap_, 10, capR-4)
}

// mark draws a knob's pointer. The knob turns 300 degrees, from 7 o'clock
// to 5 o'clock.
func mark(c *gfx.Canvas, at image.Point, v, r0, r1 int) {
	a := (-150 + 300*float64(v)/maxVolume) * math.Pi / 180
	sin, cos := math.Sincos(a)
	pt := func(r int) (int, int) {
		return at.X + int(math.Round(float64(r)*sin)), at.Y - int(math.Round(float64(r)*cos))
	}
	x0, y0 := pt(r0)
	x1, y1 := pt(r1)
	c.ThickLine(x0, y0, x1, y1, 3, knobMark)
}
