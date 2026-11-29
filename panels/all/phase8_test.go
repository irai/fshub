package all

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/garmin/gtn625"
	"github.com/irai/fshub/panels/gdu"
	"github.com/irai/fshub/panels/instructor"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sensor"
	"github.com/irai/fshub/panels/sim/simtest"
	"github.com/irai/fshub/panels/simple"
)

func savePNG(t *testing.T, name string, img image.Image) {
	dir := os.Getenv("FSHUB_SCREENSHOTS")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	png.Encode(f, img)
}

func isRed(c interface{ RGBA() (r, g, b, a uint32) }) bool {
	r, g, b, _ := c.RGBA()
	return r>>8 > 200 && g>>8 < 90 && b>>8 < 90
}

// The GDU, AP controller, radio and instructor station working together:
// the instructor fails the sim's attitude and the GDU shows a red X.
func TestDisplaysControllersAndInstructor(t *testing.T) {
	synctest.Test(t, testDisplaysControllersAndInstructor)
}

func testDisplaysControllersAndInstructor(t *testing.T) {
	r := newRig(t, 3)
	r.sim.Update(func(f *simtest.FakeSim) {
		f.CI.PitchDegrees, f.CI.RollDegrees, f.CI.HeadingIndicator = 3, 10, 220
		f.AP = fs.Autopilot{Master: true, HeadingHold: true, HeadingLock: 220}
	})
	env := &navbus.Env{DB: navdb.Demo()}
	gtn := gtn625.New(env, "screen")
	d := gdu.New()
	apc := simple.NewAP()
	radio := simple.NewRadio()
	ios := instructor.New(env)
	r.ins[1].AddPanel("gtn", gtn)
	r.ins[1].AddPanel("gdu", d)
	r.ins[2].AddPanel("ap", apc)
	r.ins[2].AddPanel("radio", radio)
	r.ins[2].AddPanel("ios", ios)

	attitudeShown := func() bool {
		img := d.Draw()
		return !isRed(img.At(100, 37)) // the red X diagonal of the attitude area
	}
	waitFor(t, "GDU shows attitude", 5*time.Second, func() bool {
		_, ok := r.ins[1].Latest(labels.Attitude, 0)
		return ok && attitudeShown()
	})
	savePNG(t, "gdu.png", d.Draw())

	// the instructor fails AHRS#1: attitude flags, air data does not
	var ahrs, adc bus.Addr
	for _, p := range r.ins[2].Directory().List() {
		switch {
		case p.HasRole(sensor.RoleAHRS):
			ahrs = p.Addr
		case p.HasRole(sensor.RoleADC):
			adc = p.Addr
		}
	}
	if ahrs == 0 || adc == 0 {
		t.Fatal("no AHRS#1 or ADC#1 on the bus")
	}
	waitFor(t, "instructor on the bus", 3*time.Second, func() bool { return ios.Fail(ahrs, labels.Attitude, bus.FailureWarning) == nil })
	waitFor(t, "red X on the GDU", 3*time.Second, func() bool { return !attitudeShown() })
	waitFor(t, "air data still normal", 3*time.Second, func() bool {
		s, ok := r.ins[1].Latest(labels.AirData, adc)
		return ok && s.Status == bus.Normal
	})
	savePNG(t, "gdu-attitude-fail.png", d.Draw())
	ios.Fail(ahrs, labels.Attitude, bus.Normal)
	waitFor(t, "attitude restored", 3*time.Second, attitudeShown)

	// autopilot controller: NAV pressed, HDG knob turned
	// it is a unit of AP 1's controls: it shows the aircraft's heading bug
	waitFor(t, "AP controller shows the heading bug", 5*time.Second, func() bool {
		c, ok := apc.Ctl.APC()
		return ok && c.Heading == 220 && c.Modes&labels.APModeHDG != 0
	})
	apc.Key("NAV", false)
	apc.Knob("HDG", 3)
	// the gateway presses NAV and sets the bug three degrees on
	waitFor(t, "AP commands in the sim", 5*time.Second, func() bool {
		var nav, hdg bool
		for _, s := range r.sim.SetsCopy() {
			nav = nav || s == "set AP_NAV_HOLD 0 1"
			hdg = hdg || s == "set HEADING_BUG 0 223"
		}
		return nav && hdg
	})
	// radio: COM swap, once the radio has its COM system's frequencies
	waitFor(t, "the radio shows COM 1", 5*time.Second, func() bool {
		c, ok := radio.Ctl.Com()
		return ok && c.Active == 118100
	})
	radio.Key("COMSWAP", false)
	waitFor(t, "COM swap", 5*time.Second, func() bool {
		for _, s := range r.sim.SetsCopy() {
			if s == "set COM_RADIO_STANDBY_SWAP 1 1" {
				return true
			}
		}
		return false
	})
	savePNG(t, "ap.png", apc.Draw())
	savePNG(t, "radio.png", radio.Draw())

	// the GDU's CDI key moves the HSI to VLOC (one navigator: GPS -> VLOC)
	waitFor(t, "a nav source", 3*time.Second, func() bool {
		s, ok := r.ins[1].Latest(labels.CDISource, 0)
		return ok && labels.DecodeCDISource(s.Rec).Src != 0
	})
	d.Key("CDI", false)
	waitFor(t, "VLOC selected", 3*time.Second, func() bool {
		s, ok := r.ins[1].Latest(labels.CDISource, 0)
		return ok && labels.DecodeCDISource(s.Rec).VLOC
	})
}
