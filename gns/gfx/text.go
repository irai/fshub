package gfx

import (
	"image"
	"image/color"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// Text sizes. The trainer uses a bold proportional typeface with large
// frequency digits and tiny stacked unit suffixes; we use the open Go Bold
// font (BSD licence) at similar pixel sizes, drawn without anti-aliasing so
// the screen keeps the trainer's pure 8-colour look.
const (
	Tiny   = -2 // stacked unit suffixes ("n/m", "°/M")
	Small  = -1 // field labels ("DIS", "COM")
	Normal = 1  // body text, one line = CharH
	Large  = 2  // frequencies and Default NAV values
)

// Line metrics of the Normal size (used for row spacing throughout).
const (
	CharW = 7  // average Normal advance, for rough column planning only
	CharH = 13 // Normal line height
)

type face struct {
	f      font.Face
	ascent int
	height int
}

var (
	facesOnce sync.Once
	faces     map[int]face
)

func loadFaces() {
	ft, err := opentype.Parse(gobold.TTF)
	if err != nil {
		panic("gfx: font: " + err.Error())
	}
	mk := func(px float64) face {
		f, err := opentype.NewFace(ft, &opentype.FaceOptions{Size: px, DPI: 72, Hinting: font.HintingFull})
		if err != nil {
			panic("gfx: font: " + err.Error())
		}
		m := f.Metrics()
		return face{f: f, ascent: m.Ascent.Ceil(), height: (m.Ascent + m.Descent).Ceil()}
	}
	faces = map[int]face{
		Tiny:   mk(8),
		Small:  mk(9),
		Normal: mk(12),
	}
	// Large: the biggest size that fits "136.975" in the 64 px COM window.
	for px := 17.0; px >= 12; px-- {
		f := mk(px)
		if font.MeasureString(f.f, "136.975").Ceil() <= 59 {
			faces[Large] = f
			break
		}
	}
	if _, ok := faces[Large]; !ok {
		faces[Large] = mk(12)
	}
}

func faceFor(size int) face {
	facesOnce.Do(loadFaces)
	if size >= Large {
		return faces[Large]
	}
	if f, ok := faces[size]; ok {
		return f
	}
	return faces[Normal]
}

// LineH is the height of one line of the given size.
func LineH(size int) int {
	if size == Normal || size == 0 {
		return CharH
	}
	return faceFor(size).height
}

// capHeight is the height of a capital letter at the given size.
func capHeight(size int) int {
	b, _, ok := faceFor(size).f.GlyphBounds('H')
	if !ok {
		return faceFor(size).ascent
	}
	return (-b.Min.Y).Ceil()
}

// TextW returns the pixel width of s at the given size.
func TextW(s string, size int) int {
	return font.MeasureString(faceFor(size).f, s).Ceil()
}

// Text draws s with its top-left corner at (x,y).
func (c *Canvas) Text(x, y int, s string, col color.Color, size int) {
	if s == "" {
		return
	}
	f := faceFor(size)
	w := TextW(s, size) + 2
	h := f.height + 2
	mask := image.NewAlpha(image.Rect(0, 0, w, h))
	d := font.Drawer{Dst: mask, Src: image.Opaque, Face: f.f, Dot: fixed.P(0, f.ascent)}
	d.DrawString(s)
	// Normal text is vertically centred in its CharH line.
	oy := 0
	if size == Normal || size == 0 {
		oy = (CharH - f.height) / 2
	}
	// crisp, no anti-aliasing; small sizes keep thinner strokes
	threshold := uint8(110)
	if size <= Small {
		threshold = 70
	}
	for ty := 0; ty < h; ty++ {
		for tx := 0; tx < w; tx++ {
			if mask.AlphaAt(tx, ty).A >= threshold {
				c.Set(x+tx, y+ty+oy, col)
			}
		}
	}
}

// TextInv draws s in black on a col background (cursor highlight).
func (c *Canvas) TextInv(x, y int, s string, col color.Color, size int) {
	c.TextOn(x, y, s, Black, col, size)
}

// TextOn draws s in fg on a bg box.
func (c *Canvas) TextOn(x, y int, s string, fg, bg color.Color, size int) {
	c.Fill(image.Rect(x-1, y, x+TextW(s, size)+1, y+LineH(size)), bg)
	c.Text(x, y, s, fg, size)
}

// TextR draws s right-aligned so it ends at x.
func (c *Canvas) TextR(x, y int, s string, col color.Color, size int) {
	c.Text(x-TextW(s, size), y, s, col, size)
}

// TextC draws s centred on x.
func (c *Canvas) TextC(x, y int, s string, col color.Color, size int) {
	c.Text(x-TextW(s, size)/2, y, s, col, size)
}

// ValueUnit draws a value followed by a two-letter stacked unit suffix, as
// the trainer shows "16.5ⁿₘ" or "233°ₘ". Returns the total width.
// align: 0 left at x, 1 centred on x, 2 right-aligned to x.
func (c *Canvas) ValueUnit(x, y int, value, top, bottom string, col color.Color, size, align int) int {
	uw := TextW(top, Tiny)
	if bw := TextW(bottom, Tiny); bw > uw {
		uw = bw
	}
	w := TextW(value, size) + 1 + uw
	switch align {
	case 1:
		x -= w / 2
	case 2:
		x -= w
	}
	c.Text(x, y, value, col, size)
	ux := x + TextW(value, size) + 1
	// two tiny lines stacked against the value's cap height
	f := faceFor(size)
	t := faceFor(Tiny)
	capTop := f.ascent - capHeight(size)
	c.Text(ux, y+capTop-(t.ascent-capHeight(Tiny)), top, col, Tiny)
	c.Text(ux, y+f.ascent-t.ascent+1, bottom, col, Tiny)
	return w
}
