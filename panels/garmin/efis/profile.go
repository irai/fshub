package efis

import "strings"

// Profile holds the installation settings a real instrument gets from its
// configuration for the flight instruments: the airspeed markings, the
// reference speeds and the VSI range (TXi PG 3-29, 3-32, 3-47; GI 275D PG
// 2-11 to 2-14). ProfileFor picks one by the simulator's aircraft title,
// with a high-performance single as the fallback. The numbers are the
// usual published limits for each type, rounded; they are for the display
// only. Engine gauge ranges stay with the display that draws them.
type Profile struct {
	Name                    string
	VSO, VS1, VFE, VNO, VNE float64 // knots
	VX, VY, VR, Glide       float64 // reference speed bugs, knots
	VSIRange                float64 // fpm, ±
}

// DefaultProfile is the fallback: a high-performance single, like the TXi
// trainer's aircraft.
var DefaultProfile = Profile{Name: "default",
	VSO: 55, VS1: 62, VFE: 123, VNO: 165, VNE: 203, VX: 84, VY: 100, VR: 70, Glide: 110,
	VSIRange: 2000}

// profiles maps aircraft title fragments (lower case) to a profile.
var profiles = []struct {
	keys []string
	p    Profile
}{
	{[]string{"172", "skyhawk"}, Profile{Name: "C172",
		VSO: 40, VS1: 48, VFE: 85, VNO: 129, VNE: 163, VX: 62, VY: 74, VR: 55, Glide: 68, VSIRange: 2000}},
	{[]string{"sr22", "sr-22", "cirrus"}, Profile{Name: "SR22",
		VSO: 59, VS1: 70, VFE: 119, VNO: 176, VNE: 205, VX: 82, VY: 101, VR: 70, Glide: 88, VSIRange: 2000}},
	{[]string{"pa-28", "pa28", "archer", "warrior", "cherokee"}, Profile{Name: "PA-28",
		VSO: 45, VS1: 50, VFE: 102, VNO: 125, VNE: 154, VX: 64, VY: 76, VR: 55, Glide: 76, VSIRange: 2000}},
	{[]string{"da40", "da 40", "da-40"}, Profile{Name: "DA40",
		VSO: 49, VS1: 52, VFE: 108, VNO: 129, VNE: 178, VX: 66, VY: 66, VR: 59, Glide: 73, VSIRange: 2000}},
	{[]string{"bonanza", "g36", "b36"}, Profile{Name: "G36",
		VSO: 59, VS1: 70, VFE: 123, VNO: 165, VNE: 203, VX: 84, VY: 100, VR: 72, Glide: 110, VSIRange: 2000}},
}

// ProfileFor picks the profile for an aircraft title.
func ProfileFor(title string) Profile {
	t := strings.ToLower(title)
	for _, m := range profiles {
		for _, k := range m.keys {
			if strings.Contains(t, k) {
				return m.p
			}
		}
	}
	return DefaultProfile
}
