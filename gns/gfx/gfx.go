// Package gfx is a small raster canvas used to draw the unit's screen.
//
// Drawing uses logical coordinates (the unit's 320x234 pixel grid). A canvas
// can be created at an integer scale S, rendering every logical pixel as SxS
// physical pixels: shapes are drawn at the physical resolution and text uses
// the font at S times the size, so the screen stays sharp at any display size
// instead of being enlarged as blocks.
package gfx

import (
	"image"
	"image/color"
	"image/draw"
	"math"
)

// Palette. The trainer's display uses pure primaries (sampled from its
// screen, gns/checks/2026-11-22-look-and-feel.md): blue #0000FF panels,
// cyan #00FFFF labels and borders, green #00FF00 data, white, magenta
// #FF00FF for the active leg, yellow #FFFF00 for cautions.
var (
	Black   = color.RGBA{0, 0, 0, 255}
	White   = color.RGBA{255, 255, 255, 255}
	Grey    = color.RGBA{128, 128, 128, 255}
	Cyan    = color.RGBA{0, 255, 255, 255}
	Green   = color.RGBA{0, 255, 0, 255}
	Magenta = color.RGBA{255, 0, 255, 255}
	Yellow  = color.RGBA{255, 255, 0, 255}
	Blue    = color.RGBA{0, 0, 255, 255}
	Brown   = color.RGBA{160, 96, 32, 255}
	Red     = color.RGBA{255, 0, 0, 255}
	// DimCyan: unavailable menu items (trainer: greyed, not hidden)
	DimCyan = color.RGBA{48, 150, 190, 255}
)

// MaxScale bounds the rendering scale.
const MaxScale = 8

// Canvas is a drawing surface in logical pixels.
type Canvas struct {
	Img  *image.RGBA     // physical pixels (logical size x S)
	S    int             // physical pixels per logical pixel
	clip image.Rectangle // logical clip rectangle
}

// New returns a black canvas of w x h logical pixels at scale 1.
func New(w, h int) *Canvas { return NewScaled(w, h, 1) }

// NewScaled returns a black canvas of w x h logical pixels rendered at scale s.
func NewScaled(w, h, s int) *Canvas {
	if s < 1 {
		s = 1
	}
	if s > MaxScale {
		s = MaxScale
	}
	return blank(image.NewRGBA(image.Rect(0, 0, w*s, h*s)), w, h, s)
}

// blank makes img, of w x h logical pixels at scale s, a black canvas.
func blank(img *image.RGBA, w, h, s int) *Canvas {
	r := image.Rect(0, 0, w, h)
	c := &Canvas{Img: img, S: s, clip: r}
	c.Fill(r, Black)
	return c
}

// Wrap returns a canvas drawing on img, whose physical pixels are logical
// r at scale s (img.Rect is r scaled by s). It is not cleared: a layer to
// draw on and lay over another canvas later.
func Wrap(img *image.RGBA, r image.Rectangle, s int) *Canvas {
	return &Canvas{Img: img, S: max(s, 1), clip: r}
}

// Sub returns a canvas sharing the same pixels, clipped to logical r.
func (c *Canvas) Sub(r image.Rectangle) *Canvas {
	return &Canvas{Img: c.Img, S: c.S, clip: r.Intersect(c.clip)}
}

// Translate returns a canvas sharing the same pixels on which drawing at
// logical point p lands at p+d. Its clip is c's clip, in the new
// coordinates. The touchscreen navigator uses it to draw a page laid out
// for one screen into another's frame.
func (c *Canvas) Translate(d image.Point) *Canvas {
	img := *c.Img
	img.Rect = c.Img.Rect.Sub(d.Mul(c.S))
	return &Canvas{Img: &img, S: c.S, clip: c.clip.Sub(d)}
}

// Bounds is the logical clip rectangle.
func (c *Canvas) Bounds() image.Rectangle { return c.clip }

// W and H are the logical canvas size.
func (c *Canvas) W() int { return c.clip.Dx() }
func (c *Canvas) H() int { return c.clip.Dy() }

