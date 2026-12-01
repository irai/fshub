package unit

import (
	"fmt"
	"math"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/link"
)

// VLOC is the simulator's NAV1 receiver as the unit's VLOC side: the
// radio's deviation drives the CDI when the CDI key selects VLOC, and the
// station window shows the tuned station.
type VLOC struct {
	Valid      bool    // receiving a station
	Ident      string  // station ident from the simulator
	CDI        float64 // -1..1, positive = needle right (fly right)
	ToFrom     string  // "TO", "FROM" or ""
	CourseMag  float64 // selected course (OBS)
	BearingMag float64 // bearing to the station
	DistNM     float64 // DME distance, 0 if none
	GSValid    bool
	GS         float64 // -1..1, positive = fly up
}

// SetVLOC feeds the simulator's NAV1 receiver data.
func (u *Unit) SetVLOC(v VLOC) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.vloc = v
}

// SetLinkStatus shows the simulator output's Auto result on AUX Setup 2.
func (u *Unit) SetLinkStatus(s string) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.linkStatus = s
}

// LinkInput is what the simulator output (gns/link) needs from the unit.
func (u *Unit) LinkInput(headingMag float64) link.Input {
	u.mu.Lock()
	defer u.mu.Unlock()
	return link.Input{
		Sol:        u.sol,
		Valid:      u.state.Valid,
		HeadingMag: headingMag,
		Mode:       u.setup.simOut,
		HSICourse:  u.setup.hsiCourse,
		VLOC:       u.Source == SourceVLOC,
	}
}

// LinkSettings returns the simulator output settings (AUX Setup 2), which
// the navigators of a GPS system share.
func (u *Unit) LinkSettings() link.Settings {
	u.mu.Lock()
	defer u.mu.Unlock()
	return link.Settings{Mode: u.setup.simOut, HSICourse: u.setup.hsiCourse}
}

// LoadLinkSettings takes another navigator's simulator output settings.
func (u *Unit) LoadLinkSettings(s link.Settings) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.setup.simOut, u.setup.hsiCourse = s.Mode, s.HSICourse
}

// drawStation fills the station window: the simulator's tuned station
// (ident, radial from it, DME), else the database VOR on the frequency.
func (u *Unit) drawStation(c *gfx.Canvas) {
	lg := gfx.LineH(gfx.Large)
	y := identBox.Min.Y + 2
	if v := u.vloc; v.Valid && v.Ident != "" {
		kind := "VOR"
		if v.GSValid {
			kind = "LOC"
		}
		c.Text(3, y+2, kind, gfx.Cyan, gfx.Small)
		c.TextR(leftW-3, y, v.Ident, gfx.White, gfx.Large)
		y += lg + 2
		radial := geo.Norm360(v.BearingMag + 180)
		c.TextC(leftW/2, y, fmt.Sprintf("R%03.0f°", radial), gfx.White, gfx.Large)
		y += lg + 2
		if v.DistNM > 0 {
			c.TextC(leftW/2, y, fmtNM(v.DistNM), gfx.White, gfx.Normal)
		}
		return
	}
	if w := u.tunedStation(); w != nil {
		c.Text(3, y+2, "VOR", gfx.Cyan, gfx.Small)
		c.TextR(leftW-3, y, w.Ident, gfx.White, gfx.Large)
		y += lg + 2
		radial := geo.Norm360(geo.Bearing(w.Pos, u.state.Pos) - u.state.MagVar)
		c.TextC(leftW/2, y, fmt.Sprintf("R%03.0f°", radial), gfx.White, gfx.Large)
		y += lg + 2
		c.TextC(leftW/2, y, fmtNM(geo.Distance(w.Pos, u.state.Pos)), gfx.White, gfx.Normal)
	}
}

// cdiInputs is what the Default NAV CDI shows: the GPS solution, or the
// VLOC receiver when the CDI key selects VLOC.
func (u *Unit) cdiInputs() (active bool, defl float64, toFrom string) {
	if u.Source == SourceVLOC {
		if !u.vloc.Valid {
			return false, 0, ""
		}
		return true, math.Max(-1, math.Min(1, u.vloc.CDI)), u.vloc.ToFrom
	}
	return u.sol.Active, u.sol.CDI, u.sol.ToFrom
}
