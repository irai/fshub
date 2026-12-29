package display

import (
	"errors"
	"image"
	"image/color"
	"image/draw"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/irai/fshub/gns/gfx"
)

// xWindow is a desktop window on an X server (a Linux desktop, or a
// Wayland desktop through XWayland), with the same behaviour as the Win32
// window: the left button acts as touch, the wheel turns knobs, F11
// toggles full screen and Esc leaves it, and a right-click opens the menu.
// X has no menus of its own, so the menu is drawn over the panel.
//
// Each window has its own connection to the server and its own goroutine
// for events, so a busy window never holds up another. Show may be called
// from any goroutine.
type xWindow struct {
	x       *xConn
	id, gc  uint32
	opts    WindowOptions
	touches chan Touch
	keys    chan string
	done    chan struct{}

	atomProtocols, atomDelete, atomState, atomFull, atomAbove, atomActive uint32

	keymap  []uint32
	perCode int
	dpi     int

	mu    sync.Mutex
	w, h  int         // window size
	frame *image.RGBA // last frame shown
	pix   []byte      // frame as the server's pixel values
	user  bool        // the user closed it
	gone  bool        // destroyed
	full  bool
	items []MenuItem
	menu  *xMenu // the open right-click menu, nil when closed

	// event goroutine only
	down   bool
	normal Placement // where the window was before full screen
	settle *time.Timer
}

// X event masks.
const (
	xmKeyPress        = 1 << 0
	xmButtonPress     = 1 << 2
	xmButtonRelease   = 1 << 3
	xmButton1Motion   = 1 << 8
	xmExposure        = 1 << 15
	xmStructureNotify = 1 << 17
	xmFocusChange     = 1 << 21
)

// placeSettle is how long a window must keep still before its new place
// is reported: X sends a stream of ConfigureNotify while it is dragged and
// no "move ended" event.
const placeSettle = 500 * time.Millisecond

