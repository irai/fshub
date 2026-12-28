package unit

import (
	"image"
	"image/color"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/terrain"
)

// geometry is a model's screen layout. Both models share the x columns (left
// keys 0-66, main area 66-481, right column 481-600), so pages drawn for the
// GTN keep their horizontal layout on the GNC; only heights differ.
type geometry struct {
	w, h                        int
	left, slotMenu, slotMsg     image.Rectangle
	slotBack, main, right, wide image.Rectangle
	bar                         image.Rectangle
	barField                    [2]image.Rectangle // GTN data fields
	xpdr, rightKeys             image.Rectangle    // GTN XPDR window and context keys
	barCells                    []int              // annunciator bar cell edges
	comActive, comStby, comKey  image.Rectangle    // GNC COM window and the key below it
	mapCentre                   image.Point
	mapRingR                    int
}

// gtnGeom is the GTN 625 layout (the package-level rectangles below).
var gtnGeom = geometry{
	w: ScreenW, h: ScreenH,
	left: leftRect, slotMenu: slotMenu, slotMsg: slotMsg, slotBack: slotBack,
	main: mainRect, right: rightRect, wide: wideRect, bar: barRect,
	barField: barField, xpdr: xpdrRect, rightKeys: rightKeys, barCells: barCells,
	mapCentre: image.Pt(273, 135), mapRingR: 100,
}

// Screen layout, measured from the trainer (its 815 x 366 screen image
// scaled to 600 x 266): a key column on the left, the main area, a column on
// the right with two data fields, the XPDR window and context keys, and the
// annunciator bar along the bottom.
var (
	leftRect  = image.Rect(0, 0, 66, 245)
	slotMenu  = image.Rect(2, 38, 64, 103)
	slotMsg   = image.Rect(2, 108, 64, 173)
	slotBack  = image.Rect(2, 178, 64, 243)
	mainRect  = image.Rect(66, 0, 481, 245)
	rightRect = image.Rect(481, 0, 600, 245)
	barField  = [2]image.Rectangle{image.Rect(483, 2, 598, 60), image.Rect(483, 60, 598, 118)}
	xpdrRect  = image.Rect(483, 122, 598, 177)
	rightKeys = image.Rect(483, 180, 598, 243)
	barRect   = image.Rect(0, 245, 600, 266)
	// annunciator bar cells (x edges)
	barCells = []int{0, 94, 184, 232, 313, 385, 600}
)

// Colours. The trainer draws dark keys with a light rim on a slate-blue
// background; cyan marks values that can be changed, white keys actions.
var (
	slate    = color.RGBA{41, 55, 69, 255}
	slateDk  = color.RGBA{24, 32, 41, 255}
	keyTop   = color.RGBA{50, 58, 68, 255}
	keyBot   = color.RGBA{8, 11, 15, 255}
	keyRim   = color.RGBA{112, 122, 134, 255}
	dim      = color.RGBA{92, 104, 116, 255}  // unavailable key captions
	label    = color.RGBA{220, 226, 232, 255} // field labels
	cyan     = color.RGBA{32, 224, 255, 255}
	green    = color.RGBA{0, 255, 0, 255}
	magenta  = color.RGBA{255, 0, 255, 255}
	yellow   = color.RGBA{255, 255, 0, 255}
	white    = color.RGBA{255, 255, 255, 255}
	black    = color.RGBA{0, 0, 0, 255}
	panelTop = color.RGBA{70, 80, 92, 255}
	panelBot = color.RGBA{28, 33, 40, 255}
	barBg    = color.RGBA{26, 26, 28, 255}
	barLine  = color.RGBA{70, 70, 74, 255}
	entryBg  = color.RGBA{96, 104, 112, 255} // data entry field
)

type colorT = color.Color

func colorRGBA(r, g, b uint8) color.RGBA { return color.RGBA{r, g, b, 255} }

func colorRGBAOf(c colorT) color.RGBA { return color.RGBAModel.Convert(c).(color.RGBA) }

// widePage is a page that also covers the right column (the keypad).
type widePage interface{ wide() bool }

// wideRect is the main area of a wide page.
var wideRect = image.Rect(66, 0, 600, 245)

