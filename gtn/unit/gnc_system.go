package unit

import (
	"fmt"
	"image"
	"math"
	"strings"
	"time"

	"github.com/irai/fshub/gns/airspace"
	"github.com/irai/fshub/gns/gfx"
)

// ---- System > Units (PG 2-58) ----

type unitsPage struct{}

func (p *unitsPage) title() string        { return "Units" }
func (p *unitsPage) keys(*Unit) frameKeys { return frameKeys{} }

// geometry (trainer, scaled)
var (
	unitsRow1 = [3]image.Rectangle{image.Rect(78, 6, 202, 82), image.Rect(212, 6, 336, 82), image.Rect(346, 6, 470, 82)}
	unitsRow2 = [2]image.Rectangle{image.Rect(145, 94, 269, 170), image.Rect(279, 94, 403, 170)}
)

// unitKey is a Units key: the parameter, the choice's name and its unit
// in brackets, as on the trainer ("Nautical Miles" over "( NM/KT )").
func (u *Unit) unitKey(c *gfx.Canvas, kr image.Rectangle, lbl, choice string, enabled bool, fn func()) {
	drawKeyFace(c, kr, false)
	lc, vc := colorT(label), colorT(cyan)
	if !enabled {
		lc, vc = dim, dim
	}
	name, unit := choice, ""
	if i := strings.Index(choice, " ("); i > 0 {
		name, unit = choice[:i], choice[i+1:]
	}
	c.TextC(kr.Min.X+kr.Dx()/2, kr.Min.Y+4, lbl, lc, gfx.Body)
	c.TextC(kr.Min.X+kr.Dx()/2, kr.Min.Y+28, truncate(name, gfx.Body, kr.Dx()-6), vc, gfx.Body)
	c.TextC(kr.Min.X+kr.Dx()/2, kr.Min.Y+50, unit, vc, gfx.Label)
	if enabled && fn != nil {
		u.hit(kr, fn)
	}
}

func (p *unitsPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	s := &u.units
	pick := func(heading string, names []string, cur *int) func() {
		return func() {
			u.push(&choicePage{heading: heading, choices: names, sel: *cur, set: func(i int) { *cur = i }})
		}
	}
	u.unitKey(c, unitsRow1[0], "Distance/Speed", distNames[s.dist], true, pick("Distance/Speed", distNames, &s.dist))
	u.unitKey(c, unitsRow1[1], "Temperature", tempNames[s.temp], true, pick("Temperature", tempNames, &s.temp))
	u.unitKey(c, unitsRow1[2], "Fuel", fuelNames[s.fuel], true, pick("Fuel", fuelNames, &s.fuel))
	u.unitKey(c, unitsRow2[0], "NAV Angle", navNames[s.nav], true, pick("NAV Angle", navNames, &s.nav))
	// the variation is set only for a User NAV angle; otherwise it shows the
	// variation here (PG 2-58)
	mv := u.state.MagVar
	if s.nav == navUser {
		mv = s.userVar
	}
	u.valueKey(c, unitsRow2[1], "Magnetic Var", fmtVar(mv), "", s.nav == navUser, func() {
		np := newNumPage("Magnetic Variation", "°", "", 3, fmt.Sprintf("%.0f", math.Abs(s.userVar)), func(d string, west bool) {
			v := math.Min(float64(atoi(d)), 180)
			if west {
				v = -v
			}
			s.userVar = v
		})
		np.signed, np.neg = true, s.userVar < 0 // minus is west
		u.push(np)
	})
}

// ---- System > Airspace Alerts (PG 2-57) ----

// GNC airspace alert groups: the GNS's alarm groups with MOA and Other
// apart. Prohibited areas always alert.
const (
	gncAlertB = iota
	gncAlertC
	gncAlertD
	gncAlertRestricted
	gncAlertMOA
	gncAlertOther
	gncAlertGroups
)

var gncAlertNames = [gncAlertGroups]string{"Class B /\nTMA", "Class C /\nTCA", "Class D", "Restricted", "MOA\n(Military)", "Other"}

// gncAlertGroup is the group of an airspace class, -1 for prohibited.
func gncAlertGroup(c airspace.Class) int {
	switch c.AlarmGroup() {
	case airspace.AlarmClassB:
		return gncAlertB
	case airspace.AlarmClassC:
		return gncAlertC
	case airspace.AlarmClassD:
		return gncAlertD
	case airspace.AlarmRestricted:
		return gncAlertRestricted
	case airspace.AlarmProhibited:
		return -1
	}
	if c == airspace.ClassMOA {
		return gncAlertMOA
	}
	return gncAlertOther
}

// airAlertOn reports whether a message is given for the airspace: always on
// the GTN, by the Airspace Alerts settings on the GNC.
func (u *Unit) airAlertOn(a *airspace.Airspace) bool {
	if u.model != GNC355 {
		return true
	}
	g := gncAlertGroup(a.Class)
	return g < 0 || u.gnc.airAlert[g]
}

// airBufferFt widens airspace vertical limits for alerts: 200 ft, or the
// GNC's Alt Buffer.
func (u *Unit) airBufferFt() float64 {
	if u.model != GNC355 {
		return 200
	}
	return float64(u.gnc.airBuffer)
}

type airAlertsPage struct{}

func (p *airAlertsPage) title() string        { return "Alerts" }
func (p *airAlertsPage) keys(*Unit) frameKeys { return frameKeys{} }

// geometry (trainer, scaled): four keys, then MOA, Alt Buffer and Other
var (
	alertRow1 = [4]image.Rectangle{image.Rect(82, 14, 178, 76), image.Rect(182+0, 14, 278, 76), image.Rect(282, 14, 378, 76), image.Rect(382, 14, 478, 76)}
	alertRow2 = [3]image.Rectangle{image.Rect(132, 92, 228, 154), image.Rect(232, 92, 328, 154), image.Rect(332, 92, 428, 154)}
)

func (p *airAlertsPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	g := &u.gnc
	toggle := func(kr image.Rectangle, grp int) {
		kr = image.Rect(kr.Min.X+2, kr.Min.Y, kr.Max.X-2, kr.Max.Y)
		u.toggleKey(c, kr, gncAlertNames[grp], g.airAlert[grp], true, func() { g.airAlert[grp] = !g.airAlert[grp] })
	}
	for i := 0; i < 4; i++ {
		toggle(alertRow1[i], i)
	}
	toggle(alertRow2[0], gncAlertMOA)
	kr := alertRow2[1]
	u.valueKey(c, image.Rect(kr.Min.X+2, kr.Min.Y, kr.Max.X-2, kr.Max.Y), "Alt Buffer", fmt.Sprintf("%d", g.airBuffer), "FT", true, func() {
		u.push(newNumPage("Altitude Buffer", "FT", "", 4, fmt.Sprintf("%d", g.airBuffer), func(d string, _ bool) {
			g.airBuffer = min(atoi(d), 9999)
			u.nearestAt = time.Time{} // assess again on the next update
		}))
	})
	toggle(alertRow2[2], gncAlertOther)
	if u.airspace == nil {
		c.TextC(r.Min.X+r.Dx()/2, r.Max.Y-18, "No airspace data", label, gfx.Label)
	}
}
