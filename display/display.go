// Package display shows a panel's screen on a device the host drives
// directly, without a browser: on a Linux device with no desktop (a
// Raspberry Pi) the framebuffer for output and evdev for touch, and on a
// Windows or Linux desktop a window with the mouse as touch (Win32 calls,
// or the X11 protocol on Linux). A panel's Draw is pure Go (gns/gfx), so
// this needs nothing else installed and no cgo.
package display

import (
	"context"
	"errors"
	"hash/maphash"
	"image"
	"image/color"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/gns/gfx"
	xdraw "golang.org/x/image/draw"
)

// Touch is a touch-screen event in device pixels. A desktop window also
// sends mouse wheel turns as a Touch with Wheel set (the pointer at X, Y;
// Down is not changed by it).
type Touch struct {
	X, Y  int
	Down  bool // finger on the screen
	Wheel int  // wheel notches, positive away from you; 0 for a touch
	Shift bool // Shift held during the wheel turn
}

// Keyboard is a Device with a keyboard (a desktop window). Keys sends key
// names: "Left", "Right", "Up", "Down", "Enter", "Escape", "Backspace",
// "PageUp", "PageDown", "Plus", "Minus", and "A" to "Z" and "0" to "9".
type Keyboard interface {
	Keys() <-chan string
}

// Panels shown by Run may take more than bus.Input offers. Run calls these
// when the panel has them (panels/face does).
type (
	// Releaser is told when the finger or button comes up, for keys with
	// a long-press action.
	Releaser interface{ Release(x, y int) }
	// Wheeler takes mouse wheel turns at a point.
	Wheeler interface{ Wheel(x, y, n int, shift bool) }
	// KeyPresser takes keyboard keys and reports whether one did anything.
	KeyPresser interface{ KeyPress(name string) bool }
)

// FlexScreen is a screen that lays itself out for the space it has, as the
// app's own screens do, instead of being scaled to fit like a unit's. w
// and h are the space in pixels at 100% desktop scaling, s the render
// scale; the image is w*s x h*s. Touches come back in w x h pixels.
type FlexScreen interface {
	DrawFlex(w, h, s int) image.Image
}

// DPIer is a Device that knows the desktop's scaling (96 = 100%).
type DPIer interface{ DPI() int }

// FlexMin is the least width a FlexScreen is laid out for: a narrower
// device shows it smaller.
const FlexMin = 800

// flexSize is the space a FlexScreen gets on a device of w x h pixels, and
// the render scale that covers it.
func flexSize(dev Device, w, h int) (lw, lh, s int) {
	dpi := 96
	if d, ok := dev.(DPIer); ok && d.DPI() > 0 {
		dpi = d.DPI()
	}
	lw = max(1, w*96/dpi)
	lw = max(lw, FlexMin)
	lh = max(1, h*lw/w)
	return lw, lh, min(gfx.MaxScale, max(1, (w+lw-1)/lw))
}

// Device is a screen with optional touch. Size may change between frames
// (a desktop window being resized); Run follows it.
type Device interface {
	Size() (w, h int)
	Show(img *image.RGBA) error
	Touches() <-chan Touch // nil if no touch
	Close() error
}

// Closer is a Device the user can close (a desktop window). Run returns
// when Closed is closed.
type Closer interface {
	Closed() <-chan struct{}
}

// ErrUnsupported: no framebuffer display on this platform.
var ErrUnsupported = errors.New("display: framebuffer output is Linux only")

// ScaledScreen is a panel that can render at an integer scale (sharp,
// anti-aliased text on a big screen).
type ScaledScreen interface {
	DrawScaled(s int) image.Image
}

// MaxFPS caps redraws (the Pi 3 shares one CPU budget with the panel),
// except for a FrameRater.
const MaxFPS = 15

// FrameRater is a panel drawn at its own frame rate, for a picture that
// moves all the time.
type FrameRater interface{ FPS() int }

