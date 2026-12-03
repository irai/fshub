package gi275

import (
	"image"
)

// The 'ADI' page's touch fields (GI 275 PG 2.1): a touch on a field gives
// it the Small knob and opens its keypad (keypad.go, PG 1.3 Data Entry);
// after Enter or Back the Small knob still sets it. A touch and hold, or
// a push of the Small knob with the keypad closed, syncs it.
//
//	Barometric Pressure Datafield  the altimeter setting; the sync
//	                               toggles STD BARO (PG p. 44)
//	Selected Altitude field        the selected altitude, 100 ft a
//	                               detent; the sync is the altitude
//	                               (PG p. 43)
//	Airspeed reference field       the autopilot's selected airspeed,
//	                               above the airspeed indicator, 1 kt a
//	                               detent; the sync is the airspeed
//	                               (user, from the real unit)
//	Heading Datafield              the heading bug, below the airspeed
//	                               indicator; the sync is the heading
//	                               (PG p. 46)
//
// Other parts of the page do nothing on a touch: the menu opens with a
// swipe up or a push and hold of the Small knob.

// pad grows a field's rectangle so a finger finds it.
func pad(r image.Rectangle) image.Rectangle { return r.Inset(-8) }

// adiField returns the knob function of the 'ADI' page's field at pt, or
// "" when pt is on none.
func adiField(st state, pt image.Point) string {
	if st.unusual() {
		return "" // the fields are removed at extreme attitudes (PG p. 65)
	}
	l := layoutFor(st.in)
	switch {
	case pt.In(pad(l.baro)):
		if !st.airOK || st.gsl() {
			return "" // the setting is disabled on GSL altitude (PG p. 44)
		}
		return knobBaro
	case st.apOK && pt.In(pad(l.selAlt)):
		return knobAlt
	case st.apOK && pt.In(pad(l.spdRef)):
		return knobIAS
	case st.in.heading && pt.In(pad(l.hdgField)):
		return knobHdg
	}
	return ""
}

func indexOf(list []string, s string) int {
	for i, v := range list {
		if v == s {
			return i
		}
	}
	return -1
}

// miscChoices are the misc field's settings (PG p. 270); "" is off.
var miscChoices = []string{"TAS", "GS", "OAT", ""}

// miscItems are the Misc. Field page: a touch or a push picks one and
// goes back.
func miscItems() []item {
	var items []item
	for _, m := range miscChoices {
		label := m
		if m == "" {
			label = "Off"
		}
		items = append(items, item{label: label,
			value: func(st state) string {
				if st.misc == m {
					return "On"
				}
				return ""
			},
			act: func(p *Panel, _ state) {
				p.edit(func(s *settings) { s.misc = m })
				p.back()
			}})
	}
	return items
}

// stdBaro sets STD BARO, remembering the setting to go back to.
func (p *Panel) stdBaro(st state) {
	if st.std && isStd(st.baroMB) {
		return
	}
	p.mu.Lock()
	p.set.prevBaro, p.set.std = st.baroMB, true
	p.mu.Unlock()
	p.setBaro(st, 1013.25)
}
