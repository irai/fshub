package instructor

import (
	"context"
	"errors"
	"fmt"
	"html"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/navbus"
)

// The simulator controls: move the aircraft (SIM_POSITION), pause the
// simulator (SIM_PAUSE) and fail its systems (SIM_FAILURE). They show only while a sim panel is on the bus
// whose simulator can do them (its capabilities), so only when a simulator
// (or the demo aircraft) is connected.

// simLabels are the labels the simulator section reads.
var simLabels = []labels.Label{labels.GPSPosition, labels.Attitude, labels.AirData, labels.SimInfo, labels.Engines, labels.SimFailures}

// failureRows are the failures in the order shown, with their titles.
var failureRows = []struct {
	name, title string
}{
	{"ENGINE", "Engine"},
	{"VACUUM", "Vacuum pump"},
	{"PITOT", "Pitot tube blocked"},
	{"STATIC", "Static port blocked"},
	{"ELECTRICAL", "Electrical system"},
	{"GPS_SBAS", "GPS: SBAS lost (approach downgrades)"},
	{"GPS_INTEGRITY", "GPS: integrity lost"},
}

// simPanel finds the sim panel, or false when no simulator is connected.
func simPanel(port bus.Port) (bus.PanelInfo, bool) {
	for _, pi := range port.Directory().List() {
		if pi.Confirmed && pi.HasRole("sim") {
			return pi, true
		}
	}
	return bus.PanelInfo{}, false
}

func hasCap(pi bus.PanelInfo, c string) bool {
	if pi.Desc == nil {
		return false
	}
	for _, x := range pi.Desc.Caps {
		if x == c {
			return true
		}
	}
	return false
}

// aircraftNow is the aircraft's state from the bus.
type aircraftNow struct {
	ok             bool
	pos            geo.LatLon
	altFt, iasKt   float64
	hdgMag, magVar float64
	engines        int
	paused         bool
	failures       labels.SimFailuresRec
}

func (p *Panel) now(port bus.Port) aircraftNow {
	var a aircraftNow
	if s, ok := port.Latest(labels.GPSPosition, 0); ok {
		g := labels.DecodeGPSPosition(s.Rec)
		a.ok, a.pos, a.altFt = true, geo.LatLon{Lat: g.Lat, Lon: g.Lon}, float64(g.AltFt)
	}
	if s, ok := port.Latest(labels.AirData, 0); ok {
		d := labels.DecodeAirData(s.Rec)
		a.iasKt = float64(d.IAS)
		if d.AltIndFt != 0 {
			a.altFt = float64(d.AltIndFt)
		}
	}
	if s, ok := port.Latest(labels.Attitude, 0); ok {
		a.hdgMag = float64(labels.DecodeAttitude(s.Rec).HeadingMag)
	}
	if s, ok := port.Latest(labels.SimInfo, 0); ok {
		si := labels.DecodeSimInfo(s.Rec)
		a.magVar, a.paused = float64(si.MagVar), si.Paused
	}
	a.engines = 1
	if s, ok := port.Latest(labels.Engines, 0); ok && len(s.Items()) > 0 {
		a.engines = min(len(s.Items()), 4)
	}
	if s, ok := port.Latest(labels.SimFailures, 0); ok {
		a.failures = labels.DecodeSimFailures(s.Rec)
	}
	return a
}

// magVarAt is the magnetic variation at a position: from the navigation
// data when this host has it, else the simulator's at the aircraft.
func (p *Panel) magVarAt(pos geo.LatLon, fallback float64) float64 {
	if p.env != nil && p.env.DB != nil {
		return navbus.MagVarAt(p.env.DB, pos)
	}
	return fallback
}

