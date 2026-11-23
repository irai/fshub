package codec

import "errors"

// USB serial link framing for native panels: each fsbus frame is followed
// by a CRC-16 (CCITT, init 0xFFFF, little-endian) and COBS-encoded, then
// terminated by a 0x00 byte. COBS output never contains 0x00, so a reader
// that joins mid-stream resynchronises at the next 0x00.

// ErrCRC is a serial frame whose checksum is wrong.
var ErrCRC = errors.New("fsbus: serial frame checksum")

// CRC16 is CRC-16/CCITT-FALSE.
func CRC16(b []byte) uint16 {
	crc := uint16(0xFFFF)
	for _, c := range b {
		crc ^= uint16(c) << 8
		for i := 0; i < 8; i++ {
			if crc&0x8000 != 0 {
				crc = crc<<1 ^ 0x1021
			} else {
				crc <<= 1
			}
		}
	}
	return crc
}

// AppendSerial appends frame (one or more fsbus frames) as one serial
// packet: COBS(frame + crc16) + 0x00.
func AppendSerial(dst, frame []byte) []byte {
	crc := CRC16(frame)
	tail := [2]byte{byte(crc), byte(crc >> 8)}
	codeAt := len(dst)
	dst = append(dst, 0)
	code := byte(1)
	put := func(c byte) {
		if c == 0 {
			dst[codeAt] = code
			codeAt = len(dst)
			dst = append(dst, 0)
			code = 1
			return
		}
		dst = append(dst, c)
		code++
		if code == 0xFF {
			dst[codeAt] = code
			codeAt = len(dst)
			dst = append(dst, 0)
			code = 1
		}
	}
	for _, c := range frame {
		put(c)
	}
	put(tail[0])
	put(tail[1])
	dst[codeAt] = code
	return append(dst, 0)
}

// SerialDecoder collects bytes from a serial link and returns packets.
type SerialDecoder struct {
	buf []byte
	max int
}

// NewSerialDecoder returns a decoder for packets up to max bytes (use
// MaxDatagram plus room for COBS overhead).
func NewSerialDecoder(max int) *SerialDecoder {
	return &SerialDecoder{buf: make([]byte, 0, max), max: max}
}

// Feed adds one byte. When it ends a packet, Feed returns the decoded
// frame bytes (valid until the next call) and ok=true; err reports a bad
// packet (which is dropped).
func (d *SerialDecoder) Feed(c byte) (frame []byte, ok bool, err error) {
	if c != 0 {
		if len(d.buf) < d.max {
			d.buf = append(d.buf, c)
		} else {
			d.buf = d.buf[:0] // too long: drop until the next delimiter
		}
		return nil, false, nil
	}
	enc := d.buf
	d.buf = d.buf[:0]
	if len(enc) == 0 {
		return nil, false, nil
	}
	// decode in place: output never runs ahead of input
	out := enc[:0]
	for i := 0; i < len(enc); {
		code := int(enc[i])
		if code == 0 || i+code > len(enc) {
			return nil, false, ErrCRC // not COBS (text, or a broken packet)
		}
		end := i + code
		out = append(out, enc[i+1:end]...)
		i = end
		if code < 0xFF && i < len(enc) {
			out = append(out, 0)
		}
	}
	if len(out) < 2 {
		return nil, false, ErrCRC
	}
	body := out[:len(out)-2]
	crc := uint16(out[len(out)-2]) | uint16(out[len(out)-1])<<8
	if CRC16(body) != crc {
		return nil, false, ErrCRC
	}
	return body, true, nil
}
