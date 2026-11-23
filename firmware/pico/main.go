//go:build tinygo

// Command pico is an example native fsbus panel for a Raspberry Pi Pico:
// two buttons swap COM1 and NAV1, and the on-board LED shows the
// autopilot master. Plug it into any fshub host.
//
//	tinygo flash -target=pico ./firmware/pico
package main

import (
	"machine"
	"time"

	"github.com/irai/fshub/bus/codec"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/firmware/fsbuspico"
)

var (
	comSwap = machine.GP2
	navSwap = machine.GP3
	led     = machine.LED
)

func main() {
	for _, p := range []machine.Pin{comSwap, navSwap} {
		p.Configure(machine.PinConfig{Mode: machine.PinInputPullup})
	}
	led.Configure(machine.PinConfig{Mode: machine.PinOutput})

	link := fsbuspico.New(machine.Serial, fsbuspico.Descriptor{
		Type:       "fshub.radio",
		Name:       "PicoRadio",
		Version:    "0.1.0",
		Publishes:  []labels.Label{labels.SwitchState},
		Subscribes: []labels.Label{labels.APState},
	})
	link.OnSignal = func(l labels.Label, st codec.Status, rec []byte) {
		if l == labels.APState {
			led.Set(labels.DecodeAPState(rec).Master)
		}
	}
	comVar, _ := labels.SimVarByName("COM_RADIO_STANDBY_SWAP")
	navVar, _ := labels.SimVarByName("NAV_RADIO_STANDBY_SWAP")

	var last [2]bool
	var bits [1]byte
	for {
		link.Poll()
		for i, p := range []machine.Pin{comSwap, navSwap} {
			down := !p.Get() // pull-up: pressed reads low
			if down && !last[i] {
				v := comVar
				if i == 1 {
					v = navVar
				}
				link.Command(labels.CmdSimSet, "sim", labels.SimSetCmd{Var: v, Index: 1, Value: 1}.Append(nil))
			}
			last[i] = down
			if down {
				bits[0] |= 1 << uint(i)
			} else {
				bits[0] &^= 1 << uint(i)
			}
		}
		link.Publish(labels.SwitchState, codec.Normal, labels.BitsRec{Bits: bits[:]}.Append(nil))
		time.Sleep(10 * time.Millisecond)
	}
}
