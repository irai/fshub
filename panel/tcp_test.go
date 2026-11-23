package panel

import (
	"bufio"
	"bytes"
	"testing"
)

func testTCPTransport() *TCPTransport {
	comm := &TCPTransport{}
	comm._p = nil
	comm.P = &testPort{port: bytes.NewBuffer(nil)}
	comm.reader = bufio.NewReader(comm.P)
	return comm
}

func TestTCP_Read(t *testing.T) {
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
		// Read skips blank lines, so a lone newline leaves nothing to read
		{name: "empty frame", args: args{b: []byte("\n")}, want: nil, wantErr: true},
		{name: "two messages", args: args{b: []byte("pot,1,0,23\npot,1,0")}, want: []byte("pot,1,0,23"), wantErr: false},
		{name: "second message", args: args{b: []byte("")}, want: []byte("pot,1,0"), wantErr: false},
		{name: "long incomplete", args: args{b: bigArray(1024 * 5)}, want: nil, wantErr: true},
	}
	c := testTCPTransport()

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
