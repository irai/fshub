// Package fsconv converts between fshub's simulator structs (package fs)
// and fsbus label records, both ways: the sim panel publishes with To*,
// the CSV adapter and software panels rebuild fs structs with From*.
package fsconv

import (
	"math"
	"sort"

	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
)

// ToGPSPosition returns GPS_POSITION. Its altitude is the GPS altitude, not
// the altimeter's (AIR_DATA has that).
func ToGPSPosition(ci fs.CoreInstruments, gs, trackTrue float64, fix bool) labels.GPSPositionRec {
	return labels.GPSPositionRec{Lat: ci.Latitude, Lon: ci.Longitude, AltFt: float32(ci.GPSAltitude), GSKt: float32(gs), TrackTrue: float32(trackTrue), Fix: fix}
}

func ToAttitude(ci fs.CoreInstruments) labels.AttitudeRec {
	return labels.AttitudeRec{Pitch: f(ci.PitchDegrees), Roll: f(ci.RollDegrees), HeadingMag: f(ci.HeadingIndicator),
		HeadingTrue: f(ci.HeadingIndicatorTrue), TurnRate: f(ci.TurnRate), TurnCoordinator: f(ci.TurnCoordinator)}
}

func ToAirData(ci fs.CoreInstruments, w fs.Weather) labels.AirDataRec {
	return labels.AirDataRec{IAS: f(ci.IAS), AltIndFt: f(ci.IndicatedAltitute), VSFPM: f(ci.VSI), BaroMB: ci.BaroSettingMB, OATC: float32(w.OutsideAirTemperature)}
}

func ToSimInfo(ci fs.CoreInstruments, w fs.Weather, fl fs.Flight, sim string, flying bool) labels.SimInfoRec {
	return labels.SimInfoRec{MagVar: f(ci.MagneticVariation), WindDir: float32(w.WindDirection), WindKt: float32(w.WindSpeed),
		WindNS: float32(w.WindNorthSouthSpeed), WindEW: float32(w.WindEastWestSpeed), ZuluSec: w.ZuluTimeSec,
		Flying: flying, Sim: sim, OriginLat: fl.OriginLatitude, OriginLon: fl.OriginLongitude}
}

// CoreInstruments rebuilds fs.CoreInstruments from the three labels.
func CoreInstruments(pos labels.GPSPositionRec, att labels.AttitudeRec, ad labels.AirDataRec, si labels.SimInfoRec) fs.CoreInstruments {
	return fs.CoreInstruments{
		IAS: float64(ad.IAS), IndicatedAltitute: float64(ad.AltIndFt), PitchDegrees: float64(att.Pitch),
		HeadingIndicator: float64(att.HeadingMag), HeadingIndicatorTrue: float64(att.HeadingTrue),
		MagneticVariation: float64(si.MagVar), VSI: float64(ad.VSFPM), RollDegrees: float64(att.Roll),
		Latitude: pos.Lat, Longitude: pos.Lon, TurnCoordinator: float64(att.TurnCoordinator),
		TurnRate: float64(att.TurnRate), BaroSettingMB: ad.BaroMB, GPSAltitude: float64(pos.AltFt),
	}
}

// Weather rebuilds fs.Weather.
func Weather(ad labels.AirDataRec, si labels.SimInfoRec) fs.Weather {
	return fs.Weather{OutsideAirTemperature: int32(ad.OATC), WindDirection: int32(si.WindDir), WindSpeed: int32(si.WindKt),
		WindNorthSouthSpeed: int32(si.WindNS), WindEastWestSpeed: int32(si.WindEW), ZuluTimeSec: si.ZuluSec}
}

func ToComNav(r fs.Radio) labels.ComNavRec {
	return labels.ComNavRec{ComName: r.ComName, Com1A: r.Com1ActiveFreq, Com1S: r.Com1StandbyFreq, Com2A: r.Com2ActiveFreq, Com2S: r.Com2StandbyFreq,
		NavName: r.NavName, Nav1A: r.Nav1ActiveFreq, Nav1S: r.Nav1StandbyFreq, Nav2A: r.Nav2ActiveFreq, Nav2S: r.Nav2StandbyFreq}
}

