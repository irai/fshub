package simconnect

import "testing"

func TestSimConnectSocket_Connect(t *testing.T) {
	type args struct {
		address string
	}
	tests := []struct {
		name    string
		args    args
		wantErr bool
	}{
		// {name: "TestConnect", args: args{address: "127.0.0.1:48447"}, wantErr: false},
		// {name: "TestConnect", args: args{address: "192.168.1.108:500"}, wantErr: false},
		{name: "TestConnect", args: args{address: "127.0.0.1:500"}, wantErr: false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s, err := Open(tt.name, tt.args.address)
			if err != nil {
				t.Errorf("SimConnectSocket.Connect() error = %v, wantErr %v", err, tt.wantErr)
				return
			}
			defer s.Close()
			b := make([]byte, 1024)
			message, err := s.GetNextDispatch(b)
			if err != nil {
				t.Errorf("SimConnectSocket.GetNextDispatch() error = %v", err)
			}
			if message.Type() != RECV_ID_OPEN {
				t.Errorf("SimConnectSocket.GetNextDispatch() error = %v", message.Type())
			}
			msg := MessageToRecvOpen(message)
			if msg.ApplicationName != "KittyHawk" {
				t.Errorf("SimConnectSocket.GetNextDispatch() invalid application name = %v", msg.ApplicationName)
			}
			proto := protos[KittyHawk]
			if msg.SimConnectVersionMajor != proto.Major || msg.SimConnectVersionMinor != proto.Minor {
				t.Errorf("SimConnectSocket.GetNextDispatch() invalid simconnect version = %v", msg)
			}

		})
	}
}
