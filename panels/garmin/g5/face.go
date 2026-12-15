package g5

import (
	"image"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/face"
)

func init() {
	face.Register(Type, Face)
	face.Register(TypeHSI, Face) // the same unit set up as an HSI
}

// Face is the G5 bezel for a window, a Pi's screen or the browser, 342 x
// 360 units (100 to the inch, the unit's 3.42 x 3.60 in face, IM 1.7.1): the 3.5 in
// portrait screen with the power button in the upper left corner and the
// selection knob in the lower right (PG 1.2, Table 1-1). The power button
// held for 5 s turns the unit off; the knob's push held syncs a bug.
func Face() face.Face {
	return face.Face{
		W: 342, H: 360, Radius: 22,
		BodyTop: face.RGB(0x26, 0x27, 0x2a), BodyBottom: face.RGB(0x16, 0x17, 0x19),
		Screen: image.Rect(65, 28, 275, 308),
		Frame:  image.Rect(61, 25, 277, 311),
		Keys: []face.Key{
			{R: image.Rect(12, 14, 52, 44), Label: "PWR", Size: gfx.BoldTiny, Name: "POWER", HoldMs: 5000},
		},
		Knobs: []face.Knob{
			{C: image.Pt(304, 326), R: 28, Push: 12, Outer: "KNOB", PushName: "PUSH",
				PushHoldMs: 800, WheelUp: 1, Repeat: true},
		},
		Deco: []face.Deco{
			// the light sensor, upper right
			{R: image.Rect(296, 18, 306, 28), Circle: true, Fill: face.RGB(0x08, 0x08, 0x0a), Line: face.RGB(0x3a, 0x3b, 0x3e)},
		},
		Text: []face.Text{
			{X: 32, Y: 330, S: "G5", Size: gfx.BoldIdent, Col: face.RGB(0xcc, 0xcc, 0xcc)},
		},
		Keyboard: map[string]face.Action{
			"Up": {Knob: "KNOB", N: 1}, "Right": {Knob: "KNOB", N: 1},
			"Down": {Knob: "KNOB", N: -1}, "Left": {Knob: "KNOB", N: -1},
			"Enter": {Key: "PUSH"}, "H": {Key: "PUSH", Hold: true},
			"P": {Key: "POWER"},
		},
	}
}
