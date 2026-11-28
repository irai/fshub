package gtn625

import (
	"image"

	"github.com/irai/fshub/panels/face"
)

func init() {
	face.Register(Type, func() face.Face { return Face(false) })
}

// Face is the GTN 625/635 bezel for a window or a Pi's screen, laid out as
// the browser page (index.html, 1000 x 400 units): HOME and Direct-To keys
// on the right, the dual concentric knob below them, the volume knob and
// photo sensor on the left. com is the GTN 635: its volume knob turns and
// pushes (squelch; hold 2 s: 121.50, PG 3.3.4) and the knob push held 0.5
// s is the COM flip-flop. On the GTN 625 the volume knob does nothing.
func Face(com bool) face.Face {
	f := face.Face{
		W: 1000, H: 400, Radius: 24,
		Screen: image.Rect(150, 45, 840, 351),
		Frame:  image.Rect(140, 35, 850, 361),
		Keys: []face.Key{
			{R: image.Rect(880, 44, 970, 90), Label: "HOME", Name: "HOME", HoldMs: 1000},
			{R: image.Rect(880, 118, 970, 164), Icon: face.IconDirect, Name: "DIRECT"},
		},
		Knobs: []face.Knob{
			// sized as on the trainer: about the key column's width
			{C: image.Pt(925, 310), R: 42, Inner: 25, Push: 10, Outer: "Large", InnerName: "Small", PushName: "PUSH"},
		},
		Deco: []face.Deco{
			{R: image.Rect(63, 333, 77, 347), Circle: true, Fill: face.RGB(0x26, 0x27, 0x2a), Line: face.RGB(0x55, 0x55, 0x55)},
		},
		Keyboard: map[string]face.Action{
			"Right": {Knob: "Small", N: 1}, "Left": {Knob: "Small", N: -1},
			"Down": {Knob: "Large", N: 1}, "Up": {Knob: "Large", N: -1},
			"Enter": {Key: "PUSH"}, "H": {Key: "HOME"}, "D": {Key: "DIRECT"},
		},
	}
	if !com {
		f.Knobs = append(f.Knobs, face.Knob{C: image.Pt(70, 72), R: 24, Inner: 15}) // not modelled
		return f
	}
	f.Knobs[0].PushHoldMs = 500
	f.Knobs = append(f.Knobs, face.Knob{C: image.Pt(70, 72), R: 24, Push: 9, Outer: "Volume", PushName: "VOL", PushHoldMs: 2000, WheelUp: 1})
	f.Keyboard["F"] = face.Action{Key: "PUSH", Hold: true}
	f.Keyboard["Plus"] = face.Action{Knob: "Volume", N: 1}
	f.Keyboard["Minus"] = face.Action{Knob: "Volume", N: -1}
	return f
}
