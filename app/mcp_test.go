package app

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/sim"
	"github.com/irai/fshub/panels/sim/simtest"
)

// fakeHooks connect the gateway to a fake simulator the test can look at.
type fakeHooks struct{ f *simtest.FakeSim }

func (h fakeHooks) Connect(context.Context) (bus.SimPanel, error) { return sim.New(h.f), nil }

// mcpTestApp is an instance on net; with f it connects to f and becomes
// the gateway.
func mcpTestApp(t *testing.T, net *bus.MemNet, name string, f *simtest.FakeSim) *App {
	t.Helper()
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	store := bus.NewMemStore()
	store.Set(keyTerrainDownload, "0")
	cfg := bus.Config{Transport: net.Endpoint(name), Store: store, App: "fshub test", Host: name, Timing: bus.FastTiming(), Logger: quiet}
	if f != nil {
		cfg.Sim = fakeHooks{f}
	}
	in, err := bus.New(cfg)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go in.Run(ctx)
	a := &App{Opts: Options{Version: "test", Host: name, Store: store, Logger: quiet, Env: navbus.EnvOptions{PlansDir: t.TempDir()}, TerrainCache: t.TempDir(), NavCache: "-"}, Instance: in}
	t.Cleanup(a.closeTerrain)
	a.syncPanels()
	go a.watchGateway(ctx)
	return a
}

// mcpCall posts one JSON-RPC request to /mcp and returns its result.
func mcpCall(t *testing.T, h http.Handler, method string, params any) map[string]any {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/mcp", bytes.NewReader(body)))
	if rec.Code != http.StatusOK {
		t.Fatalf("%s: %d %s", method, rec.Code, rec.Body)
	}
	var r struct {
		Result map[string]any
		Error  map[string]any
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &r); err != nil || r.Error != nil {
		t.Fatalf("%s: %v %v", method, err, r.Error)
	}
	return r.Result
}

// toolResult is a tool's text and images.
type toolResult struct {
	text   string
	images [][]byte
	isErr  bool
}

func callTool(t *testing.T, h http.Handler, name string, args map[string]any) toolResult {
	t.Helper()
	res := mcpCall(t, h, "tools/call", map[string]any{"name": name, "arguments": args})
	var out toolResult
	out.isErr = res["isError"] == true
	for _, c := range res["content"].([]any) {
		c := c.(map[string]any)
		switch c["type"] {
		case "text":
			out.text += c["text"].(string) + "\n"
		case "image":
			b, err := base64.StdEncoding.DecodeString(c["data"].(string))
			if err != nil {
				t.Fatal(err)
			}
			out.images = append(out.images, b)
		}
	}
	return out
}

func mustTool(t *testing.T, h http.Handler, name string, args map[string]any) toolResult {
	t.Helper()
	r := callTool(t, h, name, args)
	if r.isErr {
		t.Fatalf("%s %v: %s", name, args, r.text)
	}
	return r
}

