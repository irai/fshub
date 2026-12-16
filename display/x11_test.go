package display

import (
	"encoding/binary"
	"image"
	"image/color"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestParseDisplay(t *testing.T) {
	cases := []struct {
		in                    string
		network, addr, number string
		screen                int
		bad                   bool
	}{
		{in: ":0", network: "unix", addr: "/tmp/.X11-unix/X0", number: "0"},
		{in: ":1.2", network: "unix", addr: "/tmp/.X11-unix/X1", number: "1", screen: 2},
		{in: "unix:3", network: "unix", addr: "/tmp/.X11-unix/X3", number: "3"},
		{in: "pi4:10.0", network: "tcp", addr: "pi4:6010", number: "10"},
		{in: "[::1]:0", network: "tcp", addr: "[::1]:6000", number: "0"},
		{in: "/private/tmp/launch-x/org.xquartz:0", network: "unix", addr: "/private/tmp/launch-x/org.xquartz", number: "0"},
		{in: "nothing", bad: true},
		{in: ":x", bad: true},
	}
	for _, c := range cases {
		d, err := parseDisplay(c.in)
		if c.bad {
			if err == nil {
				t.Errorf("%q: no error", c.in)
			}
			continue
		}
		if err != nil || d.network != c.network || d.addr != c.addr || d.number != c.number || d.screen != c.screen {
			t.Errorf("%q = %+v, %v", c.in, d, err)
		}
	}
}

func TestXauth(t *testing.T) {
	entry := func(family uint16, addr, num, name, data string) []byte {
		b := binary.BigEndian.AppendUint16(nil, family)
		for _, f := range []string{addr, num, name, data} {
			b = binary.BigEndian.AppendUint16(b, uint16(len(f)))
			b = append(b, f...)
		}
		return b
	}
	var file []byte
	file = append(file, entry(familyLocal, "other", "0", "MIT-MAGIC-COOKIE-1", "wrong host")...)
	file = append(file, entry(familyLocal, "pc", "1", "MIT-MAGIC-COOKIE-1", "wrong display")...)
	file = append(file, entry(familyLocal, "pc", "0", "XDM-AUTHORIZATION-1", "other scheme")...)
	file = append(file, entry(familyLocal, "pc", "0", "MIT-MAGIC-COOKIE-1", "cookie")...)
	file = append(file, entry(familyInternet, "\xc0\xa8\x01\x05", "0", "MIT-MAGIC-COOKIE-1", "tcp cookie")...)
	entries := parseXauth(append(file, 0, 1, 0)) // a cut-off record at the end is ignored
	if len(entries) != 5 {
		t.Fatalf("%d entries", len(entries))
	}
	d, _ := parseDisplay(":0")
	if name, data := pickXauth(entries, d, "pc"); name != "MIT-MAGIC-COOKIE-1" || string(data) != "cookie" {
		t.Errorf("local: %q %q", name, data)
	}
	d, _ = parseDisplay("192.168.1.5:0")
	if _, data := pickXauth(entries, d, "pc"); string(data) != "tcp cookie" {
		t.Errorf("tcp: %q", data)
	}
	d, _ = parseDisplay(":5")
	if name, _ := pickXauth(entries, d, "pc"); name != "" {
		t.Errorf("no cookie for :5, got %q", name)
	}
}

func TestDPIFromResources(t *testing.T) {
	for in, want := range map[string]int{
		"Xft.antialias:\t1\nXft.dpi:\t192\n": 192,
		"Xft.dpi: 120.5":                     121,
		"Xcursor.size: 24":                   96,
		"Xft.dpi: 9000":                      96,
	} {
		if got := dpiFromResources(in); got != want {
			t.Errorf("%q: %d, want %d", in, got, want)
		}
	}
}

func TestKeyName(t *testing.T) {
	for sym, want := range map[uint32]string{
		'a': "A", 'Z': "Z", '7': "7", 0xffb3: "3", 0xff52: "Up", 0xff98: "Right",
		0xff0d: "Enter", 0xff8d: "Enter", 0xff55: "PageUp", '=': "Plus", 0xffad: "Minus", 0xffc8: "",
	} {
		if got := keyName(sym); got != want {
			t.Errorf("%#x: %q, want %q", sym, got, want)
		}
	}
}

// fakeX is an X server on a net.Pipe, enough for openXWindow: it answers
// the requests that have replies and records the rest.
type fakeX struct {
	t     *testing.T
	c     net.Conn
	wmu   sync.Mutex
	seq   uint16
	atoms map[string]uint32
	reqs  chan []byte
	// what it sends back
	maxReq  uint16
	dpi     string
	keySyms map[byte]uint32 // keycode -> keysym
}

const (
	fakeRoot   = 0x100
	fakeVisual = 0x21
)

func newFakeX(t *testing.T) (*fakeX, net.Conn) {
	srv, cli := net.Pipe()
	f := &fakeX{t: t, c: srv, atoms: map[string]uint32{}, reqs: make(chan []byte, 4096), maxReq: 1000,
		keySyms: map[byte]uint32{111: 0xff52, 38: 'a', 9: 0xff1b, 95: 0xffc8}}
	t.Cleanup(func() { srv.Close() })
	return f, cli
}

// serve runs the setup then answers requests until the pipe closes.
func (f *fakeX) serve() {
	head := make([]byte, 12)
	if _, err := io.ReadFull(f.c, head); err != nil {
		return
	}
	n := pad4(int(le.Uint16(head[6:]))) + pad4(int(le.Uint16(head[8:])))
	io.ReadFull(f.c, make([]byte, n))

	vendor := "fshub test"
	body := xbuf{}.u32(1).u32(0x200000).u32(0x1fffff).u32(0).
		u16(uint16(len(vendor))).u16(f.maxReq).u8(1).u8(1). // one screen, one format
		u8(0).u8(0).u8(32).u8(32).u8(8).u8(255).pad(4).str(vendor)
	body = body.u8(24).u8(32).u8(32).pad(5) // depth 24 at 32 bits a pixel
	body = body.u32(fakeRoot).u32(0x20).u32(0xffffff).u32(0).u32(0).
		u16(1920).u16(1080).u16(500).u16(280).u16(1).u16(1).u32(fakeVisual).u8(0).u8(0).u8(24).u8(1)
	body = body.u8(24).u8(0).u16(1).pad(4)
	body = body.u32(fakeVisual).u8(4).u8(8).u16(256).u32(0xff0000).u32(0xff00).u32(0xff).pad(4)
	reply := xbuf{1, 0}.u16(11).u16(0).u16(uint16(len(body) / 4))
	f.write(append(reply, body...))

	for {
		h := make([]byte, 4)
		if _, err := io.ReadFull(f.c, h); err != nil {
			return
		}
		req := make([]byte, int(le.Uint16(h[2:]))*4)
		copy(req, h)
		if _, err := io.ReadFull(f.c, req[4:]); err != nil {
			return
		}
		f.wmu.Lock()
		f.seq++
		seq := f.seq
		f.wmu.Unlock()
		switch req[0] {
		case xInternAtom:
			name := string(req[8 : 8+le.Uint16(req[4:])])
			a, ok := f.atoms[name]
			if !ok {
				a = uint32(100 + len(f.atoms))
				f.atoms[name] = a
			}
			f.reply(seq, 0, xbuf{}.u32(a).pad(20))
		case xGetProperty:
			v := f.dpi
			b := xbuf{}.u32(atomString).u32(0).u32(uint32(len(v))).pad(12).str(v)
			f.reply(seq, 8, b)
		case xGetKeyboardMapping:
			first, count := req[4], int(req[5])
			b := xbuf{}.pad(24)
			for i := range count {
				b = b.u32(f.keySyms[first+byte(i)]).u32(0)
			}
			f.reply(seq, 2, b)
		case xTranslateCoordinates:
			f.reply(seq, 1, xbuf{}.u32(0).u16(10).u16(20).pad(16))
		}
		f.reqs <- req
	}
}

func (f *fakeX) write(b []byte) {
	f.wmu.Lock()
	defer f.wmu.Unlock()
	f.c.Write(b)
}

// reply sends a reply: body is everything after the first 8 bytes.
func (f *fakeX) reply(seq uint16, detail byte, body xbuf) {
	extra := max(0, len(body)-24) / 4
	f.write(append(xbuf{1, detail}.u16(seq).u32(uint32(extra)), body...))
}

// event sends a 32-byte event.
func (f *fakeX) event(b xbuf) {
	f.write(append(b, make([]byte, 32-len(b))...))
}

// button sends a button press or release at (x, y).
func (f *fakeX) button(code, button byte, x, y int, state uint16) {
	f.event(xbuf{code, button}.u16(0).u32(0).u32(fakeRoot).u32(0x200001).u32(0).
		u16(0).u16(0).u16(uint16(x)).u16(uint16(y)).u16(state).u8(1))
}

// next returns the next request with the given opcode.
func (f *fakeX) next(op byte) []byte {
	f.t.Helper()
	tm := time.After(2 * time.Second)
	for {
		select {
		case r := <-f.reqs:
			if r[0] == op {
				return r
			}
		case <-tm:
			f.t.Fatalf("no request %d", op)
			return nil
		}
	}
}

func openFake(t *testing.T, o WindowOptions) (*fakeX, *xWindow) {
	t.Helper()
	f, cli := newFakeX(t)
	go f.serve()
	x, err := newXConn(cli, "", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	win, err := openXWindow(x, o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { win.Close() })
	return f, win
}

func touch(t *testing.T, win *xWindow) Touch {
	t.Helper()
	select {
	case tc := <-win.Touches():
		return tc
	case <-time.After(2 * time.Second):
		t.Fatal("no touch")
		return Touch{}
	}
}

// TestXWindow: the window is made at the panel's size, scaled by Xft.dpi,
// frames go out as strips of the server's pixels, and the mouse, keys and
// close button reach the program.
func TestXWindow(t *testing.T) {
	f, cli := newFakeX(t)
	f.dpi = "Xft.dpi:\t192\n"
	go f.serve()
	x, err := newXConn(cli, "", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	win, err := openXWindow(x, WindowOptions{Title: "GTN 625 – 1", W: 200, H: 100})
	if err != nil {
		t.Fatal(err)
	}
	cw := f.next(xCreateWindow)
	if w, h := le.Uint16(cw[16:]), le.Uint16(cw[18:]); w != 400 || h != 200 {
		t.Errorf("window %dx%d, want 400x200 at 192 dpi", w, h)
	}
	if v := le.Uint32(cw[24:]); v != fakeVisual {
		t.Errorf("visual %#x", v)
	}
	// WM_NAME in Latin-1, and the close button asked for
	sawName, sawProtocols := false, false
	for !sawName || !sawProtocols {
		r := f.next(xChangeProperty)
		prop, n := le.Uint32(r[8:]), int(le.Uint32(r[20:]))
		switch prop {
		case atomWMName:
			sawName = string(r[24:24+n]) == "GTN 625 ? 1"
		case f.atoms["WM_PROTOCOLS"]:
			sawProtocols = le.Uint32(r[24:]) == f.atoms["WM_DELETE_WINDOW"]
		}
	}
	f.next(xMapWindow)

	// a 400x200 frame is more than one 1000-word request: it goes in strips
	img := image.NewRGBA(image.Rect(0, 0, 400, 200))
	img.Set(3, 150, color.RGBA{0x11, 0x22, 0x33, 0xff})
	win.Show(img)
	rows := 0
	for rows < 200 {
		r := f.next(xPutImage)
		w, h, y := int(le.Uint16(r[12:])), int(le.Uint16(r[14:])), int(le.Uint16(r[18:]))
		if w != 400 || y != rows || len(r) > 1000*4 || r[1] != 2 || r[21] != 24 {
			t.Fatalf("strip w %d y %d (want %d), %d bytes, format %d, depth %d", w, y, rows, len(r), r[1], r[21])
		}
		if 150 >= y && 150 < y+h {
			o := 24 + ((150-y)*400+3)*4
			if got := le.Uint32(r[o:]); got != 0x112233 {
				t.Errorf("pixel %#x, want 0x112233", got)
			}
		}
		rows += h
	}

	f.button(xButtonPress, 1, 5, 6, 0)
	if tc := touch(t, win); tc != (Touch{X: 5, Y: 6, Down: true}) {
		t.Errorf("press: %+v", tc)
	}
	f.button(xMotionNotify, 0, 8, 9, 0x100)
	if tc := touch(t, win); tc != (Touch{X: 8, Y: 9, Down: true}) {
		t.Errorf("drag: %+v", tc)
	}
	f.button(xButtonRelease, 1, 8, 9, 0)
	if tc := touch(t, win); tc != (Touch{X: 8, Y: 9}) {
		t.Errorf("release: %+v", tc)
	}
	f.button(xButtonPress, 5, 50, 60, 1) // wheel towards you, Shift held
	if tc := touch(t, win); tc != (Touch{X: 50, Y: 60, Wheel: -1, Shift: true}) {
		t.Errorf("wheel: %+v", tc)
	}

	f.button(xKeyPress, 111, 0, 0, 0)
	select {
	case k := <-win.Keys():
		if k != "Up" {
			t.Errorf("key %q", k)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no key")
	}

	f.event(xbuf{xConfigureNotify, 0}.u16(0).u32(win.id).u32(win.id).u32(0).u16(0).u16(0).u16(640).u16(320))
	deadline := time.Now().Add(2 * time.Second)
	for w, h := win.Size(); w != 640 || h != 320; w, h = win.Size() {
		if time.Now().After(deadline) {
			t.Fatalf("size %dx%d after resize", w, h)
		}
		time.Sleep(10 * time.Millisecond)
	}

	// the close button
	f.event(xbuf{xClientMessage, 32}.u16(0).u32(win.id).u32(f.atoms["WM_PROTOCOLS"]).u32(f.atoms["WM_DELETE_WINDOW"]))
	select {
	case <-win.Closed():
	case <-time.After(2 * time.Second):
		t.Fatal("not closed")
	}
	if !win.UserClosed() {
		t.Error("UserClosed false after the close button")
	}
	f.next(xDestroyWindow)
}

// TestXWindowPlacement: a saved place is asked for with static gravity,
// so the window comes back where it was; full screen is asked for before
// mapping.
func TestXWindowPlacement(t *testing.T) {
	f, _ := openFake(t, WindowOptions{W: 200, H: 100, At: Placement{X: 50, Y: 60, W: 300, H: 250, Full: true}})
	cw := f.next(xCreateWindow)
	if x, y, w, h := le.Uint16(cw[12:]), le.Uint16(cw[14:]), le.Uint16(cw[16:]), le.Uint16(cw[18:]); x != 50 || y != 60 || w != 300 || h != 250 {
		t.Errorf("window at %d,%d %dx%d", x, y, w, h)
	}
	sawHints, sawFull := false, false
	for !sawHints || !sawFull {
		r := f.next(xChangeProperty)
		switch le.Uint32(r[8:]) {
		case atomWMNormHints:
			flags, gravity := le.Uint32(r[24:]), le.Uint32(r[24+17*4:])
			sawHints = flags&1 != 0 && gravity == 10
		case f.atoms["_NET_WM_STATE"]:
			sawFull = le.Uint32(r[24:]) == f.atoms["_NET_WM_STATE_FULLSCREEN"]
		}
	}
	f.next(xMapWindow)

	// off every monitor: let the window manager place it
	f, _ = openFake(t, WindowOptions{W: 200, H: 100, At: Placement{X: 5000, Y: 60, W: 300, H: 250}})
	if cw := f.next(xCreateWindow); le.Uint16(cw[12:]) != 0 || le.Uint16(cw[16:]) != 200 {
		t.Errorf("unplugged monitor: window at x %d, %d wide", le.Uint16(cw[12:]), le.Uint16(cw[16:]))
	}
}

// TestXWindowFullScreen: F11 asks the window manager for full screen and
// reports the place to keep; Esc leaves it.
func TestXWindowFullScreen(t *testing.T) {
	places := make(chan Placement, 4)
	f, _ := openFake(t, WindowOptions{W: 200, H: 100, OnPlace: func(p Placement) { places <- p }})
	f.next(xMapWindow)
	for i, want := range []uint32{1, 0} {
		key := byte(95) // F11, then Esc
		if i == 1 {
			key = 9
		}
		f.button(xKeyPress, key, 0, 0, 0)
		r := f.next(xSendEvent)
		ev := r[12:]
		if le.Uint32(r[4:]) != fakeRoot || ev[0] != xClientMessage || le.Uint32(ev[8:]) != f.atoms["_NET_WM_STATE"] ||
			le.Uint32(ev[12:]) != want || le.Uint32(ev[16:]) != f.atoms["_NET_WM_STATE_FULLSCREEN"] {
			t.Fatalf("toggle %d: %x", i, r)
		}
		select {
		case p := <-places:
			if p != (Placement{X: 10, Y: 20, W: 200, H: 100, Full: want == 1}) {
				t.Errorf("toggle %d: placement %+v", i, p)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("no placement")
		}
	}
}

// TestXWindowOnTop: on top is asked for before mapping, and changed with a
// message to the window manager.
func TestXWindowOnTop(t *testing.T) {
	f, win := openFake(t, WindowOptions{W: 200, H: 100, OnTop: true})
	for {
		r := f.next(xChangeProperty)
		if le.Uint32(r[8:]) != f.atoms["_NET_WM_STATE"] {
			continue
		}
		if n := le.Uint32(r[20:]); n != 1 || le.Uint32(r[24:]) != f.atoms["_NET_WM_STATE_ABOVE"] {
			t.Fatalf("state at start: %x", r)
		}
		break
	}
	f.next(xMapWindow)
	for want, on := range []bool{false, true} {
		win.SetOnTop(on)
		ev := f.next(xSendEvent)[12:]
		if le.Uint32(ev[8:]) != f.atoms["_NET_WM_STATE"] || le.Uint32(ev[12:]) != uint32(want) || le.Uint32(ev[16:]) != f.atoms["_NET_WM_STATE_ABOVE"] {
			t.Fatalf("on top %t: %x", on, ev)
		}
	}
}

// TestXWindowMenu: a right-click draws the menu over the panel; while it
// is open the left button picks from it instead of touching the panel.
func TestXWindowMenu(t *testing.T) {
	items := make(chan [2]int, 2)
	f, win := openFake(t, WindowOptions{W: 300, H: 200,
		Items: []MenuItem{{ID: 1, Text: "Show controls", Checked: true}},
		OnItem: func(id int, on bool) {
			v := 0
			if on {
				v = 1
			}
			items <- [2]int{id, v}
		}})
	f.next(xMapWindow)
	f.button(xButtonRelease, 3, 20, 30, 0)
	f.next(xPutImage) // the menu, drawn over a blank window

	win.mu.Lock()
	m := win.menu
	win.mu.Unlock()
	if m == nil || len(m.rows) != 2 || !m.rows[1].on || m.r.Min != image.Pt(20, 30) {
		t.Fatalf("menu %+v", m)
	}
	r := m.rows[1].r.Add(m.r.Min)
	c := r.Min.Add(r.Size().Div(2))
	f.button(xButtonPress, 1, c.X, c.Y, 0)
	select {
	case it := <-items:
		if it != [2]int{1, 0} {
			t.Errorf("item %v, want [1 0]", it)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no menu item")
	}
	select {
	case tc := <-win.Touches():
		t.Errorf("menu click reached the panel: %+v", tc)
	case <-time.After(100 * time.Millisecond):
	}
	win.mu.Lock()
	open := win.menu != nil
	win.mu.Unlock()
	if open {
		t.Error("menu still open after a pick")
	}
}

// TestXWindowServerGone: the window ends when the X server goes away, and
// that does not count as the user closing it.
func TestXWindowServerGone(t *testing.T) {
	f, win := openFake(t, WindowOptions{W: 200, H: 100})
	f.next(xMapWindow)
	f.c.Close()
	select {
	case <-win.Closed():
	case <-time.After(2 * time.Second):
		t.Fatal("not closed")
	}
	if win.UserClosed() {
		t.Error("UserClosed after the server went away")
	}
	if err := win.Show(image.NewRGBA(image.Rect(0, 0, 10, 10))); err != nil {
		t.Errorf("Show after close: %v", err)
	}
}

// TestXSetupRefused: the server's reason is in the error.
func TestXSetupRefused(t *testing.T) {
	srv, cli := net.Pipe()
	defer srv.Close()
	go func() {
		io.ReadFull(srv, make([]byte, 12))
		reason := "No protocol specified"
		b := xbuf{0, byte(len(reason))}.u16(11).u16(0).u16(uint16(pad4(len(reason)) / 4)).str(reason)
		srv.Write(b)
	}()
	_, err := newXConn(cli, "", nil, 0)
	if err == nil || !strings.Contains(err.Error(), "No protocol specified") {
		t.Errorf("err %v", err)
	}
}