// Run shows the panel returned by get (looked up each frame, so a reloaded
// panel is picked up) until ctx ends. Frames are pushed only when they
// change. Touches go to the panel's Input, in its own screen pixels.
func Run(ctx context.Context, dev Device, get func() bus.Panel) error {
	w, h := dev.Size()
	frame := image.NewRGBA(image.Rect(0, 0, w, h))
	var closed <-chan struct{}
	if c, ok := dev.(Closer); ok {
		closed = c.Closed()
	}
	var keys <-chan string
	if k, ok := dev.(Keyboard); ok {
		keys = k.Keys()
	}
	var last uint64
	var fit image.Rectangle // where the panel's image is drawn
	var srcW, srcH int
	fps := MaxFPS
	tk := time.NewTicker(time.Second / MaxFPS)
	defer tk.Stop()
	touches := dev.Touches()
	var down bool
	var lx, ly int
	var native image.Point // the panel's own screen size, once known
	toPanel := func(t Touch) (int, int, bool) {
		if fit.Empty() || !image.Pt(t.X, t.Y).In(fit) {
			return 0, 0, false
		}
		return (t.X - fit.Min.X) * srcW / fit.Dx(), (t.Y - fit.Min.Y) * srcH / fit.Dy(), true
	}
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-closed:
			return nil
		case k := <-keys:
			if kp, ok := get().(KeyPresser); ok {
				kp.KeyPress(k)
			}
		case t := <-touches:
			p := get()
			x, y, inside := toPanel(t)
			if t.Wheel != 0 {
				if wh, ok := p.(Wheeler); ok && inside {
					wh.Wheel(x, y, t.Wheel, t.Shift)
				}
				continue
			}
			in, ok := p.(bus.Input)
			if !ok {
				continue
			}
			switch {
			case t.Down && !down && inside:
				in.Touch(x, y)
				down, lx, ly = true, x, y
			case t.Down && down && inside:
				if x != lx || y != ly {
					in.Drag(x, y, x-lx, y-ly)
					lx, ly = x, y
				}
			case !t.Down && down:
				down = false
				if r, ok := p.(Releaser); ok {
					r.Release(lx, ly)
				}
			}
		case <-tk.C:
			p := get()
			if p == nil {
				continue
			}
			want := MaxFPS
			if f, ok := p.(FrameRater); ok && f.FPS() > 0 {
				want = f.FPS()
			}
			if want != fps {
				fps = want
				tk.Reset(time.Second / time.Duration(fps))
			}
			if nw, nh := dev.Size(); nw != w || nh != h {
				// resized: draw again at the new size even if the panel
				// did not change
				w, h = nw, nh
				frame = image.NewRGBA(image.Rect(0, 0, w, h))
				last = 0
			}
			if w <= 0 || h <= 0 {
				continue
			}
			var img image.Image
			var s int
			flex, isFlex := p.(FlexScreen)
			if isFlex {
				var lw, lh int
				lw, lh, s = flexSize(dev, w, h)
				img = flex.DrawFlex(lw, lh, s)
			} else {
				img, s = render(p, w, h, native)
			}
			if img == nil {
				continue
			}
			b := img.Bounds()
			srcW, srcH = b.Dx()/s, b.Dy()/s
			if native = image.Pt(srcW, srcH); isFlex {
				native = image.Point{} // the next panel's size is not this one's
			}
			// compare the panel's pixels before scaling them: most frames are
			// unchanged, and resampling costs more than hashing
			hv := hashImage(img)
			if hv == last {
				recycle(p, img)
				continue
			}
			last = hv
			if fit = Fit(b.Dx(), b.Dy(), w, h); isFlex {
				fit = image.Rect(0, 0, w, h) // laid out for this shape: rounding must not leave an edge
			}
			Blit(frame, img, fit)
			recycle(p, img) // copied into frame
			if err := dev.Show(frame); err != nil {
				return err
			}
		}
	}
}

// recycle hands a drawn frame back to a panel that reuses its frames
// (gfx.Recycler), once Run is done with it.
func recycle(p bus.Panel, img image.Image) {
	if r, ok := p.(gfx.Recycler); ok {
		r.Recycle(img)
	}
}

