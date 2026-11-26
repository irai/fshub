package gdu1210

import "strings"

// The real unit takes its airspeed markings and engine gauge ranges from
// the installation (PG 3-29, PG section 9). Here they come from a small
// table picked by the simulator's aircraft title, with the trainer-like
// high-performance single as the fallback. The numbers are the usual
// published limits for each type, rounded; they are for the display only.

// tank names a fuel tank bar and the AIRFRAME field it shows.
type tank struct {
	label string
	which int // tankLeftMain...
}

// Fuel tanks, as AIRFRAME fields.
const (
	tankLeftMain = iota
	tankRightMain
	tankLeftAux
	tankRightAux
	tankCenter
)

// profileMatch maps aircraft title fragments (lower case) to a profile.
type profileMatch struct {
	keys []string
	p    profile
}

var twoTanks = []tank{{"LEFT", tankLeftMain}, {"RIGHT", tankRightMain}}

var profiles = []profileMatch{
	{[]string{"172", "skyhawk"}, profile{name: "C172",
		vso: 40, vs1: 48, vfe: 85, vno: 129, vne: 163, vx: 62, vy: 74, vr: 55, glide: 68,
		vsiRange: 2000,
		rpmRange: gauge{min: 0, max: 2800, ticks: 500, bands: []band{{1000, 2700, green}, {2700, 2750, red}}},
		ffRange:  gauge{min: 0, max: 20, ticks: 5},
		egt:      gauge{min: 1100, max: 1650, ticks: 50},
		oilPSI:   gauge{min: 0, max: 115, bands: []band{{20, 22, red}, {22, 50, yellow}, {50, 90, green}, {90, 115, yellow}, {115, 117, red}}},
		oilF:     gauge{min: 75, max: 250, bands: []band{{75, 100, white}, {100, 245, green}, {245, 248, red}}},
		fuelPSI:  gauge{min: 0, max: 10, bands: []band{{0.5, 0.6, red}, {0.6, 2, yellow}, {2, 6, green}, {6, 8, yellow}, {8, 8.1, red}}},
		tanks:    twoTanks, tankGal: 28}},
	{[]string{"sr22", "sr-22", "cirrus"}, profile{name: "SR22", hasMAP: true,
		vso: 59, vs1: 70, vfe: 119, vno: 176, vne: 205, vx: 82, vy: 101, vr: 70, glide: 88,
		vsiRange: 2000,
		mapRange: gauge{min: 10, max: 30, ticks: 5, bands: []band{{13, 29.5, green}, {29.5, 30, red}}},
		rpmRange: gauge{min: 0, max: 2800, ticks: 500, bands: []band{{500, 2700, green}, {2700, 2750, red}}},
		ffRange:  gauge{min: 0, max: 30, ticks: 5},
		egt:      gauge{min: 1100, max: 1650, ticks: 50},
		oilPSI:   gauge{min: 0, max: 100, bands: []band{{10, 12, red}, {12, 30, yellow}, {30, 60, green}, {60, 100, yellow}, {100, 102, red}}},
		oilF:     gauge{min: 75, max: 250, bands: []band{{75, 100, white}, {100, 240, green}, {240, 243, red}}},
		fuelPSI:  gauge{min: 0, max: 40, bands: []band{{3, 4, red}, {4, 12, yellow}, {12, 34, green}, {34, 35, red}}},
		tanks:    twoTanks, tankGal: 46}},
	{[]string{"pa-28", "pa28", "archer", "warrior", "cherokee"}, profile{name: "PA-28",
		vso: 45, vs1: 50, vfe: 102, vno: 125, vne: 154, vx: 64, vy: 76, vr: 55, glide: 76,
		vsiRange: 2000,
		rpmRange: gauge{min: 0, max: 2800, ticks: 500, bands: []band{{500, 2700, green}, {2700, 2750, red}}},
		ffRange:  gauge{min: 0, max: 20, ticks: 5},
		egt:      gauge{min: 1100, max: 1650, ticks: 50},
		oilPSI:   gauge{min: 0, max: 115, bands: []band{{25, 27, red}, {25, 60, yellow}, {60, 90, green}, {90, 100, yellow}, {100, 102, red}}},
		oilF:     gauge{min: 75, max: 250, bands: []band{{75, 100, white}, {100, 245, green}, {245, 248, red}}},
		fuelPSI:  gauge{min: 0, max: 10, bands: []band{{0.5, 0.6, red}, {0.6, 2, yellow}, {2, 6, green}, {6, 8, yellow}, {8, 8.1, red}}},
		tanks:    twoTanks, tankGal: 24}},
	{[]string{"da40", "da 40", "da-40"}, profile{name: "DA40",
		vso: 49, vs1: 52, vfe: 108, vno: 129, vne: 178, vx: 66, vy: 66, vr: 59, glide: 73,
		vsiRange: 2000,
		rpmRange: gauge{min: 0, max: 2800, ticks: 500, bands: []band{{500, 2400, green}, {2400, 2450, red}}},
		ffRange:  gauge{min: 0, max: 20, ticks: 5},
		egt:      gauge{min: 1100, max: 1650, ticks: 50},
		oilPSI:   gauge{min: 0, max: 115, bands: []band{{25, 27, red}, {25, 55, yellow}, {55, 95, green}, {95, 115, yellow}, {115, 117, red}}},
		oilF:     gauge{min: 75, max: 250, bands: []band{{75, 100, white}, {100, 245, green}, {245, 248, red}}},
		fuelPSI:  gauge{min: 0, max: 40, bands: []band{{3, 4, red}, {4, 12, yellow}, {12, 34, green}, {34, 35, red}}},
		tanks:    twoTanks, tankGal: 20}},
	{[]string{"bonanza", "g36", "b36"}, profile{name: "G36", hasMAP: true,
		vso: 59, vs1: 70, vfe: 123, vno: 165, vne: 203, vx: 84, vy: 100, vr: 72, glide: 110,
		vsiRange: 2000,
		mapRange: defaultProfile.mapRange, rpmRange: defaultProfile.rpmRange, ffRange: defaultProfile.ffRange,
		egt: defaultProfile.egt, oilPSI: defaultProfile.oilPSI, oilF: defaultProfile.oilF, fuelPSI: defaultProfile.fuelPSI,
		tanks: twoTanks, tankGal: 37}},
}

// profileFor picks the profile for an aircraft title.
func profileFor(title string) profile {
	t := strings.ToLower(title)
	for _, m := range profiles {
		for _, k := range m.keys {
			if strings.Contains(t, k) {
				return m.p
			}
		}
	}
	return defaultProfile
}
