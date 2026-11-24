// Package bridge implements the fshub bridge protocol (PROTOCOL.md): the
// messages exchanged with the fshub-bridge WASM module (./wasm) over two
// SimConnect client data areas, and the frame link that carries them.
//
// The package is transport-agnostic: Link writes frames through a function
// and is fed received frames, so it is tested without a simulator. The msfs
// package wires it to SimConnect.
package bridge

import (
	"encoding/binary"
	"errors"
	"math"
)

// Client data areas (PROTOCOL.md §1).
const (
	AreaToClient = "FSHUB.Bridge.ToClient" // written by the bridge
	AreaToBridge = "FSHUB.Bridge.ToBridge" // written by the client
	AreaSize     = 8192
)

// ProtocolVersion is the message protocol version this package speaks.
const ProtocolVersion = 1

// MsgType is a message type (PROTOCOL.md §3).
type MsgType uint16

const (
	MsgHello         MsgType = 1
	MsgRoute         MsgType = 2
	MsgGetRoute      MsgType = 3
	MsgRouteRequest  MsgType = 4
	MsgRouteResponse MsgType = 5
	MsgResult        MsgType = 6
	MsgCalcExec      MsgType = 7
	MsgCalcResult    MsgType = 8
	MsgWatchSet      MsgType = 9
	MsgWatchClear    MsgType = 10
	MsgWatchValues   MsgType = 11
)

// Tag identifies a record.
type Tag uint16

// Generic tags.
const (
	TagRequestID       Tag = 0x0001
	TagSource          Tag = 0x0002
	TagStatus          Tag = 0x0003
	TagText            Tag = 0x0004
	TagProtocolVersion Tag = 0x0005
	TagSoftware        Tag = 0x0006
	TagCapability      Tag = 0x0007
	TagRefMsgType      Tag = 0x0008
	TagRoute           Tag = 0x0009
)

// Route tags (inside TagRoute).
const (
	TagDepAirport  Tag = 0x0101
	TagDepRunway   Tag = 0x0102
	TagDepProc     Tag = 0x0103
	TagDepTrans    Tag = 0x0104
	TagDepPattern  Tag = 0x0105
	TagDstAirport  Tag = 0x0106
	TagDstRunway   Tag = 0x0107
	TagArrProc     Tag = 0x0108
	TagArrTrans    Tag = 0x0109
	TagApproach    Tag = 0x010A
	TagAppTrans    Tag = 0x010B
	TagAppPattern  Tag = 0x010C
	TagCruiseAlt   Tag = 0x010D
	TagRules       Tag = 0x010E
	TagLeg         Tag = 0x010F
	TagAppType     Tag = 0x0111
	TagAppRunway   Tag = 0x0112
	TagAppSuffix   Tag = 0x0113
	TagLegKind     Tag = 0x0201
	TagFix         Tag = 0x0202
	TagVia         Tag = 0x0203
	TagName        Tag = 0x0204
	TagAlt         Tag = 0x0205
	TagLatLon      Tag = 0x0206
	TagPBDRef      Tag = 0x0207
	TagPBD         Tag = 0x0208
	tagFirstFuture Tag = 0x1000 // 0x1000-0x7FFF: future avionics data
)

// Calculator tags (PROTOCOL.md, "Calculator records").
const (
	TagCalcCode     Tag = 0x1001
	TagCalcKind     Tag = 0x1002
	TagCalcNumber   Tag = 0x1003
	TagCalcString   Tag = 0x1004
	TagWatch        Tag = 0x1005
	TagWatchID      Tag = 0x1006
	TagWatchValue   Tag = 0x1007
	TagWatchEpsilon Tag = 0x1008
)

const (
	tagFirstPriv Tag = 0x8000 // 0x8000-0xFFFF: experimental / private
)

// Record is one tag-length-value record. Value aliases the decoded buffer.
type Record struct {
	Tag   Tag
	Value []byte
}

// Message is a decoded message: its type and top-level records.
type Message struct {
	Type    MsgType
	Records []Record
}

var ErrMalformed = errors.New("bridge: malformed message")

// DecodeMessage splits a message into its type and top-level records.
func DecodeMessage(b []byte) (Message, error) {
	if len(b) < 4 {
		return Message{}, ErrMalformed
	}
	recs, err := DecodeRecords(b[4:])
	return Message{Type: MsgType(binary.LittleEndian.Uint16(b)), Records: recs}, err
}

