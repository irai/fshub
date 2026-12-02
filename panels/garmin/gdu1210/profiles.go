package gdu1210

import "github.com/irai/fshub/panels/garmin/efis"

// The real unit takes its airspeed markings and engine gauge ranges from
// the installation (PG 3-29, PG section 9). Here both come from the shared
// profiles (efis.ProfileFor by the simulator's aircraft title, then
// efis.EngineFor by that profile's name), with the trainer-like
// high-performance single as the fallback.

// defaultProfile is the fallback profile.
var defaultProfile = profileFor("")

// profileFor picks the profile for an aircraft title.
func profileFor(title string) profile {
	fp := efis.ProfileFor(title)
	return profile{Profile: fp, EngineProfile: efis.EngineFor(fp.Name)}
}
