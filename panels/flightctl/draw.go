package flightctl

import (
	"image"
	"image/color"
	"math"
	"strconv"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/gfx"
)

// Layout, in panel pixels.
var (
	hsiC    = image.Pt(160, 146) // HSI centre
	hsiR    = 118
	knobR   = 22
	crsKnob = image.Pt(36, 266)
	hdgKnob = image.Pt(284, 266)
	srcY    = 278 // nav source name, under the HSI
	hdgShow = image.Rect(4, 4, 62, 40)
	bugShow = image.Rect(258, 4, 316, 40)
	crsShow = image.Rect(4, 46, 62, 82)

	infoBox   = image.Rect(330, 8, 632, 112)
	infoShows = grid(image.Rect(338, 16, 624, 56), 4, 6)  // ALT, VS, PITCH, BANK
	stickRow  = grid(image.Rect(338, 64, 624, 104), 4, 6) // BANK SEL, ELEV, and apBtn over two
	// the stick's status, or AP DISENGAGE while the autopilot flies
	apBtn = image.Rect(stickRow[2].Min.X, stickRow[2].Min.Y, stickRow[3].Max.X, stickRow[3].Max.Y)

	speedBox   = image.Rect(330, 120, 472, 292)
	sliderSlot = image.Rect(352, 146, 368, 276)
	sliderHit  = image.Rect(336, 140, 384, 282)
	speedShow  = image.Rect(404, 246, 466, 276) // right of the scale's labels

	// the stick: a cross of buttons, LEVEL in the middle
	stickBox   = image.Rect(480, 120, 632, 292)
	pitchUpBtn = image.Rect(530, 150, 582, 194)
	rollLBtn   = image.Rect(486, 198, 526, 242)
	levelBtn   = image.Rect(530, 198, 582, 242)
	rollRBtn   = image.Rect(586, 198, 626, 242)
	pitchDnBtn = image.Rect(530, 246, 582, 286)
)

func grid(r image.Rectangle, cols, gap int) []image.Rectangle {
	w := (r.Dx() - gap*(cols-1)) / cols
	var out []image.Rectangle
	for i := 0; i < cols; i++ {
		x := r.Min.X + i*(w+gap)
		out = append(out, image.Rect(x, r.Min.Y, x+w, r.Max.Y))
	}
	return out
}

// speedAt is the speed at a height on the slider; sliderY is the reverse.
func speedAt(y int) float64 {
	f := float64(sliderSlot.Max.Y-y) / float64(sliderSlot.Dy())
	return MinSpeed + math.Max(0, math.Min(1, f))*(MaxSpeed-MinSpeed)
}

func sliderY(kt float64) int {
	f := (math.Max(MinSpeed, math.Min(MaxSpeed, kt)) - MinSpeed) / (MaxSpeed - MinSpeed)
	return sliderSlot.Max.Y - int(math.Round(f*float64(sliderSlot.Dy())))
}

// Colours.
var (
	panelBg = color.RGBA{0x2a, 0x2d, 0x33, 0xff}
	boxBg   = color.RGBA{0x1c, 0x1e, 0x22, 0xff}
	edge    = color.RGBA{0x55, 0x5a, 0x63, 0xff}
	black   = color.RGBA{0, 0, 0, 0xff}
	white   = color.RGBA{0xf0, 0xf0, 0xf0, 0xff}
	grey    = color.RGBA{0x90, 0x94, 0x9c, 0xff}
	amber   = color.RGBA{0xff, 0xa8, 0x20, 0xff}
	green   = color.RGBA{0x40, 0xe0, 0x60, 0xff}
	magenta = color.RGBA{0xe0, 0x40, 0xe0, 0xff}
	cyan    = color.RGBA{0x40, 0xd0, 0xe8, 0xff}
	yellow  = color.RGBA{0xff, 0xd8, 0x20, 0xff}
	red     = color.RGBA{0xe0, 0x30, 0x30, 0xff}
	btnOff  = color.RGBA{0x40, 0x44, 0x4c, 0xff}
	btnOn   = color.RGBA{0x1f, 0x8f, 0x3a, 0xff}
	btnDim  = color.RGBA{0x30, 0x33, 0x39, 0xff}
	apRed   = color.RGBA{0xb0, 0x28, 0x28, 0xff}
)

