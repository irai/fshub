package display

import (
	"context"
	"image"
	"image/color"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/gns/gfx"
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

// recyclingPanel draws its frames from a pool and counts those handed back.
type recyclingPanel struct {
	fakePanel
	frames   gfx.FramePool
	recycled atomic.Int32
	newOnes  atomic.Int32
	seen     sync.Map // frames drawn
}

func (p *recyclingPanel) DrawScaled(s int) image.Image {
	c := p.frames.Canvas(200, 100, s)
	if _, old := p.seen.LoadOrStore(c.Img, true); !old {
		p.newOnes.Add(1)
	}
	c.Fill(c.Bounds(), gfx.White)
	return c.Img
}
func (p *recyclingPanel) Draw() image.Image { return p.DrawScaled(1) }
func (p *recyclingPanel) Recycle(img image.Image) {
	p.recycled.Add(1)
	p.frames.Put(img)
}

// TestRunRecyclesFrames checks Run hands each frame back to a panel that
// reuses them, changed or not, so the panel stops allocating frames.
func TestRunRecyclesFrames(t *testing.T) {
	dev := &fakeDev{touches: make(chan Touch, 4)}
	p := &recyclingPanel{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go Run(ctx, dev, func() bus.Panel { return p })
	time.Sleep(500 * time.Millisecond) // about 7 frames
	cancel()
	if n := p.recycled.Load(); n < 4 {
		t.Fatalf("frames handed back %d", n)
	}
	// the first frame (learning the size) is not handed back; after that one
	// frame at scale 4 goes round
	if n := p.newOnes.Load(); n > 2 {
		t.Fatalf("frames allocated %d, want at most 2", n)
	}
	dev.mu.Lock()
	defer dev.mu.Unlock()
	if c := dev.last.RGBAAt(400, 240); c != (color.RGBA{255, 255, 255, 255}) {
		t.Fatalf("centre %v", c)
	}
}

// fastPanel asks for its own frame rate.
type fastPanel struct{ recyclingPanel }

func (p *fastPanel) FPS() int { return 40 }

// TestRunFrameRate: a FrameRater is drawn at its own rate, the others at
// MaxFPS.
func TestRunFrameRate(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		slow, fast := &recyclingPanel{}, &fastPanel{}
		var shown atomic.Bool // the fast one
		ctx, cancel := context.WithCancel(context.Background())
		go Run(ctx, &fakeDev{touches: make(chan Touch)}, func() bus.Panel {
			if shown.Load() {
				return fast
			}
			return slow
		})
		time.Sleep(2 * time.Second)
		shown.Store(true)
		time.Sleep(2 * time.Second)
		shown.Store(false)
		time.Sleep(2 * time.Second)
		cancel()
		synctest.Wait()
		if n := slow.recycled.Load(); n < 4*MaxFPS-4 || n > 4*MaxFPS+1 {
			t.Errorf("%d frames in 4 s, want %d", n, 4*MaxFPS)
		}
		if n := fast.recycled.Load(); n < 2*40-4 || n > 2*40+1 {
			t.Errorf("%d frames in 2 s, want %d", n, 2*40)
		}
	})
}

// winDev is a device the user can resize and close, like a desktop window.
type winDev struct {
	fakeDev
	w, h   int
	closed chan struct{}
}

func (d *winDev) Size() (int, int) {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.w, d.h
}
func (d *winDev) Closed() <-chan struct{} { return d.closed }

func TestRunFollowsResizeAndClose(t *testing.T) {
	dev := &winDev{fakeDev: fakeDev{touches: make(chan Touch, 4)}, w: 400, h: 200, closed: make(chan struct{})}
	p := &fakePanel{}
	done := make(chan error, 1)
	go func() { done <- Run(context.Background(), dev, func() bus.Panel { return p }) }()
	waitFor := func(w, h int) {
		t.Helper()
		for end := time.Now().Add(2 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			dev.mu.Lock()
			img := dev.last
			dev.mu.Unlock()
			if img != nil && img.Rect.Dx() == w && img.Rect.Dy() == h {
				return
			}
		}
		t.Fatalf("no %dx%d frame", w, h)
	}
	waitFor(400, 200)
	// minimised: nothing is drawn, and Run carries on
	dev.mu.Lock()
	dev.w, dev.h = 0, 0
	dev.mu.Unlock()
	time.Sleep(150 * time.Millisecond)
	// resized: the unchanged panel is drawn again at the new size
	dev.mu.Lock()
	dev.w, dev.h = 600, 300
	dev.mu.Unlock()
	waitFor(600, 300)
	close(dev.closed)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("Run did not return when the device closed")
	}
}

func TestFit(t *testing.T) {
	if r := Fit(600, 266, 800, 480); r != image.Rect(0, 63, 800, 417) {
		t.Fatalf("fit %v", r)
	}
}
