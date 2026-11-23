// Command tinygocheck builds the fsbus firmware packages for the Pico:
//
//	tinygo build -target=pico -o /dev/null ./firmware/tinygocheck
//
// CI runs this so nothing TinyGo can't compile gets into bus/codec or
// bus/labels. It also runs as a normal Go program.
package main

import (
	"github.com/irai/fshub/bus/codec"
	"github.com/irai/fshub/bus/labels"
)

var buf [codec.MaxDatagram]byte

func main() {
	bl := codec.Begin(buf[:0], codec.Header{Label: uint16(labels.SwitchState), Src: 1})
	bl.Add(labels.TagValue, labels.BitsRec{Bits: []byte{0x05}}.Append(nil))
	b := bl.Finish()
	f, _, err := codec.ParseFrame(b)
	if err != nil {
		panic(err)
	}
	if v, ok := f.Record(labels.TagValue); !ok || !labels.DecodeBits(v).Bit(2) {
		panic("round trip")
	}
}
