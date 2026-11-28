package gdu1210

import (
	"image"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/face"
)

func init() {
	face.Register(Type, Face)
}

// Face is the GDU 1210 bezel for a window or a Pi's screen, laid out as the
// browser page (index.html, whose CSS percentages are 1400 x 1110 units
// here): the screen with the PFD knob below its left corner and the MFD
// knob below its right one. The knobs' size and place follow the trainer:
// about 7% of the screen's width across, in the bezel's bottom corners
// under the screen's edges. A click held on a ring repeats, as on the
// browser page, and the wheel turns the ring under the pointer.
func Face() face.Face {
	return face.Face{
		W: 1400, H: 1110, Radius: 18,
		BodyTop: face.RGB(0x2a, 0x2b, 0x2e), BodyBottom: face.RGB(0x18, 0x19, 0x1b),
		Screen: image.Rect(60, 64, 1340, 864),
		Frame:  image.Rect(56, 60, 1344, 868),
		Knobs: []face.Knob{
			{C: image.Pt(70, 1000), R: 44, Inner: 26, Push: 10, Outer: "PFD_OUTER", InnerName: "PFD",
				PushName: "PFD_PUSH", WheelUp: 1, Repeat: true, Label: "PFD"},
			{C: image.Pt(1330, 1000), R: 44, Inner: 26, Push: 10, Outer: "MFD_OUTER", InnerName: "RANGE",
				PushName: "MFD_PUSH", WheelUp: 1, Repeat: true, Label: "MFD"},
		},
		Text: []face.Text{
			{X: 700, Y: 20, S: "GDU 1210", Size: gfx.BoldIdent, Col: face.RGB(0xcc, 0xcc, 0xcc)},
		},
		Keyboard: map[string]face.Action{
			"Up": {Knob: "PFD", N: 1}, "Right": {Knob: "PFD", N: 1},
			"Down": {Knob: "PFD", N: -1}, "Left": {Knob: "PFD", N: -1},
			"PageUp": {Knob: "RANGE", N: -1}, "PageDown": {Knob: "RANGE", N: 1},
			"Enter": {Key: "PFD_PUSH"}, "C": {Key: "CDI"},
		},
	}
}
