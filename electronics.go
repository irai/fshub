package fshub

import (
	"bytes"
	"fmt"
)

const MSG_SIZE = 5

type MsgType int

const (
	CONFIG    MsgType = 0
	BUTTON            = 1
	SWITCH            = 2
	POT               = 3
	ROTARY            = 4
	SYNC              = 254 // reserved for additional messages
	EXTENSION         = 255 // reserved for additional messages
)

type Button []byte

func (b Button) Type() byte     { return b[0] }
func (b Button) ID() byte       { return b[1] }
func (b Button) Value() byte    { return b[2] }
func (b Button) Filler() byte   { return b[3] }
func (b Button) Checksum() byte { return b[4] }
func (b Button) IsValid() error { return nil }

type Pot []byte

func (b Pot) IsValid() error { return nil }
func (b Pot) Type() byte     { return b[0] }
func (b Pot) ID() byte       { return b[1] }
func (b Pot) Value() uint16  { return uint16(b[2])<<8 + uint16(b[3]) }
func (b Pot) Filler() byte   { return 0xff }
func (b Pot) Checksum() byte { return b[4] }

type Switch []byte

func (b Switch) IsValid() error { return nil }
func (b Switch) Type() byte     { return b[0] }
func (b Switch) ID() byte       { return b[1] }
func (b Switch) Value() byte    { return b[2] }
func (b Switch) Filler() byte   { return b[3] }
func (b Switch) Checksum() byte { return b[4] }

type Rotary []byte

func (b Rotary) IsValid() error { return nil }
func (b Rotary) Type() byte     { return b[0] }
func (b Rotary) ID() byte       { return b[1] }
func (b Rotary) Value() int8    { return int8(b[2]) }
func (b Rotary) Filler() byte   { return b[3] }
func (b Rotary) Checksum() byte { return b[4] }

type Sync []byte

func (b Sync) IsValid() error {
	if len(b) != MSG_SIZE || !bytes.Equal(b, SyncMsg) {
		return ErrMsgInvalid
	}
	return nil
}
func (b Sync) Type() byte    { return b[0] }
func (b Sync) Filler1() byte { return b[1] }
func (b Sync) Filler2() byte { return b[2] }
func (b Sync) Filler3() byte { return b[3] }
func (b Sync) Filler4() byte { return b[4] }

var SyncMsg = []byte{SYNC, 0xff, 0xfa, 0xfb, 0xf1}

func ProcessMsg(buf []byte) error {
	if len(buf) < MSG_SIZE {
		return ErrMsgTooShort
	}
	switch MsgType(buf[0]) {
	case CONFIG:

	case BUTTON:
		msg := Button(buf)
		if err := msg.IsValid(); err != nil {
			return err
		}
		return msg.Process()

	case SWITCH:
		msg := Switch(buf)
		if err := msg.IsValid(); err != nil {
			return err
		}
		return msg.Process()

	case POT:
		msg := Pot(buf)
		if err := msg.IsValid(); err != nil {
			return err
		}
		return msg.Process()

	case ROTARY:
		msg := Rotary(buf)
		if err := msg.IsValid(); err != nil {
			return err
		}
		return msg.Process()

	case SYNC:
		msg := Sync(buf)
		if err := msg.IsValid(); err != nil {
			return err
		}
	}

	return nil

}

func (p Button) Process() error {
	fmt.Println("got button ", p)
	return nil
}
func (p Pot) Process() error {
	fmt.Println("got pot ", p)
	return nil
}
func (p Switch) Process() error {
	fmt.Println("got switch ", p)
	return nil
}
func (p Rotary) Process() error {
	fmt.Println("got rotary ", p)
	return nil
}
