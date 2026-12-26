package labels

import "github.com/irai/fshub/bus/codec"

// Record tags used inside label and command frames.
const (
	TagValue uint16 = 1 // the label's fixed-layout record
	TagItem  uint16 = 2 // a repeated item (engines, legs, alerts)
)

// Each record type has Append (encode the value, appending to b) and a
// Decode function. Fields are only ever added at the end; Decode of an
// older, shorter value leaves the new fields at their zero value.

// GPSPositionRec is GPS_POSITION.
type GPSPositionRec struct {
	Lat, Lon float64
	// AltFt is the GPS altitude: feet above mean sea level, whatever the
	// altimeter setting. Gateways before 2026-12-22 sent the indicated
	// altitude here.
	AltFt     float32
	GSKt      float32
	TrackTrue float32
	Fix       bool
	// SampleMs is when the simulator sent this sample, in milliseconds on
	// the producer's clock (Unix time). 0: unknown, use the time received.
	// Only differences between samples of one producer mean anything:
	// hosts' clocks differ. Displays use it to interpolate smoothly.
	SampleMs uint64
	// Integrity, added in protocol 1.6: what the receiver says about its
	// own position. Flags are GPSIntegrity* bits; without GPSIntegrityKnown
	// (an older sender) readers do not monitor integrity. HPLm and VPLm are
	// the horizontal and vertical protection levels in metres.
	Integrity  uint8
	HPLm, VPLm float32
}

// GPSPositionRec.Integrity bits. Never reuse a bit.
const (
	GPSIntegrityKnown uint8 = 1 << 0 // the sender reports integrity
	GPSIntegritySBAS  uint8 = 1 << 1 // SBAS corrections are in use
)

func (v GPSPositionRec) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.F64(v.Lat)
	w.F64(v.Lon)
	w.F32(v.AltFt)
	w.F32(v.GSKt)
	w.F32(v.TrackTrue)
	w.Bool(v.Fix)
	w.U64(v.SampleMs)
	w.U8(v.Integrity)
	w.F32(v.HPLm)
	w.F32(v.VPLm)
	return w.B
}

func DecodeGPSPosition(b []byte) (v GPSPositionRec) {
	r := codec.NewReader(b)
	v.Lat, v.Lon = r.F64(), r.F64()
	v.AltFt, v.GSKt, v.TrackTrue = r.F32(), r.F32(), r.F32()
	v.Fix = r.Bool()
	v.SampleMs = r.U64()
	v.Integrity = r.U8()
	v.HPLm, v.VPLm = r.F32(), r.F32()
	return v
}

// AttitudeRec is ATTITUDE.
type AttitudeRec struct {
	Pitch, Roll     float32
	HeadingMag      float32
	HeadingTrue     float32
	TurnRate        float32
	TurnCoordinator float32
	SampleMs        uint64 // as GPSPositionRec.SampleMs
}

func (v AttitudeRec) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.F32(v.Pitch)
	w.F32(v.Roll)
	w.F32(v.HeadingMag)
	w.F32(v.HeadingTrue)
	w.F32(v.TurnRate)
	w.F32(v.TurnCoordinator)
	w.U64(v.SampleMs)
	return w.B
}

func DecodeAttitude(b []byte) (v AttitudeRec) {
	r := codec.NewReader(b)
	v.Pitch, v.Roll, v.HeadingMag, v.HeadingTrue = r.F32(), r.F32(), r.F32(), r.F32()
	v.TurnRate, v.TurnCoordinator = r.F32(), r.F32()
	v.SampleMs = r.U64()
	return v
}

// AirDataRec is AIR_DATA.
type AirDataRec struct {
	IAS, TAS float32
	AltIndFt float32
	VSFPM    float32
	BaroMB   uint32
	OATC     float32
	SampleMs uint64 // as GPSPositionRec.SampleMs
}

func (v AirDataRec) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.F32(v.IAS)
	w.F32(v.TAS)
	w.F32(v.AltIndFt)
	w.F32(v.VSFPM)
	w.U32(v.BaroMB)
	w.F32(v.OATC)
	w.U64(v.SampleMs)
	return w.B
}

func DecodeAirData(b []byte) (v AirDataRec) {
	r := codec.NewReader(b)
	v.IAS, v.TAS, v.AltIndFt, v.VSFPM = r.F32(), r.F32(), r.F32(), r.F32()
	v.BaroMB = r.U32()
	v.OATC = r.F32()
	v.SampleMs = r.U64()
	return v
}

// SimInfoRec is SIM_INFO.
type SimInfoRec struct {
	MagVar               float32
	WindDir, WindKt      float32
	WindNS, WindEW       float32
	ZuluSec              int32
	Paused, Flying       bool
	Sim                  string // "FS2020", "FS2024", "XPLANE12"
	Aircraft             string
	OriginLat, OriginLon float64
	EFB                  bool // MSFS 2024 EFB bridge connected
	// SimRxHz and SimTxHz are the messages per second the gateway receives
	// from and sends to the simulator: fshub's load on it. 0 when unknown.
	SimRxHz, SimTxHz float32
}

