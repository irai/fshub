//go:build windows

package display

import (
	"context"
	"image"
	"testing"
	"time"

	"github.com/irai/fshub/bus"
)

// TestWindow opens a real window for a moment: it shows a panel, follows
// a resize, and tells a close by the user from a Close by fshub.
func TestWindow(t *testing.T) {
	if !WindowsAvailable() {
		t.Skip("no desktop")
	}
	placed := make(chan Placement, 4)
	win, err := OpenWindow(WindowOptions{Title: "fshub test", W: 200, H: 100, OnPlace: func(p Placement) { placed <- p }})
	if err != nil {
		t.Skip("cannot open a window here:", err) // a service session has no desktop
	}
	w, h := win.Size()
	if w < 200 || h < 100 {
		t.Fatalf("client %dx%d, want at least 200x100", w, h)
	}
	p := &fakePanel{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- Run(ctx, win, func() bus.Panel { return p }) }()
	waitPix := func() {
		t.Helper()
		for end := time.Now().Add(2 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			win.mu.Lock()
			pw, ph, cw, ch := win.pw, win.ph, win.w, win.h
			win.mu.Unlock()
			if pw > 0 && pw == cw && ph == ch {
				return
			}
		}
		t.Fatal("no frame at the window's size")
	}
	waitPix()
	// Show converts RGBA to the BGRA Windows takes; the white panel stays white
	win.mu.Lock()
	px := win.pix[(win.ph/2*win.pw+win.pw/2)*4:]
	white := px[0] == 0xff && px[1] == 0xff && px[2] == 0xff
	win.mu.Unlock()
	if !white {
		t.Fatalf("centre pixel % x, want white", px[:4])
	}

	// F11 goes full screen on the monitor and reports it
	pPostMessageW.Call(win.hwnd, wmKeyDown, vkF11, 0)
	select {
	case pl := <-placed:
		if !pl.Full || pl.W <= 0 {
			t.Fatalf("placement %+v, want full screen with the normal size kept", pl)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no placement after F11")
	}
	waitPix() // drawn again at the monitor's size
	pPostMessageW.Call(win.hwnd, wmKeyDown, vkEscape, 0)
	select {
	case pl := <-placed:
		if pl.Full {
			t.Fatalf("placement %+v after Esc, want not full screen", pl)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no placement after Esc")
	}

	// the user closes it: Run returns and the close counts as the user's
	pPostMessageW.Call(win.hwnd, wmClose, 0, 0)
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Run did not return when the window closed")
	}
	if !win.UserClosed() {
		t.Fatal("closed by the user, but UserClosed is false")
	}
	if err := win.Show(image.NewRGBA(image.Rect(0, 0, 1, 1))); err == nil {
		t.Fatal("Show on a closed window, want an error")
	}
	win.Close() // harmless after the user closed it

	// Close from fshub is not the user's
	win2, err := OpenWindow(WindowOptions{Title: "fshub test 2"})
	if err != nil {
		t.Fatal(err)
	}
	win2.Close()
	select {
	case <-win2.Closed():
	default:
		t.Fatal("Close returned before the window was gone")
	}
	if win2.UserClosed() {
		t.Fatal("Close counted as the user's")
	}
}
