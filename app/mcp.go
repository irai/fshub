package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"math"
	"net"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/irai/fshub/app/mcp"
	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/panels"
	"github.com/irai/fshub/panels/navbus"
	"github.com/irai/fshub/panels/simcalc"
)

// The MCP endpoint, /mcp on the web server: code agents (Claude Code, IDE
// agents) read the bus and drive panels and the simulator through it. See
// docs/mcp.md.
//
// The gateway serves it. Another instance redirects to the gateway's
// address, so an agent can be pointed at any instance; with no gateway on
// the bus, the instance serves it itself (the hub without a simulator).
//
// The endpoint is a panel on the bus (MCP#n, role "agent"), added the first
// time a tool needs the bus, so the cockpit shows that an agent is
// connected and every command it sends comes from its own address. Like
// the instructor panel it is not a unit of any system: it writes to the
// simulator through the sim panel's commands, which the gate lets through.

// MCPType is the agent panel's type name.
const MCPType = "fshub.mcp"

// mcpKey is the agent panel's key on this instance.
const mcpKey = "mcp"

// mcpWait is how long read_labels waits for a label nobody sent yet.
const mcpWait = 1500 * time.Millisecond

// mcpPanel is the endpoint's panel on the bus.
type mcpPanel struct {
	ready chan struct{}
	once  sync.Once
	mu    sync.Mutex
	port  bus.Port
}

// Descriptor implements bus.Panel.
func (p *mcpPanel) Descriptor() bus.Descriptor {
	d := bus.NewDescriptor(MCPType, bus.KindSoftware)
	d.Impl = "fshub MCP endpoint for code agents"
	d.Roles = []string{"agent"}
	return d
}

// Run implements bus.Panel.
func (p *mcpPanel) Run(ctx context.Context, port bus.Port) error {
	p.mu.Lock()
	p.port = port
	p.mu.Unlock()
	p.once.Do(func() { close(p.ready) })
	<-ctx.Done()
	return nil
}

// mcpState is the app's MCP server and its panel.
type mcpState struct {
	once  sync.Once
	srv   *mcp.Server
	mu    sync.Mutex
	panel *mcpPanel
}

// serveMCP serves /mcp: the MCP server on the gateway, a redirect to the
// gateway elsewhere.
func (a *App) serveMCP(w http.ResponseWriter, r *http.Request) {
	if gw := a.Instance.GatewayID(); gw != 0 && gw != a.Instance.ID() {
		if u := a.peerWeb(gw); u != "" {
			// 307 keeps the method and body
			http.Redirect(w, r, "http://"+u+"/mcp", http.StatusTemporaryRedirect)
			return
		}
		http.Error(w, "mcp: the gateway's address is not known yet; try again", http.StatusServiceUnavailable)
		return
	}
	a.mcp.once.Do(func() { a.mcp.srv = a.newMCPServer() })
	a.mcp.srv.ServeHTTP(w, r)
}

// peerWeb is the web address (host:port) of another instance, or "".
func (a *App) peerWeb(id uint64) string {
	for _, p := range a.Instance.Peers() {
		if p.ID == id {
			if h, _, err := net.SplitHostPort(p.Addr); err == nil {
				return net.JoinHostPort(h, strconv.Itoa(peerWebPort))
			}
		}
	}
	return ""
}