// simSection writes the simulator controls, or nothing when no simulator
// with them is connected.
func (p *Panel) simSection(w http.ResponseWriter, port bus.Port) {
	sp, ok := simPanel(port)
	canPos := ok && hasCap(sp, navbus.CapSimPosition)
	canPause := ok && hasCap(sp, navbus.CapSimPause)
	var fails []string
	for _, f := range failureRows {
		if ok && hasCap(sp, navbus.CapSimFailurePrefix+strings.ToLower(f.name)) {
			fails = append(fails, f.name)
		}
	}
	if !canPos && !canPause && len(fails) == 0 {
		fmt.Fprint(w, `<h2>Aircraft</h2><p class=muted>Aircraft position and failures are available when a simulator is connected.</p>`)
		return
	}
	a := p.now(port)
	fmt.Fprintf(w, `<h2>Aircraft <small>%s</small></h2>`, html.EscapeString(sp.Desc.Impl))
	// the pause button sits beside Move aircraft, or alone without it
	pause := ""
	if canPause {
		pause = `<button formaction="pause" name=paused value=true>Pause simulator</button>`
		if a.paused {
			pause = `<button formaction="pause" name=paused value=false>Resume simulator</button> <span class=fail>PAUSED</span>`
		}
	}
	if !canPos && canPause {
		fmt.Fprintf(w, `<form method=post action="pause">%s</form>`, pause)
	}
	if canPos {
		f := func(v float64, prec int) string { return strconv.FormatFloat(v, 'f', prec, 64) }
		// the aircraft's state, until the form is first sent; after that
		// what the instructor sent, so a move can be repeated or adjusted
		v := url.Values{"brg": {"0"}, "dist": {"0"}}
		hdgNow := ""
		if a.ok {
			v.Set("lat", f(a.pos.Lat, 5))
			v.Set("lon", f(a.pos.Lon, 5))
			v.Set("alt", f(math.Round(a.altFt/100)*100, 0))
			v.Set("ias", f(math.Round(a.iasKt), 0))
			hdgNow = f(geo.Norm360(math.Round(a.hdgMag)), 0)
		}
		p.mu.Lock()
		if p.moveForm != nil {
			v = p.moveForm
		}
		p.mu.Unlock()
		e := func(name string) string { return html.EscapeString(v.Get(name)) }
		fmt.Fprintf(w, `<h3>Position</h3><form method=post action="position" class=pos>
<p class=muted>Place the aircraft from a waypoint (bearing and distance from it), or at a latitude and longitude when no waypoint is given.
With no heading it flies toward the waypoint, or keeps its heading.</p>
<label>Waypoint <input name=ident size=7 placeholder="YSBK" value="%s"></label>
<label>Bearing from it °M <input name=brg size=4 value="%s"></label>
<label>Distance NM <input name=dist size=4 value="%s"></label><br>
<label>Latitude <input name=lat size=10 value="%s"></label>
<label>Longitude <input name=lon size=10 value="%s"></label><br>
<label>Altitude ft <input name=alt size=6 value="%s"></label>
<label>Heading °M <input name=hdg size=4 placeholder="%s" value="%s"></label>
<label>Airspeed kt <input name=ias size=4 value="%s"></label>
<button>Move aircraft</button> %s</form>`, e("ident"), e("brg"), e("dist"), e("lat"), e("lon"), e("alt"),
			html.EscapeString(hdgNow), e("hdg"), e("ias"), pause)
	}
	if len(fails) > 0 {
		fmt.Fprint(w, `<h3>Failures</h3><table><tr><th>System</th><th>State</th><th></th></tr>`)
		btn := func(name string, idx int, failed bool, text string) string {
			num, _ := labels.SimFailureByName(name)
			return fmt.Sprintf(`<form method=post action="simfail"><input type=hidden name=failure value=%d><input type=hidden name=index value=%d><input type=hidden name=failed value=%t><button>%s</button></form>`, num, idx, failed, text)
		}
		row := func(name, title string, idx int) {
			num, _ := labels.SimFailureByName(name)
			st, cls, b := "working", "ok", btn(name, idx, true, "fail")
			if a.failures.Has(num, uint8(idx)) {
				st, cls, b = "FAILED", "fail", btn(name, idx, false, "restore")
			}
			fmt.Fprintf(w, `<tr><td>%s</td><td class=%s>%s</td><td>%s</td></tr>`, html.EscapeString(title), cls, st, b)
		}
		for _, f := range failureRows {
			if !slices.Contains(fails, f.name) {
				continue
			}
			if f.name == "ENGINE" {
				for i := 1; i <= a.engines; i++ {
					t := f.title
					if a.engines > 1 {
						t += " " + strconv.Itoa(i)
					}
					row(f.name, t, i)
				}
				continue
			}
			row(f.name, f.title, 0)
		}
		fmt.Fprint(w, `</table>`)
	}
}

// moveWait is how long a move (SIM_POSITION) may take to be answered: more
// than the 45 s the X-Plane connection gives its web API to load the flight.
const moveWait = 50 * time.Second

// errNoSim is returned when no sim panel is on the bus.
var errNoSim = errors.New("no simulator is connected")

