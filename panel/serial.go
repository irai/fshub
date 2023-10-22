package panel

import (
	"bufio"
	"errors"
	"io"
	"log/slog"
	"strings"
	"time"

	"github.com/irai/fshub/fs"
	"go.bug.st/serial"
	"go.bug.st/serial/enumerator"
)

var ErrMsgInvalid error = errors.New("message invalid")

type Transport interface {
	io.ReadWriteCloser
	SetReadtimeout(time.Duration)
}

// SerialTransport implements Transport interface for serial connections.
type SerialTransport struct {
	Name    string
	Flags   byte
	P       serial.Port
	buffer  []byte
	dataLen int
	state   int
	timeout time.Time
	reader  *bufio.Reader
}

var _ Transport = (*SerialTransport)(nil)

func AcceptSerial(fs2020Handler fs.FlightSimulatorInterface) (*Panel, error) {
	for {
		ports, err := enumerator.GetDetailedPortsList()
		if err != nil {
			return nil, err
		}

		for _, p := range ports {
			if e, found := serialPorts[p.Name]; found && e.retry.After(time.Now()) {
				continue
			}

			if !p.IsUSB {
				continue
			}

			slog.Debug("opening serial port", slog.String("port", p.Name), slog.Any("detais", p))
			comm, err := OpenSerialPort(p.Name)
			if err != nil {
				slog.Error("fail to open serial interface", slog.String("port", p.Name), slog.String("error", err.Error()))
				serialPorts[p.Name] = port{name: p.Name, retry: time.Now().Add(time.Second * 30), panel: nil}
				continue
			}
			slog.Debug("identifying serial port", slog.String("port", p.Name))
			panel, err := identify(fs2020Handler, comm)
			if err != nil {
				slog.Error("fail to get panel identifier", "port", p.Name, "error", err)
				comm.Close()
				serialPorts[p.Name] = port{name: p.Name, retry: time.Now().Add(time.Second * 30), panel: nil}
				continue
			}
			panel.PortName = p.Name
			return panel, nil
		}
		time.Sleep(time.Second * 5)
	}
}
func (c *SerialTransport) SetReadtimeout(d time.Duration) {
	c.P.SetReadTimeout(d)
}

func OpenSerialPort(name string) (comm *SerialTransport, err error) {
	comm = &SerialTransport{Name: name, buffer: make([]byte, 0, 1024)}

	config := &serial.Mode{
		// BaudRate: 115200, // ignored when using usb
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

func (c *SerialTransport) Write(b []byte) (n int, err error) {
	if n, err := c.P.Write(b); n != len(b) || err != nil {
		slog.Error("serial write error", "port", c.Name, "error", err)
		return n, err
	}
	if b[len(b)-1] != '\n' {
		c.P.Write([]byte("\n"))
	}
	return n, nil
}

func (h *SerialTransport) Read(b []byte) (n int, err error) {
	message, err := h.reader.ReadString('\n')
	if err != nil {
		return
	}

	// Trim any leading/trailing whitespace or newline characters.
	message = strings.TrimSpace(message)
	n = copy(b, []byte(message))
	return n, nil
}

func (c *SerialTransport) Close() error {
	return c.P.Close() // close() the underlying serial
}
