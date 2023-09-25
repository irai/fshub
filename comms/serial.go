package comms

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"go.bug.st/serial"
)

var ErrMsgTooShort error = errors.New("message too short")
var ErrMsgTooLong error = errors.New("message too long")
var ErrMsgInvalid error = errors.New("message invalid")

const (
	Marker = 0xAA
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
	return h.port.Write(b)
}

func (h *debugPort) Read(b []byte) (n int, err error) {
	return h.port.Read(b)
}
func (h *debugPort) Close() error { return nil }

type Serial struct {
	Name string
	// Port  *serial.Port
	Flags   byte
	P       serial.Port
	Port    io.ReadWriteCloser
	buffer  []byte
	dataLen int
	state   int
	timeout time.Time
	reader  *bufio.Reader
}

var crc8Table = MakeTable(0x07)

func OpenSerialPort(name string) (comm *Serial, err error) {
	comm = &Serial{Name: name, buffer: make([]byte, 0, 1024)}

	config := &serial.Mode{
		// Baud: 115200,
		BaudRate: 9600, // must be the same as the Arduino
		// ReadTimeout: 1,
		DataBits: 8,
		StopBits: serial.OneStopBit,
	}

	if comm.P, err = serial.Open(name, config); err != nil {
		return nil, err
	}
	comm.Port = comm.P
	comm.reader = bufio.NewReader(comm.P)

	return comm, nil
}

func (c *Serial) Write(b []byte) error {
	if n, err := c.Port.Write(b); n != len(b) || err != nil {
		fmt.Println("error writing serial", err)
	}
	return nil
}

func (h *Serial) Read(b []byte) (n int, err error) {
	message, err := h.reader.ReadString('\n')
	if err != nil {
		return
	}

	// Trim any leading/trailing whitespace or newline characters.
	message = strings.TrimSpace(message)
	n = copy(b, []byte(message))
	return n, nil
}

func (c *Serial) Close() error {
	return c.Port.Close() // close() the underlying serial
}
