package app

import (
	"html"
	"net/http"
	"strconv"
	"strings"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/display"
	"github.com/irai/fshub/panels/face"
	"github.com/irai/fshub/panels/webscreen"
)

// maxRenderScale caps the render scale a screen page may ask for, the
// same cap as the panels' own pages.
const maxRenderScale = 8

// screenPage serves /screen/<key>/...: the panel's screen alone, filling
// the window, with no bezel, keys or hints. It is for a window moved onto
// a small display that sits behind a hardware bezel (a RealSimGear unit,
// for example), where the hardware has the keys and knobs. Taps and drags
// on the screen go to the panel, as on the Pi's own screen (display.Run).
// It works for every panel that has a screen, so a new panel type gets it
// without code of its own.
func (a *App) screenPage(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/screen/")
	key, sub, slash := strings.Cut(rest, "/")
	panel, port, found := a.Instance.Panel(key)
	if !found {
		http.NotFound(w, r)
		return
	}
	scr, ok := panel.(bus.Screen)
	if !ok {
		http.NotFound(w, r)
		return
	}
	if typ := panel.Descriptor().Type; face.Has(typ) {
		// a panel's own page set to "screen only" takes its frames from
		// here, and reloads to its bezel page when the setting goes back
		w.Header().Set(webscreen.ViewHeader, strconv.FormatBool(!a.Controls(typ)))
	}
	if !slash {
		// relative URLs on the page need the trailing slash
		http.Redirect(w, r, "/screen/"+key+"/", http.StatusMovedPermanently)
		return
	}
	switch sub {
	case "":
		a.serveScreenOnly(w, key, panel, port, "")
	case "screen.png":
		s, _ := strconv.Atoi(r.URL.Query().Get("s"))
		s = max(1, min(maxRenderScale, s))
		img := scr.Draw()
		if ss, ok := panel.(display.ScaledScreen); ok && s > 1 {
			img = ss.DrawScaled(s)
		} else {
			s = 1
		}
		enc, _ := a.screens.LoadOrStore(key, new(webscreen.Encoder))
		enc.(*webscreen.Encoder).Serve(w, r, img, s)
	case "screen.js":
		webscreen.ServeScript(w, r)
	case "touch", "drag":
		if r.Method != http.MethodPost {
			http.Error(w, "POST only", http.StatusMethodNotAllowed)
			return
		}
		in, ok := panel.(bus.Input)
		if !ok {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		q := r.URL.Query()
		n := func(name string) int { v, _ := strconv.Atoi(q.Get(name)); return v }
		if sub == "touch" {
			in.Touch(n("x"), n("y"))
		} else {
			in.Drag(n("x"), n("y"), n("dx"), n("dy"))
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		http.NotFound(w, r)
	}
}

// serveScreenOnly writes the screen-only page for a panel. base is where
// its frames and taps go: "" (next to the page, under /screen/<key>/), or
// /screen/<key>/ when the page is the panel's own page set to "screen
// only". It reports false for a panel with no screen.
func (a *App) serveScreenOnly(w http.ResponseWriter, key string, panel bus.Panel, port bus.Port, base string) bool {
	scr, ok := panel.(bus.Screen)
	if !ok {
		return false
	}
	b := scr.Draw().Bounds()
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	strings.NewReplacer(
		"{TITLE}", html.EscapeString(a.panelName(key, port)),
		"{W}", strconv.Itoa(b.Dx()),
		"{H}", strconv.Itoa(b.Dy()),
		"{BASE}", base,
	).WriteString(w, screenOnlyHTML)
	return true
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

// screenOnlyHTML is the screen-only page. {W} x {H} is the panel's native
// screen size. The screen is drawn at the window's real device-pixel size
// (render scale s), so text stays sharp on a large display. A tap is a
// touch; a move of more than a few pixels is a drag, as on the GTN page.
// The pointer hides after 2 s without moving, for touch displays.
const screenOnlyHTML = `<!doctype html><html><head><meta charset=utf-8>
<meta name=viewport content="width=device-width,initial-scale=1">
<title>{TITLE}</title>
<style>
html,body{margin:0;height:100%;background:#000;overflow:hidden}
body{display:flex;align-items:center;justify-content:center;touch-action:none;user-select:none;-webkit-user-select:none}
body.idle,body.idle img{cursor:none}
img{display:block;image-rendering:auto;-webkit-user-drag:none}
</style></head><body>
<img id=s alt="{TITLE} screen">
<script src="{BASE}screen.js"></script>
<script>
const W = {W}, H = {H};
const img = document.getElementById('s');
let scale = 1, busy = false, deviceW = 0;

function fit() {
  const k = Math.min(innerWidth / W, innerHeight / H);
  img.style.width = (W * k) + 'px';
  img.style.height = (H * k) + 'px';
  scale = Math.max(1, Math.min(8, Math.ceil(k * (devicePixelRatio || 1) - 0.05)));
  deviceW = Math.round(W * k * (devicePixelRatio || 1));
  refresh();
}

function refresh() {
  if (busy) return;
  busy = true;
  fetchScreen(img, '{BASE}screen.png?s=' + scale + '&w=' + deviceW, () => { busy = false; });
}

const post = path => fetch('{BASE}' + path, {method: 'POST'}).then(refresh);

function pt(e) {
  const r = img.getBoundingClientRect();
  return [Math.round((e.clientX - r.left) / r.width * W), Math.round((e.clientY - r.top) / r.height * H)];
}
let down = null;
img.addEventListener('pointerdown', e => {
  e.preventDefault();
  img.setPointerCapture(e.pointerId);
  const [x, y] = pt(e);
  down = {x, y, lx: x, ly: y, dragging: false};
});
img.addEventListener('pointermove', e => {
  if (!down) return;
  const [x, y] = pt(e);
  if (!down.dragging && Math.hypot(x - down.x, y - down.y) > 6) down.dragging = true;
  if (down.dragging && (x !== down.lx || y !== down.ly)) {
    post('drag?x=' + down.lx + '&y=' + down.ly + '&dx=' + (x - down.lx) + '&dy=' + (y - down.ly));
    down.lx = x; down.ly = y;
  }
});
img.addEventListener('pointerup', () => {
  if (down && !down.dragging) post('touch?x=' + down.x + '&y=' + down.y);
  down = null;
});
img.addEventListener('pointercancel', () => { down = null; });
img.addEventListener('contextmenu', e => e.preventDefault());

let idle;
function awake() {
  document.body.classList.remove('idle');
  clearTimeout(idle);
  idle = setTimeout(() => document.body.classList.add('idle'), 2000);
}
addEventListener('pointermove', awake);
awake();

addEventListener('resize', fit);
fit();
setInterval(refresh, 200);
</script></body></html>`
