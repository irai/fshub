package gfx

import (
	"image/color"
	"testing"
)

func TestFontMetrics(t *testing.T) {
	// the large size must fit a COM frequency in the 64 px left column
	if w := TextW("136.975", Large); w > 59 {
		t.Fatalf("large COM frequency is %d px wide, box allows 59", w)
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