func (v SimInfoRec) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.F32(v.MagVar)
	w.F32(v.WindDir)
	w.F32(v.WindKt)
	w.F32(v.WindNS)
	w.F32(v.WindEW)
	w.I32(v.ZuluSec)
	w.Bool(v.Paused)
	w.Bool(v.Flying)
	w.Str(v.Sim)
	w.Str(v.Aircraft)
	w.F64(v.OriginLat)
	w.F64(v.OriginLon)
	w.Bool(v.EFB)
	w.F32(v.SimRxHz)
	w.F32(v.SimTxHz)
	return w.B
}

func DecodeSimInfo(b []byte) (v SimInfoRec) {
	r := codec.NewReader(b)
	v.MagVar, v.WindDir, v.WindKt, v.WindNS, v.WindEW = r.F32(), r.F32(), r.F32(), r.F32(), r.F32()
	v.ZuluSec = r.I32()
	v.Paused, v.Flying = r.Bool(), r.Bool()
	v.Sim, v.Aircraft = r.Str(), r.Str()
	v.OriginLat, v.OriginLon = r.F64(), r.F64()
	v.EFB = r.Bool()
	v.SimRxHz, v.SimTxHz = r.F32(), r.F32()
	return v
}

// To/From values.
const (
	ToFromNone uint8 = 0
	ToFromTo   uint8 = 1
	ToFromFrom uint8 = 2
)

// NavSolutionRec is NAV_SOLUTION: what a navigator computes.
type NavSolutionRec struct {
	Valid, Active bool
	ToIdent       string
	DTKMag        float32
	BRGMag        float32
	DISNM         float32
	XTKNM         float32
	TKE           float32
	CDIScaleNM    float32
	TRKMag        float32
	GSKt          float32
	ToFrom        uint8
	OBSAnnun      string // "", "OBS", "SUSP"
	Phase         string // "ENR", "TERM", "LPV", ...
	// The approach glidepath (LPV, L/VNAV, LNAV+V), added in 2026-11: the
	// aircraft's height above the final approach path, its full scale and
	// the path angle (positive). Older senders leave GPValid false.
	GPValid       bool
	GPDevFt       float32 // positive above the path
	GPFullScaleFt float32
	GPAngleDeg    float32
	// Primary, added in protocol 1.5: the navigator was its GPS system's
	// primary when the gateway last said (panels/avsys). A new gateway
	// keeps that unit as the primary.
	Primary bool
}

func (v NavSolutionRec) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.Bool(v.Valid)
	w.Bool(v.Active)
	w.Str(v.ToIdent)
	w.F32(v.DTKMag)
	w.F32(v.BRGMag)
	w.F32(v.DISNM)
	w.F32(v.XTKNM)
	w.F32(v.TKE)
	w.F32(v.CDIScaleNM)
	w.F32(v.TRKMag)
	w.F32(v.GSKt)
	w.U8(v.ToFrom)
	w.Str(v.OBSAnnun)
	w.Str(v.Phase)
	w.Bool(v.GPValid)
	w.F32(v.GPDevFt)
	w.F32(v.GPFullScaleFt)
	w.F32(v.GPAngleDeg)
	w.Bool(v.Primary)
	return w.B
}

func DecodeNavSolution(b []byte) (v NavSolutionRec) {
	r := codec.NewReader(b)
	v.Valid, v.Active = r.Bool(), r.Bool()
	v.ToIdent = r.Str()
	v.DTKMag, v.BRGMag, v.DISNM, v.XTKNM = r.F32(), r.F32(), r.F32(), r.F32()
	v.TKE, v.CDIScaleNM, v.TRKMag, v.GSKt = r.F32(), r.F32(), r.F32(), r.F32()
	v.ToFrom = r.U8()
	v.OBSAnnun, v.Phase = r.Str(), r.Str()
	v.GPValid = r.Bool()
	v.GPDevFt, v.GPFullScaleFt, v.GPAngleDeg = r.F32(), r.F32(), r.F32()
	v.Primary = r.Bool()
	return v
}

// VertSolutionRec is VERT_SOLUTION.
type VertSolutionRec struct {
	Valid       bool
	VDIFt       float32
	TargetAltFt float32
	VSReqFPM    float32
}

func (v VertSolutionRec) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.Bool(v.Valid)
	w.F32(v.VDIFt)
	w.F32(v.TargetAltFt)
	w.F32(v.VSReqFPM)
	return w.B
}

func DecodeVertSolution(b []byte) (v VertSolutionRec) {
	r := codec.NewReader(b)
	v.Valid = r.Bool()
	v.VDIFt, v.TargetAltFt, v.VSReqFPM = r.F32(), r.F32(), r.F32()
	return v
}

// GPSSteeringRec is GPS_STEERING: roll steering and the navigator's
// coupling preferences, used by the gateway's coupler.
//
// TurnRateDegS (protocol 1.10) is the turn rate of the steered path a
// roll-in time ahead of the aircraft, degrees per second, positive to the
// right: the turn an autopilot should be rolling into now, so it is on a
// fly-by arc's bank where the arc starts and wings level where it ends.
// TurnRateOK says the navigator gives it; without it (an older navigator,
// a hold), an autopilot takes the turn rate from how SteerMag changes.
type GPSSteeringRec struct {
	Valid        bool
	SteerMag     float32
	SteerXTKNM   float32
	Mode         uint8 // gns/link.Mode
	HSICourse    bool
	VLOC         bool
	TurnRateOK   bool
	TurnRateDegS float32
}

