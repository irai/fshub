package unit

import (
	"fmt"
	"math"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/gns/terrain"
)

// field is a navigation data field (the guide's "user fields").
type field int

const (
	fDIS  field = iota // distance to the active waypoint
	fBRG               // bearing to it
	fDTK               // desired track
	fTRK               // ground track
	fGS                // ground speed
	fETE               // time to the active waypoint
	fETA               // arrival time at it (UTC)
	fXTK               // cross-track error
	fTKE               // track angle error
	fDISD              // distance to destination
	fETED              // time to destination
	fGSL               // GPS altitude

	// Default Navigation's Data list adds these (trainer, PG 1.11.1).
	fACTV     // active waypoint
	fDBAPT    // distance and bearing from the destination airport
	fESA      // en route safe altitude
	fETAD     // arrival time at the destination
	fFuelFlow // total fuel flow (no sensor: dashes)
	fGenTimer // generic timer
	fMSA      // minimum safe altitude around the aircraft
	fOATs     // static air temperature (no sensor)
	fOATt     // total air temperature (no sensor)
	fTime     // current time
	fTOD      // time to top of descent
	fTripTimer
	fVSR  // vertical speed required
	fWind // wind (needs air data: unavailable)
	fieldCount
)

// fieldGridCount is how many fields the Select Field Type grid offers (Map
// page and right column): those before the Default Navigation additions.
const fieldGridCount = fGSL + 1

var fieldLabels = [fieldCount]string{"DIS", "BRG", "DTK", "TRK", "GS", "ETE", "ETA", "XTK", "TKE", "DIS-D", "ETE-D", "GSL",
	"ACTV WPT", "D/B APT", "ESA", "ETA-D", "Fuel Flow", "GEN Timer", "MSA", "OAT (S)", "OAT (T)", "Time", "TOD", "Trip Timer", "VSR", "Wind"}

func (f field) label() string { return fieldLabels[f] }

// Factory defaults seen on the trainer.
var (
	defaultMapFields = [4]field{fDTK, fTRK, fGS, fDIS} // top left, top right, bottom left, bottom right
	defaultBarFields = [2]field{fDIS, fBRG}
)

// value returns a field's number and unit; dashes when not available, as
// the trainer shows them ("__._ NM", "___°", "__:__").
func (f field) value(u *Unit) (string, string) {
	s, sol := u.state, u.sol
	act := sol.Active && s.Valid
	switch f {
	case fDIS:
		if !act {
			return "__._", u.distU()
		}
		return u.fmtDist(sol.DISNM), u.distU()
	case fDISD:
		if !act {
			return "__._", u.distU()
		}
		return u.fmtDist(sol.DestDISNM), u.distU()
	case fBRG:
		if !act {
			return "___", "°"
		}
		return u.fmtMagAngle(sol.BRGMag), u.angleU()
	case fDTK:
		if !act {
			return "___", "°"
		}
		return u.fmtMagAngle(sol.DTKMag), u.angleU()
	case fTRK:
		if !s.Valid {
			return "___", "°"
		}
		return u.fmtAngle(s.TrackTrue, s.MagVar), u.angleU()
	case fGS:
		if !s.Valid {
			return "___", u.spdU()
		}
		return u.fmtSpd(s.GSKt), u.spdU()
	case fETE:
		if !act {
			return "__:__", ""
		}
		return fmtDur(sol.ETE), ""
	case fETED:
		if !act {
			return "__:__", ""
		}
		return fmtDur(sol.DestETE), ""
	case fETA:
		if !act || sol.ETA.IsZero() {
			return "__:__", ""
		}
		return u.clock(sol.ETA)
	case fXTK:
		if !act {
			return "__._", u.distU()
		}
		side := "R"
		if sol.XTKNM < 0 {
			side = "L"
		}
		return u.fmtDist(math.Abs(sol.XTKNM)) + side, u.distU()
	case fTKE:
		if !act || s.GSKt < 1 {
			return "___", "°"
		}
		side := "R"
		if sol.TKE < 0 {
			side = "L"
		}
		return fmt.Sprintf("%.0f%s", math.Abs(sol.TKE), side), "°"
	case fGSL:
		if !s.Valid {
			return "_____", "FT"
		}
		return fmt.Sprintf("%.0f", s.AltFt), "FT"
	case fACTV:
		if !act || sol.ToIdent == "" {
			return "_____", ""
		}
		return sol.ToIdent, ""
	case fDBAPT:
		apt := u.destAirport()
		if apt == nil || !s.Valid {
			return "__._", u.distU()
		}
		brg := geo.Bearing(apt.Pos, s.Pos)
		return u.fmtDist(geo.Distance(apt.Pos, s.Pos)), u.distU() + " " + u.fmtAngle(brg, magVar(u, apt)) + "°"
	case fESA:
		if v, ok := u.routeESA(); ok {
			return v, "FT"
		}
		return "_____", "FT"
	case fMSA:
		if u.terrain != nil && s.Valid {
			// the highest terrain within 25 NM, cleared as for the ESA
			if h, ok := u.terrain.MaxAlong([]geo.LatLon{s.Pos}, 25); ok {
				return fmt.Sprintf("%.0f", terrain.SafeAltitude(h)), "FT"
			}
		}
		return "_____", "FT"
	case fETAD:
		if !act || sol.DestETE <= 0 {
			return "__:__", ""
		}
		return u.clock(u.now().Add(sol.DestETE))
	case fFuelFlow:
		return "___._", u.fuelFlowU()
	case fOATs, fOATt:
		return "___", u.tempU()
	case fWind:
		return "___", "°"
	case fGenTimer:
		return fmtTimer(u.timers.generic(u.now())), ""
	case fTripTimer:
		return fmtTimer(u.timers.trip(u.now())), ""
	case fTime:
		return u.clock(u.now())
	case fTOD:
		if st := u.vnavCompute(); st.valid && !st.descent && st.toTOD > 0 {
			return fmtDur(st.toTOD), ""
		}
		return "__:__", ""
	case fVSR:
		if st := u.vnavCompute(); st.valid && st.vsrFpm != 0 {
			return fmt.Sprintf("%.0f", st.vsrFpm), "FPM"
		}
		return "_____", "FPM"
	}
	return "", ""
}

