package face

import (
	"context"
	"image"
	"image/draw"
	"math"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/gns/gfx"
	xdraw "golang.org/x/image/draw"
)

// Repeat timing for a held ring click, as on the GDU browser page.
const (
	repeatDelay = 350 * time.Millisecond
	repeatEvery = 90 * time.Millisecond
)

// maxSuper bounds the pixels of the supersampled static face, so a large
// face (the GDU 1210) is not drawn at an enormous size.
const maxSuper = 8 << 20

// PixelSize is the size of a face drawn around a screen of native pixels:
// the face is scaled so its screen area is exactly the panel's own screen,
// and the bezel lies outside it. A window showing the face opens at this
// size, so the screen keeps the unit's dimensions with or without
// controls.
func (f Face) PixelSize(native image.Point) image.Point {
	k := f.scale(native)
	return image.Pt(int(math.Round(float64(f.W)*k)), int(math.Round(float64(f.H)*k)))
}

// scale is pixels per face unit for a screen of native pixels.
func (f Face) scale(native image.Point) float64 {
	if native.X <= 0 || f.Screen.Dx() <= 0 {
		return 1
	}
	return float64(native.X) / float64(f.Screen.Dx())
}

// Panel shows a panel inside its face: the bezel is drawn around the
// panel's screen, and input on the bezel becomes the panel's Key and Knob
// calls. It is for a display fshub drives (display.Run), not for the bus:
// the panel itself stays on the bus, unchanged.
//
// Panel works in pixels: at scale 1 its screen area is exactly the panel's
// own screen (PixelSize), so the screen is drawn without resampling and a
// touch on it lands on the same pixel as without the face.
//
// Panel implements bus.Screen and bus.Input, plus Release, Wheel and
// KeyPress, which display.Run calls when present.
type Panel struct {
	P bus.Panel
	F Face

	native image.Point     // the panel's own screen size
	k      float64         // pixels per face unit
	size   image.Point     // the face in pixels at scale 1
	scr    image.Rectangle // the screen in pixels at scale 1

	mu    sync.Mutex
	base  map[int]*image.RGBA // static face per scale
	act   hit                 // what the pointer is pressing
	held  bool                // the press became a long press
	timer *time.Timer         // long press or repeat
	gen   int                 // bumped on each press, so a stale timer does nothing
	at    image.Point         // where a touch on the screen went down, panel pixels

	frames gfx.FramePool // frames handed back (Recycle), drawn into again
}

// holdSlop is how far a finger may wander, in panel pixels, and still be a
// touch and hold rather than a drag.
const holdSlop = 6

// New returns p shown inside f. It draws p once to learn its screen size.
func New(p bus.Panel, f Face) *Panel {
	w := &Panel{P: p, F: f, base: map[int]*image.RGBA{}}
	if scr, ok := p.(bus.Screen); ok {
		b := scr.Draw().Bounds()
		w.native = image.Pt(b.Dx(), b.Dy())
	}
	if w.native.X == 0 {
		w.native = f.Screen.Size()
	}
	w.k = f.scale(w.native)
	w.size = f.PixelSize(w.native)
	at := image.Pt(int(math.Round(float64(f.Screen.Min.X)*w.k)), int(math.Round(float64(f.Screen.Min.Y)*w.k)))
	w.scr = image.Rectangle{Min: at, Max: at.Add(w.native)}
	return w
}

// Inner is the panel shown.
func (w *Panel) Inner() bus.Panel { return w.P }

// Size is the face in pixels at scale 1 (Face.PixelSize).
func (w *Panel) Size() image.Point { return w.size }

// Descriptor is the panel's.
func (w *Panel) Descriptor() bus.Descriptor { return w.P.Descriptor() }

// Run is not used: the panel runs on the bus by itself.
func (w *Panel) Run(ctx context.Context, _ bus.Port) error { <-ctx.Done(); return nil }

type scaled interface{ DrawScaled(s int) image.Image }

