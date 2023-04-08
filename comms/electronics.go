package comms

import "fmt"

const (
	CONFIG     = 0
	AVAILABLE  = 1
	SWITCH     = 2
	POT        = 3
	ROTARY     = 4
	PANEL      = 5
	KEYSTROKES = 6
	LOG_LEVEL  = 7
	SYNC       = 254 // reserved for additional messages
	EXTENSION  = 255 // reserved for additional messages
)

const (
	HIGH         = 1
	LOW          = 0
	PROTOVERSION = 1 // electronics protocol version
)

type Button []byte

func (b Button) IsValid() error { return nil }
func (b Button) Type() int      { return int(b[0]) }
func (b Button) Pin() int       { return int(b[1]) }
func (b Button) Value() int     { return int(b[2]) } // this conversion will ignore signed bytes

type Pot []byte

func (b Pot) IsValid() error { return nil }
func (b Pot) Type() int      { return int(b[0]) }
func (b Pot) Pin() int       { return int(b[1]) }
func (b Pot) Value() int     { return int(uint16(b[2])<<8 + uint16(b[3])) }

type Switch []byte

func (b Switch) IsValid() error { return nil }
func (b Switch) Type() int      { return int(b[0]) }
func (b Switch) Pin() int       { return int(b[1]) }
func (b Switch) Value() int     { return int(b[2]) } // this conversion will ignore signed bytes

type Rotary []byte

func (b Rotary) IsValid() error { return nil }
func (b Rotary) Type() int      { return int(b[0]) }
func (b Rotary) Pin() int       { return int(b[1]) }
func (b Rotary) Value() int     { return int(int8(b[2])) } // keep the signed byte

type Panel []byte

func (b Panel) IsValid() error {
	if len(b) < 4 {
		return fmt.Errorf("invalid len=%d or buffer=%v: %w", len(b), b, ErrMsgInvalid)
	}
	if len(b) < 4+b.NameLen()+1 {
		return fmt.Errorf("invalid namelen=%d or buffer=%v: %w", b.NameLen(), b, ErrMsgInvalid)
	}
	if len(b) < 4+b.NameLen()+1+b.NStats()*2 {
		return fmt.Errorf("invalid statslen=%d or buffer=%v: %w", len(b), b.NStats(), ErrMsgInvalid)
	}
	return nil
}
func (b Panel) Type() int          { return int(b[0]) }
func (b Panel) ProtoVersion() byte { return b[1] }
func (b Panel) Flags() byte        { return b[2] }
func (b Panel) IsKeyboard() bool   { return b[2]&0x80 == 0x80 }       // most significatn bit indicates keyboard functionality
func (b Panel) Reserved() int      { return int(b[2] & 0b0111_1111) } // reserved for future use
func (b Panel) NameLen() int       { return int(b[3]) }
func (b Panel) Name() string       { return string(b[4 : 4+b.NameLen()]) }
func (b Panel) NStats() int        { return int(b[4+b.NameLen()]) }
func (b Panel) stats(index int) uint16 {
	n := 4 + b.NameLen() + 1 + (index * 2)
	return uint16(b[n])<<8 + uint16(b[n+1])
}
func (b Panel) StatsRxCount() uint16       { return b.stats(0) }
func (b Panel) StatsTxCount() uint16       { return b.stats(1) }
func (b Panel) StatsRxErrors() uint16      { return b.stats(2) }
func (b Panel) StatsTxErrors() uint16      { return b.stats(3) }
func (b Panel) StatsTimeoutErrors() uint16 { return b.stats(4) }