// mcpPort returns the agent panel's port, putting the panel on the bus the
// first time.
func (a *App) mcpPort(ctx context.Context) (bus.Port, error) {
	a.mcp.mu.Lock()
	p := a.mcp.panel
	if p == nil {
		p = &mcpPanel{ready: make(chan struct{})}
		a.mcp.panel = p
		a.Instance.AddPanel(mcpKey, p)
	}
	a.mcp.mu.Unlock()
	t := time.NewTimer(5 * time.Second)
	defer t.Stop()
	select {
	case <-p.ready:
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-t.C:
		return nil, errors.New("the agent panel has not joined the bus yet; try again")
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.port, nil
}

const mcpInstructions = `fshub connects home-cockpit panels to a flight simulator (MSFS or X-Plane) over a bus (fsbus).
The bus has panels (GTN#1, GNS#1, SIM#1...) on one or more instances; the gateway instance runs the sim panel, the only one that writes to the simulator.
Start with hub_status and list_panels. Read data with read_labels (decoded label records). Look at a panel's screen with panel_screen and press its keys, knobs and touch screen with panel_input.
With no simulator running, turn on the demo aircraft (demo_aircraft) to get a flying aircraft.
Change the simulator with sim_set, sys_set, sim_calc (MSFS with the fshub bridge only), move_aircraft, pause_sim and sim_failure. These act on the user's real simulator: tell the user what you are about to change.`

func (a *App) newMCPServer() *mcp.Server {
	s := &mcp.Server{Name: "fshub", Version: a.Opts.Version, Instructions: mcpInstructions}
	for _, t := range a.mcpTools() {
		s.Add(t)
	}
	return s
}

// schema helpers for tool inputs
type props = map[string]any

func object(p props, required ...string) map[string]any {
	o := map[string]any{"type": "object", "properties": p}
	if len(required) > 0 {
		o["required"] = required
	}
	return o
}

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
func num(desc string) map[string]any { return map[string]any{"type": "number", "description": desc} }
func boolean(desc string) map[string]any {
	return map[string]any{"type": "boolean", "description": desc}
}
func enum(desc string, vals ...string) map[string]any {
	return map[string]any{"type": "string", "description": desc, "enum": vals}
}
func strList(desc string) map[string]any {
	return map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": desc}
}

// args decodes a tool's arguments.
func args[T any](raw json.RawMessage) (T, error) {
	var v T
	if err := json.Unmarshal(raw, &v); err != nil {
		return v, fmt.Errorf("bad arguments: %w", err)
	}
	return v, nil
}

func (a *App) mcpTools() []mcp.Tool {
	var simVars, sysNames, failures []string
	for _, v := range labels.SimVars {
		simVars = append(simVars, v.Name)
	}
	for _, v := range labels.SysNames {
		sysNames = append(sysNames, v.Name)
	}
	for _, v := range labels.SimFailureNames {
		failures = append(failures, v.Name)
	}
	panelArg := str(`A panel: its name ("GTN#1"), bus address ("12"), type ("garmin.gtn625") or short name ("GTN"). list_panels shows them.`)
	return []mcp.Tool{
		{Name: "hub_status", Title: "Hub status", ReadOnly: true,
			Description: "This instance, the gateway, every instance on the bus, the simulator (SIM_INFO), whether the demo aircraft is on, and the panel types this instance can start.",
			Input:       object(props{}), Call: a.mcpHubStatus},
		{Name: "list_panels", Title: "List panels", ReadOnly: true,
			Description: "Every panel on the bus, on every instance: name, address, type, host, roles, capabilities, the labels it publishes and the commands it accepts.",
			Input:       object(props{}), Call: a.mcpListPanels},
		{Name: "read_labels", Title: "Read labels", ReadOnly: true,
			Description: "The latest value of bus labels, decoded: status (normal, NCD, test, FAIL), age and record. Give label names (GPS_POSITION, ATTITUDE, AIR_DATA, SIM_INFO, NAV_SOLUTION, COM_NAV, AP_STATE, ENGINES...), a panel, or both. With neither, every label any panel publishes. Each producer of a label is listed apart.",
			Input: object(props{
				"labels": strList("Label names, for example GPS_POSITION. Empty: every label the panel (or the bus) publishes."),
				"panel":  panelArg,
			}), Call: a.mcpReadLabels},
		{Name: "panel_screen", Title: "Panel screen", ReadOnly: true,
			Description: "A PNG of a panel's screen, as the pilot sees it. Works for panels with a screen on any instance.",
			Input:       object(props{"panel": panelArg}, "panel"), Call: a.mcpPanelScreen},
		{Name: "panel_input", Title: "Panel input",
			Description: "Pilot input to a panel, as its bezel or touch screen would send it: a key press (key names as on the panel's face, for example ENT, CLR, Direct, MENU, FPL, PROC, HOME), a knob turn (steps, negative turns left), a touch, a touch and hold, or a drag, in screen pixels. Set screenshot to get the screen after the input.",
			Input: object(props{
				"panel":      panelArg,
				"action":     enum("What to do.", "key", "knob", "touch", "touch_hold", "drag"),
				"name":       str("Key or knob name, for key and knob."),
				"hold":       boolean("key: a long press."),
				"steps":      num("knob: detents to turn; negative turns left (counter-clockwise)."),
				"x":          num("touch, touch_hold, drag: x in screen pixels."),
				"y":          num("touch, touch_hold, drag: y in screen pixels."),
				"dx":         num("drag: x movement in pixels."),
				"dy":         num("drag: y movement in pixels."),
				"screenshot": boolean("Return the panel's screen after the input."),
			}, "panel", "action"), Call: a.mcpPanelInput},
		{Name: "sim_set", Title: "Set a simulator variable",
			Description: "Set (or step, with mode inc) a simulator variable through the sim panel (SIM_SET, SIM_INC). Frequencies in kHz for the *_STANDBY_SET variables. Prefer sys_set for switches the aircraft profile maps.",
			Input: object(props{
				"var":   enum("Variable.", simVars...),
				"value": num("The value, or the step for inc."),
				"index": num("Index (engine, radio) from 1, where the variable has one; 0 otherwise."),
				"mode":  enum("set (default) or inc.", "set", "inc"),
			}, "var", "value"), Call: a.mcpSimSet},
		{Name: "sys_set", Title: "Set an aircraft system",
			Description: "Set (or step, with mode inc) an aircraft system by its neutral name (SYS_SET, SYS_INC); the gateway's aircraft profile maps it to the aircraft. Switches: 0 off, 1 on. FLAPS_HANDLE: the detent index. SYS_STATE (read_labels) shows the values.",
			Input: object(props{
				"system": enum("System.", sysNames...),
				"value":  num("The value, or signed steps for inc."),
				"mode":   enum("set (default) or inc.", "set", "inc"),
			}, "system", "value"), Call: a.mcpSysSet},
		{Name: "sim_calc", Title: "Run calculator code",
			Description: "Run gauge calculator code (RPN) in the simulator: events, L: and H: variables the other tools can't reach, for example \"(>H:AS530_ENT_Push)\" or \"(L:XMLVAR_Baro1_Mode)\". MSFS with the fshub bridge only. With result number or string, evaluates one code and returns its value.",
			Input: object(props{
				"code":   strList("Calculator code, run in order in one simulator frame."),
				"result": enum("none (default): run only; number or string: return the value of the one code.", "none", "number", "string"),
			}, "code"), Call: a.mcpSimCalc},
		{Name: "move_aircraft", Title: "Move the aircraft",
			Description: "Put the user aircraft at a position, in flight (SIM_POSITION). Heading defaults to the present one, airspeed to the present one. Returns the position the bus shows after the move. A running GFC 600 then sets the heading bug to the new heading and engages its AP in HDG and ALT there, within a few seconds.",
			Input: object(props{
				"lat":          num("Latitude, degrees."),
				"lon":          num("Longitude, degrees."),
				"alt_ft":       num("Altitude above mean sea level, feet."),
				"heading_true": num("True heading, degrees."),
				"ias_kt":       num("Indicated airspeed, knots."),
			}, "lat", "lon", "alt_ft"), Call: a.mcpMoveAircraft},
		{Name: "pause_sim", Title: "Pause the simulator",
			Description: "Pause or resume the simulator (SIM_PAUSE).",
			Input:       object(props{"paused": boolean("true pauses, false resumes.")}, "paused"), Call: a.mcpPause},
		{Name: "sim_failure", Title: "Fail a simulator system",
			Description: "Fail or restore a simulated aircraft system (SIM_FAILURE). SIM_FAILURES (read_labels) lists what is failed. The sim panel's capabilities (sim.failure.*) say which failures the simulator supports.",
			Input: object(props{
				"failure": enum("System.", failures...),
				"index":   num("ENGINE: engine number from 1; otherwise 0."),
				"failed":  boolean("true fails it, false restores it."),
			}, "failure", "failed"), Call: a.mcpSimFailure},
		{Name: "fail_label", Title: "Fail a panel's output",
			Description: "Force the status of a label a panel publishes, or all of them, as the instructor panel does (FAIL): receivers show it as a real failure (red X, flags). status normal restores it.",
			Input: object(props{
				"panel":  panelArg,
				"label":  str("Label name; empty for every label of the panel."),
				"status": enum("New status.", "normal", "ncd", "test", "fail"),
			}, "panel", "status"), Call: a.mcpFailLabel},
		{Name: "enable_panel", Title: "Start or stop a panel",
			Description: "Turn a panel type on or off on this instance (the gateway), as its switch in the fshub window does. A service (EFB output, FIX Gateway) is switched for the whole cockpit and runs on the gateway. The choice is kept across restarts. hub_status lists the types.",
			Input: object(props{
				"type": str("Panel type, for example garmin.gtn625 or gtn625."),
				"on":   boolean("true starts it, false stops it."),
			}, "type", "on"), Call: a.mcpEnablePanel},
		{Name: "demo_aircraft", Title: "Demo aircraft",
			Description: "Turn the demo aircraft on or off. With no simulator connected, it flies a simple aircraft so panels have data. It does not replace a connected simulator.",
			Input:       object(props{"on": boolean("true turns it on.")}, "on"), Call: a.mcpDemo},
	}
}

// ---- hub ----

func (a *App) mcpHubStatus(ctx context.Context, _ json.RawMessage) ([]mcp.Content, error) {
	in := a.Instance
	role, epoch := in.Role()
	out := props{
		"instance": props{"id": strconv.FormatUint(in.ID(), 16), "host": a.Opts.Host, "app": "fshub " + a.Opts.Version,
			"role": role.String(), "epoch": epoch, "status": in.Status()},
		"demo_aircraft": a.DemoOn(),
	}
	gw := in.GatewayID()
	peers := []props{}
	for _, p := range in.Peers() {
		peers = append(peers, props{"id": strconv.FormatUint(p.ID, 16), "host": p.Host, "app": p.App,
			"protocol": fmt.Sprintf("%d.%d", p.ProtoMajor, p.ProtoMinor), "role": p.Role.String(), "address": p.Addr})
	}
	out["other_instances"] = peers
	switch {
	case gw == 0:
		out["gateway"] = "none: no instance is connected to a simulator (turn on the demo aircraft to fly without one)"
	case gw == in.ID():
		out["gateway"] = "this instance"
	default:
		out["gateway"] = strconv.FormatUint(gw, 16)
	}
	if sims := in.Directory().ByRole("sim"); len(sims) > 0 && sims[0].Desc != nil {
		out["sim_panel"] = props{"name": sims[0].Name(), "impl": sims[0].Desc.Impl, "caps": sims[0].Desc.Caps}
	}
	if s, ok := in.Latest(labels.SimInfo, 0); ok {
		out["sim_info"] = plain(labels.DecodeSimInfo(s.Rec))
	}
	var types []props
	for _, i := range panels.List() {
		if !i.User {
			continue
		}
		kind := "service (gateway only)"
		if i.Screen {
			kind = "screen"
		}
		types = append(types, props{"type": i.Type, "title": i.Title, "kind": kind, "on": a.Enabled(i.Type), "running": a.keyOfType(i.Type) != ""})
	}
	out["panel_types"] = types
	return []mcp.Content{mcp.JSON(out)}, nil
}

func (a *App) mcpListPanels(ctx context.Context, _ json.RawMessage) ([]mcp.Content, error) {
	out := []props{}
	for _, p := range a.Instance.Directory().List() {
		out = append(out, panelInfo(p))
	}
	return []mcp.Content{mcp.JSON(out)}, nil
}

func panelInfo(p bus.PanelInfo) props {
	d := props{"name": p.Name(), "model": modelName(p), "address": int(p.Addr), "host": p.Host,
		"this_instance": p.Local, "joined": p.Confirmed}
	if p.Desc == nil {
		return d
	}
	d["type"] = p.Desc.Type
	d["kind"] = p.Desc.Kind.String()
	d["impl"] = p.Desc.Impl
	d["roles"] = p.Desc.Roles
	d["caps"] = p.Desc.Caps
	pubs, subs, cmds := []string{}, []string{}, []string{}
	for _, l := range p.Desc.Publishes {
		pubs = append(pubs, labels.Info(l.Label).Name)
	}
	for _, l := range p.Desc.Subscribes {
		subs = append(subs, labels.Info(l).Name)
	}
	for _, c := range p.Desc.Accepts {
		cmds = append(cmds, labels.CmdName(c))
	}
	d["publishes"], d["subscribes"], d["accepts"] = pubs, subs, cmds
	return d
}

// findPanel finds a panel by name, address, type or short name.
func (a *App) findPanel(ref string) (bus.PanelInfo, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return bus.PanelInfo{}, errors.New("no panel given")
	}
	list := a.Instance.Directory().List()
	match := func(ok func(bus.PanelInfo) bool) (bus.PanelInfo, bool) {
		for _, p := range list {
			if p.Confirmed && ok(p) {
				return p, true
			}
		}
		return bus.PanelInfo{}, false
	}
	if n, err := strconv.Atoi(ref); err == nil {
		if p, ok := match(func(p bus.PanelInfo) bool { return int(p.Addr) == n }); ok {
			return p, nil
		}
	}
	for _, ok := range []func(bus.PanelInfo) bool{
		func(p bus.PanelInfo) bool { return strings.EqualFold(p.Name(), ref) },
		func(p bus.PanelInfo) bool {
			return p.Desc != nil && (strings.EqualFold(p.Desc.Type, ref) || strings.HasSuffix(strings.ToLower(p.Desc.Type), "."+strings.ToLower(ref)))
		},
		func(p bus.PanelInfo) bool { return strings.EqualFold(p.Short, ref) },
	} {
		if p, found := match(ok); found {
			return p, nil
		}
	}
	return bus.PanelInfo{}, fmt.Errorf("no panel %q on the bus; list_panels shows them", ref)
}

