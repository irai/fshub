package app

import (
	"bytes"
	"context"
	"fmt"
	"html"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/panels/webscreen"
)

// Screen mirroring: this host's screen shows a panel that runs on another
// host, and its touches and keys drive that panel. A second screen of one
// navigator (a repeater) is a mirror, not a second unit: it shows the same
// unit, so there is nothing to keep in step. The panel is named (GTN#1) and
// found again by name, so it follows the panel when it moves host.

// keyMirror is the store key of the panel this host's screen mirrors.
const keyMirror = "screen.mirror"

// peerWebPort is the web port mirrors use on other hosts: every instance
// serves on WebPort (a test changes it).
var peerWebPort = WebPort

// mirrorRate is how often a mirror asks for a new frame.
const mirrorRate = 150 * time.Millisecond

// addrScreen serves /addr/<address>/screen.png: the screen of the local
// panel at a bus address, for mirrors on other hosts.
func (a *App) addrScreen(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/addr/")
	n, sub, _ := strings.Cut(rest, "/")
	addr, err := strconv.Atoi(n)
	if err != nil || sub != "screen.png" {
		http.NotFound(w, r)
		return
	}
	for _, k := range a.Instance.LocalKeys() {
		p, port, ok := a.Instance.Panel(k)
		if !ok || int(port.Addr()) != addr {
			continue
		}
		scr, ok := p.(bus.Screen)
		if !ok {
			break
		}
		enc, _ := a.screens.LoadOrStore("addr:"+k, new(webscreen.Encoder))
		enc.(*webscreen.Encoder).Serve(w, r, scr.Draw(), 1)
		return
	}
	http.NotFound(w, r)
}

// Mirror is a panel on another host, as this host's screen sees it. It is
// not on the bus itself: input goes out through this instance's cockpit
// panel as KEY, KNOB, TOUCH and DRAG commands.
type Mirror struct {
	a    *App
	name string

	mu   sync.Mutex
	img  image.Image
	etag string
	err  string
}

// NewMirror starts mirroring the panel named name until ctx ends.
func (a *App) NewMirror(ctx context.Context, name string) *Mirror {
	m := &Mirror{a: a, name: name}
	go m.loop(ctx)
	return m
}

// Descriptor implements bus.Panel (the display needs a bus.Panel).
func (m *Mirror) Descriptor() bus.Descriptor {
	return bus.Descriptor{Type: "fshub.mirror", Short: m.name}
}

// Run implements bus.Panel; a mirror is never added to the bus.
func (m *Mirror) Run(ctx context.Context, _ bus.Port) error { <-ctx.Done(); return nil }

// target finds the mirrored panel and its host's web address.
func (m *Mirror) target() (bus.PanelInfo, string, bool) {
	in := m.a.Instance
	var pi bus.PanelInfo
	found := false
	for _, p := range in.Directory().List() {
		if p.Confirmed && p.Name() == m.name {
			pi, found = p, true
		}
	}
	if !found {
		return pi, "", false
	}
	if pi.Local {
		return pi, "127.0.0.1:" + strconv.Itoa(peerWebPort), true
	}
	for _, p := range in.Peers() {
		if p.ID == pi.Instance {
			if h, _, err := net.SplitHostPort(p.Addr); err == nil {
				return pi, net.JoinHostPort(h, strconv.Itoa(peerWebPort)), true
			}
		}
	}
	return pi, "", false
}

func (m *Mirror) loop(ctx context.Context) {
	client := &http.Client{Timeout: 2 * time.Second}
	tk := time.NewTicker(mirrorRate)
	defer tk.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tk.C:
		}
		pi, host, ok := m.target()
		if !ok {
			m.setErr(m.name + " is not on the bus")
			continue
		}
		m.mu.Lock()
		etag := m.etag
		m.mu.Unlock()
		u := fmt.Sprintf("http://%s/addr/%d/screen.png?v=%s", host, pi.Addr, url.QueryEscape(etag))
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		resp, err := client.Do(req)
		if err != nil {
			m.setErr("waiting for " + m.name)
			continue
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			if resp.StatusCode != http.StatusNoContent {
				m.setErr(m.name + ": " + resp.Status)
			}
			continue
		}
		img, err := png.Decode(bytes.NewReader(body))
		if err != nil {
			continue
		}
		m.mu.Lock()
		m.img, m.etag, m.err = img, resp.Header.Get("ETag"), ""
		m.mu.Unlock()
	}
}

func (m *Mirror) setErr(s string) {
	m.mu.Lock()
	m.err = s
	m.mu.Unlock()
}