// DrawScaled renders the screen at scale s (1..gfx.MaxScale).
func (u *Unit) DrawScaled(s int) *image.RGBA {
	u.mu.Lock()
	defer u.mu.Unlock()
	c := gfx.NewScaled(u.g.w, u.g.h, s)
	u.render(c)
	return c.Img
}

// Draw renders the screen at its native size.
func (u *Unit) Draw() *image.RGBA { return u.DrawScaled(1) }

// Size is the screen size in pixels: 600 x 266 (GTN 625) or 600 x 195 (GNC 355).
func (u *Unit) Size() (w, h int) { return u.g.w, u.g.h }

// screenRect is the whole screen.
func (u *Unit) screenRect() image.Rectangle { return image.Rect(0, 0, u.g.w, u.g.h) }

// render draws the whole screen and records the touch targets.
func (u *Unit) render(c *gfx.Canvas) {
	u.hits = u.hits[:0]
	p := u.top()
	if _, ok := p.(*cleanPage); ok {
		// the whole screen is dark and takes no touches until HOME
		c.Fill(u.screenRect(), black)
		p.draw(u, c, u.screenRect())
		return
	}
	if u.model == GNC355 {
		u.renderGNC(c, p)
		return
	}
	fk := p.keys(u)
	if u.model == GTN635 && u.knobOnCOM() {
		fk.hint = "Com Freq" // trainer Home page
	}
	u.drawLeft(c, fk)
	u.drawBar(c, fk)
	if w, ok := p.(widePage); ok && w.wide() {
		p.draw(u, c.Sub(wideRect), wideRect)
		return
	}
	u.drawRight(c, fk)
	p.draw(u, c.Sub(mainRect), mainRect)
	if u.model == GTN635 {
		u.drawVolume635(c)
	}
	if u.mapPopup {
		u.drawMAPPopup(c)
	} else {
		u.drawEFBPopup(c)
	}
}

func (u *Unit) drawLeft(c *gfx.Canvas, fk frameKeys) {
	c.FillGrad(leftRect, color.RGBA{36, 44, 54, 255}, color.RGBA{14, 18, 24, 255})
	if u.model == GTN635 {
		u.drawVolLabel(c)
	}
	if fk.menu != nil {
		u.drawKey(c, slotMenu, fk.menu)
	}
	if u.onStartup() {
		return // trainer: no MSG or Back key on the start-up screens
	}
	msg := &softKey{label: "MSG", icon: iconMsg, disabled: len(u.msgs) == 0, fn: func() {
		u.msgSeen = len(u.msgs)
		if _, ok := u.top().(*msgPage); !ok {
			u.push(&msgPage{})
		}
	}}
	u.drawKey(c, slotMsg, msg)
	if len(u.msgs) > u.msgSeen {
		c.RoundRect(slotMsg, 5, 2, yellow) // new message
	}
	switch {
	case fk.noBack:
	case fk.back != nil:
		u.drawKey(c, slotBack, fk.back)
	default:
		u.drawKey(c, slotBack, &softKey{label: "Back", icon: iconBack, fn: u.back})
	}
}

func (u *Unit) drawRight(c *gfx.Canvas, fk frameKeys) {
	c.FillGrad(rightRect, panelTop, panelBot)
	if u.model == GTN635 {
		u.drawCOM635(c) // the COM window takes the data fields' place
	} else {
		for i, r := range barField {
			u.drawBarField(c, r, u.barFields[i], i == 0)
		}
	}
	if fk.xpdr != nil {
		k := fk.xpdr
		drawKeyFace(c, xpdrRect, false)
		col := white
		if k.disabled {
			col = dim
		}
		c.Text(xpdrRect.Min.X+6, xpdrRect.Min.Y+3, "XPDR", col, gfx.Label)
		c.TextC(xpdrRect.Min.X+xpdrRect.Dx()/2, xpdrRect.Min.Y+20, k.label, col, gfx.Ident)
		if !k.disabled {
			u.hit(xpdrRect, k.fn)
		}
	} else {
		u.drawXPDR(c)
	}
	u.drawRightKeys(c, fk)
}

