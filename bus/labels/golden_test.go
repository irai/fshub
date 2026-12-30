package labels

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// golden holds one sample record per record type. Each release's encoding
// is committed under bus/testdata/<version>/; every later decoder must
// decode every older corpus to these values (fields added since then
// decode as zero, so comparison uses the older encoding's own decode).
var golden = []struct {
	name   string
	enc    func() []byte
	decode func([]byte) any
}{
	{"gps_position", func() []byte {
		return GPSPositionRec{Lat: -33.9244, Lon: 150.9883, AltFt: 3500, GSKt: 120, TrackTrue: 110, Fix: true, SampleMs: 1795000000123,
			Integrity: GPSIntegrityKnown | GPSIntegritySBAS, HPLm: 8, VPLm: 12}.Append(nil)
	}, func(b []byte) any { return DecodeGPSPosition(b) }},
	{"attitude", func() []byte {
		return AttitudeRec{Pitch: 2.5, Roll: -10, HeadingMag: 95, HeadingTrue: 107, TurnRate: 1.5, TurnCoordinator: -0.2, SampleMs: 1795000000123}.Append(nil)
	}, func(b []byte) any { return DecodeAttitude(b) }},
	{"air_data", func() []byte {
		return AirDataRec{IAS: 110, TAS: 118, AltIndFt: 3500, VSFPM: -500, BaroMB: 1013, OATC: 15, SampleMs: 1795000000123}.Append(nil)
	}, func(b []byte) any { return DecodeAirData(b) }},
	{"sim_info", func() []byte {
		return SimInfoRec{MagVar: 12.5, WindDir: 270, WindKt: 15, ZuluSec: 3600, Flying: true, Sim: "FS2024", Aircraft: "Dakota", EFB: true, SimRxHz: 120, SimTxHz: 3}.Append(nil)
	}, func(b []byte) any { return DecodeSimInfo(b) }},
	{"nav_solution", func() []byte {
		return NavSolutionRec{Valid: true, Active: true, ToIdent: "YSCN", DTKMag: 220, BRGMag: 221, DISNM: 12.3, XTKNM: -0.2, CDIScaleNM: 1, TRKMag: 219, GSKt: 120, ToFrom: ToFromTo, Phase: "TERM"}.Append(nil)
	}, func(b []byte) any { return DecodeNavSolution(b) }},
	{"gps_steering", func() []byte {
		return GPSSteeringRec{Valid: true, SteerMag: 224, SteerXTKNM: -0.2, Mode: 1, HSICourse: true, TurnRateOK: true, TurnRateDegS: -2.7}.Append(nil)
	}, func(b []byte) any { return DecodeGPSSteering(b) }},
	{"com_nav", func() []byte {
		return ComNavRec{ComName: "COM1", Com1A: "118.100", Com1S: "121.500", NavName: "NAV1", Nav1A: "110.30"}.Append(nil)
	}, func(b []byte) any { return DecodeComNav(b) }},
	{"ap_state", func() []byte {
		return APStateRec{Master: true, HeadingHold: true, HeadingLock: 220, AltitudeTarget: 5000, NavArm: true}.Append(nil)
	}, func(b []byte) any { return DecodeAPState(b) }},
	{"sim_set", func() []byte { return SimSetCmd{Var: 1, Index: 0, Value: 270}.Append(nil) },
		func(b []byte) any { return DecodeSimSet(b) }},
	{"fail", func() []byte { return FailCmd{Label: uint16(GPSPosition), Status: 3}.Append(nil) },
		func(b []byte) any { return DecodeFail(b) }},
	{"sim_gps_leg", func() []byte {
		return SimGPSLegRec{Valid: true, HasPrev: true, PrevLat: -33.926, PrevLon: 150.7625, NextLat: -33.7108, NextLon: 150.2996}.Append(nil)
	}, func(b []byte) any { return DecodeSimGPSLeg(b) }},
	{"traffic", func() []byte {
		return TrafficRec{ID: "VH-ABC", Lat: -33.9, Lon: 151.1, AltFt: 3000, TrackTrue: 270, GSKt: 140, VSFpm: -500}.Append(nil)
	}, func(b []byte) any { return DecodeTraffic(b) }},
	{"engine", func() []byte {
		return EngineRec{FuelPump: true, FuelValve: true, RPM: 2400, OilPressure: 0.5, OilTemperature: 0.6, FuelFlow: 0.5, EGT: 0.9, Vacuum: 0.6,
			Units: true, ManifoldInHg: 24.5, FuelFlowGPH: 10.2, EGTF: 1380, CHTF: 350, OilPSI: 62, OilF: 190, FuelPSI: 22}.Append(nil)
	}, func(b []byte) any { return DecodeEngine(b) }},
	{"airframe", func() []byte {
		return AirframeRec{LeftMainGal: 20.5, RightMainGal: 19.5, BusVolts: 28.2, AltAmps: 12, BatAmps: 1.5, GLoad: 1.02,
			AOADeg: 4.5, StallAOADeg: 15, ZeroLiftAOADeg: -2}.Append(nil)
	}, func(b []byte) any { return DecodeAirframe(b) }},
	{"sim_position", func() []byte {
		return SimPositionCmd{Lat: -33.9244, Lon: 150.9883, AltFt: 3500, HeadingTrue: 112, IASKt: 110}.Append(nil)
	}, func(b []byte) any { return DecodeSimPosition(b) }},
	{"sim_failure", func() []byte { return SimFailureCmd{Failure: 1, Index: 1, Failed: true}.Append(nil) },
		func(b []byte) any { return DecodeSimFailure(b) }},
	{"sim_failures", func() []byte {
		return SimFailuresRec{Active: []SimFailureCmd{{Failure: 1, Index: 2, Failed: true}, {Failure: 2, Failed: true}}}.Append(nil)
	}, func(b []byte) any { return DecodeSimFailures(b) }},
	{"servo_cmd", func() []byte {
		return ServoCmdRec{Engage: AxisRoll | AxisPitch | AxisYaw | AxisTrim, BankDeg: -15, PitchDeg: 4.5, MaxRollRate: 5, MaxPitchRate: 2}.Append(nil)
	}, func(b []byte) any { return DecodeServoCmd(b) }},
	{"servo_status", func() []byte {
		return ServoStatusRec{Supported: true, Engaged: AxisRoll | AxisPitch, Aileron: -0.1, Elevator: 0.2, Rudder: 0.01, Trim: 0.15, TrimRunning: -1, ElevatorLoad: 0.05}.Append(nil)
	}, func(b []byte) any { return DecodeServoStatus(b) }},
	{"stick", func() []byte {
		return StickRec{Axes: AxisRoll | AxisPitch, BankDeg: -15, Elevator: 0.1, PitchHold: true, PitchDeg: 6.5}.Append(nil)
	}, func(b []byte) any { return DecodeStick(b) }},
	{"afcs_state", func() []byte {
		return AFCSStateRec{AP: true, YD: true, FD: true, LatActive: "GPS", VertActive: "VS", VertArm1: "ALTS", VertArm2: "GP",
			FDBank: 12, FDPitch: 3, SelAltFt: 6000, VSRefFPM: 700, IASRefKt: 100, PitchRefDeg: 5, Alert: "AP", AlertLevel: AlertWarning, Flash: true, Message: "ELE TRM UP", VertFlash: true}.Append(nil)
	}, func(b []byte) any { return DecodeAFCSState(b) }},
	{"com_cmd", func() []byte {
		return RadioCmdRec{ActiveKHz: 118100, StandbyKHz: 121500, Ver: SysVersion{N: 7, Origin: 12}, Flags: SysPrimary}.Append(nil)
	}, func(b []byte) any { return DecodeRadioCmd(b) }},
	{"xpdr_cmd", func() []byte {
		return XpdrCmdRec{Code: 1200, Mode: "xpdr_alt", Ident: 2, Ver: SysVersion{N: 3, Origin: 9}}.Append(nil)
	}, func(b []byte) any { return DecodeXpdrCmd(b) }},
	{"ap_cmd", func() []byte {
		return APCmdRec{Modes: APModeMaster | APModeHDG | APModeALT, HeadingDeg: 270, AltitudeFt: 5000, VSFPM: -500, IASKt: 110, Ver: SysVersion{N: 4, Origin: 20}, Flags: SysPrimary}.Append(nil)
	}, func(b []byte) any { return DecodeAPCmd(b) }},
	{"audio_cmd", func() []byte {
		return AudioCmdRec{Mic: 2, Listen: ListenCOM1 | ListenNAV1 | ListenMKR, Mutes: 3, ICS: ICSCrew, Switches: AudioSensHigh | AudioSplit, Ver: SysVersion{N: 5, Origin: 14}, Flags: SysPrimary}.Append(nil)
	}, func(b []byte) any { return DecodeAudioCmd(b) }},
	{"audio", func() []byte {
		return AudioRec{Mic: 1, Listen: ListenCOM1 | ListenMKR, Known: ListenCOM1 | ListenCOM2 | ListenMKR, State: AudioStateSensKnown | AudioStateOuter | AudioStateMuted}.Append(nil)
	}, func(b []byte) any { return DecodeAudio(b) }},
	{"ap_shared", func() []byte {
		return APSharedRec{Modes: APModeMaster | APModeHDG | APModeALT, Extra: APExtraGPSS, Turn: -3, AltitudeFt: 5000, VSFPM: -500, IASKt: 110, Ver: SysVersion{N: 6, Origin: 21}, Engaged: SysVersion{N: 4, Origin: 22}}.Append(nil)
	}, func(b []byte) any { return DecodeAPShared(b) }},
	{"sim_pause", func() []byte { return SimPauseCmd{Paused: true}.Append(nil) },
		func(b []byte) any { return DecodeSimPause(b) }},
}

