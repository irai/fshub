package unit

import (
	"fmt"
	"image"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
)

// obsPage sets the OBS course on the unit. The pilot guide says the course
// is set "using the OBS Page, or an external OBS selector on your HSI or
// CDI" without describing the page; this layout is ours (not yet compared
// with the trainer). Small right knob: 1°, large right knob: 10°, ENT or CLR
// returns.
type obsPage struct{}

func (p *obsPage) title() string { return "OBS" }

func (p *obsPage) cursorOn(u *Unit) bool { return true }

func (p *obsPage) turn(u *Unit, k Knob, n int) {
	on, crs := u.Nav.OBS()
	if !on {
		return
	}
	step := float64(n)
	if k == RightOuter {
		step *= 10
	}
	u.Nav.SetOBSCourse(crs + step)
	u.sol = u.Nav.Update(u.state)
}

func (p *obsPage) key(u *Unit, k Key) bool {
	switch k {
	case KeyENT, KeyCLR, KeyRightPush:
		u.closeOverlay()
		return true
	}
	return false
}

func (p *obsPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	x := r.Min.X + 6
	y := r.Min.Y + 2
	c.TextC(r.Min.X+r.Dx()/2, y, "OBS COURSE", gfx.White, gfx.Normal)
	y += gfx.CharH + 10
	on, crs := u.Nav.OBS()
	if !on {
		c.Text(x, y, "OBS mode is off", gfx.Cyan, gfx.Normal)
		return
	}
	s := u.sol
	c.Text(x, y, "WAYPOINT", gfx.Cyan, gfx.Small)
	c.Text(x+90, y-2, s.ToIdent, gfx.Green, gfx.Large)
	y += gfx.LineH(gfx.Large) + 6
	c.Text(x, y+4, "COURSE", gfx.Cyan, gfx.Small)
	val := fmt.Sprintf("%03.0f", geo.Norm360(crs))
	lg := gfx.LineH(gfx.Large)
	c.Fill(image.Rect(x+88, y-1, x+90+gfx.TextW(val, gfx.Large)+12, y+lg), gfx.Green)
	c.ValueUnit(x+90, y, val, "°", "M", gfx.Black, gfx.Large, 0)
	y += lg + 8
	brg, dis := u.brgDis(s.ToWaypoint.Pos)
	c.Text(x, y, "BRG", gfx.Cyan, gfx.Small)
	c.Text(x+90, y, brg, gfx.Green, gfx.Normal)
	y += gfx.CharH + 2
	c.Text(x, y, "DIS", gfx.Cyan, gfx.Small)
	c.Text(x+90, y, dis, gfx.Green, gfx.Normal)
	y += gfx.CharH + 2
	c.Text(x, y, "TO/FROM", gfx.Cyan, gfx.Small)
	c.Text(x+90, y, s.ToFrom, gfx.Green, gfx.Normal)
	y += gfx.CharH + 10
	c.Text(x, y, "Small knob 1°, large knob 10°", gfx.Cyan, gfx.Small)
}
