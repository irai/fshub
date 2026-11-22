package unit

import (
	"fmt"
	"image"
	"image/color"
	"math"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
)

// dataItem is one of the user-selectable data fields (pilot guide, Default NAV Page).
type dataItem int

const (
	itemBRG dataItem = iota
	itemDIS
	itemDTK
	itemESA
	itemETA
	itemETE
	itemFLOW
	itemGS
	itemMSA
	itemTKE
	itemTRK
	itemVSR
	itemXTK
	itemCount
)

func (d dataItem) label() string {
	return [...]string{"BRG", "DIS", "DTK", "ESA", "ETA", "ETE", "FLOW", "GS", "MSA", "TKE", "TRK", "VSR", "XTK"}[d]
}

// value returns the formatted value; destination-dependent items are blank
// until a destination is selected (guide: "appear as blank lines").
func (u *Unit) itemValue(d dataItem) string {
	s := u.sol
	if !u.state.Valid {
		return "____"
	}
	switch d {
	case itemGS:
		if s.GSKt < 100 {
			return fmt.Sprintf("%.1fkt", s.GSKt) // trainer shows "0.0kt"
		}
		return fmt.Sprintf("%.0fkt", s.GSKt)
	case itemTRK:
		return fmtDeg(s.TRKMag)
	case itemVSR:
		// blank until a VNAV profile is set, and again within 500 ft of the target (guide)
		if st := u.vnavCompute(); st.valid && !st.nearTarget {
			return fmt.Sprintf("%.0ffpm", st.vsrFpm)
		}
		return "____"
	case itemFLOW:
		if u.fuel.flowGPH > 0 {
			return fmt.Sprintf("%.1fgh", u.fuel.flowGPH)
		}
		return "____"
	case itemMSA:
		// highest terrain within 10 NM, cleared Grid MORA style (needs -terrain data)
		if u.terr.msaOK {
			return fmt.Sprintf("%.0fft", u.terr.msa)
		}
		return "____"
	case itemESA:
		// highest terrain within 10 NM of the route ahead; blank with no route
		if s.Active && u.terr.esaOK {
			return fmt.Sprintf("%.0fft", u.terr.esa)
		}
		return "____"
	}
	if !s.Active {
		return "____"
	}
	switch d {
	case itemBRG:
		return fmtDeg(s.BRGMag)
	case itemDIS:
		return fmtNM(s.DISNM)
	case itemDTK:
		return fmtDeg(s.DTKMag)
	case itemETE:
		return fmtDur(s.ETE)
	case itemETA:
		return u.fmtClock(s.ETA)
	case itemTKE:
		dir := "R"
		if s.TKE < 0 {
			dir = "L"
		}
		return fmt.Sprintf("%.0f°%s", math.Abs(s.TKE), dir)
	case itemXTK:
		dir := "R"
		if s.XTKNM < 0 {
			dir = "L"
		}
		return fmt.Sprintf("%.2f%s", math.Abs(s.XTKNM), dir)
	}
	return "____"
}

// defaultNavFields are the factory fields observed on the trainer (main
// software as shipped with the 400W/500W trainer): DIS, BRG, DTK across the
// top and GS, TRK either side of the CDI. (The pilot guide text lists
// DTK/DIS/GS/ETE; the trainer is taken as the reference.)
var defaultNavFields = [5]dataItem{itemDIS, itemBRG, itemDTK, itemGS, itemTRK}

type defaultNavPage struct {
	fields   [5]dataItem
	changing bool
	sel      int
}

func newDefaultNavPage() *defaultNavPage { return &defaultNavPage{fields: defaultNavFields} }

func (p *defaultNavPage) title() string { return "DEFAULT NAV" }

func (p *defaultNavPage) cursorOn(u *Unit) bool { return p.changing }

func (p *defaultNavPage) key(u *Unit, k Key) bool {
	switch k {
	case KeyMENU:
		u.openMenu("DEFAULT NAV PAGE MENU",
			menuItem{label: "Change Fields?", fn: func() { p.changing, p.sel = true, 0; u.cursor = true }},
			menuItem{label: "Restore Defaults?", fn: func() { p.fields = defaultNavFields }},
		)
		return true
	case KeyENT, KeyRightPush:
		if p.changing {
			p.changing = false
			u.cursor = false
			return true
		}
	}
	return false
}

func (p *defaultNavPage) turn(u *Unit, k Knob, n int) {
	if !p.changing {
		return
	}
	if k == RightOuter {
		p.sel = clamp(p.sel+n, 0, len(p.fields)-1)
		return
	}
	p.fields[p.sel] = dataItem(((int(p.fields[p.sel])+n)%int(itemCount) + int(itemCount)) % int(itemCount))
}

