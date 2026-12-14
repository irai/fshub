package app

import (
	"context"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/face"
	"github.com/irai/fshub/panels/webscreen"
)

// fakeType is the panel type of fakePanel, with a face registered below.
const fakeType = "test.facepage"

func init() {
	// a 100 x 60 face around an 80 x 40 screen at (10, 10), one key below
	// it and a knob to its right
	face.Register(fakeType, func() face.Face {
		return face.Face{W: 100, H: 60, Screen: image.Rect(10, 10, 90, 50),
			Keys:     []face.Key{{R: image.Rect(0, 50, 20, 60), Name: "K"}},
			Knobs:    []face.Knob{{C: image.Pt(95, 5), R: 5, Outer: "N"}},
			Keyboard: map[string]face.Action{"Enter": {Key: "ENT"}}}
	})
}

// fakePanel is an 80 x 40 screen that records its input and has sounds.
type fakePanel struct {
	mu  sync.Mutex
	got []string
}

func (f *fakePanel) Descriptor() bus.Descriptor { return bus.NewDescriptor(fakeType, bus.KindSoftware) }
func (f *fakePanel) Run(ctx context.Context, _ bus.Port) error {
	<-ctx.Done()
	return nil
}
func (f *fakePanel) Draw() image.Image { return image.NewRGBA(image.Rect(0, 0, 80, 40)) }
func (f *fakePanel) DrawScaled(s int) image.Image {
	return image.NewRGBA(image.Rect(0, 0, 80*s, 40*s))
}
func (f *fakePanel) add(format string, a ...any) {
	f.mu.Lock()
	f.got = append(f.got, fmt.Sprintf(format, a...))
	f.mu.Unlock()
}
func (f *fakePanel) Key(name string, hold bool) { f.add("key %s %v", name, hold) }
func (f *fakePanel) Knob(name string, n int)    { f.add("knob %s %d", name, n) }
func (f *fakePanel) Touch(x, y int)             { f.add("touch %d %d", x, y) }
func (f *fakePanel) Drag(x, y, dx, dy int)      { f.add("drag %d %d %d %d", x, y, dx, dy) }
func (f *fakePanel) Release(x, y int)           { f.add("release %d %d", x, y) }
func (f *fakePanel) Wheel(x, y, n int, sh bool) { f.add("wheel %d %d %d %v", x, y, n, sh) }
func (f *fakePanel) Sounds(int) (int, []webscreen.Sound) {
	return 1, []webscreen.Sound{{Seq: 1, Text: "Traffic"}}
}

// take returns the input recorded since the last call.
func (f *fakePanel) take() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	g := f.got
	f.got = nil
	return g
}

func postNoContent(t *testing.T, h http.Handler, path string) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, path, nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("POST %s: %d %s", path, rec.Code, rec.Body)
	}
}

func frameSize(t *testing.T, rec *httptest.ResponseRecorder) image.Point {
	t.Helper()
	img, err := png.Decode(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	return img.Bounds().Size()
}

// Every panel with a screen has the same browser page: the panel in its
// face, the same picture and input as its window, or the screen alone
// with "screen only".
func TestFacePage(t *testing.T) {
	a := newTestApp(t, bus.NewMemStore(), false)
	h := a.Handler()
	f := &fakePanel{}
	a.Instance.AddPanel("fake", f)
	base := "/panel/fake/"
	if rec := get(t, h, "/panel/fake"); rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != base {
		t.Fatalf("no trailing slash: %d %s", rec.Code, rec.Header().Get("Location"))
	}
	if page := get(t, h, base).Body.String(); !strings.Contains(page, "let W = 100, H = 60;") || !strings.Contains(page, "id=snd") {
		t.Fatalf("page with the face:\n%s", page)
	}
	for _, s := range []int{1, 2} {
		rec := get(t, h, fmt.Sprintf("%sscreen.png?s=%d", base, s))
		if got := rec.Header().Get(SizeHeader); got != "100x60" {
			t.Fatalf("size header %q", got)
		}
		if got := frameSize(t, rec); got != image.Pt(100*s, 60*s) {
			t.Fatalf("s=%d: frame %v", s, got)
		}
	}

	// the face's key, the screen inside it, a drag, the knob and the keyboard
	postNoContent(t, h, base+"down?x=5&y=55")
	postNoContent(t, h, base+"up?x=5&y=55")
	postNoContent(t, h, base+"down?x=20&y=20")
	postNoContent(t, h, base+"move?x=25&y=22")
	postNoContent(t, h, base+"up?x=25&y=22")
	postNoContent(t, h, base+"wheel?x=95&y=5&n=1")
	postNoContent(t, h, base+"key?name=Enter")
	want := []string{"key K false", "touch 10 10", "drag 15 12 5 2", "knob N -1", "key ENT false"}
	if got := f.take(); !slices.Equal(got, want) {
		t.Fatalf("through the face: %q, want %q", got, want)
	}

	// screen only: the panel's own pixels, with its own Release and Wheel
	a.SetControls(fakeType, false)
	rec := get(t, h, base+"screen.png?s=2")
	if got := rec.Header().Get(SizeHeader); got != "80x40" || frameSize(t, rec) != image.Pt(160, 80) {
		t.Fatalf("screen only: size %q", got)
	}
	postNoContent(t, h, base+"down?x=200&y=5") // outside: nothing starts
	postNoContent(t, h, base+"move?x=5&y=5")
	postNoContent(t, h, base+"down?x=5&y=5")
	postNoContent(t, h, base+"move?x=5&y=5") // not moved
	postNoContent(t, h, base+"up?x=5&y=5")
	postNoContent(t, h, base+"wheel?x=5&y=5&n=-2&shift=1")
	want = []string{"touch 5 5", "release 5 5", "wheel 5 5 -2 true"}
	if got := f.take(); !slices.Equal(got, want) {
		t.Fatalf("screen only: %q, want %q", got, want)
	}

	if rec := get(t, h, base+"sounds?after=0"); !strings.Contains(rec.Body.String(), `"text":"Traffic"`) {
		t.Fatalf("sounds: %s", rec.Body)
	}
	if rec := get(t, h, base+"down?x=1&y=1"); rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("input by GET: %d", rec.Code)
	}
	if rec := get(t, h, "/panel/nosuch/"); rec.Code != http.StatusNotFound {
		t.Fatalf("unknown panel: %d", rec.Code)
	}
}

// A real navigator: its browser page shows its face, and without it the
// unit's own screen at the asked render scale.
func TestFacePageGTN(t *testing.T) {
	a := newTestApp(t, bus.NewMemStore(), false)
	h := a.Handler()
	key, err := a.OpenPanel("garmin.gtn625")
	if err != nil {
		t.Fatal(err)
	}
	f, _ := face.For("garmin.gtn625")
	size := f.PixelSize(image.Pt(600, 266))
	page := get(t, h, "/panel/"+key+"/").Body.String()
	if !strings.Contains(page, fmt.Sprintf("let W = %d, H = %d;", size.X, size.Y)) || strings.Contains(page, "id=snd") {
		t.Fatalf("GTN page:\n%s", page)
	}
	if got := frameSize(t, get(t, h, "/panel/"+key+"/screen.png?s=1")); got != size {
		t.Fatalf("frame %v, want %v", got, size)
	}
	a.SetControls("garmin.gtn625", false)
	s := min(2, gfx.MaxScale)
	if got := frameSize(t, get(t, h, fmt.Sprintf("/panel/%s/screen.png?s=%d", key, s))); got != image.Pt(600*s, 266*s) {
		t.Fatalf("screen only: frame %v", got)
	}
}
