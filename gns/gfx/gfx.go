// Package gfx is a tiny raster canvas used to draw the unit's screen.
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
	DkGrey  = color.RGBA{48, 48, 48, 255}
	Cyan    = color.RGBA{0, 255, 255, 255}
	Green   = color.RGBA{0, 255, 0, 255}
	Magenta = color.RGBA{255, 0, 255, 255}
	Yellow  = color.RGBA{255, 255, 0, 255}
	Blue    = color.RGBA{0, 0, 255, 255}
	Water   = color.RGBA{0, 0, 255, 255}
	Brown   = color.RGBA{160, 96, 32, 255}
	Red     = color.RGBA{255, 0, 0, 255}
)

// Canvas wraps an RGBA image.
type Canvas struct {
	Img *image.RGBA
}

// New returns a black canvas of w x h pixels.
func New(w, h int) *Canvas {
	c := &Canvas{Img: image.NewRGBA(image.Rect(0, 0, w, h))}
	c.Fill(c.Img.Bounds(), Black)
	return c
}

// W and H are the canvas size.
func (c *Canvas) W() int { return c.Img.Bounds().Dx() }
func (c *Canvas) H() int { return c.Img.Bounds().Dy() }

// Fill paints r with col.
func (c *Canvas) Fill(r image.Rectangle, col color.Color) {
	draw.Draw(c.Img, r, image.NewUniform(col), image.Point{}, draw.Src)
}

// Set paints one pixel.
func (c *Canvas) Set(x, y int, col color.Color) {
	if image.Pt(x, y).In(c.Img.Bounds()) {
		c.Img.Set(x, y, col)
	}
}

// Rect draws a 1px rectangle outline.
func (c *Canvas) Rect(r image.Rectangle, col color.Color) {
	c.HLine(r.Min.X, r.Max.X-1, r.Min.Y, col)
	c.HLine(r.Min.X, r.Max.X-1, r.Max.Y-1, col)
	c.VLine(r.Min.X, r.Min.Y, r.Max.Y-1, col)
	c.VLine(r.Max.X-1, r.Min.Y, r.Max.Y-1, col)
}

// HLine draws a horizontal line.
func (c *Canvas) HLine(x0, x1, y int, col color.Color) {
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	for x := x0; x <= x1; x++ {
		c.Set(x, y, col)
	}
}

// VLine draws a vertical line.
func (c *Canvas) VLine(x, y0, y1 int, col color.Color) {
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	for y := y0; y <= y1; y++ {
		c.Set(x, y, col)
	}
}

// Line draws a line (Bresenham), clipped to the canvas.
func (c *Canvas) Line(x0, y0, x1, y1 int, col color.Color) {
	dx := abs(x1 - x0)
	dy := -abs(y1 - y0)
	sx, sy := 1, 1
	if x0 > x1 {
		sx = -1
	}
	if y0 > y1 {
		sy = -1
	}
	err := dx + dy
	for n := 0; n < 4000; n++ {
		c.Set(x0, y0, col)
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

// ThickLine draws a line w pixels wide.
func (c *Canvas) ThickLine(x0, y0, x1, y1, w int, col color.Color) {
	for o := -(w / 2); o <= (w-1)/2; o++ {
		if abs(x1-x0) > abs(y1-y0) {
			c.Line(x0, y0+o, x1, y1+o, col)
		} else {
			c.Line(x0+o, y0, x1+o, y1, col)
		}
	}
}

// Circle draws a circle outline of radius r.
func (c *Canvas) Circle(cx, cy, r int, col color.Color) {
	steps := int(math.Max(16, float64(r)*7))
	px, py := cx+r, cy
	for i := 1; i <= steps; i++ {
		a := 2 * math.Pi * float64(i) / float64(steps)
		x := cx + int(math.Round(float64(r)*math.Cos(a)))
		y := cy + int(math.Round(float64(r)*math.Sin(a)))
		c.Line(px, py, x, y, col)
		px, py = x, y
	}
}

// Disc draws a filled circle.
func (c *Canvas) Disc(cx, cy, r int, col color.Color) {
	for y := -r; y <= r; y++ {
		for x := -r; x <= r; x++ {
			if x*x+y*y <= r*r {
				c.Set(cx+x, cy+y, col)
			}
		}
	}
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