// ---- labels ----

// labelByName finds a label by name or number.
func labelByName(name string) (labels.Label, error) {
	name = strings.TrimSpace(name)
	for _, li := range labels.Table {
		if strings.EqualFold(li.Name, name) {
			return li.Label, nil
		}
	}
	if n, err := strconv.ParseUint(name, 0, 16); err == nil {
		return labels.Label(n), nil
	}
	return 0, fmt.Errorf("unknown label %q", name)
}

func (a *App) mcpReadLabels(ctx context.Context, raw json.RawMessage) ([]mcp.Content, error) {
	q, err := args[struct {
		Labels []string `json:"labels"`
		Panel  string   `json:"panel"`
	}](raw)
	if err != nil {
		return nil, err
	}
	var want []labels.Label
	for _, n := range q.Labels {
		l, err := labelByName(n)
		if err != nil {
			return nil, err
		}
		want = append(want, l)
	}
	type key struct {
		l   labels.Label
		src bus.Addr
	}
	var keys []key
	names := map[bus.Addr]string{}
	if q.Panel != "" {
		p, err := a.findPanel(q.Panel)
		if err != nil {
			return nil, err
		}
		names[p.Addr] = p.Name()
		if len(want) == 0 && p.Desc != nil {
			for _, lr := range p.Desc.Publishes {
				want = append(want, lr.Label)
			}
		}
		for _, l := range want {
			keys = append(keys, key{l, p.Addr})
		}
	} else {
		all := len(want) == 0
		for _, p := range a.Instance.Directory().List() {
			if p.Desc == nil || !p.Confirmed {
				continue
			}
			for _, lr := range p.Desc.Publishes {
				if all || slices.Contains(want, lr.Label) {
					keys = append(keys, key{lr.Label, p.Addr})
					names[p.Addr] = p.Name()
				}
			}
		}
		for _, l := range want { // labels nobody says they publish: any source
			if !slices.ContainsFunc(keys, func(k key) bool { return k.l == l }) {
				keys = append(keys, key{l, 0})
			}
		}
	}
	if len(keys) == 0 {
		return []mcp.Content{mcp.Text("no labels: the panel publishes none")}, nil
	}
	// Values arrive only while someone wants them: ask through the agent
	// panel for what this instance has not seen, and wait a little.
	var port bus.Port
	missing := func() []key {
		var m []key
		for _, k := range keys {
			if _, ok := a.Instance.Latest(k.l, k.src); !ok {
				m = append(m, k)
			}
		}
		return m
	}
	if m := missing(); len(m) > 0 {
		if port, err = a.mcpPort(ctx); err != nil {
			return nil, err
		}
		for _, k := range m {
			port.Latest(k.l, k.src)
		}
		for end := time.Now().Add(mcpWait); len(missing()) > 0 && time.Now().Before(end); {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(50 * time.Millisecond):
			}
		}
	}
	var out []props
	for _, k := range keys {
		e := props{"label": labels.Info(k.l).Name}
		if k.src != 0 {
			e["panel"] = names[k.src]
		}
		s, ok := a.Instance.Latest(k.l, k.src)
		if !ok {
			e["status"] = "no data"
			out = append(out, e)
			continue
		}
		if k.src == 0 {
			if p, ok := a.Instance.Directory().Get(s.Src); ok {
				e["panel"] = p.Name()
			}
		}
		e["status"] = statusName(s.Status)
		e["age_ms"] = time.Since(s.At).Milliseconds()
		e["value"] = decodeSignal(s)
		out = append(out, e)
	}
	return []mcp.Content{mcp.JSON(out)}, nil
}

