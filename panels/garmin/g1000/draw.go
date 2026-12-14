package g1000

import (
	"image"
	"image/color"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/garmin/efis"
)

// Colours. The G1000 uses the usual glass cockpit code (PG 2.1, 4.1): cyan
// for selections the pilot makes (bugs, standby frequencies, the cursor),
// magenta for GPS guidance, green for active frequencies, VLOC and normal
// ranges, yellow for cautions, red for warnings, white for the rest.
var (
	barBg    = color.RGBA{0x00, 0x00, 0x00, 0xff} // the top bar and the softkey bar
	barLine  = color.RGBA{0x70, 0x76, 0x80, 0xff}
	winBg    = color.RGBA{0x06, 0x08, 0x0c, 0xf4}
	winRim   = color.RGBA{0x8c, 0x92, 0x9c, 0xff}
	titleCol = color.RGBA{0xd0, 0xd4, 0xdc, 0xff}
	keyLit   = color.RGBA{0xb4, 0xb8, 0xc0, 0xff} // a lit softkey's background
	greyText = color.RGBA{0x68, 0x6c, 0x74, 0xff}
	mapBg    = color.RGBA{0x05, 0x08, 0x10, 0xff}
	eisBg    = color.RGBA{0x10, 0x12, 0x18, 0xff}
	tabBg    = color.RGBA{0x26, 0x2a, 0x32, 0xff}
)

// Fonts: the shared sizes.
const (
	fSmall = efis.Small
	fBody  = efis.Body
	fMid   = efis.Mid
	fBig   = efis.Big
)

// Screen areas, in screen pixels.
var (
	topBar  = image.Rect(0, 0, W, 56)
	keyBar  = image.Rect(0, H-26, W, H)
	pfdWin  = image.Rect(762, 452, 1020, 712) // PFD windows: lower right (PG 5.1)
	mfdArea = image.Rect(150, 56, W, H-26)    // the MFD page beside the EIS strip
	eisArea = image.Rect(0, 56, 150, H-26)
)

// box draws a window: a dark body, a light rim and the title on the top
// edge.
func box(c *gfx.Canvas, r image.Rectangle, title string) {
	c.FillRound(r, 4, winBg)
	c.RoundRect(r, 4, 1, winRim)
	if title != "" {
		w := gfx.TextW(title, fBody)
		x := r.Min.X + (r.Dx()-w)/2
		c.Fill(image.Rect(x-4, r.Min.Y-1, x+w+4, r.Min.Y+gfx.LineH(fBody)), winBg)
		c.Text(x, r.Min.Y+1, title, titleCol, fBody)
	}
}

// field draws text, or the cursor over it: black on cyan (the G1000's
// flashing cursor, drawn steady).
func field(c *gfx.Canvas, x, y int, s string, col color.Color, size int, cursor bool) int {
	w := gfx.TextW(s, size)
	if cursor {
		c.Fill(image.Rect(x-2, y, x+w+2, y+gfx.LineH(size)), efis.Cyan)
		c.Text(x, y, s, efis.Black, size)
		return w
	}
	c.Text(x, y, s, col, size)
	return w
}

// fieldR is field aligned right at x.
func fieldR(c *gfx.Canvas, x, y int, s string, col color.Color, size int, cursor bool) {
	field(c, x-gfx.TextW(s, size), y, s, col, size, cursor)
}

// drawSoftkeys draws the softkey labels along the bottom edge (PG 1.6): a
// lit option has a light background and dark text; a key with no
// function in fshub is grey.
func drawSoftkeys(c *gfx.Canvas, keys [12]softkey) {
	c.Fill(keyBar, barBg)
	w := float64(W) / 12
	for i, k := range keys {
		x0 := int(float64(i)*w) + 2
		x1 := int(float64(i+1)*w) - 2
		r := image.Rect(x0, keyBar.Min.Y+2, x1, keyBar.Max.Y-2)
		c.Rect(r, barLine)
		if k.label == "" {
			continue
		}
		col := color.Color(efis.White)
		switch {
		case k.on && !k.grey:
			c.Fill(r.Inset(1), keyLit)
			col = efis.Black
		case k.grey:
			col = greyText
		}
		c.TextC((x0+x1)/2, r.Min.Y+(r.Dy()-gfx.LineH(fSmall))/2, k.label, col, fSmall)
	}
}

// dimText is a placeholder value's colour.
var dimText = greyText