// Draw implements bus.Screen.
func (w *Panel) Draw() image.Image { return w.DrawScaled(1) }

// DrawScaled draws the face at s times its pixel size with the panel's
// screen in it, and the key or push being pressed shown down.
func (w *Panel) DrawScaled(s int) image.Image {
	s = max(1, min(gfx.MaxScale, s))
	base := w.static(s)
	out := w.frames.Get(base.Rect) // every pixel is written below
	copy(out.Pix, base.Pix)
	w.mu.Lock()
	act := w.act
	w.mu.Unlock()
	switch act.kind {
	case hitKey:
		darken(out, w.toPixels(w.F.Keys[act.i].R, s), false)
	case hitPush:
		k := w.F.Knobs[act.i]
		darken(out, w.toPixels(image.Rect(k.C.X-k.Push, k.C.Y-k.Push, k.C.X+k.Push, k.C.Y+k.Push), s), true)
	}
	if scr, ok := w.P.(bus.Screen); ok {
		dst := image.Rectangle{Min: w.scr.Min.Mul(s), Max: w.scr.Max.Mul(s)}
		var img image.Image
		if ss, ok := w.P.(scaled); ok {
			img = ss.DrawScaled(s)
		} else {
			img = scr.Draw()
		}
		if b := img.Bounds(); b.Dx() == dst.Dx() && b.Dy() == dst.Dy() {
			draw.Draw(out, dst, img, b.Min, draw.Src)
		} else {
			xdraw.BiLinear.Scale(out, dst, img, b, xdraw.Src, nil)
		}
		if r, ok := w.P.(gfx.Recycler); ok {
			r.Recycle(img) // copied into out
		}
	}
	return out
}

// Recycle implements gfx.Recycler: a frame from Draw or DrawScaled that
// the caller is done with, to draw a later frame into.
func (w *Panel) Recycle(img image.Image) { w.frames.Put(img) }

// toPixels maps a rectangle in face units to pixels at scale s.
func (w *Panel) toPixels(r image.Rectangle, s int) image.Rectangle {
	f := w.k * float64(s)
	p := func(v int) int { return int(math.Round(float64(v) * f)) }
	return image.Rect(p(r.Min.X), p(r.Min.Y), p(r.Max.X), p(r.Max.Y))
}

// darken shades r of img to show a pressed key (or, round, a knob push).
func darken(img *image.RGBA, r image.Rectangle, round bool) {
	r = r.Intersect(img.Rect)
	cx, cy := float64(r.Min.X+r.Max.X)/2, float64(r.Min.Y+r.Max.Y)/2
	rad := float64(r.Dx()) / 2
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			if round && math.Hypot(float64(x)+0.5-cx, float64(y)+0.5-cy) > rad {
				continue
			}
			o := img.PixOffset(x, y)
			for i := 0; i < 3; i++ {
				img.Pix[o+i] = uint8(uint16(img.Pix[o+i]) * 5 / 8)
			}
		}
	}
}

// static is the face at rest at scale s: drawn in face units at an integer
// scale at least twice the final one, then shrunk to the pixel size, so
// edges are smooth and the screen area comes out at exactly native x s.
func (w *Panel) static(s int) *image.RGBA {
	w.mu.Lock()
	b, ok := w.base[s]
	w.mu.Unlock()
	if ok {
		return b
	}
	ss := max(1, min(gfx.MaxScale, int(math.Ceil(2*w.k*float64(s)))))
	for ss > 1 && w.F.W*w.F.H*ss*ss > maxSuper {
		ss--
	}
	c := gfx.NewScaled(w.F.W, w.F.H, ss)
	w.F.drawStatic(c)
	b = image.NewRGBA(image.Rect(0, 0, w.size.X*s, w.size.Y*s))
	if b.Rect.Eq(c.Img.Rect) {
		copy(b.Pix, c.Img.Pix)
	} else {
		xdraw.CatmullRom.Scale(b, b.Rect, c.Img, c.Img.Rect, xdraw.Src, nil)
	}
	w.mu.Lock()
	w.base[s] = b
	w.mu.Unlock()
	return b
}