// simCommand sends a command to the sim panel.
func (p *Panel) simCommand(id labels.Cmd, rec []byte) error {
	p.mu.Lock()
	port, ctx := p.port, p.ctx
	p.mu.Unlock()
	if port == nil {
		return bus.ErrNotReady
	}
	sp, ok := simPanel(port)
	if !ok {
		return errNoSim
	}
	wait := 3 * time.Second
	if id == labels.CmdSimPosition {
		// X-Plane answers a move once it has loaded the new flight, about
		// 20 s later (xplane SetPosition): the move must not be reported as
		// failed before then
		wait = moveWait
	}
	cctx, cancel := context.WithTimeout(ctx, wait)
	defer cancel()
	r, err := port.Command(cctx, bus.To(sp.Addr), id, rec)
	if err != nil {
		return err
	}
	switch r.Status {
	case labels.StatusOK:
		return nil
	case labels.StatusUnsupported:
		return errors.New("the simulator does not support this")
	}
	if len(r.Rec) > 0 {
		return errors.New(string(r.Rec))
	}
	return fmt.Errorf("the simulator refused it (status %d)", r.Status)
}

// PositionRequest is what the position form asks for. Ident, when set,
// places the aircraft BrgMag and DistNM from that waypoint; otherwise at
// Lat, Lon. A NaN HdgMag means toward the waypoint, or the present heading.
type PositionRequest struct {
	Ident          string
	BrgMag, DistNM float64
	Lat, Lon       float64
	AltFt          float64
	HdgMag         float64
	IASKt          float64
}

// Resolve turns a request into the SIM_POSITION command.
func (p *Panel) Resolve(q PositionRequest, a aircraftNow) (labels.SimPositionCmd, error) {
	pos := geo.LatLon{Lat: q.Lat, Lon: q.Lon}
	var wpt *navdb.Waypoint
	if q.Ident != "" {
		if p.env == nil || p.env.DB == nil {
			return labels.SimPositionCmd{}, errors.New("this host has no navigation data to find " + q.Ident)
		}
		ref := a.pos
		if !a.ok {
			ref = pos
		}
		found := p.env.DB.Find(strings.ToUpper(q.Ident), ref)
		if len(found) == 0 {
			return labels.SimPositionCmd{}, fmt.Errorf("waypoint %s not found", strings.ToUpper(q.Ident))
		}
		wpt = found[0]
		mv := p.magVarAt(wpt.Pos, a.magVar)
		if wpt.HasMagVar() {
			mv = wpt.MagVar
		}
		pos = wpt.Pos
		if q.DistNM > 0 {
			pos = geo.Destination(wpt.Pos, geo.Norm360(q.BrgMag+mv), q.DistNM)
		}
	}
	if math.IsNaN(pos.Lat) || math.IsNaN(pos.Lon) || math.Abs(pos.Lat) > 90 || math.Abs(pos.Lon) > 180 {
		return labels.SimPositionCmd{}, errors.New("give a waypoint, or a latitude and longitude")
	}
	if math.IsNaN(q.AltFt) || q.AltFt < -1000 || q.AltFt > 50000 {
		return labels.SimPositionCmd{}, errors.New("altitude must be between -1000 and 50000 ft")
	}
	mv := p.magVarAt(pos, a.magVar)
	var hdgTrue float64
	switch {
	case !math.IsNaN(q.HdgMag):
		hdgTrue = q.HdgMag + mv
	case wpt != nil && q.DistNM > 0:
		hdgTrue = geo.Bearing(pos, wpt.Pos) // inbound
	default:
		hdgTrue = a.hdgMag + a.magVar
	}
	ias := q.IASKt
	if math.IsNaN(ias) || ias < 0 {
		ias = 0
	}
	return labels.SimPositionCmd{Lat: pos.Lat, Lon: pos.Lon, AltFt: float32(q.AltFt), HeadingTrue: float32(geo.Norm360(hdgTrue)), IASKt: float32(ias)}, nil
}

// num parses a form number; empty or bad is NaN.
func num(r *http.Request, name string) float64 {
	v, err := strconv.ParseFloat(strings.TrimSpace(r.FormValue(name)), 64)
	if err != nil {
		return math.NaN()
	}
	return v
}

