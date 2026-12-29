package flightctl

import (
	"image"
	"image/color"
	"math"
	"strconv"

	"github.com/irai/fshub/gns/gfx"
)

// Layout, in panel pixels: the outside view with the flight data over it,
// and the controls under it.
var (
	viewRect = image.Rect(0, 0, W, 360)
	dataBar  = image.Rect(120, 8, 520, 34)

	hdgBox = image.Rect(12, 368, 114, 432)
	crsBox = image.Rect(120, 368, 222, 432)
	spdBox = image.Rect(228, 368, 330, 432)

	flyBtn   = image.Rect(12, 440, 114, 472)
	pauseBtn = image.Rect(120, 440, 222, 472)
	levelBtn = image.Rect(228, 440, 330, 472)

	stickPad = image.Rect(342, 370, 470, 470)
	pilotBox = image.Rect(480, 370, 628, 470)
	apBtn    = image.Rect(488, 438, 620, 464) // in pilotBox, while fshub's autopilot flies
)

// The stick's pad, pixels from its middle: how far the knob goes for the most
// bank and pitch, where the arrows start, and the knob's radius.
const (
	padTravelX, padTravelY = 48, 36
	padArrowX, padArrowY   = 53, 41
	knobR                  = 12
)

// Colours.
var (
	panelBg  = rgba(0x1a1e23)
	boxBg    = rgba(0x2a3038)
	boxEdge  = rgba(0x47505b)
	btnLit   = rgba(0x2f74cc)
	apRed    = rgba(0xb02828)
	textCol  = rgba(0xf4f6f8)
	textDim  = rgba(0x9aa7b4)
	textOff  = rgba(0x5a6672)
	cyan     = rgba(0x40d0e8)
	magenta  = rgba(0xf060f0)
	amber    = rgba(0xffb84a)
	barShade = color.NRGBA{10, 16, 22, 150}
)

// FPS implements display.FrameRater: the outside view moves.
func (p *Panel) FPS() int { return 30 }

// Draw implements bus.Screen.
func (p *Panel) Draw() image.Image { return p.DrawScaled(1) }

// Recycle implements gfx.Recycler.
func (p *Panel) Recycle(img image.Image) { p.frames.Put(img) }

// DrawScaled renders the panel at s device pixels per panel pixel.
func (p *Panel) DrawScaled(s int) image.Image {
	p.dmu.Lock()
	defer p.dmu.Unlock()
	c := p.frames.Canvas(W, H, max(1, s))
	c.Fill(c.Bounds(), panelBg)
	p.sample()
	st := p.simState()
	p.drawView(c, st)
	c.HLine(0, W, viewRect.Max.Y, boxEdge)
	p.drawControls(c, st)
	return c.Img
}

func (p *Panel) drawView(c *gfx.Canvas, st simState) {
	if !st.demo {
		p.scene.set = false
		if st.name == "" {
			message(c, "The demo aircraft is off", "Turn it on with Fly the demo aircraft in the fshub window.")
		} else {
			message(c, st.name+" is flying", "The demo aircraft flies only when no simulator is running.")
		}
		return
	}
	now := p.now()
	pl, an, moves, ok := p.flight(now)
	if !ok {
		p.scene.set = false
		message(c, "No position", "Waiting for the aircraft's GPS and attitude.")
		return
	}
	under := p.drawScene(c, now, pl, an, moves)

	kt, ft, hdg, vs := "--- kt", "---- ft", "HDG ---°", "V/S ---"
	if ad, ok := p.airData(); ok {
		kt = strconv.Itoa(round(float64(ad.IAS))) + " kt"
		ft = strconv.Itoa(round(float64(ad.AltIndFt)/10)*10) + " ft"
		vs = "V/S " + signed(round(float64(ad.VSFPM)/10)*10)
	}
	if at, ok := p.attitude(); ok {
		hdg = "HDG " + deg(float64(at.HeadingMag))
	}
	p.drawCloudControl(c, now)
	c.ShadeRound(dataBar, 6, barShade)
	for i, s := range []string{kt, ft, hdg, vs} {
		c.TextC(dataBar.Min.X+50+i*100, mid(dataBar, gfx.UIBold), s, textCol, gfx.UIBold)
	}
	note := ""
	switch {
	case st.paused:
		note = "Paused"
	case under:
		note = "Below the ground: the demo aircraft flies through it"
	}
	if note != "" {
		w := gfx.TextW(note, gfx.UIBold) + 24
		r := image.Rect((W-w)/2, 42, (W+w)/2, 68)
		c.ShadeRound(r, 6, barShade)
		c.TextC(W/2, mid(r, gfx.UIBold), note, amber, gfx.UIBold)
	}
}

