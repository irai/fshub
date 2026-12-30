package gfc600

import (
	"math"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/panels/avsys"
)

// The GFC on one AP system with another type of autopilot (a System 50) is
// one autopilot with it: they share what both have (avsys.APShare,
// AP_SHARED). GFCs share all their settings with each other, armed modes
// and references included, through afcs.settings (share.go), so from
// another GFC only the version of AP_SHARED counts.

// sharesWhole reports whether a flight control system shares its settings as
// a GFC does.
func sharesWhole(p bus.PanelInfo) bool {
	if p.Desc == nil {
		return false
	}
	for _, o := range p.Desc.Owns {
		if o.Name == ObjSettings {
			return true
		}
	}
	return false
}

// standby is Step's work while another autopilot flies, of any type: nothing
// this unit senses changes a mode, and the servos' grace starts when it
// takes over. The caller holds the lock.
func (a *AFCS) standby(in Inputs) {
	a.engAt, a.servoOut = in.Now, time.Time{}
	a.moveUntil, a.syncBug = time.Time{}, false
	a.airFailed = !in.AirOK
	if a.alert != "" && !a.alertUntil.IsZero() && in.Now.After(a.alertUntil) {
		a.clearAlert()
	}
}

// APSettings implements avsys.APUnit.
func (a *AFCS) APSettings(prev avsys.APSettings) (s avsys.APSettings, presses uint64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	s.Turn, s.Extra = prev.Turn, prev.Extra&labels.APExtraGPSS // the GFC has neither control
	roll := false
	switch a.lat {
	case HDG:
		roll = true
		s.Modes |= labels.APModeHDG
		s.Extra &^= labels.APExtraGPSS // the GFC's HDG flies the bug
	case NAV:
		roll = true
		if a.navSrc == "GPS" && !a.apr && prev.Has(labels.APModeHDG) && prev.Is(labels.APExtraGPSS) {
			s.Modes |= labels.APModeHDG // GPS steering, selected as heading mode with GPSS
			break
		}
		s.Modes |= labels.APModeNAV
		if a.apr {
			s.Modes |= labels.APModeAPR
		}
	default:
		if a.in.Standby && a.ap && prev.Is(labels.APExtraREV) {
			// a mode the GFC does not have flies on
			s.Modes |= prev.Modes & (labels.APModeNAV | labels.APModeAPR)
			s.Extra |= labels.APExtraREV
		}
	}
	switch a.vert {
	case ALT:
		s.Modes, s.Alt = s.Modes|labels.APModeALT, altFt(a.altRef)
	case VS:
		s.Modes, s.VS = s.Modes|labels.APModeVS, int(math.Round(a.vsRef))
	case IAS:
		s.Modes, s.IAS = s.Modes|labels.APModeFLC, int(math.Round(a.iasRef))
	}
	switch {
	case a.ap:
		s.Modes |= labels.APModeMaster
	case a.fd && a.in.Standby && prev.Is(labels.APExtraStandby) && roll:
		// a mode selected on an autopilot that is on in standby engages it
		s.Modes |= labels.APModeMaster
	case a.fd:
		s.Modes |= labels.APModeFD
	case prev.Is(labels.APExtraStandby):
		s.Extra |= labels.APExtraStandby // on, but it flies nothing: here that is AP off
	}
	return s, a.presses
}

func altFt(v float64) int { return int(math.Round(v)) }

// LoadAPSettings implements avsys.APUnit: it changes only what differs, so
// what the other type has no notion of (an armed mode, the pitch held)
// stays.
func (a *AFCS) LoadAPSettings(s avsys.APSettings, presses uint64) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if presses != a.presses {
		return false
	}
	in := a.in
	on := s.Has(labels.APModeMaster)
	if !on && !s.Has(labels.APModeFD) {
		if a.fd {
			a.fdOff()
		}
		if a.ap {
			a.ap, a.cws, a.yd = false, false, false
		}
		return true
	}
	if !a.ensureFD(in) {
		return false // no attitude yet
	}
	if on != a.ap {
		a.ap, a.cws, a.yd = on, false, on && a.cfg.YawDamper
		if on {
			a.engAt = in.Now
			a.clearAlert()
		}
	}
	a.loadLat(s, in)
	a.loadVert(s, in)
	return true
}

func (a *AFCS) loadLat(s avsys.APSettings, in Inputs) {
	gps := s.Has(labels.APModeHDG) && s.Is(labels.APExtraGPSS)
	nav := s.Has(labels.APModeNAV) && !s.Is(labels.APExtraREV)
	apr := nav && s.Has(labels.APModeAPR)
	switch {
	case s.Has(labels.APModeHDG) && !gps:
		if a.lat != HDG {
			a.setLat(HDG, in.Now, false)
			a.bugSeen = false
		}
		return
	case (nav || gps && in.Nav.Source == "GPS") && in.Nav.Valid:
		if (a.lat == NAV || a.latArm == NAV) && a.apr == apr && a.navID == in.Nav.ID {
			return
		}
		if !in.Standby {
			a.selectNav(in, apr) // as if the key was pressed here: it may arm
			return
		}
		a.navSrc, a.navID, a.apr, a.vertArm = in.Nav.Source, in.Nav.ID, apr, ""
		a.setLat(NAV, in.Now, false)
		return
	}
	if a.lat == HDG || a.lat == NAV {
		a.latArm, a.vertArm = "", ""
		a.setROL(in, false)
	}
}

func (a *AFCS) loadVert(s avsys.APSettings, in Inputs) {
	switch {
	case s.Has(labels.APModeALT):
		if a.vert != ALT || altFt(a.altRef) != s.Alt {
			a.setVert(ALT, in.Now, false)
			a.altRef = float64(s.Alt)
		}
	case s.Has(labels.APModeVS):
		if a.vert != VS {
			a.setVert(VS, in.Now, false)
		}
		a.vsRef = clamp(float64(s.VS), a.cfg.MaxVS)
	case s.Has(labels.APModeFLC):
		if a.vert != IAS {
			a.setVert(IAS, in.Now, false)
		}
		a.iasRef = math.Max(a.cfg.MinIAS, math.Min(a.cfg.MaxIAS, float64(s.IAS)))
	case a.vert == ALT || a.vert == VS || a.vert == IAS:
		a.setPIT(in, false)
	}
}