// DecodeRecords splits a record sequence (a message body or a container
// value).
func DecodeRecords(b []byte) ([]Record, error) {
	var recs []Record
	for len(b) > 0 {
		if len(b) < 6 {
			return recs, ErrMalformed
		}
		n := binary.LittleEndian.Uint32(b[2:6])
		if uint64(n) > uint64(len(b)-6) {
			return recs, ErrMalformed
		}
		recs = append(recs, Record{Tag: Tag(binary.LittleEndian.Uint16(b)), Value: b[6 : 6+n]})
		b = b[6+n:]
	}
	return recs, nil
}

// Get returns the first record with tag.
func (m Message) Get(tag Tag) (Record, bool) {
	for _, r := range m.Records {
		if r.Tag == tag {
			return r, true
		}
	}
	return Record{}, false
}

// Writer builds a message.
type Writer struct {
	b []byte
}

// NewMessage starts a message of type t.
func NewMessage(t MsgType) *Writer {
	w := &Writer{b: make([]byte, 4, 256)}
	binary.LittleEndian.PutUint16(w.b, uint16(t))
	return w
}

// Bytes returns the encoded message.
func (w *Writer) Bytes() []byte { return w.b }

func (w *Writer) rec(tag Tag, n int) []byte {
	w.b = binary.LittleEndian.AppendUint16(w.b, uint16(tag))
	w.b = binary.LittleEndian.AppendUint32(w.b, uint32(n))
	start := len(w.b)
	w.b = append(w.b, make([]byte, n)...)
	return w.b[start:]
}

// Open starts a container record; Close ends it.
func (w *Writer) Open(tag Tag) int {
	mark := len(w.b)
	w.rec(tag, 0)
	return mark
}

func (w *Writer) Close(mark int) {
	binary.LittleEndian.PutUint32(w.b[mark+2:], uint32(len(w.b)-mark-6))
}

// Raw appends a record with a ready-made value (unknown/extension records).
func (w *Writer) Raw(tag Tag, v []byte) { copy(w.rec(tag, len(v)), v) }

func (w *Writer) U8(tag Tag, v uint8) { w.rec(tag, 1)[0] = v }

func (w *Writer) U16(tag Tag, v uint16) { binary.LittleEndian.PutUint16(w.rec(tag, 2), v) }

func (w *Writer) U32(tag Tag, v uint32) { binary.LittleEndian.PutUint32(w.rec(tag, 4), v) }

func (w *Writer) I64(tag Tag, v int64) { binary.LittleEndian.PutUint64(w.rec(tag, 8), uint64(v)) }

func (w *Writer) F64(tag Tag, v float64) {
	binary.LittleEndian.PutUint64(w.rec(tag, 8), math.Float64bits(v))
}

// Str writes a string record; nothing for "".
func (w *Writer) Str(tag Tag, s string) {
	if s != "" {
		w.Raw(tag, []byte(s))
	}
}

func (w *Writer) F64x2(tag Tag, a, b float64) {
	p := w.rec(tag, 16)
	binary.LittleEndian.PutUint64(p, math.Float64bits(a))
	binary.LittleEndian.PutUint64(p[8:], math.Float64bits(b))
}

// value readers: short values read as zero

func (r Record) U8() uint8 {
	if len(r.Value) < 1 {
		return 0
	}
	return r.Value[0]
}

func (r Record) U16() uint16 {
	if len(r.Value) < 2 {
		return 0
	}
	return binary.LittleEndian.Uint16(r.Value)
}

func (r Record) U32() uint32 {
	if len(r.Value) < 4 {
		return 0
	}
	return binary.LittleEndian.Uint32(r.Value)
}

func (r Record) F64() float64 {
	if len(r.Value) < 8 {
		return 0
	}
	return math.Float64frombits(binary.LittleEndian.Uint64(r.Value))
}

func (r Record) I64() int64 {
	if len(r.Value) < 8 {
		return 0
	}
	return int64(binary.LittleEndian.Uint64(r.Value))
}

func (r Record) Str() string { return string(r.Value) }

func (r Record) F64x2() (a, b float64) {
	if len(r.Value) < 16 {
		return 0, 0
	}
	return math.Float64frombits(binary.LittleEndian.Uint64(r.Value)),
		math.Float64frombits(binary.LittleEndian.Uint64(r.Value[8:]))
}
