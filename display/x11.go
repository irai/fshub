package display

// A small X11 client: the part of the X Window System core protocol that a
// panel window needs, written from the protocol standard ("X Window System
// Protocol", X Consortium, X11R7). No Xlib, no cgo and no extra module, as
// the Win32 window uses plain system calls. Requests go little-endian (the
// 'l' byte order), so the server answers little-endian too.
//
// The file has no build tag so its tests run on any development machine
// against a fake server; only window_linux.go opens real connections.

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Core protocol opcodes used here.
const (
	xCreateWindow         = 1
	xDestroyWindow        = 4
	xMapWindow            = 8
	xConfigureWindow      = 12
	xInternAtom           = 16
	xChangeProperty       = 18
	xGetProperty          = 20
	xSendEvent            = 25
	xTranslateCoordinates = 40
	xCreateGC             = 55
	xPutImage             = 72
	xGetImage             = 73
	xGetKeyboardMapping   = 101
)

// Event codes.
const (
	xKeyPress        = 2
	xButtonPress     = 4
	xButtonRelease   = 5
	xMotionNotify    = 6
	xFocusOut        = 10
	xExpose          = 12
	xConfigureNotify = 22
	xClientMessage   = 33
)

// Predefined atoms (protocol appendix B).
const (
	atomAtom        = 4
	atomString      = 31
	atomWMName      = 39
	atomWMNormHints = 40
	atomWMSizeHints = 41
	atomWMClass     = 67
)

// xTimeout bounds a round trip, so a hung server can't hang a panel.
var xTimeout = 5 * time.Second

// errXClosed: the connection to the X server is gone.
var errXClosed = errors.New("display: X connection closed")

// xScreen is the screen windows are made on, from the connection setup.
type xScreen struct {
	root          uint32
	visual        uint32
	depth         byte
	width, height int
	black         uint32
	// how a pixel's red, green and blue sit in a 32-bit pixel value
	rShift, gShift, bShift uint
}

// xConn is one connection to an X server. Writes may come from any
// goroutine; one goroutine reads, handing replies to the waiting caller and
// queueing events.
type xConn struct {
	c net.Conn

	wmu sync.Mutex // writes and seq
	seq uint16     // sequence number of the last request sent

	mu     sync.Mutex
	wait   map[uint16]chan xReply
	evq    [][]byte
	err    error
	evSig  chan struct{} // an event was queued
	closed chan struct{} // the reader stopped

	idBase, idMask, nextID uint32
	maxReq                 int // longest request, in 4-byte units
	minKey, maxKey         byte
	msbImage               bool // pixels are sent most significant byte first
	scr                    xScreen
}

type xReply struct {
	b   []byte
	err error
}

// xError is an error the server sent back for a request.
type xError struct{ code, major byte }

func (e xError) Error() string {
	return fmt.Sprintf("display: X error %d on request %d", e.code, e.major)
}

// newXConn runs the connection setup on c and starts reading. authName and
// authData are from the user's Xauthority file (empty for none); screen is
// the screen number from DISPLAY.
func newXConn(c net.Conn, authName string, authData []byte, screen int) (*xConn, error) {
	c.SetDeadline(time.Now().Add(xTimeout))
	b := xbuf{'l', 0}.u16(11).u16(0).u16(uint16(len(authName))).u16(uint16(len(authData))).u16(0)
	b = b.str(authName).str(string(authData))
	if _, err := c.Write(b); err != nil {
		return nil, fmt.Errorf("display: X setup: %w", err)
	}
	r := bufio.NewReaderSize(c, 64<<10)
	head := make([]byte, 8)
	if _, err := io.ReadFull(r, head); err != nil {
		return nil, fmt.Errorf("display: X setup: %w", err)
	}
	extra := make([]byte, int(le.Uint16(head[6:]))*4)
	if _, err := io.ReadFull(r, extra); err != nil {
		return nil, fmt.Errorf("display: X setup: %w", err)
	}
	switch head[0] {
	case 0:
		reason := extra[:min(int(head[1]), len(extra))]
		return nil, fmt.Errorf("display: X server refused the connection: %s", strings.TrimSpace(string(reason)))
	case 2:
		return nil, errors.New("display: X server wants authentication fshub doesn't support")
	}
	x := &xConn{c: c, wait: map[uint16]chan xReply{}, evSig: make(chan struct{}, 1), closed: make(chan struct{})}
	if err := x.parseSetup(extra, screen); err != nil {
		return nil, err
	}
	c.SetDeadline(time.Time{})
	go x.read(r)
	return x, nil
}

