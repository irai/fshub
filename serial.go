package fshub

import (
	"fmt"
	"io"

	"github.com/tarm/serial"
)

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
	c.Port.Write([]byte{BeginMsg})
	c.Port.Write(b)
	c.Port.Write([]byte{EndMsg})
	return nil
}

func findMarker(b []byte, start int, end int, mark byte) (int, bool) {
	for i := start; i < end; i++ {
		if b[i] == mark {
			return i, true
		}
	}
	return 0, false
}

func (c *Serial) Read(b []byte) (n int, err error) {

	tail := 0
	ok := false
	for {
		if tail, ok = findMarker(c.buffer[:], c.head, c.count, EndMsg); ok {
			break
		}
		if n, err = c.Port.Read(c.buffer[c.count:]); err != nil {
			return 0, err
		}
		c.count = c.count + n
		if c.count >= len(c.buffer) {
			c.head = 0
			c.count = 0
			return 0, ErrMsgTooLong
		}
	}

	n = tail - c.head - 1
	head := 0
	if head, ok = findMarker(c.buffer[:], c.head, c.count, BeginMsg); !ok || head != c.head || n < 0 {
		n = copy(b, c.buffer[c.head:tail+1])
		c.head = tail + 1
		return n, ErrMsgInvalid
	}

	if n > 0 {
		n = copy(b, c.buffer[head+1:tail])
	}
	c.head = tail + 1
	return n, nil
}

/*
	for {
		n = 0
		// process bytes in buffer before reading from serial
		if c.head < c.count {
			if c.buffer[c.head] != BeginMsg {
				n = findMarker(c.buffer[c.head:c.count], BeginMsg)
				copy(b, c.buffer[c.head:c.head+n])
				c.head = c.head + n
				return c.count, ErrMsgInvalid
			}
			c.head++
			tail = -1
			for i := c.head; i < c.count; i++ {
				if c.buffer[i] == EndMsg {
					tail = i
					break
				}
				n++
			}
			if tail != -1 { // found the end tag?
				if n > 0 { // don't copy empty messages
					n = copy(b, c.buffer[c.head:tail])
				}
				c.head = c.head + n + 1
				return n, nil
			}
		}

		// in case the buffer is full and no Begin/End markers
		if c.count >= len(c.buffer) {
			c.count = 0
			c.head = 0
			return 0, ErrMsgTooLong
		}
		if c.head >= c.count { // reset buffer if we consumed all bytes
			c.count = 0
			c.head = 0
		}
		if n, err = c.Port.Read(c.buffer[c.count:]); err != nil {
			return 0, err
		}
		c.count = c.count + n
	}
}
*/

func (c *Serial) Close() error {
	return c.port.Close() // close() the serial , not interface
}
