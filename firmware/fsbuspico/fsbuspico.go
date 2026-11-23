// Package fsbuspico puts a TinyGo Pico panel on fsbus over its USB serial
// port. The fshub host the Pico is plugged into identifies it with the
// same "panel" handshake as CSV panels; the Pico answers with protocol
// "fsbus-1.0" and the link switches to COBS-framed fsbus frames
// (bus/codec AppendSerial). The host's proxy then makes the Pico a normal
// panel on the bus: it publishes the Pico's labels, forwards the labels
// the Pico subscribes to, and carries commands both ways.
//
// No reflection, fmt, maps or goroutines: it compiles with TinyGo.
package fsbuspico

import (
	"github.com/irai/fshub/bus/codec"
	"github.com/irai/fshub/bus/labels"
)

// Port is the Pico's USB serial port (machine.Serial).
type Port interface {
	Buffered() int
	ReadByte() (byte, error)
	Write(p []byte) (int, error)
}

// Descriptor describes the panel (see bus.Descriptor).
type Descriptor struct {
	Type       string // registered panel type, e.g. "fshub.switches"
	Name       string // shown in logs, e.g. "AudioPanel"
	Version    string // firmware version
	Roles      []string
	Publishes  []labels.Label
	Subscribes []labels.Label
	Accepts    []labels.Cmd
	Caps       []string
}

// Wire constants shared with the host (panels/native).
const (
	Protocol = "fsbus-1.0"
	// TagDescriptor carries the descriptor in a HEARTBEAT frame from the
	// Pico; its records use the bus.Descriptor tags.
	TagDescriptor = 10
	// TagRole names a command's target by role (record 3 of a command).
	TagRole = 3
)

// bus.Descriptor record tags (bus/types.go).
const (
	dTagFixed     = 1
	dTagType      = 2
	dTagShort     = 3
	dTagImpl      = 4
	dTagRole      = 5
	dTagPublishes = 6
	dTagSubscribe = 7
	dTagAccepts   = 8
	dTagCap       = 10
)

// Link is the Pico side of the serial link.
type Link struct {
	port Port
	desc Descriptor
	up   bool
	line [64]byte
	n    int
	dec  *codec.SerialDecoder
	seq  uint16
	req  uint32
	buf  []byte
	out  []byte

	// OnSignal is called for every label the panel subscribes to.
	OnSignal func(l labels.Label, st codec.Status, rec []byte)
	// OnCommand handles a command sent to this panel; return a
	// labels.Status* value.
	OnCommand func(c labels.Cmd, rec []byte) uint8
}

// New returns a link on port.
func New(port Port, d Descriptor) *Link {
	return &Link{port: port, desc: d, dec: codec.NewSerialDecoder(codec.MaxDatagram + 64),
		buf: make([]byte, 0, codec.MaxDatagram), out: make([]byte, 0, codec.MaxDatagram+64)}
}

// Up reports whether the host has identified the panel.
func (l *Link) Up() bool { return l.up }

// Poll reads what the host sent. Call it often from the main loop.
func (l *Link) Poll() {
	for l.port.Buffered() > 0 {
		c, err := l.port.ReadByte()
		if err != nil {
			return
		}
		if !l.up {
			l.text(c)
			continue
		}
		f, ok, _ := l.dec.Feed(c)
		if ok {
			l.frames(f)
		}
	}
}

// text handles the identify handshake ("panel" lines) before the switch.
func (l *Link) text(c byte) {
	if c == '\n' || c == '\r' {
		if l.n == 5 && string(l.line[:5]) == "panel" {
			l.port.Write([]byte("panel," + l.desc.Name + "," + Protocol + "," + l.desc.Version + "\n"))
			l.up = true
			l.sendDescriptor()
		}
		l.n = 0
		return
	}
	if l.n < len(l.line) {
		l.line[l.n] = c
		l.n++
	}
}

func (l *Link) send(frame []byte) {
	l.out = codec.AppendSerial(l.out[:0], frame)
	l.port.Write(l.out)
}

