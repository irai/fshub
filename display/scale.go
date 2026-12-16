package display

import (
	"encoding/binary"
	"image"
	"math"
	"sync"
)

// The window's scaler. A panel drawn at 2x for a big window is shrunk to
// the window's size every frame that changes: x/image/draw's BiLinear
// filter took about 100 ms for 2560 x 1600 to 1920 x 1200, more than
// drawing the panel. This is the same filter (a tent, widened to the
// shrink so every source pixel counts), done in two passes, one along
// rows and one down columns, on whole pixels: the four channels of a
// pixel are mixed together, two at a time in one 32-bit word, with
// weights in 1/256ths. The result is within a level or two of
// x/image's.

// taps are the source pixels one destination pixel mixes along an axis:
// from first, one weight each, the weights summing to 256.
type taps struct {
	first int
	w     []uint32
}

// tent returns the taps for each of n destination pixels from m source
// pixels.
func tent(n, m int) []taps {
	sc := float64(m) / float64(n)
	s := math.Max(sc, 1) // the tent's half width, in source pixels
	out := make([]taps, n)
	fw := make([]float64, 0, 8)
	for i := range out {
		c := (float64(i) + 0.5) * sc // the centre, in source coordinates
		lo := max(0, int(math.Floor(c-s)))
		hi := min(m-1, int(math.Ceil(c+s)))
		fw = fw[:0]
		sum := 0.0
		for j := lo; j <= hi; j++ {
			w := math.Max(0, 1-math.Abs(float64(j)+0.5-c)/s)
			fw = append(fw, w)
			sum += w
		}
		// drop zero weights at the ends
		for len(fw) > 1 && fw[0] == 0 {
			fw, lo = fw[1:], lo+1
		}
		for len(fw) > 1 && fw[len(fw)-1] == 0 {
			fw = fw[:len(fw)-1]
		}
		t := taps{first: lo, w: make([]uint32, len(fw))}
		total, big := uint32(0), 0
		for k, w := range fw {
			t.w[k] = uint32(math.Round(w / sum * 256))
			total += t.w[k]
			if fw[k] > fw[big] {
				big = k
			}
		}
		t.w[big] += 256 - total // exactly 256
		out[i] = t
	}
	return out
}

// tents caches the taps for the last few sizes: a window shows one size
// frame after frame.
var tents struct {
	sync.Mutex
	k [4][2]int
	t [4][]taps
	n int
}

func tentsFor(n, m int) []taps {
	tents.Lock()
	defer tents.Unlock()
	for i, k := range tents.k {
		if k == [2]int{n, m} && tents.t[i] != nil {
			return tents.t[i]
		}
	}
	i := tents.n % len(tents.k)
	tents.n++
	tents.k[i], tents.t[i] = [2]int{n, m}, tent(n, m)
	return tents.t[i]
}

// four is how many taps the fast path mixes: a shrink to between half
// and the whole size, as a panel drawn at 2x for a window smaller than
// that, needs no more.
const four = 4

// taps4 pads each of ts to four taps, moved left where they would run off
// the m source pixels, or reports that some need more than four or there
// are fewer than four source pixels.
func taps4(ts []taps, m int) ([]int, [][four]uint32, bool) {
	if m < four {
		return nil, nil, false
	}
	first := make([]int, len(ts))
	w := make([][four]uint32, len(ts))
	for i, t := range ts {
		if len(t.w) > four {
			return nil, nil, false
		}
		f := min(t.first, m-four)
		for k, v := range t.w {
			w[i][t.first-f+k] = v
		}
		first[i] = f
	}
	return first, w, true
}

// scale draws src's sr scaled into dst's dr, replacing what is there.
// Each source row is mixed along once, into a ring of the last few rows,
// and each destination row mixed down from the ring while they are in the
// cache; the result is the same as mixing all the rows and then the
// columns.
func scale(dst *image.RGBA, dr image.Rectangle, src *image.RGBA, sr image.Rectangle) {
	dr = dr.Intersect(dst.Rect)
	sr = sr.Intersect(src.Rect)
	if dr.Empty() || sr.Empty() {
		return
	}
	dw, dh, sw, sh := dr.Dx(), dr.Dy(), sr.Dx(), sr.Dy()
	xt, yt := tentsFor(dw, sw), tentsFor(dh, sh)
	xf, xw, okx := taps4(xt, sw)
	yf, yw, oky := taps4(yt, sh)
	if !okx || !oky {
		scaleAny(dst, dr, src, sr, xt, yt)
		return
	}
	le := binary.LittleEndian
	// the ring: source row j along at slot j%four
	n := four * dw
	bp, _ := scratch.Get().(*[]uint32)
	if bp == nil || cap(*bp) < n {
		b := make([]uint32, n)
		bp = &b
	}
	ring := (*bp)[:n]
	defer scratch.Put(bp)
	var held [four]int
	for i := range held {
		held[i] = -1
	}
	along := func(j int) []uint32 {
		out := ring[(j%four)*dw:][:dw]
		if held[j%four] == j {
			return out
		}
		held[j%four] = j
		row := src.Pix[src.PixOffset(sr.Min.X, sr.Min.Y+j):]
		for x := range out {
			p := row[4*xf[x]:][:16]
			w := &xw[x]
			v0, v1, v2, v3 := le.Uint32(p), le.Uint32(p[4:]), le.Uint32(p[8:]), le.Uint32(p[12:])
			rb := (v0&0x00ff00ff)*w[0] + (v1&0x00ff00ff)*w[1] + (v2&0x00ff00ff)*w[2] + (v3&0x00ff00ff)*w[3] + 0x00800080
			ga := (v0>>8&0x00ff00ff)*w[0] + (v1>>8&0x00ff00ff)*w[1] + (v2>>8&0x00ff00ff)*w[2] + (v3>>8&0x00ff00ff)*w[3] + 0x00800080
			out[x] = (rb>>8)&0x00ff00ff | ga&0xff00ff00
		}
		return out
	}
	for y := range yt {
		f, w := yf[y], yw[y]
		r0, r1, r2, r3 := along(f), along(f+1), along(f+2), along(f+3)
		r1, r2, r3 = r1[:len(r0)], r2[:len(r0)], r3[:len(r0)]
		out := dst.Pix[dst.PixOffset(dr.Min.X, dr.Min.Y+y):][:4*dw]
		for x, v0 := range r0 {
			v1, v2, v3 := r1[x], r2[x], r3[x]
			rb := (v0&0x00ff00ff)*w[0] + (v1&0x00ff00ff)*w[1] + (v2&0x00ff00ff)*w[2] + (v3&0x00ff00ff)*w[3] + 0x00800080
			ga := (v0>>8&0x00ff00ff)*w[0] + (v1>>8&0x00ff00ff)*w[1] + (v2>>8&0x00ff00ff)*w[2] + (v3>>8&0x00ff00ff)*w[3] + 0x00800080
			le.PutUint32(out[4*x:], (rb>>8)&0x00ff00ff|ga&0xff00ff00)
		}
	}
}

