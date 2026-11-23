package unit

import (
	"image"
	"math"

	"github.com/irai/fshub/gns/gfx"
)

// ---- Default Navigation page ----

// dnavPage: six user fields, the from / to / next strip, a CDI and the OBS
// key (trainer layout).
type dnavPage struct{ menu bool }

func (p *dnavPage) title() string { return "Default Navigation" }

func (p *dnavPage) keys(u *Unit) frameKeys {
	return frameKeys{
		menu: &softKey{label: "Menu", icon: iconMenu, fn: func() { p.menu = !p.menu }},
		right: []*softKey{{label: "Map", icon: iconMap, fn: func() {
			u.back()
			u.push(&mapPage{})
		}}},
	}
}

var (
	dnavX     = [3]int{141, 273, 404}
	dnavY     = [2]int{29, 92}
	dnavStrip = image.Rect(72, 144, 474, 175)
	dnavCDI   = image.Rect(156, 198, 396, 226)
	dnavOBS   = image.Rect(398, 181, 468, 244)
)

func (p *dnavPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	drawTitle(c, r, iconDNav, "Default Navigation")
	for i, f := range u.dnavFields {
		x, y := dnavX[i%3], dnavY[i/3]
		c.TextC(x, y, f.label(), label, gfx.Label)
		num, unit := f.value(u)
		drawValueUnit(c, x, y+17, num, unit, white, gfx.Value, 1)
		i := i
		u.hit(image.Rect(x-62, y-4, x+62, y+56), func() {
			u.push(&fieldPage{target: &u.dnavFields[i], def: defaultDNavFields[i]})
		})
	}

	// from -> to -> next
	c.FillRound(dnavStrip, 5, black)
	c.RoundRect(dnavStrip, 5, 1, keyRim)
	from, to, next := "______", "______", "______"
	if u.sol.Active {
		to = u.sol.ToIdent
		if u.sol.FromIdent != "" {
			from = u.sol.FromIdent
		}
		if fp := u.Nav.Plan(); fp != nil {
			if i := u.Nav.ActiveIndex(); i >= 0 && i+1 < len(fp.Waypoints) {
				next = fp.Waypoints[i+1].Ident
			}
		}
	}
	cy := dnavStrip.Min.Y + (dnavStrip.Dy()-gfx.LineH(gfx.Body))/2
	w := dnavStrip.Dx() / 3
	c.TextC(dnavStrip.Min.X+w/2, cy, from, white, gfx.Body)
	c.TextC(dnavStrip.Min.X+w+w/2, cy, to, magenta, gfx.Body)
	c.TextC(dnavStrip.Min.X+2*w+w/2, cy, next, white, gfx.Body)
	drawArrow(c, dnavStrip.Min.X+w, dnavStrip.Min.Y+dnavStrip.Dy()/2, magenta)
	drawArrow(c, dnavStrip.Min.X+2*w, dnavStrip.Min.Y+dnavStrip.Dy()/2, white)

	drawCDI(u, c, dnavCDI)

	// OBS key: toggles OBS / SUSP (guide figure 1-9)
	obsOn, _ := u.Nav.OBS()
	k := &softKey{label: "OBS", disabled: !u.sol.Active, fn: func() {
		u.Nav.PressOBS()
		u.sol = u.Nav.Update(u.state)
	}}
	drawKeyFace(c, dnavOBS, obsOn)
	col := white
	if k.disabled {
		col = dim
	} else if obsOn {
		col = black
	}
	c.Ring(dnavOBS.Min.X+dnavOBS.Dx()/2, dnavOBS.Min.Y+20, 13, 1, col)
	c.HLine(dnavOBS.Min.X+16, dnavOBS.Max.X-16, dnavOBS.Min.Y+20, col)
	c.VLine(dnavOBS.Min.X+dnavOBS.Dx()/2, dnavOBS.Min.Y+6, dnavOBS.Min.Y+34, col)
	c.TextC(dnavOBS.Min.X+dnavOBS.Dx()/2, dnavOBS.Max.Y-gfx.LineH(gfx.Body)-3, "OBS", col, gfx.Body)
	if !k.disabled {
		u.hit(dnavOBS, k.fn)
	}

	if p.menu {
		mr := image.Rect(r.Min.X+90, r.Min.Y+50, r.Max.X-90, r.Min.Y+130)
		c.FillRound(mr, 6, slateDk)
		c.RoundRect(mr, 6, 1, keyRim)
		u.block(mr)
		kr := image.Rect(mr.Min.X+10, mr.Min.Y+10, mr.Max.X-10, mr.Max.Y-10)
		drawKeyFace(c, kr, false)
		drawCaption(c, kr, "Restore Defaults", white, gfx.Body)
		u.hit(kr, func() { u.dnavFields = defaultDNavFields; p.menu = false })
	}
}

// drawArrow draws a small right-pointing arrow centred on (x,y).
func drawArrow(c *gfx.Canvas, x, y int, col colorT) {
	c.ThickLine(x-7, y, x+3, y, 2, col)
	fx, fy := float64(x), float64(y)
	c.FillPoly([][2]float64{{fx + 1, fy - 5}, {fx + 8, fy}, {fx + 1, fy + 5}}, col)
}

// drawCDI draws the horizontal deviation bar: two dots each side of the
// centre, a magenta needle (GPS) and a TO/FROM triangle.
func drawCDI(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.FillRound(r, 6, black)
	c.RoundRect(r, 6, 1, keyRim)
	cx, cy := r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2
	step := r.Dx() / 6
	for i := -2; i <= 2; i++ {
		if i != 0 {
			c.Ring(cx+i*step, cy, 3, 1, white)
		}
	}
	if !u.sol.Active || !u.state.Valid {
		c.FillPoly([][2]float64{{float64(cx), float64(cy - 6)}, {float64(cx + 6), float64(cy)}, {float64(cx), float64(cy + 6)}, {float64(cx - 6), float64(cy)}}, white)
		return
	}
	// needle: +1 full scale right (fly right) = two dots
	d := math.Max(-1.2, math.Min(1.2, u.sol.CDI))
	nx := cx + int(d*float64(2*step))
	c.Fill(image.Rect(nx-2, r.Min.Y+4, nx+2, r.Max.Y-4), magenta)
	// TO / FROM triangle at the centre
	fx, fy := float64(cx), float64(cy)
	switch u.sol.ToFrom {
	case "TO":
		c.FillPoly([][2]float64{{fx - 7, fy + 5}, {fx, fy - 7}, {fx + 7, fy + 5}}, white)
	case "FROM":
		c.FillPoly([][2]float64{{fx - 7, fy - 5}, {fx, fy + 7}, {fx + 7, fy - 5}}, white)
	}
}
