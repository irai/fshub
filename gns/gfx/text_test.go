package gfx

import (
	"image/color"
	"testing"

	"golang.org/x/image/font"
)

func TestFontMetrics(t *testing.T) {
	// the large size must fit any COM frequency in the 64 px left column, at
	// every rendering scale
	for _, f := range []string{"118.000", "136.975", "000.000"} {
		if w := TextW(f, Large); w > 58 {
			t.Fatalf("large %s is %d px wide, box allows 58", f, w)
		}
		for s := 2; s <= MaxScale; s++ {
			if w := font.MeasureString(faceAt(Large, s).f, f).Ceil(); w > 58*s {
				t.Fatalf("scale %d: %s is %d px wide, box allows %d", s, f, w, 58*s)
			}
		}
	}
	if !(TextW("ABC", Tiny) < TextW("ABC", Small) && TextW("ABC", Small) < TextW("ABC", Normal) && TextW("ABC", Normal) < TextW("ABC", Large)) {
		t.Fatal("sizes not increasing")
	}
	if LineH(Normal) != CharH {
		t.Fatalf("normal line %d", LineH(Normal))
	}
}

func TestTextIsCrisp(t *testing.T) {
	// text is drawn without anti-aliasing: only the text colour or the background
	c := New(80, 20)
	c.Text(2, 2, "YSBK 233°", Green, Normal)
	seen := false
	b := c.Img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			px := c.Img.RGBAAt(x, y)
			switch px {
			case color.RGBA(Green):
				seen = true
			case color.RGBA(Black):
			default:
				t.Fatalf("pixel %v at %d,%d is neither text nor background", px, x, y)
			}
		}
	}
	if !seen {
		t.Fatal("nothing drawn")
	}
}
