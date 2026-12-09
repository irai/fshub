//go:build linux && integration

package display

import (
	"image"
	"image/color"
	"testing"
	"time"
)

// TestLiveXWindow opens a window on the desktop in DISPLAY (an X desktop,
// XWayland, or WSLg), shows a frame and reads its pixels back from the
// server. Run from a Linux desktop session:
//
//	go test -tags integration -run LiveXWindow ./display
func TestLiveXWindow(t *testing.T) {
	if !WindowsAvailable() {
		t.Skip("no DISPLAY")
	}
	win, err := OpenWindow(WindowOptions{Title: "fshub X11 test", W: 240, H: 160})
	if err != nil {
		t.Fatal(err)
	}
	defer win.Close()
	w, h := win.Size()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := range h {
		for x := range w {
			img.Set(x, y, color.RGBA{uint8(x), uint8(y), 0x80, 0xff})
		}
	}
	// the window manager may take a moment to map the window; until it is
	// viewable GetImage fails
	var r []byte
	deadline := time.Now().Add(5 * time.Second)
	for {
		win.Show(img)
		r, err = win.x.call(xreq(xGetImage, 2).u32(win.id).u16(0).u16(0).u16(uint16(w)).u16(uint16(h)).u32(0xffffffff).done())
		if err == nil || time.Now().After(deadline) {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("read back: %v", err)
	}
	px := func(x, y int) [3]uint8 {
		v := le.Uint32(r[32+(y*w+x)*4:])
		s := win.x.scr
		return [3]uint8{uint8(v >> s.rShift), uint8(v >> s.gShift), uint8(v >> s.bShift)}
	}
	for _, p := range []image.Point{{0, 0}, {17, 3}, {w - 1, h - 1}} {
		want := [3]uint8{uint8(p.X), uint8(p.Y), 0x80}
		if got := px(p.X, p.Y); got != want {
			t.Errorf("pixel %v = %v, want %v", p, got, want)
		}
	}
	t.Logf("window %dx%d on %s, root %dx%d, depth %d", w, h, win.x.c.RemoteAddr(), win.x.scr.width, win.x.scr.height, win.x.scr.depth)
	if hold := 3 * time.Second; !testing.Short() {
		time.Sleep(hold) // long enough to see it
	}
}