// openXWindow opens a window on an X connection and returns once it is
// mapped. The window owns x and closes it with itself.
func openXWindow(x *xConn, o WindowOptions) (*xWindow, error) {
	win := &xWindow{x: x, opts: o, touches: make(chan Touch, 64), keys: make(chan string, 16), done: make(chan struct{}),
		items: append([]MenuItem(nil), o.Items...)}
	fail := func(err error) (*xWindow, error) {
		x.Close()
		return nil, err
	}
	atoms := []*uint32{&win.atomProtocols, &win.atomDelete, &win.atomState, &win.atomFull, &win.atomAbove, &win.atomActive}
	for i, name := range []string{"WM_PROTOCOLS", "WM_DELETE_WINDOW", "_NET_WM_STATE", "_NET_WM_STATE_FULLSCREEN", "_NET_WM_STATE_ABOVE", "_NET_ACTIVE_WINDOW"} {
		a, err := x.internAtom(name)
		if err != nil {
			return fail(err)
		}
		*atoms[i] = a
	}
	utf8, err := x.internAtom("UTF8_STRING")
	if err != nil {
		return fail(err)
	}
	netName, err := x.internAtom("_NET_WM_NAME")
	if err != nil {
		return fail(err)
	}
	if win.keymap, win.perCode, err = x.keyboardMapping(); err != nil {
		return fail(err)
	}

	// the size the panel asks for, grown by the desktop's scaling and kept
	// within it, as on Windows
	cw, ch := o.W, o.H
	if cw <= 0 || ch <= 0 {
		cw, ch = 800, 600
	}
	dpi := xDPI(x)
	win.dpi = dpi
	cw, ch = cw*dpi/96, ch*dpi/96
	if mw, mh := x.scr.width*9/10, x.scr.height*9/10; mw > 0 && mh > 0 && (cw > mw || ch > mh) {
		k := min(float64(mw)/float64(cw), float64(mh)/float64(ch))
		cw, ch = int(float64(cw)*k), int(float64(ch)*k)
	}
	px, py := 0, 0
	at := o.At
	placed := at.W > 0 && at.H > 0 && image.Rect(at.X, at.Y, at.X+at.W, at.Y+at.H).Overlaps(image.Rect(0, 0, x.scr.width, x.scr.height))
	if placed {
		px, py = at.X, at.Y
		if !o.Fixed {
			cw, ch = at.W, at.H
		}
	}
	win.w, win.h = cw, ch

	win.id = x.newID()
	const backPixel, eventMask = 1 << 1, 1 << 11
	events := uint32(xmKeyPress | xmButtonPress | xmButtonRelease | xmButton1Motion | xmExposure | xmStructureNotify | xmFocusChange)
	err = x.send(xreq(xCreateWindow, x.scr.depth).u32(win.id).u32(x.scr.root).
		u16(uint16(int16(px))).u16(uint16(int16(py))).u16(uint16(cw)).u16(uint16(ch)).
		u16(0).u16(1). // no border; InputOutput
		u32(x.scr.visual).u32(backPixel | eventMask).u32(x.scr.black).u32(events).done())
	if err != nil {
		return fail(err)
	}
	var latin []byte
	for _, r := range o.Title {
		if r > 0xff {
			r = '?'
		}
		latin = append(latin, byte(r))
	}
	protos := le.AppendUint32(nil, win.atomDelete)
	props := []struct {
		prop, typ uint32
		format    byte
		data      []byte
	}{
		{atomWMName, atomString, 8, latin},
		{netName, utf8, 8, []byte(o.Title)},
		{atomWMClass, atomString, 8, []byte("fshub\x00fshub\x00")},
		{win.atomProtocols, atomAtom, 32, protos},
	}
	if placed || o.Fixed {
		// USPosition | USSize | PWinGravity, with StaticGravity: the
		// position is the panel's own top-left, not the frame's, so a
		// window comes back exactly where it was
		hints := make([]uint32, 18)
		if placed {
			hints[0], hints[1], hints[2], hints[3], hints[4], hints[17] = 1|2|1<<9, uint32(px), uint32(py), uint32(cw), uint32(ch), 10
		}
		if o.Fixed { // PMinSize | PMaxSize, the same: it can't be resized
			hints[0] |= 1<<4 | 1<<5
			hints[5], hints[6], hints[7], hints[8] = uint32(cw), uint32(ch), uint32(cw), uint32(ch)
		}
		var b []byte
		for _, v := range hints {
			b = le.AppendUint32(b, v)
		}
		props = append(props, struct {
			prop, typ uint32
			format    byte
			data      []byte
		}{atomWMNormHints, atomWMSizeHints, 32, b})
	}
	// full screen or on top from the start: the window manager reads the
	// state when the window is mapped
	var state []byte
	if at.Full {
		win.full, win.normal = true, at
		state = le.AppendUint32(state, win.atomFull)
	}
	if o.OnTop {
		state = le.AppendUint32(state, win.atomAbove)
	}
	if state != nil {
		props = append(props, struct {
			prop, typ uint32
			format    byte
			data      []byte
		}{win.atomState, atomAtom, 32, state})
	}
	for _, p := range props {
		if err := x.changeProperty(win.id, p.prop, p.typ, p.format, p.data); err != nil {
			return fail(err)
		}
	}
	win.gc = x.newID()
	if err := x.send(xreq(xCreateGC, 0).u32(win.gc).u32(win.id).u32(0).done()); err != nil {
		return fail(err)
	}
	if err := x.send(xreq(xMapWindow, 0).u32(win.id).done()); err != nil {
		return fail(err)
	}
	go win.loop()
	return win, nil
}

// xDPI is the desktop's scaling in dots per inch (96 = 100%), from the
// Xft.dpi resource that GNOME, KDE and xrdb set.
func xDPI(x *xConn) int {
	rm, err := x.internAtom("RESOURCE_MANAGER")
	if err != nil {
		return 96
	}
	b, err := x.getProperty(x.scr.root, rm, atomString)
	if err != nil {
		return 96
	}
	return dpiFromResources(string(b))
}