func (v GPSSteeringRec) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.Bool(v.Valid)
	w.F32(v.SteerMag)
	w.F32(v.SteerXTKNM)
	w.U8(v.Mode)
	w.Bool(v.HSICourse)
	w.Bool(v.VLOC)
	w.Bool(v.TurnRateOK)
	w.F32(v.TurnRateDegS)
	return w.B
}

func DecodeGPSSteering(b []byte) (v GPSSteeringRec) {
	r := codec.NewReader(b)
	v.Valid = r.Bool()
	v.SteerMag, v.SteerXTKNM = r.F32(), r.F32()
	v.Mode = r.U8()
	v.HSICourse, v.VLOC = r.Bool(), r.Bool()
	v.TurnRateOK, v.TurnRateDegS = r.Bool(), r.F32()
	return v
}

// ComNavRec is COM_NAV. Frequencies are strings as the simulator gives them.
type ComNavRec struct {
	ComName                    string
	Com1A, Com1S, Com2A, Com2S string
	NavName                    string
	Nav1A, Nav1S, Nav2A, Nav2S string
}

func (v ComNavRec) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	for _, s := range [...]string{v.ComName, v.Com1A, v.Com1S, v.Com2A, v.Com2S, v.NavName, v.Nav1A, v.Nav1S, v.Nav2A, v.Nav2S} {
		w.Str(s)
	}
	return w.B
}

func DecodeComNav(b []byte) (v ComNavRec) {
	r := codec.NewReader(b)
	v.ComName, v.Com1A, v.Com1S, v.Com2A, v.Com2S = r.Str(), r.Str(), r.Str(), r.Str(), r.Str()
	v.NavName, v.Nav1A, v.Nav1S, v.Nav2A, v.Nav2S = r.Str(), r.Str(), r.Str(), r.Str(), r.Str()
	return v
}

// XpdrRec is XPDR.
type XpdrRec struct {
	Code  string
	State string // fs.TransponderState* values
}

func (v XpdrRec) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.Str(v.Code)
	w.Str(v.State)
	return w.B
}

func DecodeXpdr(b []byte) (v XpdrRec) {
	r := codec.NewReader(b)
	v.Code, v.State = r.Str(), r.Str()
	return v
}

// NavReceiverRec is NAV_RECEIVER: the simulator's HSI/NAV1 view
// (fs.Navigation).
type NavReceiverRec struct {
	Source          string
	CdiNeedle       int32
	CdiValid        bool
	ObsCourseMag    float32
	ObsActive       bool
	DesiredTrackMag float32
	GroundTrackMag  float32
	BearingMag      float32
	BearingValid    bool
	ToFrom          string
	StationIdent    string
	DistanceNM      float32
	CrossTrackM     float32
	GlideslopeDev   int32
	GlideslopeValid bool
	FlightPhase     string
}

func (v NavReceiverRec) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.Str(v.Source)
	w.I32(v.CdiNeedle)
	w.Bool(v.CdiValid)
	w.F32(v.ObsCourseMag)
	w.Bool(v.ObsActive)
	w.F32(v.DesiredTrackMag)
	w.F32(v.GroundTrackMag)
	w.F32(v.BearingMag)
	w.Bool(v.BearingValid)
	w.Str(v.ToFrom)
	w.Str(v.StationIdent)
	w.F32(v.DistanceNM)
	w.F32(v.CrossTrackM)
	w.I32(v.GlideslopeDev)
	w.Bool(v.GlideslopeValid)
	w.Str(v.FlightPhase)
	return w.B
}

func DecodeNavReceiver(b []byte) (v NavReceiverRec) {
	r := codec.NewReader(b)
	v.Source = r.Str()
	v.CdiNeedle = r.I32()
	v.CdiValid = r.Bool()
	v.ObsCourseMag = r.F32()
	v.ObsActive = r.Bool()
	v.DesiredTrackMag, v.GroundTrackMag, v.BearingMag = r.F32(), r.F32(), r.F32()
	v.BearingValid = r.Bool()
	v.ToFrom, v.StationIdent = r.Str(), r.Str()
	v.DistanceNM, v.CrossTrackM = r.F32(), r.F32()
	v.GlideslopeDev = r.I32()
	v.GlideslopeValid = r.Bool()
	v.FlightPhase = r.Str()
	return v
}

// APStateRec is AP_STATE (fs.Autopilot).
type APStateRec struct {
	Master, AirspeedHold, AltitudeHold, AttitudeHold bool
	HeadingHold, VsHold, NavHold, FLC, ApproachHold  bool
	HeadingLock, AltitudeLock, AltitudeTarget        uint32
	VerticalHoldLock                                 int32
	HeadingArm, NavArm, ApproachArm                  bool
	AltitudeArm, VSArm, FLCArm                       bool
	AirspeedTarget                                   float32 // knots, 0 when unknown
	FDActive                                         bool
	FDPitch, FDBank                                  float32 // degrees, pitch up and right bank positive
}

