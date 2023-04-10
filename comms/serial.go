package comms

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/tarm/serial"
	"golang.org/x/exp/slog"
)

var ErrMsgTooShort error = errors.New("message too short")
var ErrMsgTooLong error = errors.New("message too long")
var ErrMsgInvalid error = errors.New("message invalid")

const (
	BeginMsg = 0xAA
	EndMsg   = 0xBB
)

const (
	stateMarker = iota
	stateLen
	stateData
)

type debugPort struct {
	port io.ReadWriter
}

func DebugSerialPort() *Serial {
	p := &debugPort{port: bytes.NewBuffer(nil)}
	h := Serial{Name: "debug serial", Port: p, buffer: make([]byte, 0, 1024)}
	return &h
}

func (h *debugPort) Write(b []byte) (int, error) {
	fmt.Println("serial: writing ", b)
	return h.port.Write(b)
}

func (h *debugPort) Read(b []byte) (n int, err error) {
	fmt.Println("serial: reading ")
	return h.port.Read(b)
}
func (h *debugPort) Close() error { return nil }

// func NewSerial() *Serial {
// comm := &Serial{buffer: make([]byte, 0, 1024)}
// comm.Port = NewDebugPort()
// return comm
// }

type Serial struct {
	Name string
	// Port  *serial.Port
	Flags   byte
	Port    io.ReadWriteCloser
	buffer  []byte
	dataLen int
	state   int
	timeout time.Time
}

var crc8Table = MakeTable(0x07)

func OpenSerialPort(name string) (comm *Serial, err error) {
	comm = &Serial{Name: name, buffer: make([]byte, 0, 1024)}
	// comm = NewSerial()

	config := &serial.Config{
		Name: name,
		// Baud: 115200,
		Baud: 9600, // must be the same as the Arduino
		// ReadTimeout: 1,
		Size: 8,
	}

	if comm.Port, err = serial.OpenPort(config); err != nil {
		return nil, err
	}

	return comm, nil
}

func (c *Serial) TxLogKeyboard(debug uint8) error {
	return c.Write([]byte{LOG_LEVEL, 2, byte(debug)})
}

func (c *Serial) TxLogDebug(debug uint8) error {
	return c.Write([]byte{LOG_LEVEL, 1, byte(debug)})
}

func (c *Serial) Write(b []byte) error {
	var buf = make([]byte, len(b)+3)
	buf[0] = BeginMsg
	buf[1] = byte(len(b))
	n := copy(buf[2:], b)
	buf[2+n] = Checksum(buf[:2+n], crc8Table)
	if n, err := c.Port.Write(buf); n != len(buf) || err != nil {
		fmt.Println("error writing serial", err)
	}
	// c.Port.Flush()
	return nil
}

func (h *Serial) resetBuffer(s string) (int, error) {
	dumpBuffer(h.buffer)
	h.state = stateMarker
	h.buffer = h.buffer[:0]
	h.timeout = time.Time{}
	return 0, fmt.Errorf("%s: %w", s, ErrMsgInvalid)
}

func dumpBuffer(b []byte) {
	if len(b) > 0 {
		for _, s := range strings.Split(string(b), "\n") {
			s = strings.Trim(s, "\n")
			if len(s) > 0 {
				slog.Info("arduino: " + s)
			}
		}
	}
}

func (h *Serial) Read(b []byte) (n int, err error) {
	// read a single char at the time
	// TODO: optimise this with a buffered io
	h.buffer = h.buffer[:0]
	for {
		if !h.timeout.IsZero() && time.Now().After(h.timeout) {
			return h.resetBuffer("rx timeout")
		}

		// read additional characters
		// return error if buffer is full
		// and we don't have a marker
		if len(h.buffer) >= cap(h.buffer) {
			return h.resetBuffer("buffer full")
		}

		var buf = []byte{0x00}
		n, err := h.Port.Read(buf[:])
		if err != nil {
			return 0, err
		}
		if n != 1 {
			return h.resetBuffer("error in read")
		}
		h.buffer = append(h.buffer, buf...)

		switch h.state {
		case stateMarker:
			if buf[0] != BeginMsg {
				continue
			}
			if len(h.buffer) > 1 {
				dumpBuffer(h.buffer[:len(h.buffer)-1])
				h.buffer = h.buffer[:1] // reset buffer in case there is previous data
				h.buffer[0] = BeginMsg
			}
			h.state = stateLen
			h.timeout = time.Now().Add(time.Second * 3) // 3 seconds to rx msg
			continue

		case stateLen:
			if buf[0] == 0 || buf[0] == 0xff {
				return h.resetBuffer("invalid len")
			}
			if int(buf[0]) > cap(b) || int(buf[0]) > cap(h.buffer)-3 {
				return h.resetBuffer("invalid msg len")
			}
			h.dataLen = int(buf[0])
			h.state = stateData
			continue

		default: // data
			if len(h.buffer) < h.dataLen+3 { // add header + checksum
				h.timeout = time.Now().Add(time.Second * 3) // 3 seconds to rx msg
				continue
			}

			cs := Checksum(h.buffer[:2+h.dataLen], crc8Table)
			if buf[0] != cs {
				slog.Error("invalid checksum", slog.Int("checksum", int(buf[0])), slog.Int("wanted", int(cs)))
				return h.resetBuffer("invalid checksum")
			}

			// return the full msg to the caller
			n := copy(b, h.buffer[2:2+h.dataLen]) // skip header and checksum
			h.state = stateMarker
			h.buffer = h.buffer[:0]
			return n, nil
		}
	}
}

func (c *Serial) Close() error {
	return c.Port.Close() // close() the serial , not interface
}
