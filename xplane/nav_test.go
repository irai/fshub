package xplane

import (
	"encoding/binary"
	"math"
	"testing"

	"github.com/irai/fshub/fs"
)

// rrefPacket builds an RREF reply: "RREF" + one byte, then (id, float32)
// pairs, little endian.
func rrefPacket(vals map[dataRef]float32) []byte {
	b := []byte("RREF,")
	for d, v := range vals {
		b = binary.LittleEndian.AppendUint32(b, uint32(d.id))
		b = binary.LittleEndian.AppendUint32(b, math.Float32bits(v))
	}
	return b
}

func newTestHandler() *XPlane12 {
	return &XPlane12{notification: fs.NewNotification(), fplIdents: map[int]string{}}
}

func navIDVals(radio int, ident string, vals map[dataRef]float32) {
	for i := 0; i < navIDLen; i++ {
		var c float32
		if i < len(ident) {
			c = float32(ident[i])
		}
		vals[varNavID[radio][i]] = c
	}
}

func TestNavigationNAV1(t *testing.T) {
	h := newTestHandler()
	vals := map[dataRef]float32{
		varHSISelector:     0,
		varNav1HdefDots:    -1.25,
		varNav1Course:      158,
		varNav1ToFrom:      1,
		varNav1Horizontal:  1,
		varNav1Vertical:    1,
		varNav1VdefDots:    0.5,
		varNav1Bearing:     161,
		varNav1HasDME:      1,
		varNav1DMEDistance: 7.2,
		// GPS values that must not leak into the VLOC data
		varGPSBearing:  45,
		varGPSDistance: 50000,
		varGPSVdefDots: 2,
	}
	navIDVals(0, "IKS", vals)
	h.processRREF(rrefPacket(vals))

	n := h.GetNavigation()
	want := fs.Navigation{
		Source:          "VOR1",
		CdiNeedle:       -63,
		CdiValid:        true,
		ObsCourseMag:    158,
		DesiredTrackMag: 158,
		BearingMag:      161,
		BearingValid:    true,
		ToFrom:          "TO",
		StationIdent:    "IKS",
		DistanceNM:      float64(float32(7.2)),
		GlideslopeDev:   25,
		GlideslopeValid: true,
	}
	n.GroundTrackMag, n.FlightPhase = 0, ""
	if n != want {
		t.Errorf("navigation\n got %+v\nwant %+v", n, want)
	}
}

func TestNavigationNAV2NoSignal(t *testing.T) {
	h := newTestHandler()
	vals := map[dataRef]float32{
		varHSISelector:     1,
		varNav2Course:      90,
		varNav2ToFrom:      0, // flag
		varNav2Horizontal:  0,
		varNav2HasDME:      0,
		varNav2DMEDistance: 12,
		// NAV1 has a glideslope; NAV2 must not show it
		varNav1Vertical: 1,
		varNav1VdefDots: 1,
	}
	h.processRREF(rrefPacket(vals))

	n := h.GetNavigation()
	if n.Source != "VOR2" || n.CdiValid || n.BearingValid || n.ToFrom != "" || n.DistanceNM != 0 || n.GlideslopeValid || n.GlideslopeDev != 0 {
		t.Errorf("NAV2 without a signal: %+v", n)
	}
}

func TestNavigationGPSFlightPlanIdent(t *testing.T) {
	h := newTestHandler()
	vals := map[dataRef]float32{varHSISelector: 0, varDestinationIndex: 1, varGPSDistance: 1852 * 3}
	navIDVals(0, "SY", vals)
	h.processRREF(rrefPacket(vals))
	fp := h.GetFlightPlan()
	if len(fp.Legs) != 2 || fp.Legs[1].Ident != "" || fp.Legs[1].DistanceNM != 3 {
		t.Errorf("flight plan on NAV1 took the VOR ident or DME: %+v", fp)
	}
}

func TestHSISelector(t *testing.T) {
	for _, tt := range []struct {
		index uint32
		value float32
		want  float32
	}{{1, 0, 0}, {2, 0, 1}, {0, 0, 0}, {1, 1, 2}} {
		if got := xplaneHSISelector(tt.index, tt.value); got != tt.want {
			t.Errorf("xplaneHSISelector(%d, %v) = %v, want %v", tt.index, tt.value, got, tt.want)
		}
	}
}

func TestComFreq(t *testing.T) {
	h := newTestHandler()
	h.processRREF(rrefPacket(map[dataRef]float32{
		varAircraftRadioCom1:        118300,
		varAircraftRadioCom1Standby: 132805,
		varAircraftRadioCom2:        121025,
	}))
	r := h.GetRadio()
	if r.Com1ActiveFreq != "118.30" || r.Com1StandbyFreq != "132.805" || r.Com2ActiveFreq != "121.025" {
		t.Errorf("COM frequencies: %q %q %q", r.Com1ActiveFreq, r.Com1StandbyFreq, r.Com2ActiveFreq)
	}
}
