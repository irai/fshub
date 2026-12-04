package unit

import (
	"fmt"
	"image"
	"image/color"
	"math"
	"strings"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
)

// ---- Nearest ARTCC, FSS and weather frequencies (PG 3-69, 3-70) ----
//
// The frequencies come from the airports' frequency lists: centre (CNTR,
// CTR, "... CENTER") for ARTCC, FSS or radio (FSS, RDO, "... RADIO") for
// FSS, and ATIS, ASOS and AWOS for weather. Lists update every 30 seconds.

type freqKind int

const (
	freqARTCC freqKind = iota
	freqFSS
	freqWX
)

var freqKindTitles = [...]string{"NRST ARTCC", "NRST FSS", "NRST WX"}

// freqLimits are the list sizes (PG 3-70: ARTCC and FSS 5, weather 25).
var freqLimits = [...]int{5, 5, 25}

// freqMatch reports whether airport frequency f is of kind k.
func freqMatch(k freqKind, f navdb.Frequency) bool {
	t, d := strings.ToUpper(f.Type), strings.ToUpper(f.Desc)
	switch k {
	case freqARTCC:
		return t == "CNTR" || t == "CTR" || t == "ARTCC" || strings.Contains(d, "CENTER") || strings.Contains(d, "CENTRE")
	case freqFSS:
		return t == "FSS" || t == "RDO" || strings.Contains(d, "RADIO") || strings.Contains(d, "FSS")
	case freqWX:
		return t == "ATIS" || t == "ASOS" || t == "AWOS" || strings.HasPrefix(t, "AWOS") || t == "AWIB"
	}
	return false
}

// freqRow is a facility and its frequencies.
type freqRow struct {
	name   string
	apt    *navdb.Waypoint
	disNM  float64
	brg    float64
	freqs  []navdb.Frequency
	region string
}

type nearestFreqPage struct {
	kind   freqKind
	top    int
	scroll dragScroll
	rows   []freqRow
	at     time.Time
	pick   int  // row whose Multiple FREQ window is open, -1 none
	gtn    bool // the GTN's Nearest page layout (drawGTN)
}

func newNearestFreq(k freqKind) *nearestFreqPage { return &nearestFreqPage{kind: k, pick: -1} }

func (p *nearestFreqPage) title() string {
	if p.gtn {
		return gtnFreqTitles[p.kind]
	}
	return freqKindTitles[p.kind]
}

func (p *nearestFreqPage) keys(*Unit) frameKeys {
	if !p.gtn {
		return frameKeys{}
	}
	if p.pick >= 0 {
		return frameKeys{back: &softKey{label: "Back", icon: iconBack, fn: func() { p.pick = -1 }}}
	}
	return frameKeys{right: []*softKey{
		{label: "Up", icon: iconUp, disabled: p.top == 0, fn: func() { p.top-- }},
		{label: "Down", icon: iconDown, disabled: p.top+nrstRows >= len(p.rows), fn: func() { p.top++ }},
	}}
}

const nfRows, nfPitch = 3, 58

func (p *nearestFreqPage) knob(u *Unit, k Knob, n int) {
	p.top = clamp(p.top+n, 0, max(0, len(p.rows)-nfRows))
}

func (p *nearestFreqPage) drag(u *Unit, x, y, dx, dy int) {
	p.top = clamp(p.top-p.scroll.add(dy, nfPitch), 0, max(0, len(p.rows)-nfRows))
}

// update searches again every 30 s (PG 3-70).
func (p *nearestFreqPage) update(u *Unit) {
	if !p.at.IsZero() && u.now().Sub(p.at) < 30*time.Second {
		return
	}
	p.at, p.rows = u.now(), nil
	for _, n := range u.DB.Nearest(u.state.Pos, navdb.Airport, 200, 200, nil) {
		var fs []navdb.Frequency
		for _, f := range n.W.Freqs {
			if freqMatch(p.kind, f) {
				fs = append(fs, f)
			}
		}
		if len(fs) == 0 {
			continue
		}
		row := freqRow{apt: n.W, disNM: n.DistNM, brg: n.BrgTrue, region: n.W.Region}
		if p.kind == freqWX {
			// one row per weather frequency: KSLE ATIS, KSLE ASOS (trainer)
			for _, f := range fs {
				r := row
				r.name, r.freqs = n.W.Ident, []navdb.Frequency{f}
				p.rows = append(p.rows, r)
			}
		} else {
			row.name = facilityName(fs[0], n.W)
			row.freqs = fs
			p.rows = append(p.rows, row)
		}
		if len(p.rows) >= freqLimits[p.kind] {
			p.rows = p.rows[:freqLimits[p.kind]]
			break
		}
	}
}

