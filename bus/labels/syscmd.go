package labels

import "github.com/irai/fshub/bus/codec"

// System command records: what a unit of a system (a COM radio head, a
// transponder page, an autopilot control panel) wants its system set to.
// Every unit of the system sends its copy; the gateway takes the primary's
// and the other units adopt a copy with a newer version, so they all show
// the same thing (panels/avsys).

// SysVersion orders the changes to a system's state: a counter, then the
// bus address of the unit where the change was made. Zero is "no change
// yet".
type SysVersion struct {
	N      uint32
	Origin uint8
}

// Flags of a system command record. Never reuse a bit.
const (
	// SysPrimary: the sender was its system's primary when the gateway last
	// said. A new gateway keeps that unit as the primary.
	SysPrimary uint8 = 1 << 0
)

func (v SysVersion) append(w *codec.Writer, flags uint8) {
	w.U32(v.N)
	w.U8(v.Origin)
	w.U8(flags)
}

func readSysVersion(r *codec.Reader) (v SysVersion, flags uint8) {
	v.N = r.U32()
	v.Origin = r.U8()
	return v, r.U8()
}

// RadioCmdRec is COM_CMD and NAV_CMD: a radio's frequencies in kHz (0 not
// known).
type RadioCmdRec struct {
	ActiveKHz, StandbyKHz uint32
	Ver                   SysVersion
	Flags                 uint8
}

func (v RadioCmdRec) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.U32(v.ActiveKHz)
	w.U32(v.StandbyKHz)
	v.Ver.append(&w, v.Flags)
	return w.B
}

func DecodeRadioCmd(b []byte) (v RadioCmdRec) {
	r := codec.NewReader(b)
	v.ActiveKHz, v.StandbyKHz = r.U32(), r.U32()
	v.Ver, v.Flags = readSysVersion(&r)
	return v
}

// XpdrCmdRec is XPDR_CMD. Code is the four octal digits read as a decimal
// number (1200); Mode is an fs.TransponderState* value, empty when not
// known; Ident counts the presses of IDENT, so a repeated or lost frame
// never idents twice.
type XpdrCmdRec struct {
	Code  uint16
	Mode  string
	Ident uint8
	Ver   SysVersion
	Flags uint8
}

func (v XpdrCmdRec) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.U16(v.Code)
	w.Str(v.Mode)
	w.U8(v.Ident)
	v.Ver.append(&w, v.Flags)
	return w.B
}

func DecodeXpdrCmd(b []byte) (v XpdrCmdRec) {
	r := codec.NewReader(b)
	v.Code = r.U16()
	v.Mode = r.Str()
	v.Ident = r.U8()
	v.Ver, v.Flags = readSysVersion(&r)
	return v
}

// Autopilot modes, as bits of APCmdRec.Modes. Never reuse a bit.
const (
	APModeMaster uint16 = 1 << 0 // autopilot engaged
	APModeFD     uint16 = 1 << 1 // flight director
	APModeHDG    uint16 = 1 << 2 // heading select
	APModeNAV    uint16 = 1 << 3
	APModeAPR    uint16 = 1 << 4
	APModeALT    uint16 = 1 << 5 // altitude hold
	APModeVS     uint16 = 1 << 6
	APModeFLC    uint16 = 1 << 7 // flight level change (IAS hold with pitch)
)

// APCmdRec is AP_CMD: what an autopilot control panel asks for. The modes
// are what its keys select; the references are the heading bug, the
// selected altitude, vertical speed and airspeed.
type APCmdRec struct {
	Modes      uint16
	HeadingDeg uint16 // magnetic, 0..359
	AltitudeFt int32
	VSFPM      int32
	IASKt      uint16
	Ver        SysVersion
	Flags      uint8
}

func (v APCmdRec) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.U16(v.Modes)
	w.U16(v.HeadingDeg)
	w.I32(v.AltitudeFt)
	w.I32(v.VSFPM)
	w.U16(v.IASKt)
	v.Ver.append(&w, v.Flags)
	return w.B
}

func DecodeAPCmd(b []byte) (v APCmdRec) {
	r := codec.NewReader(b)
	v.Modes, v.HeadingDeg = r.U16(), r.U16()
	v.AltitudeFt, v.VSFPM = r.I32(), r.I32()
	v.IASKt = r.U16()
	v.Ver, v.Flags = readSysVersion(&r)
	return v
}

// Settings of a flight control system the APMode* bits do not cover, as
// bits of APSharedRec.Extra. Never reuse a bit.
const (
	APExtraStandby uint8 = 1 << 0 // on, with no mode and the servos released (the System 50's STB); APModeMaster is clear
	APExtraREV     uint8 = 1 << 1 // with APModeAPR: a back course, needle sensing reversed
	APExtraGPSS    uint8 = 1 << 2 // GPS steering selected in place of the heading bug, in heading mode
)

// APSharedRec is AP_SHARED: the settings of a flight control system, which
// all the units of its AP system take (panels/avsys APShare). Modes are the
// engaged APMode* bits. A reference is 0 when its mode is not engaged;
// AltitudeFt is the altitude held, not the selected one. Turn is the turn
// knob's position in clicks. The heading bug and the selected altitude are
// the aircraft's (AP_STATE). Engaged is the version in which the autopilot
// was last switched on, and so the unit it was switched on at (Origin): the
// gateway makes that unit the primary.
type APSharedRec struct {
	Modes      uint16
	Extra      uint8
	Turn       int16
	AltitudeFt int32
	VSFPM      int32
	IASKt      uint16
	Ver        SysVersion
	Flags      uint8
	Engaged    SysVersion
}

func (v APSharedRec) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.U16(v.Modes)
	w.U8(v.Extra)
	w.I16(v.Turn)
	w.I32(v.AltitudeFt)
	w.I32(v.VSFPM)
	w.U16(v.IASKt)
	v.Ver.append(&w, v.Flags)
	w.U32(v.Engaged.N)
	w.U8(v.Engaged.Origin)
	return w.B
}

func DecodeAPShared(b []byte) (v APSharedRec) {
	r := codec.NewReader(b)
	v.Modes, v.Extra, v.Turn = r.U16(), r.U8(), r.I16()
	v.AltitudeFt, v.VSFPM = r.I32(), r.I32()
	v.IASKt = r.U16()
	v.Ver, v.Flags = readSysVersion(&r)
	v.Engaged.N, v.Engaged.Origin = r.U32(), r.U8()
	return v
}
