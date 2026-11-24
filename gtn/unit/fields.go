package unit

import (
	"fmt"
	"math"
	"time"

	"github.com/irai/fshub/gns/geo"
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
	fieldCount
)

var fieldLabels = [fieldCount]string{"DIS", "BRG", "DTK", "TRK", "GS", "ETE", "ETA", "XTK", "TKE", "DIS-D", "ETE-D", "GSL"}

func (f field) label() string { return fieldLabels[f] }

// Factory defaults seen on the trainer.
var (
	defaultMapFields  = [4]field{fDTK, fTRK, fGS, fDIS} // top left, top right, bottom left, bottom right
	defaultDNavFields = [6]field{fDIS, fDTK, fBRG, fGS, fTRK, fETE}
	defaultBarFields  = [2]field{fDIS, fBRG}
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
	}
	return "", ""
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