// message fills the view with a line of text and a note under it.
func message(c *gfx.Canvas, s, note string) {
	c.Fill(viewRect, boxBg)
	y := viewRect.Dy()/2 - gfx.LineH(gfx.UITitle)
	c.TextC(W/2, y, s, textCol, gfx.UITitle)
	c.TextC(W/2, y+gfx.LineH(gfx.UITitle)+4, note, textDim, gfx.UIText)
}

// drawControls draws everything under the view, dim while there is no demo
// aircraft to fly.
func (p *Panel) drawControls(c *gfx.Canvas, st simState) {
	hdg, crs, spd := "---°", "---°", "--- kt"
	if st.demo {
		hdg, crs, spd = deg(p.HeadingBug()), deg(p.Course()), strconv.Itoa(round(p.Speed()))+" kt"
	}
	for _, b := range []struct {
		r       image.Rectangle
		name, v string
		col     color.RGBA
	}{{hdgBox, "HEADING", hdg, cyan}, {crsBox, "COURSE", crs, magenta}, {spdBox, "SPEED", spd, textCol}} {
		box(c, b.r)
		sign := textCol
		if !st.demo {
			b.col, sign = textOff, textOff
		}
		x, y := b.r.Min.X+b.r.Dx()/2, b.r.Min.Y+26
		c.TextC(x, b.r.Min.Y+3, b.name, textDim, gfx.UISmall)
		c.TextC(x, y, b.v, b.col, gfx.UITitle)
		c.TextC(b.r.Min.X+14, y, "–", sign, gfx.UITitle)
		c.TextC(b.r.Max.X-14, y, "+", sign, gfx.UITitle)
	}
	button(c, flyBtn, "FLY HDG", st.demo && p.FlyingHeading(), st.demo)
	pause := "PAUSE"
	if st.paused {
		pause = "RESUME"
	}
	button(c, pauseBtn, pause, st.demo && st.paused, st.demo && st.canPause)
	button(c, levelBtn, "LEVEL", false, st.demo && !p.autopilot())
	p.drawStick(c, st)
	p.drawPilot(c, st)
}

func box(c *gfx.Canvas, r image.Rectangle) {
	c.FillRound(r, 6, boxBg)
	c.RoundRect(r, 6, 1, boxEdge)
}

func button(c *gfx.Canvas, r image.Rectangle, label string, lit, on bool) {
	col, txt := boxBg, textCol
	if lit {
		col = btnLit
	}
	if !on {
		txt = textOff
	}
	c.FillRound(r, 6, col)
	c.RoundRect(r, 6, 1, boxEdge)
	c.TextC(r.Min.X+r.Dx()/2, mid(r, gfx.UIBold), label, txt, gfx.UIBold)
}

