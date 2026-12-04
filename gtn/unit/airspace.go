package unit

import (
	"fmt"
	"image"
	"math"
	"strings"

	"github.com/irai/fshub/gns/airspace"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
)

// ---- Airspace: map boundaries, Nearest Airspace, alerts ----
//
// From a user-supplied OpenAir file (gns/airspace), as on the GNS: the
// boundaries on the Map page (Map Menu "Airspace"), the Nearest Airspace
// list with each airspace's condition (inside, ahead within 10 minutes,
// within 2 NM), and a message when a new condition starts.

// SetAirspace gives the unit airspace data (nil: none).
func (u *Unit) SetAirspace(s *airspace.Set) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.airspace = s
	u.mapAirspace = s != nil
}

// airspaceStyle is the boundary colour and whether it is dashed (the chart
// convention: controlled airspace blue/cyan, special use red, other dashed).
// No class is magenta: magenta is the active leg and the course, and a
// magenta Class C or CTA boundary hides them (as on the GNS, Class C is
// cyan).
func airspaceStyle(c airspace.Class) (colorT, bool) {
	switch c.AlarmGroup() {
	case airspace.AlarmClassB:
		return colorRGBA(60, 120, 255), false
	case airspace.AlarmClassC:
		return colorRGBA(0, 190, 220), false
	case airspace.AlarmClassD:
		return colorRGBA(60, 120, 255), true
	case airspace.AlarmRestricted, airspace.AlarmProhibited:
		return colorRGBA(230, 60, 60), false
	}
	return colorRGBA(200, 170, 60), true
}

// drawAirspace draws the boundaries in view, up to a 100 NM map range.
func (u *Unit) drawAirspace(c *gfx.Canvas, v mapView, ring float64) {
	if u.airspace == nil || ring > 100 || u.mapSet.detail >= 3 {
		return
	}
	rangeNM := float64(v.r.Dx()) / v.pxPerNM
	for _, a := range u.airspace.InBox(v.pos, rangeNM) {
		// Map Detail 2 keeps only restricted, prohibited and MOA (table 8-18)
		if u.mapSet.detail >= 2 && a.Class != airspace.ClassRestricted && a.Class != airspace.ClassProhibited && a.Class != airspace.ClassMOA {
			continue
		}
		if u.model != GNC355 && !u.airspaceShown(a, ring) {
			continue // Map Setup Airspace tab
		}
		col, dashed := airspaceStyle(a.Class)
		prev := v.project(a.Points[len(a.Points)-1])
		for _, p := range a.Points {
			cur := v.project(p)
			if segVisible(prev, cur, v.r) {
				if dashed {
					dashLine(c, prev, cur, col)
				} else {
					c.ThickLine(prev.X, prev.Y, cur.X, cur.Y, 2, col)
				}
			}
			prev = cur
		}
	}
}

// segVisible rejects segments wholly off one side of r or absurdly far.
func segVisible(a, b image.Point, r image.Rectangle) bool {
	const far = 5000
	if iabs(a.X) > far || iabs(a.Y) > far || iabs(b.X) > far || iabs(b.Y) > far {
		return false
	}
	return !(a.X < r.Min.X && b.X < r.Min.X || a.X >= r.Max.X && b.X >= r.Max.X ||
		a.Y < r.Min.Y && b.Y < r.Min.Y || a.Y >= r.Max.Y && b.Y >= r.Max.Y)
}

func iabs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// dashLine draws a dashed 2 px line.
func dashLine(c *gfx.Canvas, a, b image.Point, col colorT) {
	n := math.Hypot(float64(b.X-a.X), float64(b.Y-a.Y))
	if n == 0 {
		return
	}
	const on, off = 6.0, 4.0
	for d := 0.0; d < n; d += on + off {
		e := math.Min(d+on, n)
		x0, y0 := a.X+int(float64(b.X-a.X)*d/n), a.Y+int(float64(b.Y-a.Y)*d/n)
		x1, y1 := a.X+int(float64(b.X-a.X)*e/n), a.Y+int(float64(b.Y-a.Y)*e/n)
		c.ThickLine(x0, y0, x1, y1, 2, col)
	}
}

