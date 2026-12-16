package app

import (
	"encoding/json"
	"fmt"
	"html"
	"image"
	"net/http"
	"strconv"
	"strings"
	"sync"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/display"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/face"
	"github.com/irai/fshub/panels/webscreen"
)

// The browser page of a panel with a screen (/panel/<key>/) is one page for
// every panel type: the panel drawn in Go inside its face (panels/face), the
// same picture and the same input as its desktop window. With "screen only"
// on, or for a panel without a face, it is the panel's screen alone. A new
// panel type gets it with no code of its own, and the bezel is drawn in one
// place only.
//
// It is for a device that cannot run fshub (a tablet or a phone), and for
// opening a panel from another computer.

// maxWebScale caps the render scale a page may ask for: the page asks for
// its device-pixel size, and the encoder shrinks the frame to it.
const maxWebScale = 4

// SizeHeader is the reply header of screen.png with the size of what the
// page shows, "WxH" pixels at scale 1. The page follows it, so it adapts
// when "screen only" is turned on or off.
const SizeHeader = "X-Fshub-Size"

// webView is what one panel's browser page shows and the state of the
// pointer on it, shared by every browser showing the panel.
type webView struct {
	inner  bus.Panel
	native image.Point // the panel's own screen size

	mu   sync.Mutex
	face *face.Panel // made on first use; nil if the type has none
	down bool        // a finger or button is down
	last image.Point // where it was last, view pixels
}

// webViewOf returns the view of the panel running under key, made again
// when a new panel runs under it.
func (a *App) webViewOf(key string, p bus.Panel) *webView {
	if v, ok := a.webViews.Load(key); ok && v.(*webView).inner == p {
		return v.(*webView)
	}
	v := &webView{inner: p}
	if scr, ok := p.(bus.Screen); ok {
		b := scr.Draw().Bounds()
		v.native = image.Pt(b.Dx(), b.Dy())
	}
	a.webViews.Store(key, v)
	return v
}