// parseSetup reads the success reply's body: resource ids, request size,
// keycodes, pixel formats and the chosen screen's root visual.
func (x *xConn) parseSetup(d []byte, screen int) error {
	bad := errors.New("display: X setup reply is too short")
	if len(d) < 32 {
		return bad
	}
	x.idBase, x.idMask = le.Uint32(d[4:]), le.Uint32(d[8:])
	vendor := int(le.Uint16(d[16:]))
	x.maxReq = int(le.Uint16(d[18:]))
	nScreens, nFormats := int(d[20]), int(d[21])
	x.msbImage = d[22] == 1
	x.minKey, x.maxKey = d[26], d[27]
	off := 32 + pad4(vendor)
	bpp := map[byte]byte{}
	for range nFormats {
		if off+8 > len(d) {
			return bad
		}
		bpp[d[off]] = d[off+1]
		off += 8
	}
	if screen >= nScreens {
		screen = 0
	}
	for i := range nScreens {
		if off+40 > len(d) {
			return bad
		}
		s := xScreen{root: le.Uint32(d[off:]), black: le.Uint32(d[off+12:]),
			width: int(le.Uint16(d[off+20:])), height: int(le.Uint16(d[off+22:])),
			visual: le.Uint32(d[off+32:]), depth: d[off+38]}
		nDepths := int(d[off+39])
		off += 40
		var found bool
		var class byte
		var rm, gm, bm uint32
		for range nDepths {
			if off+8 > len(d) {
				return bad
			}
			nVis := int(le.Uint16(d[off+2:]))
			off += 8
			for range nVis {
				if off+24 > len(d) {
					return bad
				}
				if le.Uint32(d[off:]) == s.visual {
					found, class = true, d[off+4]
					rm, gm, bm = le.Uint32(d[off+8:]), le.Uint32(d[off+12:]), le.Uint32(d[off+16:])
				}
				off += 24
			}
		}
		if i != screen {
			continue
		}
		// TrueColor (4), 8 bits a colour, 32 bits a pixel: every desktop
		// X server of the last twenty years
		if !found || class != 4 || bpp[s.depth] != 32 || !byteMask(rm) || !byteMask(gm) || !byteMask(bm) {
			return fmt.Errorf("display: the X screen is not 24-bit true colour (depth %d)", s.depth)
		}
		s.rShift, s.gShift, s.bShift = lowBit(rm), lowBit(gm), lowBit(bm)
		x.scr = s
		return nil
	}
	return bad
}

// byteMask reports whether m is 8 contiguous bits on a byte boundary.
func byteMask(m uint32) bool {
	return m == 0xff || m == 0xff00 || m == 0xff0000 || m == 0xff000000
}

func lowBit(m uint32) uint {
	var n uint
	for m&1 == 0 && n < 32 {
		m >>= 1
		n++
	}
	return n
}

// newID returns an unused resource id.
func (x *xConn) newID() uint32 {
	x.wmu.Lock()
	defer x.wmu.Unlock()
	x.nextID++
	step := x.idMask & -x.idMask
	return x.idBase | (x.nextID*step)&x.idMask
}

// read reads replies, errors and events until the connection fails.
func (x *xConn) read(r io.Reader) {
	defer close(x.closed)
	for {
		b := make([]byte, 32)
		if _, err := io.ReadFull(r, b); err != nil {
			x.fail(err)
			return
		}
		seq := le.Uint16(b[2:])
		switch b[0] {
		case 0:
			e := xError{code: b[1], major: b[10]}
			if !x.answer(seq, xReply{err: e}) {
				slog.Debug("display: X request failed", "error", e)
			}
		case 1:
			if n := le.Uint32(b[4:]); n > 0 {
				if n > 1<<24 {
					x.fail(errors.New("display: X reply too long"))
					return
				}
				full := make([]byte, 32+int(n)*4)
				copy(full, b)
				if _, err := io.ReadFull(r, full[32:]); err != nil {
					x.fail(err)
					return
				}
				b = full
			}
			x.answer(seq, xReply{b: b})
		default:
			x.mu.Lock()
			x.evq = append(x.evq, b)
			x.mu.Unlock()
			select {
			case x.evSig <- struct{}{}:
			default:
			}
		}
	}
}

