// Package all imports every panel type so it registers itself. The app
// imports this; adding a panel type adds one line here.
package all

import (
	_ "github.com/irai/fshub/panels/adapters/efbout"
	_ "github.com/irai/fshub/panels/adapters/fixgw"
	_ "github.com/irai/fshub/panels/adapters/mobiflight"
	_ "github.com/irai/fshub/panels/adapters/realsimgear"
	_ "github.com/irai/fshub/panels/adapters/usbcontrol"
	_ "github.com/irai/fshub/panels/adapters/xplaneudp"
	_ "github.com/irai/fshub/panels/cockpit"
	_ "github.com/irai/fshub/panels/csvpanel"
	_ "github.com/irai/fshub/panels/flightctl"
	_ "github.com/irai/fshub/panels/garmin/g1000"
	_ "github.com/irai/fshub/panels/garmin/g5"
	_ "github.com/irai/fshub/panels/garmin/gdu1210"
	_ "github.com/irai/fshub/panels/garmin/gfc600"
	_ "github.com/irai/fshub/panels/garmin/gi275"
	_ "github.com/irai/fshub/panels/garmin/gma340"
	_ "github.com/irai/fshub/panels/garmin/gnc355"
	_ "github.com/irai/fshub/panels/garmin/gns530"
	_ "github.com/irai/fshub/panels/garmin/gtn625"
	_ "github.com/irai/fshub/panels/garmin/gtn635"
	_ "github.com/irai/fshub/panels/instructor"
	_ "github.com/irai/fshub/panels/navdata"
	_ "github.com/irai/fshub/panels/sim"
	_ "github.com/irai/fshub/panels/stec/system50"
)
