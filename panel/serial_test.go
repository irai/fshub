package panel

import (
	"bufio"
	"bytes"
	"io"
	"testing"
	"time"
)

func bigArray(n int) []byte {
	a := make([]byte, n)
	for i := 0; i < n; i++ {
		a[i] = 0x03
	}
	return a
}

type testPort struct {
	port io.ReadWriter
}

func (c *testPort) SetReadtimeout(d time.Duration)   {}
func (h *testPort) Write(b []byte) (int, error)      { return h.port.Write(b) }
func (h *testPort) Read(b []byte) (n int, err error) { return h.port.Read(b) }
func (h *testPort) Close() error                     { return nil }

var _ Transport = (*testPort)(nil)

func testSerialTransport() *SerialTransport {
	comm := &SerialTransport{Name: "test", buffer: make([]byte, 0, 1024)}
	comm._p = nil
	comm.P = &testPort{port: bytes.NewBuffer(nil)}
	comm.reader = bufio.NewReader(comm.P)
	return comm
}

func TestSerial_Read(t *testing.T) {
	type args struct {
		b []byte
	}
	tests := []struct {
		name    string
		args    args
		want    []byte
		wantErr bool
	}{
		{name: "normal frame", args: args{b: []byte("pot,1,0,23\n")}, want: []byte("pot,1,0,23"), wantErr: false},
		{name: "broken frame", args: args{b: []byte{}}, want: []byte(""), wantErr: true},
		{name: "empty frame", args: args{b: []byte("\n")}, want: []byte(""), wantErr: false},
		{name: "two messages", args: args{b: []byte("pot,1,0,23\npot,1,0")}, want: []byte("pot,1,0,23"), wantErr: false},
		{name: "second message", args: args{b: []byte("")}, want: []byte("pot,1,0"), wantErr: false},
		{name: "long incomplete", args: args{b: bigArray(1024 * 5)}, want: nil, wantErr: true},
	}
	c := testSerialTransport()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := c.Write(tt.args.b); err != nil {
				t.Errorf("Serial.Write() error = %v", err)
				return
			}

			msg := make([]byte, 128)
			n, err := c.Read(msg[:])
			if (err != nil) != tt.wantErr {
				t.Errorf("Serial.Read() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if err != nil {
				return
			}
			if n != len(tt.want) {
				t.Errorf("Serial.Read() got = %v, wantN %v", n, len(tt.want))
				return
			}
			if !bytes.Equal(msg[:n], tt.want) {
				t.Errorf("Serial.Read() got = %v, want %v", msg[:n], tt.want)
			}
		})
	}
}
