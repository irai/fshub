//go:build linux

package display

import (
	"bufio"
	"encoding/binary"
	"errors"
	"image"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"unsafe"
)

// Framebuffer is a Linux framebuffer (/dev/fb0) with an evdev touch
// screen if one is found.
type Framebuffer struct {
	f       *os.File
	w, h    int
	bpp     int
	stride  int
	buf     []byte
	touch   *os.File
	touches chan Touch
}

func readSys(fb, name string) string {
	b, _ := os.ReadFile(filepath.Join("/sys/class/graphics", fb, name))
	return strings.TrimSpace(string(b))
}

// OpenFramebuffer opens dev (default /dev/fb0) and the touch screen (touch
// is an evdev path; "" finds one by name, "-" for none).
func OpenFramebuffer(dev, touch string) (*Framebuffer, error) {
	if dev == "" {
		dev = "/dev/fb0"
	}
	name := filepath.Base(dev)
	size := strings.Split(readSys(name, "virtual_size"), ",")
	if len(size) != 2 {
		return nil, errors.New("display: no framebuffer " + dev)
	}
	w, _ := strconv.Atoi(size[0])
	h, _ := strconv.Atoi(size[1])
	bpp, _ := strconv.Atoi(readSys(name, "bits_per_pixel"))
	stride, _ := strconv.Atoi(readSys(name, "stride"))
	if stride == 0 {
		stride = w * bpp / 8
	}
	if bpp != 16 && bpp != 32 {
		return nil, errors.New("display: unsupported framebuffer depth " + strconv.Itoa(bpp))
	}
	f, err := os.OpenFile(dev, os.O_RDWR, 0)
	if err != nil {
		return nil, err
	}
	fb := &Framebuffer{f: f, w: w, h: h, bpp: bpp, stride: stride, buf: make([]byte, stride*h)}
	if touch != "-" {
		if touch == "" {
			touch = findTouch()
		}
		if touch != "" {
			if t, err := os.Open(touch); err == nil {
				fb.touch = t
				fb.touches = make(chan Touch, 64)
				go fb.readTouch()
			}
		}
	}
	return fb, nil
}

// Size implements Device.
func (fb *Framebuffer) Size() (int, int) { return fb.w, fb.h }

// Show implements Device: RGBA to RGB565 or BGRA (the Pi's formats).
func (fb *Framebuffer) Show(img *image.RGBA) error {
	for y := 0; y < fb.h && y < img.Rect.Dy(); y++ {
		row := fb.buf[y*fb.stride:]
		src := img.Pix[y*img.Stride:]
		for x := 0; x < fb.w && x < img.Rect.Dx(); x++ {
			r, g, b := src[4*x], src[4*x+1], src[4*x+2]
			if fb.bpp == 16 {
				v := uint16(r>>3)<<11 | uint16(g>>2)<<5 | uint16(b>>3)
				binary.LittleEndian.PutUint16(row[2*x:], v)
			} else {
				row[4*x], row[4*x+1], row[4*x+2], row[4*x+3] = b, g, r, 0xff
			}
		}
	}
	_, err := fb.f.WriteAt(fb.buf, 0)
	return err
}

// Touches implements Device.
func (fb *Framebuffer) Touches() <-chan Touch { return fb.touches }

// Close implements Device.
func (fb *Framebuffer) Close() error {
	if fb.touch != nil {
		fb.touch.Close()
	}
	return fb.f.Close()
}

// findTouch returns the first evdev device that looks like a touch screen.
func findTouch() string {
	ms, _ := filepath.Glob("/sys/class/input/event*/device/name")
	for _, m := range ms {
		b, _ := os.ReadFile(m)
		n := strings.ToLower(string(b))
		if strings.Contains(n, "touch") || strings.Contains(n, "ft5406") || strings.Contains(n, "-ts") || strings.Contains(n, "goodix") {
			ev := filepath.Base(filepath.Dir(filepath.Dir(m)))
			return "/dev/input/" + ev
		}
	}
	return ""
}

// evdev constants
const (
	evSyn         = 0
	evKey         = 1
	evAbs         = 3
	absX          = 0x00
	absY          = 0x01
	absMTX        = 0x35
	absMTY        = 0x36
	btnTouch      = 0x14a
	synReport     = 0
	eviocgabsBase = 0x80184540 // EVIOCGABS(0): _IOR('E', 0x40, struct input_absinfo)
)

type absInfo struct{ Value, Min, Max, Fuzz, Flat, Res int32 }

func absRange(f *os.File, code uint32) (min, max int32) {
	var ai absInfo
	_, _, e := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), uintptr(eviocgabsBase+code), uintptr(unsafe.Pointer(&ai)))
	if e != 0 || ai.Max <= ai.Min {
		return 0, 0
	}
	return ai.Min, ai.Max
}

func (fb *Framebuffer) readTouch() {
	xmin, xmax := absRange(fb.touch, absX)
	ymin, ymax := absRange(fb.touch, absY)
	if xmax == 0 {
		xmin, xmax = absRange(fb.touch, absMTX)
		ymin, ymax = absRange(fb.touch, absMTY)
	}
	if xmax == 0 { // assume the touch panel matches the screen
		xmax, ymax = int32(fb.w-1), int32(fb.h-1)
	}
	var tv syscall.Timeval
	evSize := int(unsafe.Sizeof(tv)) + 8 // timeval, type u16, code u16, value s32
	r := bufio.NewReader(fb.touch)
	buf := make([]byte, evSize)
	var x, y int32
	down := false
	for {
		if _, err := ioReadFull(r, buf); err != nil {
			return
		}
		o := int(unsafe.Sizeof(tv))
		typ := binary.LittleEndian.Uint16(buf[o:])
		code := binary.LittleEndian.Uint16(buf[o+2:])
		val := int32(binary.LittleEndian.Uint32(buf[o+4:]))
		switch {
		case typ == evAbs && (code == absX || code == absMTX):
			x = val
		case typ == evAbs && (code == absY || code == absMTY):
			y = val
		case typ == evKey && code == btnTouch:
			down = val != 0
		case typ == evSyn && code == synReport:
			t := Touch{X: int((x - xmin) * int32(fb.w) / (xmax - xmin + 1)), Y: int((y - ymin) * int32(fb.h) / (ymax - ymin + 1)), Down: down}
			select {
			case fb.touches <- t:
			default:
			}
		}
	}
}

func ioReadFull(r *bufio.Reader, b []byte) (int, error) {
	n := 0
	for n < len(b) {
		m, err := r.Read(b[n:])
		n += m
		if err != nil {
			return n, err
		}
	}
	return n, nil
}

// Available reports whether this host has a framebuffer to drive.
func Available() bool {
	_, err := os.Stat("/dev/fb0")
	return err == nil && os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == ""
}
