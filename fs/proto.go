package fs

// proto contains the protocol messages used to communicate with the panel.
// This file is copied to the panel code; so keept it clean and simple with only data structures.
import "strconv"

const ProtoVersion = "0.2.0"

const (
	NotificationRadio           = "radio"
	NotificationCoreInstruments = "core_instruments"
	NotificationEngine          = "engines"
	NotificationElectrical      = "electrical"
	NotificationAutoPilot       = "autopilot"
	NotificationWeather         = "weather"
	NotificationLandingGear     = "landing_gear"
	NotificationAircraft        = "aircraft"
	NotificationNavigation      = "navigation"
	NotificationFlightPlan      = "flightplan"
)

const (
	ProtoSet          = "set_n"
	ProtoSetString    = "set_s"
	ProtoInc          = "inc_n"
	ProtoError        = "error"
	ProtoNotification = "notification"
)

const (
	TransponderStateOff  = "xpdr_off"
	TransponderStateStby = "xpdr_stby"
	TransponderStateTst  = "xpdr_tst"
	TransponderStateOn   = "xpdr_on"
	TransponderStateAlt  = "xpdr_alt"
)

func ToPanel(name, version string) []string {
	return []string{"panel",
		name,
		ProtoVersion,
		version,
	}
}

func ToNotification(notification string) []string {
	return []string{ProtoNotification, notification}
}

type AircraftDefinition struct {
	Title                 string
	EngineType            int
	NumberofEngines       int
	CarbHeatAvailable     bool
	NewFuelSystem         bool
	NumberOfFuelSelectors int
	AutopilotAvailable    bool
	SpoilerAvailable      bool
	TransponderAvailable  bool
	NumberFlapPositions   int
	NumberofComRadios     int
	NumberofNavRadios     int
	VS0                   int
	VS1                   int
}

type CoreInstruments struct {
	IAS                  float64
	IndicatedAltitute    float64
	PitchDegrees         float64
	HeadingIndicator     float64
	HeadingIndicatorTrue float64
	MagneticVariation    float64
	VSI                  float64
	RollDegrees          float64 // i.e. bank
	Latitude             float64
	Longitude            float64
	TurnCoordinator      float64
	TurnRate             float64
	BaroSettingMB        uint32
	// GPSAltitude is the height above mean sea level in feet, as a GPS
	// receiver finds it. It does not depend on the altimeter setting or the
	// air temperature, so it differs from IndicatedAltitute; terrain and
	// traffic are compared with it. It is not part of the panel message.
	GPSAltitude float64
}

func (c CoreInstruments) ToMsg() []string {
	msg := []string{
		strconv.FormatFloat(c.IAS, 'f', -1, 32),
		strconv.FormatFloat(c.IndicatedAltitute, 'f', -1, 32),
		strconv.FormatFloat(c.PitchDegrees, 'f', -1, 32),
		strconv.FormatFloat(c.HeadingIndicator, 'f', -1, 32),
		strconv.FormatFloat(c.VSI, 'f', -1, 32),
		strconv.FormatFloat(c.RollDegrees, 'f', -1, 32),
		strconv.FormatFloat(c.Latitude, 'f', -1, 32),
		strconv.FormatFloat(c.Longitude, 'f', -1, 32),
		strconv.FormatFloat(c.TurnCoordinator, 'f', -1, 32),
		strconv.FormatFloat(c.TurnRate, 'f', -1, 32),
		strconv.FormatFloat(float64(c.BaroSettingMB), 'f', -1, 32),
	}
	return msg
}

type Navigation struct {
	Source          string
	CdiNeedle       int32
	CdiValid        bool
	ObsCourseMag    float64
	ObsActive       bool
	DesiredTrackMag float64
	GroundTrackMag  float64
	BearingMag      float64
	BearingValid    bool
	ToFrom          string
	StationIdent    string
	DistanceNM      float64
	CrossTrackM     float64
	GlideslopeDev   int32
	GlideslopeValid bool
	FlightPhase     string
}

func (n Navigation) ToMsg() []string {
	return []string{
		n.Source,
		strconv.Itoa(int(n.CdiNeedle)),
		strconv.FormatBool(n.CdiValid),
		strconv.FormatFloat(n.ObsCourseMag, 'f', -1, 64),
		strconv.FormatBool(n.ObsActive),
		strconv.FormatFloat(n.DesiredTrackMag, 'f', -1, 64),
		strconv.FormatFloat(n.GroundTrackMag, 'f', -1, 64),
		strconv.FormatFloat(n.BearingMag, 'f', -1, 64),
		strconv.FormatBool(n.BearingValid),
		n.ToFrom,
		n.StationIdent,
		strconv.FormatFloat(n.DistanceNM, 'f', -1, 64),
		strconv.FormatFloat(n.CrossTrackM, 'f', -1, 64),
		strconv.Itoa(int(n.GlideslopeDev)),
		strconv.FormatBool(n.GlideslopeValid),
		n.FlightPhase,
	}
}

