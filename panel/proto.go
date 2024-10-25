package panel

import (
	"log/slog"
	"strconv"

	"github.com/irai/fshub/fs"
)

func (pnl *Panel) ToMsgCoreInstruments(c fs.CoreInstruments) []string {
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

func (pnl *Panel) ToMsgLandingGear(lg fs.LandingGear) []string {
	if lg.Nose == 0 && lg.Left == 0 && lg.Right == 0 {
		slog.Debug("landing gear is up")
		return []string{"notification", "LANDING_GEAR", "up", "up", "up"}
	} else if lg.Left == 1 && lg.Right == 1 { // don't check nose wheel in case it is tail wheel
		slog.Debug("landing gear is down")
		return []string{"notification", "LANDING_GEAR", "down", "down", "down"}
	}
	slog.Error("landing gear is unknown")
	return []string{"notification", "LANDING_GEAR", "unknown", "unknown", "unknown"}
}

func (pnl *Panel) ToMsgEngines(number int, engine []fs.Engine) []string {
	msg := []string{
		"notification", "ENGINES",
		strconv.Itoa(len(engine)),
	}
	for _, e := range engine {
		msg = append(msg, strconv.FormatBool(e.FuelPump))
		msg = append(msg, strconv.FormatBool(e.AntiIce))
		msg = append(msg, strconv.FormatBool(e.FuelValve))
		msg = append(msg, strconv.Itoa(int(e.RPM)))
	}
	return msg
}

func (pnl *Panel) ToMsgAutopilot(ap fs.Autopilot) []string {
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

func (pnl *Panel) ToMsgRadio(ap fs.Radio) []string {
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

func (pn *Panel) FromMsgRadio(msg []string) fs.Radio {
	r := fs.Radio{}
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

func (pnl *Panel) ToMsgWeather(ap fs.Weather) []string {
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
