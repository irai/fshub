package gtn635

import (
	"github.com/irai/fshub/panels/face"
	"github.com/irai/fshub/panels/garmin/gtn625"
)

// The GTN 635 has the GTN 625's bezel with a working volume knob and the
// knob push held for the COM flip-flop (gtn625.Face).
func init() {
	face.Register(Type, func() face.Face { return gtn625.Face(true) })
}