func (v APStateRec) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	for _, f := range [...]bool{v.Master, v.AirspeedHold, v.AltitudeHold, v.AttitudeHold, v.HeadingHold, v.VsHold, v.NavHold, v.FLC, v.ApproachHold} {
		w.Bool(f)
	}
	w.U32(v.HeadingLock)
	w.U32(v.AltitudeLock)
	w.U32(v.AltitudeTarget)
	w.I32(v.VerticalHoldLock)
	for _, f := range [...]bool{v.HeadingArm, v.NavArm, v.ApproachArm, v.AltitudeArm, v.VSArm, v.FLCArm} {
		w.Bool(f)
	}
	w.F32(v.AirspeedTarget)
	w.Bool(v.FDActive)
	w.F32(v.FDPitch)
	w.F32(v.FDBank)
	return w.B
}

func DecodeAPState(b []byte) (v APStateRec) {
	r := codec.NewReader(b)
	v.Master, v.AirspeedHold, v.AltitudeHold, v.AttitudeHold = r.Bool(), r.Bool(), r.Bool(), r.Bool()
	v.HeadingHold, v.VsHold, v.NavHold, v.FLC, v.ApproachHold = r.Bool(), r.Bool(), r.Bool(), r.Bool(), r.Bool()
	v.HeadingLock, v.AltitudeLock, v.AltitudeTarget = r.U32(), r.U32(), r.U32()
	v.VerticalHoldLock = r.I32()
	v.HeadingArm, v.NavArm, v.ApproachArm = r.Bool(), r.Bool(), r.Bool()
	v.AltitudeArm, v.VSArm, v.FLCArm = r.Bool(), r.Bool(), r.Bool()
	v.AirspeedTarget = r.F32()
	v.FDActive = r.Bool()
	v.FDPitch, v.FDBank = r.F32(), r.F32()
	return v
}

// CDISourceRec is CDI_SOURCE: which navigator drives an HSI.
type CDISourceRec struct {
	HSI        uint8 // 1 or 2
	Src        uint8 // navigator panel address, 0 = none
	VLOC       bool  // the NAV receiver drives the HSI
	LinkStatus string
}

func (v CDISourceRec) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.U8(v.HSI)
	w.U8(v.Src)
	w.Bool(v.VLOC)
	w.Str(v.LinkStatus)
	return w.B
}

func DecodeCDISource(b []byte) (v CDISourceRec) {
	r := codec.NewReader(b)
	v.HSI, v.Src, v.VLOC = r.U8(), r.U8(), r.Bool()
	v.LinkStatus = r.Str()
	return v
}

// EngineRec is one ENGINES item (fs.Engine). OilPressure to Vacuum are
// 0..1 gauge positions. Units says the fields after it hold the readings
// in real units; it is false from older senders and from handlers that
// only have gauge positions.
type EngineRec struct {
	FuelPump, AntiIce, FuelValve bool
	RPM                          uint32
	OilPressure, OilTemperature  float32
	FuelFlow, EGT, Vacuum        float32
	Units                        bool
	ManifoldInHg, FuelFlowGPH    float32
	EGTF, CHTF                   float32 // °F
	OilPSI, OilF, FuelPSI        float32 // psi, °F, psi
}

func (v EngineRec) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.Bool(v.FuelPump)
	w.Bool(v.AntiIce)
	w.Bool(v.FuelValve)
	w.U32(v.RPM)
	w.F32(v.OilPressure)
	w.F32(v.OilTemperature)
	w.F32(v.FuelFlow)
	w.F32(v.EGT)
	w.F32(v.Vacuum)
	w.Bool(v.Units)
	w.F32(v.ManifoldInHg)
	w.F32(v.FuelFlowGPH)
	w.F32(v.EGTF)
	w.F32(v.CHTF)
	w.F32(v.OilPSI)
	w.F32(v.OilF)
	w.F32(v.FuelPSI)
	return w.B
}

func DecodeEngine(b []byte) (v EngineRec) {
	r := codec.NewReader(b)
	v.FuelPump, v.AntiIce, v.FuelValve = r.Bool(), r.Bool(), r.Bool()
	v.RPM = r.U32()
	v.OilPressure, v.OilTemperature, v.FuelFlow, v.EGT, v.Vacuum = r.F32(), r.F32(), r.F32(), r.F32(), r.F32()
	v.Units = r.Bool()
	v.ManifoldInHg, v.FuelFlowGPH, v.EGTF, v.CHTF = r.F32(), r.F32(), r.F32(), r.F32()
	v.OilPSI, v.OilF, v.FuelPSI = r.F32(), r.F32(), r.F32()
	return v
}

// AirframeRec is AIRFRAME (fs.Airframe): fuel in US gallons per tank, the
// main bus voltage, alternator and battery amps and the load factor.
type AirframeRec struct {
	LeftMainGal, RightMainGal float32
	LeftAuxGal, RightAuxGal   float32
	CenterGal                 float32
	BusVolts                  float32
	AltAmps, BatAmps          float32
	GLoad                     float32
	// Angle of attack, degrees, with the stall and zero-lift angles of the
	// wing (1.2+; all 0 when the sender has none).
	AOADeg, StallAOADeg, ZeroLiftAOADeg float32
}