// drawXPDR is the XPDR window: the simulator's transponder code and mode.
// Touching it opens the XPDR page.
func (u *Unit) drawXPDR(c *gfx.Canvas) {
	c.FillRound(xpdrRect, 5, black)
	c.RoundRect(xpdrRect, 5, 1, keyRim)
	c.Text(xpdrRect.Min.X+6, xpdrRect.Min.Y+4, "XPDR", label, gfx.Label)
	mode := u.xpdrMode
	code := u.xpdrCode
	if code == "" {
		code, mode = "____", ""
	}
	c.TextR(xpdrRect.Max.X-6, xpdrRect.Min.Y+4, mode, label, gfx.Label)
	col := white
	if mode == "STBY" || mode == "OFF" {
		col = label
	}
	c.TextC(xpdrRect.Min.X+xpdrRect.Dx()/2, xpdrRect.Min.Y+19, code, col, gfx.Value)
	u.hit(xpdrRect, func() { u.push(&xpdrPage{}) })
}

func (u *Unit) drawRightKeys(c *gfx.Canvas, fk frameKeys) {
	switch len(fk.right) {
	case 1:
		u.drawKey(c, rightKeys, fk.right[0])
	case 2:
		w := rightKeys.Dx() / 2
		u.drawKey(c, image.Rect(rightKeys.Min.X, rightKeys.Min.Y, rightKeys.Min.X+w-1, rightKeys.Max.Y), fk.right[0])
		u.drawKey(c, image.Rect(rightKeys.Min.X+w+1, rightKeys.Min.Y, rightKeys.Max.X, rightKeys.Max.Y), fk.right[1])
	}
}

// drawBarField draws one of the right column's data fields.
func (u *Unit) drawBarField(c *gfx.Canvas, r image.Rectangle, f field, first bool) {
	cx := r.Min.X + r.Dx()/2
	c.TextC(cx, r.Min.Y+3, f.label(), label, gfx.Label)
	num, unit := f.value(u)
	drawValueUnit(c, cx, r.Min.Y+20, num, unit, white, gfx.Value, 1)
	if first {
		c.HLine(r.Min.X+8, r.Max.X-8, r.Max.Y-1, color.RGBA{120, 130, 140, 255})
	}
}

func (u *Unit) drawBar(c *gfx.Canvas, fk frameKeys) {
	c.Fill(barRect, barBg)
	c.HLine(0, ScreenW-1, barRect.Min.Y, barLine)
	for _, x := range barCells[1 : len(barCells)-1] {
		c.VLine(x, barRect.Min.Y+2, barRect.Max.Y-2, barLine)
	}
	cell := func(i int, s string, col color.Color) {
		x := (barCells[i] + barCells[i+1]) / 2
		c.TextC(x, barRect.Min.Y+3, s, col, gfx.Body)
	}
	if u.onStartup() {
		cell = func(int, string, color.Color) {} // trainer: no annunciations yet
	}
	if u.state.Valid {
		mode := string(u.sol.Mode)
		if mode == "" {
			mode = "ENR"
		}
		// LOI in yellow: the position's integrity is not assured for the
		// phase of flight; a downgraded approach shows its level in yellow
		switch {
		case u.sol.LOI:
			cell(1, "LOI", yellow)
		case u.sol.Downgraded:
			cell(1, mode, yellow)
		default:
			cell(1, mode, green)
		}
	}
	cell(3, "GPS", magenta) // CDI source: the 625 navigates by GPS only
	// terrain alert annunciation (first cell)
	if a := u.terr.alert; a != terrain.NoAlert {
		bg := colorT(yellow)
		if a == terrain.Warning {
			bg = colorRGBA(220, 0, 0)
		}
		cr := image.Rect(barCells[0]+2, barRect.Min.Y+2, barCells[1]-2, barRect.Max.Y-1)
		c.Fill(cr, bg)
		c.TextC((barCells[0]+barCells[1])/2, barRect.Min.Y+3, "TERRAIN", black, gfx.Body)
	} else if u.terr.inhibit && u.terrain != nil {
		cell(0, "TER INH", yellow)
	}
	if u.sol.OBSAnnun != "" {
		col := colorT(cyan)
		if u.sol.OBSAnnun == "SUSP" {
			col = magenta // trainer
		}
		cell(4, u.sol.OBSAnnun, col)
	}
	if u.drawAlert(c) {
		return // a waypoint alert takes the hint's place
	}
	if fk.hint != "" {
		x := barRect.Max.X - 16
		c.TextR(x-4, barRect.Min.Y+4, fk.hint, label, gfx.Label)
		y := barRect.Min.Y + 5
		c.FillPoly([][2]float64{{float64(x), float64(y)}, {float64(x + 10), float64(y + 6)}, {float64(x), float64(y + 12)}}, label)
	}
}

