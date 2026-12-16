package display

import (
	"bytes"
	"image"
	"math/rand/v2"
	"testing"

	xdraw "golang.org/x/image/draw"
)

// pattern is a test picture with sharp edges and fine lines, the hard
// case for a scaler: text and instrument markings.
func pattern(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	rnd := rand.New(rand.NewPCG(3, 4))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			o := img.PixOffset(x, y)
			v := uint8(0)
			if (x/3+y/5)%2 == 0 {
				v = 0xff
			}
			img.Pix[o], img.Pix[o+1], img.Pix[o+2], img.Pix[o+3] = v, uint8(rnd.IntN(256)), uint8(x*y), 0xff
		}
	}
	return img
}

// TestScaleMatchesBiLinear shrinks and stretches by the ratios a window
// gives (a 2x frame into windows of several sizes; a 1x frame into a
// slightly bigger one): within two levels of x/image/draw's BiLinear.
func TestScaleMatchesBiLinear(t *testing.T) {
	for _, tc := range []struct{ sw, sh, dw, dh int }{
		{400, 250, 300, 188}, {400, 250, 201, 126}, {400, 250, 399, 249}, {200, 125, 260, 162}, {97, 61, 50, 33},
	} {
		src := pattern(tc.sw, tc.sh)
		got := image.NewRGBA(image.Rect(0, 0, tc.dw+20, tc.dh+10))
		want := image.NewRGBA(got.Rect)
		r := image.Rect(10, 5, 10+tc.dw, 5+tc.dh)
		Blit(got, src, r)
		Blit(want, src, image.Rectangle{}) // just the black
		xdraw.BiLinear.Scale(want, r, src, src.Rect, xdraw.Src, nil)
		worst := 0
		for i := range got.Pix {
			worst = max(worst, int(got.Pix[i])-int(want.Pix[i]), int(want.Pix[i])-int(got.Pix[i]))
		}
		if worst > 2 {
			t.Errorf("%dx%d to %dx%d: a channel is %d from BiLinear's", tc.sw, tc.sh, tc.dw, tc.dh, worst)
		}
	}
}

// TestBlitCopy copies a frame the window's size, with black bars beside.
func TestBlitCopy(t *testing.T) {
	src := pattern(60, 40)
	dst := image.NewRGBA(image.Rect(0, 0, 80, 40))
	for i := range dst.Pix {
		dst.Pix[i] = 0x55
	}
	Blit(dst, src, image.Rect(10, 0, 70, 40))
	if got, want := dst.RGBAAt(12, 7), src.RGBAAt(2, 7); got != want {
		t.Errorf("copied pixel %v, want %v", got, want)
	}
	for _, x := range []int{0, 9, 70, 79} {
		if got := dst.RGBAAt(x, 20); got.R|got.G|got.B != 0 || got.A != 0xff {
			t.Errorf("bar at x %d: %v", x, got)
		}
	}
}

// BenchmarkBlit scales a 1280 x 800 display drawn at 2x into a 1920 x
// 1200 window, as a full-screen window shows it.
func BenchmarkBlit(b *testing.B) {
	src := pattern(2560, 1600)
	dst := image.NewRGBA(image.Rect(0, 0, 1920, 1200))
	fit := Fit(2560, 1600, 1920, 1200)
	for b.Loop() {
		Blit(dst, src, fit)
	}
}

// TestScaleFastSame checks the fast path against mixing all rows and then
// all columns, pixel for pixel, for shrinks and stretches it takes and a
// source moved off the image's corner.
func TestScaleFastSame(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 2))
	for _, c := range [][4]int{{2560, 1600, 1920, 1200}, {1200, 532, 1000, 470}, {600, 266, 599, 265}, {100, 80, 140, 100}, {37, 23, 20, 12}} {
		src := image.NewRGBA(image.Rect(3, 5, 3+c[0], 5+c[1]))
		for i := range src.Pix {
			src.Pix[i] = uint8(rng.IntN(256))
		}
		for i := 3; i < len(src.Pix); i += 4 {
			src.Pix[i] = 0xff
		}
		dr := image.Rect(7, 2, 7+c[2], 2+c[3])
		a, b := image.NewRGBA(image.Rect(0, 0, 8+c[2], 3+c[3])), image.NewRGBA(image.Rect(0, 0, 8+c[2], 3+c[3]))
		scale(a, dr, src, src.Rect)
		scaleAny(b, dr, src, src.Rect, tentsFor(c[2], c[0]), tentsFor(c[3], c[1]))
		if !bytes.Equal(a.Pix, b.Pix) {
			t.Errorf("%v: the fast path differs", c)
		}
	}
}
