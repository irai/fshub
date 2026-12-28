package panel

import (
	"bufio"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"time"

	"go.bug.st/serial"
	"go.bug.st/serial/enumerator"
)

var ErrMsgInvalid error = errors.New("message invalid")
var ErrTooLong error = errors.New("message too long")
var ErrTimeout error = errors.New("timeout")

type Transport interface {
	io.ReadWriteCloser
	SetReadtimeout(time.Duration)
}

// SerialTransport implements Transport interface for serial connections.
type SerialTransport struct {
	Name   string
	Flags  byte
	P      io.ReadWriteCloser // interface so we can test
	_p     serial.Port
	buffer []byte
	reader *bufio.Reader
}

var _ Transport = (*SerialTransport)(nil)

func (h *PanelCtxt) AcceptSerial() (*Panel, error) {
	for {
		if h.isShutdown() {
			return nil, ErrPanelShutdown
		}
		ports, err := enumerator.GetDetailedPortsList()
		if err != nil {
			return nil, err
		}
		h.forgetGonePorts(ports)

		for _, p := range ports {
			if h.portInUse(p.Name) {
				continue
			}

			if !isPanelPort(p) || isExcluded(p.Name) {
				continue
			}

			slog.Debug("opening serial port", slog.String("port", p.Name), slog.Any("detais", p))
			comm, err := OpenSerialPort(p.Name)
			if err != nil {
				h.portFailed(p.Name, "panel: cannot open serial port; will retry quietly", err)
				continue
			}
			panel, err := h.identify(comm)
			if err != nil {
				comm.Close()
				h.portFailed(p.Name, "panel: serial port is not an fshub panel; will retry quietly", err)
				continue
			}
			panel.PortName = p.Name
			panel.Id = panel.Name + ":" + panel.PortName
			return h.register(panel)
		}
		time.Sleep(time.Second * 5)
	}
}

// Only failed ports have a retry deadline. A connected port stays
// reserved until its panel closes.
func (h *PanelCtxt) portInUse(name string) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	e := h.serialPortInUse[name]
	return e.panel != nil || e.retry.After(time.Now())
}

// picoVID is the Raspberry Pi USB vendor id. Every fshub hardware panel is
// a Pico (CSV or native fsbus firmware), and every Pico firmware reports it.
const picoVID = "2E8A"

// isPanelPort reports whether a serial port can be an fshub panel. The
// scanner opens only these: opening a port takes it from the program that
// owns it and resets most Arduino-based boards (RealSimGear, GPS units), so
// other USB serial devices are never touched.
func isPanelPort(p *enumerator.PortDetails) bool {
	return p.IsUSB && strings.EqualFold(p.VID, picoVID)
}

// portFailed records a failed port and retries it in 30 s, since a panel
// can be slow to boot. It logs the failure once per port and error: other
// USB serial devices (a GPS, a modem) fail every retry and would fill the
// log.
func (h *PanelCtxt) portFailed(name, msg string, err error) {
	reason := err.Error()
	h.mu.Lock()
	prev := h.serialPortInUse[name]
	h.serialPortInUse[name] = port{name: name, retry: time.Now().Add(30 * time.Second), lastErr: reason}
	h.mu.Unlock()

	if prev.lastErr != reason {
		slog.Warn(msg, "port", name, "error", err)
	} else {
		slog.Debug(msg, "port", name, "error", err)
	}
}

// forgetGonePorts drops failed ports that were unplugged, so a device
// plugged in again is tried and logged afresh.
func (h *PanelCtxt) forgetGonePorts(ports []*enumerator.PortDetails) {
	present := make(map[string]bool, len(ports))
	for _, p := range ports {
		present[p.Name] = true
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for name, e := range h.serialPortInUse {
		if e.panel == nil && !present[name] {
			delete(h.serialPortInUse, name)
		}
	}
}

func (c *SerialTransport) SetReadtimeout(d time.Duration) {
	c._p.SetReadTimeout(d)
}

func OpenSerialPort(name string) (comm *SerialTransport, err error) {
	var conn serial.Port
	config := &serial.Mode{
		// BaudRate: 115200, // ignored when using usb
		DataBits: 8,
		StopBits: serial.OneStopBit,
	}

	// sometimes serial.Open hangs forever on windows, so we use a timeout
	c := make(chan bool)
	go func() {
		conn, err = serial.Open(name, config)
		c <- true
	}()
	r := time.After(time.Second * 5)
	select {
	case <-c:
		if err != nil {
			return nil, err
		}
	case <-r:
		return nil, ErrTimeout
	}

	comm = &SerialTransport{Name: name, buffer: make([]byte, 0, 1024)}
	comm._p = conn
	comm.P = timeoutReader{conn}
	comm.reader = bufio.NewReader(comm.P)
	return comm, nil
}

// timeoutReader turns a serial read timeout, which the serial package
// reports as 0 bytes and no error, into ErrTimeout. Without it bufio
// retries an empty read 100 times, so identify held a silent port for
// 100 s instead of 1 s.
type timeoutReader struct{ io.ReadWriteCloser }

func (t timeoutReader) Read(b []byte) (int, error) {
	n, err := t.ReadWriteCloser.Read(b)
	if n == 0 && err == nil && len(b) > 0 {
		return 0, ErrTimeout
	}
	return n, err
}

func (c *SerialTransport) Close() error {
	return c.P.Close() // close() the underlying serial
}

func (c *SerialTransport) mapError(err error) error {
	if strings.Contains(err.Error(), "Port has been closed") {
		return ErrPortClosed
	}
	return err
}

func (c *SerialTransport) Write(b []byte) (n int, err error) {
	if n, err := c.P.Write(b); n != len(b) || err != nil {
		slog.Error("serial write error", "port", c.Name, "error", err)
		return n, err
	}
	if len(b) > 1 && b[len(b)-1] != '\n' {
		c.P.Write([]byte("\n"))
	}
	return n, nil
}

func (h *SerialTransport) Read(b []byte) (n int, err error) {
	message, err := h.reader.ReadString('\n')
	if err != nil {
		return 0, h.mapError(err)
	}

	// Trim any leading/trailing whitespace or newline characters.
	message = strings.TrimSpace(message)
	if len(message) > len(b) {
		err = ErrTooLong
	}
	n = copy(b, []byte(message))
	return n, err
}

// Raw returns the port's buffered reader and its writer, for links that
// switch from CSV lines to binary framing after identify (native fsbus
// panels).
func (c *SerialTransport) Raw() (*bufio.Reader, io.Writer) { return c.reader, c.P }

var (
	excludedMu sync.Mutex
	excluded   = map[string]bool{}
)

// ExcludePort keeps the panel scanner off a serial port that another
// adapter owns (a MobiFlight board).
func ExcludePort(name string) {
	excludedMu.Lock()
	excluded[strings.ToUpper(name)] = true
	excludedMu.Unlock()
}

func isExcluded(name string) bool {
	excludedMu.Lock()
	defer excludedMu.Unlock()
	return excluded[strings.ToUpper(name)]
}

// OpenRaw opens a serial port for an adapter that speaks its own protocol.
func OpenRaw(name string, baud int) (io.ReadWriteCloser, error) {
	return serial.Open(name, &serial.Mode{BaudRate: baud, DataBits: 8, StopBits: serial.OneStopBit})
}
