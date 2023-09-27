package panel

import (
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
		Name string
		Port io.ReadWriteCloser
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
		{name: "normal frame", args: args{b: []byte("pot,1,0,23\n")}, wantN: 10, wantErr: false},
		{name: "broken frame", args: args{b: []byte{}}, wantN: 0, wantErr: true},
		{name: "empty frame", args: args{b: []byte("\n")}, wantN: 0, wantErr: false},
		{name: "long incomplete", args: args{b: []byte("pot,1,0,23\npot,1,0")}, wantN: 10, wantErr: false},
	}
	c := DebugSerialPort()

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg := [32]byte{}
			if _, err := c.Port.Write(tt.args.b); err != nil {
				t.Errorf("Serial.Write() error = %v", err)
				return

			}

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
