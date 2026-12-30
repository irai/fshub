package usbcontrol

import (
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/hid"
)

// TestLiveLight blinks one light, to find out what a bit is: USB_LIGHT is the
// byte (1 to 4) and the bit (0 to 7), "4.0", and it blinks for 3 minutes.
func TestLiveLight(t *testing.T) {
	at := os.Getenv("USB_LIGHT")
	if len(at) != 3 || at[0] < '1' || at[0] > '4' || at[2] < '0' || at[2] > '7' {
		t.Skip("set USB_LIGHT to a byte and a bit, 4.0")
	}
	paths, err := hid.List(bravo.VID, bravo.PID)
	if err != nil || len(paths) == 0 {
		t.Fatalf("no Bravo: %v", err)
	}
	d, err := hid.Open(paths[0])
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	for range 60 {
		b := make([]byte, 5)
		b[at[0]-'0'] = 1 << (at[2] - '0')
		for _, r := range [][]byte{b, make([]byte, 5)} {
			if err := d.SetFeature(r); err != nil {
				t.Fatal(err)
			}
			time.Sleep(1500 * time.Millisecond)
		}
	}
}

// TestLiveLights lights a real Bravo's lights one after the other, to be
// checked by eye, and leaves them off. It runs only when asked, for this
// many rounds of 17 seconds:
//
//	$env:USB_LIGHTS="1"; go test ./panels/adapters/usbcontrol -run TestLiveLights -v
func TestLiveLights(t *testing.T) {
	rounds, _ := strconv.Atoi(os.Getenv("USB_LIGHTS"))
	if rounds == 0 {
		t.Skip("set USB_LIGHTS to a number of rounds")
	}
	paths, err := hid.List(bravo.VID, bravo.PID)
	if err != nil || len(paths) == 0 {
		t.Fatalf("no Bravo: %v", err)
	}
	d, err := hid.Open(paths[0])
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	defer func() { d.SetFeature(bravoLights(State{}, false)) }()
	leg := func(l, n, r int8) State { return State{Gear: labels.LandingGearRec{Left: l, Nose: n, Right: r}} }
	var steps []State
	for _, m := range []uint16{labels.APModeHDG, labels.APModeNAV, labels.APModeAPR, labels.APModeALT, labels.APModeVS, labels.APModeFLC, labels.APModeMaster} {
		steps = append(steps, State{Modes: m})
	}
	steps = append(steps, leg(1, 0, 0), leg(0, 1, 0), leg(0, 0, 1), leg(2, 0, 0), leg(0, 2, 0), leg(0, 0, 2),
		State{Sys: map[string]float32{"FUEL_PUMP": 1}}, State{Sys: map[string]float32{"PARKING_BRAKE": 1}}, State{}, State{})
	for range rounds {
		for _, s := range steps {
			if err := d.SetFeature(bravoLights(s, true)); err != nil {
				t.Fatal(err)
			}
			time.Sleep(time.Second)
		}
	}
}
