package app

import (
	"fmt"
	"html"
	"io"
	"net/http"
	"path/filepath"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/msfs"
	"github.com/irai/fshub/panels/sim"
)

// inputEventLister is the simulator connection that can list the user
// aircraft's input events (MSFS 2024).
type inputEventLister interface {
	InputEvents(timeout time.Duration) ([]msfs.InputEvent, error)
}

// gatewaySim returns the simulator connection of this instance's sim panel,
// if this instance is the gateway.
func (a *App) gatewaySim() (fs.FlightSimulatorInterface, bool) {
	p, _, ok := a.Instance.Panel(bus.SimPanelKey)
	if !ok {
		return nil, false
	}
	sp, ok := p.(*sim.Panel)
	if !ok || sp.Sim == nil {
		return nil, false
	}
	return sp.Sim, true
}

func aircraftTitle(s fs.FlightSimulatorInterface) string {
	if t, ok := s.(fs.AircraftTitler); ok {
		return t.AircraftTitle()
	}
	return ""
}

// profileInUse is the aircraft profile the sim panel publishes in SYS_STATE.
func (a *App) profileInUse() string {
	if s, ok := a.Instance.Latest(labels.SysState, 0); ok {
		return labels.DecodeSysState(s.Rec).Profile
	}
	return ""
}

// aircraftSection names the aircraft and its profile on the gateway, and
// links to the list of its input events, which is what someone writing a
// profile for it needs. Panels never see these names: they use neutral
// system names, and the profile maps them (panels/sim/aircraft).
func (a *App) aircraftSection(w io.Writer) {
	s, ok := a.gatewaySim()
	if !ok {
		return
	}
	fmt.Fprint(w, "<h2>Aircraft profiles</h2><table>")
	if t := aircraftTitle(s); t != "" {
		fmt.Fprintf(w, "<tr><td>Aircraft</td><td>%s</td></tr>", html.EscapeString(t))
	}
	if p := a.profileInUse(); p != "" {
		fmt.Fprintf(w, "<tr><td>Profile</td><td>%s</td></tr>", html.EscapeString(p))
	}
	fmt.Fprintf(w, "<tr><td>Profile files</td><td>%s</td></tr></table>", html.EscapeString(filepath.Join(ConfigDir(), "aircraft")))
	if _, ok := s.(inputEventLister); ok {
		fmt.Fprint(w, `<p class=muted>Panels switch lights, pumps and other systems by neutral name, and the aircraft profile says how this aircraft does it. To write a profile for an aircraft, <a href="/aircraft">list its input events</a>.</p>`)
	}
}

// aircraftPage lists the loaded aircraft's input events (B: events), with
// the neutral system names and an example binding, for writing an aircraft
// profile.
func (a *App) aircraftPage(w http.ResponseWriter, r *http.Request) {
	s, ok := a.gatewaySim()
	if !ok {
		http.Error(w, "fshub: this instance is not connected to a simulator; open this page on the gateway", http.StatusServiceUnavailable)
		return
	}
	l, ok := s.(inputEventLister)
	if !ok {
		http.Error(w, "fshub: "+s.Name()+" has no input events", http.StatusNotImplemented)
		return
	}
	events, err := l.InputEvents(10 * time.Second)
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	a.writeTop(w, "/setup", "fshub aircraft")
	title := aircraftTitle(s)
	fmt.Fprintf(w, `<h1>Aircraft input events</h1><p><a href="/setup#aircraft">Setup</a></p><p class=muted>%s</p>`, html.EscapeString(title))
	if err != nil {
		fmt.Fprintf(w, "<p class=note>The simulator did not list the input events: %s. Input events need MSFS 2024 and an aircraft loaded.</p></body></html>", html.EscapeString(err.Error()))
		return
	}

	fmt.Fprintf(w, `<h2>Writing a profile</h2>
<p>A profile is a JSON file in <code>%s</code>. Its entries replace the built-in Generic profile's for the aircraft whose title contains a word of <code>match</code>. Bind each system by its neutral name (below). In <code>write</code>, <code>{v}</code> is the value asked for. Check each binding in the simulator before relying on it: a name the aircraft does not have does nothing and reports no error.</p>
<pre>{
  "name": "my aircraft",
  "match": ["%s"],
  "systems": {
    "LIGHT_LANDING": {"msfs": {
      "read": "(B:LIGHTING_LANDING_LIGHTS)",
      "write": "{v} (&gt;B:LIGHTING_LANDING_LIGHTS_Set)"}}
  }
}</pre>
<p class=muted>Input event code: <code>(B:NAME)</code> reads, <code>{v} (&gt;B:NAME_Set)</code> sets, <code>(&gt;B:NAME_Toggle)</code>, <code>(&gt;B:NAME_Inc)</code> and <code>(&gt;B:NAME_Dec)</code> act. Sim variables (<code>A:</code>), key events (<code>K:</code>), local variables (<code>L:</code>) and panel events (<code>H:</code>) work too.</p>`,
		html.EscapeString(filepath.Join(ConfigDir(), "aircraft")), html.EscapeString(firstWord(title)))

	fmt.Fprint(w, "<h2>Neutral systems</h2><p>")
	for i, n := range labels.SysNames {
		if i > 0 {
			fmt.Fprint(w, ", ")
		}
		fmt.Fprintf(w, "<code>%s</code>", html.EscapeString(n.Name))
	}
	fmt.Fprint(w, "</p>")

	fmt.Fprintf(w, "<h2>Input events (%d)</h2><table><tr><th>Name</th><th>Value</th><th>Parameters</th></tr>", len(events))
	for _, e := range events {
		kind := "number"
		if e.String {
			kind = "string"
		}
		fmt.Fprintf(w, "<tr><td><code>%s</code></td><td>%s</td><td>%s</td></tr>", html.EscapeString(e.Name), kind, html.EscapeString(e.Params))
	}
	fmt.Fprint(w, "</table></body></html>")
}

// firstWord is the first word of an aircraft title, for the example match.
func firstWord(title string) string {
	for i, c := range title {
		if c == ' ' {
			return title[:i]
		}
	}
	if title == "" {
		return "Dakota"
	}
	return title
}
