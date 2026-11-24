package gfx

import (
	"bytes"
	"sync"
	"testing"
)

// TestTextConcurrent: canvases drawn at the same time on different
// goroutines (two panels' screens served at once) come out exactly as when
// drawn alone. The font faces are shared and not safe for concurrent use,
// so text drawing must serialise their use.
func TestTextConcurrent(t *testing.T) {
	texts := []string{"119.90", "118.10", "YSBK GND", "STBY", "0123456789"}
	draw := func(s int) []byte {
		c := NewScaled(200, 60, s)
		for i, txt := range texts {
			c.Text(2, 2+i*10, txt, White, Value)
			c.Text(100, 2+i*10, txt, Green, Label)
			_ = TextW(txt, Body)
		}
		return c.Img.Pix
	}
	want := map[int][]byte{1: draw(1), 2: draw(2), 3: draw(3)}
	var wg sync.WaitGroup
	bad := make(chan int, 64)
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			s := 1 + g%3
			for i := 0; i < 40; i++ {
				if !bytes.Equal(draw(s), want[s]) {
					bad <- s
					return
				}
			}
		}(g)
	}
	wg.Wait()
	close(bad)
	for s := range bad {
		t.Fatalf("text drawn concurrently at scale %d differs from text drawn alone", s)
	}
}
