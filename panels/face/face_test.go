package face_test

import (
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/panels/face"
	"github.com/irai/fshub/panels/garmin/g1000"
	"github.com/irai/fshub/panels/garmin/g5"
	"github.com/irai/fshub/panels/garmin/gdu1210"
	"github.com/irai/fshub/panels/garmin/gi275"
	"github.com/irai/fshub/panels/garmin/gnc355"
	"github.com/irai/fshub/panels/garmin/gns530"
	"github.com/irai/fshub/panels/garmin/gtn625"
	"github.com/irai/fshub/panels/garmin/gtn635"
)

// fake is a panel with a plain screen that records its input.
type fake struct {
	w, h int
	mu   sync.Mutex
	got  []string
}

func (f *fake) Descriptor() bus.Descriptor                { return bus.Descriptor{} }
func (f *fake) Run(ctx context.Context, _ bus.Port) error { return nil }
func (f *fake) Draw() image.Image                         { return f.DrawScaled(1) }
func (f *fake) DrawScaled(s int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, f.w*s, f.h*s))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = 0x20, 0x80, 0x20, 0xff
	}
	return img
}
func (f *fake) log(s string) {
	f.mu.Lock()
	f.got = append(f.got, s)
	f.mu.Unlock()
}
func (f *fake) Key(name string, hold bool) { f.log(fmt.Sprintf("key %s %v", name, hold)) }
func (f *fake) Knob(name string, n int)    { f.log(fmt.Sprintf("knob %s %d", name, n)) }
func (f *fake) Touch(x, y int)             { f.log(fmt.Sprintf("touch %d %d", x, y)) }
func (f *fake) Drag(x, y, dx, dy int)      { f.log(fmt.Sprintf("drag %d %d %d %d", x, y, dx, dy)) }
func (f *fake) take() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	g := f.got
	f.got = nil
	return g
}

// faces are the registered faces with their panels' screen sizes.
var faces = []struct {
	typ  string
	w, h int
}{
	{gtn625.Type, 600, 266}, {gtn635.Type, 600, 266}, {gnc355.Type, 600, 195},
	{gns530.Type, 320, 234}, {gdu1210.Type, 1280, 800}, {gi275.Type, 480, 480}, {gi275.TypePFD, 480, 480},
	{g1000.TypePFD, 1024, 768}, {g1000.TypeMFD, 1024, 768},
	{g5.Type, 240, 320}, {g5.TypeHSI, 240, 320},
}

// Every face is registered, and its parts are on the body and off the
// screen; the screen has the panel's own shape.
func TestFacesFit(t *testing.T) {
	for _, tc := range faces {
		f, ok := face.For(tc.typ)
		if !ok {
			t.Fatalf("%s: no face", tc.typ)
		}
		all := image.Rect(0, 0, f.W, f.H)
		if !f.Screen.In(all) {
			t.Errorf("%s: screen %v outside %v", tc.typ, f.Screen, all)
		}
		// the screen keeps the panel's aspect ratio within 1%
		a, b := float64(f.Screen.Dx())/float64(f.Screen.Dy()), float64(tc.w)/float64(tc.h)
		if a/b > 1.01 || b/a > 1.01 {
			t.Errorf("%s: screen %v is %.3f wide per high, the panel %.3f", tc.typ, f.Screen, a, b)
		}
		for _, k := range f.Keys {
			if !k.R.In(all) || k.R.Overlaps(f.Screen) {
				t.Errorf("%s: key %s at %v", tc.typ, k.Name, k.R)
			}
		}
		for _, k := range f.Knobs {
			r := image.Rect(k.C.X-k.R, k.C.Y-k.R, k.C.X+k.R, k.C.Y+k.R)
			if !r.In(all) || r.Overlaps(f.Screen) {
				t.Errorf("%s: knob %s at %v", tc.typ, k.Outer, r)
			}
		}
	}
	if face.Has("fshub.radio") {
		t.Error("the radio draws its own front; it has no face")
	}
}