// answer hands a reply or error to the caller waiting for seq.
func (x *xConn) answer(seq uint16, r xReply) bool {
	x.mu.Lock()
	ch := x.wait[seq]
	delete(x.wait, seq)
	x.mu.Unlock()
	if ch != nil {
		ch <- r
	}
	return ch != nil
}

func (x *xConn) fail(err error) {
	x.c.Close()
	x.mu.Lock()
	if x.err == nil {
		x.err = err
	}
	for seq, ch := range x.wait {
		ch <- xReply{err: errXClosed}
		delete(x.wait, seq)
	}
	x.mu.Unlock()
}

// events takes the queued events.
func (x *xConn) events() [][]byte {
	x.mu.Lock()
	defer x.mu.Unlock()
	q := x.evq
	x.evq = nil
	return q
}

// Close ends the connection; the server then frees its windows.
func (x *xConn) Close() error {
	err := x.c.Close()
	<-x.closed
	return err
}

// send writes a request that has no reply.
func (x *xConn) send(req []byte) error {
	x.wmu.Lock()
	defer x.wmu.Unlock()
	x.seq++
	_, err := x.c.Write(req)
	return err
}

// call writes a request and waits for its reply.
func (x *xConn) call(req []byte) ([]byte, error) {
	ch := make(chan xReply, 1)
	x.wmu.Lock()
	seq := x.seq + 1
	x.mu.Lock()
	if x.err != nil {
		x.mu.Unlock()
		x.wmu.Unlock()
		return nil, errXClosed
	}
	x.wait[seq] = ch
	x.mu.Unlock()
	x.seq = seq
	_, err := x.c.Write(req)
	x.wmu.Unlock()
	if err != nil {
		x.answer(seq, xReply{})
		return nil, err
	}
	t := time.NewTimer(xTimeout)
	defer t.Stop()
	select {
	case r := <-ch:
		return r.b, r.err
	case <-t.C:
		x.mu.Lock()
		delete(x.wait, seq)
		x.mu.Unlock()
		return nil, errors.New("display: X server did not answer")
	}
}

// internAtom returns the atom for name, creating it if needed.
func (x *xConn) internAtom(name string) (uint32, error) {
	r, err := x.call(xreq(xInternAtom, 0).u16(uint16(len(name))).u16(0).str(name).done())
	if err != nil {
		return 0, err
	}
	return le.Uint32(r[8:]), nil
}

// getProperty reads up to 256 KB of a property's value.
func (x *xConn) getProperty(win, prop, typ uint32) ([]byte, error) {
	r, err := x.call(xreq(xGetProperty, 0).u32(win).u32(prop).u32(typ).u32(0).u32(1 << 16).done())
	if err != nil {
		return nil, err
	}
	format, n := int(r[1]), int(le.Uint32(r[16:]))
	size := n * format / 8
	if 32+size > len(r) {
		return nil, errors.New("display: X property reply too short")
	}
	return r[32 : 32+size], nil
}

// keyboardMapping returns the keysyms of every keycode, perCode a keycode.
func (x *xConn) keyboardMapping() (syms []uint32, perCode int, err error) {
	count := int(x.maxKey) - int(x.minKey) + 1
	r, err := x.call(xreq(xGetKeyboardMapping, 0).u8(x.minKey).u8(byte(count)).u16(0).done())
	if err != nil {
		return nil, 0, err
	}
	perCode = int(r[1])
	for i := 32; i+4 <= len(r); i += 4 {
		syms = append(syms, le.Uint32(r[i:]))
	}
	return syms, perCode, nil
}

