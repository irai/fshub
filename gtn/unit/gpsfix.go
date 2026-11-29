package unit

import (
	"fmt"

	"github.com/irai/fshub/gns/nav"
)

// What the GPS Status and SBAS Providers pages say about the receiver.
//
// fshub has no GPS receiver. The gateway's GPS sensor panel reports whether
// SBAS is in use and the protection levels (nav.Integrity), and the
// instructor can fail either. The pages show that report: the solution
// (PG 15.2: a differential solution is one with SBAS corrections), and the
// accuracy fields. The accuracy figures are fshub's own: a third of the
// protection level, which is about the ratio between a 95% accuracy and an
// integrity bound. There is still no satellite data, so the sky view and
// the signal graph stay empty.

// fixNoBound is the protection level, in metres, from which the receiver
// has no bound at all (the GPS sensor panel sends 99999).
const fixNoBound = 50000

// gpsFix is the receiver's state as the pages show it.
type gpsFix struct {
	solution        string // GPS Solution
	epu, hfom, vfom string // accuracy fields
	note            string // what is wrong, empty when nothing is
	sbas            string // SBAS line of the SBAS Providers page
	sbasOK          bool   // SBAS is in use
}

// receiver returns the integrity the unit works with: the receiver's
// report, without SBAS when the pilot has turned every SBAS provider off
// (PG 15.2.2). fshub does not know which provider covers the aircraft, so
// turning off some of them changes nothing.
func (u *Unit) receiver(in nav.Integrity) nav.Integrity {
	if !in.Known || !u.sbasAllOff() {
		return in
	}
	in.SBAS = false
	in.VPLm = 2 * fixNoBound // no vertical bound without SBAS
	return in
}

func (u *Unit) sbasAllOff() bool {
	for _, off := range u.gsys.sbasOff {
		if !off {
			return false
		}
	}
	return true
}

// fix describes the receiver for the status pages.
func (u *Unit) fix() gpsFix {
	f := gpsFix{solution: "Acquiring", epu: "__.__ NM", hfom: "___ FT", vfom: "___ FT", sbas: "No SBAS data"}
	if !u.state.Valid {
		return f
	}
	f.solution = "3D Nav"
	in := u.state.Integrity
	if !in.Known {
		return f // an older gateway, or the stand-alone front end
	}
	if in.HPLm < fixNoBound {
		f.epu = fmt.Sprintf("%.2f NM", max(0.01, in.HPLm/3/1852)) // the field's smallest figure
		f.hfom = fmt.Sprintf("%.0f FT", in.HPLm/3/0.3048)
	} else {
		f.note = "GPS integrity lost"
	}
	if in.VPLm < fixNoBound {
		f.vfom = fmt.Sprintf("%.0f FT", in.VPLm/3/0.3048)
	}
	switch {
	case in.SBAS:
		f.solution, f.sbas, f.sbasOK = "3D Diff Nav", "SBAS in use", true
	case u.sbasAllOff():
		f.sbas = "SBAS off: all providers disabled"
	default:
		f.sbas = "SBAS not available"
	}
	if !in.SBAS && f.note == "" {
		f.note = f.sbas
	}
	return f
}