func (v AirframeRec) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.F32(v.LeftMainGal)
	w.F32(v.RightMainGal)
	w.F32(v.LeftAuxGal)
	w.F32(v.RightAuxGal)
	w.F32(v.CenterGal)
	w.F32(v.BusVolts)
	w.F32(v.AltAmps)
	w.F32(v.BatAmps)
	w.F32(v.GLoad)
	w.F32(v.AOADeg)
	w.F32(v.StallAOADeg)
	w.F32(v.ZeroLiftAOADeg)
	return w.B
}

func DecodeAirframe(b []byte) (v AirframeRec) {
	r := codec.NewReader(b)
	v.LeftMainGal, v.RightMainGal, v.LeftAuxGal, v.RightAuxGal = r.F32(), r.F32(), r.F32(), r.F32()
	v.CenterGal, v.BusVolts, v.AltAmps, v.BatAmps, v.GLoad = r.F32(), r.F32(), r.F32(), r.F32(), r.F32()
	v.AOADeg, v.StallAOADeg, v.ZeroLiftAOADeg = r.F32(), r.F32(), r.F32()
	return v
}

// LandingGearRec is LANDING_GEAR (fs.LandingGear).
type LandingGearRec struct{ Left, Right, Nose int8 }

func (v LandingGearRec) Append(b []byte) []byte {
	return append(b, byte(v.Left), byte(v.Right), byte(v.Nose))
}

func DecodeLandingGear(b []byte) (v LandingGearRec) {
	r := codec.NewReader(b)
	v.Left, v.Right, v.Nose = int8(r.U8()), int8(r.U8()), int8(r.U8())
	return v
}

// SimFlightPlanRec is SIM_FLIGHT_PLAN's value; legs are TagItem records
// (SimLegRec).
type SimFlightPlanRec struct{ ActiveLeg, Scroll uint16 }

func (v SimFlightPlanRec) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.U16(v.ActiveLeg)
	w.U16(v.Scroll)
	return w.B
}

func DecodeSimFlightPlan(b []byte) (v SimFlightPlanRec) {
	r := codec.NewReader(b)
	v.ActiveLeg, v.Scroll = r.U16(), r.U16()
	return v
}

// SimLegRec is one SIM_FLIGHT_PLAN leg.
type SimLegRec struct {
	Ident      string
	DistanceNM float32
}

func (v SimLegRec) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.Str(v.Ident)
	w.F32(v.DistanceNM)
	return w.B
}

func DecodeSimLeg(b []byte) (v SimLegRec) {
	r := codec.NewReader(b)
	v.Ident, v.DistanceNM = r.Str(), r.F32()
	return v
}

// SimGPSLegRec is SIM_GPS_LEG (fs.GPSLeg): the FROM and TO positions of the
// active leg in the simulator's own GPS plan. Navigators with no plan of
// their own mirror it. HasPrev is false on a direct-to.
type SimGPSLegRec struct {
	Valid, HasPrev   bool
	PrevLat, PrevLon float64
	NextLat, NextLon float64
}

func (v SimGPSLegRec) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.Bool(v.Valid)
	w.Bool(v.HasPrev)
	w.F64(v.PrevLat)
	w.F64(v.PrevLon)
	w.F64(v.NextLat)
	w.F64(v.NextLon)
	return w.B
}

func DecodeSimGPSLeg(b []byte) (v SimGPSLegRec) {
	r := codec.NewReader(b)
	v.Valid, v.HasPrev = r.Bool(), r.Bool()
	v.PrevLat, v.PrevLon = r.F64(), r.F64()
	v.NextLat, v.NextLon = r.F64(), r.F64()
	return v
}

// TrafficRec is one TRAFFIC item: an aircraft near the user's. The frame
// has no record of its own, only these items, nearest first and at most
// MaxTraffic of them (a frame must fit one datagram). An empty list means
// no traffic in range; a stale label, or one with no computed data,
// means no traffic source.
type TrafficRec struct {
	ID        string  // ATC ID: registration or call sign
	Lat, Lon  float64 // degrees
	AltFt     float32 // MSL
	TrackTrue float32 // degrees
	GSKt      float32
	VSFpm     float32
	OnGround  bool
}

// MaxTraffic bounds the TRAFFIC items in a frame.
const MaxTraffic = 20

func (v TrafficRec) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.Str(v.ID)
	w.F64(v.Lat)
	w.F64(v.Lon)
	w.F32(v.AltFt)
	w.F32(v.TrackTrue)
	w.F32(v.GSKt)
	w.F32(v.VSFpm)
	w.Bool(v.OnGround)
	return w.B
}

func DecodeTraffic(b []byte) (v TrafficRec) {
	r := codec.NewReader(b)
	v.ID = r.Str()
	v.Lat, v.Lon = r.F64(), r.F64()
	v.AltFt, v.TrackTrue, v.GSKt, v.VSFpm = r.F32(), r.F32(), r.F32(), r.F32()
	v.OnGround = r.Bool()
	return v
}

