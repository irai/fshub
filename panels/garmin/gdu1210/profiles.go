package gdu1210

import "github.com/irai/fshub/panels/garmin/efis"

// The real unit takes its airspeed markings and engine gauge ranges from
// the installation (PG 3-29, PG section 9). Here the airspeed markings come
// from the shared flight instrument profiles (efis.ProfileFor, by the
// simulator's aircraft title) and the engine gauges from the table below,
// by that profile's name, with the trainer-like high-performance single as
// the fallback. The numbers are the usual published limits for each type,
// rounded; they are for the display only.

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

var twoTanks = []tank{{"LEFT", tankLeftMain}, {"RIGHT", tankRightMain}}

// engines are the engine sides of the profiles, by efis.Profile name.
var engines = map[string]profile{
	"C172": {
		rpmRange: gauge{min: 0, max: 2800, ticks: 500, bands: []band{{1000, 2700, green}, {2700, 2750, red}}},
		ffRange:  gauge{min: 0, max: 20, ticks: 5},
		egt:      gauge{min: 1100, max: 1650, ticks: 50},
		oilPSI:   gauge{min: 0, max: 115, bands: []band{{20, 22, red}, {22, 50, yellow}, {50, 90, green}, {90, 115, yellow}, {115, 117, red}}},
		oilF:     gauge{min: 75, max: 250, bands: []band{{75, 100, white}, {100, 245, green}, {245, 248, red}}},
		fuelPSI:  gauge{min: 0, max: 10, bands: []band{{0.5, 0.6, red}, {0.6, 2, yellow}, {2, 6, green}, {6, 8, yellow}, {8, 8.1, red}}},
		tanks:    twoTanks, tankGal: 28},
	"SR22": {hasMAP: true,
		mapRange: gauge{min: 10, max: 30, ticks: 5, bands: []band{{13, 29.5, green}, {29.5, 30, red}}},
		rpmRange: gauge{min: 0, max: 2800, ticks: 500, bands: []band{{500, 2700, green}, {2700, 2750, red}}},
		ffRange:  gauge{min: 0, max: 30, ticks: 5},
		egt:      gauge{min: 1100, max: 1650, ticks: 50},
		oilPSI:   gauge{min: 0, max: 100, bands: []band{{10, 12, red}, {12, 30, yellow}, {30, 60, green}, {60, 100, yellow}, {100, 102, red}}},
		oilF:     gauge{min: 75, max: 250, bands: []band{{75, 100, white}, {100, 240, green}, {240, 243, red}}},
		fuelPSI:  gauge{min: 0, max: 40, bands: []band{{3, 4, red}, {4, 12, yellow}, {12, 34, green}, {34, 35, red}}},
		tanks:    twoTanks, tankGal: 46},
	"PA-28": {
		rpmRange: gauge{min: 0, max: 2800, ticks: 500, bands: []band{{500, 2700, green}, {2700, 2750, red}}},
		ffRange:  gauge{min: 0, max: 20, ticks: 5},
		egt:      gauge{min: 1100, max: 1650, ticks: 50},
		oilPSI:   gauge{min: 0, max: 115, bands: []band{{25, 27, red}, {25, 60, yellow}, {60, 90, green}, {90, 100, yellow}, {100, 102, red}}},
		oilF:     gauge{min: 75, max: 250, bands: []band{{75, 100, white}, {100, 245, green}, {245, 248, red}}},
		fuelPSI:  gauge{min: 0, max: 10, bands: []band{{0.5, 0.6, red}, {0.6, 2, yellow}, {2, 6, green}, {6, 8, yellow}, {8, 8.1, red}}},
		tanks:    twoTanks, tankGal: 24},
	"DA40": {
		rpmRange: gauge{min: 0, max: 2800, ticks: 500, bands: []band{{500, 2400, green}, {2400, 2450, red}}},
		ffRange:  gauge{min: 0, max: 20, ticks: 5},
		egt:      gauge{min: 1100, max: 1650, ticks: 50},
		oilPSI:   gauge{min: 0, max: 115, bands: []band{{25, 27, red}, {25, 55, yellow}, {55, 95, green}, {95, 115, yellow}, {115, 117, red}}},
		oilF:     gauge{min: 75, max: 250, bands: []band{{75, 100, white}, {100, 245, green}, {245, 248, red}}},
		fuelPSI:  gauge{min: 0, max: 40, bands: []band{{3, 4, red}, {4, 12, yellow}, {12, 34, green}, {34, 35, red}}},
		tanks:    twoTanks, tankGal: 20},
	"G36": {hasMAP: true,
		mapRange: defaultEngine.mapRange, rpmRange: defaultEngine.rpmRange, ffRange: defaultEngine.ffRange,
		egt: defaultEngine.egt, oilPSI: defaultEngine.oilPSI, oilF: defaultEngine.oilF, fuelPSI: defaultEngine.fuelPSI,
		tanks: twoTanks, tankGal: 37},
}

// defaultProfile is the fallback profile.
var defaultProfile = profileFor("")

// profileFor picks the profile for an aircraft title.
func profileFor(title string) profile {
	fp := efis.ProfileFor(title)
	p, ok := engines[fp.Name]
	if !ok {
		p = defaultEngine
	}
	p.Profile = fp
	return p
}
