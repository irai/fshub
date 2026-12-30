// Package codec encodes and decodes fsbus frames and their TLV records.
//
// It is imported by the fshub app and by TinyGo Pico firmware, so it must
// stay free of reflection, fmt, maps and allocation on the encode path:
// every Append function writes into a caller-supplied slice. The allowed
// imports are checked by a test (imports_test.go).
//
// Wire layout (little-endian), see docs/network-architecture.md:
//
//	0  2  magic "FB"
//	2  1  frame version
//	3  1  header length (readers skip to here)
//	4  1  flags
//	5  1  status
//	6  4  can_id: priority(3) | label(16) | source address(8) | spare(2)
//	10 2  seq
//	12 2  epoch
//	14 2  protocol minor
//	16 1  record count
//	17 3  reserved
//	20 .. records: tag u16, len u16, value
package codec

import (
	"encoding/binary"
	"errors"
)

// Frame constants.
const (
	Magic0       = 'F'
	Magic1       = 'B'
	FrameVersion = 1
	HeaderLen    = 20
	// MaxDatagram is the largest datagram fsbus sends (one or more frames).
	MaxDatagram = 1200
)

// Protocol version spoken by this code. Minor versions only add things;
// see "Protocol versioning and compatibility" in the architecture doc.
const (
	ProtoMajor = 1
	ProtoMinor = 13 //1.1: sensor panels, sample times, link rates in SIM_INFO; 1.2: engine units, AIRFRAME, FD and selected airspeed in AP_STATE; 1.3: SIM_POSITION, SIM_FAILURE, SIM_FAILURES; 1.4: AFCS_STATE, SERVO_CMD, SERVO_STATUS; 1.5: COM_CMD, NAV_CMD, XPDR_CMD, AP_CMD, the primary flag in NAV_SOLUTION and SERVO_CMD; 1.6: GPS integrity in GPS_POSITION, failures GPS_SBAS and GPS_INTEGRITY; 1.7: SIM_PAUSE, Paused in SIM_INFO set; 1.8: STICK; 1.9: long records in reliable requests and responses; 1.10: turn rate ahead in GPS_STEERING; 1.11: AUDIO_CMD, AUDIO; 1.12: pitch attitude in STICK; 1.13: AP_SHARED
)

// Flags in the frame header. Readers ignore unknown bits.
const (
	FlagAnnounce uint8 = 1 << 0 // object announce
	FlagCommand  uint8 = 1 << 1 // command request
	FlagAck      uint8 = 1 << 2 // command acknowledgement
	FlagRelayed  uint8 = 1 << 3 // re-sent by the gateway relay
)

// Status is the ARINC 429 SSM-style validity of a frame's data.
type Status uint8

const (
	Normal         Status = 0
	NoComputedData Status = 1
	FunctionalTest Status = 2
	FailureWarning Status = 3
)

// Reserved source addresses.
const (
	AddrInstance  uint8 = 0   // frames from an instance itself (heartbeat, claim)
	AddrBroadcast uint8 = 255 // command target "any"
)

// Errors.
var (
	ErrShort    = errors.New("fsbus: frame too short")
	ErrMagic    = errors.New("fsbus: bad magic")
	ErrVersion  = errors.New("fsbus: unsupported frame version")
	ErrHeader   = errors.New("fsbus: bad header length")
	ErrRecord   = errors.New("fsbus: bad record")
	ErrTooLarge = errors.New("fsbus: frame too large")
)

// Header is a decoded frame header.
type Header struct {
	Version    uint8
	HeaderLen  uint8
	Flags      uint8
	Status     Status
	Priority   uint8 // 0 (highest) .. 7
	Label      uint16
	Src        uint8
	Seq        uint16
	Epoch      uint16
	ProtoMinor uint16
	Records    uint8
}

// CANID packs priority, label and source into the 29-bit CAN-style id.
func CANID(prio uint8, label uint16, src uint8) uint32 {
	return uint32(prio&7)<<26 | uint32(label)<<10 | uint32(src)<<2
}

// SplitCANID unpacks a CAN-style id.
func SplitCANID(id uint32) (prio uint8, label uint16, src uint8) {
	return uint8(id>>26) & 7, uint16(id >> 10), uint8(id >> 2)
}

// AppendHeader appends h to b. Version and HeaderLen are set to this
// code's values; Records must already hold the record count.
func AppendHeader(b []byte, h *Header) []byte {
	var hb [HeaderLen]byte
	hb[0], hb[1] = Magic0, Magic1
	hb[2] = FrameVersion
	hb[3] = HeaderLen
	hb[4] = h.Flags
	hb[5] = uint8(h.Status)
	binary.LittleEndian.PutUint32(hb[6:], CANID(h.Priority, h.Label, h.Src))
	binary.LittleEndian.PutUint16(hb[10:], h.Seq)
	binary.LittleEndian.PutUint16(hb[12:], h.Epoch)
	binary.LittleEndian.PutUint16(hb[14:], h.ProtoMinor)
	hb[16] = h.Records
	return append(b, hb[:]...)
}