func ToXpdr(r fs.Radio) labels.XpdrRec {
	return labels.XpdrRec{Code: r.Transponder, State: r.TransponderState}
}

// ToAudio converts the simulator's audio panel. muted: the gateway has the
// marker sound off until the signal ends, so the marker is still selected.
func ToAudio(a fs.AudioState, muted bool) labels.AudioRec {
	r := labels.AudioRec{Mic: uint8(a.Transmitter), Listen: uint16(a.Listen), Known: uint16(a.Known)}
	if muted {
		r.Listen |= labels.ListenMKR
	}
	for _, s := range []struct {
		on  bool
		bit uint8
	}{{a.SensKnown, labels.AudioStateSensKnown}, {a.SensHigh, labels.AudioStateSensHigh}, {a.Outer, labels.AudioStateOuter}, {a.Middle, labels.AudioStateMiddle},
		{a.Inner, labels.AudioStateInner}, {muted, labels.AudioStateMuted}, {a.Transmitting, labels.AudioStateTransmitting}} {
		if s.on {
			r.State |= s.bit
		}
	}
	return r
}

// Radio rebuilds fs.Radio.
func Radio(c labels.ComNavRec, x labels.XpdrRec) fs.Radio {
	return fs.Radio{ComName: c.ComName, Com1ActiveFreq: c.Com1A, Com1StandbyFreq: c.Com1S, Com2ActiveFreq: c.Com2A, Com2StandbyFreq: c.Com2S,
		Transponder: x.Code, TransponderState: x.State, NavName: c.NavName, Nav1ActiveFreq: c.Nav1A, Nav1StandbyFreq: c.Nav1S,
		Nav2ActiveFreq: c.Nav2A, Nav2StandbyFreq: c.Nav2S}
}

func ToNavReceiver(n fs.Navigation) labels.NavReceiverRec {
	return labels.NavReceiverRec{Source: n.Source, CdiNeedle: n.CdiNeedle, CdiValid: n.CdiValid, ObsCourseMag: f(n.ObsCourseMag),
		ObsActive: n.ObsActive, DesiredTrackMag: f(n.DesiredTrackMag), GroundTrackMag: f(n.GroundTrackMag), BearingMag: f(n.BearingMag),
		BearingValid: n.BearingValid, ToFrom: n.ToFrom, StationIdent: n.StationIdent, DistanceNM: f(n.DistanceNM),
		CrossTrackM: f(n.CrossTrackM), GlideslopeDev: n.GlideslopeDev, GlideslopeValid: n.GlideslopeValid, FlightPhase: n.FlightPhase}
}

// Navigation rebuilds fs.Navigation.
func Navigation(r labels.NavReceiverRec) fs.Navigation {
	return fs.Navigation{Source: r.Source, CdiNeedle: r.CdiNeedle, CdiValid: r.CdiValid, ObsCourseMag: float64(r.ObsCourseMag),
		ObsActive: r.ObsActive, DesiredTrackMag: float64(r.DesiredTrackMag), GroundTrackMag: float64(r.GroundTrackMag),
		BearingMag: float64(r.BearingMag), BearingValid: r.BearingValid, ToFrom: r.ToFrom, StationIdent: r.StationIdent,
		DistanceNM: float64(r.DistanceNM), CrossTrackM: float64(r.CrossTrackM), GlideslopeDev: r.GlideslopeDev,
		GlideslopeValid: r.GlideslopeValid, FlightPhase: r.FlightPhase}
}