func statusName(st bus.Status) string {
	switch st {
	case bus.Normal:
		return "normal"
	case bus.NoComputedData:
		return "NCD"
	case bus.FunctionalTest:
		return "test"
	case bus.FailureWarning:
		return "FAIL"
	}
	return strconv.Itoa(int(st))
}

// labelDecoders decode each label's records for agents.
var labelDecoders = map[labels.Label]func(bus.Signal) any{
	labels.GPSPosition:   rec(labels.DecodeGPSPosition),
	labels.Attitude:      rec(labels.DecodeAttitude),
	labels.AirData:       rec(labels.DecodeAirData),
	labels.SimInfo:       rec(labels.DecodeSimInfo),
	labels.NavSolution:   rec(labels.DecodeNavSolution),
	labels.VertSolution:  rec(labels.DecodeVertSolution),
	labels.GPSSteering:   rec(labels.DecodeGPSSteering),
	labels.ComNav:        rec(labels.DecodeComNav),
	labels.Xpdr:          rec(labels.DecodeXpdr),
	labels.NavReceiver:   rec(labels.DecodeNavReceiver),
	labels.APState:       rec(labels.DecodeAPState),
	labels.CDISource:     rec(labels.DecodeCDISource),
	labels.Engines:       items(labels.DecodeEngine),
	labels.LandingGear:   rec(labels.DecodeLandingGear),
	labels.SimFlightPlan: recItems(labels.DecodeSimFlightPlan, labels.DecodeSimLeg),
	labels.SimGPSLeg:     rec(labels.DecodeSimGPSLeg),
	labels.Traffic:       items(labels.DecodeTraffic),
	labels.Airframe:      rec(labels.DecodeAirframe),
	labels.Alerts:        items(labels.DecodeAlert),
	labels.SwitchState:   rec(labels.DecodeBits),
	labels.PanelLights:   rec(labels.DecodeBits),
	labels.AFCSState:     rec(labels.DecodeAFCSState),
	labels.ServoCmd:      rec(labels.DecodeServoCmd),
	labels.ServoStatus:   rec(labels.DecodeServoStatus),
	labels.ComCmd:        rec(labels.DecodeRadioCmd),
	labels.NavCmd:        rec(labels.DecodeRadioCmd),
	labels.XpdrCmd:       rec(labels.DecodeXpdrCmd),
	labels.APCmd:         rec(labels.DecodeAPCmd),
	labels.AudioCmd:      rec(labels.DecodeAudioCmd),
	labels.Audio:         rec(labels.DecodeAudio),
	labels.Stick:         rec(labels.DecodeStick),
	labels.SysState: func(s bus.Signal) any {
		sys := props{}
		for _, it := range s.Items() {
			v := labels.DecodeSysItem(it)
			n, ok := labels.SysNameOf(v.Num)
			if !ok {
				n = strconv.Itoa(int(v.Num))
			}
			sys[n] = plain(v.Value)
		}
		return props{"profile": labels.DecodeSysState(s.Rec).Profile, "systems": sys}
	},
	labels.SimFailures: func(s bus.Signal) any {
		out := []props{}
		for _, f := range labels.DecodeSimFailures(s.Rec).Active {
			n, ok := labels.SimFailureNameOf(f.Failure)
			if !ok {
				n = strconv.Itoa(int(f.Failure))
			}
			out = append(out, props{"failure": n, "index": f.Index})
		}
		return out
	},
}

