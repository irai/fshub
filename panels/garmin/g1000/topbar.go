package g1000

import (
	"image"
	"image/color"
	"math"
	"strconv"
	"time"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/garmin/efis"
)

// drawTopBar draws the bar along the top of both displays (PG 4.1,
// Figure 4-2): the NAV frequencies left, the COM frequencies right, and
// between them the navigation status box on the PFD or the navigation
// data bar on the MFD (PG 5.1).
func (u *Unit) drawTopBar(c *gfx.Canvas, st *state) {
	c.Fill(topBar, barBg)
	c.HLine(0, W, topBar.Max.Y-1, barLine)
	// NAV: standby left, active right (PG 4.3)
	for i := 1; i <= 2; i++ {
		y := 4 + (i-1)*26
		c.Text(6, y+2, "NAV"+strconv.Itoa(i), efis.White, fBody)
		sb := fmtKHz(st.nav[i][1], false)
		x := 60
		if u.navSel == i {
			c.Rect(image.Rect(x-3, y-1, x+gfx.TextW(sb, fBody)+3, y+gfx.LineH(fBody)+1), efis.Cyan)
		}
		col := color.Color(efis.White)
		if u.navSel == i {
			col = efis.Cyan
		}
		c.Text(x, y, sb, col, fBody)
		c.Text(x+64, y, "↔", efis.White, fBody)
		act := color.Color(efis.White)
		if st.cdi.VLOC && i == 1 { // the receiver the CDI uses is green
			act = efis.Green
		}
		c.Text(x+86, y, fmtKHz(st.nav[i][0], false), act, fBody)
		if u.set.navIdent[i] {
			c.Text(x+150, y+2, "ID", efis.White, fSmall)
		}
	}
	c.VLine(236, 0, topBar.Max.Y-1, barLine)
	// COM: active left, standby right (PG 4.2)
	for i := 1; i <= 2; i++ {
		y := 4 + (i-1)*26
		x := 794
		act := color.Color(efis.White)
		if i == u.comSel {
			act = efis.Green // the transmitting radio
		}
		c.Text(x, y, fmtKHz(st.com[i][0], true), act, fBody)
		c.Text(x+66, y, "↔", efis.White, fBody)
		sb := fmtKHz(st.com[i][1], true)
		col := color.Color(efis.White)
		if u.comSel == i {
			col = efis.Cyan
			c.Rect(image.Rect(x+87, y-1, x+90+gfx.TextW(sb, fBody)+3, y+gfx.LineH(fBody)+1), efis.Cyan)
		}
		c.Text(x+90, y, sb, col, fBody)
		c.TextR(W-4, y+2, "COM"+strconv.Itoa(i), efis.White, fBody)
	}
	c.VLine(788, 0, topBar.Max.Y-1, barLine)
	if u.role == PFD {
		u.drawNavStatus(c, st)
	} else {
		u.drawDataBar(c, st)
		title := pageNames[u.grp][u.pg[u.grp]]
		c.TextC(512, 32, groupNames[u.grp]+" - "+title, efis.White, fBody)
	}
}

// drawNavStatus draws the PFD navigation status box (PG 5.1): the active
// leg, or "D→" and the direct-to waypoint, then the distance and bearing
// to the next waypoint. A waypoint alert from the FMS replaces them.
func (u *Unit) drawNavStatus(c *gfx.Canvas, st *state) {
	r := image.Rect(244, 3, 780, 27)
	sol := u.sol
	if sol.Alert != "" {
		c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+2, sol.Alert, efis.White, fBody)
		return
	}
	if !sol.Active {
		return
	}
	leg := sol.ToIdent
	switch {
	case sol.DirectTo:
		leg = "D→ " + sol.ToIdent
	case sol.FromIdent != "":
		leg = sol.FromIdent + " → " + sol.ToIdent
	}
	c.Text(r.Min.X+10, r.Min.Y+2, leg, efis.Magenta, fBody)
	x := r.Min.X + 260
	c.Text(x, r.Min.Y+4, "DIS", efis.White, fSmall)
	c.Text(x+30, r.Min.Y+2, fmtNM(sol.DISNM), efis.Magenta, fBody)
	c.Text(x+130, r.Min.Y+4, "BRG", efis.White, fSmall)
	c.Text(x+162, r.Min.Y+2, efis.Deg3(sol.BRGMag), efis.Magenta, fBody)
}

