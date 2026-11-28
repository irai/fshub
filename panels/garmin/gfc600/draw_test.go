package gfc600

import (
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// savePNG saves a screen when GFC_SCREENSHOTS names a folder.
func savePNG(t *testing.T, name string, img image.Image) {
	dir := os.Getenv("GFC_SCREENSHOTS")
	if dir == "" {
		return
	}
	f, err := os.Create(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// TestScreens draws the controller in a few states and checks the touch
// areas match the keys drawn.
func TestScreens(t *testing.T) {
	p := NewPanel(DefaultConfig())
	in := level(time.Unix(1000, 0))
	step := func() {
		in.Now = in.Now.Add(stepRate)
		out := p.A.Step(in)
		p.mu.Lock()
		p.out = out
		p.mu.Unlock()
	}
	press := func(k string) { step(); p.A.Press(k); step() }

	step()
	savePNG(t, "gfc600-off.png", p.DrawScaled(2))

	in.SelAlt, in.VS = 7000, 500
	press("AP")
	press("HDG")
	press("VS")
	p.A.Wheel(2)
	step()
	in.Nav = NavInput{Source: "GPS", ID: "GPS 5", Valid: true, Course: 45, Dev: -0.8}
	press("NAV")
	savePNG(t, "gfc600-hdg-vs.png", p.DrawScaled(2))
	if st := p.State(); st.LatActive != "HDG" || st.LatArmed != "GPS" || st.VertActive != "VS" || st.VertArm1 != "ALTS" {
		t.Fatalf("state %+v", st)
	}

	in.Servo.Fault, in.Servo.Engaged = 1, 0
	for i := 0; i < 50; i++ {
		step()
	}
	savePNG(t, "gfc600-abnormal-disconnect.png", p.DrawScaled(2))

	for _, k := range keys {
		c := image.Pt((k.r.Min.X+k.r.Max.X)/2, (k.r.Min.Y+k.r.Max.Y)/2)
		if got := keyAt(c.X, c.Y); got != k.name {
			t.Errorf("touch at the middle of %s finds %q", k.name, got)
		}
	}
	if keyAt(wheelBox.Min.X+20, wheelBox.Min.Y+20) != "UP" || keyAt(wheelBox.Min.X+20, wheelBox.Max.Y-20) != "DN" {
		t.Error("wheel halves")
	}
}
