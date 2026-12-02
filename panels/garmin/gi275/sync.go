package gi275

import (
	"math"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
)

// Standby SYNC Control (GI 275 PG p. 55): on a unit configured as a
// standby, System > Setup > SYNC Control > Standby SYNC turns off the
// sharing of the BARO setting or the CDI source. Off, the standby keeps
// its own: its altimeter reads on its own setting, and its CDI shows its
// own source, while the rest of the system goes on with the shared ones.
// Turned on again, the unit takes the system's.
//
// Side SYNC (pilot and co-pilot sides) is not built: fshub's cockpit has
// no sides.

// standby reports whether the unit is configured as a standby: everything
// but a primary ADI or HSI.
func (st state) standby() bool { return !st.halfMenu() }

// localBaro reports whether the unit uses its own altimeter setting.
func (st state) localBaro() bool { return st.standby() && !st.sync.Baro && st.ownBaro > 0 }

// localCDI reports whether the unit shows its own CDI source.
func (st state) localCDI() bool { return st.standby() && !st.sync.CDI && st.ownCDI.ok }

// rebaro is the indicated altitude alt, read on setting from (hPa), read
// on setting to instead: the standard atmosphere's height of each
// setting's pressure.
func rebaro(alt, from, to float64) float64 {
	if from <= 0 || to <= 0 {
		return alt
	}
	h := func(mb float64) float64 { return 145366.45 * (1 - math.Pow(mb/1013.25, 0.190284)) }
	return alt + h(from) - h(to) // a higher setting reads higher
}

// setBaro sets the altimeter setting: the unit's own, or the system's
// through the simulator.
func (p *Panel) setBaro(st state, v float64) {
	if st.localBaro() {
		p.edit(func(s *settings) { s.ownBaro = v })
		return
	}
	p.setPending("BARO", v)
	p.simSet("BARO_SETTING_MB", 0, v)
}

// selectCDI makes o the CDI source: the unit's own with CDI Source sync
// off, else the system's, which the sim panel keeps (NAV_SOURCE_SELECT).
func (p *Panel) selectCDI(st state, o cdiChoice) {
	if st.standby() && !st.sync.CDI {
		p.edit(func(s *settings) { s.ownCDI = o })
		return
	}
	p.send(bus.ToRole("sim"), labels.CmdNavSourceSelect, labels.NavSourceSelectCmd{HSI: 1, Src: uint8(o.src), VLOC: o.vloc}.Append(nil))
}

// syncPages adds System > Setup > SYNC Control > Standby SYNC to the menu.
func syncPages() {
	titles["setup"], parents["setup"] = "Setup", "system"
	titles["sync"], parents["sync"] = "SYNC Control", "setup"
	titles["standbysync"], parents["standbysync"] = "Standby SYNC", "sync"
	pages["setup"] = []item{{label: "SYNC Control", open: "sync"}}
	pages["sync"] = []item{{label: "Standby SYNC", open: "standbysync",
		off: func(st state) bool { return !st.standby() }}}
	pages["standbysync"] = []item{
		{label: "BARO", value: func(st state) string { return onOff(st.sync.Baro) },
			act: func(p *Panel, st state) {
				p.edit(func(s *settings) {
					s.sync.Baro = !s.sync.Baro
					s.ownBaro = 0
					if !s.sync.Baro {
						s.ownBaro = st.baroMB // the setting carries on, now the unit's own
					}
				})
			}},
		{label: "CDI Source", value: func(st state) string { return onOff(st.sync.CDI) },
			act: func(p *Panel, st state) {
				p.edit(func(s *settings) {
					s.sync.CDI = !s.sync.CDI
					s.ownCDI = cdiChoice{}
					if !s.sync.CDI {
						s.ownCDI = cdiChoice{ok: st.cdi.OK, src: st.cdi.Src, vloc: st.cdi.VLOC}
					}
				})
			}},
	}
	pages["system"] = append(pages["system"], item{label: "Setup", open: "setup"})
}
