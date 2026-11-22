package unit

// Active Flight Plan options "Closest Point of FPL?" and "Parallel Track?"
// (pilot guide section 4, pp. 75-77). Window layouts are ours; the trainer
// windows have not been compared yet.

import (
	"errors"
	"fmt"
	"image"
	"math"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
)

// ---- Closest Point of FPL ----
//
// "A window appears with the reference waypoint field highlighted. Use the
// small and large right knobs to enter the identifier of the reference
// waypoint and press ENT. The unit displays the bearing (BRG) and distance
// (DIST) to the closest point along the flight plan, from the selected
// reference waypoint. To create a user waypoint at this location and add it
// to the flight plan, highlight 'Load?' and press ENT. The name for the new
// user waypoint is derived from the identifier of the reference waypoint."

type closestPage struct {
	ed   identEdit
	ref  *navdb.Waypoint
	cp   nav.ClosestPoint
	name string
	sel  int // 0 reference field, 1 Load?
}

func newClosestPage() *closestPage { return &closestPage{} }

func (p *closestPage) title() string         { return "CLOSEST POINT OF FPL" }
func (p *closestPage) cursorOn(u *Unit) bool { return true }

func (p *closestPage) turn(u *Unit, k Knob, n int) {
	if p.sel != 0 {
		if k == RightOuter && n < 0 {
			p.sel = 0
		}
		return
	}
	if k == RightInner {
		p.ed.turnChar(u, n)
		p.ref = nil
	} else {
		p.ed.move(n)
	}
}

func (p *closestPage) key(u *Unit, k Key) bool {
	switch k {
	case KeyENT:
		if p.sel == 1 {
			p.load(u)
			return true
		}
		p.compute(u)
		return true
	case KeyCLR, KeyRightPush:
		u.setOverlay(newFPLGroup())
		return true
	}
	return false
}

func (p *closestPage) compute(u *Unit) {
	w := p.ed.resolve(u)
	p.ed.cancel()
	if w == nil {
		u.msgs = append(u.msgs, "Waypoint not found")
		return
	}
	p.ref = w
	p.ed.text = w.Ident
	cp, err := u.Nav.Plan().ClosestPoint(w.Pos)
	name := u.closestName(w.Ident)
	if err != nil || name == "" {
		p.ref = nil
		u.msgs = append(u.msgs, "Invalid closest pt of FPL")
		return
	}
	p.cp, p.name, p.sel = cp, name, 1
}

func (p *closestPage) load(u *Unit) {
	w := u.addUserWpt(p.name, p.cp.Pos)
	u.Nav.InsertClosestPoint(p.cp.Leg, w)
	u.sol = u.Nav.Update(u.state)
	u.setOverlay(newFPLGroup())
}

// closestName derives a unique user waypoint name from the reference ident:
// the ident itself when free, else its first characters and a number
// ("YSCN1", "YSC12"); "" when none is free.
func (u *Unit) closestName(ref string) string {
	free := func(s string) bool { return len(u.DB.Find(s, geo.LatLon{})) == 0 }
	base := ref
	if len(base) > 5 {
		base = base[:5]
	}
	for i := 1; i < 100; i++ {
		n := fmt.Sprint(i)
		b := base
		if len(b)+len(n) > 5 {
			b = b[:5-len(n)]
		}
		if s := b + n; free(s) {
			return s
		}
	}
	return ""
}

func (p *closestPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	x := r.Min.X + 6
	y := r.Min.Y + 2
	c.TextC(r.Min.X+r.Dx()/2, y, "CLOSEST POINT OF FPL", gfx.White, gfx.Normal)
	y += gfx.CharH + 10
	c.Text(x, y, "REFERENCE WPT", gfx.Cyan, gfx.Small)
	drawIdent(c, x+110, y, &p.ed, u.cursor && p.sel == 0 && !p.ed.editing)
	y += gfx.CharH + 8
	if p.ref == nil {
		return
	}
	brg := geo.Norm360(p.cp.BrgTrue - u.state.MagVar)
	c.Text(x, y, "BRG", gfx.Cyan, gfx.Small)
	c.Text(x+110, y, fmt.Sprintf("%03.0f°", brg), gfx.Green, gfx.Normal)
	y += gfx.CharH + 2
	c.Text(x, y, "DIST", gfx.Cyan, gfx.Small)
	c.Text(x+110, y, fmtNM(p.cp.DistNM), gfx.Green, gfx.Normal)
	y += gfx.CharH + 2
	c.Text(x, y, "USER WPT", gfx.Cyan, gfx.Small)
	c.Text(x+110, y, p.name, gfx.Green, gfx.Normal)
	y += gfx.CharH + 10
	field(c, r.Max.X-60, y, "Load?", u.cursor && p.sel == 1)
}

