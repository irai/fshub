package comms

import "testing"

func TestPanel_IsValid(t *testing.T) {
	tests := []struct {
		name         string
		b            []byte
		panelName    string
		txcount      uint16
		rxcount      uint16
		txerrors     uint16
		rxerrors     uint16
		timeoutcount uint16
		wantErr      bool
	}{
		// TODO: Add test cases.
		{name: "test", b: []byte{0x05, 0x01, 0x00, 0x09, 0x54, 0x65, 0x73, 0x74, 0x50, 0x61, 0x6e, 0x65, 0x6c, 0x05, 0x00, 0x0e, 0x00, 0x1d, 0x00, 0x00, 0x00, 0x00, 0x00, 0x08},
			wantErr: false, panelName: "TestPanel",
			rxcount: 0x0e, txcount: 0x1d, timeoutcount: 0x08},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			panel := Panel(tt.b)
			if err := panel.IsValid(); (err != nil) != tt.wantErr {
				t.Errorf("Panel.IsValid() error = %v, wantErr %v", err, tt.wantErr)
			}
			if panel.Name() != tt.panelName {
				t.Errorf("Panel.invalid panel name  got= %v, want %v", panel.Name(), tt.panelName)
			}
			if panel.StatsRxCount() != tt.rxcount {
				t.Errorf("Panel.invalid rx count got= %v, want %v", panel.StatsRxCount(), tt.rxcount)
			}
			if panel.StatsTxCount() != tt.txcount {
				t.Errorf("Panel.invalid tx count got= %v, want %v", panel.StatsTxCount(), tt.txcount)
			}
			if panel.StatsRxErrors() != tt.rxerrors {
				t.Errorf("Panel.invalid rx errors count got= %v, want %v", panel.StatsRxErrors(), tt.rxerrors)
			}
			if panel.StatsTxErrors() != tt.txerrors {
				t.Errorf("Panel.invalid tx count got= %v, want %v", panel.StatsTxErrors(), tt.txerrors)
			}
			if panel.StatsTimeoutErrors() != tt.timeoutcount {
				t.Errorf("Panel.invalid timeout count got= %v, want %v", panel.StatsTimeoutErrors(), tt.timeoutcount)
			}

		})
	}
}