// translate returns where (0,0) of win is on the root window.
func (x *xConn) translate(win uint32) (int, int, error) {
	r, err := x.call(xreq(xTranslateCoordinates, 0).u32(win).u32(x.scr.root).u16(0).u16(0).done())
	if err != nil {
		return 0, 0, err
	}
	return int(int16(le.Uint16(r[12:]))), int(int16(le.Uint16(r[14:]))), nil
}

// changeProperty replaces a property. format is 8 or 32; data holds whole
// items.
func (x *xConn) changeProperty(win, prop, typ uint32, format byte, data []byte) error {
	n := len(data) * 8 / int(format)
	return x.send(xreq(xChangeProperty, 0).u32(win).u32(prop).u32(typ).u8(format).pad(3).u32(uint32(n)).str(string(data)).done())
}

// configure sets a window's position, size or stacking: mask bits as in
// ConfigureWindow, values in bit order.
func (x *xConn) configure(win uint32, mask uint16, vals ...uint32) error {
	b := xreq(xConfigureWindow, 0).u32(win).u16(mask).u16(0)
	for _, v := range vals {
		b = b.u32(v)
	}
	return x.send(b.done())
}

// clientMessage sends a 32-bit ClientMessage about win to the root window,
// the way window managers take EWMH requests (_NET_WM_STATE and the like).
func (x *xConn) clientMessage(win, typ uint32, data [5]uint32) error {
	ev := xbuf{xClientMessage, 32}.u16(0).u32(win).u32(typ)
	for _, v := range data {
		ev = ev.u32(v)
	}
	const substructure = 1<<19 | 1<<20 // SubstructureNotify | SubstructureRedirect
	return x.send(xreq(xSendEvent, 0).u32(x.scr.root).u32(substructure).str(string(ev)).done())
}

// putImage draws a frame of pixel values (4 bytes each, rows top-down) at
// (0,0), in strips that fit the server's request size.
func (x *xConn) putImage(win, gc uint32, w, h int, pix []byte) error {
	rows := max(1, (x.maxReq-6)/max(w, 1))
	for y := 0; y < h; y += rows {
		n := min(rows, h-y)
		b := xreq(xPutImage, 2). // ZPixmap
						u32(win).u32(gc).u16(uint16(w)).u16(uint16(n)).u16(0).u16(uint16(y)).
						u8(0).u8(x.scr.depth).u16(0)
		b = append(b, pix[y*w*4:(y+n)*w*4]...)
		if err := x.send(b.done()); err != nil {
			return err
		}
	}
	return nil
}

// encode converts RGBA bytes to the screen's pixel values.
func (x *xConn) encode(dst, rgba []byte) {
	s := x.scr
	for i := 0; i+3 < len(rgba); i += 4 {
		v := uint32(rgba[i])<<s.rShift | uint32(rgba[i+1])<<s.gShift | uint32(rgba[i+2])<<s.bShift
		if x.msbImage {
			binary.BigEndian.PutUint32(dst[i:], v)
		} else {
			le.PutUint32(dst[i:], v)
		}
	}
}

var le = binary.LittleEndian

// xbuf builds a request.
type xbuf []byte

func xreq(op, detail byte) xbuf { return xbuf{op, detail, 0, 0} }

func (b xbuf) u8(v byte) xbuf    { return append(b, v) }
func (b xbuf) u16(v uint16) xbuf { return le.AppendUint16(b, v) }
func (b xbuf) u32(v uint32) xbuf { return le.AppendUint32(b, v) }
func (b xbuf) pad(n int) xbuf    { return append(b, make([]byte, n)...) }

// str appends s padded to 4 bytes.
func (b xbuf) str(s string) xbuf {
	b = append(b, s...)
	return b.pad(pad4(len(s)) - len(s))
}

// done pads the request to 4 bytes and sets its length.
func (b xbuf) done() []byte {
	b = b.pad(pad4(len(b)) - len(b))
	le.PutUint16(b[2:], uint16(len(b)/4))
	return b
}

func pad4(n int) int { return (n + 3) &^ 3 }

// xDisplay is a parsed DISPLAY variable.
type xDisplay struct {
	network string // "unix" or "tcp"
	addr    string // socket path, or host:port
	host    string // host name for tcp
	number  string // display number
	screen  int
}