// updateAirspace refreshes the alert list; a new or more urgent condition
// for an airspace gives a message.
func (u *Unit) updateAirspace() {
	if u.airspace == nil || !u.state.Valid {
		u.airAlerts = nil
		return
	}
	s := u.state
	ac := airspace.Aircraft{Pos: s.Pos, TrackTrue: s.TrackTrue, GSKt: s.GSKt, AltFt: s.AltFt}
	if u.terrain != nil {
		if h, ok := u.terrain.Elevation(s.Pos); ok {
			ac.Ground = airspace.Ground{Ft: h, OK: true}
		}
	}
	u.airAlerts = u.airspace.Assess(ac, u.airBufferFt())
	seen := map[*airspace.Airspace]airspace.Status{}
	for _, al := range u.airAlerts {
		if al.Status == airspace.StatusNone {
			continue
		}
		seen[al.A] = al.Status
		if last, ok := u.airNotified[al.A]; (!ok || al.Status < last) && u.airAlertOn(al.A) {
			u.msgs = append(u.msgs, al.Status.Message()+": "+al.A.Name)
		}
	}
	u.airNotified = seen
}

// ---- Nearest Airspace ----

type nearestAirspace struct {
	top    int
	scroll dragScroll
}

func (p *nearestAirspace) title() string { return "Nearest Airspace" }

func (p *nearestAirspace) keys(u *Unit) frameKeys {
	n := len(u.airAlerts)
	return frameKeys{right: []*softKey{
		{label: "Up", icon: iconUp, disabled: p.top == 0, fn: func() { p.top-- }},
		{label: "Down", icon: iconDown, disabled: p.top+nrstRows >= n, fn: func() { p.top++ }},
	}}
}

func (p *nearestAirspace) knob(u *Unit, k Knob, n int) {
	p.top = clamp(p.top+n, 0, max(0, len(u.airAlerts)-nrstRows))
}

func (p *nearestAirspace) drag(u *Unit, x, y, dx, dy int) {
	p.top = clamp(p.top-p.scroll.add(dy, nrstPitch), 0, max(0, len(u.airAlerts)-nrstRows))
}

func (p *nearestAirspace) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	if u.model != GNC355 {
		p.drawGTN(u, c, r)
		return
	}
	c.Fill(r, black)
	drawIcon(c, iconAirspace, image.Rect(r.Min.X+10, r.Min.Y+4, r.Min.X+28, r.Min.Y+22), false)
	c.Text(r.Min.X+34, r.Min.Y+5, "Nearest Airspace", white, gfx.Body)
	c.TextC(nrstRow.Max.X-70, r.Min.Y+8, "STATUS / LIMITS", label, gfx.Label)
	list := u.airAlerts
	switch {
	case u.airspace == nil:
		drawCaption(c, r, "No airspace data (-airspace)", label, gfx.Body)
		return
	case len(list) == 0:
		drawCaption(c, r, "No airspace alerts", label, gfx.Body)
		return
	}
	p.top = clamp(p.top, 0, max(0, len(list)-nrstRows))
	for row := 0; row < nrstRows && p.top+row < len(list); row++ {
		al := list[p.top+row]
		a := al.A
		rr := nrstRow.Add(image.Pt(0, row*nrstPitch))
		c.FillRound(rr, 6, black)
		c.RoundRect(rr, 6, 1, keyRim)
		kr := image.Rect(rr.Min.X, rr.Min.Y, rr.Min.X+200, rr.Max.Y)
		drawKeyFace(c, kr, false)
		col, _ := airspaceStyle(a.Class)
		c.Text(kr.Min.X+7, kr.Min.Y+5, truncate(a.Name, gfx.Body, kr.Dx()-14), white, gfx.Body)
		c.Text(kr.Min.X+7, kr.Min.Y+36, a.Class.String(), col, gfx.Body)
		if a.Freq != "" {
			c.TextR(kr.Max.X-7, kr.Min.Y+36, a.Freq, white, gfx.Label)
		}
		x := (kr.Max.X + rr.Max.X) / 2
		status := al.Status.String()
		if al.Status == airspace.StatusAhead && al.ToEntry > 0 {
			status = fmt.Sprintf("Ahead %s", geo.FormatDuration(al.ToEntry))
		}
		stCol := colorT(white)
		if al.Status == airspace.StatusInside {
			stCol = yellow
		}
		c.TextC(x, rr.Min.Y+5, truncate(status, gfx.Label, rr.Max.X-kr.Max.X-10), stCol, gfx.Label)
		c.TextC(x, rr.Min.Y+24, a.Ceiling.String(), white, gfx.Label)
		c.HLine(x-30, x+30, rr.Min.Y+41, keyRim)
		c.TextC(x, rr.Min.Y+44, a.Floor.String(), white, gfx.Label)
	}
}

