package xplane

import (
	"testing"
	"time"

	"github.com/irai/fshub/fs"
)

func TestControlState(t *testing.T) {
	var v [numCtlRefs]float32
	v[ctlTheta], v[ctlPhi] = 5, -20
	v[ctlQ], v[ctlP], v[ctlR] = 2, -4, 3
	v[ctlSlip] = -4 // half the ball's travel, right (slip_deg is ball left positive)
	v[ctlIAS], v[ctlVS], v[ctlOnGround] = 110, -500, 1
	v[ctlElevator], v[ctlTrim], v[ctlServos] = 0.25, -0.5, 0
	at := time.Unix(100, 0)
	cs := controlState(v, at)
	if cs.PitchDeg != 5 || cs.BankDeg != -20 || cs.PitchRate != 2 || cs.RollRate != -4 || cs.YawRate != 3 {
		t.Errorf("attitude and rates %+v", cs)
	}
	if cs.SlipBall != 0.5 || cs.IASKt != 110 || cs.VSFPM != -500 || !cs.OnGround || cs.Elevator != 0.25 || cs.Trim != -0.5 || cs.SimAPOn || !cs.SampleTime.Equal(at) {
		t.Errorf("state %+v", cs)
	}
	v[ctlSlip] = 20
	if got := controlState(v, at).SlipBall; got != -1 {
		t.Errorf("ball past full scale: %v", got)
	}
}

func TestControlsValue(t *testing.T) {
	h := &XPlane12{}
	if h.controlsValue(varVVI.id, 1) {
		t.Error("took a core dataref")
	}
	// values before a subscription are not kept
	if !h.controlsValue(controlsRefs[ctlTheta].id, 3) || h.ctl.have[ctlTheta] {
		t.Error("stopped subscription kept a value")
	}
	h.ctl.pace.SetRate(fs.ControlsSlow)
	h.controlsValue(controlsRefs[ctlTheta].id, 3)
	if !h.ctl.have[ctlTheta] || h.ctl.val[ctlTheta] != 3 || h.ctl.at.IsZero() {
		t.Errorf("theta not stored: %v %v", h.ctl.val[ctlTheta], h.ctl.at)
	}
}
