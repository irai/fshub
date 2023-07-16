package lan

import (
	"encoding/binary"
	"net"
)

type TCPMessenger struct {
	Address string
	conn    net.Conn
}

func Connect(address string) (m *TCPMessenger, err error) {
	m = &TCPMessenger{Address: address}
	m.conn, err = net.Dial("tcp", m.Address)
	if err != nil {
		return nil, err
	}
	return m, nil
}

func (m *TCPMessenger) Close() error {
	return m.conn.Close()
}

// implement io.Writer
func (m *TCPMessenger) Write(b []byte) (n int, err error) {
	length := uint16(len(b))
	err = binary.Write(m.conn, binary.BigEndian, length)
	if err != nil {
		return 0, err
	}
	return m.conn.Write(b)
}

// implement io.Reader
func (m *TCPMessenger) Read(b []byte) (n int, err error) {
	// Read the length of the message
	var length uint16
	err = binary.Read(m.conn, binary.BigEndian, &length)
	if err != nil {
		return 0, err
	}
	return m.conn.Read(b)
}

type TCPListener struct {
	ln net.Listener
}

func Listen(address string) (m *TCPListener, err error) {
	ln, err := net.Listen("tcp", address)
	if err != nil {
		return nil, err
	}
	return &TCPListener{ln: ln}, nil
}

func (h *TCPListener) Close() error {
	return h.ln.Close()
}

func (h *TCPListener) Accept() (m *TCPMessenger, err error) {
	conn, err := h.ln.Accept()
	if err != nil {
		return nil, err
	}
	return &TCPMessenger{conn: conn}, nil
}
