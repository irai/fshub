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
// parameter (screen.png?s=2&v=<etag>). The reply is 204 when the screen is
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
)

// Encoder caches the last PNG frame per render scale. The zero value is
// ready to use. It is safe for concurrent use.
type Encoder struct {
	mu   sync.Mutex
	enc  png.Encoder
	last map[int]frame // render scale -> last frame sent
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
func (e *Encoder) Serve(w http.ResponseWriter, r *http.Request, img image.Image, scale int) {
	sum := maphash.Bytes(seed, pixels(img))
	e.mu.Lock()
	if e.last == nil {
		e.last = map[int]frame{}
		e.enc.CompressionLevel = png.BestSpeed
	}
	f := e.last[scale]
	if f.etag == "" || f.sum != sum {
		var buf bytes.Buffer
		if err := e.enc.Encode(&buf, img); err != nil {
			e.mu.Unlock()
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		f = frame{sum: sum, etag: `"` + strconv.Itoa(scale) + "-" + strconv.FormatUint(sum, 36) + `"`, png: buf.Bytes()}
		e.last[scale] = f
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

// ServeScript serves Script; panels mount it as screen.js next to
// screen.png.
func ServeScript(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	w.Write([]byte(Script))
}

// Script is the browser side (served by ServeScript). It defines
// fetchScreen(img, url, done): it asks for url with the last frame's ETag,
// shows a new frame in img only when one comes back, and calls done() when
// the request is over either way.
const Script = `
let screenVer = '';
function fetchScreen(img, url, done) {
  fetch(url + (url.includes('?') ? '&' : '?') + 'v=' + encodeURIComponent(screenVer), {cache: 'no-store'})
    .then(r => {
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
