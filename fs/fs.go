package fs

import (
	"errors"
	"strconv"
)

var (
	ErrInvalidNotification = errors.New("invalid notification")
)

type FlightSimulatorInterface interface {
	Close() error
	Name() string
	GetCoreInstruments() CoreInstruments
	GetFlight() Flight
	GetLandingGear() LandingGear
	GetRadio() Radio
	GetEngines() []Engine
	GetAutopilot() Autopilot
	GetWeather() Weather
	RegisterNotification(id string, notification string, f func() error) error
	IsFlying() bool
	ListenAndServe() error
	FSInc(variable Variable, index uint32, value float32) error
	FSSet(variable Variable, index uint32, value float32) error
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
	PressureAltitude     uint32
}

func (c CoreInstruments) ToMsg() []string {
	msg := []string{
		"notification", "CORE_INSTRUMENTS",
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
		strconv.FormatFloat(float64(c.PressureAltitude), 'f', -1, 32),
	}
	return msg
}

type Engine struct {
	FuelPump  bool
	AntiIce   bool
	FuelValve bool
	RPM       uint32
}

type LandingGear struct {
	Left  int
	Right int
	Nose  int
}

func (lg LandingGear) ToMsg() []string {
	if lg.Nose == 0 && lg.Left == 0 && lg.Right == 0 {
		return []string{"notification", "LANDING_GEAR", "up", "up", "up"}
	} else if lg.Left == 1 && lg.Right == 1 { // don't check nose wheel in case it is tail wheel
		return []string{"notification", "LANDING_GEAR", "down", "down", "down"}
	}
	return []string{"notification", "LANDING_GEAR", "unknown", "unknown", "unknown"}
}

type Autopilot struct {
	Master           bool
	AirspeedHold     bool
	AltitudeHold     bool
	AttitudeHold     bool
	HeadingHold      bool
	VsHold           bool
	NavHold          bool
	FLC              bool   // flight level change
	HeadingLock      uint32 // same as heading bug
	AltitudeLock     uint32
	VerticalHoldLock int32
}

func (ap Autopilot) ToMsg() []string {
	msg := []string{
		"notification", "AUTOPILOT",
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
	TransponderState uint32
	NavName          string
	Nav1ActiveFreq   string
	Nav1StandbyFreq  string
	Nav2ActiveFreq   string
	Nav2StandbyFreq  string
}

func (ap Radio) ToMsg() []string {
	msg := []string{
		"notification", "RADIO",
		ap.Com1ActiveFreq,
		ap.Com1StandbyFreq,
		ap.Com2ActiveFreq,
		ap.Com2StandbyFreq,
		ap.ComName,
		ap.Transponder,
		strconv.Itoa(int(ap.TransponderState)),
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
	r.Com1ActiveFreq = msg[0]
	r.Com1StandbyFreq = msg[1]
	r.Com2ActiveFreq = msg[2]
	r.Com2StandbyFreq = msg[3]
	r.ComName = msg[4]
	r.Transponder = msg[5]
	if v, err := strconv.Atoi(msg[6]); err == nil {
		r.TransponderState = uint32(v)
	}
	r.Nav1ActiveFreq = msg[7]
	r.Nav1StandbyFreq = msg[8]
	r.Nav2ActiveFreq = msg[9]
	r.Nav2StandbyFreq = msg[10]
	r.NavName = msg[11]
	return r
}

type Weather struct {
	OutsideAirTemperature int32
	WindDirection         int32
	WindSpeed             int32
	WindNorthSouthSpeed   int32
	WindEastWestSpeed     int32
}

func (ap Weather) ToMsg() []string {
	msg := []string{
		"notification", "WEATHER",
		strconv.Itoa(int(ap.OutsideAirTemperature)),
		strconv.Itoa(int(ap.WindDirection)),
		strconv.Itoa(int(ap.WindSpeed)),
		strconv.Itoa(int(ap.WindNorthSouthSpeed)),
		strconv.Itoa(int(ap.WindEastWestSpeed)),
	}
	return msg
}
