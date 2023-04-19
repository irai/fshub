package fs

import (
	"errors"
)

var ErrPanelDescriptor = errors.New("missing or invalid panel descriptor")

func NewG1000(fs *FlightSimulator) *Panel {
	h := &Panel{Name: "G1000", fs: fs}
	h.switches = []Switch{
		{Pin: 1, Name: "com 1/2 toggle", Value: 0, On: fs.FSCom1Com2Toggle, Off: NoAction},
		{Pin: 11, Name: "heading bug", Value: 0, On: fs.FSSetHeadingBug, Off: fs.FSSetHeadingBug},
		{Pin: 26, Name: "com swap", Value: 0, On: fs.FSComRadioSwap, Off: NoAction},
	}
	h.rotaries = []Rotary{
		{Pin: 7, Name: "com radio fraction increment", Value: 0, Increment: fs.FSComRadioFractInc, Decrement: fs.FSComRadioFractDec},
		{Pin: 27, Name: "com radio whole increment", Value: 0, Increment: fs.FSComRadioWholeInc, Decrement: fs.FSComRadioWholeDec},
		{Pin: 9, Name: "heading bug", Value: 0, Increment: fs.FSIncHeadingBug, Decrement: fs.FSDecHeadingBug},
		{Pin: 12, Name: "increase altitude", Value: 0, Increment: fs.FSIncAltitude, Decrement: fs.FSDecAltitude},
		{Pin: 14, Name: "increase altitude", Value: 0, Increment: fs.FSIncAltitude, Decrement: fs.FSDecAltitude},
	}
	return h
}