func FromMsgNavigation(msg []string) Navigation {
	n := Navigation{}
	if len(msg) < 13 {
		return n
	}
	n.Source = msg[0]
	cdi, _ := strconv.Atoi(msg[1])
	n.CdiNeedle = int32(cdi)
	n.CdiValid, _ = strconv.ParseBool(msg[2])
	n.ObsCourseMag, _ = strconv.ParseFloat(msg[3], 64)
	n.ObsActive, _ = strconv.ParseBool(msg[4])
	n.DesiredTrackMag, _ = strconv.ParseFloat(msg[5], 64)
	n.GroundTrackMag, _ = strconv.ParseFloat(msg[6], 64)
	n.BearingMag, _ = strconv.ParseFloat(msg[7], 64)
	n.BearingValid, _ = strconv.ParseBool(msg[8])
	n.ToFrom = msg[9]
	n.StationIdent = msg[10]
	n.DistanceNM, _ = strconv.ParseFloat(msg[11], 64)
	n.CrossTrackM, _ = strconv.ParseFloat(msg[12], 64)
	if len(msg) > 13 {
		gs, _ := strconv.Atoi(msg[13])
		n.GlideslopeDev = int32(gs)
	}
	if len(msg) > 14 {
		n.GlideslopeValid, _ = strconv.ParseBool(msg[14])
	}
	if len(msg) > 15 {
		n.FlightPhase = msg[15]
	}
	return n
}

type FlightPlanLeg struct {
	Ident      string
	DistanceNM float64
}

type FlightPlan struct {
	ActiveLeg int
	Scroll    int
	Legs      []FlightPlanLeg
}

func (fp FlightPlan) ToMsg() []string {
	msg := []string{
		strconv.Itoa(fp.ActiveLeg),
		strconv.Itoa(fp.Scroll),
		strconv.Itoa(len(fp.Legs)),
	}
	for _, leg := range fp.Legs {
		msg = append(msg, leg.Ident, strconv.FormatFloat(leg.DistanceNM, 'f', -1, 64))
	}
	return msg
}

type Engine struct {
	FuelPump       bool
	AntiIce        bool
	FuelValve      bool
	RPM            uint32
	OilPressure    float64 // 0..1 gauge position
	OilTemperature float64 // 0..1 gauge position
	FuelFlow       float64 // 0..1 (0–20 GPH)
	EGT            float64 // 0..1
	Vacuum         float64 // 0..1
	// Units is true when the fields below are set: the same readings in
	// real units, for engine displays. Handlers that only fill the gauge
	// positions above leave it false.
	Units        bool
	ManifoldInHg float64
	FuelFlowGPH  float64
	EGTF, CHTF   float64 // °F
	OilPSI       float64
	OilF         float64 // °F
	FuelPSI      float64
}

// Airframe is fuel, electrical and load data for engine displays. Tank
// quantities are in US gallons; a tank the aircraft lacks is 0.
type Airframe struct {
	LeftMainGal, RightMainGal float64
	LeftAuxGal, RightAuxGal   float64
	CenterGal                 float64
	BusVolts                  float64
	AltAmps                   float64 // alternator (generator) 1 load
	BatAmps                   float64 // battery load, negative when discharging
	GLoad                     float64 // normal load factor, 1 in level flight
	// Angle of attack and the wing's stall and zero-lift angles, degrees;
	// all 0 when the simulator does not report them.
	AOADeg, StallAOADeg, ZeroLiftAOADeg float64
}

// AirframeReporter is implemented by simulator handlers that read fuel
// quantity, electrics and load factor. It is optional: use a type
// assertion. ok is false until the first values arrive.
type AirframeReporter interface {
	Airframe() (a Airframe, ok bool)
}

// LandingGear is each leg's position: 0 up, 1 down, any other value moving
// or not known. On a tail wheel aircraft Nose is the tail wheel.
type LandingGear struct {
	Left  int
	Right int
	Nose  int
}

func (lg LandingGear) ToMsg() []string {
	if lg.Nose == 0 && lg.Left == 0 && lg.Right == 0 {
		return []string{"up", "up", "up"}
	} else if lg.Left == 1 && lg.Right == 1 { // don't check nose wheel in case it is tail wheel
		return []string{"down", "down", "down"}
	}
	return []string{"unknown", "unknown", "unknown"}
}