// Draw implements bus.Screen.
func (p *Panel) Draw() image.Image { return p.DrawScaled(1) }

// DrawScaled renders the panel at s device pixels per panel pixel.
func (p *Panel) DrawScaled(s int) image.Image {
	if s < 1 {
		s = 1
	}
	c := gfx.NewScaled(W, H, s)
	c.Fill(c.Bounds(), panelBg)
	p.drawHSI(c)
	p.drawInfo(c)
	p.drawSpeed(c)
	p.drawStick(c)
	return c.Img
}

func textMid(c *gfx.Canvas, r image.Rectangle, s string, col color.Color, size int) {
	c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+(r.Dy()-gfx.LineH(size))/2, s, col, size)
}

func display(c *gfx.Canvas, r image.Rectangle, s string, col color.Color) {
	c.FillRound(r, 3, black)
	c.RoundRect(r, 3, 1, edge)
	textMid(c, r, s, col, gfx.Body)
}

// readout is a small labelled value: a caption over a number.
func readout(c *gfx.Canvas, r image.Rectangle, caption, v string, col color.Color) {
	c.FillRound(r, 3, black)
	c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+2, caption, grey, gfx.Small)
	c.TextC(r.Min.X+r.Dx()/2, r.Max.Y-gfx.LineH(gfx.Label)-2, v, col, gfx.Label)
}

// deg formats a direction as three digits and a degree sign (360 for north).
func deg(v float64) string {
	n := int(math.Round(v))
	n = ((n % 360) + 360) % 360
	if n == 0 {
		n = 360
	}
	s := strconv.Itoa(n)
	for len(s) < 3 {
		s = "0" + s
	}
	return s + "°"
}

func button(c *gfx.Canvas, r image.Rectangle, label string, lit bool) {
	col := btnOff
	if lit {
		col = btnOn
	}
	c.FillRound(r, 5, col)
	c.RoundRect(r, 5, 1, edge)
	textMid(c, r, label, white, gfx.Label)
}

// drawInfo draws what hand flying needs to see: altitude, vertical speed,
// pitch and bank, and where the stick is.
func (p *Panel) drawInfo(c *gfx.Canvas) {
	c.FillRound(infoBox, 6, boxBg)
	alt, vs, pitch, bank := "----", "----", "---", "---"
	if ad, ok := p.airData(); ok {
		alt = strconv.Itoa(int(math.Round(float64(ad.AltIndFt)/10)) * 10)
		vs = signed(int(math.Round(float64(ad.VSFPM)/10)) * 10)
	}
	if at, ok := p.attitude(); ok {
		pitch = signed(int(math.Round(float64(at.Pitch)))) + "°"
		bank = side(int(math.Round(float64(at.Roll))), "° L", "° R", "0°")
	}
	readout(c, infoShows[0], "ALT FT", alt, amber)
	readout(c, infoShows[1], "VS FPM", vs, amber)
	readout(c, infoShows[2], "PITCH", pitch, white)
	readout(c, infoShows[3], "BANK", bank, white)

	bankSel, elev, held := p.Stick()
	readout(c, stickRow[0], "BANK SEL", side(int(math.Round(bankSel)), "° L", "° R", "0°"), cyan)
	readout(c, stickRow[1], "ELEV", side(int(math.Round(elev*100)), " DN", " UP", "0"), cyan)
	switch {
	case p.APEngaged():
		// a button: turn the autopilot off and fly by hand
		c.FillRound(apBtn, 5, apRed)
		c.RoundRect(apBtn, 5, 1, edge)
		textMid(c, apBtn, "AP DISENGAGE", white, gfx.Label)
	case held:
		display(c, apBtn, "HAND", green)
	default:
		display(c, apBtn, "AP OFF", grey)
	}
}

