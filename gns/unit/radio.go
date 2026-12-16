package unit

import (
	"fmt"

	"github.com/irai/fshub/gns/navdb"
)

// Radios holds the COM and VLOC frequencies in kHz.
type Radios struct {
	ComActive  int
	ComStandby int
	NavActive  int
	NavStandby int
	ComSel     bool // tuning cursor on COM (true) or VLOC (false)
}

const (
	comMin, comMax = 118, 136 // MHz
	navMin, navMax = 108, 117
	comStep        = 25 // kHz
	navStep        = 50
)

// tune adjusts the standby frequency under the tuning cursor.
func (r *Radios) tune(mhz bool, n int) {
	f, lo, hi, step := &r.NavStandby, navMin, navMax, navStep
	if r.ComSel {
		f, lo, hi, step = &r.ComStandby, comMin, comMax, comStep
	}
	m, k := *f/1000, *f%1000
	if mhz {
		span := hi - lo + 1
		m = lo + ((m-lo+n)%span+span)%span
	} else {
		steps := 1000 / step
		i := k / step
		i = ((i+n)%steps + steps) % steps
		k = i * step
	}
	*f = m*1000 + k
}

// SetStandby loads a frequency (MHz) into the right standby field:
// 108.00–117.95 goes to VLOC, 118.000–136.975 to COM. Returns false if out of range.
func (r *Radios) SetStandby(mhz float64) bool {
	k := navdb.KHz(mhz)
	switch {
	case k >= navMin*1000 && k < (navMax+1)*1000:
		r.NavStandby = k
	case k >= comMin*1000 && k < (comMax+1)*1000:
		r.ComStandby = k
	default:
		return false
	}
	return true
}

// FmtCom formats a COM frequency, e.g. 118.700.
func FmtCom(khz int) string { return fmt.Sprintf("%d.%03d", khz/1000, khz%1000) }

// FmtNav formats a VLOC frequency, e.g. 112.10.
func FmtNav(khz int) string { return fmt.Sprintf("%d.%02d", khz/1000, (khz%1000)/10) }

// SetRadios updates the frequencies from the simulator without triggering OnRadios.
func (u *Unit) SetRadios(comActive, comStandby, navActive, navStandby int) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if comActive > 0 {
		u.Radio.ComActive = comActive
	}
	if comStandby > 0 {
		u.Radio.ComStandby = comStandby
	}
	if navActive > 0 {
		u.Radio.NavActive = navActive
	}
	if navStandby > 0 {
		u.Radio.NavStandby = navStandby
	}
}

// SetExternalOBS feeds the course selected on an external HSI/CDI. It only
// takes effect while OBS mode is active (guide: the OBS course is set on the
// external CDI/HSI when OBS is selected).
func (u *Unit) SetExternalOBS(courseMag float64) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if on, _ := u.Nav.OBS(); on {
		u.Nav.SetOBSCourse(courseMag)
	}
}

// Radios returns a copy of the radio state.
func (u *Unit) Radios() Radios {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.Radio
}

func (u *Unit) radiosChanged() {
	if u.OnRadios == nil {
		return
	}
	r, f := u.Radio, u.OnRadios
	u.pending = append(u.pending, func() { f(r) })
}
