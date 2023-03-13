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
		name     string
		fields   fields
		args     args
		wantNMsg int
		wantErr  bool
	}{
		{name: "frame", args: args{b: []byte{BeginMsg, EndMsg, BeginMsg, 0x1, EndMsg}}, wantNMsg: 2, wantErr: false},
		{name: "invalid frame", args: args{b: []byte{EndMsg, BeginMsg, 0x1, EndMsg}}, wantNMsg: 2, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &Serial{
				Name: "/dev/testserial",
				Port: bytes.NewBuffer(nil),
			}
			msg := [32]byte{}
			c.Port.Write(tt.args.b)

			for i := 0; i < tt.wantNMsg; i++ {
				_, err := c.Read(msg[:])
				if (err != nil) != tt.wantErr {
					t.Errorf("Serial.Read() error = %v, wantErr %v", err, tt.wantErr)
					return
				}
			}
		})
	}
}
