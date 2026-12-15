package g5

import (
	"image"
	"image/color"
	"strconv"

	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/gfx"
)

// apModes is what the AFCS status box shows (PG 3.2.6).
type apModes struct {
	lat, latArm   string
	vert, vertArm string
	vertRef       string // the active vertical mode's reference: ALT, VS and IAS (PG 3.3.4)
	ap, fd, yd    bool
	latFlash      bool // a mode that changed by itself flashes for 10 s (PG 3.3.3.2)
	vertFlash     bool
	apAlert       bool        // AP flashes after a disconnect (PG 3.3.2.2)
	alertCol      color.Color // yellow for a normal disconnect, red for an abnormal one
}

// shown reports whether there is anything to annunciate.
func (m apModes) shown() bool { return m.ap || m.fd || m.yd || m.apAlert }

// apModes reads the autopilot's modes: fshub's own autopilot's
// (garmin.gfc600, AFCS_STATE) when there is one, else the simulator's
// (AP_STATE), named as the GFC 500 names them (PG 3.3.4, 3.3.5).
func (st state) apModes() apModes {
	if st.afcsOK {
		a := st.afcs
		m := apModes{ap: a.AP, fd: a.FD, yd: a.YD, apAlert: a.Alert == "AP" && a.Flash, alertCol: yellow}
		if a.AlertLevel == labels.AlertWarning {
			m.alertCol = red
		}
		if a.FD || a.AP {
			m.lat, m.latArm, m.latFlash = a.LatActive, a.LatArmed, a.LatFlash
			m.vert, m.vertFlash = a.VertActive, a.VertFlash
			m.vertArm = a.VertArm1
			if a.VertArm2 != "" {
				m.vertArm += " " + a.VertArm2
			}
			switch a.VertActive {
			case "VS":
				m.vertRef = strconv.Itoa(int(a.VSRefFPM)) + "fpm"
			case "IAS":
				m.vertRef = strconv.Itoa(int(a.IASRefKt+0.5)) + "kt"
			case "ALT":
				m.vertRef = strconv.Itoa(int(a.SelAltFt)) + "ft"
			}
		}
		return m
	}
	if !st.apOK {
		return apModes{}
	}
	a := st.ap
	m := apModes{ap: a.Master, fd: a.FDActive}
	on := a.Master || a.FDActive
	if !on {
		return m
	}
	switch {
	case a.ApproachHold, a.NavHold:
		m.lat = "GPS"
		if st.cdi.OK && st.cdi.VLOC {
			m.lat = "VOR"
			if st.cdi.Name == "LOC1" {
				m.lat = "LOC"
			}
		}
	case a.HeadingHold:
		m.lat = "HDG"
	default:
		m.lat = "ROL"
	}
	switch {
	case a.NavArm, a.ApproachArm:
		m.latArm = "GPS"
		if st.cdi.OK && st.cdi.VLOC {
			m.latArm = "LOC"
		}
	}
	switch {
	case a.AltitudeHold:
		m.vert, m.vertRef = "ALT", strconv.Itoa(int(a.AltitudeLock))+"ft"
	case a.VsHold:
		m.vert, m.vertRef = "VS", strconv.Itoa(int(a.VerticalHoldLock))+"fpm"
	case a.FLC:
		m.vert = "IAS"
		if a.AirspeedTarget > 0 {
			m.vertRef = strconv.Itoa(int(a.AirspeedTarget+0.5)) + "kt"
		}
	default:
		m.vert = "PIT"
	}
	switch {
	case a.AltitudeArm:
		m.vertArm = "ALTS"
	case a.VSArm:
		m.vertArm = "VS"
	}
	return m
}

// drawAPBox draws the AFCS status box under the heading tape (PG 3.2.6):
// the lateral modes on the left, the autopilot's status in the middle and
// the vertical modes on the right; active modes green on the top line,
// armed modes white below them. The vertical mode's reference follows it
// (PG 3.3.4). A mode that changed by itself flashes; AP flashes yellow
// after a normal disconnect, red after an abnormal one (PG 3.3.2.2). The
// box is absent with the autopilot, the flight director and the yaw
// damper off.
func drawAPBox(c *gfx.Canvas, st state) {
	m := st.apModes()
	if !m.shown() {
		return
	}
	r := apBox
	c.FillRound(r, 3, color.RGBA{0x08, 0x08, 0x0a, 0xe8})
	c.RoundRect(r, 3, 1, grey)
	const midW = 30
	mid := r.Min.X + r.Dx()/2
	line := color.RGBA{0x62, 0x6f, 0x7b, 0xff}
	c.VLine(mid-midW/2, r.Min.Y+2, r.Max.Y-2, line)
	c.VLine(mid+midW/2, r.Min.Y+2, r.Max.Y-2, line)
	blink := st.now.UnixMilli()/300%2 == 0
	top, low := r.Min.Y+1, r.Min.Y+12
	active := func(x int, s string, flash bool, right bool) {
		if s == "" {
			return
		}
		w := gfx.TextW(s, sm)
		x0 := x
		if right {
			x0 = x - w
		}
		if flash && !blink {
			c.Fill(image.Rect(x0-1, top, x0+w+1, top+gfx.LineH(sm)), green)
			c.Text(x0, top, s, black, sm)
			return
		}
		c.Text(x0, top, s, green, sm)
	}
	// lateral: right-aligned against the middle cell
	lx := mid - midW/2 - 3
	active(lx, m.lat, m.latFlash, true)
	c.TextR(lx, low, m.latArm, white, tiny)
	// vertical: left-aligned against the middle cell, the reference after
	vx := mid + midW/2 + 3
	active(vx, m.vert, m.vertFlash, false)
	if m.vertRef != "" {
		c.Text(vx+gfx.TextW(m.vert, sm)+2, top+2, m.vertRef, white, tiny)
	}
	c.Text(vx, low, m.vertArm, white, tiny)
	// the middle cell
	switch {
	case m.apAlert:
		if blink {
			c.TextC(mid, top, "AP", m.alertCol, sm)
		}
	case m.ap:
		c.TextC(mid, top, "AP", green, sm)
	case m.fd:
		c.TextC(mid, top, "FD", white, sm)
	}
	if m.yd {
		c.TextC(mid, low, "YD", green, tiny)
	}
}
