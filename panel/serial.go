package panel

import (
	"bufio"
	"errors"
	"log/slog"
	"strings"
	"time"

	"go.bug.st/serial"
)

var ErrMsgInvalid error = errors.New("message invalid")

type Serial struct {
	Name    string
	Flags   byte
	P       serial.Port
	buffer  []byte
	dataLen int
	state   int
	timeout time.Time
	reader  *bufio.Reader
}

func OpenSerialPort(name string) (comm *Serial, err error) {
	comm = &Serial{Name: name, buffer: make([]byte, 0, 1024)}

	config := &serial.Mode{
		BaudRate: 9600, // must be the same as the Arduino
		DataBits: 8,
		StopBits: serial.OneStopBit,
	}

	// sometimes serial.Open hangs forever on windows, so we use a timeout
	c := make(chan bool)
	go func() {
		comm.P, err = serial.Open(name, config)
		c <- true
	}()
	r := time.After(time.Second * 5)
	select {
	case <-c:
		if err != nil {
			return nil, err
		}
	case <-r:
		return nil, errors.New("timeout")
	}

	comm.reader = bufio.NewReader(comm.P)
	return comm, nil
}

func (c *Serial) Write(b []byte) (n int, err error) {
	if n, err := c.P.Write(b); n != len(b) || err != nil {
		slog.Error("serial write error", "port", c.Name, "error", err)
		return n, err
	}
	if b[len(b)-1] != '\n' {
		c.P.Write([]byte("\n"))
	}
	return n, nil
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
	return c.P.Close() // close() the underlying serial
}
