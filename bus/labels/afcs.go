package labels

import "github.com/irai/fshub/bus/codec"

// Servo axes, as bits of ServoCmdRec.Engage and ServoStatusRec.Engaged.
// Like the real GFC 600, the autopilot computer is split: the flight control
// system (the GFC panel) works out the modes and the flight director, and
// the servos on the gateway hold the attitude it asks for. Never reuse a
// bit.
const (
	AxisRoll  uint8 = 1 << 0 // aileron: hold BankDeg
	AxisPitch uint8 = 1 << 1 // elevator: hold PitchDeg
	AxisYaw   uint8 = 1 << 2 // rudder: yaw damper
	AxisTrim  uint8 = 1 << 3 // pitch autotrim: unload the elevator onto the trim
)

// ServoCmdRec is SERVO_CMD: what the engaged flight control system asks the
// servos to hold. It is resent at least 10 times a second; the servos
// release the controls when it stops.
type ServoCmdRec struct {
	Engage   uint8   // Axis* bits to drive; 0 releases every axis
	BankDeg  float32 // right bank positive
	PitchDeg float32 // nose up positive
	// MaxRollRate is the fastest the bank may change, degrees per second
	// (0 = the servo's default).
	MaxRollRate float32
	// MaxPitchRate is the fastest the pitch may change, degrees per second
	// (0 = the servo's default).
	MaxPitchRate float32
	// Primary, added in protocol 1.5: the sender was its AP system's
	// primary when the gateway last said (panels/avsys). A new gateway
	// keeps that unit as the primary.
	Primary bool
}

func (v ServoCmdRec) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.U8(v.Engage)
	w.F32(v.BankDeg)
	w.F32(v.PitchDeg)
	w.F32(v.MaxRollRate)
	w.F32(v.MaxPitchRate)
	w.Bool(v.Primary)
	return w.B
}

func DecodeServoCmd(b []byte) (v ServoCmdRec) {
	r := codec.NewReader(b)
	v.Engage = r.U8()
	v.BankDeg, v.PitchDeg = r.F32(), r.F32()
	v.MaxRollRate, v.MaxPitchRate = r.F32(), r.F32()
	v.Primary = r.Bool()
	return v
}

// Servo faults (ServoStatusRec.Fault). Never reuse a number.
const (
	ServoOK          uint8 = 0
	ServoStale       uint8 = 1 // SERVO_CMD stopped arriving: released
	ServoUnsupported uint8 = 2 // the simulator can't move the controls
	ServoSimAP       uint8 = 3 // the simulator's own autopilot came on: released
	ServoLimits      uint8 = 4 // the attitude went past the servo's limits: released
	ServoNoData      uint8 = 5 // no attitude from the simulator: released
)

// ServoStatusRec is SERVO_STATUS: what the servos on the gateway are doing.
// Surface positions are -1..1: aileron right wing down, elevator nose up,
// rudder nose right and trim nose up positive.
type ServoStatusRec struct {
	Supported bool  // the simulator can move the controls
	Engaged   uint8 // Axis* bits being driven now
	Fault     uint8 // the last Servo* fault; ServoOK once engaged again
	Aileron   float32
	Elevator  float32
	Rudder    float32
	Trim      float32
	// TrimRunning is -1 or 1 while autotrim moves the trim nose down or up.
	TrimRunning int8
	// ElevatorLoad is the part of the elevator the trim has not taken yet,
	// -1..1: a load held for long means the trim can't keep up (a
	// mistrim).
	ElevatorLoad float32
}

func (v ServoStatusRec) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.Bool(v.Supported)
	w.U8(v.Engaged)
	w.U8(v.Fault)
	w.F32(v.Aileron)
	w.F32(v.Elevator)
	w.F32(v.Rudder)
	w.F32(v.Trim)
	w.U8(uint8(v.TrimRunning))
	w.F32(v.ElevatorLoad)
	return w.B
}

func DecodeServoStatus(b []byte) (v ServoStatusRec) {
	r := codec.NewReader(b)
	v.Supported = r.Bool()
	v.Engaged, v.Fault = r.U8(), r.U8()
	v.Aileron, v.Elevator, v.Rudder, v.Trim = r.F32(), r.F32(), r.F32(), r.F32()
	v.TrimRunning = int8(r.U8())
	v.ElevatorLoad = r.F32()
	return v
}