// An agent on the gateway sees the hub, reads decoded labels, starts a
// GTN, looks at its screen, presses a key, and writes to the simulator
// through the sim panel from its own panel on the bus.
func TestMCPOnGateway(t *testing.T) {
	f := simtest.New()
	a := mcpTestApp(t, bus.NewMemNet(), "fs", f)
	waitFor(t, "the gateway", a.IsGateway)
	h := a.Handler()

	init := mcpCall(t, h, "initialize", map[string]any{"protocolVersion": "2025-06-18"})
	if init["serverInfo"].(map[string]any)["name"] != "fshub" {
		t.Fatalf("initialize: %v", init)
	}
	var names []string
	for _, tl := range mcpCall(t, h, "tools/list", nil)["tools"].([]any) {
		names = append(names, tl.(map[string]any)["name"].(string))
	}
	for _, want := range []string{"hub_status", "list_panels", "read_labels", "panel_screen", "panel_input", "sim_set", "move_aircraft"} {
		if !slices.Contains(names, want) {
			t.Errorf("no tool %s in %v", want, names)
		}
	}

	if s := mustTool(t, h, "hub_status", nil).text; !strings.Contains(s, `"gateway": "this instance"`) || !strings.Contains(s, `"garmin.gtn625"`) {
		t.Fatalf("hub_status:\n%s", s)
	}
	if s := mustTool(t, h, "list_panels", nil).text; !strings.Contains(s, `"SIM#1"`) {
		t.Fatalf("list_panels:\n%s", s)
	}
	var gps []struct {
		Label, Panel, Status string
		Value                map[string]any
	}
	r := mustTool(t, h, "read_labels", map[string]any{"labels": []string{"gps_position"}})
	if err := json.Unmarshal([]byte(r.text), &gps); err != nil || len(gps) == 0 {
		t.Fatalf("read_labels: %v\n%s", err, r.text)
	}
	if g := gps[0]; g.Label != "GPS_POSITION" || g.Status != "normal" || g.Value["Lat"] == nil {
		t.Fatalf("GPS_POSITION: %+v", g)
	}
	if r := callTool(t, h, "read_labels", map[string]any{"labels": []string{"NOSUCH"}}); !r.isErr {
		t.Fatal("unknown label is not an error")
	}

	if s := mustTool(t, h, "enable_panel", map[string]any{"type": "gtn625", "on": true}).text; !strings.Contains(s, "GTN#1") {
		t.Fatalf("enable_panel: %s", s)
	}
	scr := mustTool(t, h, "panel_screen", map[string]any{"panel": "GTN#1"})
	if len(scr.images) != 1 {
		t.Fatalf("panel_screen: %s", scr.text)
	}
	img, err := png.Decode(bytes.NewReader(scr.images[0]))
	if err != nil || img.Bounds().Dx() == 0 {
		t.Fatalf("screen PNG: %v", err)
	}
	in := mustTool(t, h, "panel_input", map[string]any{"panel": "gtn", "action": "touch", "x": 10, "y": 10, "screenshot": true})
	if !strings.Contains(in.text, "TOUCH sent to GTN#1") || len(in.images) != 1 {
		t.Fatalf("panel_input: %s, %d images", in.text, len(in.images))
	}
	if r := callTool(t, h, "panel_input", map[string]any{"panel": "GTN#1", "action": "knob"}); !r.isErr {
		t.Fatal("a knob turn without a name is not an error")
	}

	mustTool(t, h, "sim_set", map[string]any{"var": "PITOT_HEAT", "value": 1})
	waitFor(t, "the simulator write", func() bool {
		return slices.ContainsFunc(f.SetsCopy(), func(s string) bool { return strings.Contains(s, "PITOT_HEAT") })
	})
	if !slices.ContainsFunc(a.Instance.Directory().List(), func(p bus.PanelInfo) bool { return p.Local && p.Name() == "MCP#1" }) {
		t.Fatal("the agent panel is not on the bus")
	}
	if r := callTool(t, h, "sim_set", map[string]any{"var": "NOSUCH", "value": 1}); !r.isErr {
		t.Fatal("unknown variable is not an error")
	}
}

// Without a gateway an instance serves the hub itself; with one, another
// instance sends the agent to the gateway and never serves the tools.
func TestMCPGatewayOnly(t *testing.T) {
	net := bus.NewMemNet()
	b := mcpTestApp(t, net, "pi", nil)
	if s := mustTool(t, b.Handler(), "hub_status", nil).text; !strings.Contains(s, `"gateway": "none`) {
		t.Fatalf("hub_status with no gateway:\n%s", s)
	}
	g := mcpTestApp(t, net, "fs", simtest.New())
	waitFor(t, "the gateway", g.IsGateway)
	waitFor(t, "the follower sees the gateway", func() bool { return b.Instance.GatewayID() == g.Instance.ID() })
	rec := httptest.NewRecorder()
	b.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"ping"}`)))
	switch rec.Code {
	case http.StatusTemporaryRedirect:
		if !strings.HasSuffix(rec.Header().Get("Location"), fmt.Sprintf(":%d/mcp", peerWebPort)) {
			t.Fatalf("redirect to %q", rec.Header().Get("Location"))
		}
	case http.StatusServiceUnavailable: // the in-memory bus has no IP addresses
	default:
		t.Fatalf("follower answered %d: %s", rec.Code, rec.Body)
	}
}
