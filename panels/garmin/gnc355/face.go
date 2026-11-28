package gnc355

import (
	"image"

	"github.com/irai/fshub/panels/face"
)

func init() {
	face.Register(Type, Face)
}

// Face is the GNC 355 bezel for a window or a Pi's screen, laid out as the
// browser page (index.html, 1000 x 320 units): the Home key and the dual
// concentric knob right of the screen, with the photo sensor and the card
// slot. The knob push held 0.5 s is the COM flip-flop.
func Face() face.Face {
	return face.Face{
		W: 1000, H: 320, Radius: 16,
		BodyTop: face.RGB(0x3a, 0x3c, 0x40), BodyBottom: face.RGB(0x18, 0x19, 0x1b),
		Screen: image.Rect(40, 30, 820, 284),
		Frame:  image.Rect(30, 20, 830, 294),
		Keys: []face.Key{
			{R: image.Rect(862, 84, 934, 146), Icon: face.IconHome, Name: "HOME"},
		},
		Knobs: []face.Knob{
			// sized as the GTN's: about the Home key's width, under it
			{C: image.Pt(898, 240), R: 43, Inner: 26, Push: 10, Outer: "Large", InnerName: "Small", PushName: "PUSH", PushHoldMs: 500},
		},
		Deco: []face.Deco{
			{R: image.Rect(863, 33, 877, 47), Circle: true, Fill: face.RGB(0x26, 0x27, 0x2a), Line: face.RGB(0x55, 0x55, 0x55)},
			{R: image.Rect(955, 30, 969, 180), Fill: face.RGB(0x11, 0x11, 0x11), Line: face.RGB(0x33, 0x33, 0x33)},
		},
		Keyboard: map[string]face.Action{
			"Right": {Knob: "Small", N: 1}, "Left": {Knob: "Small", N: -1},
			"Down": {Knob: "Large", N: 1}, "Up": {Knob: "Large", N: -1},
			"Enter": {Key: "PUSH"}, "F": {Key: "PUSH", Hold: true}, "H": {Key: "HOME"},
		},
	}
}
