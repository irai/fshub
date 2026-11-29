package avsys

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
)

// The states that travel in a command label, one per function, with the
// simulator's read-back of each.

// readbackMaxAge is how old the simulator's labels may be and still be
// followed.
const readbackMaxAge = 5 * time.Second

func readback(port bus.Port, l labels.Label) ([]byte, bool) {
	s, ok := port.Latest(l, 0)
	if !ok || s.Status != bus.Normal || time.Since(s.At) > readbackMaxAge {
		return nil, false
	}
	return s.Rec, true
}

// ParseKHz reads a simulator frequency string ("122.750") as kHz, 0 when it
// is not one.
func ParseKHz(s string) int {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil || v <= 0 {
		return 0
	}
	return int(math.Round(v * 1000))
}

// Radio is a COM or NAV radio's state: frequencies in kHz, 0 not known.
type Radio struct{ Active, Standby int }

// Radio fields.
const (
	RadioActive uint32 = 1 << iota
	RadioStandby
)

// Diff implements State.
func (r Radio) Diff(o Radio) (m uint32) {
	if r.Active != o.Active {
		m |= RadioActive
	}
	if r.Standby != o.Standby {
		m |= RadioStandby
	}
	return m
}

// Merge implements State.
func (r Radio) Merge(rb Radio, hold uint32) Radio {
	if hold&RadioActive == 0 && rb.Active != 0 {
		r.Active = rb.Active
	}
	if hold&RadioStandby == 0 && rb.Standby != 0 {
		r.Standby = rb.Standby
	}
	return r
}

func flags(primary bool) uint8 {
	if primary {
		return labels.SysPrimary
	}
	return 0
}

func sysVersion(v Version) labels.SysVersion {
	return labels.SysVersion{N: v.N, Origin: uint8(v.Origin)}
}

func versionOf(v labels.SysVersion) Version { return Version{N: v.N, Origin: bus.Addr(v.Origin)} }

func encodeRadio(r Radio, v Version, primary bool) []byte {
	return labels.RadioCmdRec{ActiveKHz: uint32(max(0, r.Active)), StandbyKHz: uint32(max(0, r.Standby)), Ver: sysVersion(v), Flags: flags(primary)}.Append(nil)
}

// DecodeRadio reads COM_CMD or NAV_CMD.
func DecodeRadio(b []byte) (Radio, Version) {
	r := labels.DecodeRadioCmd(b)
	return Radio{Active: int(r.ActiveKHz), Standby: int(r.StandbyKHz)}, versionOf(r.Ver)
}

// ComReadback is COM n as the simulator reports it (COM_NAV).
func ComReadback(port bus.Port, n int) (Radio, bool) {
	rec, ok := readback(port, labels.ComNav)
	if !ok {
		return Radio{}, false
	}
	r := labels.DecodeComNav(rec)
	switch n {
	case 1:
		return Radio{ParseKHz(r.Com1A), ParseKHz(r.Com1S)}, true
	case 2:
		return Radio{ParseKHz(r.Com2A), ParseKHz(r.Com2S)}, true
	}
	return Radio{}, false
}

// NavReadback is NAV n as the simulator reports it (COM_NAV).
func NavReadback(port bus.Port, n int) (Radio, bool) {
	rec, ok := readback(port, labels.ComNav)
	if !ok {
		return Radio{}, false
	}
	r := labels.DecodeComNav(rec)
	switch n {
	case 1:
		return Radio{ParseKHz(r.Nav1A), ParseKHz(r.Nav1S)}, true
	case 2:
		return Radio{ParseKHz(r.Nav2A), ParseKHz(r.Nav2S)}, true
	}
	return Radio{}, false
}

// ComStep steps a COM frequency (kHz) n whole MHz or n 25 kHz channels.
// Like the simulators, each wraps on its own: the MHz within 118 to 136,
// the channel within the MHz.
func ComStep(khz, n int, whole bool) int {
	if khz <= 0 {
		return khz
	}
	m, k := khz/1000, khz%1000
	if whole {
		m = 118 + ((m-118+n)%19+19)%19
	} else {
		k = (((k/25+n)%40 + 40) % 40) * 25
	}
	return m*1000 + k
}

