package nav

// Integrity monitoring.
//
// A certified GPS navigator does not only compute a position: it bounds
// how wrong that position can be (the horizontal and vertical protection
// levels, HPL and VPL) and compares the bounds with the alarm limits of
// what is being flown. When a bound passes its limit the unit says so, and
// on an approach it gives up the level of service it can no longer assure.
//
// The 500W pilot's guide (190-00357-00 Rev H, section 5, the LPV approach
// walk-through) describes the approach case:
//
//   - "Sixty seconds prior to reaching the FAF ... the unit will check the
//     required Horizontal Alarm Limit (HAL) and Vertical Alarm Limit (VAL)
//     to ensure the GPS position integrity is within limits to complete the
//     LPV precision approach."
//   - If they are exceeded "the approach will be downgraded to a
//     non-precision approach indicated by 'LNAV' on the moving map, a
//     message that the approach is downgraded ('Approach downgraded - Use
//     LNAV minima'), and the glideslope indicator will be flagged."
//   - "In the rare event the GPS integrity cannot meet the non-precision
//     HAL limits, the unit will send a message to the pilot to abort the
//     approach ('Abort Approach - Loss of Navigation'). The unit will
//     revert to terminal limits to support navigation to the missed
//     approach."
//
// The alarm limits are the public ones of the SBAS standards: 40 m and
// 50 m for LPV, 40 m for LP, 0.3 NM for LNAV, 1 NM in the terminal area and
// 2 NM en route. Vertical guidance of any kind (LPV, L/VNAV, LNAV+V) comes
// from SBAS on these units, so it goes when SBAS does.
//
// fshub has no GPS receiver: the protection levels come from the gateway's
// GPS sensor panel, which reports a healthy SBAS receiver until the
// instructor fails SBAS or GPS integrity (State.Integrity).

// Integrity is what the GPS receiver says about its own position.
type Integrity struct {
	// Known is false when the receiver reports nothing (an older gateway):
	// integrity is then not monitored, as before.
	Known bool
	SBAS  bool    // SBAS corrections are in use
	HPLm  float64 // horizontal protection level, metres
	VPLm  float64 // vertical protection level, metres
}

// NoBoundM is the protection level, in metres, from which the receiver has
// no bound at all (the GPS sensor panel sends 99999).
const NoBoundM = 50000.0

// WithoutSBAS returns the report as a unit sees it with SBAS turned off by
// the pilot: no SBAS corrections and no vertical bound. A report that is
// not Known is returned unchanged.
func (in Integrity) WithoutSBAS() Integrity {
	if !in.Known {
		return in
	}
	in.SBAS = false
	in.VPLm = 2 * NoBoundM
	return in
}

// Accuracy returns the horizontal and vertical accuracy figures a status
// page shows (HFOM and VFOM), in metres, and whether each exists. They are
// fshub's own: a third of the protection level, which is about the ratio
// between a 95% accuracy and an integrity bound. There is none without a
// bound, or without a report.
func (in Integrity) Accuracy() (hM float64, hOK bool, vM float64, vOK bool) {
	if !in.Known {
		return 0, false, 0, false
	}
	return in.HPLm / 3, in.HPLm < NoBoundM, in.VPLm / 3, in.VPLm < NoBoundM
}

// RAIM reports whether the receiver can monitor its own integrity well
// enough for a non-precision approach: a horizontal bound within 0.3 NM.
// It does not need SBAS. A unit's RAIM prediction uses it: fshub has no
// satellite almanac, so the prediction is the receiver's state when it is
// computed. With no report it is true, as before integrity was reported.
func (in Integrity) RAIM() bool { return !in.Known || in.HPLm <= halApproach }

// Alarm limits, metres.
const (
	halLPV      = 40.0
	valVertical = 50.0
	halApproach = 0.3 * 1852
	halTerminal = 1.0 * 1852
	halEnroute  = 2.0 * 1852
)

// integrityCheckSecs is how long before the FAF the approach's level of
// service is checked (500W PG: sixty seconds).
const integrityCheckSecs = 60.0

// Messages the engine posts (500W PG; the loss of integrity wording is the
// GTN's as best recalled and has not been checked against a guide).
const (
	MsgApproachDowngraded = "Approach downgraded - Use LNAV minima"
	MsgAbortApproach      = "Abort Approach - Loss of Navigation"
	MsgLossOfIntegrity    = "Loss of integrity - Verify GPS position with other navigation equipment"
)

// serviceOK reports whether the receiver's integrity supports an approach
// level of service.
func serviceOK(m Mode, in Integrity) bool {
	switch m {
	case ModeLPV:
		return in.SBAS && in.HPLm <= halLPV && in.VPLm <= valVertical
	case ModeLP:
		return in.SBAS && in.HPLm <= halLPV
	case ModeLVNAV, ModeLNAVV:
		return in.SBAS && in.VPLm <= valVertical
	}
	return true
}

// monitorApproach applies integrity to the approach's level of service,
// from sixty seconds before the FAF. It returns the level to fly, and false
// when the approach is aborted and guidance goes back to terminal limits.
// A downgrade stays for the rest of the approach, as on the unit: the
// level does not come back if integrity does.
func (e *Engine) monitorApproach(s State, sol *Solution, mode Mode, idx, faf int) (Mode, bool) {
	in := s.Integrity
	if !in.Known {
		return mode, true
	}
	if e.aprAbort {
		return mode, false
	}
	// from sixty seconds before the FAF, and all the way down from it
	check := idx > faf
	if idx == faf {
		check = sol.ToFrom == "FROM" || s.GSKt > 30 && sol.DISNM/s.GSKt*3600 <= integrityCheckSecs
	}
	if e.aprDown {
		mode = ModeLNAV
	}
	if !check {
		return mode, true
	}
	if in.HPLm > halApproach {
		e.aprAbort = true
		e.post(MsgAbortApproach)
		return mode, false
	}
	if !serviceOK(mode, in) {
		e.aprDown = true
		e.post(MsgApproachDowngraded)
		mode = ModeLNAV
	}
	return mode, true
}

// monitorIntegrity sets the solution's loss-of-integrity flag: the
// horizontal protection level is past the alarm limit of the phase of
// flight. It posts the message once each time integrity is lost.
func (e *Engine) monitorIntegrity(s State, sol *Solution) {
	in := s.Integrity
	if !in.Known {
		e.loi = false
		return
	}
	limit := halEnroute
	switch sol.Mode {
	case ModeTERM, ModeDPRT, ModeMAPR:
		limit = halTerminal
	case ModeLPV, ModeLP, ModeLVNAV, ModeLNAVV, ModeLNAV:
		limit = halApproach
	}
	lost := in.HPLm > limit
	if lost && !e.loi && !e.aprAbort {
		e.post(MsgLossOfIntegrity)
	}
	e.loi = lost
	sol.LOI = lost
	sol.Downgraded = e.aprDown
}

func (e *Engine) post(msg string) { e.msgs = append(e.msgs, msg) }

// TakeMessages returns the messages the engine has posted since the last
// call (an approach downgrade, a loss of integrity), for the unit's message
// page.
func (e *Engine) TakeMessages() []string {
	m := e.msgs
	e.msgs = nil
	return m
}
