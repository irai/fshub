package unit

import (
	"image"

	"github.com/irai/fshub/gns/gfx"
)

// ---- waypoint alerts and the missed approach pop-up ----
//
// The navigation engine's waypoint messages and turn advisories ("Arriving
// at waypoint", "Left to 158° in 10 sec", "Hold parallel") appear at the
// bottom of the screen (guide 6.4: "a waypoint message appears on the
// bottom of the screen ... replaced by a turn advisory that counts down").
// Reaching the MAP opens a pop-up: Remain Suspended or Activate GPS Missed
// Approach (guide 6.6, figure 6-21).

// alertRect is where the waypoint alert is shown: the right half of the
// annunciator bar, over the knob hint.
var alertRect = image.Rect(barCells[4], barRect.Min.Y+1, ScreenW, barRect.Max.Y)

func (u *Unit) drawAlert(c *gfx.Canvas) bool {
	a := u.sol.Alert
	if a == "" || !u.state.Valid {
		return false
	}
	c.Fill(alertRect, barBg)
	c.VLine(alertRect.Min.X, alertRect.Min.Y+1, alertRect.Max.Y-2, barLine)
	c.TextC(alertRect.Min.X+alertRect.Dx()/2, barRect.Min.Y+3, truncate(a, gfx.Body, alertRect.Dx()-8), white, gfx.Body)
	return true
}

// updateMAPPopup opens the pop-up once each time sequencing suspends at
// the MAP.
func (u *Unit) updateMAPPopup() {
	at := u.Nav.PastMAP() && u.sol.OBSAnnun == "SUSP"
	switch {
	case at && !u.mapPopupSeen:
		u.mapPopup, u.mapPopupSeen = true, true
	case !at:
		u.mapPopup, u.mapPopupSeen = false, false
	}
}

var (
	mapPopupRect = image.Rect(96, 30, 456, 220)
	mapPopupKeys = [2]image.Rectangle{image.Rect(112, 110, 268, 200), image.Rect(284, 110, 440, 200)}
)

// drawMAPPopup draws the pop-up over the page.
func (u *Unit) drawMAPPopup(c *gfx.Canvas) {
	r := mapPopupRect
	c.FillRound(r, 8, slateDk)
	c.RoundRect(r, 8, 2, keyRim)
	u.block(image.Rect(0, 0, ScreenW, barRect.Min.Y))
	c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+10, "Missed Approach Point", white, gfx.Ident)
	c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+44, "Sequencing is suspended", label, gfx.Body)
	u.drawKey(c, mapPopupKeys[0], &softKey{label: "Remain\nSuspended", fn: func() { u.mapPopup = false }})
	u.drawKey(c, mapPopupKeys[1], &softKey{label: "Activate GPS\nMissed\nApproach", fn: func() {
		u.mapPopup = false
		u.Nav.PressOBS() // releases SUSP: sequences into the missed approach
		u.sol = u.Nav.Update(u.state)
	}})
}
