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
// accuracy fields (nav.Integrity.Accuracy, fshub's own figures). There is
// still no satellite data, so the sky view and the signal graph stay empty.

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
	if !u.sbasAllOff() {
		return in
	}
	return in.WithoutSBAS()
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
	h, hOK, v, vOK := in.Accuracy()
	if hOK {
		f.epu = fmt.Sprintf("%.2f NM", max(0.01, h/1852)) // the field's smallest figure
		f.hfom = fmt.Sprintf("%.0f FT", h/0.3048)
	} else {
		f.note = "GPS integrity lost"
	}
	if vOK {
		f.vfom = fmt.Sprintf("%.0f FT", v/0.3048)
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