// NavStep steps a NAV frequency (kHz) n whole MHz (108 to 117) or n 50 kHz
// channels, each wrapping on its own.
func NavStep(khz, n int, whole bool) int {
	if khz <= 0 {
		return khz
	}
	m, k := khz/1000, khz%1000
	if whole {
		m = 108 + ((m-108+n)%10+10)%10
	} else {
		k = (((k/50+n)%20 + 20) % 20) * 50
	}
	return m*1000 + k
}

// Xpdr is the transponder's state. Code is the four octal digits read as a
// decimal number (1200). Mode is an fs.TransponderState* value, empty when
// not known. Ident counts presses of IDENT; the simulator does not report
// it.
type Xpdr struct {
	Code  int
	Mode  string
	Ident uint8
}

// Xpdr fields.
const (
	XpdrCode uint32 = 1 << iota
	XpdrMode
	XpdrIdent
)

// Diff implements State.
func (x Xpdr) Diff(o Xpdr) (m uint32) {
	if x.Code != o.Code {
		m |= XpdrCode
	}
	if x.Mode != o.Mode {
		m |= XpdrMode
	}
	if x.Ident != o.Ident {
		m |= XpdrIdent
	}
	return m
}

// Merge implements State. The ident count is never read back.
func (x Xpdr) Merge(rb Xpdr, hold uint32) Xpdr {
	if hold&XpdrCode == 0 {
		x.Code = rb.Code
	}
	if hold&XpdrMode == 0 && rb.Mode != "" {
		x.Mode = rb.Mode
	}
	return x
}

func encodeXpdr(x Xpdr, v Version, primary bool) []byte {
	return labels.XpdrCmdRec{Code: uint16(max(0, min(7777, x.Code))), Mode: x.Mode, Ident: x.Ident, Ver: sysVersion(v), Flags: flags(primary)}.Append(nil)
}

// DecodeXpdr reads XPDR_CMD.
func DecodeXpdr(b []byte) (Xpdr, Version) {
	r := labels.DecodeXpdrCmd(b)
	return Xpdr{Code: int(r.Code), Mode: r.Mode, Ident: r.Ident}, versionOf(r.Ver)
}

// XpdrReadback is the transponder as the simulator reports it (XPDR). The
// simulators have one.
func XpdrReadback(port bus.Port, n int) (Xpdr, bool) {
	rec, ok := readback(port, labels.Xpdr)
	if !ok || n != 1 {
		return Xpdr{}, false
	}
	r := labels.DecodeXpdr(rec)
	code, err := strconv.Atoi(strings.TrimSpace(r.Code))
	if err != nil {
		return Xpdr{}, false
	}
	return Xpdr{Code: code, Mode: r.State}, true
}

// StepDigit steps one digit of a transponder code by n, each digit
// wrapping 0 to 7. Digit 1 is the ones, as the simulators number them.
func StepDigit(code, digit, n int) int {
	if digit < 1 || digit > 4 {
		return code
	}
	p := 1
	for i := 1; i < digit; i++ {
		p *= 10
	}
	d := code / p % 10
	nd := ((d+n)%8 + 8) % 8
	return code + (nd-d)*p
}

// APCtl is the state of an autopilot's controls: the modes its keys select
// (labels.APMode* bits) and the references.
type APCtl struct {
	Modes    uint16
	Heading  int // heading bug, magnetic, 0..359
	Altitude int // selected altitude, ft
	VS       int // selected vertical speed, fpm
	IAS      int // selected airspeed, kt
}

// APCtl fields: the low 16 bits are the mode bits themselves.
const (
	APHeading uint32 = 1 << (16 + iota)
	APAltitude
	APVS
	APIAS
)

// Diff implements State.
func (a APCtl) Diff(o APCtl) (m uint32) {
	m = uint32(a.Modes ^ o.Modes)
	if a.Heading != o.Heading {
		m |= APHeading
	}
	if a.Altitude != o.Altitude {
		m |= APAltitude
	}
	if a.VS != o.VS {
		m |= APVS
	}
	if a.IAS != o.IAS {
		m |= APIAS
	}
	return m
}

// Merge implements State.
func (a APCtl) Merge(rb APCtl, hold uint32) APCtl {
	h := uint16(hold)
	a.Modes = a.Modes&h | rb.Modes&^h
	if hold&APHeading == 0 {
		a.Heading = rb.Heading
	}
	if hold&APAltitude == 0 {
		a.Altitude = rb.Altitude
	}
	if hold&APVS == 0 {
		a.VS = rb.VS
	}
	if hold&APIAS == 0 {
		a.IAS = rb.IAS
	}
	return a
}

