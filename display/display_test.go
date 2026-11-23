package display

import (
	"context"
	"image"
	"image/color"
	"sync"
	"testing"
	"time"

	"github.com/irai/fshub/bus"
)

type fakeDev struct {
	mu      sync.Mutex
	shows   int
	last    *image.RGBA
	touches chan Touch
}

func (d *fakeDev) Size() (int, int) { return 800, 480 } // the Pi 7" screen
func (d *fakeDev) Show(img *image.RGBA) error {
	d.mu.Lock()
	d.shows++
	d.last = img
	d.mu.Unlock()
	return nil
}
func (d *fakeDev) Touches() <-chan Touch { return d.touches }
func (d *fakeDev) Close() error          { return nil }

// a 200x100 panel that is white with a touch log
type fakePanel struct {
	mu      sync.Mutex
	touched []image.Point
	scaled  int
}

func (p *fakePanel) Descriptor() bus.Descriptor                { return bus.Descriptor{} }
func (p *fakePanel) Run(ctx context.Context, _ bus.Port) error { return nil }
func (p *fakePanel) Draw() image.Image                         { return p.DrawScaled(1) }
func (p *fakePanel) DrawScaled(s int) image.Image {
	p.mu.Lock()
	p.scaled = s
	p.mu.Unlock()
	img := image.NewRGBA(image.Rect(0, 0, 200*s, 100*s))
	for i := range img.Pix {
		img.Pix[i] = 0xff
	}
	return img
}
func (p *fakePanel) Key(string, bool) {}
func (p *fakePanel) Knob(string, int) {}
func (p *fakePanel) Touch(x, y int) {
	p.mu.Lock()
	p.touched = append(p.touched, image.Pt(x, y))
	p.mu.Unlock()
}
func (p *fakePanel) Drag(x, y, dx, dy int) {}

func TestRunScalesAndMapsTouch(t *testing.T) {
	dev := &fakeDev{touches: make(chan Touch, 4)}
	p := &fakePanel{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go Run(ctx, dev, func() bus.Panel { return p })
	time.Sleep(300 * time.Millisecond)
	p.mu.Lock()
	scaled := p.scaled
	p.mu.Unlock()
	if scaled != 4 { // 800x480 fits 200x100 four times
		t.Fatalf("scale %d, want 4", scaled)
	}
	dev.mu.Lock()
	shows := dev.shows
	img := dev.last
	dev.mu.Unlock()
	if shows != 1 { // a plain white panel looks the same at every scale: frames that don't change are not re-sent
		t.Fatalf("frames shown %d, want 1", shows)
	}
	// the panel fills the width (800x400 at y 40..440); corners are black
	if c := img.RGBAAt(400, 240); c != (color.RGBA{255, 255, 255, 255}) {
		t.Fatalf("centre %v", c)
	}
	if c := img.RGBAAt(400, 10); c.R != 0 {
		t.Fatalf("letterbox %v", c)
	}
	dev.touches <- Touch{X: 400, Y: 240, Down: true} // the middle of the screen
	dev.touches <- Touch{X: 400, Y: 240, Down: false}
	time.Sleep(50 * time.Millisecond)
	p.mu.Lock()
	defer p.mu.Unlock()
	if len(p.touched) != 1 || p.touched[0] != image.Pt(100, 50) {
		t.Fatalf("touches %v, want [(100,50)]", p.touched)
	}
}

func TestPickerButtons(t *testing.T) {
	img, rects := PickerImage(800, 480, []Choice{{"garmin.gtn625", "GTN 625"}, {"garmin.gns530", "GNS 530"}})
	if img.Bounds().Dx() != 800 || len(rects) != 2 || rects[0].Overlaps(rects[1]) {
		t.Fatalf("picker: %v", rects)
	}
}

func TestFit(t *testing.T) {
	if r := Fit(600, 266, 800, 480); r != image.Rect(0, 63, 800, 417) {
		t.Fatalf("fit %v", r)
	}
}
