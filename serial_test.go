package fshub

import (
	"bytes"
	"io"
	"testing"
)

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
		{name: "first frame", args: args{b: []byte{BeginMsg, EndMsg, BeginMsg, 0x1, EndMsg, BeginMsg, 0x01, 0x02, EndMsg}}, wantN: 0, wantErr: false},
		{name: "second frame", args: args{b: []byte{}}, wantN: 1, wantErr: false},
		{name: "third frame", args: args{b: []byte{}}, wantN: 2, wantErr: false},
		{name: "invalid frame : missing end", args: args{b: []byte{BeginMsg, 0x1, BeginMsg, EndMsg}}, wantN: 2, wantErr: false},
		{name: "invalid frame : missing begin", args: args{b: []byte{EndMsg, BeginMsg, 0x1, EndMsg, BeginMsg, 0x04, EndMsg}}, wantN: 1, wantErr: true},
		{name: "invalid frame : catchup", args: args{b: []byte{}}, wantN: 1, wantErr: false},
		{name: "invalid frame : catchup 2", args: args{b: []byte{}}, wantN: 1, wantErr: false},
		{name: "EOF", args: args{b: []byte{}}, wantN: 0, wantErr: true},
		{name: "invalid frame : no markes", args: args{b: []byte{0, 1, 2, 3, 4, 5}}, wantN: 1, wantErr: false},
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