func rec[T any](dec func([]byte) T) func(bus.Signal) any {
	return func(s bus.Signal) any { return plain(dec(s.Rec)) }
}

func items[T any](dec func([]byte) T) func(bus.Signal) any {
	return func(s bus.Signal) any {
		out := []any{}
		for _, it := range s.Items() {
			out = append(out, plain(dec(it)))
		}
		return out
	}
}

func recItems[R, T any](decRec func([]byte) R, decItem func([]byte) T) func(bus.Signal) any {
	return func(s bus.Signal) any {
		return props{"record": plain(decRec(s.Rec)), "items": items(decItem)(s)}
	}
}

// decodeSignal is a label's value for an agent: its decoded records, or its
// bytes in hex for a label this build can't decode.
func decodeSignal(s bus.Signal) any {
	if dec, ok := labelDecoders[s.Label]; ok {
		return dec(s)
	}
	return props{"record_hex": fmt.Sprintf("%x", s.Rec)}
}

// plain turns a record into JSON-safe values: structs become objects,
// byte slices hex, and NaN and infinities null (a record uses NaN for "no
// value", which encoding/json rejects).
func plain(v any) any { return plainValue(reflect.ValueOf(v)) }

func plainValue(v reflect.Value) any {
	if !v.IsValid() {
		return nil
	}
	switch v.Kind() {
	case reflect.Float32, reflect.Float64:
		f := v.Float()
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return nil
		}
		if v.Kind() == reflect.Float32 {
			// float32 printed as float64 shows noise digits (121.5 is fine,
			// 0.1 is 0.10000000149011612)
			f, _ = strconv.ParseFloat(strconv.FormatFloat(f, 'g', -1, 32), 64)
		}
		return f
	case reflect.Struct:
		if t, ok := v.Interface().(time.Time); ok {
			return t.Format(time.RFC3339Nano)
		}
		o := props{}
		for i := 0; i < v.NumField(); i++ {
			if f := v.Type().Field(i); f.IsExported() {
				o[f.Name] = plainValue(v.Field(i))
			}
		}
		return o
	case reflect.Slice, reflect.Array:
		if v.Type().Elem().Kind() == reflect.Uint8 {
			b := make([]byte, v.Len())
			reflect.Copy(reflect.ValueOf(b), v)
			return fmt.Sprintf("%x", b)
		}
		out := make([]any, v.Len())
		for i := range out {
			out[i] = plainValue(v.Index(i))
		}
		return out
	case reflect.Pointer, reflect.Interface:
		if v.IsNil() {
			return nil
		}
		return plainValue(v.Elem())
	case reflect.Map:
		o := props{}
		for _, k := range v.MapKeys() {
			o[fmt.Sprint(k.Interface())] = plainValue(v.MapIndex(k))
		}
		return o
	}
	return v.Interface()
}

// ---- panels ----

// screenPNG is a panel's screen: drawn here for a panel on this instance,
// fetched from its instance's web server otherwise.
func (a *App) screenPNG(ctx context.Context, p bus.PanelInfo) ([]byte, error) {
	if p.Local {
		for _, k := range a.Instance.LocalKeys() {
			pn, port, ok := a.Instance.Panel(k)
			if !ok || port.Addr() != p.Addr {
				continue
			}
			scr, ok := pn.(bus.Screen)
			if !ok {
				return nil, fmt.Errorf("%s has no screen", p.Name())
			}
			return encodePNG(scr.Draw())
		}
		return nil, fmt.Errorf("%s is not running on this instance", p.Name())
	}
	host := a.peerWeb(p.Instance)
	if host == "" {
		return nil, fmt.Errorf("the web address of %s's instance is not known", p.Name())
	}
	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(cctx, http.MethodGet, fmt.Sprintf("http://%s/addr/%d/screen.png", host, p.Addr), nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("fetching %s's screen from %s: %w", p.Name(), p.Host, err)
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%s has no screen (%s)", p.Name(), resp.Status)
	}
	return b, nil
}