// AlertRec is one ALERTS item.
type AlertRec struct {
	Severity uint8 // 0 advisory, 1 caution, 2 warning
	Text     string
}

func (v AlertRec) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.U8(v.Severity)
	w.Str(v.Text)
	return w.B
}

func DecodeAlert(b []byte) (v AlertRec) {
	r := codec.NewReader(b)
	v.Severity, v.Text = r.U8(), r.Str()
	return v
}

// BitsRec is SWITCH_STATE and PANEL_LIGHTS: one bit per input or light.
type BitsRec struct{ Bits []byte }

func (v BitsRec) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.Bytes(v.Bits)
	return w.B
}

func DecodeBits(b []byte) (v BitsRec) {
	r := codec.NewReader(b)
	v.Bits = r.Bytes()
	return v
}

// Bit reports bit i.
func (v BitsRec) Bit(i int) bool {
	if i < 0 || i/8 >= len(v.Bits) {
		return false
	}
	return v.Bits[i/8]&(1<<uint(i%8)) != 0
}

// ---- commands ----

// SimSetCmd is SIM_SET and SIM_INC (Value is the step for SIM_INC).
type SimSetCmd struct {
	Var   uint16 // SimVars number
	Index uint8
	Value float32
}

func (v SimSetCmd) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.U16(v.Var)
	w.U8(v.Index)
	w.F32(v.Value)
	return w.B
}

func DecodeSimSet(b []byte) (v SimSetCmd) {
	r := codec.NewReader(b)
	v.Var, v.Index, v.Value = r.U16(), r.U8(), r.F32()
	return v
}

// SimSetStringCmd is SIM_SET_STRING.
type SimSetStringCmd struct {
	Var   uint16
	Index uint8
	Value string
}

func (v SimSetStringCmd) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.U16(v.Var)
	w.U8(v.Index)
	w.Str(v.Value)
	return w.B
}

func DecodeSimSetString(b []byte) (v SimSetStringCmd) {
	r := codec.NewReader(b)
	v.Var, v.Index, v.Value = r.U16(), r.U8(), r.Str()
	return v
}

// SimPositionCmd is SIM_POSITION: put the user aircraft at a position, in
// flight, flying a heading at an airspeed.
type SimPositionCmd struct {
	Lat, Lon    float64
	AltFt       float32 // above mean sea level
	HeadingTrue float32
	IASKt       float32 // 0: keep the current airspeed
}

func (v SimPositionCmd) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.F64(v.Lat)
	w.F64(v.Lon)
	w.F32(v.AltFt)
	w.F32(v.HeadingTrue)
	w.F32(v.IASKt)
	return w.B
}

func DecodeSimPosition(b []byte) (v SimPositionCmd) {
	r := codec.NewReader(b)
	v.Lat, v.Lon, v.AltFt, v.HeadingTrue, v.IASKt = r.F64(), r.F64(), r.F32(), r.F32(), r.F32()
	return v
}

// SimPauseCmd is SIM_PAUSE: pause or resume the simulator. SIM_INFO
// Paused shows the state.
type SimPauseCmd struct {
	Paused bool // false resumes it
}

func (v SimPauseCmd) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.Bool(v.Paused)
	return w.B
}

func DecodeSimPause(b []byte) (v SimPauseCmd) {
	r := codec.NewReader(b)
	v.Paused = r.Bool()
	return v
}

// SimFailureCmd is SIM_FAILURE: fail or restore one simulated system.
type SimFailureCmd struct {
	Failure uint16 // SimFailureNames number
	Index   uint8  // ENGINE: engine number from 1; otherwise 0
	Failed  bool   // false restores it
}

func (v SimFailureCmd) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.U16(v.Failure)
	w.U8(v.Index)
	w.Bool(v.Failed)
	return w.B
}

func DecodeSimFailure(b []byte) (v SimFailureCmd) {
	r := codec.NewReader(b)
	v.Failure, v.Index, v.Failed = r.U16(), r.U8(), r.Bool()
	return v
}

// SimFailuresRec is SIM_FAILURES: every failure active in the simulator.
// Each entry is a SimFailureCmd with Failed set.
type SimFailuresRec struct {
	Active []SimFailureCmd
}

// maxSimFailures bounds a decoded SIM_FAILURES list.
const maxSimFailures = 64

func (v SimFailuresRec) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	n := len(v.Active)
	if n > maxSimFailures {
		n = maxSimFailures
	}
	w.U8(uint8(n))
	for _, f := range v.Active[:n] {
		w.U16(f.Failure)
		w.U8(f.Index)
	}
	return w.B
}

func DecodeSimFailures(b []byte) (v SimFailuresRec) {
	r := codec.NewReader(b)
	n := int(r.U8())
	if n > maxSimFailures {
		n = maxSimFailures
	}
	for i := 0; i < n && r.More(); i++ {
		v.Active = append(v.Active, SimFailureCmd{Failure: r.U16(), Index: r.U8(), Failed: true})
	}
	return v
}

// Has reports whether a failure is active.
func (v SimFailuresRec) Has(failure uint16, index uint8) bool {
	for _, f := range v.Active {
		if f.Failure == failure && f.Index == index {
			return true
		}
	}
	return false
}

