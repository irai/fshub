package msfs

import (
	"encoding/binary"
	"math"
	"testing"
	"time"

	"github.com/irai/fshub/fs"
)

// TestControlStateSigns checks the MSFS block is turned into fs signs:
// MSFS pitch and bank are nose down and left wing down positive.
func TestControlStateSigns(t *testing.T) {
	vals := []float64{
		-5,   // PLANE PITCH DEGREES: 5 nose up
		-20,  // PLANE BANK DEGREES: 20 right
		-2,   // BODY X: 2 deg/s pitch up
		3,    // BODY Y: 3 deg/s yaw right
		-4,   // BODY Z: 4 deg/s roll right
		63.5, // ball, position 128: half right
		110, 500, 0,
		0.25, -0.1, 1,
	}
	b := make([]byte, len(vals)*8)
	for i, v := range vals {
		binary.LittleEndian.PutUint64(b[i*8:], math.Float64bits(v))
	}
	at := time.Unix(100, 0)
	cs, ok := varsToControlState(b, at)
	if !ok {
		t.Fatal("block not read")
	}
	if cs.PitchDeg != 5 || cs.BankDeg != 20 || cs.PitchRate != 2 || cs.YawRate != 3 || cs.RollRate != 4 {
		t.Errorf("attitude and rates %+v", cs)
	}
	if cs.SlipBall != 0.5 || cs.IASKt != 110 || cs.VSFPM != 500 || cs.OnGround || cs.Elevator != 0.25 || cs.Trim != -0.1 || !cs.SimAPOn || !cs.SampleTime.Equal(at) {
		t.Errorf("state %+v", cs)
	}
	if _, ok := varsToControlState(b[:40], at); ok {
		t.Error("short block read")
	}
}

func TestAxisEventValue(t *testing.T) {
	tests := []struct {
		axis int
		v    float64
		want int32
	}{
		{fs.AxisElevator, 1, -16383}, // nose up is stick back
		{fs.AxisElevator, -0.5, 8192},
		{fs.AxisAileron, 1, -16383}, // checked live: positive rolls left
		{fs.AxisRudder, -2, 16383},  // clamped; positive yaws left
		{fs.AxisTrim, 0, 0},
	}
	for _, tt := range tests {
		if got := axisEventValue(tt.axis, tt.v); got != tt.want {
			t.Errorf("axis %d %v: %d, want %d", tt.axis, tt.v, got, tt.want)
		}
	}
}
