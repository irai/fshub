package comms

type MsgType byte

const (
	CONFIG     MsgType = 0
	BUTTON     MsgType = 1
	SWITCH     MsgType = 2
	POT        MsgType = 3
	ROTARY     MsgType = 4
	PANEL      MsgType = 5
	KEYSTROKES MsgType = 6
	SYNC       MsgType = 254 // reserved for additional messages
	EXTENSION  MsgType = 255 // reserved for additional messages
)

const (
	HIGH         = 1
	LOW          = 0
	PROTOVERSION = 1 // electronics protocol version
)

type Button []byte

func (b Button) IsValid() error { return nil }
func (b Button) Type() int      { return int(b[0]) }
func (b Button) ID() int        { return int(b[1]) }
func (b Button) Value() int     { return int(b[2]) }

type Pot []byte

func (b Pot) IsValid() error { return nil }
func (b Pot) Type() int      { return int(b[0]) }
func (b Pot) ID() int        { return int(b[1]) }
func (b Pot) Value() int     { return int(uint16(b[2])<<8 + uint16(b[3])) }

type Switch []byte

func (b Switch) IsValid() error { return nil }
func (b Switch) Type() int      { return int(b[0]) }
func (b Switch) ID() int        { return int(b[1]) }
func (b Switch) Value() int     { return int(b[2]) }

type Rotary []byte

func (b Rotary) IsValid() error { return nil }
func (b Rotary) Type() int      { return int(b[0]) }
func (b Rotary) ID() int        { return int(b[1]) }
func (b Rotary) Value() int     { return int(b[2]) }

type Panel []byte

func (b Panel) IsValid() error    { return nil }
func (b Panel) Type() int         { return int(b[0]) }
func (b Panel) ProtoVersion() int { return int(b[1]) } // identify the electronics version
func (b Panel) Name() []byte      { return b[2:] }

type Sync []byte

func (b Sync) IsValid() error {
	return nil
}

func (b Sync) Type() byte { return b[0] }
func (b Sync) Code() byte { return b[1] }
