// Package webscreen serves a panel's screen to a browser as PNG frames,
// sending a frame only when the screen has changed.
//
// Panels draw their screen in Go, and the browser page polls for it a few
// times a second. Most of the time nothing on the screen moves, so the
// encoder hashes the drawn pixels and, when they match the frame the
// browser already shows, answers 204 No Content instead of encoding and
// sending the same PNG again. Hashing is far cheaper than PNG encoding.
//
// Protocol: the page sends the ETag of the frame it shows as the v query
// parameter (screen.png?s=2&w=1235&v=<etag>; w, the width it shows the
// screen at in device pixels, is optional). The reply is 204 when the screen is
// unchanged, else 200 with the PNG and its new ETag. A standard
// If-None-Match request header works too and gets 304.
package webscreen

import (
	"bytes"
	"hash/maphash"
	"image"
	"image/draw"
	"image/png"
	"net/http"
	"strconv"
	"sync"

	xdraw "golang.org/x/image/draw"
)

// Encoder caches the last PNG frame per render scale and width. The zero
// value is ready to use. It is safe for concurrent use.
type Encoder struct {
	mu   sync.Mutex
	enc  png.Encoder
	last map[[2]int]frame // (render scale, width) -> last frame sent
}

type frame struct {
	sum  uint64
	etag string
	png  []byte
}

// seed is per process, so an ETag from before a restart never matches and
// the browser gets a full frame.
var seed = maphash.MakeSeed()

// Serve writes img as the reply to a screen.png request. scale is the
// render scale the image was drawn at; frames at different scales are
// cached separately, so two browsers at different sizes don't evict each
// other.
//
// A w query parameter narrower than img asks for the frame at exactly that
// many pixels wide. Pages draw at the next whole render scale above the
// size they show and pass their device-pixel width: resampling here with a
// proper filter keeps thin text strokes even, where the browser's own
// bilinear shrink (by 0.5 to 1) drops and doubles pixels and makes text
// look grainy.
func (e *Encoder) Serve(w http.ResponseWriter, r *http.Request, img image.Image, scale int) {
	width, _ := strconv.Atoi(r.URL.Query().Get("w"))
	if width <= 0 || width >= img.Bounds().Dx() {
		width = 0
	}
	key := [2]int{scale, width}
	sum := maphash.Bytes(seed, pixels(img))
	e.mu.Lock()
	if e.last == nil {
		e.last = map[[2]int]frame{}
		e.enc.CompressionLevel = png.BestSpeed
	}
	f := e.last[key]
	if f.etag == "" || f.sum != sum {
		out := img
		if width > 0 {
			out = Resize(img, width)
		}
		var buf bytes.Buffer
		if err := e.enc.Encode(&buf, out); err != nil {
			e.mu.Unlock()
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		f = frame{sum: sum, etag: `"` + strconv.Itoa(scale) + "-" + strconv.Itoa(width) + "-" + strconv.FormatUint(sum, 36) + `"`, png: buf.Bytes()}
		e.last[key] = f
	}
	e.mu.Unlock()

	h := w.Header()
	h.Set("Cache-Control", "no-cache")
	h.Set("ETag", f.etag)
	switch {
	case r.URL.Query().Get("v") == f.etag:
		w.WriteHeader(http.StatusNoContent)
	case r.Header.Get("If-None-Match") == f.etag:
		w.WriteHeader(http.StatusNotModified)
	default:
		h.Set("Content-Type", "image/png")
		h.Set("Content-Length", strconv.Itoa(len(f.png)))
		w.Write(f.png)
	}
}

// pixels returns the image's pixel bytes, copying only for image types
// without a flat pixel buffer.
func pixels(img image.Image) []byte {
	switch m := img.(type) {
	case *image.RGBA:
		return m.Pix
	case *image.NRGBA:
		return m.Pix
	case *image.Paletted:
		return m.Pix // palettes are fixed per panel
	}
	b := img.Bounds()
	m := image.NewRGBA(b)
	draw.Draw(m, b, img, b.Min, draw.Src)
	return m.Pix
}

// Resize returns img scaled to width pixels wide, keeping its aspect
// ratio, with a Catmull-Rom filter (which widens to cover every source
// pixel when shrinking).
func Resize(img image.Image, width int) *image.RGBA {
	b := img.Bounds()
	h := max(1, (b.Dy()*width+b.Dx()/2)/b.Dx())
	out := image.NewRGBA(image.Rect(0, 0, width, h))
	xdraw.CatmullRom.Scale(out, out.Bounds(), img, b, xdraw.Src, nil)
	return out
}

// ServeScript serves Script; panels mount it as screen.js next to
// screen.png.
func ServeScript(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Write([]byte(Script))
}

// ViewHeader is a reply header saying which page a panel's address shows
// now ("true" for the screen alone, "false" for its page with the bezel).
// The app sets it; Script reloads the page when it changes, so an open
// browser follows the "screen only" setting without a click.
const ViewHeader = "X-Fshub-Screen-Only"

// Script is the browser side (served by ServeScript). It defines
// fetchScreen(img, url, done): it asks for url with the last frame's ETag,
// shows a new frame in img only when one comes back, and calls done() when
// the request is over either way. When the ViewHeader of the replies
// changes, it reloads the page.
const Script = `
let screenVer = '', screenView = null;
function fetchScreen(img, url, done) {
  fetch(url + (url.includes('?') ? '&' : '?') + 'v=' + encodeURIComponent(screenVer), {cache: 'no-store'})
    .then(r => {
      const view = r.headers.get('` + ViewHeader + `');
      if (view !== null) {
        if (screenView !== null && view !== screenView) { location.reload(); return; }
        screenView = view;
      }
      if (r.status !== 200) { done(); return; }
      const v = r.headers.get('ETag') || '';
      return r.blob().then(b => {
        const u = URL.createObjectURL(b), pre = new Image();
        pre.onload = () => {
          const old = img.src;
          img.src = u; screenVer = v;
          if (old.startsWith('blob:')) URL.revokeObjectURL(old);
          done();
        };
        pre.onerror = () => { URL.revokeObjectURL(u); done(); };
        pre.src = u;
      });
    })
    .catch(done);
}
`