func ToAPState(a fs.Autopilot) labels.APStateRec {
	return labels.APStateRec{Master: a.Master, AirspeedHold: a.AirspeedHold, AltitudeHold: a.AltitudeHold, AttitudeHold: a.AttitudeHold,
		HeadingHold: a.HeadingHold, VsHold: a.VsHold, NavHold: a.NavHold, FLC: a.FLC, ApproachHold: a.ApproachHold,
		HeadingLock: a.HeadingLock, AltitudeLock: a.AltitudeLock, AltitudeTarget: a.AltitudeTarget, VerticalHoldLock: a.VerticalHoldLock,
		HeadingArm: a.HeadingArm, NavArm: a.NavArm, ApproachArm: a.ApproachArm, AltitudeArm: a.AltitudeArm, VSArm: a.VSArm, FLCArm: a.FLCArm,
		AirspeedTarget: f(a.AirspeedTarget), FDActive: a.FDActive, FDPitch: f(a.FDPitch), FDBank: f(a.FDBank)}
}

// Autopilot rebuilds fs.Autopilot.
func Autopilot(a labels.APStateRec) fs.Autopilot {
	return fs.Autopilot{Master: a.Master, AirspeedHold: a.AirspeedHold, AltitudeHold: a.AltitudeHold, AttitudeHold: a.AttitudeHold,
		HeadingHold: a.HeadingHold, VsHold: a.VsHold, NavHold: a.NavHold, FLC: a.FLC, ApproachHold: a.ApproachHold,
		HeadingLock: a.HeadingLock, AltitudeLock: a.AltitudeLock, AltitudeTarget: a.AltitudeTarget, VerticalHoldLock: a.VerticalHoldLock,
		HeadingArm: a.HeadingArm, NavArm: a.NavArm, ApproachArm: a.ApproachArm, AltitudeArm: a.AltitudeArm, VSArm: a.VSArm, FLCArm: a.FLCArm,
		AirspeedTarget: float64(a.AirspeedTarget), FDActive: a.FDActive, FDPitch: float64(a.FDPitch), FDBank: float64(a.FDBank)}
}

// Engines returns ENGINES items.
func ToEngines(es []fs.Engine) [][]byte {
	var out [][]byte
	for _, e := range es {
		out = append(out, labels.EngineRec{FuelPump: e.FuelPump, AntiIce: e.AntiIce, FuelValve: e.FuelValve, RPM: e.RPM,
			OilPressure: f(e.OilPressure), OilTemperature: f(e.OilTemperature), FuelFlow: f(e.FuelFlow), EGT: f(e.EGT), Vacuum: f(e.Vacuum),
			Units: e.Units, ManifoldInHg: f(e.ManifoldInHg), FuelFlowGPH: f(e.FuelFlowGPH), EGTF: f(e.EGTF), CHTF: f(e.CHTF),
			OilPSI: f(e.OilPSI), OilF: f(e.OilF), FuelPSI: f(e.FuelPSI)}.Append(nil))
	}
	return out
}

// ToAirframe returns the AIRFRAME record.
func ToAirframe(a fs.Airframe) labels.AirframeRec {
	return labels.AirframeRec{LeftMainGal: f(a.LeftMainGal), RightMainGal: f(a.RightMainGal), LeftAuxGal: f(a.LeftAuxGal),
		RightAuxGal: f(a.RightAuxGal), CenterGal: f(a.CenterGal), BusVolts: f(a.BusVolts), AltAmps: f(a.AltAmps),
		BatAmps: f(a.BatAmps), GLoad: f(a.GLoad), AOADeg: f(a.AOADeg), StallAOADeg: f(a.StallAOADeg), ZeroLiftAOADeg: f(a.ZeroLiftAOADeg)}
}

// Engines rebuilds []fs.Engine from ENGINES items.
func Engines(items [][]byte) []fs.Engine {
	var out []fs.Engine
	for _, it := range items {
		e := labels.DecodeEngine(it)
		out = append(out, fs.Engine{FuelPump: e.FuelPump, AntiIce: e.AntiIce, FuelValve: e.FuelValve, RPM: e.RPM,
			OilPressure: float64(e.OilPressure), OilTemperature: float64(e.OilTemperature), FuelFlow: float64(e.FuelFlow),
			EGT: float64(e.EGT), Vacuum: float64(e.Vacuum), Units: e.Units, ManifoldInHg: float64(e.ManifoldInHg),
			FuelFlowGPH: float64(e.FuelFlowGPH), EGTF: float64(e.EGTF), CHTF: float64(e.CHTF), OilPSI: float64(e.OilPSI),
			OilF: float64(e.OilF), FuelPSI: float64(e.FuelPSI)})
	}
	return out
}

