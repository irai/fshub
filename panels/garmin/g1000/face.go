package g1000

import (
	"image"
	"strconv"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/face"
)

func init() {
	face.Register(TypePFD, Face)
	face.Register(TypeMFD, Face)
}

// Face is the GDU 1040 bezel (PG 1.3, PFD/MFD Controls), the same on the
// PFD and the MFD: 1484 x 908 units with the 1024 x 768 screen in the
// middle. Left of the screen, top to bottom: NAV VOL/ID, the NAV transfer
// key, the dual NAV knob, the HDG knob, the GFC 700 keys and the dual ALT
// knob. Right of it: COM VOL/SQ, the COM transfer key, the dual COM knob,
// the CRS/BARO knob, the joystick (RANGE), Direct-To, MENU, FPL, PROC,
// CLR and ENT, and the dual FMS knob. The twelve softkeys run under the
// screen, each under its label.
func Face() face.Face {
	grey := face.RGB(0xd0, 0xd0, 0xd0)
	f := face.Face{
		W: 1484, H: 908, Radius: 22,
		BodyTop: face.RGB(0x34, 0x36, 0x3a), BodyBottom: face.RGB(0x1c, 0x1d, 0x20),
		Screen: image.Rect(230, 40, 230+W, 40+H),
		Frame:  image.Rect(224, 34, 236+W, 46+H),
		Knobs: []face.Knob{
			{C: image.Pt(115, 84), R: 26, Push: 12, Outer: "NAV_VOL", PushName: "NAV_ID", Label: "VOL/ID"},
			{C: image.Pt(115, 220), R: 42, Inner: 26, Push: 10, Outer: "NAV_OUTER", InnerName: "NAV_INNER", PushName: "NAV_PUSH", WheelUp: 1, Label: "NAV"},
			{C: image.Pt(115, 322), R: 32, Push: 12, Outer: "HDG", PushName: "HDG_PUSH", WheelUp: 1, Repeat: true, Label: "HDG"},
			{C: image.Pt(115, 760), R: 42, Inner: 26, Outer: "ALT_OUTER", InnerName: "ALT_INNER", WheelUp: 1, Repeat: true, Label: "ALT"},

			{C: image.Pt(1369, 84), R: 26, Push: 12, Outer: "COM_VOL", PushName: "COM_SQ", Label: "VOL/SQ"},
			{C: image.Pt(1369, 220), R: 42, Inner: 26, Push: 10, Outer: "COM_OUTER", InnerName: "COM_INNER", PushName: "COM_PUSH", WheelUp: 1, Label: "COM"},
			{C: image.Pt(1369, 322), R: 38, Inner: 22, Push: 9, Outer: "BARO", InnerName: "CRS", PushName: "CRS_PUSH", WheelUp: 1, Repeat: true, Label: "CRS/BARO"},
			{C: image.Pt(1369, 420), R: 24, Push: 10, Outer: "RANGE", PushName: "RANGE_PUSH", WheelUp: -1, Label: "RANGE"},
			{C: image.Pt(1369, 760), R: 46, Inner: 28, Push: 11, Outer: "FMS_OUTER", InnerName: "FMS_INNER", PushName: "FMS_PUSH", WheelUp: 1, Label: "FMS"},
		},
		Keys: []face.Key{
			{R: image.Rect(85, 128, 145, 160), Label: "<->", Name: "NAV_FF"},
			{R: image.Rect(1339, 128, 1399, 160), Label: "<->", Name: "COM_FF", HoldMs: 2000},
			{R: image.Rect(1296, 486, 1362, 520), Label: "D->", Name: "DCT"},
			{R: image.Rect(1376, 486, 1442, 520), Label: "MENU", Name: "MENU"},
			{R: image.Rect(1296, 534, 1362, 568), Label: "FPL", Name: "FPL"},
			{R: image.Rect(1376, 534, 1442, 568), Label: "PROC", Name: "PROC"},
			{R: image.Rect(1296, 582, 1362, 616), Label: "CLR", Name: "CLR", HoldMs: 1000},
			{R: image.Rect(1376, 582, 1442, 616), Label: "ENT", Name: "ENT"},
		},
		Text: []face.Text{
			{X: 742, Y: 10, S: "G1000", Size: gfx.BoldIdent, Col: grey},
		},
		Keyboard: map[string]face.Action{
			"Up": {Knob: "FMS_INNER", N: 1}, "Down": {Knob: "FMS_INNER", N: -1},
			"Right": {Knob: "FMS_OUTER", N: 1}, "Left": {Knob: "FMS_OUTER", N: -1},
			"PageUp": {Knob: "RANGE", N: -1}, "PageDown": {Knob: "RANGE", N: 1},
			"Enter": {Key: "ENT"}, "C": {Key: "CLR"}, "D": {Key: "DCT"}, "F": {Key: "FPL"},
			"P": {Key: "PROC"}, "M": {Key: "MENU"}, "Space": {Key: "FMS_PUSH"},
		},
	}
	// the GFC 700 keys in two columns (PG 7.1)
	ap := [][2]string{{"AP", "FD"}, {"HDG", "ALT"}, {"NAV", "VNV"}, {"APR", "BC"}, {"VS", "FLC"}, {"UP", "DN"}}
	for i, row := range ap {
		for j, k := range row {
			name := "AP_" + k
			label := k
			switch k {
			case "UP":
				name, label = "AP_NOSEUP", "NOSE UP"
			case "DN":
				name, label = "AP_NOSEDN", "NOSE DN"
			}
			x := 52 + j*72
			y := 392 + i*50
			f.Keys = append(f.Keys, face.Key{R: image.Rect(x, y, x+64, y+38), Label: label, Name: name, Size: gfx.BoldLabel})
		}
	}
	// the softkeys, under their labels
	for i := 0; i < 12; i++ {
		x0 := 230 + i*W/12 + 8
		x1 := 230 + (i+1)*W/12 - 8
		f.Keys = append(f.Keys, face.Key{R: image.Rect(x0, 40+H+14, x1, 40+H+46), Name: "SK" + strconv.Itoa(i+1)})
	}
	return f
}
