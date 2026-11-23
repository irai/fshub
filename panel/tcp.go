package panel

import (
	"bufio"
	"errors"
	"io"
	"net"
	"strings"
	"time"
)

// TCPTransport implements Transport interface for TCP connections
type TCPTransport struct {
	Address string
	P       io.ReadWriteCloser // interface so we can test
	_p      net.Conn
	reader  *bufio.Reader
}

var _ Transport = (*TCPTransport)(nil)

func (h *PanelCtxt) AcceptTCP() (panel *Panel, err error) {
	conn, err := h.ln.Accept()
	if err != nil {
		return nil, err
	}
	p := &TCPTransport{_p: conn}
	p.reader = bufio.NewReader(p._p)
	p.P = p._p

	panel, err = h.identify(p)
	if err != nil {
		conn.Close()
		return nil, err
	}
	panel.PortName = conn.RemoteAddr().String()
	panel.Id = panel.Name + ":" + panel.PortName
	h.setPanel(panel.Id, panel)
	return panel, nil
}

func OpenTCP(address string) (m *TCPTransport, err error) {
	m = &TCPTransport{Address: address}
	m._p, err = net.Dial("tcp", m.Address)
	if err != nil {
		return nil, err
	}
	m.reader = bufio.NewReader(m._p)
	return m, nil
}

func (m *TCPTransport) SetReadtimeout(d time.Duration) {
	if d <= 0 {
		m._p.SetReadDeadline(time.Time{})
		return
	}
	m._p.SetReadDeadline(time.Now().Add(d))
}

func (m *TCPTransport) Close() error {
	return m.P.Close()
}

func (m *TCPTransport) Write(b []byte) (n int, err error) {
	if n, err := m.P.Write(b); n != len(b) || err != nil {
		return n, err
	}
	if len(b) > 1 && b[len(b)-1] != '\n' {
		m.P.Write([]byte("\n"))
	}
	return n, nil
}

func (m *TCPTransport) mapError(err error) error {
	if errors.Is(err, net.ErrClosed) || errors.Is(err, io.EOF) {
		return ErrPortClosed
	}
	if strings.Contains(err.Error(), "use of closed network connection") {
		return ErrPortClosed
	}
	return err
}

func (m *TCPTransport) Read(b []byte) (n int, err error) {
	for {
		message, err := m.reader.ReadString('\n')
		if err != nil {
			return 0, m.mapError(err)
		}
		message = strings.TrimSpace(message)
		if message == "" {
			continue
		}
		if len(message) > len(b) {
			return 0, ErrTooLong
		}
		n = copy(b, []byte(message))
		return n, nil
	}
}

// Raw returns the connection's buffered reader and its writer (see
// SerialTransport.Raw).
func (m *TCPTransport) Raw() (*bufio.Reader, io.Writer) { return m.reader, m.P }