// NavSourceSelectCmd is NAV_SOURCE_SELECT.
type NavSourceSelectCmd struct {
	HSI  uint8
	Src  uint8 // navigator panel address
	VLOC bool
}

func (v NavSourceSelectCmd) Append(b []byte) []byte {
	return CDISourceRec{HSI: v.HSI, Src: v.Src, VLOC: v.VLOC}.Append(b)
}

func DecodeNavSourceSelect(b []byte) NavSourceSelectCmd {
	c := DecodeCDISource(b)
	return NavSourceSelectCmd{HSI: c.HSI, Src: c.Src, VLOC: c.VLOC}
}

// TextCmd carries one string: PROC_FETCH (airport ident), MESSAGE (with
// Severity), KEY (key name, Flag = hold).
type TextCmd struct {
	Text     string
	Severity uint8
	Flag     bool
}

func (v TextCmd) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.Str(v.Text)
	w.U8(v.Severity)
	w.Bool(v.Flag)
	return w.B
}

func DecodeText(b []byte) (v TextCmd) {
	r := codec.NewReader(b)
	v.Text, v.Severity, v.Flag = r.Str(), r.U8(), r.Bool()
	return v
}

// PointerCmd is KNOB (Name, N), TOUCH and TOUCH_HOLD (X, Y) and DRAG (X,
// Y, DX, DY).
type PointerCmd struct {
	Name         string
	N            int16
	X, Y, DX, DY int16
}

func (v PointerCmd) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.Str(v.Name)
	w.I16(v.N)
	w.I16(v.X)
	w.I16(v.Y)
	w.I16(v.DX)
	w.I16(v.DY)
	return w.B
}

func DecodePointer(b []byte) (v PointerCmd) {
	r := codec.NewReader(b)
	v.Name = r.Str()
	v.N, v.X, v.Y, v.DX, v.DY = r.I16(), r.I16(), r.I16(), r.I16(), r.I16()
	return v
}

// PanelSetupCmd is PANEL_SETUP. Zero fields mean "leave as is".
type PanelSetupCmd struct {
	Unit      uint8
	Crossfill uint8 // 0 keep, 1 on, 2 off
	NavSource uint8 // 0 keep, 1 make this panel the default nav source
}

func (v PanelSetupCmd) Append(b []byte) []byte {
	return append(b, v.Unit, v.Crossfill, v.NavSource)
}

func DecodePanelSetup(b []byte) (v PanelSetupCmd) {
	r := codec.NewReader(b)
	v.Unit, v.Crossfill, v.NavSource = r.U8(), r.U8(), r.U8()
	return v
}

// FailCmd is FAIL: force the status of one label (0 = all) of the target.
type FailCmd struct {
	Label  uint16
	Status uint8 // codec.Status; Normal clears the failure
}

func (v FailCmd) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.U16(v.Label)
	w.U8(v.Status)
	return w.B
}

func DecodeFail(b []byte) (v FailCmd) {
	r := codec.NewReader(b)
	v.Label, v.Status = r.U16(), r.U8()
	return v
}

// EFBRouteCmd is EFB_ROUTE_OFFER, EFB_ROUTE_REQUEST and EFB_ROUTE_RESPONSE.
// Route is a msfs/bridge ROUTE container, empty for a request.
type EFBRouteCmd struct {
	RequestID int64
	Source    uint8 // bridge.RouteSource
	Route     []byte
}

func (v EFBRouteCmd) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.U64(uint64(v.RequestID))
	w.U8(v.Source)
	w.Bytes(v.Route)
	return w.B
}

func DecodeEFBRoute(b []byte) (v EFBRouteCmd) {
	r := codec.NewReader(b)
	v.RequestID = int64(r.U64())
	v.Source = r.U8()
	v.Route = r.Bytes()
	return v
}

// Calculator result kinds for SIM_CALC and SIM_CALC_WATCH. They are the
// msfs bridge's CALC_KIND numbers (msfs/bridge/PROTOCOL.md).
const (
	CalcNone   uint8 = 0
	CalcNumber uint8 = 1
	CalcString uint8 = 2
)

// SimCalcCmd is SIM_CALC: run gauge calculator code (RPN) in the sim, in
// order and in one sim frame. With Kind CalcNone the sim panel answers once
// the code is on its way, and the result has no record. Otherwise Codes is
// one code and the result is a CalcValueRec of the given kind.
type SimCalcCmd struct {
	Kind  uint8
	Codes []string
}

func (v SimCalcCmd) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.U8(v.Kind)
	w.U16(uint16(len(v.Codes)))
	for _, c := range v.Codes {
		w.Str(c)
	}
	return w.B
}

func DecodeSimCalc(b []byte) (v SimCalcCmd) {
	r := codec.NewReader(b)
	v.Kind = r.U8()
	n := int(r.U16())
	for i := 0; i < n && r.More(); i++ {
		v.Codes = append(v.Codes, r.Str())
	}
	return v
}

// CalcValueRec is the result of a SIM_CALC that asked for one.
type CalcValueRec struct {
	Number float64
	String string
}

func (v CalcValueRec) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.F64(v.Number)
	w.Str(v.String)
	return w.B
}