func (l *Link) sendDescriptor() {
	var d []byte
	w := codec.Writer{B: l.buf[:0]}
	w.U16(0) // type code: the host looks it up by name
	w.U8(0)  // unit: set by the host
	w.U8(2)  // bus.KindHardwareNative
	w.U8(codec.ProtoMajor)
	w.U16(codec.ProtoMinor)
	d = codec.AppendRecord(d, dTagFixed, w.B)
	d = codec.AppendRecord(d, dTagType, []byte(l.desc.Type))
	d = codec.AppendRecord(d, dTagImpl, []byte(l.desc.Name+" "+l.desc.Version))
	for _, r := range l.desc.Roles {
		d = codec.AppendRecord(d, dTagRole, []byte(r))
	}
	var two [6]byte
	for _, p := range l.desc.Publishes {
		two[0], two[1] = byte(p), byte(p>>8)
		d = codec.AppendRecord(d, dTagPublishes, two[:2])
	}
	for _, s := range l.desc.Subscribes {
		two[0], two[1] = byte(s), byte(s>>8)
		d = codec.AppendRecord(d, dTagSubscribe, two[:2])
	}
	for _, c := range l.desc.Accepts {
		two[0], two[1] = byte(c), byte(c>>8)
		d = codec.AppendRecord(d, dTagAccepts, two[:2])
	}
	for _, c := range l.desc.Caps {
		d = codec.AppendRecord(d, dTagCap, []byte(c))
	}
	bl := codec.Begin(nil, codec.Header{Label: uint16(labels.Heartbeat), ProtoMinor: codec.ProtoMinor})
	bl.Add(TagDescriptor, d)
	l.send(bl.Finish())
}

// Publish sends the latest value of a label. The host applies the bus
// send rules, so call it whenever the value may have changed.
func (l *Link) Publish(lb labels.Label, st codec.Status, rec []byte) {
	if !l.up {
		return
	}
	l.seq++
	bl := codec.Begin(l.buf[:0], codec.Header{Label: uint16(lb), Status: st, Seq: l.seq, ProtoMinor: codec.ProtoMinor})
	bl.Add(labels.TagValue, rec)
	l.send(bl.Finish())
}

// Command sends a command to the panel with role (e.g. "sim"). The host
// delivers it with retries; the result is not reported back.
func (l *Link) Command(c labels.Cmd, role string, rec []byte) {
	if !l.up {
		return
	}
	l.req++
	w := codec.Writer{}
	w.U32(l.req)
	w.U8(0)
	w.U64(0)
	bl := codec.Begin(l.buf[:0], codec.Header{Flags: codec.FlagCommand, Label: uint16(c), ProtoMinor: codec.ProtoMinor})
	bl.Add(1, w.B)
	bl.Add(2, rec)
	bl.Add(TagRole, []byte(role))
	l.send(bl.Finish())
}

func (l *Link) frames(b []byte) {
	for len(b) > 0 {
		f, rest, err := codec.ParseFrame(b)
		if err != nil {
			return
		}
		b = rest
		switch {
		case f.Flags&codec.FlagCommand != 0:
			v, _ := f.Record(1)
			r := codec.NewReader(v)
			req := r.U32()
			rec, _ := f.Record(2)
			st := labels.StatusUnsupported
			if l.OnCommand != nil {
				st = l.OnCommand(labels.Cmd(f.Label), rec)
			}
			w := codec.Writer{}
			w.U32(req)
			w.U8(st)
			w.U64(0)
			bl := codec.Begin(l.buf[:0], codec.Header{Flags: codec.FlagAck, Label: f.Label})
			bl.Add(1, w.B)
			l.send(bl.Finish())
		case f.Flags&codec.FlagAck != 0:
		default:
			if l.OnSignal != nil {
				rec, _ := f.Record(labels.TagValue)
				l.OnSignal(labels.Label(f.Label), f.Status, rec)
			}
		}
	}
}
