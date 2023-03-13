package comms

import (
	"bytes"
	"io"
	"testing"
)

func bigArray(n int) []byte {
	a := make([]byte, n)
	for i := 0; i < n; i++ {
		a[i] = 0x03
	}
	return a
}

func TestSerial_Read(t *testing.T) {
	type fields struct {
		Name   string
		Port   io.ReadWriteCloser
		buffer [1024]byte
		count  int
		head   int
	}
	type args struct {
		b []byte
	}
	tests := []struct {
		name    string
		fields  fields
		args    args
		wantN   int
		wantErr bool
	}{
		{name: "normal frame", args: args{b: []byte{BeginMsg, 2, 100, 200}}, wantN: 2, wantErr: false},
		{name: "first frame", args: args{b: []byte{BeginMsg, 0, BeginMsg, 1, 100, BeginMsg, 0x02, 0x03, 0x03}}, wantN: 0, wantErr: false},
		{name: "second frame", args: args{b: []byte{}}, wantN: 1, wantErr: false},
		{name: "third frame", args: args{b: []byte{}}, wantN: 2, wantErr: false},
		{name: "invalid frame : too short", args: args{b: []byte{BeginMsg, 0x3, 0x01, 0x02, BeginMsg, 0x01, 0xcc, BeginMsg, 0x00}}, wantN: 3, wantErr: false},
		{name: "broken frame", args: args{b: []byte{}}, wantN: 2, wantErr: true},
		{name: "empty frame", args: args{b: []byte{}}, wantN: 0, wantErr: false},
		{name: "EOF", args: args{b: []byte{}}, wantN: 0, wantErr: true},
		{name: "normal frame", args: args{b: []byte{BeginMsg, 2, 100, 200}}, wantN: 2, wantErr: false},
		{name: "invalid frame : no header", args: args{b: bigArray(1024)}, wantN: 0, wantErr: true},
		// {name: "invalid frame : read the rest", args: args{b: []byte{}}, wantN: 0, wantErr: true},
		{name: "normal frame", args: args{b: []byte{BeginMsg, 2, 100, 200}}, wantN: 2, wantErr: false},
	}
	c := &Serial{
		Name: "/dev/testserial",
		Port: bytes.NewBuffer(nil),
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg := [32]byte{}
			c.Port.Write(tt.args.b)

			n, err := c.Read(msg[:])
			if (err != nil) != tt.wantErr {
				t.Errorf("Serial.Read() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			if n != tt.wantN {
				t.Errorf("Serial.Read() got = %v, wantN %v", n, tt.wantN)
				return
			}
		})
	}
}