// The GNS keys come from its layout.json: all of them, with their
// long press.
func TestGNSFaceFromLayout(t *testing.T) {
	f, _ := face.For(gns530.Type)
	names := map[string]bool{}
	for _, k := range f.Keys {
		names[k.Name] = true
		if k.HoldMs != 1000 {
			t.Errorf("key %s hold %d ms, want 1000", k.Name, k.HoldMs)
		}
	}
	for _, n := range []string{"COMFLIP", "VLOCFLIP", "RNGUP", "RNGDOWN", "DIRECT", "MENU", "CLR", "ENT", "CDI", "OBS", "MSG", "FPL", "VNAV", "PROC"} {
		if !names[n] {
			t.Errorf("no %s key", n)
		}
	}
	pushes := map[string]bool{}
	for _, k := range f.Knobs {
		pushes[k.PushName] = true
	}
	if !pushes["LEFTPUSH"] || !pushes["RIGHTPUSH"] {
		t.Errorf("knob pushes %v", pushes)
	}
}

// The screen keeps the unit's own pixel size inside the face, and the face
// grows around it: the bezel is outside the screen.
func TestScreenKeepsItsSize(t *testing.T) {
	for _, tc := range faces {
		f, _ := face.For(tc.typ)
		w := face.New(&fake{w: tc.w, h: tc.h}, f)
		size := f.PixelSize(image.Pt(tc.w, tc.h))
		if w.Size() != size || size.X <= tc.w || size.Y <= tc.h {
			t.Errorf("%s: face %v (Size %v) around a %dx%d screen", tc.typ, size, w.Size(), tc.w, tc.h)
		}
		for _, s := range []int{1, 2} {
			img := w.DrawScaled(s).(*image.RGBA)
			if b := img.Bounds(); b.Dx() != size.X*s || b.Dy() != size.Y*s {
				t.Fatalf("%s: %v at scale %d, want %v", tc.typ, b, s, size.Mul(s))
			}
			// exactly tc.w x tc.h screen pixels (times s) are the screen's
			n := 0
			green := color.RGBA{0x20, 0x80, 0x20, 0xff}
			for y := 0; y < img.Rect.Dy(); y++ {
				for x := 0; x < img.Rect.Dx(); x++ {
					if img.RGBAAt(x, y) == green {
						n++
					}
				}
			}
			if n != tc.w*tc.h*s*s {
				t.Errorf("%s: %d screen pixels at scale %d, want %d", tc.typ, n, s, tc.w*tc.h*s*s)
			}
		}
	}
}

// Input on the GTN 635 face becomes the panel's own calls. Points are in
// pixels: the face is scaled so its screen is 600 x 266.
func TestInput(t *testing.T) {
	p := &fake{w: 600, h: 266}
	f, _ := face.For(gtn635.Type)
	w := face.New(p, f)
	k := 600.0 / float64(f.Screen.Dx())
	px := func(fx, fy int) (int, int) { return int(float64(fx)*k + 0.5), int(float64(fy)*k + 0.5) }
	check := func(what string, want ...string) {
		t.Helper()
		got := p.take()
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("%s: got %q, want %q", what, got, want)
		}
	}
	// the screen's top-left pixel; touches and drags are screen pixels
	sx, sy := px(f.Screen.Min.X, f.Screen.Min.Y)
	w.Touch(sx+300, sy+133)
	w.Drag(sx+320, sy+133, 20, 0)
	w.Release(sx+320, sy+133)
	check("screen", "touch 300 133", "drag 320 133 20 0")
	// Direct-To has no long press: pressed at once
	w.Touch(px(925, 141))
	w.Release(px(925, 141))
	check("direct", "key DIRECT false")
	// HOME pressed and let go before 1 s
	w.Touch(px(925, 67))
	check("home down")
	w.Release(px(925, 67))
	check("home", "key HOME false")
	// knob rings: left half turns back, right half forward
	w.Touch(px(925-35, 310))
	w.Release(px(925-35, 310))
	w.Touch(px(925+18, 310))
	w.Release(px(925+18, 310))
	check("rings", "knob Large -1", "knob Small 1")
	// wheel: the ring under the pointer, Shift the other; towards you is +1
	x, y := px(925+18, 310)
	w.Wheel(x, y, -1, false)
	w.Wheel(x, y, -1, true)
	x, y = px(70+20, 72)
	w.Wheel(x, y, 1, false) // volume: away from you is louder
	check("wheel", "knob Small 1", "knob Large 1", "knob Volume 1")
	// keyboard
	if !w.KeyPress("Right") || w.KeyPress("Q") {
		t.Error("KeyPress result")
	}
	check("keys", "knob Small 1")
	// the bezel off the controls does nothing
	w.Touch(px(500, 380))
	w.Release(px(500, 380))
	check("bezel")
}

