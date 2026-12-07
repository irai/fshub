package system50

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// TestDraw draws the programmer engaged in HDG with the GNSS switch on and
// ALT, the knob turned and the TRIM UP light on. Set STEC_SCREENSHOTS to a
// folder to save the PNG.
func TestDraw(t *testing.T) {
	p := NewPanel(DefaultConfig())
	in := level(0, true)
	in.Steer = SteerInput{OK: true, Course: 100}
	in.Servo.Load = 0.3
	p.A.Step(in)
	p.A.Press("ON/OFF")
	p.A.Knob("TURN", 3)
	for _, k := range []string{"PUSH", "GNSS", "ALT"} {
		p.A.Press(k)
	}
	p.A.Step(in)
	in.Now = in.Now.Add(4 * time.Second) // the load lights TRIM UP after 3 s
	_, st := p.A.Step(in)
	if !st.TrimUp || st.TrimFlash {
		t.Fatalf("trim lights %+v, want TRIM UP steady", st)
	}
	p.mu.Lock()
	p.st = st
	p.mu.Unlock()
	img := p.DrawScaled(2)
	if b := img.Bounds(); b.Dx() != 2*W || b.Dy() != 2*H {
		t.Fatalf("image %v, want %dx%d", b, 2*W, 2*H)
	}
	if dir := os.Getenv("STEC_SCREENSHOTS"); dir != "" {
		f, err := os.Create(filepath.Join(dir, "stec-system50.png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, img); err != nil {
			t.Fatal(err)
		}
	}
}
