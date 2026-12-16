//go:build windows

package display

import (
	"context"
	"image"
	"testing"
	"time"
	"unsafe"

	"github.com/irai/fshub/bus"
)

// TestWindowInput: keyboard keys, wheel notches and the menu ticks reach
// the program.
func TestWindowInput(t *testing.T) {
	if !WindowsAvailable() {
		t.Skip("no desktop")
	}
	items := make(chan [2]int, 2)
	win, err := OpenWindow(WindowOptions{Title: "fshub input test", W: 200, H: 100,
		Items: []MenuItem{{ID: 1, Text: "Show controls", Checked: true}},
		OnItem: func(id int, on bool) {
			v := 0
			if on {
				v = 1
			}
			items <- [2]int{id, v}
		}})
	if err != nil {
		t.Skip("cannot open a window here:", err)
	}
	defer win.Close()
	pPostMessageW.Call(win.hwnd, wmKeyDown, 'H', 0)
	pPostMessageW.Call(win.hwnd, wmKeyDown, 0x25, 0) // left arrow
	for _, want := range []string{"H", "Left"} {
		select {
		case k := <-win.Keys():
			if k != want {
				t.Errorf("key %q, want %q", k, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("no key %s", want)
		}
	}
	// one notch away from you, with Shift, at the window's top-left corner
	var p point
	pClientToScreen.Call(win.hwnd, uintptr(unsafe.Pointer(&p)))
	lp := uintptr(uint16(p.x)) | uintptr(uint16(p.y))<<16
	pPostMessageW.Call(win.hwnd, wmMouseWheel, uintptr(wheelDelta)<<16|mkShift, lp)
	select {
	case tc := <-win.Touches():
		if tc.Wheel != 1 || !tc.Shift || tc.X != 0 || tc.Y != 0 {
			t.Errorf("wheel %+v, want one notch with Shift at 0,0", tc)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no wheel")
	}
	// the menu tick flips and is reported
	pPostMessageW.Call(win.hwnd, wmSysCommand, cmdOf(1), 0)
	select {
	case it := <-items:
		if it != [2]int{1, 0} {
			t.Errorf("item %v, want 1 off", it)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no menu item")
	}
}

// TestWindowOnTop: a window opened on top stays topmost when it is raised
// and through full screen, and the setting can be changed while it is open.
func TestWindowOnTop(t *testing.T) {
	if !WindowsAvailable() {
		t.Skip("no desktop")
	}
	win, err := OpenWindow(WindowOptions{Title: "fshub on top test", W: 200, H: 100, OnTop: true})
	if err != nil {
		t.Skip("cannot open a window here:", err)
	}
	defer win.Close()
	getLong, _ := windowLongProcs()
	is := func(step string, want bool) {
		t.Helper()
		// posted messages are handled in order: once this key is through,
		// so is what was posted before it
		pPostMessageW.Call(win.hwnd, wmKeyDown, 'H', 0)
		select {
		case <-win.Keys():
		case <-time.After(2 * time.Second):
			t.Fatalf("%s: the window does not answer", step)
		}
		const wsExTopmost = 0x8
		ex, _, _ := getLong.Call(win.hwnd, ^uintptr(19)) // GWL_EXSTYLE (-20)
		if got := ex&wsExTopmost != 0; got != want {
			t.Fatalf("%s: topmost %t, want %t", step, got, want)
		}
	}
	is("opened", true)
	win.Raise()
	is("raised", true)
	pPostMessageW.Call(win.hwnd, wmKeyDown, vkF11, 0)
	is("full screen", true)
	pPostMessageW.Call(win.hwnd, wmKeyDown, vkEscape, 0)
	is("normal again", true)
	win.SetOnTop(false)
	is("turned off", false)
	win.Raise()
	is("raised when off", false)
	win.SetOnTop(true)
	is("turned on", true)
}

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
	if err := win.Show(image.NewRGBA(image.Rect(0, 0, 1, 1))); err != nil {
		t.Fatal("Show on a closed window:", err) // nothing to do, not an error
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
