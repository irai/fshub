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
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/garmin/gdu1210"
	"github.com/irai/fshub/panels/garmin/gtn625"
	"github.com/irai/fshub/panels/instructor"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sensor"
	"github.com/irai/fshub/panels/sim/simtest"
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

// A GTN, a GDU 1210 and the instructor station working together: the
// instructor fails the sim's attitude and only the attitude flags, and the
// GDU's CDI key moves the HSI to VLOC. The GDU's red X is checked in
// panels/garmin/gdu1210.
func TestDisplaysAndInstructor(t *testing.T) {
	synctest.Test(t, testDisplaysAndInstructor)
}

func testDisplaysAndInstructor(t *testing.T) {
	r := newRig(t, 3)
	r.sim.Update(func(f *simtest.FakeSim) {
		f.CI.PitchDegrees, f.CI.RollDegrees, f.CI.HeadingIndicator = 3, 10, 220
	})
	env := &navbus.Env{DB: navdb.Demo()}
	gtn := gtn625.New(env, "screen")
	d := gdu1210.New()
	ios := instructor.New(env, "")
	r.ins[1].AddPanel("gtn", gtn)
	r.ins[1].AddPanel("gdu", d)
	r.ins[2].AddPanel("ios", ios)

	waitFor(t, "attitude on the bus", 5*time.Second, func() bool {
		_, ok := r.ins[1].Latest(labels.Attitude, 0)
		return ok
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
	waitFor(t, "attitude flagged", 3*time.Second, func() bool {
		s, ok := r.ins[1].Latest(labels.Attitude, ahrs)
		return ok && s.Status == bus.FailureWarning
	})
	waitFor(t, "air data still normal", 3*time.Second, func() bool {
		s, ok := r.ins[1].Latest(labels.AirData, adc)
		return ok && s.Status == bus.Normal
	})
	savePNG(t, "gdu-attitude-fail.png", d.Draw())
	ios.Fail(ahrs, labels.Attitude, bus.Normal)
	waitFor(t, "attitude restored", 3*time.Second, func() bool {
		s, ok := r.ins[1].Latest(labels.Attitude, ahrs)
		return ok && s.Status == bus.Normal
	})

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