func (p *Panel) handlePosition(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	p.mu.Lock()
	port := p.port
	p.mu.Unlock()
	if port == nil {
		http.Error(w, bus.ErrNotReady.Error(), http.StatusServiceUnavailable)
		return
	}
	p.keepMoveForm(r)
	q := PositionRequest{Ident: strings.TrimSpace(r.FormValue("ident")), BrgMag: num(r, "brg"), DistNM: num(r, "dist"),
		Lat: num(r, "lat"), Lon: num(r, "lon"), AltFt: num(r, "alt"), HdgMag: num(r, "hdg"), IASKt: num(r, "ias")}
	if math.IsNaN(q.BrgMag) {
		q.BrgMag = 0
	}
	if math.IsNaN(q.DistNM) || q.DistNM < 0 {
		q.DistNM = 0
	}
	a := p.now(port)
	cmd, err := p.Resolve(q, a)
	if err == nil {
		err = p.simCommand(labels.CmdSimPosition, cmd.Append(nil))
	}
	if err != nil {
		p.flash("Not moved: " + err.Error())
	} else {
		to := geo.LatLon{Lat: cmd.Lat, Lon: cmd.Lon}
		hdgMag := geo.Norm360(float64(cmd.HeadingTrue) - p.magVarAt(to, a.magVar))
		p.flash(fmt.Sprintf("Aircraft moved to %.4f %.4f, %.0f ft, heading %03.0f°M.", cmd.Lat, cmd.Lon, cmd.AltFt, hdgMag))
		// show the new position on the page that follows
		p.waitFor(port, func(a aircraftNow) bool { return a.ok && geo.Distance(a.pos, to) < 1 })
	}
	backToPage(w)
}

func (p *Panel) handlePause(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	p.keepMoveForm(r)
	paused := r.FormValue("paused") == "true"
	err := p.simCommand(labels.CmdSimPause, labels.SimPauseCmd{Paused: paused}.Append(nil))
	switch {
	case err != nil:
		p.flash("Not changed: " + err.Error())
	case paused:
		p.flash("Simulator paused.")
	default:
		p.flash("Simulator resumed.")
	}
	if err == nil {
		p.mu.Lock()
		port := p.port
		p.mu.Unlock()
		p.waitFor(port, func(a aircraftNow) bool { return a.paused == paused })
	}
	backToPage(w)
}

// moveFields are the position form's inputs.
var moveFields = []string{"ident", "brg", "dist", "lat", "lon", "alt", "hdg", "ias"}

// keepMoveForm remembers what the position form sent, to show it again.
// The pause button is in the same form, so a pause sends it too; a form
// without the fields (the pause button alone) leaves it as it was.
func (p *Panel) keepMoveForm(r *http.Request) {
	if err := r.ParseForm(); err != nil {
		return
	}
	v, any := url.Values{}, false
	for _, k := range moveFields {
		v.Set(k, r.PostForm.Get(k))
		any = any || r.PostForm.Has(k)
	}
	if !any {
		return
	}
	p.mu.Lock()
	p.moveForm = v
	p.mu.Unlock()
}

// settle is how long a handler waits for the bus to show what it changed.
var settle = 1500 * time.Millisecond

// waitFor waits up to settle for the aircraft state to satisfy ok.
func (p *Panel) waitFor(port bus.Port, ok func(aircraftNow) bool) {
	for end := time.Now().Add(settle); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if ok(p.now(port)) {
			return
		}
	}
}

func (p *Panel) handleSimFail(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		http.Error(w, "POST only", http.StatusMethodNotAllowed)
		return
	}
	f, _ := strconv.ParseUint(r.FormValue("failure"), 10, 16)
	idx, _ := strconv.ParseUint(r.FormValue("index"), 10, 8)
	failed := r.FormValue("failed") == "true"
	name, _ := labels.SimFailureNameOf(uint16(f))
	err := p.simCommand(labels.CmdSimFailure, labels.SimFailureCmd{Failure: uint16(f), Index: uint8(idx), Failed: failed}.Append(nil))
	what := strings.ToLower(name)
	if name == "ENGINE" {
		what += " " + strconv.Itoa(int(idx))
	}
	switch {
	case err != nil:
		p.flash(fmt.Sprintf("Not changed (%s): %v", what, err))
	case failed:
		p.flash("Failed: " + what + ".")
	default:
		p.flash("Restored: " + what + ".")
	}
	if err == nil {
		p.mu.Lock()
		port := p.port
		p.mu.Unlock()
		p.waitFor(port, func(a aircraftNow) bool { return a.failures.Has(uint16(f), uint8(idx)) == failed })
	}
	backToPage(w)
}

// backToPage sends the browser back to the station's page after a form.
// The Location stays relative: the app serves the panel under
// /panel/<key>/ with that prefix stripped, so http.Redirect, which makes
// it absolute from the stripped path, would send the browser to "/", the
// list of panels.
func backToPage(w http.ResponseWriter) {
	w.Header().Set("Location", "./")
	w.WriteHeader(http.StatusSeeOther)
}

// flash sets the message shown once at the top of the page.
func (p *Panel) flash(msg string) {
	p.mu.Lock()
	p.msg = msg
	p.mu.Unlock()
}