// drawDataBar draws the MFD navigation data bar's four fields (PG 5.1),
// chosen on AUX - System Setup.
func (u *Unit) drawDataBar(c *gfx.Canvas, st *state) {
	x := 252
	for _, f := range u.set.dataBar {
		name := dataFields[f]
		c.Text(x, 6, name, efis.White, fSmall)
		c.Text(x+gfx.TextW(name, fSmall)+6, 3, u.dataValue(name, st), efis.Magenta, fBody)
		x += 132
	}
}

// dataValue is a navigation data field's value (PG 5.1).
func (u *Unit) dataValue(name string, st *state) string {
	sol := u.sol
	none := "____"
	fuel := u.fuelOnBoard(st)
	ff := 0.0
	if st.engOK {
		ff = st.eng[0].FFGPH
	}
	switch name {
	case "BRG":
		if sol.Active {
			return efis.Deg3(sol.BRGMag)
		}
	case "DIS":
		if sol.Active {
			return fmtNM(sol.DISNM)
		}
	case "DTK":
		if sol.Active {
			return efis.Deg3(sol.DTKMag)
		}
	case "TRK":
		if st.gpsOK {
			return efis.Deg3(st.trackMag())
		}
	case "GS":
		if st.gpsOK {
			return efis.Itoa(float64(st.gps.GSKt), 1) + "KT"
		}
	case "TAS":
		if st.tasKt > 0 {
			return efis.Itoa(st.tasKt, 1) + "KT"
		}
	case "ETE":
		if sol.Active && sol.ETE > 0 {
			return fmtETE(sol.ETE)
		}
	case "ETA":
		if sol.Active && !sol.ETA.IsZero() {
			return sol.ETA.UTC().Format("15:04")
		}
	case "XTK":
		if sol.Active {
			return strconv.FormatFloat(math.Abs(sol.XTKNM), 'f', 2, 64) + "NM"
		}
	case "TKE":
		if sol.Active {
			return strconv.Itoa(int(math.Round(sol.TKE)))
		}
	case "VSR":
		if st.cdi.VNAVOK {
			return strconv.Itoa(int(math.Round(st.cdi.VSRFPM/10)*10)) + "FPM"
		}
	case "FOB":
		if fuel > 0 {
			return efis.Itoa(fuel, 1) + "GL"
		}
	case "END":
		if fuel > 0 && ff > 0.5 {
			return fmtETE(time.Duration(fuel / ff * float64(time.Hour)))
		}
	case "FOD":
		if fuel > 0 && ff > 0.5 && sol.Active && sol.GSKt > 30 {
			return efis.Itoa(fuel-ff*sol.DestDISNM/sol.GSKt, 1) + "GL"
		}
	}
	return none
}

// fuelOnBoard is the fuel the totalizer shows when it has been set (PG
// 3.3), else the fuel the tanks report.
func (u *Unit) fuelOnBoard(st *state) float64 {
	if u.set.fuelSet {
		return u.set.fuelRem
	}
	if st.afrOK {
		return efis.TanksGal(st.afr, st.engPr.Tanks)
	}
	return 0
}

// fmtETE formats a time en route: MM:SS below an hour, else HH:MM.
func fmtETE(d time.Duration) string {
	s := int(d / time.Second)
	if s < 3600 {
		return two(s/60) + ":" + two(s%60)
	}
	return strconv.Itoa(s/3600) + ":" + two(s/60%60)
}