// PatchHeader sets the flags and the record count of the encoded frame b,
// leaving every other header field, known or not, as it is.
func PatchHeader(b []byte, flags, records uint8) {
	b[4], b[16] = flags, records
}

// ParseHeader decodes the header at the start of b and returns the bytes
// after it (the records of this frame and possibly more frames). Header
// fields added by later frame versions are skipped using the header length.
func ParseHeader(b []byte) (h Header, rest []byte, err error) {
	if len(b) < 17 {
		return h, nil, ErrShort
	}
	if b[0] != Magic0 || b[1] != Magic1 {
		return h, nil, ErrMagic
	}
	h.Version = b[2]
	if h.Version != FrameVersion {
		return h, nil, ErrVersion
	}
	h.HeaderLen = b[3]
	if h.HeaderLen < 17 || int(h.HeaderLen) > len(b) {
		return h, nil, ErrHeader
	}
	h.Flags = b[4]
	h.Status = Status(b[5])
	h.Priority, h.Label, h.Src = SplitCANID(binary.LittleEndian.Uint32(b[6:]))
	h.Seq = binary.LittleEndian.Uint16(b[10:])
	h.Epoch = binary.LittleEndian.Uint16(b[12:])
	h.ProtoMinor = binary.LittleEndian.Uint16(b[14:])
	h.Records = b[16]
	return h, b[h.HeaderLen:], nil
}

// MaxRecord is the longest record value: its length is a u16. AppendRecord,
// Writer.Str and Writer.Bytes cut a longer value to it, so the records and
// fields after it still parse. A value that can be longer goes in a long
// record (AppendLong).
const MaxRecord = 0xFFFF

// AppendRecord appends one TLV record. A value over MaxRecord is cut to it.
func AppendRecord(b []byte, tag uint16, val []byte) []byte {
	if len(val) > MaxRecord {
		val = val[:MaxRecord]
	}
	var rh [4]byte
	binary.LittleEndian.PutUint16(rh[0:], tag)
	binary.LittleEndian.PutUint16(rh[2:], uint16(len(val)))
	b = append(b, rh[:]...)
	return append(b, val...)
}

// NextRecord reads one record from b.
func NextRecord(b []byte) (tag uint16, val, rest []byte, err error) {
	if len(b) < 4 {
		return 0, nil, nil, ErrRecord
	}
	tag = binary.LittleEndian.Uint16(b[0:])
	n := int(binary.LittleEndian.Uint16(b[2:]))
	if 4+n > len(b) {
		return 0, nil, nil, ErrRecord
	}
	return tag, b[4 : 4+n], b[4+n:], nil
}

// AppendLong appends a value of any length as a long record: consecutive
// records with one tag, each of MaxRecord bytes but the last. A value of
// MaxRecord bytes or less is one ordinary record. A reader that does not
// know long records sees only the first part, so a long record is sent only
// to a reader that has said it reads them, under a tag of its own.
func AppendLong(b []byte, tag uint16, val []byte) []byte {
	for {
		n := len(val)
		if n > MaxRecord {
			n = MaxRecord
		}
		b = AppendRecord(b, tag, val[:n])
		val = val[n:]
		if len(val) == 0 {
			return b
		}
	}
}

// FindLong returns the value of the long record with the given tag (see
// AppendLong): its parts joined in order. It allocates only for a value of
// more than one part.
func FindLong(body []byte, tag uint16) ([]byte, bool) {
	var out []byte
	found, joined := false, false
	for len(body) > 0 {
		t, v, rest, err := NextRecord(body)
		if err != nil {
			break
		}
		body = rest
		if t != tag {
			if found {
				break // the parts are consecutive
			}
			continue
		}
		switch {
		case !found:
			out, found = v, true
		case !joined:
			out, joined = append(append([]byte(nil), out...), v...), true
		default:
			out = append(out, v...)
		}
		if len(v) < MaxRecord {
			break // a short part is the last
		}
	}
	return out, found
}

// RecordsEnd reports whether body is whole records with nothing after
// them. A list from a writer that let a length wrap past MaxRecord is not.
func RecordsEnd(body []byte) bool {
	for len(body) > 0 {
		_, _, rest, err := NextRecord(body)
		if err != nil {
			return false
		}
		body = rest
	}
	return true
}

// Frame is a decoded frame: its header and its records (still encoded).
type Frame struct {
	Header
	Body []byte // the records
}

// Record returns the value of the first record with the given tag.
func (f *Frame) Record(tag uint16) ([]byte, bool) {
	return FindRecord(f.Body, tag)
}