// draw lays the page out as observed on the trainer: three fields across the
// top (label above value), the track-up map, the active leg and a boxed CDI,
// with one field either side of the CDI.
func (p *defaultNavPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fieldAt := func(i, x, y int, align int) {
		lbl := p.fields[i].label()
		val := u.itemValue(p.fields[i])
		sel := p.changing && u.cursor && p.sel == i
		put := func(y int, s string, col color.Color, inv bool) {
			switch align {
			case 0:
				x := x
				if inv {
					c.TextInv(x, y, s, col, 1)
				} else {
					c.Text(x, y, s, col, 1)
				}
			case 1:
				if inv {
					c.TextInv(x-gfx.TextW(s, 1)/2, y, s, col, 1)
				} else {
					c.TextC(x, y, s, col, 1)
				}
			default:
				if inv {
					c.TextInv(x-gfx.TextW(s, 1), y, s, col, 1)
				} else {
					c.TextR(x, y, s, col, 1)
				}
			}
		}
		put(y, lbl, gfx.Cyan, false)
		put(y+gfx.CharH, val, gfx.Green, sel)
	}
	x0, xm, x1 := r.Min.X+3, r.Min.X+r.Dx()/2, r.Max.X-3
	fieldAt(0, x0, r.Min.Y+1, 0)
	fieldAt(1, xm, r.Min.Y+1, 1)
	fieldAt(2, x1, r.Min.Y+1, 2)
	bottomY := r.Max.Y - 2*gfx.CharH - 1
	fieldAt(3, x0, bottomY, 0)
	fieldAt(4, x1, bottomY, 2)

	// look-ahead map, track up, present position bottom centre
	cdiH := 22
	mapR := image.Rect(r.Min.X, r.Min.Y+2*gfx.CharH+3, r.Max.X, bottomY-gfx.CharH-4)
	rng := navRanges[u.navRange]
	v := mapView{r: mapR, acft: image.Pt(mapR.Min.X+mapR.Dx()/2, mapR.Max.Y-10),
		pxPerNM: float64(mapR.Dy()-10) / rng, rotation: u.state.TrackTrue, pos: u.state.Pos}
	sub := &gfx.Canvas{Img: c.Img.SubImage(mapR).(*image.RGBA)}
	u.drawMap(sub, v, false, 1)
	c.Text(mapR.Min.X+2, mapR.Max.Y-gfx.CharH, fmtRange(rng), gfx.Green, 1)

	// active leg line above the CDI
	legY := bottomY - gfx.CharH - 2
	cx := r.Min.X + r.Dx()/2
	if u.sol.Active {
		u.drawActiveLeg(c, cx, legY)
	}

	// CDI, boxed, between the two bottom fields
	u.drawCDI(c, image.Rect(r.Min.X+60, r.Max.Y-cdiH-1, r.Max.X-60, r.Max.Y-1))
}

func (u *Unit) drawActiveLeg(c *gfx.Canvas, cx, y int) {
	s := u.sol
	if s.DirectTo || s.FromIdent == "" {
		// direct-to symbol: a "D" with an arrow through it
		w := gfx.TextW(s.ToIdent, 1) + 22
		x := cx - w/2
		c.Text(x, y, "D", gfx.Magenta, 1)
		c.ThickLine(x-2, y+6, x+14, y+6, 2, gfx.Magenta)
		c.Line(x+11, y+3, x+14, y+6, gfx.Magenta)
		c.Line(x+11, y+9, x+14, y+6, gfx.Magenta)
		c.Text(x+20, y, s.ToIdent, gfx.Magenta, 1)
		return
	}
	a := s.FromIdent
	w := gfx.TextW(a, 1) + 24 + gfx.TextW(s.ToIdent, 1)
	x := cx - w/2
	c.Text(x, y, a, gfx.Magenta, 1)
	ax := x + gfx.TextW(a, 1) + 4
	c.ThickLine(ax, y+6, ax+15, y+6, 2, gfx.Magenta)
	c.Line(ax+12, y+3, ax+15, y+6, gfx.Magenta)
	c.Line(ax+12, y+9, ax+15, y+6, gfx.Magenta)
	c.Text(ax+20, y, s.ToIdent, gfx.Magenta, 1)
}

// drawCDI draws the graphic CDI as seen on the trainer: a cyan box with two
// dots each side of centre, and a green TO/FROM triangle that moves with the
// course deviation.
func (u *Unit) drawCDI(c *gfx.Canvas, r image.Rectangle) {
	c.Rect(r, gfx.Cyan)
	cx := r.Min.X + r.Dx()/2
	cy := r.Min.Y + r.Dy()/2
	half := r.Dx()/2 - 6
	for _, i := range []int{-2, -1, 1, 2} {
		x := cx + i*half/2
		c.Fill(image.Rect(x-1, cy-1, x+2, cy+2), gfx.Cyan)
	}
	if !u.sol.Active {
		return
	}
	nx := cx + int(math.Round(u.sol.CDI*float64(half)))
	col := gfx.Green
	if u.sol.ToFrom == "FROM" {
		// pointing down
		for dy := 0; dy <= 6; dy++ {
			c.HLine(nx-6+dy, nx+6-dy, cy-4+dy, col)
		}
	} else {
		for dy := 0; dy <= 6; dy++ {
			c.HLine(nx-dy, nx+dy, cy-4+dy, col)
		}
	}
	c.Fill(image.Rect(nx-1, cy+3, nx+2, r.Max.Y-2), col)
}

// ---- Map page ----

type mapPage struct{}

