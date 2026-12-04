package unit

import (
	"fmt"
	"github.com/irai/fshub/gns/geo"
	"image"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/nav"
)

// Satellite Status page (NAV group) and SBAS Selection (AUX Setup 2).
//
// The 500W series pilot's guide (190-00357-00, section 3, Satellite Status
// Page) shows a sky view, signal strength bars, the receiver status
// ("ACQUIRING", "3D NAV", "3D DIFF NAV": a differential solution is one
// with SBAS corrections), the position, time and altitude, and the
// accuracy fields EPU, DOP, HFOM and VFOM.
//
// fshub has no GPS receiver. The gateway's GPS sensor panel reports whether
// SBAS is in use and the protection levels (nav.Integrity), and the
// instructor can fail either. The page shows that report; the accuracy
// figures are fshub's own (nav.Integrity.Accuracy). There is no satellite
// data, so the sky view and the signal bars are empty.

// sbasNames are the SBAS providers of SBAS Selection (PG section 9, Setup
// 2). The guide lists WAAS, EGNOS and MSAS; GAGAN is listed too, as on the
// GTN.
var sbasNames = [4]string{"WAAS", "EGNOS", "MSAS", "GAGAN"}

// receiver returns the integrity the unit works with: the receiver's
// report, without SBAS when the pilot has turned every SBAS provider off.
// fshub does not know which provider covers the aircraft, so turning off
// some of them changes nothing.
func (u *Unit) receiver(in nav.Integrity) nav.Integrity {
	for _, off := range u.setup.sbasOff {
		if !off {
			return in
		}
	}
	return in.WithoutSBAS()
}

// satFix is the receiver's state as the Satellite Status page shows it.
type satFix struct {
	status          string // receiver status
	epu, hfom, vfom string // accuracy fields
	note            string // what is wrong, empty when nothing is
}

func (u *Unit) satFix() satFix {
	f := satFix{status: "ACQUIRING", epu: "__.__nm", hfom: "____ft", vfom: "____ft"}
	if !u.state.Valid {
		return f
	}
	f.status = "3D NAV"
	in := u.state.Integrity
	if !in.Known {
		return f // an older gateway, or the stand-alone front end
	}
	h, hOK, v, vOK := in.Accuracy()
	if hOK {
		f.epu = fmt.Sprintf("%.2fnm", max(0.01, h/1852)) // the field's smallest figure
		f.hfom = fmt.Sprintf("%.0fft", h/0.3048)
	} else {
		f.note = "GPS INTEGRITY LOST"
	}
	if vOK {
		f.vfom = fmt.Sprintf("%.0fft", v/0.3048)
	}
	switch {
	case in.SBAS:
		f.status = "3D DIFF NAV"
	case f.note != "":
	case u.receiver(nav.Integrity{Known: true, SBAS: true}).SBAS:
		f.note = "SBAS NOT AVAILABLE"
	default:
		f.note = "SBAS OFF (SETUP 2)"
	}
	return f
}

type satStatusPage struct{}

func (p *satStatusPage) title() string               { return "SATELLITE STATUS" }
func (p *satStatusPage) cursorOn(u *Unit) bool       { return false }
func (p *satStatusPage) turn(u *Unit, k Knob, n int) {}
func (p *satStatusPage) key(u *Unit, k Key) bool     { return false }

func (p *satStatusPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	f := u.satFix()
	x, y := r.Min.X+4, r.Min.Y+2
	c.TextC(r.Min.X+r.Dx()/2, y, "SATELLITE STATUS", gfx.White, 1)
	y += gfx.CharH + 6

	// sky view: the horizon and 45° circles, north up; no satellites
	rad := 34
	cx, cy := x+rad+6, y+rad+2
	c.Ring(cx, cy, rad, 1, gfx.Cyan)
	c.Ring(cx, cy, rad/2, 1, gfx.Cyan)
	c.TextC(cx, cy-rad-1, "N", gfx.White, gfx.Small)

	fx := cx + rad + 14
	row := func(yy int, name, v string) {
		c.Text(fx, yy, name, gfx.Cyan, 1)
		c.Text(fx+44, yy, v, gfx.Green, 1)
	}
	c.Text(fx, y, f.status, gfx.Green, 1)
	row(y+gfx.CharH+4, "EPU", f.epu)
	row(y+2*(gfx.CharH+2)+2, "DOP", "_._")
	row(y+3*(gfx.CharH+2)+2, "HFOM", f.hfom)
	row(y+4*(gfx.CharH+2)+2, "VFOM", f.vfom)

	y = cy + rad + 8
	// signal strength: an empty graph
	gr := image.Rect(x, y, r.Max.X-4, y+3*gfx.CharH)
	c.Rect(gr, gfx.Cyan)
	if f.note != "" {
		c.TextOn(gr.Min.X+gr.Dx()/2-gfx.TextW(f.note, 1)/2, gr.Min.Y+gfx.CharH, f.note, gfx.Black, gfx.Yellow, 1)
	} else {
		c.TextC(gr.Min.X+gr.Dx()/2, gr.Min.Y+gfx.CharH, "NO SATELLITE DATA", gfx.Cyan, gfx.Small)
	}
	y = gr.Max.Y + 6

	c.Text(x, y, "POSITION", gfx.Cyan, 1)
	c.Text(x+120, y, "TIME", gfx.Cyan, 1)
	y += gfx.CharH + 1
	if u.state.Valid {
		c.Text(x, y, geo.FormatLat(u.state.Pos.Lat), gfx.Green, 1)
		c.Text(x, y+gfx.CharH+1, geo.FormatLon(u.state.Pos.Lon), gfx.Green, 1)
	} else {
		c.Text(x, y, "_ __°__.__'", gfx.Green, 1)
		c.Text(x, y+gfx.CharH+1, "____°__.__'", gfx.Green, 1)
	}
	c.Text(x+120, y, u.fmtClock(u.state.Time), gfx.Green, 1)
	c.Text(x+120, y+gfx.CharH+1, "ALT", gfx.Cyan, 1)
	alt := "_____ft"
	if u.state.Valid {
		alt = fmt.Sprintf("%.0fft", u.state.AltFt)
	}
	c.Text(x+148, y+gfx.CharH+1, alt, gfx.Green, 1)
}