// fmtTimer formats a timer as mm:ss, or hh:mm:ss past an hour ("00:00", as
// the trainer's GEN Timer field).
func fmtTimer(d time.Duration) string {
	s := int(d.Seconds())
	if s >= 3600 {
		return fmt.Sprintf("%d:%02d:%02d", s/3600, s/60%60, s%60)
	}
	return fmt.Sprintf("%02d:%02d", s/60, s%60)
}

// destAirport is the active plan's last airport, or nil.
func (u *Unit) destAirport() *navdb.Waypoint {
	fp := u.Nav.Plan()
	if fp == nil {
		return nil
	}
	for i := len(fp.Waypoints) - 1; i >= 0; i-- {
		w := fp.Waypoints[i]
		if l := fp.Leg(w); l != nil && l.Proc != nil && l.Proc.Airport != nil {
			return l.Proc.Airport
		}
		if w.Kind == navdb.Airport {
			return w
		}
	}
	return nil
}

// routeESA is the en route safe altitude from the aircraft along the rest of
// the route: terrain within 10 NM, cleared as Grid MORAs are.
func (u *Unit) routeESA() (string, bool) {
	if u.terrain == nil || !u.state.Valid {
		return "", false
	}
	pts := []geo.LatLon{u.state.Pos}
	if fp := u.Nav.Plan(); fp != nil && u.Nav.ActiveIndex() >= 0 {
		for _, w := range fp.Waypoints[u.Nav.ActiveIndex():] {
			pts = append(pts, w.Pos)
		}
	} else if d := u.Nav.DirectTarget(); d != nil {
		pts = append(pts, d.Pos)
	}
	h, ok := u.terrain.MaxAlong(pts, 10)
	if !ok {
		return "", false
	}
	return fmt.Sprintf("%.0f", terrain.SafeAltitude(h)), true
}

// fmtDeg formats a bearing as three digits ("232").
func fmtDeg(d float64) string { return fmt.Sprintf("%03.0f", geo.Norm360(math.Round(d))) }

// fmtNM formats a distance: one decimal below 100 NM ("16.6"), whole miles above.
func fmtNM(d float64) string {
	if d < 99.95 {
		return fmt.Sprintf("%.1f", d)
	}
	return fmt.Sprintf("%.0f", d)
}

// fmtDur formats a time as mm:ss below an hour, hh:mm above.
func fmtDur(d time.Duration) string {
	if d <= 0 {
		return "__:__"
	}
	h := int(d.Hours())
	m := int(d.Minutes()) % 60
	if h == 0 {
		return fmt.Sprintf("%02d:%02d", m, int(d.Seconds())%60)
	}
	return fmt.Sprintf("%02d:%02d", h, m)
}