// Draw implements bus.Screen: the last frame, or a dark screen while
// there is none.
func (m *Mirror) Draw() image.Image {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.img != nil {
		return m.img
	}
	blank := image.NewRGBA(image.Rect(0, 0, 320, 240))
	draw.Draw(blank, blank.Bounds(), &image.Uniform{color.RGBA{0x10, 0x10, 0x12, 0xff}}, image.Point{}, draw.Src)
	return blank
}

// send sends an input command to the mirrored panel.
func (m *Mirror) send(id labels.Cmd, rec []byte) {
	pi, _, ok := m.target()
	if !ok {
		return
	}
	_, port, ok := m.a.Instance.Panel(CockpitKey)
	if !ok {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		if _, err := port.Command(ctx, bus.To(pi.Addr), id, rec); err != nil {
			m.a.Opts.Logger.Warn("fshub: mirror input", "panel", m.name, "error", err)
		}
	}()
}

// Key implements bus.Input.
func (m *Mirror) Key(name string, hold bool) {
	m.send(labels.CmdKey, labels.TextCmd{Text: name, Flag: hold}.Append(nil))
}

// Knob implements bus.Input.
func (m *Mirror) Knob(name string, n int) {
	m.send(labels.CmdKnob, labels.PointerCmd{Name: name, N: int16(n)}.Append(nil))
}

// Touch implements bus.Input.
func (m *Mirror) Touch(x, y int) {
	m.send(labels.CmdTouch, labels.PointerCmd{X: int16(x), Y: int16(y)}.Append(nil))
}

// TouchHold implements bus.Holder. It is sent only to a panel that
// accepts it: to others a hold is the touch already sent.
func (m *Mirror) TouchHold(x, y int) {
	pi, _, ok := m.target()
	if !ok || pi.Desc == nil || !slices.Contains(pi.Desc.Accepts, labels.CmdTouchHold) {
		return
	}
	m.send(labels.CmdTouchHold, labels.PointerCmd{X: int16(x), Y: int16(y)}.Append(nil))
}

// Drag implements bus.Input.
func (m *Mirror) Drag(x, y, dx, dy int) {
	m.send(labels.CmdDrag, labels.PointerCmd{X: int16(x), Y: int16(y), DX: int16(dx), DY: int16(dy)}.Append(nil))
}

// mirrorSection lets this host's screen mirror a panel on another host.
// It shows only on a host with a screen of its own.
func (a *App) mirrorSection(w http.ResponseWriter) {
	if !a.hasScreen {
		return
	}
	cur, _ := a.Opts.Store.Get(keyMirror)
	fmt.Fprint(w, "<h2>This host's screen</h2><p class=muted>Show a panel that runs on another host, and drive it from this screen: a second display of the same unit.</p><table>")
	row := func(label, name string) {
		on := cur == name
		btn := fmt.Sprintf(`<form method=post action="/mirror?panel=%s" style="display:inline"><button>show here</button></form>`, url.QueryEscape(name))
		if on {
			btn = "<b>shown</b>"
		}
		fmt.Fprintf(w, "<tr><td>%s</td><td>%s</td></tr>", html.EscapeString(label), btn)
	}
	row("This host's own panel", "")
	for _, p := range a.Instance.Directory().List() {
		if p.Local || p.Desc == nil {
			continue
		}
		for _, c := range p.Desc.Caps {
			if strings.HasPrefix(c, "screen.") {
				row(modelName(p)+" on "+p.Host, p.Name())
				break
			}
		}
	}
	fmt.Fprint(w, "</table>")
}

// mirrorSetting serves POST /mirror?panel=<name> ("" for this host's own).
func (a *App) mirrorSetting(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	a.setMirror(r.FormValue("panel"))
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

// setMirror saves the mirror choice and starts or stops the mirror.
func (a *App) setMirror(name string) {
	a.Opts.Store.Set(keyMirror, name)
	a.mirrorMu.Lock()
	defer a.mirrorMu.Unlock()
	if a.mirrorStop != nil {
		a.mirrorStop()
		a.mirror, a.mirrorStop = nil, nil
	}
	if name == "" || a.runCtx == nil {
		return
	}
	ctx, cancel := context.WithCancel(a.runCtx)
	a.mirror, a.mirrorStop = a.NewMirror(ctx, name), cancel
}

// screenShown is what this host's screen shows: the mirror, else the local
// screen panel.
func (a *App) screenShown() bus.Panel {
	a.mirrorMu.Lock()
	m := a.mirror
	a.mirrorMu.Unlock()
	if m != nil {
		return m
	}
	p, _, _ := a.Instance.Panel(ScreenKey)
	return p
}