func encodeAPCtl(a APCtl, v Version, primary bool) []byte {
	return labels.APCmdRec{Modes: a.Modes, HeadingDeg: uint16(((a.Heading % 360) + 360) % 360), AltitudeFt: int32(a.Altitude),
		VSFPM: int32(a.VS), IASKt: uint16(max(0, a.IAS)), Ver: sysVersion(v), Flags: flags(primary)}.Append(nil)
}

// DecodeAPCtl reads AP_CMD.
func DecodeAPCtl(b []byte) (APCtl, Version) {
	r := labels.DecodeAPCmd(b)
	return APCtl{Modes: r.Modes, Heading: int(r.HeadingDeg), Altitude: int(r.AltitudeFt), VS: int(r.VSFPM), IAS: int(r.IASKt)}, versionOf(r.Ver)
}

// APStateModes are the modes of the aircraft's own autopilot (AP_STATE) as
// control bits.
func APStateModes(a labels.APStateRec) (m uint16) {
	for _, b := range []struct {
		on  bool
		bit uint16
	}{
		{a.Master, labels.APModeMaster}, {a.FDActive, labels.APModeFD}, {a.HeadingHold, labels.APModeHDG}, {a.NavHold, labels.APModeNAV},
		{a.ApproachHold, labels.APModeAPR}, {a.AltitudeHold, labels.APModeALT}, {a.VsHold, labels.APModeVS}, {a.FLC, labels.APModeFLC},
	} {
		if b.on {
			m |= b.bit
		}
	}
	return m
}

// AFCSModes are a flight control system's modes (AFCS_STATE) as control
// bits. Its lateral modes GPS, VOR, LOC and VAPP are NAV; an approach
// (VAPP, or a glideslope or glidepath armed or active) is APR; IAS is FLC.
func AFCSModes(s labels.AFCSStateRec) (m uint16) {
	if s.AP {
		m |= labels.APModeMaster
	}
	if s.FD {
		m |= labels.APModeFD
	}
	switch s.LatActive {
	case "HDG":
		m |= labels.APModeHDG
	case "NAV", "GPS", "VOR", "LOC":
		m |= labels.APModeNAV
	case "VAPP":
		m |= labels.APModeNAV | labels.APModeAPR
	}
	switch s.VertActive {
	case "ALT":
		m |= labels.APModeALT
	case "VS":
		m |= labels.APModeVS
	case "IAS":
		m |= labels.APModeFLC
	case "GS", "GP":
		m |= labels.APModeAPR
	}
	for _, a := range []string{s.VertArm1, s.VertArm2} {
		if a == "GS" || a == "GP" {
			m |= labels.APModeAPR
		}
	}
	return m
}

// APCReadback is what the controls of AP n show: the modes of the flight
// control system flying AP n, or of the aircraft's own autopilot when there
// is none, and the references the aircraft keeps (AP_STATE).
func APCReadback(port bus.Port, n int) (APCtl, bool) {
	rec, ok := readback(port, labels.APState)
	if !ok || n != 1 {
		return APCtl{}, false
	}
	a := labels.DecodeAPState(rec)
	out := APCtl{Modes: APStateModes(a), Heading: int(a.HeadingLock) % 360, Altitude: int(a.AltitudeTarget), VS: int(a.VerticalHoldLock),
		IAS: int(math.Round(float64(a.AirspeedTarget)))}
	if st, ok := ActiveAFCS(port, n); ok {
		out.Modes = AFCSModes(st)
	}
	return out, true
}

// ActiveAFCS returns the state of the flight control system flying AP n:
// AP n's active unit, while it sends AFCS_STATE.
func ActiveAFCS(port bus.Port, n int) (labels.AFCSStateRec, bool) {
	src, ok := ActiveUnit(port, AP, n)
	if !ok {
		return labels.AFCSStateRec{}, false
	}
	s, ok := port.Latest(labels.AFCSState, src)
	if !ok || s.Status != bus.Normal || time.Since(s.At) > MaxAge(AP) {
		return labels.AFCSStateRec{}, false
	}
	return labels.DecodeAFCSState(s.Rec), true
}