// parseDisplay reads DISPLAY: ":0", ":1.0", "unix:0", "host:0.1", or a
// socket path with the display after its last colon ("/tmp/launch/org:0").
func parseDisplay(s string) (xDisplay, error) {
	i := strings.LastIndex(s, ":")
	if i < 0 {
		return xDisplay{}, fmt.Errorf("display: bad DISPLAY %q", s)
	}
	host, rest := s[:i], s[i+1:]
	num, scr, _ := strings.Cut(rest, ".")
	n, err := strconv.Atoi(num)
	if err != nil || n < 0 {
		return xDisplay{}, fmt.Errorf("display: bad DISPLAY %q", s)
	}
	d := xDisplay{number: num}
	if scr != "" {
		if d.screen, err = strconv.Atoi(scr); err != nil {
			return xDisplay{}, fmt.Errorf("display: bad DISPLAY %q", s)
		}
	}
	switch {
	case strings.HasPrefix(host, "/"):
		d.network, d.addr = "unix", host
	case host == "" || host == "unix":
		d.network, d.addr = "unix", "/tmp/.X11-unix/X"+num
	default:
		d.network, d.host = "tcp", strings.Trim(host, "[]")
		d.addr = net.JoinHostPort(d.host, strconv.Itoa(6000+n))
	}
	return d, nil
}

// dialX connects to the display: on Linux the abstract socket first (what
// Xlib does; it works where /tmp is private), then the socket file.
func dialX(d xDisplay) (net.Conn, error) {
	if d.network == "unix" {
		if c, err := net.DialTimeout("unix", "@"+d.addr, xTimeout); err == nil {
			return c, nil
		}
	}
	c, err := net.DialTimeout(d.network, d.addr, xTimeout)
	if err != nil {
		return nil, fmt.Errorf("display: no X server at %s: %w", d.addr, err)
	}
	return c, nil
}

// Xauthority address families.
const (
	familyInternet = 0
	familyLocal    = 256
	familyWild     = 65535
)

type xauthEntry struct {
	family             uint16
	addr, number, name string
	data               []byte
}

// parseXauth reads an Xauthority file: records of a big-endian family and
// four length-prefixed fields.
func parseXauth(b []byte) []xauthEntry {
	var out []xauthEntry
	field := func() (string, bool) {
		if len(b) < 2 {
			return "", false
		}
		n := int(binary.BigEndian.Uint16(b))
		if len(b) < 2+n {
			return "", false
		}
		s := string(b[2 : 2+n])
		b = b[2+n:]
		return s, true
	}
	for len(b) >= 2 {
		e := xauthEntry{family: binary.BigEndian.Uint16(b)}
		b = b[2:]
		var data string
		var ok1, ok2, ok3, ok4 bool
		e.addr, ok1 = field()
		e.number, ok2 = field()
		e.name, ok3 = field()
		data, ok4 = field()
		if !ok1 || !ok2 || !ok3 || !ok4 {
			break
		}
		e.data = []byte(data)
		out = append(out, e)
	}
	return out
}

// pickXauth returns the MIT-MAGIC-COOKIE-1 for the display, if any.
func pickXauth(entries []xauthEntry, d xDisplay, hostname string) (string, []byte) {
	local := d.network == "unix" || d.host == "localhost" || d.host == "127.0.0.1"
	var ip net.IP
	if d.network == "tcp" {
		ip = net.ParseIP(d.host).To4()
	}
	for _, e := range entries {
		if e.name != "MIT-MAGIC-COOKIE-1" || (e.number != "" && e.number != d.number) {
			continue
		}
		switch {
		case e.family == familyWild,
			e.family == familyLocal && local && e.addr == hostname,
			e.family == familyInternet && ip != nil && e.addr == string(ip):
			return e.name, e.data
		}
	}
	return "", nil
}

// xauth reads the user's Xauthority file for the display's cookie.
func xauth(d xDisplay) (string, []byte) {
	path := os.Getenv("XAUTHORITY")
	if path == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", nil
		}
		path = filepath.Join(home, ".Xauthority")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", nil
	}
	host, _ := os.Hostname()
	return pickXauth(parseXauth(b), d, host)
}
