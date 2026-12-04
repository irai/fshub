package gfx

import (
	"image"
	"sync"
)

// Recycler is a screen that takes back the frames it drew. A caller that
// is done with a frame from Draw or DrawScaled (it has copied, hashed or
// encoded it) hands it back, and the screen draws a later frame into the
// same pixels instead of allocating new ones: a 1280 x 800 frame is 4 MB,
// drawn up to 15 times a second. A caller that keeps a frame simply does
// not hand it back.
type Recycler interface {
	Recycle(img image.Image)
}

// framePoolMax is how many spare frames a pool keeps: enough for a window
// and a browser page drawing at once, at two scales.
const framePoolMax = 4

// FramePool keeps spare frame buffers for a screen. The zero value is
// ready to use. It is safe for concurrent use.
type FramePool struct {
	mu   sync.Mutex
	free []*image.RGBA
}

// Get returns an image of rect r: a spare one of that size if there is
// one, else a new one. Its pixels are not cleared.
func (p *FramePool) Get(r image.Rectangle) *image.RGBA {
	p.mu.Lock()
	for i, img := range p.free {
		if img.Rect == r {
			p.free = append(p.free[:i], p.free[i+1:]...)
			p.mu.Unlock()
			return img
		}
	}
	p.mu.Unlock()
	return image.NewRGBA(r)
}

// Canvas returns a black canvas, as NewScaled, drawn into a spare frame
// when there is one of the size.
func (p *FramePool) Canvas(w, h, s int) *Canvas {
	s = max(1, min(MaxScale, s))
	return blank(p.Get(image.Rect(0, 0, w*s, h*s)), w, h, s)
}

// Put keeps img for a later Get. Only an *image.RGBA is kept, and only a
// few: the oldest spare is dropped when the pool is full.
func (p *FramePool) Put(img image.Image) {
	m, ok := img.(*image.RGBA)
	if !ok || m == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, f := range p.free {
		if f == m {
			return // handed back twice
		}
	}
	if len(p.free) >= framePoolMax {
		p.free = append(p.free[:0], p.free[1:]...)
	}
	p.free = append(p.free, m)
}
