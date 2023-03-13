package fshub

import (
	"testing"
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
		// TODO: Add test cases.
		{name: "button", args: args{buf: []byte{BUTTON, 0x24, 0x01, 0xff, 0xdd}}, wantErr: false},
		{name: "switch", args: args{buf: []byte{SWITCH, 0x23, 0x00, 0xff, 0xdd}}, wantErr: false},
		{name: "pot", args: args{buf: []byte{POT, 0x55, 0x22, 0x33, 0xdd}}, wantErr: false},
		{name: "rotatory plus", args: args{buf: []byte{ROTARY, 0x66, 1, 0xff, 0xdd}}, wantErr: false},
		{name: "rotatory minus", args: args{buf: []byte{ROTARY, 0x66, 255, 0xff, 0xdd}}, wantErr: false},
		{name: "sync err ", args: args{buf: []byte{SYNC, 0x66, 255, 0xff, 0xdd}}, wantErr: true},
		{name: "sync ok", args: args{buf: SyncMsg}, wantErr: false},
		{name: "button short", args: args{buf: []byte{BUTTON, 0x24, 0x01, 0xff}}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := ProcessMsg(tt.args.buf); (err != nil) != tt.wantErr {
				t.Errorf("processMsg() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