// render draws the panel at the smallest integer scale s that covers the
// area it is shown in, so Blit only ever shrinks it, by less than half.
// Drawing smaller and stretching the frame made text blocky and uneven
// (600 px wide on an 800 px screen). native is the panel's own size (zero
// until the first frame).
func render(p bus.Panel, w, h int, native image.Point) (image.Image, int) {
	scr, ok := p.(bus.Screen)
	if !ok {
		return nil, 1
	}
	ss, ok := p.(ScaledScreen)
	if !ok {
		return scr.Draw(), 1
	}
	if native.X == 0 {
		// first frame: learn the panel's size, then draw it at its scale
		img := scr.Draw()
		b := img.Bounds()
		if native = image.Pt(b.Dx(), b.Dy()); native.X == 0 || native.Y == 0 {
			return img, 1
		}
	}
	fit := Fit(native.X, native.Y, w, h)
	s := min(8, max(1, (fit.Dx()+native.X-1)/native.X))
	if s == 1 {
		return scr.Draw(), 1
	}
	return ss.DrawScaled(s), s
}

// Fit returns the largest rectangle with the source's aspect ratio,
// centred in w x h.
func Fit(sw, sh, w, h int) image.Rectangle {
	if sw <= 0 || sh <= 0 {
		return image.Rectangle{}
	}
	dw, dh := w, sh*w/sw
	if dh > h {
		dw, dh = sw*h/sh, h
	}
	x, y := (w-dw)/2, (h-dh)/2
	return image.Rect(x, y, x+dw, y+dh)
}

// Blit scales src into r of dst and clears the rest: a straight copy when
// the sizes match, else a bilinear resample, which keeps anti-aliased text
// smooth (render draws src at least as large as r).
func Blit(dst *image.RGBA, src image.Image, r image.Rectangle) {
	clearOutside(dst, r)
	sb := src.Bounds()
	rgba, isRGBA := src.(*image.RGBA)
	if sb.Dx() != r.Dx() || sb.Dy() != r.Dy() {
		if isRGBA {
			scale(dst, r, rgba, sb)
		} else {
			xdraw.BiLinear.Scale(dst, r, src, sb, xdraw.Src, nil)
		}
		return
	}
	if isRGBA {
		c := r.Intersect(dst.Rect)
		for y := c.Min.Y; y < c.Max.Y; y++ {
			o := dst.PixOffset(c.Min.X, y)
			so := rgba.PixOffset(sb.Min.X+c.Min.X-r.Min.X, sb.Min.Y+y-r.Min.Y)
			copy(dst.Pix[o:o+4*c.Dx()], rgba.Pix[so:so+4*c.Dx()])
		}
		return
	}
	for y := r.Min.Y; y < r.Max.Y; y++ {
		sy := sb.Min.Y + (y-r.Min.Y)*sb.Dy()/r.Dy()
		for x := r.Min.X; x < r.Max.X; x++ {
			sx := sb.Min.X + (x-r.Min.X)*sb.Dx()/r.Dx()
			o := dst.PixOffset(x, y)
			if isRGBA {
				so := rgba.PixOffset(sx, sy)
				copy(dst.Pix[o:o+4], rgba.Pix[so:so+4])
				continue
			}
			c := color.RGBAModel.Convert(src.At(sx, sy)).(color.RGBA)
			dst.Pix[o], dst.Pix[o+1], dst.Pix[o+2], dst.Pix[o+3] = c.R, c.G, c.B, 0xff
		}
	}
}

// hashImage hashes an image's pixels.
func hashImage(img image.Image) uint64 {
	switch m := img.(type) {
	case *image.RGBA:
		return hashPix(m.Pix)
	case *image.NRGBA:
		return hashPix(m.Pix)
	}
	b := img.Bounds()
	m := image.NewRGBA(b)
	xdraw.Draw(m, b, img, b.Min, xdraw.Src)
	return hashPix(m.Pix)
}

// hashSeed is per process: frame hashes are only compared within one run.
var hashSeed = maphash.MakeSeed()

// hashPix hashes a frame's pixel bytes. maphash reads 8 bytes at a time
// with the CPU's AES instructions, about 12 times faster than FNV-1a's
// byte at a time; a 1280 x 800 frame at 2x is 16 MB, hashed every frame.
func hashPix(b []byte) uint64 {
	return maphash.Bytes(hashSeed, b)
}