// hit is what a point on the face is.
type hit struct {
	kind int
	i    int    // key or knob index
	name string // key or knob name
	n    int    // knob steps
	hold int    // long press time, ms
}

const (
	hitNone = iota
	hitScreen
	hitKey
	hitPush
	hitRing
)

// hitAt finds what is at pixel (x, y) (scale 1).
func (w *Panel) hitAt(x, y int) hit {
	if image.Pt(x, y).In(w.scr) {
		return hit{kind: hitScreen}
	}
	fx, fy := float64(x)/w.k, float64(y)/w.k // face units
	for i, k := range w.F.Keys {
		r := k.R
		if fx >= float64(r.Min.X) && fx < float64(r.Max.X) && fy >= float64(r.Min.Y) && fy < float64(r.Max.Y) && k.Name != "" {
			return hit{kind: hitKey, i: i, name: k.Name, hold: k.HoldMs}
		}
	}
	for i, k := range w.F.Knobs {
		d := math.Hypot(fx-float64(k.C.X), fy-float64(k.C.Y))
		if d > float64(k.R) {
			continue
		}
		if k.Push > 0 && d <= float64(k.Push) {
			if k.PushName == "" {
				return hit{}
			}
			return hit{kind: hitPush, i: i, name: k.PushName, hold: k.PushHoldMs}
		}
		name := k.Outer
		if k.Inner > 0 && d <= float64(k.Inner) {
			name = k.InnerName
		}
		if name == "" {
			return hit{}
		}
		n := 1
		if fx < float64(k.C.X) {
			n = -1
		}
		return hit{kind: hitRing, i: i, name: name, n: n}
	}
	return hit{}
}

func (w *Panel) input() bus.Input {
	in, _ := w.P.(bus.Input)
	return in
}

// Touch implements bus.Input: a finger or the mouse button goes down at
// pixel (x, y).
func (w *Panel) Touch(x, y int) {
	in := w.input()
	if in == nil {
		return
	}
	h := w.hitAt(x, y)
	w.mu.Lock()
	w.stopLocked()
	w.act, w.held = h, false
	w.gen++
	gen := w.gen
	switch {
	case (h.kind == hitKey || h.kind == hitPush) && h.hold > 0:
		w.timer = time.AfterFunc(time.Duration(h.hold)*time.Millisecond, func() { w.longPress(gen) })
	case h.kind == hitRing && w.F.Knobs[h.i].Repeat:
		w.timer = time.AfterFunc(repeatDelay, func() { w.repeat(gen) })
	case h.kind == hitScreen:
		w.at = image.Pt(x-w.scr.Min.X, y-w.scr.Min.Y)
		if _, ok := in.(bus.Holder); ok {
			w.timer = time.AfterFunc(bus.TouchHoldTime, func() { w.touchHold(gen) })
		}
	}
	w.mu.Unlock()
	switch h.kind {
	case hitScreen:
		in.Touch(x-w.scr.Min.X, y-w.scr.Min.Y)
	case hitKey, hitPush:
		if h.hold == 0 {
			in.Key(h.name, false)
		}
	case hitRing:
		in.Knob(h.name, h.n)
	}
}

// longPress fires the long press of the key still held down.
func (w *Panel) longPress(gen int) {
	w.mu.Lock()
	if gen != w.gen || w.act.kind == hitNone {
		w.mu.Unlock()
		return
	}
	w.held = true
	name := w.act.name
	w.mu.Unlock()
	if in := w.input(); in != nil {
		in.Key(name, true)
	}
}