// dpiFromResources finds Xft.dpi in the resource database text.
func dpiFromResources(s string) int {
	for _, line := range strings.Split(s, "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok || strings.TrimSpace(k) != "Xft.dpi" {
			continue
		}
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err == nil && f >= 48 && f <= 480 {
			return int(f + 0.5)
		}
	}
	return 96
}

// loop handles the window's events until its connection ends.
func (win *xWindow) loop() {
	defer close(win.done)
	defer func() {
		win.mu.Lock()
		win.gone = true
		win.mu.Unlock()
		if win.settle != nil {
			win.settle.Stop()
		}
	}()
	settled := make(chan struct{}, 1)
	for {
		select {
		case <-win.x.closed:
			return
		case <-settled:
			win.placed()
		case <-win.x.evSig:
			for _, ev := range win.x.events() {
				if win.event(ev, settled) {
					return
				}
			}
		}
	}
}

// event handles one event; it reports true when the window is gone.
func (win *xWindow) event(b []byte, settled chan struct{}) bool {
	x, y := int(int16(le.Uint16(b[24:]))), int(int16(le.Uint16(b[26:])))
	switch b[0] & 0x7f {
	case xButtonPress:
		shift := le.Uint16(b[28:])&1 != 0
		switch b[1] {
		case 1:
			win.mu.Lock()
			m := win.menu
			win.mu.Unlock()
			if m != nil {
				win.closeMenu()
				if i := m.hit(x, y); i >= 0 {
					win.command(m.rows[i].id)
				}
				return false
			}
			win.down = true
			win.send(Touch{X: x, Y: y, Down: true})
		case 4: // wheel away from you
			win.send(Touch{X: x, Y: y, Wheel: 1, Shift: shift})
		case 5:
			win.send(Touch{X: x, Y: y, Wheel: -1, Shift: shift})
		}
	case xButtonRelease:
		switch b[1] {
		case 1:
			if win.down {
				win.down = false
				win.send(Touch{X: x, Y: y})
			}
		case 3:
			win.mu.Lock()
			open := win.menu != nil
			win.mu.Unlock()
			if open {
				win.closeMenu()
			} else {
				win.openMenu(x, y)
			}
		}
	case xMotionNotify:
		if win.down {
			win.send(Touch{X: x, Y: y, Down: true})
		}
	case xFocusOut:
		// another window took the input (alt-tab): lift the finger, as the
		// Win32 window does when it loses the mouse capture
		if b[8] == 0 && win.down {
			win.down = false
			win.send(Touch{})
		}
	case xKeyPress:
		sym := win.keysym(b[1])
		win.mu.Lock()
		full, menu := win.full, win.menu != nil
		win.mu.Unlock()
		if menu && sym == 0xff1b {
			win.closeMenu()
			return false
		}
		if sym == 0xffc8 || (sym == 0xff1b && full) { // F11, or Esc in full screen
			win.toggleFull()
			return false
		}
		if name := keyName(sym); name != "" {
			select {
			case win.keys <- name:
			default:
			}
		}
	case xExpose:
		if le.Uint16(b[16:]) == 0 { // the last of a series
			win.present()
		}
	case xConfigureNotify:
		if le.Uint32(b[8:]) != win.id {
			return false
		}
		win.mu.Lock()
		win.w, win.h = int(le.Uint16(b[20:])), int(le.Uint16(b[22:]))
		win.mu.Unlock()
		if win.settle == nil {
			win.settle = time.AfterFunc(placeSettle, func() {
				select {
				case settled <- struct{}{}:
				default:
				}
			})
		} else {
			win.settle.Reset(placeSettle)
		}
	case xClientMessage:
		if le.Uint32(b[8:]) == win.atomProtocols && le.Uint32(b[12:]) == win.atomDelete {
			// the close button
			win.mu.Lock()
			win.user = true
			win.mu.Unlock()
			win.x.send(xreq(xDestroyWindow, 0).u32(win.id).done())
			win.x.c.Close()
			return true
		}
	}
	return false
}

