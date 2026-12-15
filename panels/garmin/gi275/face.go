package gi275

import (
	"image"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/face"
)

func init() {
	face.Register(Type, Face)
	face.Register(TypePFD, Face) // the same unit in another configuration
}

// Face is the GI 275 bezel for a window, a Pi's screen or the browser,
// 600 x 640 units: the round screen in a square
// bezel, with the dual concentric knob in the lower left corner (PG 1-2).
// The push held for 0.7 s opens or closes the menu.
func Face() face.Face {
	return face.Face{
		W: 600, H: 640, Radius: 40,
		BodyTop: face.RGB(0x2a, 0x2b, 0x2e), BodyBottom: face.RGB(0x18, 0x19, 0x1b),
		Screen: image.Rect(60, 40, 540, 520),
		Frame:  image.Rect(56, 36, 544, 524),
		Knobs: []face.Knob{
			{C: image.Pt(78, 572), R: 46, Inner: 28, Push: 11, Outer: "LARGE", InnerName: "SMALL",
				PushName: "PUSH", PushHoldMs: 700, WheelUp: 1, Repeat: true},
		},
		Text: []face.Text{
			{X: 300, Y: 560, S: "GI 275", Size: gfx.BoldIdent, Col: face.RGB(0xcc, 0xcc, 0xcc)},
		},
		Keyboard: map[string]face.Action{
			"Up": {Knob: "SMALL", N: 1}, "Right": {Knob: "SMALL", N: 1},
			"Down": {Knob: "SMALL", N: -1}, "Left": {Knob: "SMALL", N: -1},
			"PageUp": {Knob: "LARGE", N: -1}, "PageDown": {Knob: "LARGE", N: 1},
			"Enter": {Key: "PUSH"}, "M": {Key: "PUSH", Hold: true}, "Escape": {Key: "BACK"},
		},
	}
}