func encodePNG(img image.Image) ([]byte, error) {
	var b bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&b, img); err != nil {
		return nil, err
	}
	return b.Bytes(), nil
}

func (a *App) mcpPanelScreen(ctx context.Context, raw json.RawMessage) ([]mcp.Content, error) {
	q, err := args[struct {
		Panel string `json:"panel"`
	}](raw)
	if err != nil {
		return nil, err
	}
	p, err := a.findPanel(q.Panel)
	if err != nil {
		return nil, err
	}
	return a.screenContent(ctx, p)
}

func (a *App) screenContent(ctx context.Context, p bus.PanelInfo) ([]mcp.Content, error) {
	b, err := a.screenPNG(ctx, p)
	if err != nil {
		return nil, err
	}
	desc := p.Name() + " on " + p.Host
	if cfg, err := png.DecodeConfig(bytes.NewReader(b)); err == nil {
		desc += fmt.Sprintf(", %dx%d pixels (touch coordinates are in these pixels)", cfg.Width, cfg.Height)
	}
	return []mcp.Content{mcp.Text(desc), mcp.PNG(b)}, nil
}

// inputSettle is how long panel_input waits before taking the screenshot,
// so the panel has drawn the result.
var inputSettle = 300 * time.Millisecond

func (a *App) mcpPanelInput(ctx context.Context, raw json.RawMessage) ([]mcp.Content, error) {
	q, err := args[struct {
		Panel      string  `json:"panel"`
		Action     string  `json:"action"`
		Name       string  `json:"name"`
		Hold       bool    `json:"hold"`
		Steps      float64 `json:"steps"`
		X, Y       float64
		DX         float64 `json:"dx"`
		DY         float64 `json:"dy"`
		Screenshot bool    `json:"screenshot"`
	}](raw)
	if err != nil {
		return nil, err
	}
	p, err := a.findPanel(q.Panel)
	if err != nil {
		return nil, err
	}
	i16 := func(f float64) int16 { return int16(max(math.MinInt16, min(math.MaxInt16, math.Round(f)))) }
	var id labels.Cmd
	var body []byte
	switch q.Action {
	case "key":
		if q.Name == "" {
			return nil, errors.New("key: give the key's name")
		}
		id, body = labels.CmdKey, labels.TextCmd{Text: q.Name, Flag: q.Hold}.Append(nil)
	case "knob":
		if q.Name == "" || q.Steps == 0 {
			return nil, errors.New("knob: give the knob's name and the steps to turn")
		}
		id, body = labels.CmdKnob, labels.PointerCmd{Name: q.Name, N: i16(q.Steps)}.Append(nil)
	case "touch":
		id, body = labels.CmdTouch, labels.PointerCmd{X: i16(q.X), Y: i16(q.Y)}.Append(nil)
	case "touch_hold":
		// a hold comes after the touch at the same point (bus.Holder)
		pt := labels.PointerCmd{X: i16(q.X), Y: i16(q.Y)}.Append(nil)
		if err := a.panelCommand(ctx, p, labels.CmdTouch, pt); err != nil {
			return nil, err
		}
		id, body = labels.CmdTouchHold, pt
	case "drag":
		id, body = labels.CmdDrag, labels.PointerCmd{X: i16(q.X), Y: i16(q.Y), DX: i16(q.DX), DY: i16(q.DY)}.Append(nil)
	default:
		return nil, fmt.Errorf("unknown action %q", q.Action)
	}
	if err := a.panelCommand(ctx, p, id, body); err != nil {
		return nil, err
	}
	done := mcp.Text(fmt.Sprintf("%s sent to %s", labels.CmdName(id), p.Name()))
	if !q.Screenshot {
		return []mcp.Content{done}, nil
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(inputSettle):
	}
	scr, err := a.screenContent(ctx, p)
	if err != nil {
		return []mcp.Content{done, mcp.Text("no screenshot: " + err.Error())}, nil
	}
	return append([]mcp.Content{done}, scr...), nil
}

// panelCommand sends a command from the agent panel to another panel.
func (a *App) panelCommand(ctx context.Context, p bus.PanelInfo, id labels.Cmd, body []byte) error {
	port, err := a.mcpPort(ctx)
	if err != nil {
		return err
	}
	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	res, err := port.Command(cctx, bus.To(p.Addr), id, body)
	return resultErr(p.Name(), id, res, err)
}

// resultErr turns a command's result into an error.
func resultErr(target string, id labels.Cmd, res bus.Result, err error) error {
	if err != nil {
		return fmt.Errorf("%s to %s: %w", labels.CmdName(id), target, err)
	}
	why := ""
	if len(res.Rec) > 0 {
		why = ": " + string(res.Rec)
	}
	switch res.Status {
	case labels.StatusOK:
		return nil
	case labels.StatusUnsupported:
		return fmt.Errorf("%s does not support %s%s", target, labels.CmdName(id), why)
	case labels.StatusRefused:
		return fmt.Errorf("%s refused %s%s", target, labels.CmdName(id), why)
	case labels.StatusNoTarget:
		return fmt.Errorf("%s: no such target%s", labels.CmdName(id), why)
	case labels.StatusBusy:
		return fmt.Errorf("%s is busy; try again%s", target, why)
	}
	return fmt.Errorf("%s failed %s (status %d)%s", target, labels.CmdName(id), res.Status, why)
}

