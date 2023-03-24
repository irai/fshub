package main

import (
	"testing"

	"github.com/irai/fshub/comms"
	"github.com/irai/fshub/fs"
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
		{name: "button", args: args{buf: []byte{byte(comms.BUTTON), 0x24, 0x01}}, wantErr: false},
		{name: "switch", args: args{buf: []byte{byte(comms.SWITCH), 0x23, 0x00}}, wantErr: false},
		{name: "pot", args: args{buf: []byte{byte(comms.POT), 0x55, 0x22, 0x33}}, wantErr: false},
		{name: "rotatory plus", args: args{buf: []byte{byte(comms.ROTARY), 0x66, 1}}, wantErr: false},
		{name: "rotatory minus", args: args{buf: []byte{byte(comms.ROTARY), 0x66, 255}}, wantErr: false},
		{name: "sync err ", args: args{buf: []byte{byte(comms.SYNC), 0x66, 255}}, wantErr: false},
		// {name: "sync ok", args: args{buf: byte(comms.SyncMsg)}, wantErr: false},
		// {name: "button short", args: args{buf: []byte{comms.BUTTON, 0x24, 0x01}}, wantErr: true},
	}
	h, _ := fs.NewFlightSimulator()
	panel := fs.NewDummyPanel(h)
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := processMsg(panel, tt.args.buf); (err != nil) != tt.wantErr {
				t.Errorf("processMsg() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