// facilityName is a centre's or station's name: the frequency description
// without its type word, else the airport's city or name.
func facilityName(f navdb.Frequency, apt *navdb.Waypoint) string {
	d := strings.TrimSpace(f.Desc)
	for _, w := range []string{" CENTER", " CENTRE", " RADIO", " FSS"} {
		if i := strings.Index(strings.ToUpper(d), w); i > 0 {
			d = d[:i]
		}
	}
	if d == "" {
		d = apt.City
	}
	if d == "" {
		d = apt.Name
	}
	return titleCase(d)
}

func titleCase(s string) string {
	ws := strings.Fields(strings.ToLower(s))
	for i, w := range ws {
		ws[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(ws, " ")
}

func freqKHz(f navdb.Frequency) int { return int(f.MHz*1000 + 0.5) }

func (p *nearestFreqPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	if p.gtn {
		p.drawGTN(u, c, r)
		return
	}
	c.Fill(r, black)
	if !u.state.Valid {
		drawCaption(c, r, "No GPS Position", yellow, gfx.Body)
		return
	}
	p.update(u)
	if len(p.rows) == 0 {
		drawCaption(c, r, "None within 200 NM", label, gfx.Body)
		return
	}
	p.top = clamp(p.top, 0, max(0, len(p.rows)-nfRows))
	for i := 0; i < nfRows && p.top+i < len(p.rows); i++ {
		row := p.rows[p.top+i]
		y := r.Min.Y + 2 + i*nfPitch
		rr := image.Rect(r.Min.X+4, y, r.Max.X-4, y+nfPitch-3)
		c.FillRound(rr, 4, black)
		c.RoundRect(rr, 4, 1, keyRim)
		nr := image.Rect(rr.Min.X, rr.Min.Y, rr.Min.X+170, rr.Max.Y)
		if p.kind == freqWX {
			drawKeyFace(c, nr, false)
			c.Text(nr.Min.X+6, nr.Min.Y+3, row.name, white, gfx.Ident)
			c.Text(nr.Min.X+6, nr.Min.Y+31, truncate(row.region, gfx.Label, 120), white, gfx.Label)
			drawIcon(c, iconAirport, image.Rect(nr.Max.X-24, nr.Min.Y+6, nr.Max.X-8, nr.Min.Y+22), false)
			apt := row.apt
			u.hit(nr, func() { u.push(u.wptInfoPage(apt)) })
		} else {
			c.Text(nr.Min.X+6, nr.Min.Y+(nr.Dy()-gfx.LineH(gfx.Body))/2, truncate(row.name, gfx.Body, 160), white, gfx.Body)
		}
		c.VLine(nr.Max.X, rr.Min.Y+4, rr.Max.Y-4, keyRim)
		mx := nr.Max.X + 62
		drawValueUnit(c, mx+8, rr.Min.Y+3, u.fmtDist(row.disNM), u.distU(), white, gfx.Body, 1)
		drawValueUnit(c, mx+14, rr.Min.Y+27, u.fmtAngle(row.brg, magVar(u, row.apt)), u.angleU(), white, gfx.Body, 1)
		if u.state.Valid {
			drawBearingArrow(c, mx-30, rr.Min.Y+38, row.brg-u.state.TrackTrue, cyan)
		}
		fr := image.Rect(rr.Max.X-112, rr.Min.Y+2, rr.Max.X-2, rr.Max.Y-2)
		if len(row.freqs) > 1 {
			idx := p.top + i
			u.drawKey(c, fr, &softKey{label: "Multiple\nFREQ", fn: func() { p.pick = idx }})
			continue
		}
		f := row.freqs[0]
		drawKeyFace(c, fr, false)
		c.TextC(fr.Min.X+fr.Dx()/2, fr.Min.Y+4, fmtCOM(freqKHz(f)), white, gfx.Body)
		if p.kind == freqWX {
			c.TextR(fr.Max.X-6, fr.Max.Y-gfx.LineH(gfx.Label)-2, strings.ToUpper(f.Type), white, gfx.Label)
		}
		k := freqKHz(f)
		u.hit(fr, func() { u.setStby(k) })
	}
	if p.pick >= 0 && p.pick < len(p.rows) {
		p.drawPick(u, c, r, p.rows[p.pick])
	}
}

// drawPick is the Multiple FREQ pop-up (PG 2-34): touch one to load it.
func (p *nearestFreqPage) drawPick(u *Unit, c *gfx.Canvas, r image.Rectangle, row freqRow) {
	wr := image.Rect(r.Min.X+60, r.Min.Y+6, r.Max.X-60, r.Max.Y-6)
	c.FillRound(wr, 6, slateDk)
	c.RoundRect(wr, 6, 1, keyRim)
	u.block(wr)
	c.TextC(wr.Min.X+wr.Dx()/2, wr.Min.Y+3, row.name, white, gfx.Body)
	for i, f := range row.freqs {
		if i == 4 {
			break
		}
		kr := image.Rect(wr.Min.X+10, wr.Min.Y+26+i*34, wr.Max.X-10, wr.Min.Y+56+i*34)
		k := freqKHz(f)
		u.drawKey(c, kr, &softKey{label: fmtCOM(k) + "  " + strings.ToUpper(f.Type), fn: func() { u.setStby(k); p.pick = -1 }})
	}
}

// ---- VCALC (PG 4-3, 4-4) ----

// vcalcSettings are the Vertical Calculator inputs.
type vcalcSettings struct {
	targetFt  int
	aboveWpt  bool // altitude above the target waypoint (airports only)
	vsFpm     int
	offsetNM  float64
	after     bool            // offset after the waypoint
	target    *navdb.Waypoint // nil: the last plan waypoint or the direct-to
	messages  bool            // VCALC advisories on the Messages page
	todSent   bool
	arriveSet bool
}

// defaultVCALC is the trainer's start: 1000 ft above the waypoint, 400 fpm,
// 4 NM before.
func defaultVCALC() vcalcSettings {
	return vcalcSettings{targetFt: 1000, aboveWpt: true, vsFpm: 400, offsetNM: 4, messages: true}
}

// vcalcResult is the calculation at the current position.
type vcalcResult struct {
	ok         bool
	why        string // why not, for the status
	status     string
	vsRequired float64 // fpm, negative descending
	todSec     float64 // time to top of descent, s
}

// vcalcTarget is the target waypoint and the distance along the route to it.
func (u *Unit) vcalcTarget() (*navdb.Waypoint, float64, bool) {
	v := &u.vcalc
	if d := u.Nav.DirectTarget(); d != nil && u.Nav.ActiveIndex() < 0 {
		return d, geo.Distance(u.state.Pos, d.Pos), true
	}
	fp := u.Nav.Plan()
	if fp == nil || len(fp.Waypoints) == 0 {
		return nil, 0, false
	}
	dist := u.distancesAhead(fp)
	idx := len(fp.Waypoints) - 1
	if v.target != nil {
		for i, w := range fp.Waypoints {
			if w == v.target {
				idx = i
			}
		}
	}
	d, ok := dist[idx]
	return fp.Waypoints[idx], d, ok
}

// vcalcCompute works out the descent (PG 4-3): it is inhibited below 35 kt,
// without a flight plan or direct-to, in SUSP, OBS or vectors to final, and
// after the FAF.
func (u *Unit) vcalcCompute() vcalcResult {
	v := &u.vcalc
	switch {
	case !u.state.Valid || u.state.GSKt < 35:
		return vcalcResult{why: "Groundspeed < 35 kt"}
	case u.sol.OBSAnnun != "":
		return vcalcResult{why: "Inhibited (" + u.sol.OBSAnnun + ")"}
	}
	if _, faf := u.Nav.FinalApproach(u.state.Pos); faf && u.Nav.ApproachLoaded() {
		return vcalcResult{why: "Inhibited after FAF"}
	}
	w, dist, ok := u.vcalcTarget()
	if !ok {
		return vcalcResult{why: "No target waypoint"}
	}
	target := float64(v.targetFt)
	if v.aboveWpt && w.Kind == navdb.Airport {
		target += w.ElevFt
	}
	if v.after {
		dist += v.offsetNM
	} else {
		dist -= v.offsetNM
	}
	loss := u.state.AltFt - target
	gs := u.state.GSKt
	res := vcalcResult{ok: true}
	if dist <= 0 || loss <= 100 {
		res.status = "Arriving at target"
		return res
	}
	minutes := dist / gs * 60
	res.vsRequired = -loss / minutes
	descentNM := loss / float64(v.vsFpm) / 60 * gs
	todNM := dist - descentNM
	if todNM > 0 {
		res.todSec = todNM / gs * 3600
		res.status = "Top of descent in " + fmtHMS(time.Duration(res.todSec)*time.Second)
	} else {
		res.status = "Descend to target"
	}
	return res
}

// vcalcMessages posts the VCALC advisories (PG 6-21).
func (u *Unit) vcalcMessages() {
	v := &u.vcalc
	r := u.vcalcCompute()
	if !r.ok {
		v.todSent, v.arriveSet = false, false
		return
	}
	if r.todSec > 0 && r.todSec <= 60 && !v.todSent {
		v.todSent = true
		if v.messages {
			u.msgs = append(u.msgs, "Approaching top of descent.")
		}
	}
	if r.status == "Arriving at target" && !v.arriveSet {
		v.arriveSet = true
		if v.messages {
			u.msgs = append(u.msgs, "Arriving at VCALC target altitude.")
		}
	}
}

type vcalcPage struct{ menu bool }

func (p *vcalcPage) title() string { return "VCALC" }

func (p *vcalcPage) keys(u *Unit) frameKeys {
	return frameKeys{menu: &softKey{label: "Menu", icon: iconMenu, fn: func() { p.menu = !p.menu }}}
}

// geometry (trainer, scaled)
var (
	vcKeys = [3]image.Rectangle{image.Rect(82, 5, 205, 58), image.Rect(214, 5, 337, 58), image.Rect(346, 5, 470, 58)}
	vcOff  = image.Rect(82, 62, 205, 115)
	vcBA   = image.Rect(212, 62, 290, 115)
	vcWpt  = image.Rect(296, 62, 470, 115)
	vcStat = image.Rect(82, 120, 470, 172)
)

func (p *vcalcPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	v := &u.vcalc
	u.valueKey(c, vcKeys[0], "Target ALT", fmt.Sprintf("%d", v.targetFt), "FT", true, func() {
		u.push(newNumPage("Target Altitude", "FT", "", 5, fmt.Sprintf("%d", v.targetFt), func(d string, _ bool) { v.targetFt = atoi(d) }))
	})
	w, _, hasTarget := u.vcalcTarget()
	at := "MSL"
	if v.aboveWpt {
		at = "Above WPT"
	}
	u.valueKey(c, vcKeys[1], "Altitude Type", at, "", true, func() { v.aboveWpt = !v.aboveWpt })
	u.valueKey(c, vcKeys[2], "VS Profile", fmt.Sprintf("%d", v.vsFpm), "FPM", true, func() {
		u.push(newNumPage("VS Profile", "FPM", "", 4, fmt.Sprintf("%d", v.vsFpm), func(d string, _ bool) {
			v.vsFpm = clamp(atoi(d), 100, 9999)
		}))
	})
	u.valueKey(c, vcOff, "Offset", u.fmtDist(v.offsetNM), u.distU(), true, func() {
		u.push(newNumPage("Offset", u.distU(), "", 3, fmt.Sprintf("%.0f", v.offsetNM*u.distK()), func(d string, _ bool) { v.offsetNM = float64(atoi(d)) / u.distK() }))
	})
	ba := "Before"
	if v.after {
		ba = "After"
	}
	// "After" is not offered for the last waypoint (PG 4-4)
	fp := u.Nav.Plan()
	last := fp == nil || len(fp.Waypoints) == 0 || w == fp.Waypoints[len(fp.Waypoints)-1]
	if last {
		v.after = false
		ba = "Before"
	}
	drawCaption(c, vcBA, ba, white, gfx.Ident)
	if !last {
		u.hit(vcBA, func() { v.after = !v.after })
	}
	wt := "None Available"
	if hasTarget {
		wt = w.Ident
	}
	u.valueKey(c, vcWpt, "Target Waypoint", wt, "", hasTarget && fp != nil, func() {
		l := &listPage{heading: "Target Waypoint", sel: -1}
		for i, pw := range fp.Waypoints {
			pw := pw
			if pw == w {
				l.sel = i
			}
			l.items = append(l.items, listItem{text: pw.Ident, fn: func() { v.target = pw }})
		}
		u.push(l)
	})
	c.FillRound(vcStat, 4, black)
	c.RoundRect(vcStat, 4, 1, keyRim)
	c.Text(vcStat.Min.X+8, vcStat.Min.Y+3, "Status", label, gfx.Body)
	c.TextR(vcStat.Max.X-8, vcStat.Min.Y+3, "VS Required", label, gfx.Body)
	res := u.vcalcCompute()
	st, vs := "______", "______"
	if res.ok {
		st = res.status
		if res.vsRequired != 0 {
			vs = fmt.Sprintf("%.0f", math.Round(res.vsRequired/10)*10)
		}
	} else if res.why != "" {
		st = res.why
	}
	c.Text(vcStat.Min.X+8, vcStat.Min.Y+26, truncate(st, gfx.Body, 260), white, gfx.Body)
	drawValueUnit(c, vcStat.Max.X-8, vcStat.Min.Y+26, vs, "FPM", white, gfx.Body, 2)
	if p.menu {
		mr := image.Rect(r.Min.X+80, r.Min.Y+30, r.Max.X-80, r.Min.Y+130)
		c.FillRound(mr, 6, slateDk)
		c.RoundRect(mr, 6, 1, keyRim)
		u.block(mr)
		w := (mr.Dx() - 30) / 2
		u.toggleKey(c, image.Rect(mr.Min.X+10, mr.Min.Y+14, mr.Min.X+10+w, mr.Max.Y-14), "Display\nMessages", v.messages, true,
			func() { v.messages = !v.messages })
		u.drawKey(c, image.Rect(mr.Min.X+20+w, mr.Min.Y+14, mr.Max.X-10, mr.Max.Y-14), &softKey{label: "Restore\nDefaults", fn: func() {
			t := v.target // PG 4-4: excludes Target Waypoint
			*v = defaultVCALC()
			v.target = t
			p.menu = false
		}})
	}
}

// ---- RAIM Prediction (PG 4-12, 4-13) ----
//
// fshub has no satellite almanac, so it cannot predict an outage at a place
// and time. The prediction is the receiver's state when Compute RAIM is
// touched (nav.Integrity.RAIM): available unless the receiver has no
// horizontal bound good for an approach, which is the instructor's "GPS:
// integrity lost" failure. RAIM does not need SBAS, so SBAS lost still
// predicts RAIM available.

type raimPage struct {
	wpt      *navdb.Waypoint
	when     time.Time // arrival, UTC
	computed time.Time // when Compute RAIM was touched, zero none
	avail    bool      // the result, taken when Compute RAIM was touched
}

// compute starts a prediction.
func (p *raimPage) compute(u *Unit) {
	p.computed, p.avail = u.now(), u.state.Integrity.RAIM()
}

// status is the RAIM Status text and whether it is a warning.
func (p *raimPage) status(u *Unit) (string, bool) {
	switch {
	case p.wpt == nil || p.computed.IsZero():
		return "____", false
	case u.now().Sub(p.computed) < 2*time.Second:
		return "Computing", false
	case p.avail:
		return "RAIM Available", false
	}
	return "RAIM Not Available", true
}

func newRAIMPage(u *Unit) *raimPage {
	p := &raimPage{when: u.now().UTC()}
	// default: the destination and the time of arrival there (PG 4-13)
	if fp := u.Nav.Plan(); fp != nil && len(fp.Waypoints) > 0 {
		p.wpt = fp.Waypoints[len(fp.Waypoints)-1]
		if d, ok := u.distancesAhead(fp)[len(fp.Waypoints)-1]; ok && u.state.GSKt > 35 {
			p.when = p.when.Add(time.Duration(d / u.state.GSKt * float64(time.Hour)))
		}
	} else if d := u.Nav.DirectTarget(); d != nil {
		p.wpt = d
	}
	return p
}

func (p *raimPage) title() string        { return "RAIM PRED" }
func (p *raimPage) keys(*Unit) frameKeys { return frameKeys{} }

func (p *raimPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	id := "_____"
	if p.wpt != nil {
		id = p.wpt.Ident
	}
	u.valueKey(c, image.Rect(80, 6, 205, 60), "Waypoint", id, "", true, func() {
		u.push(newKeypad(p.wpt, func(w *navdb.Waypoint) { p.wpt, p.computed = w, time.Time{} }))
	})
	lt := u.localTime(p.when)
	u.valueKey(c, image.Rect(213, 6, 338, 60), "Arrival Date", fmtDate(lt), "", true, func() {
		u.push(&datePage{heading: "Arrival Date", y: lt.Year(), m: int(lt.Month()), d: lt.Day(), enter: func(y, mo, d int) {
			p.when, p.computed = u.fromLocalDate(y, mo, d, lt.Hour(), lt.Minute()), time.Time{}
		}})
	})
	hm, zone := u.clock(p.when)
	u.valueKey(c, image.Rect(346, 6, 471, 60), "Arrival Time", hm, zone, true, func() {
		u.push(newNumPage("Arrival Time", "", "##:##", 0, lt.Format("15:04"), func(d string, _ bool) {
			t := parseHMS(d)
			p.when = u.fromLocalDate(lt.Year(), int(lt.Month()), lt.Day(), int(t.Hours()), int(t.Minutes())%60)
			p.computed = time.Time{}
		}))
	})
	gr := image.Rect(140, 80, 410, 168)
	group(c, gr, "RAIM Status")
	u.drawKey(c, image.Rect(gr.Min.X+8, gr.Min.Y+12, gr.Min.X+128, gr.Max.Y-8), &softKey{label: "Compute\nRAIM", disabled: p.wpt == nil,
		fn: func() { p.compute(u) }})
	st, warn := p.status(u)
	col := white
	if warn {
		col = yellow
	}
	if warn {
		st = "RAIM Not\nAvailable" // too long for one line beside the key
	}
	drawCaption(c, image.Rect(gr.Min.X+130, gr.Min.Y+12, gr.Max.X-4, gr.Max.Y-8), st, col, gfx.Body)
}

// ---- Logs (PG 2-73) ----

type logsPage struct{}

func (p *logsPage) title() string        { return "Logs" }
func (p *logsPage) keys(*Unit) frameKeys { return frameKeys{} }

func (p *logsPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	fillSlate(c, r)
	gr := image.Rect(200, 30, 350, 100)
	group(c, gr, "Export to SD Card")
	// no SD card and no WAAS log in fshub: the key is unavailable
	u.drawKey(c, image.Rect(gr.Min.X+6, gr.Min.Y+10, gr.Max.X-6, gr.Max.Y-6), &softKey{label: "WAAS Diagnostic\nLog", disabled: true})
	c.TextC(r.Min.X+r.Dx()/2, gr.Max.Y+20, "No SD card", label, gfx.Body)
}

// ---- System Status, GPS Status, GDL 88 Status (PG 2-66 to 2-72) ----

type sysStatusPage struct{ db int } // db: 0 none, 1 active, 2 standby window

func (p *sysStatusPage) title() string        { return "Sys Status" }
func (p *sysStatusPage) keys(*Unit) frameKeys { return frameKeys{} }

func (p *sysStatusPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	box := func(b image.Rectangle, caption string, rows [][2]string) {
		if caption != "" {
			group(c, b, caption)
		} else {
			c.RoundRect(b, 4, 1, keyRim)
		}
		for i, rw := range rows {
			y := b.Min.Y + 6 + i*20
			c.Text(b.Min.X+8, y, rw[0], white, gfx.Body)
			c.TextR(b.Max.X-8, y, rw[1], white, gfx.Body)
		}
	}
	box(image.Rect(80, 6, 336, 56), "", [][2]string{{"Serial Number:", "fshub"}, {"System ID:", "______"}})
	box(image.Rect(80, 72, 336, 168), "Software Versions", [][2]string{{"Main Board:", "fshub"}, {"GPS / WAAS:", "Simulator"}, {"COM Board:", "Simulator"}})
	group(c, image.Rect(346, 10, 476, 160), "Database Info")
	u.drawKey(c, image.Rect(354, 22, 468, 84), &softKey{label: "Active", fn: func() { p.db = 1 }})
	u.drawKey(c, image.Rect(354, 92, 468, 152), &softKey{label: "Standby", fn: func() { p.db = 2 }})
	if p.db == 0 {
		return
	}
	wr := image.Rect(r.Min.X+30, r.Min.Y+10, r.Max.X-30, r.Max.Y-10)
	c.FillRound(wr, 6, slateDk)
	c.RoundRect(wr, 6, 1, keyRim)
	u.block(wr)
	if p.db == 1 {
		c.TextC(wr.Min.X+wr.Dx()/2, wr.Min.Y+4, "Active Databases", white, gfx.Body)
		// the navigation database's region, cycle and dates, as on the
		// GTN (PG 2-66); a date is amber when the cycle is not current
		v := u.navVersion()
		effCol, expCol := cycleColors(v.Cycle, u.now())
		rows := []struct {
			l, v string
			col  color.RGBA
		}{
			{"Navigation", "", white},
			{"Region:", v.Region, white},
			{"Cycle:", v.Cycle.String(), white},
			{"Effective:", navdb.FormatDBDate(v.Cycle.Effective()), effCol},
			{"Expires:", navdb.FormatDBDate(v.Cycle.Expires()), expCol},
			{"Terrain:", u.terrainInfo(), white},
		}
		for i, rw := range rows {
			y := wr.Min.Y + 28 + i*20
			c.Text(wr.Min.X+14, y, rw.l, label, gfx.Body)
			c.Text(wr.Min.X+120, y, rw.v, rw.col, gfx.Body)
		}
	} else {
		c.TextC(wr.Min.X+wr.Dx()/2, wr.Min.Y+4, "Standby Databases", white, gfx.Body)
		c.Text(wr.Min.X+14, wr.Min.Y+32, "None", label, gfx.Body)
	}
	u.drawKey(c, image.Rect(wr.Max.X-90, wr.Max.Y-50, wr.Max.X-10, wr.Max.Y-8), &softKey{label: "Close", fn: func() { p.db = 0 }})
}

type gpsStatusPage struct{}

func (p *gpsStatusPage) title() string { return "GPS Status" }

// keys: SBAS opens the SBAS providers.
func (p *gpsStatusPage) keys(u *Unit) frameKeys {
	return frameKeys{menu: &softKey{label: "SBAS", icon: iconRAIM, fn: func() { u.push(&gncSBASPage{}) }}}
}

// gncSBASPage turns the SBAS providers on and off on the GNC, and says
// whether SBAS is in use (the line under the keys is fshub's own). The
// settings are the GTN's (sbasPage): with every provider off the unit
// navigates without SBAS (Unit.receiver).
type gncSBASPage struct{}

func (p *gncSBASPage) title() string        { return "SBAS Providers" }
func (p *gncSBASPage) keys(*Unit) frameKeys { return frameKeys{} }

func (p *gncSBASPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	for i, name := range sbasNames {
		x, y := 100+(i%2)*186, 8+(i/2)*64
		u.toggleKey(c, image.Rect(x, y, x+170, y+56), name, !u.gsys.sbasOff[i], true, func() { u.gsys.sbasOff[i] = !u.gsys.sbasOff[i] })
	}
	fix := u.fix()
	col := yellow
	switch {
	case fix.sbasOK:
		col = green
	case !u.state.Valid || !u.state.Integrity.Known:
		col = dim
	}
	c.TextC(278, 144, fix.sbas, col, gfx.Body)
}

// draw shows what the GPS sensor gives: the solution, position, accuracy
// and phase of flight, and what has failed (gpsfix.go). There is no
// satellite data, so the sky view and signal bars are empty.
func (p *gpsStatusPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	// sky view: horizon and 45° circles, north up
	cx, cy := 126, 46
	c.Ring(cx, cy, 40, 1, white)
	c.Ring(cx, cy, 20, 1, white)
	c.Text(cx-38, cy-42, "N", white, gfx.Label)
	c.TextC(cx, cy+48, "No satellite data", dim, gfx.Label)
	fix := u.fix()
	x := 180
	c.Text(x, 2, "GPS Solution", label, gfx.Body)
	c.Text(x, 20, fix.solution, white, gfx.Ident)
	c.Text(x, 48, "Position", label, gfx.Body)
	if u.state.Valid {
		c.Text(x, 66, geo.FormatLat(u.state.Pos.Lat), white, gfx.Body)
		c.Text(x, 84, geo.FormatLon(u.state.Pos.Lon), white, gfx.Body)
	} else {
		c.Text(x, 66, "__°__.__'", white, gfx.Body)
	}
	c.VLine(332, 6, 100, keyRim)
	for i, f := range [][2]string{{"EPU", fix.epu}, {"HDOP", "_._"}, {"VFOM", fix.vfom}, {"HFOM", fix.hfom}} {
		fx, fy := 342+(i%2)*70, 2+(i/2)*36
		c.Text(fx, fy, f[0], label, gfx.Label)
		c.Text(fx, fy+15, f[1], white, gfx.Label)
	}
	c.Text(342, 74, "Phase of Flight", label, gfx.Label)
	mode := string(u.sol.Mode)
	if mode == "" && u.state.Valid {
		mode = "ENR"
	}
	c.Text(342, 89, mode, green, gfx.Body)
	// signal strength graph
	gr := image.Rect(78, 112, 474, 170)
	c.Rect(gr, keyRim)
	for i := 1; i < 4; i++ {
		c.HLine(gr.Min.X+1, gr.Max.X-2, gr.Min.Y+i*gr.Dy()/4, colorRGBA(40, 44, 50))
	}
	c.TextC(gr.Min.X+gr.Dx()/2, gr.Min.Y+gr.Dy()/2-8, "Simulator GPS: no signal data", dim, gfx.Label)
	if fix.note != "" {
		c.TextC(gr.Min.X+gr.Dx()/2, gr.Min.Y+gr.Dy()/2+8, fix.note, yellow, gfx.Body)
	}
}

type gdlStatusPage struct{ sub int } // 0 none, 1 FIS-B WX status, 2 traffic applications

func (p *gdlStatusPage) title() string        { return "GDL 88 Status" }
func (p *gdlStatusPage) keys(*Unit) frameKeys { return frameKeys{} }

// draw: fshub has no GDL 88, so the versions and uplink are dashed and the
// applications unavailable (PG 2-71, 2-72).
func (p *gdlStatusPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	b1 := image.Rect(80, 14, 330, 72)
	group(c, b1, "GDL88 Versions")
	c.Text(b1.Min.X+8, b1.Min.Y+8, "Main Software Version:", white, gfx.Label)
	c.TextR(b1.Max.X-8, b1.Min.Y+8, "_.__", white, gfx.Label)
	c.Text(b1.Min.X+8, b1.Min.Y+30, "Serial Number:", white, gfx.Label)
	c.TextR(b1.Max.X-8, b1.Min.Y+30, "________", white, gfx.Label)
	b2 := image.Rect(80, 90, 330, 150)
	c.RoundRect(b2, 4, 1, keyRim)
	c.Text(b2.Min.X+8, b2.Min.Y+8, "Last Uplink:", white, gfx.Label)
	c.TextR(b2.Max.X-8, b2.Min.Y+8, "____", white, gfx.Label) // PG 2-71: dashes when offline
	c.Text(b2.Min.X+8, b2.Min.Y+32, "GPS:", white, gfx.Label)
	c.TextR(b2.Max.X-8, b2.Min.Y+32, "________", white, gfx.Label)
	code := u.xpdrCode
	if code == "" {
		code = "____"
	}
	drawKeyFace(c, image.Rect(340, 4, 474, 56), false)
	c.Text(346, 6, "ADS-B", label, gfx.Label)
	c.TextC(407, 22, code, white, gfx.Ident)
	u.drawKey(c, image.Rect(340, 62, 474, 114), &softKey{label: "FIS-B WX\nStatus", fn: func() { p.sub = 1 }})
	u.drawKey(c, image.Rect(340, 120, 474, 172), &softKey{label: "Traffic App\nStatus", fn: func() { p.sub = 2 }})
	if p.sub == 0 {
		return
	}
	wr := image.Rect(r.Min.X+20, r.Min.Y+6, r.Max.X-20, r.Max.Y-6)
	c.FillRound(wr, 6, slateDk)
	c.RoundRect(wr, 6, 1, keyRim)
	u.block(wr)
	var rows []string
	if p.sub == 1 {
		c.TextC(wr.Min.X+wr.Dx()/2, wr.Min.Y+3, "FIS-B WX Status", white, gfx.Body)
		rows = fisbProducts
	} else {
		c.TextC(wr.Min.X+wr.Dx()/2, wr.Min.Y+3, "Traffic Application Status", white, gfx.Body)
		rows = []string{"AIRB", "SURF", "ATAS"}
	}
	for i, s := range rows {
		x, y := wr.Min.X+14+(i%2)*190, wr.Min.Y+28+(i/2)*22
		c.Text(x, y, s, label, gfx.Label)
		c.TextR(x+176, y, "Unavailable", dim, gfx.Label)
	}
	u.drawKey(c, image.Rect(wr.Max.X-90, wr.Max.Y-44, wr.Max.X-10, wr.Max.Y-6), &softKey{label: "Close", fn: func() { p.sub = 0 }})
}