func (a *App) mcpFailLabel(ctx context.Context, raw json.RawMessage) ([]mcp.Content, error) {
	q, err := args[struct {
		Panel  string `json:"panel"`
		Label  string `json:"label"`
		Status string `json:"status"`
	}](raw)
	if err != nil {
		return nil, err
	}
	p, err := a.findPanel(q.Panel)
	if err != nil {
		return nil, err
	}
	var l labels.Label
	if q.Label != "" {
		if l, err = labelByName(q.Label); err != nil {
			return nil, err
		}
	}
	st, ok := map[string]bus.Status{"normal": bus.Normal, "ncd": bus.NoComputedData, "test": bus.FunctionalTest, "fail": bus.FailureWarning}[strings.ToLower(q.Status)]
	if !ok {
		return nil, fmt.Errorf("unknown status %q", q.Status)
	}
	if err := a.panelCommand(ctx, p, labels.CmdFail, labels.FailCmd{Label: uint16(l), Status: uint8(st)}.Append(nil)); err != nil {
		return nil, err
	}
	what := "every label"
	if l != 0 {
		what = labels.Info(l).Name
	}
	return []mcp.Content{mcp.Text(fmt.Sprintf("%s of %s set to %s", what, p.Name(), statusName(st)))}, nil
}

func (a *App) mcpEnablePanel(ctx context.Context, raw json.RawMessage) ([]mcp.Content, error) {
	q, err := args[struct {
		Type string `json:"type"`
		On   bool   `json:"on"`
	}](raw)
	if err != nil {
		return nil, err
	}
	if !q.On {
		if err := a.SetEnabled(q.Type, false); err != nil {
			return nil, err
		}
		return []mcp.Content{mcp.Text(q.Type + " turned off")}, nil
	}
	info, err := lookupType(q.Type)
	if err != nil {
		return nil, err
	}
	if !info.Viewable() && !a.IsGateway() {
		if err := a.SetEnabled(info.Type, true); err != nil {
			return nil, err
		}
		return []mcp.Content{mcp.Text(info.Type + " turned on for the cockpit; it runs on the gateway")}, nil
	}
	key, err := a.OpenPanel(q.Type)
	if err != nil {
		return nil, err
	}
	msg := fmt.Sprintf("%s running here as %s", q.Type, key)
	// its name on the bus, once it has an address
	for end := time.Now().Add(2 * time.Second); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if _, port, ok := a.Instance.Panel(key); ok {
			if pi, ok := a.Instance.Directory().Get(port.Addr()); ok {
				msg += ", on the bus as " + pi.Name()
				break
			}
		}
	}
	return []mcp.Content{mcp.Text(msg)}, nil
}

func (a *App) mcpDemo(ctx context.Context, raw json.RawMessage) ([]mcp.Content, error) {
	q, err := args[struct {
		On bool `json:"on"`
	}](raw)
	if err != nil {
		return nil, err
	}
	a.SetDemo(q.On)
	if !q.On {
		return []mcp.Content{mcp.Text("demo aircraft turned off")}, nil
	}
	msg := "demo aircraft turned on; it flies when no simulator is connected"
	if a.Instance.GatewayID() != 0 && len(a.Instance.Directory().ByRole("sim")) > 0 {
		msg += " (a gateway is already on the bus: hub_status shows which simulator it has)"
	}
	return []mcp.Content{mcp.Text(msg)}, nil
}

// ---- simulator ----

// simCommand sends a command to the sim panel.
func (a *App) simCommand(ctx context.Context, id labels.Cmd, body []byte) (bus.Result, error) {
	sims := a.Instance.Directory().ByRole("sim")
	if len(sims) == 0 {
		return bus.Result{}, errors.New("no simulator is connected (turn on the demo aircraft to fly without one)")
	}
	port, err := a.mcpPort(ctx)
	if err != nil {
		return bus.Result{}, err
	}
	wait := 3 * time.Second
	if id == labels.CmdSimPosition {
		wait = 50 * time.Second // X-Plane answers a move after loading the flight, about 20 s
	}
	cctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	res, err := port.Command(cctx, bus.To(sims[0].Addr), id, body)
	return res, resultErr("the simulator", id, res, err)
}

func (a *App) mcpSimSet(ctx context.Context, raw json.RawMessage) ([]mcp.Content, error) {
	q, err := args[struct {
		Var   string  `json:"var"`
		Value float64 `json:"value"`
		Index float64 `json:"index"`
		Mode  string  `json:"mode"`
	}](raw)
	if err != nil {
		return nil, err
	}
	n, ok := labels.SimVarByName(strings.ToUpper(q.Var))
	if !ok {
		return nil, fmt.Errorf("unknown variable %q", q.Var)
	}
	id := labels.CmdSimSet
	if q.Mode == "inc" {
		id = labels.CmdSimInc
	}
	if _, err := a.simCommand(ctx, id, labels.SimSetCmd{Var: n, Index: uint8(q.Index), Value: float32(q.Value)}.Append(nil)); err != nil {
		return nil, err
	}
	return []mcp.Content{mcp.Text(fmt.Sprintf("%s %s %g done", labels.CmdName(id), strings.ToUpper(q.Var), q.Value))}, nil
}

func (a *App) mcpSysSet(ctx context.Context, raw json.RawMessage) ([]mcp.Content, error) {
	q, err := args[struct {
		System string  `json:"system"`
		Value  float64 `json:"value"`
		Mode   string  `json:"mode"`
	}](raw)
	if err != nil {
		return nil, err
	}
	n, ok := labels.SysByName(strings.ToUpper(q.System))
	if !ok {
		return nil, fmt.Errorf("unknown system %q", q.System)
	}
	id := labels.CmdSysSet
	if q.Mode == "inc" {
		id = labels.CmdSysInc
	}
	if _, err := a.simCommand(ctx, id, labels.SysSetCmd{Num: n, Value: float32(q.Value)}.Append(nil)); err != nil {
		return nil, err
	}
	return []mcp.Content{mcp.Text(fmt.Sprintf("%s %s %g done", labels.CmdName(id), strings.ToUpper(q.System), q.Value))}, nil
}