func ToLandingGear(lg fs.LandingGear) labels.LandingGearRec {
	return labels.LandingGearRec{Left: int8(lg.Left), Right: int8(lg.Right), Nose: int8(lg.Nose)}
}

func LandingGear(r labels.LandingGearRec) fs.LandingGear {
	return fs.LandingGear{Left: int(r.Left), Right: int(r.Right), Nose: int(r.Nose)}
}

// ToSimFlightPlan returns the record and leg items.
func ToSimFlightPlan(fp fs.FlightPlan) (labels.SimFlightPlanRec, [][]byte) {
	var items [][]byte
	for _, l := range fp.Legs {
		items = append(items, labels.SimLegRec{Ident: l.Ident, DistanceNM: f(l.DistanceNM)}.Append(nil))
	}
	return labels.SimFlightPlanRec{ActiveLeg: uint16(fp.ActiveLeg), Scroll: uint16(fp.Scroll)}, items
}

func SimFlightPlan(r labels.SimFlightPlanRec, items [][]byte) fs.FlightPlan {
	fp := fs.FlightPlan{ActiveLeg: int(r.ActiveLeg), Scroll: int(r.Scroll)}
	for _, it := range items {
		l := labels.DecodeSimLeg(it)
		fp.Legs = append(fp.Legs, fs.FlightPlanLeg{Ident: l.Ident, DistanceNM: float64(l.DistanceNM)})
	}
	return fp
}

// ToSimGPSLeg converts the sim GPS active leg.
func ToSimGPSLeg(l fs.GPSLeg) labels.SimGPSLegRec {
	return labels.SimGPSLegRec{Valid: l.Valid, HasPrev: l.HasPrev, PrevLat: l.PrevLat, PrevLon: l.PrevLon, NextLat: l.NextLat, NextLon: l.NextLon}
}

// ToTraffic makes the TRAFFIC items: the targets nearest to the user's
// position (lat, lon) first, at most labels.MaxTraffic of them.
func ToTraffic(ts []fs.TrafficTarget, lat, lon float64) [][]byte {
	ts = append([]fs.TrafficTarget(nil), ts...)
	// an equirectangular distance is enough to order them
	d2 := func(t fs.TrafficTarget) float64 {
		dx := (t.Lon - lon) * math.Cos(lat*math.Pi/180)
		dy := t.Lat - lat
		return dx*dx + dy*dy
	}
	sort.SliceStable(ts, func(i, j int) bool { return d2(ts[i]) < d2(ts[j]) })
	if len(ts) > labels.MaxTraffic {
		ts = ts[:labels.MaxTraffic]
	}
	out := make([][]byte, 0, len(ts))
	for _, t := range ts {
		out = append(out, labels.TrafficRec{ID: t.ID, Lat: t.Lat, Lon: t.Lon, AltFt: f(t.AltFt), TrackTrue: f(t.TrackTrue),
			GSKt: f(t.GSKt), VSFpm: f(t.VSFpm), OnGround: t.OnGround}.Append(nil))
	}
	return out
}

// Traffic rebuilds the targets from TRAFFIC items.
func Traffic(items [][]byte) []fs.TrafficTarget {
	out := make([]fs.TrafficTarget, 0, len(items))
	for _, it := range items {
		r := labels.DecodeTraffic(it)
		out = append(out, fs.TrafficTarget{ID: r.ID, Lat: r.Lat, Lon: r.Lon, AltFt: float64(r.AltFt), TrackTrue: float64(r.TrackTrue),
			GSKt: float64(r.GSKt), VSFpm: float64(r.VSFpm), OnGround: r.OnGround})
	}
	return out
}

func f(v float64) float32 { return float32(v) }