// A key held for its long-press time sends the long press, and nothing
// when let go.
func TestLongPress(t *testing.T) { synctest.Test(t, testLongPress) }

func testLongPress(t *testing.T) {
	p := &fake{w: 100, h: 50}
	f := face.Face{W: 300, H: 100, Screen: image.Rect(0, 0, 100, 50),
		Keys:  []face.Key{{R: image.Rect(200, 0, 260, 40), Name: "HOME", HoldMs: 40}},
		Knobs: []face.Knob{{C: image.Pt(250, 70), R: 20, Outer: "Big", Repeat: true}}}
	w := face.New(p, f)
	w.Touch(230, 20)
	time.Sleep(120 * time.Millisecond)
	w.Release(230, 20)
	if got := p.take(); fmt.Sprint(got) != "[key HOME true]" {
		t.Errorf("held: %q", got)
	}
	// a held ring click repeats after 350 ms
	w.Touch(240, 70)
	time.Sleep(560 * time.Millisecond)
	w.Release(240, 70)
	if got := p.take(); len(got) < 3 || got[0] != "knob Big -1" {
		t.Errorf("repeat: %q", got)
	}
}

// A pressed key is drawn darker. FACE_PNG=<dir> saves each face for a
// look.
// recycling is a fake that counts the frames handed back to it.
type recycling struct {
	fake
	back []image.Image
}

func (r *recycling) DrawScaled(s int) image.Image { return r.fake.DrawScaled(s) }
func (r *recycling) Draw() image.Image            { return r.DrawScaled(1) }
func (r *recycling) Recycle(img image.Image)      { r.back = append(r.back, img) }

// TestRecycle checks the face hands the panel's frame back once it has
// copied it, and draws into a frame handed back to it, with the bezel
// and screen drawn afresh.
func TestRecycle(t *testing.T) {
	f, _ := face.For(gi275.Type)
	p := &recycling{fake: fake{w: 480, h: 480}}
	w := face.New(p, f)
	first := w.DrawScaled(1).(*image.RGBA)
	want := append([]byte(nil), first.Pix...)
	if len(p.back) != 1 {
		t.Fatalf("panel frames handed back %d, want 1", len(p.back))
	}
	clear(first.Pix) // the caller is done with it
	w.Recycle(first)
	again := w.DrawScaled(1).(*image.RGBA)
	if again != first {
		t.Fatal("the frame handed back was not reused")
	}
	if string(again.Pix) != string(want) {
		t.Fatal("a reused frame differs from a new one")
	}
}

func TestDraw(t *testing.T) {
	dir := os.Getenv("FACE_PNG")
	for _, tc := range faces {
		f, _ := face.For(tc.typ)
		p := &fake{w: tc.w, h: tc.h}
		w := face.New(p, f)
		if dir != "" {
			out, _ := os.Create(filepath.Join(dir, tc.typ+".png"))
			png.Encode(out, w.Draw())
			out.Close()
		}
		if len(f.Keys) == 0 {
			continue
		}
		kf := float64(tc.w) / float64(f.Screen.Dx())
		pt := func(q image.Point) image.Point {
			return image.Pt(int(float64(q.X)*kf+0.5), int(float64(q.Y)*kf+0.5))
		}
		k := f.Keys[0]
		kc := pt(k.R.Min.Add(k.R.Max).Div(2))
		at := pt(image.Pt(k.R.Min.X+6, (k.R.Min.Y+k.R.Max.Y)/2)) // the key's left part, clear of its label
		before := w.DrawScaled(1).(*image.RGBA).RGBAAt(at.X, at.Y)
		w.Touch(kc.X, kc.Y)
		after := w.DrawScaled(1).(*image.RGBA).RGBAAt(at.X, at.Y)
		w.Release(kc.X, kc.Y)
		if int(after.R)+int(after.G)+int(after.B) >= int(before.R)+int(before.G)+int(before.B) {
			t.Errorf("%s: pressed key %s not darker (%v, then %v)", tc.typ, k.Name, before, after)
		}
	}
}