func DecodeCalcValue(b []byte) (v CalcValueRec) {
	r := codec.NewReader(b)
	v.Number, v.String = r.F64(), r.Str()
	return v
}

// CalcWatch is one watch in SIM_CALC_WATCH: the sim panel evaluates Code
// every 50 ms and sends its value in SIM_CALC_VALUES when it changes (for
// numbers, by more than Epsilon). ID is chosen by the watching panel.
type CalcWatch struct {
	ID      uint32
	Kind    uint8 // CalcNumber or CalcString
	Epsilon float64
	Code    string
}

func (v CalcWatch) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.U32(v.ID)
	w.U8(v.Kind)
	w.F64(v.Epsilon)
	w.Str(v.Code)
	return w.B
}

func DecodeCalcWatch(b []byte) (v CalcWatch) {
	r := codec.NewReader(b)
	v.ID, v.Kind, v.Epsilon, v.Code = r.U32(), r.U8(), r.F64(), r.Str()
	return v
}

// SimCalcWatchCmd is SIM_CALC_WATCH: the sender's complete set of watches.
// It is a lease: the sim panel drops watches missing from the latest set,
// and all of a panel's watches when it has not sent the set for
// CalcLeaseSeconds. Panels send it again every CalcRenewSeconds, which also
// rebuilds the watches on a new gateway. Each watch is length-prefixed, so
// it can grow at the end.
type SimCalcWatchCmd struct {
	Watches []CalcWatch
}

// Calculator watch lease times, in seconds.
const (
	CalcRenewSeconds = 3
	CalcLeaseSeconds = 10
)

func (v SimCalcWatchCmd) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.U16(uint16(len(v.Watches)))
	for _, x := range v.Watches {
		mark := len(w.B)
		w.U16(0)
		w.B = x.Append(w.B)
		patchLen(w.B, mark)
	}
	return w.B
}

func DecodeSimCalcWatch(b []byte) (v SimCalcWatchCmd) {
	r := codec.NewReader(b)
	n := int(r.U16())
	for i := 0; i < n && r.More(); i++ {
		v.Watches = append(v.Watches, DecodeCalcWatch(r.Bytes()))
	}
	return v
}

// CalcValue is one changed watch in SIM_CALC_VALUES. String is set for
// CalcString watches, Number for CalcNumber ones.
type CalcValue struct {
	ID     uint32
	Number float64
	String string
}

func (v CalcValue) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.U32(v.ID)
	w.F64(v.Number)
	w.Str(v.String)
	return w.B
}

func DecodeCalcValueItem(b []byte) (v CalcValue) {
	r := codec.NewReader(b)
	v.ID, v.Number, v.String = r.U32(), r.F64(), r.Str()
	return v
}

// SimCalcValuesCmd is SIM_CALC_VALUES, from the sim panel to a watching
// panel: the values of its watches that changed, and the first value of
// each new watch. Each value is length-prefixed, so it can grow at the end.
type SimCalcValuesCmd struct {
	Values []CalcValue
}

func (v SimCalcValuesCmd) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.U16(uint16(len(v.Values)))
	for _, x := range v.Values {
		mark := len(w.B)
		w.U16(0)
		w.B = x.Append(w.B)
		patchLen(w.B, mark)
	}
	return w.B
}

func DecodeSimCalcValues(b []byte) (v SimCalcValuesCmd) {
	r := codec.NewReader(b)
	n := int(r.U16())
	for i := 0; i < n && r.More(); i++ {
		v.Values = append(v.Values, DecodeCalcValueItem(r.Bytes()))
	}
	return v
}

// patchLen writes the length of what follows the u16 at mark into it, so a
// list entry is length-prefixed without encoding it into a buffer of its own.
func patchLen(b []byte, mark int) {
	n := len(b) - mark - 2
	b[mark], b[mark+1] = byte(n), byte(n>>8)
}

// SysItemRec is one TagItem of SYS_STATE: a system's value.
type SysItemRec struct {
	Num   uint16 // SysNames
	Value float32
}

func (v SysItemRec) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.U16(v.Num)
	w.F32(v.Value)
	return w.B
}

func DecodeSysItem(b []byte) (v SysItemRec) {
	r := codec.NewReader(b)
	v.Num, v.Value = r.U16(), r.F32()
	return v
}

// SysStateRec is SYS_STATE's value record; the systems are its items.
type SysStateRec struct {
	Profile string // the aircraft profile in use
}

func (v SysStateRec) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.Str(v.Profile)
	return w.B
}

func DecodeSysState(b []byte) (v SysStateRec) {
	r := codec.NewReader(b)
	v.Profile = r.Str()
	return v
}

// SysSetCmd is SYS_SET (Value: the new value) and SYS_INC (Value: signed
// steps).
type SysSetCmd struct {
	Num   uint16 // SysNames
	Value float32
}

func (v SysSetCmd) Append(b []byte) []byte {
	w := codec.Writer{B: b}
	w.U16(v.Num)
	w.F32(v.Value)
	return w.B
}

func DecodeSysSet(b []byte) (v SysSetCmd) {
	r := codec.NewReader(b)
	v.Num, v.Value = r.U16(), r.F32()
	return v
}