func (c *Canvas) phys(r image.Rectangle) image.Rectangle {
	return image.Rect(r.Min.X*c.S, r.Min.Y*c.S, r.Max.X*c.S, r.Max.Y*c.S)
}

// pclip is the physical clip rectangle.
func (c *Canvas) pclip() image.Rectangle { return c.phys(c.clip) }

// Fill paints logical rectangle r with col.
func (c *Canvas) Fill(r image.Rectangle, col color.Color) {
	c.fillPhys(c.phys(r).Intersect(c.pclip()), rgbaOf(col))
}

// FillRGBA is Fill for a colour already in RGBA. Loops that fill many
// cells a frame (terrain shading) use it: a color.Color argument is boxed
// on the heap at every call.
func (c *Canvas) FillRGBA(r image.Rectangle, s color.RGBA) {
	c.fillPhys(c.phys(r).Intersect(c.pclip()), s)
}

// rgbaOf is col as the bytes draw.Src writes for it.
func rgbaOf(col color.Color) color.RGBA {
	if s, ok := col.(color.RGBA); ok {
		return s
	}
	// as color.RGBAModel.Convert, without handing col on (it would escape
	// to the heap at every Fill)
	r, g, b, a := col.RGBA()
	return color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(b >> 8), uint8(a >> 8)}
}

// fillPhys paints physical rectangle pr with s, as draw.Draw with a
// uniform source and draw.Src does. It writes the pixels directly: lines
// and discs paint thousands of small squares a frame, and draw.Draw needs
// a new image.Uniform for each one.
func (c *Canvas) fillPhys(pr image.Rectangle, s color.RGBA) {
	pr = pr.Intersect(c.Img.Rect)
	if pr.Empty() {
		return
	}
	pix := c.Img.Pix
	w := pr.Dx() * 4
	o := c.Img.PixOffset(pr.Min.X, pr.Min.Y)
	row := pix[o : o+w : o+w]
	for i := 0; i < w; i += 4 {
		row[i], row[i+1], row[i+2], row[i+3] = s.R, s.G, s.B, s.A
	}
	for y := pr.Min.Y + 1; y < pr.Max.Y; y++ {
		o += c.Img.Stride
		copy(pix[o:o+w], row)
	}
}

// Shade blends col (with alpha) over logical rectangle r: used to dim what
// lies behind a window.
func (c *Canvas) Shade(r image.Rectangle, col color.Color) {
	pr := c.phys(r).Intersect(c.pclip())
	if pr.Empty() {
		return
	}
	draw.Draw(c.Img, pr, image.NewUniform(col), image.Point{}, draw.Over)
}

// Set paints one logical pixel.
func (c *Canvas) Set(x, y int, col color.Color) {
	c.Fill(image.Rect(x, y, x+1, y+1), col)
}

// dot paints a filled square of side w physical pixels centred on physical (px,py).
func (c *Canvas) dot(px, py, w int, s color.RGBA) {
	h := w / 2
	c.fillPhys(image.Rect(px-h, py-h, px-h+w, py-h+w).Intersect(c.pclip()), s)
}

// centre is the physical centre of logical pixel x.
func (c *Canvas) centre(x int) int { return x*c.S + c.S/2 }

// Rect draws a 1px rectangle outline.
func (c *Canvas) Rect(r image.Rectangle, col color.Color) {
	c.HLine(r.Min.X, r.Max.X-1, r.Min.Y, col)
	c.HLine(r.Min.X, r.Max.X-1, r.Max.Y-1, col)
	c.VLine(r.Min.X, r.Min.Y, r.Max.Y-1, col)
	c.VLine(r.Max.X-1, r.Min.Y, r.Max.Y-1, col)
}

// HLine draws a horizontal line from x0 to x1 inclusive.
func (c *Canvas) HLine(x0, x1, y int, col color.Color) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	c.Fill(image.Rect(x0, y, x1+1, y+1), col)
}

// VLine draws a vertical line from y0 to y1 inclusive.
func (c *Canvas) VLine(x, y0, y1 int, col color.Color) {
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	c.Fill(image.Rect(x, y0, x+1, y1+1), col)
}