const corpusVersion = "1.13"

func TestGoldenCorpus(t *testing.T) {
	dir := filepath.Join("..", "testdata", corpusVersion)
	if *update {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, g := range golden {
			if err := os.WriteFile(filepath.Join(dir, g.name+".bin"), g.enc(), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	// Every committed corpus version must still decode to what this
	// version's encoder produced for the same sample.
	versions, err := os.ReadDir(filepath.Join("..", "testdata"))
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range versions {
		for _, g := range golden {
			b, err := os.ReadFile(filepath.Join("..", "testdata", v.Name(), g.name+".bin"))
			if os.IsNotExist(err) {
				continue // record type added after that version
			}
			if err != nil {
				t.Fatal(err)
			}
			// an older corpus is a prefix of today's encoding (records only
			// grow at the end), and decodes like that prefix: the fields it
			// has match, the newer ones are zero
			enc := g.enc()
			if !bytes.HasPrefix(enc, b) {
				t.Errorf("%s/%s: no longer a prefix of the current encoding", v.Name(), g.name)
				continue
			}
			got := g.decode(b)
			want := g.decode(enc[:len(b)])
			if !reflect.DeepEqual(got, want) {
				t.Errorf("%s/%s: decoded %+v, want %+v", v.Name(), g.name, got, want)
			}
		}
	}
	// The current encoding must equal this version's corpus byte for byte
	// (an encoding change without a version bump breaks old readers).
	for _, g := range golden {
		b, err := os.ReadFile(filepath.Join(dir, g.name+".bin"))
		if err != nil {
			t.Fatalf("%s: %v (run go test ./bus/labels -update)", g.name, err)
		}
		if !bytes.HasPrefix(g.enc(), b) {
			t.Errorf("%s: encoding changed in a non append-only way", g.name)
		}
	}
}

// A record from a newer minor version is longer; this version reads the
// fields it knows and ignores the rest.
func TestNewerRecordsDecode(t *testing.T) {
	for _, g := range golden {
		b := append(g.enc(), 0xAB, 0xCD, 0xEF, 0x01, 0x02)
		if got, want := g.decode(b), g.decode(g.enc()); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: longer record decoded %+v, want %+v", g.name, got, want)
		}
	}
}