func (win *xWindow) send(t Touch) {
	select {
	case win.touches <- t:
	default: // Run is behind; drop rather than block the window
	}
}

// keysym is the unshifted keysym of a keycode.
func (win *xWindow) keysym(code byte) uint32 {
	if win.perCode == 0 || code < win.x.minKey {
		return 0
	}
	i := int(code-win.x.minKey) * win.perCode
	if i >= len(win.keymap) {
		return 0
	}
	return win.keymap[i]
}

// keyName is the Keyboard name of a keysym, "" for keys not passed on.
func keyName(sym uint32) string {
	switch {
	case sym >= 'a' && sym <= 'z':
		return string(rune(sym - 'a' + 'A'))
	case sym >= 'A' && sym <= 'Z', sym >= '0' && sym <= '9':
		return string(rune(sym))
	case sym >= 0xffb0 && sym <= 0xffb9: // keypad digits
		return string(rune('0' + sym - 0xffb0))
	}
	switch sym {
	case 0xff51, 0xff96:
		return "Left"
	case 0xff52, 0xff97:
		return "Up"
	case 0xff53, 0xff98:
		return "Right"
	case 0xff54, 0xff99:
		return "Down"
	case 0xff08:
		return "Backspace"
	case 0xff0d, 0xff8d:
		return "Enter"
	case 0xff1b:
		return "Escape"
	case 0xff55, 0xff9a:
		return "PageUp"
	case 0xff56, 0xff9b:
		return "PageDown"
	case '+', '=', 0xffab:
		return "Plus"
	case '-', 0xffad:
		return "Minus"
	}
	return ""
}

// toggleFull asks the window manager to switch full screen (EWMH
// _NET_WM_STATE_FULLSCREEN), then reports the new placement.
func (win *xWindow) toggleFull() {
	win.mu.Lock()
	full := win.full
	win.mu.Unlock()
	if !full {
		win.normal = win.where()
	}
	action := uint32(1) // add
	if full {
		action = 0 // remove
	}
	if win.x.clientMessage(win.id, win.atomState, [5]uint32{action, win.atomFull, 0, 1, 0}) != nil {
		return
	}
	win.mu.Lock()
	win.full = !full
	win.mu.Unlock()
	win.placed()
}

// where is the window's place now: its top-left on the screen and its size.
func (win *xWindow) where() Placement {
	x, y, _ := win.x.translate(win.id)
	win.mu.Lock()
	defer win.mu.Unlock()
	return Placement{X: x, Y: y, W: win.w, H: win.h}
}

// placed reports the window's placement to OnPlace. Unlike Win32, X11's
// Placement is the panel's own area (not the frame), which is what the
// window is reopened at.
func (win *xWindow) placed() {
	if win.opts.OnPlace == nil {
		return
	}
	win.mu.Lock()
	full := win.full
	win.mu.Unlock()
	p := win.normal
	if !full {
		p = win.where()
	}
	p.Full = full
	go win.opts.OnPlace(p)
}

// Raise brings the window to the front and asks the window manager to
// activate it (EWMH _NET_ACTIVE_WINDOW, as a pager would: the user asked
// for this window on the system screen). Mapping again restores a minimised
// window.
func (win *xWindow) Raise() {
	win.mu.Lock()
	gone := win.gone
	win.mu.Unlock()
	if gone {
		return
	}
	win.x.send(xreq(xMapWindow, 0).u32(win.id).done())
	win.x.configure(win.id, 1<<6, 0) // stack mode Above
	win.x.clientMessage(win.id, win.atomActive, [5]uint32{2, 0, 0, 0, 0})
}