// signed formats n with its sign ("+500", "-200", "0").
func signed(n int) string {
	if n > 0 {
		return "+" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

// side formats n as its size and the side it is on ("15° R", "3 DN"), or
// zero when it is 0.
func side(n int, neg, pos, zero string) string {
	switch {
	case n > 0:
		return strconv.Itoa(n) + pos
	case n < 0:
		return strconv.Itoa(-n) + neg
	}
	return zero
}

func (p *Panel) drawStick(c *gfx.Canvas) {
	c.FillRound(stickBox, 6, boxBg)
	c.TextC(stickBox.Min.X+stickBox.Dx()/2, stickBox.Min.Y+6, "STICK", grey, gfx.Label)
	if p.APEngaged() {
		// the stick is off while the autopilot flies
		for _, b := range []struct {
			r     image.Rectangle
			label string
		}{{pitchUpBtn, "UP"}, {pitchDnBtn, "DN"}, {rollLBtn, "L"}, {rollRBtn, "R"}, {levelBtn, "LEVEL"}} {
			c.FillRound(b.r, 5, btnDim)
			c.RoundRect(b.r, 5, 1, edge)
			textMid(c, b.r, b.label, grey, gfx.Label)
		}
		return
	}
	bankSel, elev, _ := p.Stick()
	button(c, pitchUpBtn, "UP", elev > 0)
	button(c, pitchDnBtn, "DN", elev < 0)
	button(c, rollLBtn, "L", bankSel < 0)
	button(c, rollRBtn, "R", bankSel > 0)
	button(c, levelBtn, "LEVEL", false)
}

func (p *Panel) drawSpeed(c *gfx.Canvas) {
	c.FillRound(speedBox, 6, boxBg)
	c.Text(speedBox.Min.X+44, speedBox.Min.Y+6, "SPEED", grey, gfx.Label)
	c.FillRound(sliderSlot, 4, black)
	for kt := MinSpeed; kt <= MaxSpeed; kt += 50 {
		y := sliderY(float64(kt))
		c.HLine(sliderSlot.Max.X+2, sliderSlot.Max.X+8, y, grey)
		c.Text(sliderSlot.Max.X+11, y-gfx.LineH(gfx.Small)/2, strconv.Itoa(kt), grey, gfx.Small)
	}
	if _, ok := p.airData(); ok || p.hasSpeed() {
		y := sliderY(p.Speed())
		th := image.Rect(sliderSlot.Min.X-8, y-7, sliderSlot.Max.X+8, y+7)
		c.FillRound(th, 3, white)
		c.HLine(th.Min.X+3, th.Max.X-3, y, black)
	}
	s := "--- kts"
	if ad, ok := p.airData(); ok {
		s = strconv.Itoa(int(math.Round(float64(ad.IAS)))) + " kts"
	}
	display(c, speedShow, s, amber)
}

func (p *Panel) hasSpeed() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return !p.speed.at.IsZero()
}

// drawHSI draws the instrument: the compass card turned to the heading,
// the heading bug, the course pointer with its deviation bar and TO/FROM
// arrow, the source, and GS flags (no glideslope).
func (p *Panel) drawHSI(c *gfx.Canvas) {
	cx, cy, r := hsiC.X, hsiC.Y, hsiR
	c.Disc(cx, cy, r+8, black)
	c.Ring(cx, cy, r+8, 2, edge)
	for _, k := range []image.Point{crsKnob, hdgKnob} {
		c.Disc(k.X, k.Y, knobR, btnOff)
		c.Ring(k.X, k.Y, knobR, 2, edge)
		c.TextC(k.X, k.Y-gfx.LineH(gfx.Small)/2, "-   +", grey, gfx.Small)
	}
	c.TextC(crsKnob.X, crsKnob.Y-knobR-gfx.LineH(gfx.Small)-1, "CRS", grey, gfx.Small)
	c.TextC(hdgKnob.X, hdgKnob.Y-knobR-gfx.LineH(gfx.Small)-1, "HDG", grey, gfx.Small)

	att, ok := p.fresh(labels.Attitude, 0)
	if !ok {
		c.TextC(cx, cy-gfx.LineH(gfx.Label)-2, "NO SIMULATOR", red, gfx.Label)
		c.TextC(cx, cy+4, "turn on the demo aircraft", grey, gfx.Small)
		c.TextC(cx, cy+4+gfx.LineH(gfx.Small), "on the cockpit page", grey, gfx.Small)
		return
	}
	hdg := float64(labels.DecodeAttitude(att).HeadingMag)
	pt := func(brg, rad float64) (float64, float64) {
		a := (brg - hdg) * math.Pi / 180
		return float64(cx) + rad*math.Sin(a), float64(cy) - rad*math.Cos(a)
	}
	// compass card
	for d := 0; d < 360; d += 5 {
		in := float64(r - 7)
		if d%10 == 0 {
			in = float64(r - 13)
		}
		x0, y0 := pt(float64(d), float64(r))
		x1, y1 := pt(float64(d), in)
		c.Line(int(x0), int(y0), int(x1), int(y1), white)
	}
	for d := 0; d < 360; d += 30 {
		label := map[int]string{0: "N", 90: "E", 180: "S", 270: "W"}[d]
		if label == "" {
			label = strconv.Itoa(d / 10)
		}
		x, y := pt(float64(d), float64(r-26))
		c.TextC(int(x), int(y)-gfx.LineH(gfx.Label)/2, label, white, gfx.Label)
	}
	// lubber line, and the heading and the bug and course set by the knobs
	c.FillPoly([][2]float64{{float64(cx), float64(cy - r + 1)}, {float64(cx - 6), float64(cy - r - 9)}, {float64(cx + 6), float64(cy - r - 9)}}, yellow)
	bug := p.HeadingBug()
	readout(c, hdgShow, "HDG", deg(hdg), white)
	readout(c, bugShow, "BUG", deg(bug), cyan)
	readout(c, crsShow, "CRS", deg(p.Course()), magenta)
	// heading bug: a notched block on the card edge
	bx, by := pt(bug, float64(r))
	a := (bug - hdg) * math.Pi / 180
	sin, cos := math.Sin(a), math.Cos(a)
	rot := func(along, across float64) [2]float64 {
		return [2]float64{bx + along*sin + across*cos, by - along*cos + across*sin}
	}
	c.FillPoly([][2]float64{rot(0, -9), rot(0, -3), rot(-6, 0), rot(0, 3), rot(0, 9), rot(-8, 9), rot(-8, -9)}, cyan)

	p.drawCourse(c, hdg)

	// aircraft symbol
	c.ThickLine(cx, cy-14, cx, cy+12, 3, amber)
	c.ThickLine(cx-14, cy-3, cx+14, cy-3, 3, amber)
	c.ThickLine(cx-6, cy+10, cx+6, cy+10, 3, amber)
}

// CDI is what the HSI shows of the selected nav source.
type CDI struct {
	Source    string  // "GPS", "VLOC", or "" with no nav source
	Valid     bool    // the source has a course and deviation
	CourseMag float64 // course pointer
	// Dev is the deviation bar in full-scale units: -1 is full scale left
	// (the course is to the left), +1 full scale right.
	Dev     float64
	ToFrom  uint8
	GSValid bool
	GSDev   float64 // glideslope, -1..1 of full scale
}

// CDI returns what the HSI shows: the nav source the coupler selected
// (CDI_SOURCE), its NAV_SOLUTION on GPS, the NAV_RECEIVER on VLOC.
func (p *Panel) CDI() CDI {
	rec, ok := p.fresh(labels.CDISource, 0)
	if !ok {
		return CDI{}
	}
	src := labels.DecodeCDISource(rec)
	var d CDI
	if src.VLOC {
		d.Source = "VLOC"
		if rec, ok := p.fresh(labels.NavReceiver, 0); ok {
			n := labels.DecodeNavReceiver(rec)
			d.CourseMag, d.Dev, d.Valid = float64(n.ObsCourseMag), float64(n.CdiNeedle)/127, n.CdiValid
			d.ToFrom = map[string]uint8{"TO": labels.ToFromTo, "FROM": labels.ToFromFrom}[n.ToFrom]
			d.GSValid, d.GSDev = n.GlideslopeValid, float64(n.GlideslopeDev)/127
		}
		return d
	}
	d.Source = "GPS"
	if rec, ok := p.fresh(labels.NavSolution, bus.Addr(src.Src)); ok {
		n := labels.DecodeNavSolution(rec)
		d.CourseMag, d.Valid, d.ToFrom = float64(n.DTKMag), n.Valid && n.Active, n.ToFrom
		if n.CDIScaleNM > 0 {
			// full scale is the CDI scale; right of course (positive
			// cross-track) puts the bar to the left
			d.Dev = -float64(n.XTKNM / n.CDIScaleNM)
		}
	}
	return d
}

// drawCourse draws the course pointer and deviation bar of the selected
// nav source, the source name and the GS flags.
func (p *Panel) drawCourse(c *gfx.Canvas, hdg float64) {
	cx, cy, r := hsiC.X, hsiC.Y, hsiR
	d := p.CDI()
	gsValid, gsDev := d.GSValid, d.GSDev
	defer func() {
		// glideslope: flags at both sides when there is none, else a diamond
		for _, x := range []int{cx - r + 2, cx + r - 14} {
			if !gsValid {
				f := image.Rect(x, cy-20, x+12, cy+20)
				c.Fill(f, red)
				c.TextC(f.Min.X+6, cy-gfx.LineH(gfx.Small), "G", white, gfx.Small)
				c.TextC(f.Min.X+6, cy, "S", white, gfx.Small)
				continue
			}
			for _, d := range []int{-2, -1, 1, 2} {
				c.Circle(x+6, cy+d*14, 2, white)
			}
			y := float64(cy) + math.Max(-2.5, math.Min(2.5, gsDev*2))*14
			c.FillPoly([][2]float64{{float64(x + 6), y - 6}, {float64(x + 12), y}, {float64(x + 6), y + 6}, {float64(x), y}}, green)
		}
	}()
	if d.Source == "" {
		c.TextC(cx, srcY, "NO NAV SOURCE", grey, gfx.Label)
		return
	}
	crs, dev, tf, valid := d.CourseMag, d.Dev, d.ToFrom, d.Valid
	col := magenta
	if d.Source == "VLOC" {
		col = green
	}
	c.TextC(cx, srcY, d.Source, col, gfx.Label)
	if !valid {
		crs = p.Course()
	}
	a := (crs - hdg) * math.Pi / 180
	sin, cos := math.Sin(a), math.Cos(a)
	at := func(along, across float64) (float64, float64) {
		return float64(cx) + along*sin + across*cos, float64(cy) - along*cos + across*sin
	}
	line := func(a0, a1, across float64, w int) {
		x0, y0 := at(a0, across)
		x1, y1 := at(a1, across)
		c.ThickLine(int(x0), int(y0), int(x1), int(y1), w, col)
	}
	const dot = 20.0
	for _, d := range []float64{-2, -1, 1, 2} {
		x, y := at(0, d*dot)
		c.Circle(int(x), int(y), 3, white)
	}
	// pointer head and tail
	line(float64(r-34), 44, 0, 4)
	hx, hy := at(float64(r-20), 0)
	lx, ly := at(float64(r-34), -7)
	rx, ry := at(float64(r-34), 7)
	c.FillPoly([][2]float64{{hx, hy}, {lx, ly}, {rx, ry}}, col)
	line(-44, -float64(r-22), 0, 4)
	if !valid {
		// no deviation: a red flag over the bar
		fx, fy := at(18, -30)
		f := image.Rect(int(fx)-14, int(fy)-7, int(fx)+14, int(fy)+7)
		c.Fill(f, red)
		textMid(c, f, "NAV", white, gfx.Small)
		return
	}
	dev = math.Max(-1.25, math.Min(1.25, dev))
	line(-40, 40, dev*2*dot, 4)
	switch tf {
	case labels.ToFromTo, labels.ToFromFrom:
		s := 1.0
		if tf == labels.ToFromFrom {
			s = -1
		}
		tx, ty := at(s*58, 0)
		bx0, by0 := at(s*46, -8)
		bx1, by1 := at(s*46, 8)
		c.FillPoly([][2]float64{{tx, ty}, {bx0, by0}, {bx1, by1}}, white)
	}
}