// drawKey draws a touch key and registers it.
func (u *Unit) drawKey(c *gfx.Canvas, r image.Rectangle, k *softKey) {
	drawKeyFace(c, r, false)
	col := white
	if k.disabled {
		col = dim
	}
	if k.icon != iconNone {
		th := gfx.LineH(gfx.Body) * len(splitLines(k.label))
		ih := r.Dy() - th - 8
		drawIcon(c, k.icon, image.Rect(r.Min.X+4, r.Min.Y+4, r.Max.X-4, r.Min.Y+4+ih), k.disabled)
		drawCaption(c, image.Rect(r.Min.X, r.Max.Y-th-3, r.Max.X, r.Max.Y-3), k.label, col, gfx.Body)
	} else {
		drawCaption(c, r, k.label, col, gfx.Body)
	}
	if !k.disabled && k.fn != nil {
		u.hit(r, k.fn)
	}
}

// drawKeyFace paints a key's background: dark, shaded, light rim.
func drawKeyFace(c *gfx.Canvas, r image.Rectangle, selected bool) {
	if selected {
		c.FillRoundGrad(r, 5, color.RGBA{230, 245, 255, 255}, color.RGBA{150, 200, 235, 255})
		c.RoundRect(r, 5, 1, white)
		return
	}
	c.FillRoundGrad(r, 5, keyTop, keyBot)
	c.RoundRect(r, 5, 1, keyRim)
}

// drawCaption centres one or two lines of text (split at '\n') in r.
func drawCaption(c *gfx.Canvas, r image.Rectangle, s string, col color.Color, size int) {
	lines := splitLines(s)
	lh := gfx.LineH(size)
	y := r.Min.Y + (r.Dy()-lh*len(lines))/2
	for _, l := range lines {
		c.TextC(r.Min.X+r.Dx()/2, y, l, col, size)
		y += lh
	}
}

func splitLines(s string) []string {
	var out []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}

// drawValueUnit draws a large value followed by a smaller unit on the same
// baseline ("16.6 NM", "0 KT"). align: 0 left at x, 1 centred, 2 right.
func drawValueUnit(c *gfx.Canvas, x, y int, num, unit string, col color.Color, size, align int) {
	us := gfx.Body
	if size <= gfx.Ident {
		us = gfx.Label
	}
	w := gfx.TextW(num, size)
	if unit != "" {
		if unit != "°" {
			w += 3
		}
		w += gfx.TextW(unit, us)
	}
	switch align {
	case 1:
		x -= w / 2
	case 2:
		x -= w
	}
	c.Text(x, y, num, col, size)
	if unit == "" {
		return
	}
	ux := x + gfx.TextW(num, size)
	if unit == "°" {
		c.Text(ux, y, unit, col, size)
		return
	}
	ux += 3
	c.Text(ux, y+gfx.Ascent(size)-gfx.Ascent(us), unit, col, us)
}

// drawTitle draws a page title centred at the top of the main area.
func drawTitle(c *gfx.Canvas, r image.Rectangle, ic icon, s string) {
	w := gfx.TextW(s, gfx.Body)
	x := r.Min.X + (r.Dx()-w)/2
	if ic != iconNone {
		drawIcon(c, ic, image.Rect(x-24, r.Min.Y+3, x-4, r.Min.Y+21), false)
	}
	c.Text(x, r.Min.Y+4, s, white, gfx.Body)
}

// fillSlate paints the textured blue-grey background of menu pages.
func fillSlate(c *gfx.Canvas, r image.Rectangle) {
	c.FillGrad(r, slate, slateDk)
}