var scratch sync.Pool // []uint32, the pass along rows

// scaleAny is scale for any shrink or stretch: all the rows mixed along,
// then the columns down.
func scaleAny(dst *image.RGBA, dr image.Rectangle, src *image.RGBA, sr image.Rectangle, xt, yt []taps) {
	dw, sh := dr.Dx(), sr.Dy()
	// along rows: every source row, at the destination's width
	n := dw * sh
	bp, _ := scratch.Get().(*[]uint32)
	if bp == nil || cap(*bp) < n {
		b := make([]uint32, n)
		bp = &b
	}
	tmp := (*bp)[:n]
	defer scratch.Put(bp)
	le := binary.LittleEndian
	for y := 0; y < sh; y++ {
		row := src.Pix[src.PixOffset(sr.Min.X, sr.Min.Y+y):]
		out := tmp[y*dw : (y+1)*dw]
		for x, t := range xt {
			var rb, ga uint32
			p := row[4*t.first:]
			for k, w := range t.w {
				v := le.Uint32(p[4*k:])
				rb += (v & 0x00ff00ff) * w
				ga += (v >> 8 & 0x00ff00ff) * w
			}
			rb, ga = rb+0x00800080, ga+0x00800080 // rounded
			out[x] = (rb>>8)&0x00ff00ff | ga&0xff00ff00
		}
	}
	// down columns, into dst
	// a row at a time: each tap's source row added across the whole row
	rbs, gas := make([]uint32, dw), make([]uint32, dw)
	for y, t := range yt {
		for x := range rbs {
			rbs[x], gas[x] = 0x00800080, 0x00800080 // rounded
		}
		for k, w := range t.w {
			in := tmp[(t.first+k)*dw:][:dw]
			rbs, gas := rbs[:len(in)], gas[:len(in)]
			for x, v := range in {
				rbs[x] += (v & 0x00ff00ff) * w
				gas[x] += (v >> 8 & 0x00ff00ff) * w
			}
		}
		out := dst.Pix[dst.PixOffset(dr.Min.X, dr.Min.Y+y):][:4*dw]
		for x := range rbs {
			le.PutUint32(out[4*x:], (rbs[x]>>8)&0x00ff00ff|gas[x]&0xff00ff00)
		}
	}
}

// clearOutside paints dst black, opaque, outside r: the bars beside a
// panel that does not fill the window. Inside r is drawn over.
func clearOutside(dst *image.RGBA, r image.Rectangle) {
	b := dst.Rect
	r = r.Intersect(b)
	if r.Empty() {
		fillBlack(dst, b)
		return
	}
	fillBlack(dst, image.Rectangle{Min: b.Min, Max: image.Pt(b.Max.X, r.Min.Y)})                      // above
	fillBlack(dst, image.Rectangle{Min: image.Pt(b.Min.X, r.Max.Y), Max: b.Max})                      // below
	fillBlack(dst, image.Rectangle{Min: image.Pt(b.Min.X, r.Min.Y), Max: image.Pt(r.Min.X, r.Max.Y)}) // left
	fillBlack(dst, image.Rectangle{Min: image.Pt(r.Max.X, r.Min.Y), Max: image.Pt(b.Max.X, r.Max.Y)}) // right
}

// fillBlack paints s of dst opaque black.
func fillBlack(dst *image.RGBA, s image.Rectangle) {
	s = s.Intersect(dst.Rect)
	for y := s.Min.Y; y < s.Max.Y; y++ {
		p := dst.Pix[dst.PixOffset(s.Min.X, y):dst.PixOffset(s.Max.X, y)]
		for i := 0; i < len(p); i += 4 {
			p[i], p[i+1], p[i+2], p[i+3] = 0, 0, 0, 0xff
		}
	}
}
