package msfs

import (
	"testing"

	"github.com/irai/fshub/fs"
)

func TestModularElectrics(t *testing.T) {
	tests := []struct {
		name          string
		in            fs.Airframe
		batV, totalA  float64
		wantV, wantBA float64
	}{
		// MSFS 2024 Dakota, alternator off line: legacy variables read 0
		{"battery only", fs.Airframe{}, 25.7, 52.4, 25.7, -52.4},
		// legacy electrics report the bus and battery themselves
		{"legacy", fs.Airframe{BusVolts: 28.2, AltAmps: 30, BatAmps: 1.5}, 25.7, 28.5, 28.2, 1.5},
		// alternator carries the load, battery idle
		{"alternator", fs.Airframe{AltAmps: 30}, 25.7, 30, 25.7, 0},
	}
	for _, tt := range tests {
		got := modularElectrics(tt.in, tt.batV, tt.totalA)
		if got.BusVolts != tt.wantV || got.BatAmps != tt.wantBA {
			t.Errorf("%s: volts %v amps %v, want %v %v", tt.name, got.BusVolts, got.BatAmps, tt.wantV, tt.wantBA)
		}
	}
}