// shown is what the page shows now and its size at scale 1: the panel in
// its face when it has one and controls are on, else the panel alone.
func (a *App) shown(v *webView) (bus.Panel, image.Point) {
	typ := v.inner.Descriptor().Type
	if !a.Controls(typ) {
		return v.inner, v.native
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.face == nil {
		f, ok := face.For(typ)
		if !ok {
			return v.inner, v.native
		}
		v.face = face.New(v.inner, f)
	}
	return v.face, v.face.Size()
}

// facePage serves the browser page of a panel with a screen and its
// endpoints, under /panel/<key>/: screen.png (the frame, at render scale s
// and device width w, see webscreen), down, move and up (the pointer, in
// view pixels at scale 1), wheel (n notches, shift), key (a keyboard key by
// its display.Keyboard name) and sounds (webscreen.Speaker).
func (a *App) facePage(w http.ResponseWriter, r *http.Request, key, sub string, port bus.Port, v *webView) {
	view, size := a.shown(v)
	q := r.URL.Query()
	num := func(name string) int { n, _ := strconv.Atoi(q.Get(name)); return n }
	if sub != "" && sub != "screen.png" && sub != "sounds" && r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	switch sub {
	case "":
		a.writeFacePage(w, key, port, v, size)
		return
	case "screen.png":
		s := max(1, min(maxWebScale, num("s")))
		var img image.Image
		if ss, ok := view.(display.ScaledScreen); ok && s > 1 {
			img = ss.DrawScaled(s)
		} else {
			img, s = view.(bus.Screen).Draw(), 1
		}
		w.Header().Set(SizeHeader, fmt.Sprintf("%dx%d", size.X, size.Y))
		enc, _ := a.screens.LoadOrStore(key, new(webscreen.Encoder))
		enc.(*webscreen.Encoder).Serve(w, r, img, s)
		if rc, ok := view.(gfx.Recycler); ok {
			rc.Recycle(img) // encoded
		}
		return
	case "sounds":
		sp, ok := v.inner.(webscreen.Speaker)
		if !ok {
			http.NotFound(w, r)
			return
		}
		seq, msgs := sp.Sounds(num("after"))
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "no-store")
		json.NewEncoder(w).Encode(struct {
			Seq  int               `json:"seq"`
			Msgs []webscreen.Sound `json:"msgs"`
		}{seq, msgs})
		return
	case "key":
		if kp, ok := view.(display.KeyPresser); ok {
			kp.KeyPress(q.Get("name"))
		}
	case "wheel":
		pt := image.Pt(num("x"), num("y"))
		if wh, ok := view.(display.Wheeler); ok && pt.In(image.Rectangle{Max: size}) {
			wh.Wheel(pt.X, pt.Y, num("n"), q.Get("shift") == "1")
		}
	case "down", "move", "up":
		v.pointer(view, sub, image.Pt(num("x"), num("y")), size)
	default:
		http.NotFound(w, r)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// pointer passes a pointer event on the way display.Run does for a window:
// a press is a Touch, a move while pressed a Drag, and letting go a
// Release. Points outside the view start nothing and drag nothing.
func (v *webView) pointer(view bus.Panel, ev string, pt image.Point, size image.Point) {
	in, ok := view.(bus.Input)
	if !ok {
		return
	}
	inside := pt.In(image.Rectangle{Max: size})
	v.mu.Lock()
	down, last := v.down, v.last
	switch {
	case ev == "down" && inside:
		v.down, v.last = true, pt
	case ev == "move" && down && inside && pt != last:
		v.last = pt
	case ev == "up" && down:
		v.down = false
	default:
		v.mu.Unlock()
		return
	}
	v.mu.Unlock()
	switch ev {
	case "down":
		in.Touch(pt.X, pt.Y)
	case "move":
		in.Drag(pt.X, pt.Y, pt.X-last.X, pt.Y-last.Y)
	case "up":
		if rl, ok := view.(display.Releaser); ok {
			rl.Release(last.X, last.Y)
		}
	}
}

// writeFacePage writes the page. A panel with sounds gets a sound switch.
func (a *App) writeFacePage(w http.ResponseWriter, key string, port bus.Port, v *webView, size image.Point) {
	sound := ""
	if _, ok := v.inner.(webscreen.Speaker); ok {
		sound = `<button id=snd>Sound off: tap to hear alerts</button>`
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	strings.NewReplacer(
		"{TITLE}", html.EscapeString(a.panelName(key, port)),
		"{W}", strconv.Itoa(size.X),
		"{H}", strconv.Itoa(size.Y),
		"{SOUND}", sound,
	).WriteString(w, facePageHTML)
}

// panelName is the name people see for a local panel (GTN625#1, see
// modelName), else its key.
func (a *App) panelName(key string, port bus.Port) string {
	for _, p := range a.Instance.Directory().List() {
		if p.Local && p.Addr == port.Addr() {
			return modelName(p)
		}
	}
	return key
}

// facePageHTML is the page. {W} x {H} is what it shows, in pixels at
// scale 1; replies to screen.png say when that changes (SizeHeader). The
// frame is drawn at the page's real device-pixel size, so text stays sharp
// on a large or dense display. Input goes to the server in order, one
// request at a time, and a run of moves is sent as the last one. The
// pointer hides after 2 s without moving, for touch displays. Browsers
// play sound only after a tap, so the sound switch starts off.
const facePageHTML = `<!doctype html><html><head><meta charset=utf-8>
<meta name=viewport content="width=device-width,initial-scale=1">
<title>{TITLE}</title>
<style>
html,body{margin:0;height:100%;background:#000;overflow:hidden}
body{display:flex;align-items:center;justify-content:center;touch-action:none;user-select:none;-webkit-user-select:none}
body.idle,body.idle img{cursor:none}
img{display:block;-webkit-user-drag:none}
#snd{position:fixed;left:8px;bottom:8px;font:13px system-ui,sans-serif;color:#aaa;background:#222;border:1px solid #444;border-radius:4px;padding:4px 8px}
#snd.on{color:#7cf}
</style></head><body>
<img id=s alt="{TITLE}">
{SOUND}
<script>
let W = {W}, H = {H};
const img = document.getElementById('s');
let scale = 1, deviceW = 0, ver = '', busy = false;

function fit() {
  const k = Math.min(innerWidth / W, innerHeight / H), d = devicePixelRatio || 1;
  img.style.width = (W * k) + 'px';
  img.style.height = (H * k) + 'px';
  scale = Math.max(1, Math.min(4, Math.ceil(k * d - 0.05)));
  deviceW = Math.round(W * k * d);
}

function refresh() {
  if (busy) return;
  busy = true;
  fetch('screen.png?s=' + scale + '&w=' + deviceW + '&v=' + encodeURIComponent(ver), {cache: 'no-store'})
    .then(r => {
      const sz = (r.headers.get('` + SizeHeader + `') || '').split('x').map(Number);
      if (sz.length === 2 && sz[0] > 0 && sz[1] > 0 && (sz[0] !== W || sz[1] !== H)) { W = sz[0]; H = sz[1]; fit(); }
      if (r.status !== 200) return;
      const v = r.headers.get('ETag') || '';
      return r.blob().then(b => new Promise(done => {
        const u = URL.createObjectURL(b), pre = new Image();
        pre.onload = () => {
          const old = img.src;
          img.src = u; ver = v;
          if (old.startsWith('blob:')) URL.revokeObjectURL(old);
          done();
        };
        pre.onerror = () => { URL.revokeObjectURL(u); done(); };
        pre.src = u;
      }));
    })
    .catch(() => {})
    .finally(() => { busy = false; });
}

const queue = [];
let sending = false;
function post(path) {
  const n = queue.length;
  if (path.startsWith('move?') && n && queue[n - 1].startsWith('move?')) queue[n - 1] = path;
  else queue.push(path);
  if (!sending) next();
}
function next() {
  const p = queue.shift();
  if (!p) { sending = false; refresh(); return; }
  sending = true;
  fetch(p, {method: 'POST'}).catch(() => {}).finally(next);
}

function at(e) {
  const r = img.getBoundingClientRect();
  return 'x=' + Math.floor((e.clientX - r.left) / r.width * W) + '&y=' + Math.floor((e.clientY - r.top) / r.height * H);
}
let down = false;
img.addEventListener('pointerdown', e => {
  e.preventDefault();
  if (e.button > 0) return;
  img.setPointerCapture(e.pointerId);
  down = true;
  post('down?' + at(e));
});
img.addEventListener('pointermove', e => { if (down) post('move?' + at(e)); });
const up = e => { if (!down) return; down = false; post('up?' + at(e)); };
img.addEventListener('pointerup', up);
img.addEventListener('pointercancel', up);
img.addEventListener('contextmenu', e => e.preventDefault());
// a mouse wheel notch is about 100; a trackpad sends many small steps
let wheel = 0;
img.addEventListener('wheel', e => {
  e.preventDefault();
  wheel += e.deltaMode === 0 ? e.deltaY : e.deltaY * 100;
  const n = Math.trunc(wheel / 80);
  if (!n) return;
  wheel -= n * 80;
  post('wheel?' + at(e) + '&n=' + (-n) + (e.shiftKey ? '&shift=1' : ''));
}, {passive: false});

const keys = {ArrowLeft: 'Left', ArrowRight: 'Right', ArrowUp: 'Up', ArrowDown: 'Down', Enter: 'Enter', Escape: 'Escape', Backspace: 'Backspace',
  PageUp: 'PageUp', PageDown: 'PageDown', '+': 'Plus', '=': 'Plus', '-': 'Minus', '_': 'Minus'};
addEventListener('keydown', e => {
  if (e.ctrlKey || e.metaKey || e.altKey) return;
  const k = keys[e.key] || (/^[a-z0-9]$/i.test(e.key) ? e.key.toUpperCase() : '');
  if (!k) return;
  e.preventDefault();
  post('key?name=' + k);
});

let idle;
function awake() {
  document.body.classList.remove('idle');
  clearTimeout(idle);
  idle = setTimeout(() => document.body.classList.add('idle'), 2000);
}
addEventListener('pointermove', awake);
awake();

const snd = document.getElementById('snd');
if (snd) {
  let audio = null, seq = -1;
  snd.addEventListener('click', () => {
    if (audio) { audio.close(); audio = null; snd.className = ''; snd.textContent = 'Sound off: tap to hear alerts'; return; }
    audio = new (window.AudioContext || window.webkitAudioContext)();
    snd.className = 'on'; snd.textContent = 'Sound on';
  });
  const tone = () => {
    if (!audio) return;
    const o = audio.createOscillator(), g = audio.createGain(), t = audio.currentTime;
    o.frequency.value = 1000; g.gain.setValueAtTime(0.25, t); g.gain.setValueAtTime(0, t + 0.6);
    o.connect(g).connect(audio.destination); o.start(t); o.stop(t + 0.7);
  };
  const say = text => {
    if (!audio || !window.speechSynthesis) return;
    const u = new SpeechSynthesisUtterance(text); u.rate = 1.05;
    speechSynthesis.speak(u);
  };
  setInterval(() => {
    fetch('sounds?after=' + Math.max(seq, 0)).then(r => r.json()).then(a => {
      // the first answer, and one after the panel restarted, only set where to start
      if (seq >= 0 && a.seq >= seq) for (const m of a.msgs || []) { if (m.tone) tone(); if (m.text) say(m.text); }
      seq = a.seq;
    }).catch(() => {});
  }, 500);
}

addEventListener('resize', () => { fit(); refresh(); });
fit();
refresh();
setInterval(refresh, 200);
</script></body></html>`