// SetOnTop asks the window manager to keep the window above the others
// (EWMH _NET_WM_STATE_ABOVE), or to let them cover it again.
func (win *xWindow) SetOnTop(on bool) {
	win.mu.Lock()
	gone := win.gone
	win.mu.Unlock()
	if gone {
		return
	}
	action := uint32(0) // remove
	if on {
		action = 1 // add
	}
	win.x.clientMessage(win.id, win.atomState, [5]uint32{action, win.atomAbove, 0, 1, 0})
}

// Check sets a menu tick from outside (the setting changed elsewhere).
func (win *xWindow) Check(id int, on bool) {
	win.mu.Lock()
	defer win.mu.Unlock()
	for i := range win.items {
		if win.items[i].ID == id {
			win.items[i].Checked = on
		}
	}
}

// SetClientSize resizes the window to w x h pixels, keeping its top-left
// corner. A full screen window keeps its size.
func (win *xWindow) SetClientSize(w, h int) {
	win.mu.Lock()
	skip := win.gone || win.full || w <= 0 || h <= 0
	win.mu.Unlock()
	if !skip {
		win.x.configure(win.id, 1<<2|1<<3, uint32(w), uint32(h))
	}
}

// Keys implements Keyboard.
func (win *xWindow) Keys() <-chan string { return win.keys }

// Size implements Device: the window's size in pixels.
func (win *xWindow) Size() (int, int) {
	win.mu.Lock()
	defer win.mu.Unlock()
	return win.w, win.h
}

// DPI implements DPIer.
func (win *xWindow) DPI() int { return win.dpi }

// Show implements Device. On a window already closed it does nothing: Run
// ends through Closed.
func (win *xWindow) Show(img *image.RGBA) error {
	win.mu.Lock()
	if win.gone {
		win.mu.Unlock()
		return nil
	}
	b := img.Rect
	if win.frame == nil || win.frame.Rect.Size() != b.Size() {
		win.frame = image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	}
	draw.Draw(win.frame, win.frame.Rect, img, b.Min, draw.Src)
	win.mu.Unlock()
	win.present()
	return nil
}

// present sends the last frame, with the menu over it when it is open.
func (win *xWindow) present() {
	win.mu.Lock()
	defer win.mu.Unlock()
	if win.gone {
		return
	}
	src := win.frame
	if win.menu != nil {
		if src == nil {
			src = image.NewRGBA(image.Rect(0, 0, win.w, win.h))
		} else {
			c := image.NewRGBA(src.Rect)
			copy(c.Pix, src.Pix)
			src = c
		}
		draw.Draw(src, win.menu.r, win.menu.img, image.Point{}, draw.Src)
	}
	if src == nil {
		return
	}
	n := len(src.Pix)
	if cap(win.pix) < n {
		win.pix = make([]byte, n)
	}
	win.pix = win.pix[:n]
	win.x.encode(win.pix, src.Pix)
	win.x.putImage(win.id, win.gc, src.Rect.Dx(), src.Rect.Dy(), win.pix)
}

// Touches implements Device: the left mouse button as a finger.
func (win *xWindow) Touches() <-chan Touch { return win.touches }

// Close implements Device. It closes the window without counting as the
// user closing it, and waits for its goroutine to end.
func (win *xWindow) Close() error {
	win.mu.Lock()
	gone := win.gone
	win.mu.Unlock()
	if !gone {
		win.x.send(xreq(xDestroyWindow, 0).u32(win.id).done())
	}
	win.x.c.Close()
	<-win.done
	return nil
}

// Closed implements Closer: closed when the window is gone.
func (win *xWindow) Closed() <-chan struct{} { return win.done }

// UserClosed reports whether the user closed the window (its close
// button), as opposed to Close.
func (win *xWindow) UserClosed() bool {
	win.mu.Lock()
	defer win.mu.Unlock()
	return win.user
}

// xMenu is the right-click menu, drawn over the panel: "Full screen" and
// the window's ticks.
type xMenu struct {
	r    image.Rectangle // where it is in the window
	img  *image.RGBA
	rows []xMenuRow
}

