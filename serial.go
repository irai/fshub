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

func findMarker(b []byte, mark byte) int {
	for i := 0; i < len(b); i++ {
		if b[i] == mark {
			return i
		}
	}
	return -1
}

func (c *Serial) Read(b []byte) (n int, err error) {
	for {
		n = 0
		// process bytes in buffer before reading from serial
		if c.head < c.count {
			if c.buffer[c.head] != BeginMsg {
				return c.count, ErrMsgInvalid
			}
			c.head++
			tail := -1
			for i := c.head; i < c.count; i++ {
				if c.buffer[i] == EndMsg {
					tail = i
					break
				}
				if c.buffer[i] == BeginMsg {
					return c.count, ErrMsgInvalid
				}
				n++
			}
			if tail != -1 { // found the end tag?
				if n > 0 { // don't copy empty messages
					n = copy(b, c.buffer[c.head:tail])
				}
				c.head = c.head + n + 1
				if c.head >= c.count { // reset buffer if we consumed all bytes
					c.count = 0
					c.head = 0
				}
				return n, nil
			}
		}

		if n, err = c.Port.Read(c.buffer[c.count:]); err != nil {
			return 0, err
		}
		c.count = c.count + n
		fmt.Println("count ", c.count)
	}
}

func (c *Serial) Close() error {
	return c.port.Close() // close() the serial , not interface
}