// touchHold fires the touch and hold of a finger still down on the screen
// where it went down.
func (w *Panel) touchHold(gen int) {
	w.mu.Lock()
	if gen != w.gen || w.act.kind != hitScreen {
		w.mu.Unlock()
		return
	}
	w.held = true
	at := w.at
	w.mu.Unlock()
	if h, ok := w.input().(bus.Holder); ok {
		h.TouchHold(at.X, at.Y)
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// TouchHold implements bus.Holder by passing it on.
func (w *Panel) TouchHold(x, y int) {
	if h, ok := w.input().(bus.Holder); ok {
		h.TouchHold(x, y)
	}
}

// repeat turns the ring still held down again, until it is let go.
func (w *Panel) repeat(gen int) {
	w.mu.Lock()
	if gen != w.gen || w.act.kind != hitRing {
		w.mu.Unlock()
		return
	}
	h := w.act
	w.timer = time.AfterFunc(repeatEvery, func() { w.repeat(gen) })
	w.mu.Unlock()
	if in := w.input(); in != nil {
		in.Knob(h.name, h.n)
	}
}

func (w *Panel) stopLocked() {
	if w.timer != nil {
		w.timer.Stop()
		w.timer = nil
	}
}

// Drag implements bus.Input: drags that began on the screen go to the
// panel (panning the map, scrolling a list).
func (w *Panel) Drag(x, y, dx, dy int) {
	w.mu.Lock()
	onScreen := w.act.kind == hitScreen
	p := image.Pt(x-w.scr.Min.X, y-w.scr.Min.Y)
	if onScreen && (abs(p.X-w.at.X) > holdSlop || abs(p.Y-w.at.Y) > holdSlop) {
		w.stopLocked() // a drag, not a touch and hold
	}
	w.mu.Unlock()
	if in := w.input(); in != nil && onScreen {
		in.Drag(x-w.scr.Min.X, y-w.scr.Min.Y, dx, dy)
	}
}

// Release is called when the finger or button comes up: a key with a long
// press that was not held long enough is pressed now.
func (w *Panel) Release(x, y int) {
	w.mu.Lock()
	h, held := w.act, w.held
	w.stopLocked()
	w.act, w.held = hit{}, false
	w.gen++
	w.mu.Unlock()
	if (h.kind == hitKey || h.kind == hitPush) && h.hold > 0 && !held {
		if in := w.input(); in != nil {
			in.Key(h.name, false)
		}
	}
}

// Wheel turns the knob under the pointer at pixel (x, y): the ring under
// it, or the other ring with Shift. n is notches, positive away from you.
func (w *Panel) Wheel(x, y, n int, shift bool) {
	in := w.input()
	if in == nil || n == 0 {
		return
	}
	fx, fy := float64(x)/w.k, float64(y)/w.k
	for _, k := range w.F.Knobs {
		d := math.Hypot(fx-float64(k.C.X), fy-float64(k.C.Y))
		if d > float64(k.R) {
			continue
		}
		inner := k.Inner > 0 && d <= float64(k.Inner)
		if shift && k.Inner > 0 {
			inner = !inner
		}
		name := k.Outer
		if inner {
			name = k.InnerName
		}
		if name == "" {
			return
		}
		up := k.WheelUp
		if up == 0 {
			up = -1
		}
		in.Knob(name, n*up)
		return
	}
}

// KeyPress handles a keyboard key by the face's Keyboard map. It reports
// whether the key did something.
func (w *Panel) KeyPress(name string) bool {
	a, ok := w.F.Keyboard[name]
	in := w.input()
	if !ok || in == nil {
		return false
	}
	if a.Key != "" {
		in.Key(a.Key, a.Hold)
	}
	if a.Knob != "" {
		in.Knob(a.Knob, a.N)
	}
	return true
}

// Key implements bus.Input by passing it on (a key sent to the shown
// panel, such as from a mirror).
func (w *Panel) Key(name string, hold bool) {
	if in := w.input(); in != nil {
		in.Key(name, hold)
	}
}

// Knob implements bus.Input by passing it on.
func (w *Panel) Knob(name string, n int) {
	if in := w.input(); in != nil {
		in.Knob(name, n)
	}
}
