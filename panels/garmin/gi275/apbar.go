package gi275

import (
	"image"
	"image/color"
	"strconv"

	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/gfx"
)

// apModes is what the autopilot's mode bar shows.
type apModes struct {
	lat, latArm   string
	vert, vertArm string
	ap, fd, yd    bool
	latFlash      bool // a mode that changed by itself flashes
	vertFlash     bool
	apAlert       bool        // AP flashes after a disconnect
	alertCol      color.Color // amber, or red for an abnormal disconnect
}

// shown reports whether there is anything to annunciate.
func (m apModes) shown() bool { return m.ap || m.fd || m.yd || m.apAlert }

// apModes reads the autopilot's modes: fshub's own autopilot's
// (garmin.gfc600, AFCS_STATE) when there is one, else the simulator's
// (AP_STATE), named as the GDU 1210 names them.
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
			if m.vert == "VS" {
				m.vert += " " + strconv.Itoa(int(a.VSRefFPM))
			}
			m.vertArm = a.VertArm1
			if a.VertArm2 != "" {
				m.vertArm += " " + a.VertArm2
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
	switch {
	case a.ApproachHold:
		m.lat = "APR"
	case a.NavHold:
		m.lat = "GPS"
		if st.cdi.OK && st.cdi.VLOC {
			m.lat = "VOR"
		}
	case a.HeadingHold:
		m.lat = "HDG"
	case on:
		m.lat = "ROL"
	}
	switch {
	case a.NavArm:
		m.latArm = "NAV"
	case a.ApproachArm:
		m.latArm = "APR"
	}
	switch {
	case a.AltitudeHold:
		m.vert = "ALT"
	case a.VsHold:
		m.vert = "VS " + strconv.Itoa(int(a.VerticalHoldLock))
	case a.FLC:
		m.vert = "IAS"
	case on:
		m.vert = "PIT"
	}
	switch {
	case a.AltitudeArm:
		m.vertArm = "ALTS"
	case a.VSArm:
		m.vertArm = "VS"
	case a.FLCArm:
		m.vertArm = "IAS"
	}
	return m
}

// drawAPBar draws the autopilot's mode bar across the screen under the HDG
// and BARO buttons, as the guide's ADI figure shows it: three cells with
// the lateral mode at the left, AP (or FD) and YD in the middle and the
// vertical mode at the right. Active modes are green and armed ones white
// and small; FD alone is white. A mode that changed by itself flashes in
// reverse, and AP flashes amber or red after a disconnect (GFC 600 PG
// 1.5). The selected altitude and airspeed are on their buttons, so only
// VS shows its reference here. The bar is absent with the autopilot, the
// flight director and the yaw damper all off.
func drawAPBar(c *gfx.Canvas, st state, l layout) {
	m := st.apModes()
	if !m.shown() {
		return
	}
	r := l.apBar
	c.Fill(r, color.RGBA{0x10, 0x10, 0x12, 0xe8})
	const half = 46 // of the middle cell
	line := color.RGBA{0x62, 0x6f, 0x7b, 0xff}
	c.VLine(cx-half, r.Min.Y+2, r.Max.Y-2, line)
	c.VLine(cx+half, r.Min.Y+2, r.Max.Y-2, line)
	blink := st.now.UnixMilli()/300%2 == 0
	ty := r.Min.Y + (r.Dy()-gfx.LineH(body))/2
	sy := r.Min.Y + (r.Dy()-gfx.LineH(small))/2
	// active is a mode right-aligned at x; it returns its width
	active := func(x int, s string, flash bool) int {
		w := gfx.TextW(s, body)
		if s == "" {
			return 0
		}
		if flash && !blink {
			c.Fill(image.Rect(x-w-2, r.Min.Y+2, x+2, r.Max.Y-2), green)
			c.TextR(x, ty, s, black, body)
		} else {
			c.TextR(x, ty, s, green, body)
		}
		return w
	}
	// lateral: the active mode against the middle cell, the armed one left
	// of it; vertical: mirrored
	w := active(cx-half-6, m.lat, m.latFlash)
	c.TextR(cx-half-6-w-6, sy, m.latArm, white, small)
	vx := cx + half + 6
	if m.vert != "" {
		vw := gfx.TextW(m.vert, body)
		active(vx+vw, m.vert, m.vertFlash)
		c.Text(vx+vw+6, sy, m.vertArm, white, small)
	}
	// the middle cell
	x := cx
	if m.yd {
		x = cx - 16
		c.TextC(cx+18, ty, "YD", green, body)
	}
	switch {
	case m.apAlert:
		if blink {
			c.TextC(x, ty, "AP", m.alertCol, body)
		}
	case m.ap:
		c.TextC(x, ty, "AP", green, body)
	case m.fd:
		c.TextC(x, ty, "FD", white, body)
	}
}
