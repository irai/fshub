package lan

import (
	"bytes"
	"encoding/binary"
	"encoding/gob"
	"net"
)

type TCPMessenger struct {
	Address string
	Conn    net.Conn
}

func Connect(address string) (m *TCPMessenger, err error) {
	m = &TCPMessenger{Address: address}
	m.Conn, err = net.Dial("tcp", m.Address)
	if err != nil {
		return nil, err
	}
	return m, nil
}

func (m *TCPMessenger) Close() error {
	return m.Conn.Close()
}

// implement io.Writer
func (m *TCPMessenger) Write(b []byte) (n int, err error) {
	length := uint16(len(b))
	err = binary.Write(m.Conn, binary.BigEndian, length)
	if err != nil {
		return 0, err
	}
	return m.Conn.Write(b)
}

// implement io.Reader
func (m *TCPMessenger) Read(b []byte) (n int, err error) {
	// Read the length of the message
	var length uint16
	err = binary.Read(m.Conn, binary.BigEndian, &length)
	if err != nil {
		return 0, err
	}
	return m.Conn.Read(b)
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
	return &TCPMessenger{Conn: conn}, nil
}

// Send transmits the given map.
func (h *TCPMessenger) Send(m map[string]interface{}) error {
	var buffer bytes.Buffer
	encoder := gob.NewEncoder(&buffer)

	if err := encoder.Encode(m); err != nil {
		return err
	}

	_, err := h.Conn.Write(buffer.Bytes())
	return err
}

// Receive a map.
func (h *TCPMessenger) Receive() (map[string]interface{}, error) {
	b := make([]byte, 1024)

	n, err := h.Conn.Read(b)
	if err != nil {
		return nil, err
	}

	var m map[string]interface{}
	buffer := bytes.NewBuffer(b[:n])
	decoder := gob.NewDecoder(buffer)

	if err := decoder.Decode(&m); err != nil {
		return nil, err
	}

	return m, nil
}
