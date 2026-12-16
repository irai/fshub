package unit

// ILS CDI capture and the approach VLOC reminders (pilot guide section 5,
// ILS Approach, and the message list):
//
//   - "When the ILS approach is activated (and the correct ILS frequency is
//     active in the VLOC window), the GNS 530W automatically switches within
//     1.2 nautical miles left or right of the final approach course. This
//     switch can take place anywhere from 2.0 to 15.0 nautical miles from the
//     FAF." Inside 2 NM it does not switch. Once the switch has occurred,
//     automatically or manually, it does not switch again until the approach
//     is reactivated or another approach is selected. Available for ILS,
//     localizer, SDF and LDA approaches, not back courses or VOR approaches.
//     AUX Setup 1 "ILS CDI Capture" Manual disables it (factory default Auto).
//     The guide's switch is gradual; ours is immediate.
//   - "Select appropriate frequency for approach": inbound within 3 NM of the
//     FAF and the active VLOC frequency does not match the approach's.
//   - "Select VLOC on CDI for approach": inbound within 3 NM of the FAF and
//     the active approach is not GPS-approved (CDI still on GPS).
//   - There is no automatic switch back to GPS for the missed approach; the
//     guide tells the pilot to press CDI.

import (
	"math"
	"strings"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

type ilsState struct {
	proc     *navdb.Procedure
	act      int  // nav approach activations when the state was reset
	switched bool // VLOC selected (auto or manually) for this approach
	vlocMsg  bool
	freqMsg  bool
}

const (
	ilsCaptureXTKNM = 1.2
	ilsCaptureMinNM = 2.0
	ilsCaptureMaxNM = 15.0
	vlocReminderNM  = 3.0
)

// approachCDI runs the ILS CDI capture and approach reminders; called from
// Update with the lock held.
func (u *Unit) approachCDI() {
	f, ok := u.Nav.FinalApproach(u.state.Pos)
	if !ok || !u.state.Valid {
		u.ils = ilsState{}
		return
	}
	if f.Proc != u.ils.proc || f.Activations != u.ils.act {
		u.ils = ilsState{proc: f.Proc, act: f.Activations}
	}
	if u.Source == SourceVLOC {
		u.ils.switched = true
	}
	inbound := math.Abs(geo.Norm180(u.state.TrackTrue-f.CourseTrue)) < 90
	if !f.Active || !f.Inbound || !inbound {
		return
	}
	p := f.Proc
	tuned := u.approachFreqTuned(p)
	if p.Localizer() && !u.setup.ilsManual && !u.ils.switched && tuned &&
		f.ToFAFNM >= ilsCaptureMinNM && f.ToFAFNM <= ilsCaptureMaxNM && math.Abs(f.XTKNM) <= ilsCaptureXTKNM {
		u.ils.switched = true
		u.setSource(SourceVLOC)
	}
	if f.ToFAFNM < 0 || f.ToFAFNM > vlocReminderNM {
		return
	}
	if p.LocFreqKHz != 0 && !tuned && !u.ils.freqMsg {
		u.ils.freqMsg = true
		u.msgs = append(u.msgs, "Select appropriate frequency for approach")
	}
	if !p.GPS() && u.Source == SourceGPS && !u.ils.vlocMsg {
		u.ils.vlocMsg = true
		u.msgs = append(u.msgs, "Select VLOC on CDI for approach")
	}
}

// approachFreqTuned reports whether the approach's localizer (or VOR) is the
// active VLOC frequency: by frequency when the data has it, else by the
// simulator receiver's station ident.
func (u *Unit) approachFreqTuned(p *navdb.Procedure) bool {
	if p.LocFreqKHz != 0 {
		return u.Radio.NavActive == p.LocFreqKHz
	}
	if !u.vloc.Valid {
		return false
	}
	if p.LocIdent != "" && u.vloc.Ident != "" {
		return strings.EqualFold(strings.TrimSpace(u.vloc.Ident), p.LocIdent)
	}
	return true
}

// setSource changes the CDI navigation source as the CDI key does and lets
// the simulator HSI follow (OnSource runs after the lock is released).
func (u *Unit) setSource(s NavSource) {
	u.Source = s
	if f := u.OnSource; f != nil {
		u.pending = append(u.pending, func() { f(s) })
	}
}