// ---- Parallel Track ----
//
// "Turn the small and large right knobs to set the Offset Distance value
// and then press ENT. Turn the large right knob to highlight the Offset
// Direction. Turn the small right knob to select the desired Offset
// Direction and press ENT. Activate? is highlighted. Press ENT to activate
// the selected Parallel Track. Or, press CLR or the small right knob (CRSR)
// to cancel." With a parallel track active the window offers "Cancel?".

type ptkPage struct {
	distNM float64
	left   bool
	sel    int // 0 distance, 1 direction, 2 Activate?/Cancel?
}

func newPTKPage(u *Unit) *ptkPage {
	p := &ptkPage{distNM: 1}
	if u.Nav.ParallelTrack() != 0 {
		p.sel = 2
	}
	return p
}

func (p *ptkPage) title() string         { return "PARALLEL TRACK" }
func (p *ptkPage) cursorOn(u *Unit) bool { return true }

func (p *ptkPage) turn(u *Unit, k Knob, n int) {
	if u.Nav.ParallelTrack() != 0 {
		return
	}
	if k == RightOuter {
		p.sel = clamp(p.sel+n, 0, 2)
		return
	}
	switch p.sel {
	case 0:
		p.distNM = math.Max(1, math.Min(nav.MaxPTKNM, p.distNM+float64(n)))
	case 1:
		p.left = !p.left
	}
}

func (p *ptkPage) key(u *Unit, k Key) bool {
	switch k {
	case KeyENT:
		if u.Nav.ParallelTrack() != 0 {
			u.Nav.SetParallelTrack(0)
			u.setOverlay(newFPLGroup())
			return true
		}
		if p.sel < 2 {
			p.sel++
			return true
		}
		off := p.distNM
		if p.left {
			off = -off
		}
		if err := u.Nav.SetParallelTrack(off); errors.Is(err, nav.ErrPTKGeometry) {
			u.msgs = append(u.msgs, "Bad geometry, parallel offset not activated")
		}
		u.sol = u.Nav.Update(u.state)
		u.setOverlay(newFPLGroup())
		return true
	case KeyCLR, KeyRightPush:
		u.setOverlay(newFPLGroup())
		return true
	}
	return false
}

func (p *ptkPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	x := r.Min.X + 6
	y := r.Min.Y + 2
	c.TextC(r.Min.X+r.Dx()/2, y, "PARALLEL TRACK", gfx.White, gfx.Normal)
	y += gfx.CharH + 10
	if off := u.Nav.ParallelTrack(); off != 0 {
		dir := "Right"
		if off < 0 {
			dir = "Left"
		}
		c.Text(x, y, "OFFSET", gfx.Cyan, gfx.Small)
		c.Text(x+110, y, fmt.Sprintf("%.0fnm %s", math.Abs(off), dir), gfx.Green, gfx.Normal)
		y += gfx.CharH + 10
		field(c, r.Max.X-64, y, "Cancel?", u.cursor)
		return
	}
	sel := func(i int) bool { return u.cursor && p.sel == i }
	c.Text(x, y, "OFFSET DISTANCE", gfx.Cyan, gfx.Small)
	field(c, x+110, y, fmt.Sprintf("%2.0fnm", p.distNM), sel(0))
	y += gfx.CharH + 4
	dir := "Right"
	if p.left {
		dir = "Left"
	}
	c.Text(x, y, "OFFSET DIRECTION", gfx.Cyan, gfx.Small)
	field(c, x+110, y, dir, sel(1))
	y += gfx.CharH + 10
	field(c, r.Max.X-72, y, "Activate?", sel(2))
}
