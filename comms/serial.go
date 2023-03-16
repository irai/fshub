package comms

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/tarm/serial"
)

var ErrMsgTooShort error = errors.New("message too short")
var ErrMsgTooLong error = errors.New("message too long")
var ErrMsgInvalid error = errors.New("message invalid")

const (
	BeginMsg = 0xAA
	EndMsg   = 0xBB
)

type Serial struct {
	Name   string
	port   *serial.Port
	Port   io.ReadWriter
	buffer [1024]byte
	count  int
	head   int
}

func OpenSerialPort(name string) (comm *Serial, err error) {
	comm = &Serial{Name: name}

	config := &serial.Config{
		Name: name,
		// Baud: 115200,
		Baud: 9600, // must be the same as the Arduino
		// ReadTimeout: 1,
		Size: 8,
	}

	if comm.port, err = serial.OpenPort(config); err != nil {
		return nil, fmt.Errorf("failed to open %s: %w", name, err)
	}
	comm.Port = comm.port

	return comm, nil
}

func (c *Serial) Write(b []byte) error {
	var buf = make([]byte, len(b)+2)
	buf[0] = BeginMsg
	buf[1] = byte(len(b))
	copy(buf[2:], b)
	fmt.Println("writing message ", buf)
	c.port.Write(buf)
	c.port.Flush()
	return nil
}

func findMarker(b []byte, start int, end int, mark byte) (int, bool) {
	// TODO: need to skip 0xAA in the data
	for i := start; i < end; i++ {
		if b[i] == mark {
			return i, true
		}
	}
	return 0, false
}

func (c *Serial) Read(b []byte) (n int, err error) {
	var ok bool
	marker := 0
	for {
		if marker, ok = findMarker(c.buffer[:], c.head, c.count, BeginMsg); ok {
			if marker != c.head { // error if frame does not start with marker
				n = copy(b, c.buffer[c.head:marker])
				c.head = marker
				for _, s := range strings.Split(string(b[:n]), "\n") {
					if s != "" {
						fmt.Printf("arduino rx: '%s' bytes=%v\n", s[:len(s)-1], []byte(s))
					}
				}

				return n, ErrMsgInvalid
			}
			if marker+1 < c.count { // do we have a len field?
				n = int(c.buffer[marker+1])
				if marker+2+n <= c.count {
					break
				}
			}
		}

		// return error if buffer is full
		// and we don't have a marker
		if c.count >= len(c.buffer) {
			c.head = 0
			c.count = 0
			return 0, ErrMsgTooLong
		}

		if n, err = c.Port.Read(c.buffer[c.count:]); err != nil {
			return 0, err
		}
		c.count = c.count + n
	}

	if n > 0 {
		n = copy(b, c.buffer[marker+2:marker+2+n])
		// fmt.Printf("new msg count=%d head=%d %v\n", c.count, c.head, b[0:n])
	}
	c.head = marker + 2 + n
	if c.head >= c.count { // reset buffer offset if empty
		c.count = 0
		c.head = 0
	}
	return n, nil
}

func (c *Serial) Close() error {
	return c.port.Close() // close() the serial , not interface
}