type xMenuRow struct {
	id   int // 0 is Full screen, else a MenuItem ID
	r    image.Rectangle
	text string
	on   bool
}

// hit returns the row at (x, y) in window pixels, or -1.
func (m *xMenu) hit(x, y int) int {
	for i, r := range m.rows {
		if image.Pt(x, y).In(r.r.Add(m.r.Min)) {
			return i
		}
	}
	return -1
}

// Menu colours, close to a desktop's dark context menu.
var (
	menuBack   = color.RGBA{0x2b, 0x2d, 0x31, 0xff}
	menuEdge   = color.RGBA{0x5a, 0x5e, 0x66, 0xff}
	menuText   = color.RGBA{0xf0, 0xf0, 0xf0, 0xff}
	menuMuted  = color.RGBA{0xa0, 0xa4, 0xaa, 0xff}
	menuTick   = color.RGBA{0x7c, 0xc4, 0xff, 0xff}
	menuSize   = gfx.Body
	menuPadX   = 12
	menuTickW  = 22
	menuRowPad = 8
)

// openMenu draws the menu at (x, y), kept inside the window.
func (win *xWindow) openMenu(x, y int) {
	win.mu.Lock()
	rows := []xMenuRow{{id: 0, text: "Full screen", on: win.full}}
	for _, it := range win.items {
		rows = append(rows, xMenuRow{id: it.ID, text: it.Text, on: it.Checked})
	}
	ww, wh := win.w, win.h
	win.mu.Unlock()

	rowH := gfx.LineH(menuSize) + 2*menuRowPad
	keyW := gfx.TextW("F11", menuSize)
	w := 0
	for _, r := range rows {
		w = max(w, gfx.TextW(r.text, menuSize))
	}
	w += menuTickW + 2*menuPadX + keyW + 24
	h := len(rows)*rowH + 8
	c := gfx.New(w, h)
	c.Fill(c.Img.Rect, menuBack)
	c.Rect(c.Img.Rect, menuEdge)
	for i := range rows {
		r := image.Rect(1, 4+i*rowH, w-1, 4+(i+1)*rowH)
		rows[i].r = r
		ty := r.Min.Y + menuRowPad
		if rows[i].on {
			// a drawn tick: the Go fonts have no check mark glyph
			tx, cy := menuPadX, r.Min.Y+rowH/2
			for d := 0; d < 2; d++ {
				c.Line(tx, cy+d, tx+4, cy+4+d, menuTick)
				c.Line(tx+4, cy+4+d, tx+12, cy-5+d, menuTick)
			}
		}
		c.Text(menuPadX+menuTickW, ty, rows[i].text, menuText, menuSize)
		if rows[i].id == 0 {
			c.TextR(w-menuPadX, ty, "F11", menuMuted, menuSize)
		}
	}
	x = max(0, min(x, ww-w))
	y = max(0, min(y, wh-h))
	win.mu.Lock()
	win.menu = &xMenu{r: image.Rect(x, y, x+w, y+h), img: c.Img, rows: rows}
	win.mu.Unlock()
	win.present()
}

func (win *xWindow) closeMenu() {
	win.mu.Lock()
	open := win.menu != nil
	win.menu = nil
	win.mu.Unlock()
	if open {
		win.present()
	}
}

// command runs a menu row: Full screen, or flips a tick and calls OnItem.
func (win *xWindow) command(id int) {
	if id == 0 {
		win.toggleFull()
		return
	}
	win.mu.Lock()
	for i, it := range win.items {
		if it.ID == id {
			on := !it.Checked
			win.items[i].Checked = on
			win.mu.Unlock()
			if f := win.opts.OnItem; f != nil {
				go f(id, on)
			}
			return
		}
	}
	win.mu.Unlock()
}

// errNoDisplay: DISPLAY is not set, so there is no desktop to open on.
var errNoDisplay = errors.New("display: no desktop (DISPLAY is not set)")
