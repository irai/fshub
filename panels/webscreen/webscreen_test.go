package webscreen

import (
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func serve(e *Encoder, img image.Image, scale int, v, inm string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, "/screen.png?v="+url.QueryEscape(v), nil)
	if inm != "" {
		r.Header.Set("If-None-Match", inm)
	}
	w := httptest.NewRecorder()
	e.Serve(w, r, img, scale)
	return w
}

// A frame is sent once; asking again with its ETag gets 204 until the
// screen changes.
func TestSendsOnlyChangedFrames(t *testing.T) {
	var e Encoder
	img := image.NewRGBA(image.Rect(0, 0, 40, 20))

	first := serve(&e, img, 1, "", "")
	etag := first.Header().Get("ETag")
	if first.Code != http.StatusOK || etag == "" || first.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("first frame: %d etag %q", first.Code, etag)
	}
	if _, err := png.Decode(first.Body); err != nil {
		t.Fatal("first frame is not a PNG:", err)
	}

	tests := []struct {
		name       string
		change     bool
		scale      int
		v, inm     string
		wantCode   int
		wantNewTag bool
	}{
		{name: "unchanged, v", scale: 1, v: etag, wantCode: http.StatusNoContent},
		{name: "unchanged, If-None-Match", scale: 1, inm: etag, wantCode: http.StatusNotModified},
		{name: "unchanged, no tag (new page)", scale: 1, wantCode: http.StatusOK},
		{name: "other scale is its own frame", scale: 2, v: etag, wantCode: http.StatusOK, wantNewTag: true},
		{name: "changed", change: true, scale: 1, v: etag, wantCode: http.StatusOK, wantNewTag: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.change {
				img.Set(3, 4, color.RGBA{0xff, 0, 0, 0xff})
			}
			w := serve(&e, img, tt.scale, tt.v, tt.inm)
			if w.Code != tt.wantCode {
				t.Fatalf("code %d, want %d", w.Code, tt.wantCode)
			}
			if got := w.Header().Get("ETag"); (got != etag) != tt.wantNewTag {
				t.Fatalf("etag %q (was %q), want new: %v", got, etag, tt.wantNewTag)
			}
			if w.Code != http.StatusOK && w.Body.Len() != 0 {
				t.Fatalf("%d reply has a body of %d bytes", w.Code, w.Body.Len())
			}
		})
	}
}

// A w parameter narrower than the drawn frame gets a frame exactly that
// wide; a wider or missing one gets the frame as drawn.
func TestWidth(t *testing.T) {
	var e Encoder
	img := image.NewRGBA(image.Rect(0, 0, 90, 30))
	for _, tt := range []struct {
		q            string
		wantW, wantH int
	}{
		{"", 90, 30},
		{"&w=61", 61, 20},
		{"&w=200", 90, 30},
		{"&w=x", 90, 30},
	} {
		r := httptest.NewRequest(http.MethodGet, "/screen.png?s=3"+tt.q, nil)
		w := httptest.NewRecorder()
		e.Serve(w, r, img, 3)
		m, err := png.Decode(w.Body)
		if err != nil {
			t.Fatalf("%q: %v", tt.q, err)
		}
		if b := m.Bounds(); b.Dx() != tt.wantW || b.Dy() != tt.wantH {
			t.Fatalf("%q: frame %v, want %dx%d", tt.q, b, tt.wantW, tt.wantH)
		}
	}
}

// Images without a flat pixel buffer still hash by content.
func TestOtherImageTypes(t *testing.T) {
	var e Encoder
	img := image.NewGray(image.Rect(0, 0, 8, 8))
	etag := serve(&e, img, 1, "", "").Header().Get("ETag")
	if w := serve(&e, img, 1, etag, ""); w.Code != http.StatusNoContent {
		t.Fatalf("unchanged gray image: %d", w.Code)
	}
	img.SetGray(1, 1, color.Gray{0x80})
	if w := serve(&e, img, 1, etag, ""); w.Code != http.StatusOK {
		t.Fatalf("changed gray image: %d", w.Code)
	}
}