// Line draws a 1 logical pixel line between logical pixel centres.
func (c *Canvas) Line(x0, y0, x1, y1 int, col color.Color) {
	c.pline(c.centre(x0), c.centre(y0), c.centre(x1), c.centre(y1), c.S, col)
}

// ThickLine draws a line w logical pixels wide.
func (c *Canvas) ThickLine(x0, y0, x1, y1, w int, col color.Color) {
	c.pline(c.centre(x0), c.centre(y0), c.centre(x1), c.centre(y1), w*c.S, col)
}

// pline draws a physical line by stamping w x w squares (Bresenham).
func (c *Canvas) pline(x0, y0, x1, y1, w int, col color.Color) {
	dx := Abs(x1 - x0)
	dy := -Abs(y1 - y0)
	sx, sy := 1, 1
	if x0 > x1 {
		sx = -1
	}
	if y0 > y1 {
		sy = -1
	}
	err := dx + dy
	s := rgbaOf(col)
	for n := 0; n < 40000; n++ {
		c.dot(x0, y0, w, s)
		if x0 == x1 && y0 == y1 {
			return
		}
		e2 := 2 * err
		if e2 >= dy {
			err += dy
			x0 += sx
		}
		if e2 <= dx {
			err += dx
			y0 += sy
		}
	}
}

// Circle draws a circle outline of logical radius r.
func (c *Canvas) Circle(cx, cy, r int, col color.Color) {
	pr := float64(r * c.S)
	pcx, pcy := float64(c.centre(cx)), float64(c.centre(cy))
	steps := int(math.Max(24, pr*6))
	px, py := int(pcx+pr), int(pcy)
	for i := 1; i <= steps; i++ {
		a := 2 * math.Pi * float64(i) / float64(steps)
		x := int(math.Round(pcx + pr*math.Cos(a)))
		y := int(math.Round(pcy + pr*math.Sin(a)))
		c.pline(px, py, x, y, c.S, col)
		px, py = x, y
	}
}

// Disc draws a filled circle of logical radius r.
func (c *Canvas) Disc(cx, cy, r int, col color.Color) {
	pr := float64(r*c.S) + float64(c.S)/2
	px, py := c.centre(cx), c.centre(cy)
	ir := int(math.Ceil(pr))
	s := rgbaOf(col)
	clip := c.pclip()
	// one span a row: the pixels with x² + y² <= pr²
	for y := -ir; y <= ir; y++ {
		xm := int(math.Sqrt(math.Max(pr*pr-float64(y*y), 0)))
		for xm >= 0 && float64(xm*xm+y*y) > pr*pr {
			xm--
		}
		for float64((xm+1)*(xm+1)+y*y) <= pr*pr {
			xm++
		}
		if xm < 0 {
			continue
		}
		c.fillPhys(image.Rect(px-xm, py+y, px+xm+1, py+y+1).Intersect(clip), s)
	}
}

// Abs returns the absolute value of x, for pixel arithmetic.
func Abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// Points maps each of ps to a pixel with project.
func Points[T any](ps []T, project func(T) image.Point) []image.Point {
	out := make([]image.Point, len(ps))
	for i, p := range ps {
		out[i] = project(p)
	}
	return out
}

// Outline walks the closed outline pts (already projected to pixels) and
// calls line for each segment that can be seen in r. Segments wholly off
// one side of r, or with an end so far away that drawing them would be
// wasteful, are skipped.
func Outline(pts []image.Point, r image.Rectangle, line func(a, b image.Point)) {
	if len(pts) == 0 {
		return
	}
	prev := pts[len(pts)-1]
	for _, cur := range pts {
		if segmentVisible(prev, cur, r) {
			line(prev, cur)
		}
		prev = cur
	}
}

func segmentVisible(a, b image.Point, r image.Rectangle) bool {
	const far = 5000
	if Abs(a.X) > far || Abs(a.Y) > far || Abs(b.X) > far || Abs(b.Y) > far {
		return false
	}
	return !(a.X < r.Min.X && b.X < r.Min.X || a.X >= r.Max.X && b.X >= r.Max.X ||
		a.Y < r.Min.Y && b.Y < r.Min.Y || a.Y >= r.Max.Y && b.Y >= r.Max.Y)
}
