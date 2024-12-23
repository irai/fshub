package fs

import (
	"reflect"
	"testing"
)

func TestRadio_ToMsg(t *testing.T) {
	tests := []struct {
		name string
		ap   Radio
	}{
		{"empty", Radio{}},
		{"full", Radio{
			ComName:          "com",
			Com1ActiveFreq:   "123.1",
			Com1StandbyFreq:  "123.1",
			Com2ActiveFreq:   "123.1",
			Com2StandbyFreq:  "123.1",
			Transponder:      "1234",
			TransponderState: "off",
			NavName:          "nav",
			Nav1ActiveFreq:   "222.22",
			Nav1StandbyFreq:  "333.33",
			Nav2ActiveFreq:   "444.44",
			Nav2StandbyFreq:  "555.55",
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			msg := tt.ap.ToMsg()
			ap2 := FromMsgRadio(msg)
			if !reflect.DeepEqual(ap2, tt.ap) {
				t.Errorf("Radio.ToMsg() = %v, want %v", ap2, tt.ap)
			}
		})
	}
}
