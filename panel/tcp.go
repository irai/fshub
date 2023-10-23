package panel

import (
	"bufio"
	"io"
	"net"
	"strings"
	"time"

	"github.com/irai/fshub/fs"
)

// TCPTransport implements Transport interface for TCP connections
type TCPTransport struct {
	Address string
	P       io.ReadWriteCloser // interface so we can test
	_p      net.Conn
	reader  *bufio.Reader
}

var _ Transport = (*TCPTransport)(nil)

func AcceptTCP(fs2020Handler fs.FlightSimulatorInterface, ln net.Listener) (panel *Panel, err error) {
	conn, err := ln.Accept()
	if err != nil {
		return nil, err
	}
	h := &TCPTransport{_p: conn}
	h.reader = bufio.NewReader(h._p)
	h.P = h._p

	panel, err = identify(fs2020Handler, h)
	if err != nil {
		conn.Close()
		return nil, err
	}
	panel.PortName = conn.RemoteAddr().String()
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

func (m *TCPTransport) Read(b []byte) (n int, err error) {
	message, err := m.reader.ReadString('\n')
	if err != nil {
		return
	}
	message = strings.TrimSpace(message)
	if len(message) > len(b) {
		err = ErrTooLong
	}
	n = copy(b, []byte(message))
	return n, err
}
