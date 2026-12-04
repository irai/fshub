//go:build xplane

package xplane

import "testing"

// TestXPlane12_sendDREF writes datarefs to a running X-Plane. It needs
// X-Plane on this computer, so it runs only with the xplane build tag.
func TestXPlane12_sendDREF(t *testing.T) {
	type args struct {
		dataref string
		value   float32
	}
	tests := []struct {
		name    string
		args    args
		wantErr bool
	}{
		{name: "test", args: args{dataref: "sim/cockpit/autopilot/heading_mag", value: 90.0}, wantErr: false},
		{name: "parking brake", args: args{dataref: "sim/flightmodel/controls/parkbrake", value: 0}, wantErr: false},
	}

	h, err := NewXplane12Handler()
	if err != nil {
		t.Errorf("NewXplane() = %v, want %v", err, "not zero")
		return
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := h.sendDREF(tt.args.dataref, tt.args.value); (err != nil) != tt.wantErr {
				t.Errorf("XPlane12.sendDREF() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}
}