// StickRec is STICK: the hand flight controls of the Demo Aircraft
// window (fshub.flightctl), flying the aircraft without the autopilot. With
// AxisRoll the sim panel's servos hold BankDeg; with PitchHold they hold
// PitchDeg (1.12); with AxisPitch and no PitchHold the elevator stays at
// Elevator. An axis goes back to the pilot when nothing holds it or the
// label stops arriving. The autopilot comes first: while its
// SERVO_CMD drives any axis, the stick is ignored.
type StickRec struct {
	Axes     uint8   // AxisRoll and AxisPitch bits held by hand; 0 lets go
	BankDeg  float32 // bank to hold, right positive
	Elevator float32 // -1..1, nose up positive

	// Since 1.12. PitchHold is not in Axes, whose AxisPitch bit means the
	// elevator position: an older sim panel then leaves the pitch alone.
	PitchHold bool
	PitchDeg  float32 // pitch attitude to hold, nose up positive
}

func (v StickRec) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.U8(v.Axes)
	w.F32(v.BankDeg)
	w.F32(v.Elevator)
	w.Bool(v.PitchHold)
	w.F32(v.PitchDeg)
	return w.B
}

func DecodeStick(b []byte) (v StickRec) {
	r := codec.NewReader(b)
	v.Axes = r.U8()
	v.BankDeg, v.Elevator = r.F32(), r.F32()
	v.PitchHold, v.PitchDeg = r.Bool(), r.F32()
	return v
}

// AFCSStateRec is AFCS_STATE: a flight control system's state as the
// displays show it. Mode fields hold the annunciation text ("HDG", "GPS",
// "ALTS", "VS"); empty is none.
type AFCSStateRec struct {
	AP, YD, FD bool
	// Lateral and vertical modes, active and armed. A second armed
	// vertical mode is possible (ALTS and GP).
	LatActive, LatArmed            string
	VertActive, VertArm1, VertArm2 string
	FDBank, FDPitch                float32 // flight director command, degrees
	SelAltFt                       int32   // in ALT the altitude held, in ALTS the one captured, else the selected altitude (which is AP_STATE's and AP_CMD's)
	VSRefFPM                       int32   // VS reference
	IASRefKt                       float32 // IAS reference
	PitchRefDeg                    float32 // PIT reference
	// Alert is a short annunciation ("AP" after a disconnect), empty when
	// none, at AlertLevel; it flashes while Flash is set.
	Alert      string
	AlertLevel uint8 // AlertCaution (amber) or AlertWarning (red)
	Flash      bool
	// Message is the controller's message line ("MAXSPEED", "AP FAIL"),
	// empty when none.
	Message string
	// LatFlash and VertFlash flash the active mode: it just changed
	// without the pilot asking (a capture or a reversion).
	LatFlash, VertFlash bool
}

// AFCSStateRec.AlertLevel values.
const (
	AlertNone    uint8 = 0
	AlertCaution uint8 = 1
	AlertWarning uint8 = 2
)

func (v AFCSStateRec) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.Bool(v.AP)
	w.Bool(v.YD)
	w.Bool(v.FD)
	for _, s := range [...]string{v.LatActive, v.LatArmed, v.VertActive, v.VertArm1, v.VertArm2} {
		w.Str(s)
	}
	w.F32(v.FDBank)
	w.F32(v.FDPitch)
	w.I32(v.SelAltFt)
	w.I32(v.VSRefFPM)
	w.F32(v.IASRefKt)
	w.F32(v.PitchRefDeg)
	w.Str(v.Alert)
	w.U8(v.AlertLevel)
	w.Bool(v.Flash)
	w.Str(v.Message)
	w.Bool(v.LatFlash)
	w.Bool(v.VertFlash)
	return w.B
}

func DecodeAFCSState(b []byte) (v AFCSStateRec) {
	r := codec.NewReader(b)
	v.AP, v.YD, v.FD = r.Bool(), r.Bool(), r.Bool()
	v.LatActive, v.LatArmed = r.Str(), r.Str()
	v.VertActive, v.VertArm1, v.VertArm2 = r.Str(), r.Str(), r.Str()
	v.FDBank, v.FDPitch = r.F32(), r.F32()
	v.SelAltFt, v.VSRefFPM = r.I32(), r.I32()
	v.IASRefKt, v.PitchRefDeg = r.F32(), r.F32()
	v.Alert = r.Str()
	v.AlertLevel = r.U8()
	v.Flash = r.Bool()
	v.Message = r.Str()
	v.LatFlash, v.VertFlash = r.Bool(), r.Bool()
	return v
}
