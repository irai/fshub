package gns530

import (
	"encoding/json"
	"image"
	"log/slog"
	"strings"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/face"
)

func init() {
	face.Register(Type, Face)
}

// layout is static/layout.json, written by cmd/gns/bezelgen: the browser
// bezel's size, the screen and every control.
type layout struct {
	W, H     int
	Screen   [4]int // x, y, w, h
	Controls []struct {
		ID, Img     string
		X, Y, W, H  int
		Key, Wheel  string
		Knob, Title string
	}
}

// keyLooks gives a key its label and icon; other keys show their name.
var keyLooks = map[string]face.Key{
	"COMFLIP":  {Label: "COM", Icon: face.IconFlip},
	"VLOCFLIP": {Label: "VLOC", Icon: face.IconFlip},
	"RNGUP":    {Label: "RNG", Icon: face.IconUp},
	"RNGDOWN":  {Icon: face.IconDown},
	"DIRECT":   {Icon: face.IconDirect},
}

// Face is the GNS 530 bezel for a window or a Pi's screen. Positions come
// from the browser bezel's layout.json, so the two cannot drift apart:
// every key (each has a long press after 1 s, as on the browser page), the
// two dual concentric knobs with their pushes, the power knob, and the
// lettering bezelgen draws.
func Face() face.Face {
	var L layout
	b, err := staticFS.ReadFile("static/layout.json")
	if err == nil {
		err = json.Unmarshal(b, &L)
	}
	if err != nil || L.W == 0 {
		slog.Error("gns530: bezel layout", "error", err)
		return face.Face{W: 400, H: 300, Screen: image.Rect(40, 33, 360, 267)}
	}
	sx, sy, sw, sh := L.Screen[0], L.Screen[1], L.Screen[2], L.Screen[3]
	f := face.Face{
		W: L.W, H: L.H, Radius: 18,
		BodyTop: face.RGB(0x3b, 0x3e, 0x43), BodyBottom: face.RGB(0x1f, 0x21, 0x24),
		Screen: image.Rect(sx, sy, sx+sw, sy+sh),
		Frame:  image.Rect(sx-10, sy-10, sx+sw+10, sy+sh+10),
		Keyboard: map[string]face.Action{
			"Right": {Knob: "RightInner", N: 1}, "Left": {Knob: "RightInner", N: -1},
			"Down": {Knob: "RightOuter", N: 1}, "Up": {Knob: "RightOuter", N: -1},
			"Enter": {Key: "ENT"}, "Escape": {Key: "CLR"}, "D": {Key: "DIRECT"}, "F": {Key: "FPL"},
			"M": {Key: "MENU"}, "C": {Key: "RIGHTPUSH"}, "O": {Key: "OBS"},
		},
	}
	pushes := map[string]string{} // knob side -> push key
	for _, c := range L.Controls {
		if strings.HasSuffix(c.ID, "-push") && c.Key != "" {
			pushes[strings.TrimSuffix(c.ID, "-push")] = c.Key
		}
	}
	for _, c := range L.Controls {
		r := image.Rect(c.X, c.Y, c.X+c.W, c.Y+c.H)
		ctr := image.Pt(c.X+c.W/2, c.Y+c.H/2)
		switch {
		case c.Wheel != "": // a dual concentric knob
			f.Knobs = append(f.Knobs, face.Knob{
				C: ctr, R: c.W/2 - 6, Inner: c.W * 55 / 200, Push: 16,
				Outer: c.Wheel + "Outer", InnerName: c.Wheel + "Inner",
				PushName: pushes[c.Wheel], PushHoldMs: 1000,
			})
		case c.ID == "pwr": // not modelled
			f.Knobs = append(f.Knobs, face.Knob{C: ctr, R: c.W/2 - 2})
		case c.Key != "" && c.Img != "":
			k := keyLooks[c.Key]
			if k.Label == "" && k.Icon == face.IconNone {
				k.Label = c.Key
			}
			k.R, k.Name, k.HoldMs, k.Size = r, c.Key, 1000, gfx.BoldLabel
			f.Keys = append(f.Keys, k)
		}
	}
	// lettering, as bezelgen draws it (y is the top of the text)
	label := face.RGB(0xc9, 0xcc, 0xd1)
	f.Text = []face.Text{
		{X: sx, Y: 17, S: "NAV / COM / GPS", Align: -1, Col: label},
		{X: sx + sw, Y: 17, S: "530-STYLE TRAINER", Align: 1, Col: face.RGB(0x9d, 0xa1, 0xa8)},
		{X: 60, Y: 440, S: "COM/VLOC", Col: label},
		{X: L.W - 60, Y: 440, S: "GPS", Col: label},
		{X: 60, Y: 26, S: "PWR", Col: face.RGB(0x7f, 0xc7, 0x9a)},
	}
	for _, p := range [][2]int{{18, 18}, {L.W - 18, 18}, {18, L.H - 18}, {L.W - 18, L.H - 18}} {
		f.Deco = append(f.Deco, face.Deco{R: image.Rect(p[0]-5, p[1]-5, p[0]+5, p[1]+5), Circle: true,
			Fill: face.RGB(0x1a, 0x1b, 0x1e), Line: face.RGB(0x55, 0x59, 0x5f)})
	}
	return f
}