type Autopilot struct {
	Master           bool
	AirspeedHold     bool
	AltitudeHold     bool
	AttitudeHold     bool
	HeadingHold      bool
	VsHold           bool
	NavHold          bool
	FLC              bool // flight level change
	ApproachHold     bool
	HeadingLock      uint32 // same as heading bug
	AltitudeLock     uint32 // captured / active altitude hold (AP annunc)
	AltitudeTarget   uint32 // pre-selected altitude bug (altimeter)
	VerticalHoldLock int32
	// Armed (not yet captured) mode flags — G3X shows these in cyan vs green when engaged.
	HeadingArm  bool
	NavArm      bool
	ApproachArm bool
	AltitudeArm bool
	VSArm       bool
	FLCArm      bool
	// AirspeedTarget is the selected airspeed, knots (0 when unknown).
	AirspeedTarget float64
	// Flight director: on, and its command bars' pitch and bank in
	// degrees (pitch up and right bank positive).
	FDActive        bool
	FDPitch, FDBank float64
}

func (ap Autopilot) ToMsg() []string {
	msg := []string{
		strconv.FormatBool(ap.Master),
		strconv.FormatBool(ap.AirspeedHold),
		strconv.FormatBool(ap.AltitudeHold),
		strconv.FormatBool(ap.AttitudeHold),
		strconv.FormatBool(ap.HeadingHold),
		strconv.FormatBool(ap.NavHold),
		strconv.FormatBool(ap.VsHold),
		strconv.Itoa(int(ap.HeadingLock)),
		strconv.Itoa(int(ap.AltitudeLock)),
		strconv.Itoa(int(ap.VerticalHoldLock)),
		strconv.FormatBool(ap.FLC),
		strconv.FormatBool(ap.ApproachHold),
		strconv.Itoa(int(ap.AltitudeTarget)),
		strconv.FormatBool(ap.HeadingArm),
		strconv.FormatBool(ap.NavArm),
		strconv.FormatBool(ap.ApproachArm),
		strconv.FormatBool(ap.AltitudeArm),
		strconv.FormatBool(ap.VSArm),
		strconv.FormatBool(ap.FLCArm),
	}
	return msg
}

type Flight struct {
	OriginLatitude  float64
	OriginLongitude float64
}

type Radio struct {
	ComName          string
	Com1ActiveFreq   string
	Com1StandbyFreq  string
	Com2ActiveFreq   string
	Com2StandbyFreq  string
	Transponder      string
	TransponderState string
	NavName          string
	Nav1ActiveFreq   string
	Nav1StandbyFreq  string
	Nav2ActiveFreq   string
	Nav2StandbyFreq  string
}

func (ap Radio) ToMsg() []string {
	msg := []string{
		ap.Com1ActiveFreq,
		ap.Com1StandbyFreq,
		ap.Com2ActiveFreq,
		ap.Com2StandbyFreq,
		ap.ComName,
		ap.Transponder,
		ap.TransponderState,
		ap.Nav1ActiveFreq,
		ap.Nav1StandbyFreq,
		ap.Nav2ActiveFreq,
		ap.Nav2StandbyFreq,
		ap.NavName,
	}
	return msg
}

func FromMsgRadio(msg []string) Radio {
	r := Radio{}
	if len(msg) < 12 {
		return r
	}
	r.Com1ActiveFreq = msg[0]
	r.Com1StandbyFreq = msg[1]
	r.Com2ActiveFreq = msg[2]
	r.Com2StandbyFreq = msg[3]
	r.ComName = msg[4]
	r.Transponder = msg[5]
	r.TransponderState = msg[6]
	r.Nav1ActiveFreq = msg[7]
	r.Nav1StandbyFreq = msg[8]
	r.Nav2ActiveFreq = msg[9]
	r.Nav2StandbyFreq = msg[10]
	r.NavName = msg[11]
	return r
}

func (r Radio) IsValid() bool {
	return r.ComName != "" && r.Com1ActiveFreq != "" && r.Transponder != ""
}

type Weather struct {
	OutsideAirTemperature int32
	WindDirection         int32
	WindSpeed             int32
	WindNorthSouthSpeed   int32
	WindEastWestSpeed     int32
	ZuluTimeSec           int32
}

func (ap Weather) ToMsg() []string {
	msg := []string{
		strconv.Itoa(int(ap.OutsideAirTemperature)),
		strconv.Itoa(int(ap.WindDirection)),
		strconv.Itoa(int(ap.WindSpeed)),
		strconv.Itoa(int(ap.WindNorthSouthSpeed)),
		strconv.Itoa(int(ap.WindEastWestSpeed)),
		strconv.Itoa(int(ap.ZuluTimeSec)),
	}
	return msg
}
