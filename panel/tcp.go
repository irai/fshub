package panel

import (
	"bufio"
	"net"
	"strings"
	"time"

	"github.com/irai/fshub/fs"
)

// TCPTransport implements Transport interface for TCP connections
type TCPTransport struct {
	Address string
	Conn    net.Conn
	reader  *bufio.Reader
}

var _ Transport = (*TCPTransport)(nil)

func AcceptTCP(fs2020Handler fs.FlightSimulatorInterface, ln net.Listener) (panel *Panel, err error) {
	conn, err := ln.Accept()
	if err != nil {
		return nil, err
	}
	h := &TCPTransport{Conn: conn}
	h.reader = bufio.NewReader(h.Conn)

	panel, err = identify(fs2020Handler, h)
	if err != nil {
		conn.Close()
		return nil, err
	}
	panel.PortName = conn.RemoteAddr().String()
	return panel, nil
}

func Connect(address string) (m *TCPTransport, err error) {
	m = &TCPTransport{Address: address}
	m.Conn, err = net.Dial("tcp", m.Address)
	if err != nil {
		return nil, err
	}
	m.reader = bufio.NewReader(m.Conn)
	return m, nil
}

func (m *TCPTransport) SetReadtimeout(d time.Duration) {
	if d <= 0 {
		m.Conn.SetReadDeadline(time.Time{})
		return
	}
	m.Conn.SetReadDeadline(time.Now().Add(d))
}

func (m *TCPTransport) Close() error {
	return m.Conn.Close()
}

func (m *TCPTransport) Write(b []byte) (n int, err error) {
	if n, err := m.Conn.Write(b); n != len(b) || err != nil {
		return n, err
	}
	if b[len(b)-1] != '\n' {
		m.Conn.Write([]byte("\n"))
	}
	return n, nil
}

func (m *TCPTransport) Read(b []byte) (n int, err error) {
	message, err := m.reader.ReadString('\n')
	if err != nil {
		return
	}
	message = strings.TrimSpace(message)
	n = copy(b, []byte(message))
	return n, nil
}
