package fs

import (
	"testing"

	"github.com/irai/fshub/comms"
)

func Test_processMsg(t *testing.T) {
	type args struct {
		buf []byte
	}
	tests := []struct {
		name    string
		args    args
		wantErr bool
	}{
		{name: "button", args: args{buf: []byte{comms.BUTTON, 0x24, 0x01}}, wantErr: false},
		{name: "switch", args: args{buf: []byte{comms.SWITCH, 0x23, 0x00}}, wantErr: false},
		{name: "pot", args: args{buf: []byte{comms.POT, 0x55, 0x22, 0x33}}, wantErr: false},
		{name: "rotatory plus", args: args{buf: []byte{comms.ROTARY, 0x66, 1}}, wantErr: false},
		{name: "rotatory minus", args: args{buf: []byte{comms.ROTARY, 0x66, 255}}, wantErr: false},
		{name: "sync err ", args: args{buf: []byte{comms.SYNC, 0x66, 255}}, wantErr: true},
		{name: "sync ok", args: args{buf: comms.SyncMsg}, wantErr: false},
		// {name: "button short", args: args{buf: []byte{comms.BUTTON, 0x24, 0x01}}, wantErr: true},
	}
	fs, _ := NewFlightSimulator()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := fs.G1000.ProcessMsg(tt.args.buf); (err != nil) != tt.wantErr {
				t.Errorf("processMsg() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