func (p *mapPage) title() string               { return "MAP" }
func (p *mapPage) cursorOn(u *Unit) bool       { return false }
func (p *mapPage) turn(u *Unit, k Knob, n int) {}

// key: CLR steps through the four declutter levels (quick reference: "Press
// the CLR key momentarily to change the amount of map detail").
func (p *mapPage) key(u *Unit, k Key) bool {
	if k == KeyCLR {
		u.declutter = (u.declutter + 1) % 4
		return true
	}
	return false
}

func (p *mapPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	rng := mapRanges[u.mapRange]
	rot, orient := 0.0, "NORTH UP"
	if u.mapTrackUp {
		rot, orient = u.state.TrackTrue, "TRACK UP"
	}
	v := mapView{r: r, acft: image.Pt(r.Min.X+r.Dx()/2, r.Min.Y+r.Dy()/2),
		pxPerNM: float64(r.Dy()) / rng, rotation: rot, pos: u.state.Pos}
	u.drawMap(c, v, true, u.declutter)
	label := fmtRange(rng)
	if u.declutter > 0 {
		label += fmt.Sprintf(" -%d", u.declutter)
	}
	c.Text(r.Min.X+2, r.Max.Y-gfx.CharH-1, label, gfx.Green, 1)
	c.TextR(r.Max.X-2, r.Min.Y+2, orient, gfx.Cyan, 1)
}

// ---- NAVCOM page ----

// navcomPage lists the frequencies of the departure or arrival airport
// (or the nearest airport with no plan). ENT loads the highlighted
// frequency into the COM or VLOC standby field.
type navcomPage struct {
	useDeparture bool
	sel          int
}

func (p *navcomPage) title() string { return "NAVCOM" }

func (p *navcomPage) airport(u *Unit) *navdb.Waypoint {
	if fp := u.Nav.Plan(); fp != nil && len(fp.Waypoints) > 0 {
		w := fp.Waypoints[len(fp.Waypoints)-1]
		if p.useDeparture {
			w = fp.Waypoints[0]
		}
		if w.Kind == navdb.Airport {
			return w
		}
	}
	if d := u.Nav.DirectTarget(); d != nil && d.Kind == navdb.Airport {
		return d
	}
	if n := u.nearest[navdb.Airport]; len(n) > 0 {
		return n[0].W
	}
	return nil
}

func (p *navcomPage) cursorOn(u *Unit) bool {
	p.sel = 0
	return true
}

func (p *navcomPage) turn(u *Unit, k Knob, n int) {
	a := p.airport(u)
	if k == RightInner && p.sel == 0 {
		p.useDeparture = !p.useDeparture
		return
	}
	max := 0
	if a != nil {
		max = len(a.Freqs)
	}
	p.sel = clamp(p.sel+n, 0, max)
}

func (p *navcomPage) key(u *Unit, k Key) bool {
	if k == KeyENT && u.cursor && p.sel > 0 {
		if a := p.airport(u); a != nil && p.sel <= len(a.Freqs) {
			if u.Radio.SetStandby(a.Freqs[p.sel-1].MHz) {
				u.radiosChanged()
			}
		}
		return true
	}
	return false
}

func (p *navcomPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	x := r.Min.X + 4
	y := r.Min.Y + 2
	a := p.airport(u)
	which := "ARRIVAL"
	if p.useDeparture {
		which = "DEPARTURE"
	}
	if a == nil {
		c.Text(x, y, "NO AIRPORT", gfx.Cyan, 1)
		return
	}
	field(c, x, y, a.Ident, u.cursor && p.sel == 0)
	c.Text(x+50, y, which, gfx.Cyan, 1)
	y += gfx.CharH + 2
	c.Text(x, y, trunc(a.Name, 32), gfx.Green, 1)
	y += gfx.CharH + 4
	c.HLine(r.Min.X, r.Max.X, y-2, gfx.Cyan)
	if len(a.Freqs) == 0 {
		c.Text(x, y, "No frequencies", gfx.Cyan, 1)
	}
	for i, f := range a.Freqs {
		if y > r.Max.Y-gfx.CharH {
			break
		}
		c.Text(x, y, trunc(f.Type, 10), gfx.Green, 1)
		field(c, r.Max.X-4-gfx.TextW("000.000", 1), y, fmt.Sprintf("%.3f", f.MHz), u.cursor && p.sel == i+1)
		y += gfx.CharH + 1
	}
}

func trunc(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n])
	}
	return s
}

// bearing/distance helper for pages
func (u *Unit) brgDis(p geo.LatLon) (string, string) {
	if !u.state.Valid {
		return "____", "____"
	}
	d := geo.Distance(u.state.Pos, p)
	return u.fmtBrg(geo.Bearing(u.state.Pos, p), d), fmtNM(d)
}

// fmtBrg formats a true bearing as magnetic; a waypoint the aircraft is on
// (under 0.05 NM) shows 000°, as the trainer does.
func (u *Unit) fmtBrg(brgTrue, distNM float64) string {
	if distNM < 0.05 {
		return "000°"
	}
	return fmtDeg(brgTrue - u.state.MagVar)
}