// drawGTN is Nearest Airspace as on the GTN trainer: the airspace's name
// in a key with its class symbol, and its status beside it.
func (p *nearestAirspace) drawGTN(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	kw := 246
	drawNearestTitle(c, r, iconAirspace, "Nearest Airspace", "", "", 0)
	c.TextC((nrstRow.Min.X+kw+nrstRow.Max.X)/2, r.Min.Y+7, "Status", label, gfx.Label)
	list := u.airAlerts
	switch {
	case u.airspace == nil:
		drawCaption(c, r, "No airspace data (-airspace)", label, gfx.Body)
		return
	case len(list) == 0:
		drawCaption(c, r, "No airspace alerts", label, gfx.Body)
		return
	}
	p.top = clamp(p.top, 0, max(0, len(list)-nrstRows))
	for row := 0; row < nrstRows && p.top+row < len(list); row++ {
		al := list[p.top+row]
		a := al.A
		rr := nrstRow.Add(image.Pt(0, row*nrstPitch))
		c.FillRound(rr, 6, black)
		c.RoundRect(rr, 6, 1, keyRim)
		kr := image.Rect(rr.Min.X, rr.Min.Y, rr.Min.X+kw, rr.Max.Y)
		drawKeyFace(c, kr, false)
		c.Text(kr.Min.X+7, kr.Min.Y+5, truncate(strings.ToUpper(a.Name), gfx.Body, kw-60), white, gfx.Body)
		// the class symbol: a dashed ring in the class colour
		col, _ := airspaceStyle(a.Class)
		cx, cy := kr.Max.X-28, kr.Min.Y+kr.Dy()/2
		for d := 0; d < 360; d += 30 {
			a0 := geo.Rad(float64(d))
			a1 := geo.Rad(float64(d + 15))
			c.ThickLine(cx+int(20*math.Cos(a0)), cy+int(20*math.Sin(a0)), cx+int(20*math.Cos(a1)), cy+int(20*math.Sin(a1)), 2, col)
		}
		c.TextC(cx, cy-gfx.LineH(gfx.Label)/2, airspaceBadge(a.Class), white, gfx.Label)
		status := al.Status.String()
		if al.Status == airspace.StatusAhead && al.ToEntry > 0 {
			status = fmt.Sprintf("Ahead %s", geo.FormatDuration(al.ToEntry))
		}
		lines := wrapText(status, gfx.Body, rr.Max.X-kr.Max.X-12)
		x := (kr.Max.X + rr.Max.X) / 2
		y := rr.Min.Y + (rr.Dy()-len(lines)*gfx.LineH(gfx.Body))/2
		for i, l := range lines {
			c.TextC(x, y+i*gfx.LineH(gfx.Body), l, white, gfx.Body)
		}
	}
}
