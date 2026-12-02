package navbus

import (
	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
)

// ServeInput makes a panel's keys, knobs and touch screen work from
// hardware bezels and other panels (KEY, KNOB, TOUCH, DRAG commands).
func ServeInput(port bus.Port, in bus.Input) {
	port.Serve(labels.CmdKey, func(c bus.Cmd) bus.Result {
		k := labels.DecodeText(c.Rec)
		in.Key(k.Text, k.Flag)
		return bus.OK
	})
	port.Serve(labels.CmdKnob, func(c bus.Cmd) bus.Result {
		k := labels.DecodePointer(c.Rec)
		in.Knob(k.Name, int(k.N))
		return bus.OK
	})
	port.Serve(labels.CmdTouch, func(c bus.Cmd) bus.Result {
		k := labels.DecodePointer(c.Rec)
		in.Touch(int(k.X), int(k.Y))
		return bus.OK
	})
	port.Serve(labels.CmdDrag, func(c bus.Cmd) bus.Result {
		k := labels.DecodePointer(c.Rec)
		in.Drag(int(k.X), int(k.Y), int(k.DX), int(k.DY))
		return bus.OK
	})
	if h, ok := in.(bus.Holder); ok {
		port.Serve(labels.CmdTouchHold, func(c bus.Cmd) bus.Result {
			k := labels.DecodePointer(c.Rec)
			h.TouchHold(int(k.X), int(k.Y))
			return bus.OK
		})
	}
}

// LinkStatus is what the gateway's coupler says about this navigator: its
// Auto result when this navigator is the nav source, else a note that
// another one drives the autopilot.
func LinkStatus(port bus.Port, me bus.Addr) string {
	s, ok := port.Latest(labels.CDISource, 0)
	if !ok {
		return "No simulator"
	}
	c := labels.DecodeCDISource(s.Rec)
	if c.Src != uint8(me) {
		if p, ok := port.Directory().Get(bus.Addr(c.Src)); ok {
			return "Coupled: " + p.Name()
		}
		return ""
	}
	return c.LinkStatus
}