// drawStick draws the stick on its pad: right banks right, up raises the
// nose. The marks are 10° of bank and 5° of pitch.
func (p *Panel) drawStick(c *gfx.Canvas, st simState) {
	box(c, stickPad)
	m := padMid()
	c.HLine(stickPad.Min.X+14, stickPad.Max.X-14, m.Y, boxEdge)
	c.VLine(m.X, stickPad.Min.Y+14, stickPad.Max.Y-14, boxEdge)
	x, y := float64(m.X), float64(m.Y)
	for b := -MaxBank; b <= MaxBank; b += 10 {
		c.VLine(m.X+b*padTravelX/MaxBank, m.Y-3, m.Y+4, boxEdge)
	}
	for e := -MaxPitch; e <= MaxPitch; e += 5 {
		c.HLine(m.X-3, m.X+4, m.Y+e*padTravelY/MaxPitch, boxEdge)
	}
	for _, d := range [][2]float64{{0, -1}, {0, 1}, {-1, 0}, {1, 0}} {
		tip, base := 47.0, 41.0
		if d[0] != 0 {
			tip, base = 60, 54
		}
		c.FillPoly([][2]float64{{x + d[0]*tip, y + d[1]*tip}, {x + d[0]*base + d[1]*5, y + d[1]*base + d[0]*5},
			{x + d[0]*base - d[1]*5, y + d[1]*base - d[0]*5}}, textDim)
	}
	c.Text(m.X+9, stickPad.Min.Y+2, "UP", textDim, gfx.UISmall)
	_, _, held := p.Stick()
	k := p.knob()
	col := textOff
	if held && st.demo {
		col = btnLit
	}
	c.ThickLine(m.X, m.Y, k.X, k.Y, 4, col)
	c.Disc(k.X, k.Y, knobR, col)
	ring := textCol
	if !st.demo || p.autopilot() {
		ring = textDim
	}
	c.Ring(k.X, k.Y, knobR, 2, ring)
}

// drawPilot says who flies the aircraft.
func (p *Panel) drawPilot(c *gfx.Canvas, st simState) {
	box(c, pilotBox)
	x := pilotBox.Min.X + 10
	c.Text(x, pilotBox.Min.Y+4, "FLOWN BY", textDim, gfx.UISmall)
	if !st.demo {
		c.Text(x, pilotBox.Min.Y+22, "–", textOff, gfx.UITitle)
		return
	}
	who, how := p.Pilot()
	c.Text(x, pilotBox.Min.Y+22, who, textCol, gfx.UITitle)
	if bank, pitch, held := p.Stick(); held && !p.autopilot() {
		c.Text(x, pilotBox.Min.Y+46, angle("Bank", bank, "right", "left", "level"), textCol, gfx.UIText)
		c.Text(x, pilotBox.Min.Y+68, angle("Pitch", pitch, "up", "down", "level"), textCol, gfx.UIText)
		return
	}
	c.Text(x, pilotBox.Min.Y+46, how, textDim, gfx.UISmall)
	if p.autopilot() {
		c.FillRound(apBtn, 5, apRed)
		c.TextC(apBtn.Min.X+apBtn.Dx()/2, mid(apBtn, gfx.UISmall), "AP DISENGAGE", textCol, gfx.UISmall)
	}
}

// angle says an angle the stick holds: "Bank 15° right".
func angle(name string, v int, plus, minus, zero string) string {
	switch {
	case v > 0:
		return name + " " + strconv.Itoa(v) + "° " + plus
	case v < 0:
		return name + " " + strconv.Itoa(-v) + "° " + minus
	}
	return name + " " + zero
}

// mid is the top of a line of text in the middle of r.
func mid(r image.Rectangle, size int) int { return r.Min.Y + (r.Dy()-gfx.LineH(size))/2 }

func padMid() image.Point { return stickPad.Min.Add(stickPad.Size().Div(2)) }

func round(v float64) int { return int(math.Round(v)) }

// deg formats a direction as three digits and a degree sign (360 for north).
func deg(v float64) string {
	n := ((round(v)-1)%360+360)%360 + 1
	s := strconv.Itoa(n)
	for len(s) < 3 {
		s = "0" + s
	}
	return s + "°"
}

// signed formats n with its sign ("+500", "-200", "0").
func signed(n int) string {
	if n > 0 {
		return "+" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}