// FindRecord returns the first record with the given tag in a record list.
func FindRecord(body []byte, tag uint16) ([]byte, bool) {
	for len(body) > 0 {
		t, v, rest, err := NextRecord(body)
		if err != nil {
			return nil, false
		}
		if t == tag {
			return v, true
		}
		body = rest
	}
	return nil, false
}

// ParseFrame decodes one frame from the start of b and returns the bytes
// after it (more frames batched in the same datagram).
func ParseFrame(b []byte) (f Frame, rest []byte, err error) {
	h, body, err := ParseHeader(b)
	if err != nil {
		return f, nil, err
	}
	p := body
	for i := 0; i < int(h.Records); i++ {
		_, _, r, err := NextRecord(p)
		if err != nil {
			return f, nil, err
		}
		p = r
	}
	f.Header = h
	f.Body = body[:len(body)-len(p)]
	return f, p, nil
}

// Builder builds one frame in place.
type Builder struct {
	B     []byte
	start int
	count int
	h     Header
}

// Begin starts a frame at the end of dst.
func Begin(dst []byte, h Header) Builder {
	bl := Builder{B: dst, start: len(dst), h: h}
	bl.B = AppendHeader(bl.B, &h)
	return bl
}

// Add appends a record.
func (bl *Builder) Add(tag uint16, val []byte) {
	bl.B = AppendRecord(bl.B, tag, val)
	bl.count++
}

// Finish writes the record count and returns the buffer.
func (bl *Builder) Finish() []byte {
	bl.B[bl.start+16] = uint8(bl.count)
	return bl.B
}

// Writer builds a fixed-layout record value. Fields are appended in order;
// a record only ever grows at the end (append-only rule).
type Writer struct{ B []byte }

func (w *Writer) U8(v uint8) { w.B = append(w.B, v) }
func (w *Writer) Bool(v bool) {
	if v {
		w.U8(1)
	} else {
		w.U8(0)
	}
}
func (w *Writer) U16(v uint16) { w.B = binary.LittleEndian.AppendUint16(w.B, v) }
func (w *Writer) U32(v uint32) { w.B = binary.LittleEndian.AppendUint32(w.B, v) }
func (w *Writer) U64(v uint64) { w.B = binary.LittleEndian.AppendUint64(w.B, v) }
func (w *Writer) I16(v int16)  { w.U16(uint16(v)) }
func (w *Writer) I32(v int32)  { w.U32(uint32(v)) }
func (w *Writer) F32(v float32) {
	w.U32(f32bits(v))
}
func (w *Writer) F64(v float64) { w.U64(f64bits(v)) }

// Str writes a string with a u16 length prefix. A string over MaxRecord
// bytes is cut to it.
func (w *Writer) Str(s string) {
	if len(s) > MaxRecord {
		s = s[:MaxRecord]
	}
	w.U16(uint16(len(s)))
	w.B = append(w.B, s...)
}

// Bytes writes a byte slice with a u16 length prefix. A slice over
// MaxRecord bytes is cut to it.
func (w *Writer) Bytes(b []byte) {
	if len(b) > MaxRecord {
		b = b[:MaxRecord]
	}
	w.U16(uint16(len(b)))
	w.B = append(w.B, b...)
}

// Reader reads a fixed-layout record value. Reading past the end returns
// the zero value: a field missing from an older, shorter record takes its
// default (append-only rule).
type Reader struct {
	B   []byte
	off int
}

// NewReader returns a reader over b.
func NewReader(b []byte) Reader { return Reader{B: b} }

func (r *Reader) take(n int) []byte {
	if r.off+n > len(r.B) {
		r.off = len(r.B)
		return nil
	}
	p := r.B[r.off : r.off+n]
	r.off += n
	return p
}

// More reports whether unread bytes remain.
func (r *Reader) More() bool { return r.off < len(r.B) }

func (r *Reader) U8() uint8 {
	if p := r.take(1); p != nil {
		return p[0]
	}
	return 0
}
func (r *Reader) Bool() bool { return r.U8() != 0 }
func (r *Reader) U16() uint16 {
	if p := r.take(2); p != nil {
		return binary.LittleEndian.Uint16(p)
	}
	return 0
}
func (r *Reader) U32() uint32 {
	if p := r.take(4); p != nil {
		return binary.LittleEndian.Uint32(p)
	}
	return 0
}
func (r *Reader) U64() uint64 {
	if p := r.take(8); p != nil {
		return binary.LittleEndian.Uint64(p)
	}
	return 0
}
func (r *Reader) I16() int16   { return int16(r.U16()) }
func (r *Reader) I32() int32   { return int32(r.U32()) }
func (r *Reader) F32() float32 { return f32frombits(r.U32()) }
func (r *Reader) F64() float64 { return f64frombits(r.U64()) }
func (r *Reader) Str() string  { return string(r.Bytes()) }
func (r *Reader) Bytes() []byte {
	n := int(r.U16())
	return r.take(n)
}
