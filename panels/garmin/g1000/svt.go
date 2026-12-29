package g1000

import (
	"image"
	"image/color"
	"math"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/garmin/efis"
)

// Synthetic vision (PG 8, Synthetic Vision Technology): PFD, SYN VIS, then
// SYN TERR turns the terrain on; PATHWAY, HRZN HDG and APTSIGNS need it.
// The drawing is shared with the TXi (efis.SVT): terrain from the user's
// terrain data, runways, the flight path marker, horizon headings,
// airport signs and pathways.

// svtOn reports whether synthetic terrain is selected.
func (u *Unit) svtOn() bool { return u.set.synTerr }

// svtFrame fills the frame's synthetic vision. Called with the lock held.
func (u *Unit) svtFrame(st *state) {
	here, ok := st.here()
	ground := st.terrain
	if ground != nil {
		ground = efis.Level(ground, st.runways) // for the picture only
	}
	st.svt = efis.SVT{
		OK:   u.svtOn() && ok && st.airOK && st.attOK && st.terrain != nil,
		Here: here, AltFt: float64(st.gps.AltFt),
		HeadingTrue: float64(st.att.HeadingTrue), Pitch: float64(st.att.Pitch), Roll: float64(st.att.Roll),
		CX: attCX, CY: attCY, PxPerDeg: pxPerDeg,
		Terrain: ground, Cache: &u.svtC, DimRunways: true,
	}
	if fp := u.Nav.Plan(); fp != nil && u.Nav.ApproachActive() {
		if r := fp.Procedure(navdb.Approach); r != nil && r.Proc != nil {
			if r.Proc.Airport != nil {
				st.apprApt = r.Proc.Airport.Ident
			}
			st.apprRwy = approachRunway(r.Proc.Ident)
		}
	}
}

// trueAlt is where an altitude flown on the altimeter lies in the terrain
// picture, which is drawn at true heights: moved by the difference between
// the GPS altitude and the altimeter now. So an aircraft level at its
// selected altitude is on that line.
func (st *state) trueAlt(ind float64) float64 {
	if !st.airOK {
		return ind
	}
	return ind + float64(st.gps.AltFt) - float64(st.air.AltIndFt)
}

// approachRunway is the runway an approach ident names: "R11C" and
// "I22L" give "11C" and "22L"; a circling approach gives "".
func approachRunway(ident string) string {
	i := 0
	for i < len(ident) && (ident[i] < '0' || ident[i] > '9') {
		i++
	}
	j := i
	for j < len(ident) && j < i+2 && ident[j] >= '0' && ident[j] <= '9' {
		j++
	}
	if j-i != 2 {
		return ""
	}
	if j < len(ident) && (ident[j] == 'L' || ident[j] == 'R' || ident[j] == 'C') {
		j++
	}
	return ident[i:j]
}

// drawSVT draws the synthetic vision over the plain sky and ground: the
// terrain and runways. It reports whether terrain was drawn.
func (u *Unit) drawSVT(c *gfx.Canvas, st *state) bool {
	if !st.svt.OK || !st.svt.DrawTerrain(c) {
		return false
	}
	st.svt.Runways(c, st.runways, st.apprApt, st.apprRwy)
	return true
}

// drawSVTSymbols draws what lies over the terrain and the zero pitch
// line: airport signs, horizon headings, pathways and the flight path
// marker (PG 8).
func (u *Unit) drawSVTSymbols(c *gfx.Canvas, st *state) {
	if !st.svt.OK {
		return
	}
	// the tapes hide the horizon headings and the signs (PG 8): clip to
	// the space between them
	mid := c.Sub(image.Rect(spdTape.Max.X+2, 60, altTape.Min.X-18, hsiCY-hsiR-30))
	if u.set.aptSigns {
		st.svt.AirportSigns(mid, u.DB)
	}
	if u.set.hrznHdg {
		st.svt.HorizonHeadings(mid, float64(st.att.HeadingMag))
	}
	if u.set.pathway {
		boxes, trk, col := u.pathway(st)
		st.svt.Pathway(mid, boxes, trk, col)
	}
	st.svt.FPM(c, float64(st.gps.TrackTrue), float64(st.gps.GSKt), float64(st.air.VSFPM))
}

// Pathway geometry (PG 8, Pathways): boxes along the active leg ahead of
// the aircraft, a box every pathStepNM, at most pathBoxes.
const (
	pathStepNM = 0.6
	pathBoxes  = 8
)

// pathway places the pathway boxes on the active leg, at the selected
// altitude, or on the approach's glidepath below it (PG 8: level at the
// selected altitude up to the glidepath, then down it, whichever is
// lower). Magenta on GPS, green when the CDI is on the localizer. fshub's
// navigator has no programmed altitudes for legs, so en route the boxes
// are at the selected altitude only, and only the active leg is drawn.
// Called with the lock held.
func (u *Unit) pathway(st *state) ([]efis.PathwayBox, []float64, color.Color) {
	sol := u.sol
	if !sol.Active || sol.ToWaypoint == nil || sol.OBSAnnun == "SUSP" || !st.cdi.OK {
		return nil, nil, nil
	}
	col := color.Color(efis.Magenta)
	if st.cdi.VLOC {
		if st.cdi.Name != "LOC1" {
			return nil, nil, nil // VOR courses get no pathway (PG 8)
		}
		col = efis.Green
	}
	alt := float64(st.gps.AltFt)
	if st.apOK {
		alt = st.trueAlt(float64(st.ap.AltitudeTarget))
	}
	dtkTrue := geo.Norm360(sol.DTKMag + u.state.MagVar)
	along := math.Sqrt(math.Max(0, sol.DISNM*sol.DISNM-sol.XTKNM*sol.XTKNM))
	var boxes []efis.PathwayBox
	var trk []float64
	for k := 1; k <= pathBoxes; k++ {
		s := float64(k) * pathStepNM
		if s > along {
			break
		}
		a := alt
		if sol.GPValid {
			// the glidepath: through the aircraft's height less its
			// deviation, descending ahead
			path := float64(st.gps.AltFt) - sol.GPDevFt - math.Tan(sol.GPAngleDeg*math.Pi/180)*s*nav.FeetPerNM
			a = math.Min(alt, path)
		}
		boxes = append(boxes, efis.PathwayBox{Pos: geo.Destination(sol.ToWaypoint.Pos, dtkTrue+180, along-s), AltFt: a})
		trk = append(trk, dtkTrue)
	}
	return boxes, trk, col
}