func (a *App) mcpSimCalc(ctx context.Context, raw json.RawMessage) ([]mcp.Content, error) {
	q, err := args[struct {
		Code   []string `json:"code"`
		Result string   `json:"result"`
	}](raw)
	if err != nil {
		return nil, err
	}
	if len(q.Code) == 0 {
		return nil, errors.New("no code given")
	}
	if len(a.Instance.Directory().ByRole("sim")) == 0 {
		return nil, errors.New("no simulator is connected")
	}
	port, err := a.mcpPort(ctx)
	if err != nil {
		return nil, err
	}
	cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	switch q.Result {
	case "", "none":
		if err := simcalc.Exec(cctx, port, q.Code...); err != nil {
			return nil, err
		}
		return []mcp.Content{mcp.Text(fmt.Sprintf("ran %d code(s)", len(q.Code)))}, nil
	case "number", "string":
		if len(q.Code) != 1 {
			return nil, errors.New("give one code to evaluate")
		}
		kind := simcalc.Number
		if q.Result == "string" {
			kind = simcalc.String
		}
		v, err := simcalc.Eval(cctx, port, q.Code[0], kind)
		if err != nil {
			return nil, err
		}
		if kind == simcalc.String {
			return []mcp.Content{mcp.Text(v.String)}, nil
		}
		return []mcp.Content{mcp.Text(strconv.FormatFloat(v.Number, 'g', -1, 64))}, nil
	}
	return nil, fmt.Errorf("unknown result kind %q", q.Result)
}

func (a *App) mcpMoveAircraft(ctx context.Context, raw json.RawMessage) ([]mcp.Content, error) {
	q, err := args[struct {
		Lat         *float64 `json:"lat"`
		Lon         *float64 `json:"lon"`
		AltFt       *float64 `json:"alt_ft"`
		HeadingTrue *float64 `json:"heading_true"`
		IASKt       *float64 `json:"ias_kt"`
	}](raw)
	if err != nil {
		return nil, err
	}
	if q.Lat == nil || q.Lon == nil || q.AltFt == nil {
		return nil, errors.New("give lat, lon and alt_ft")
	}
	if math.Abs(*q.Lat) > 90 || math.Abs(*q.Lon) > 180 {
		return nil, errors.New("lat must be within ±90 and lon within ±180")
	}
	if *q.AltFt < -1000 || *q.AltFt > 50000 {
		return nil, errors.New("alt_ft must be between -1000 and 50000")
	}
	cmd := labels.SimPositionCmd{Lat: *q.Lat, Lon: *q.Lon, AltFt: float32(*q.AltFt)}
	if q.HeadingTrue != nil {
		cmd.HeadingTrue = float32(math.Mod(math.Mod(*q.HeadingTrue, 360)+360, 360))
	} else if s, ok := a.Instance.Latest(labels.Attitude, 0); ok {
		h := float64(labels.DecodeAttitude(s.Rec).HeadingMag)
		if si, ok := a.Instance.Latest(labels.SimInfo, 0); ok {
			h += float64(labels.DecodeSimInfo(si.Rec).MagVar)
		}
		cmd.HeadingTrue = float32(math.Mod(h+360, 360))
	}
	if q.IASKt != nil && *q.IASKt > 0 {
		cmd.IASKt = float32(*q.IASKt)
	}
	if _, err := a.simCommand(ctx, labels.CmdSimPosition, cmd.Append(nil)); err != nil {
		return nil, err
	}
	// the position the bus shows once the simulator has moved
	var pos any = "not seen yet"
	for end := time.Now().Add(mcpWait); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if s, ok := a.Instance.Latest(labels.GPSPosition, 0); ok {
			g := labels.DecodeGPSPosition(s.Rec)
			if math.Abs(g.Lat-cmd.Lat) < 0.02 && math.Abs(g.Lon-cmd.Lon) < 0.02 {
				pos = plain(g)
				break
			}
		}
	}
	return []mcp.Content{mcp.JSON(props{"sent": plain(cmd), "gps_position": pos})}, nil
}

func (a *App) mcpPause(ctx context.Context, raw json.RawMessage) ([]mcp.Content, error) {
	q, err := args[struct {
		Paused bool `json:"paused"`
	}](raw)
	if err != nil {
		return nil, err
	}
	if _, err := a.simCommand(ctx, labels.CmdSimPause, labels.SimPauseCmd{Paused: q.Paused}.Append(nil)); err != nil {
		return nil, err
	}
	if q.Paused {
		return []mcp.Content{mcp.Text("simulator paused")}, nil
	}
	return []mcp.Content{mcp.Text("simulator resumed")}, nil
}

func (a *App) mcpSimFailure(ctx context.Context, raw json.RawMessage) ([]mcp.Content, error) {
	q, err := args[struct {
		Failure string  `json:"failure"`
		Index   float64 `json:"index"`
		Failed  bool    `json:"failed"`
	}](raw)
	if err != nil {
		return nil, err
	}
	name := strings.ToUpper(q.Failure)
	n, ok := labels.SimFailureByName(name)
	if !ok {
		return nil, fmt.Errorf("unknown failure %q", q.Failure)
	}
	idx := uint8(q.Index)
	if name == "ENGINE" && idx == 0 {
		idx = 1
	}
	if sims := a.Instance.Directory().ByRole("sim"); len(sims) > 0 && sims[0].Desc != nil &&
		!slices.Contains(sims[0].Desc.Caps, navbus.CapSimFailurePrefix+strings.ToLower(name)) {
		return nil, fmt.Errorf("the simulator can't fail %s (no %s%s capability)", name, navbus.CapSimFailurePrefix, strings.ToLower(name))
	}
	if _, err := a.simCommand(ctx, labels.CmdSimFailure, labels.SimFailureCmd{Failure: n, Index: idx, Failed: q.Failed}.Append(nil)); err != nil {
		return nil, err
	}
	if q.Failed {
		return []mcp.Content{mcp.Text("failed: " + name)}, nil
	}
	return []mcp.Content{mcp.Text("restored: " + name)}, nil
}
