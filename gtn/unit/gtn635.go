package unit

import (
	"fmt"
	"image"
	"image/color"
	"strings"
	"time"

	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/gns/navdb"
)

// ---- GTN 635 model ----
//
// The GTN 635 is the GTN 625 with a VHF COM radio (GTN 625/635/650 Pilot's
// Guide, section 3; "PG" below). It keeps the GTN's pages and frame. What
// differs is here:
//
//   - the right column: the COM window (active frequency above standby) in
//     place of the two data fields. Touch the active window to flip-flop,
//     the standby window for the COM Standby keypad (PG 3.3; trainer Home
//     page, PG figure 8-1);
//   - the right knobs tune the standby frequency on every page that does
//     not use them for data entry, and the hint reads "Com Freq" (trainer
//     Home page). The standby is cyan while the knobs tune it (trainer, PG
//     figure 8-1). A push highlights it (PG 3.3), holding the small knob
//     flip-flops (CRG "Frequency Flip/Flop");
//   - the volume knob: turn for the COM volume, shown as a bar graph for a
//     few seconds (PG 3.1); push to override the squelch, "SQ" in the COM
//     window (PG 3.2); hold for 121.50 (PG 3.3.4). "Com Vol / Psh Sq" is
//     written above the Menu key (trainer);
//   - the COM Standby keypad (PG 3.3, 3.3.2, 3.4), the Find COM Frequencies
//     pages (PG 3.3.1) and user frequencies (PG 3.3.3).
//
// The COM radio state itself (comState) is shared with the GNC 355.

// gtn635Geom is the GTN layout with the COM window in the right column
// (trainer Home page, scaled to 600 x 266).
var gtn635Geom = func() geometry {
	g := gtnGeom
	g.comActive = image.Rect(482, 2, 597, 57)
	g.comStby = image.Rect(482, 60, 597, 115)
	return g
}()

// gtnCOMState is the GTN 635's own COM state.
type gtnCOMState struct {
	hiAt  time.Time  // knob turned or pushed: the standby is highlighted
	volAt time.Time  // volume knob turned: the volume bar shows
	users []userFreq // user frequencies (PG 3.3.3)
}

// userFreq is a pilot-named COM frequency.
type userFreq struct {
	name string
	khz  int
}

const (
	// stbyHighlight is how long the standby stays highlighted after a knob
	// action (PG 3.3: "highlighted to indicate that it is active for
	// editing"; the time is not given).
	stbyHighlight = 2 * time.Second
	// volShow is how long the volume bar shows (PG 3.1: "will disappear a
	// few seconds after releasing the Volume knob").
	volShow = 3 * time.Second
	// userFreqMax is the size of the user frequency list (PG 3.3.3).
	userFreqMax = 15
	// userNameMax is the length of a user frequency name (PG figure 3-20
	// shows eight places).
	userNameMax = 8
	// emergencyKHz is the emergency frequency (PG 3.3.4).
	emergencyKHz = 121500
)

func (u *Unit) initGTN635() {
	u.g = &gtn635Geom
	u.com = comState{vol: 60, lookup: true}
}

// knobOnCOM reports whether the right knobs tune the COM standby: they do
// unless the page uses them for data entry (PG 3.3 "The Com window is
// normally active for adjustment").
func (u *Unit) knobOnCOM() bool { return !dataEntry(u.top()) }

// gtnPress handles the GTN 635's own key actions; false lets Press handle
// the key as the GTN 625 does.
func (u *Unit) gtnPress(k Key) bool {
	switch k {
	case KeyVol:
		u.com.sq = !u.com.sq // PG 3.2
		return true
	case KeyPush:
		if u.knobOnCOM() {
			u.gtn.hiAt = u.now() // PG 3.3 step 1
			return true
		}
	}
	return false
}

// gtnHold handles a hold; false lets Hold act as on the GTN 625.
func (u *Unit) gtnHold(k Key) bool {
	switch k {
	case KeyPush:
		u.swapCOM() // CRG "Frequency Flip/Flop"
		return true
	case KeyVol:
		u.emergencyCOM()
		return true
	}
	return false
}

// emergencyCOM makes 121.50 the active frequency (PG 3.3.4). It is tuned
// in standby and transferred, so the previous active frequency ends in
// standby (an fshub choice: the guide does not say).
func (u *Unit) emergencyCOM() {
	if u.com.active == emergencyKHz {
		return
	}
	u.setStby(emergencyKHz)
	u.swapCOM()
}

// gtnTurn turns a knob of the GTN 635.
func (u *Unit) gtnTurn(k Knob, n int) {
	if k == Volume {
		u.setVolume(u.com.vol + n)
		u.gtn.volAt = u.now()
		return
	}
	if !u.knobOnCOM() {
		if kp, ok := u.top().(knobber); ok {
			kp.knob(u, k, n)
		}
		return
	}
	// PG 3.3: large knob MHz, small knob kHz
	u.gtn.hiAt = u.now()
	u.setStby(tuneCOM(u.com.stby, k == Large, n, u.com.spacing833))
}

// ---- frame ----

// drawVolLabel is the volume knob's function, above the Menu key (trainer).
func (u *Unit) drawVolLabel(c *gfx.Canvas) {
	drawCaption(c, image.Rect(leftRect.Min.X, 1, leftRect.Max.X, slotMenu.Min.Y-1), "Com Vol\nPsh Sq", label, gfx.Label)
}

// drawCOM635 is the COM window: the active frequency in green (touch to
// flip-flop) above the standby (touch for the keypad), PG 3.3 and figure
// 3-4. "SQ" shows when the squelch is overridden, "MON" when monitoring
// the standby; the reverse look-up names the station under a frequency
// (PG 3.3.7).
func (u *Unit) drawCOM635(c *gfx.Canvas) {
	a, s := u.g.comActive, u.g.comStby
	com := &u.com
	box := func(r image.Rectangle) {
		c.FillRound(r, 6, black)
		c.RoundRect(r, 6, 1, keyRim)
	}
	value := func(r image.Rectangle, khz int, col, hi color.Color) {
		l := u.comLookup(khz)
		y := r.Min.Y + 17
		if l != "" {
			y = r.Min.Y + 12
		}
		v := navdb.FormatMHz(khz)
		cx := r.Min.X + r.Dx()/2
		if hi != nil {
			w := gfx.TextW(v, gfx.Value)
			c.Fill(image.Rect(cx-w/2-3, y+3, cx+w/2+3, y+gfx.LineH(gfx.Value)-2), hi)
			col = black
		}
		c.TextC(cx, y, v, col, gfx.Value)
		if l != "" {
			c.Text(r.Min.X+6, r.Max.Y-gfx.LineH(gfx.Label), truncate(l, gfx.Label, r.Dx()-10), white, gfx.Label)
		}
	}

	box(a)
	c.Text(a.Min.X+6, a.Min.Y+2, "COM", label, gfx.Label)
	if com.sq {
		c.TextR(a.Max.X-6, a.Min.Y+2, "SQ", green, gfx.Label)
	}
	value(a, com.active, green, nil)
	u.hit(a, u.swapCOM)

	box(s)
	c.Text(s.Min.X+6, s.Min.Y+2, "STBY", label, gfx.Label)
	if com.mon {
		c.TextR(s.Max.X-6, s.Min.Y+2, "MON", green, gfx.Label)
	}
	col := colorT(white)
	var hi color.Color
	if u.knobOnCOM() {
		col = cyan
		if u.now().Sub(u.gtn.hiAt) < stbyHighlight {
			hi = cyan
		}
	}
	value(s, com.stby, col, hi)
	if _, ok := u.top().(*comPage); !ok {
		u.hit(s, func() { u.push(newCOMPage(u)) })
	}

	// the transfer tab between the windows (trainer)
	mx, my := a.Min.X+a.Dx()/2, a.Max.Y+1
	tab := image.Rect(mx-12, my-6, mx+12, my+5)
	c.FillRound(tab, 4, black)
	c.RoundRect(tab, 4, 1, keyRim)
	c.FillPoly([][2]float64{{float64(mx - 3), float64(my - 1)}, {float64(mx + 3), float64(my - 1)}, {float64(mx), float64(my - 5)}}, white)
	c.FillPoly([][2]float64{{float64(mx - 3), float64(my + 1)}, {float64(mx + 3), float64(my + 1)}, {float64(mx), float64(my + 5)}}, white)
}

// volRect635 is where the volume bar shows (not seen on the trainer: placed
// at the top of the main area, below the volume knob).
var volRect635 = image.Rect(70, 3, 172, 52)

// drawVolume635 is the COM volume bar graph (PG 3.1, figure 3-3): the
// percentage and a ramp filled to the level.
func (u *Unit) drawVolume635(c *gfx.Canvas) {
	if u.gtn.volAt.IsZero() || u.now().Sub(u.gtn.volAt) >= volShow {
		return
	}
	r := volRect635
	c.FillRound(r, 5, black)
	c.RoundRect(r, 5, 1, keyRim)
	c.Text(r.Min.X+6, r.Min.Y+2, "COM", white, gfx.Label)
	c.Text(r.Min.X+6, r.Min.Y+14, fmt.Sprintf("%d%%", u.com.vol), cyan, gfx.Body)
	b := image.Rect(r.Min.X+44, r.Min.Y+6, r.Max.X-6, r.Max.Y-6)
	fill := b.Min.X + b.Dx()*u.com.vol/100
	for x := b.Min.X; x < b.Max.X; x++ {
		h := b.Dy() * (x - b.Min.X + 1) / b.Dx()
		col := color.RGBA{90, 92, 98, 255}
		if x < fill {
			col = color.RGBA{30, 170, 210, 255}
		}
		c.VLine(x, b.Max.Y-h, b.Max.Y, col)
	}
	c.TextR(b.Max.X-2, b.Max.Y-gfx.LineH(gfx.Label), "VOL", black, gfx.Label)
}

// ---- COM Standby keypad (PG 3.3, figure 3-5) ----

// geometry (PG figure 3-5, scaled to the screen); the digit keys are the
// GTN numeric keypad's (numpad.go).
var (
	gComXfer  = image.Rect(79, 3, 145, 62)
	gComMon   = image.Rect(152, 3, 218, 62)
	gComEntry = image.Rect(227, 27, 398, 63)
	gComBksp  = image.Rect(406, 3, 470, 62)
)

func (p *comPage) keysGTN(u *Unit) frameKeys {
	fk := frameKeys{
		menu:  &softKey{label: "Find", icon: iconFind, fn: func() { u.push(&gtnFindPage{}) }},
		right: []*softKey{{label: "Enter", fn: func() { p.enter(u) }}},
		hint:  "Com Freq / Psh Enter",
	}
	if p.user != nil {
		fk.menu = nil
	}
	if p.typed != "" || p.user != nil {
		// CRG: "If an entry was started, touch Cancel"
		fk.back = &softKey{label: "Cancel", icon: iconCancel, fn: u.back}
	}
	return fk
}

func (p *comPage) drawGTN(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	if p.user == nil {
		u.drawKey(c, gComXfer, &softKey{label: "\nXFER", fn: func() { p.xfer(u) }})
		drawSwapArrows(c, gComXfer.Min.X+gComXfer.Dx()/2, gComXfer.Min.Y+17)
		u.drawKey(c, gComMon, &softKey{label: "MON", fn: func() { u.com.mon = !u.com.mon }})
		ind := image.Rect(gComMon.Min.X+12, gComMon.Max.Y-9, gComMon.Max.X-12, gComMon.Max.Y-5)
		if u.com.mon {
			c.Fill(ind, green)
		} else {
			c.Fill(ind, colorRGBA(60, 64, 70))
		}
		c.TextC(gComEntry.Min.X+gComEntry.Dx()/2, gComMon.Min.Y+3, "COM Standby", white, gfx.Body)
	} else {
		c.TextR(gComEntry.Min.X-8, gComEntry.Min.Y+(gComEntry.Dy()-gfx.LineH(gfx.Body))/2, "User FREQ", white, gfx.Body)
	}
	p.drawEntry(u, c)
	u.drawKey(c, gComBksp, &softKey{label: "BKSP\n<-", fn: p.backspace})
	for _, d := range []byte("1234567890") {
		ctr := numKeyCentre(d)
		kr := image.Rect(ctr.X-npR, ctr.Y-npR, ctr.X+npR, ctr.Y+npR)
		c.FillRoundGrad(kr, npR, keyTop, keyBot)
		c.RoundRect(kr, npR, 1, keyRim)
		c.TextC(ctr.X, ctr.Y-gfx.LineH(gfx.Value)/2, string(d), white, gfx.Value)
		d := d
		u.hit(kr, func() { p.key(u, d) })
	}
}

// drawEntry is the editing window (PG figures 3-15 to 3-17): before a key is
// touched the whole frequency is highlighted; then the digits typed are
// cyan, the cursor is a cyan block and the autofilled rest is dimmer.
func (p *comPage) drawEntry(u *Unit, c *gfx.Canvas) {
	e := gComEntry
	c.FillRound(e, 3, entryBg)
	s := navdb.FormatMHz(p.value(u))
	if p.value(u) <= 0 {
		s = "___.__"
	}
	w := gfx.TextW(s, gfx.Value)
	tx := e.Min.X + (e.Dx()-w)/2
	ty := e.Min.Y + (e.Dy()-gfx.LineH(gfx.Value))/2
	if p.typed == "" {
		c.Fill(image.Rect(tx-2, ty+3, tx+w+2, ty+gfx.LineH(gfx.Value)-2), cyan)
		c.Text(tx, ty, s, black, gfx.Value)
		return
	}
	// string index of the cursor: digits after the third move past the '.'
	cur := len(p.typed)
	if cur >= 3 {
		cur++
	}
	dimCyan := colorRGBA(20, 120, 140)
	x := tx
	for i := 0; i < len(s); i++ {
		ch := s[i : i+1]
		cw := gfx.TextW(ch, gfx.Value)
		switch {
		case i < cur:
			c.Text(x, ty, ch, cyan, gfx.Value)
		case i == cur && ch != ".":
			c.Fill(image.Rect(x, ty+3, x+cw, ty+gfx.LineH(gfx.Value)-2), cyan)
			c.Text(x, ty, ch, black, gfx.Value)
		default:
			c.Text(x, ty, ch, dimCyan, gfx.Value)
		}
		x += cw
	}
}

// drawSwapArrows draws the transfer symbol: an up and a down arrowhead.
func drawSwapArrows(c *gfx.Canvas, x, y int) {
	fx, fy := float64(x), float64(y)
	c.FillPoly([][2]float64{{fx - 5, fy - 2}, {fx + 5, fy - 2}, {fx, fy - 8}}, white)
	c.FillPoly([][2]float64{{fx - 5, fy + 2}, {fx + 5, fy + 2}, {fx, fy + 8}}, white)
	c.VLine(x, y-4, y+4, white)
}

// leaveCOM closes the COM Standby keypad and the Find pages over it.
func (u *Unit) leaveCOM() {
	for len(u.stack) > 1 {
		switch u.top().(type) {
		case *comPage, *gtnFindPage, *gtnFreqList, *nearestFilterPage, *userFreqPage:
			u.back()
			continue
		}
		return
	}
}

// loadStby puts a frequency the pilot picked from a list into standby and
// returns to the page the keypad was opened from (PG 3.3.1).
func (u *Unit) loadStby(khz int) {
	u.setStby(khz)
	u.leaveCOM()
}

// ---- Find COM Frequencies (PG 3.3.1, figure 3-7) ----

type gtnFindPage struct{}

func (p *gtnFindPage) title() string        { return "Find COM Frequencies" }
func (p *gtnFindPage) keys(*Unit) frameKeys { return frameKeys{} }

var gtnFindKeys = [4]image.Rectangle{
	image.Rect(112, 58, 260, 120), image.Rect(286, 58, 434, 120),
	image.Rect(112, 150, 260, 212), image.Rect(286, 150, 434, 212),
}

func (p *gtnFindPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	drawListTitle(c, r, "Find COM Frequencies")
	for i, k := range []struct {
		s    string
		list listKind
	}{{"Recent", listRecent}, {"Nearest", listNearest}, {"Flight Plan", listFPL}, {"User", listUser}} {
		list := k.list
		u.drawKey(c, gtnFindKeys[i], &softKey{label: k.s, fn: func() { u.push(&gtnFreqList{kind: list, pick: -1}) }})
	}
}

// drawListTitle is the title of the Find pages: a magnifier and the name at
// the top left (PG figures 3-7 to 3-14).
func drawListTitle(c *gfx.Canvas, r image.Rectangle, s string) {
	drawIcon(c, iconFind, image.Rect(r.Min.X+8, r.Min.Y+3, r.Min.X+26, r.Min.Y+21), false)
	c.Text(r.Min.X+32, r.Min.Y+4, s, white, gfx.Body)
}

// ---- frequency lists ----

type listKind int

const (
	listRecent listKind = iota
	listNearest
	listFPL
	listUser
)

// nearest filter (PG 3.3.1.2, figure 3-11)
const (
	filterAirport = iota
	filterFSS
	filterARTCC
)

var filterNames = [...]string{"Airport", "FSS", "ARTCC"}

// gtnFreqList is one of the Find lists: recent frequencies (PG figure 3-8),
// the nearest airports, FSS or ARTCC (3-9, 3-11), the flight plan's
// airports (3-14) or the user frequencies (3-23).
type gtnFreqList struct {
	kind   listKind
	filter int
	top    int
	scroll dragScroll
	pick   int // row whose Multiple FREQ window is open, -1 none
}

func (p *gtnFreqList) title() string {
	switch p.kind {
	case listRecent:
		return "Recent COM FREQs"
	case listNearest:
		if p.filter == filterAirport {
			return "Nearest Airport COM FREQs"
		}
		return "Nearest " + filterNames[p.filter] + " COM FREQs"
	case listFPL:
		return "Flight Plan COM FREQs"
	}
	return "User COM FREQs"
}

const freqRows, freqPitch = 3, 72

// rows is the list's rows; user lists have the Add key first.
func (p *gtnFreqList) rows(u *Unit) []freqRow {
	var out []freqRow
	addApt := func(w *navdb.Waypoint) {
		var fs []navdb.Frequency
		for _, f := range w.Freqs {
			if k := f.COMKHz(); k != 0 {
				fs = append(fs, f)
			}
		}
		if len(fs) == 0 {
			return
		}
		row := freqRow{name: w.Ident, apt: w, freqs: fs}
		if u.state.Valid {
			row.disNM, row.brg = geo.Distance(u.state.Pos, w.Pos), geo.Bearing(u.state.Pos, w.Pos)
		}
		out = append(out, row)
	}
	switch p.kind {
	case listRecent:
		for _, k := range u.com.recent {
			out = append(out, freqRow{freqs: []navdb.Frequency{{MHz: float64(k) / 1000}}})
		}
	case listNearest:
		switch p.filter {
		case filterAirport:
			for _, n := range u.nearest.List(navdb.Airport) {
				addApt(n.W)
			}
		default:
			k := freqFSS
			if p.filter == filterARTCC {
				k = freqARTCC
			}
			nf := newNearestFreq(k)
			nf.update(u)
			out = nf.rows
		}
	case listFPL:
		if fp := u.Nav.Plan(); fp != nil {
			seen := map[*navdb.Waypoint]bool{}
			for _, w := range fp.Waypoints {
				if w.Kind == navdb.Airport && !seen[w] {
					seen[w] = true
					addApt(w)
				}
			}
		}
	case listUser:
		for _, f := range u.gtn.users {
			out = append(out, freqRow{name: f.name, freqs: []navdb.Frequency{{MHz: float64(f.khz) / 1000}}})
		}
	}
	return out
}

// shown is the number of rows on screen: the user list's Add key takes one.
func (p *gtnFreqList) shown() int {
	if p.kind == listUser {
		return freqRows - 1
	}
	return freqRows
}

func (p *gtnFreqList) keys(u *Unit) frameKeys {
	n := len(p.rows(u))
	fk := frameKeys{right: []*softKey{
		{label: "Up", icon: iconUp, disabled: p.top == 0, fn: func() { p.top-- }},
		{label: "Down", icon: iconDown, disabled: p.top+p.shown() >= n, fn: func() { p.top++ }},
	}}
	if p.kind == listNearest {
		fk.menu = &softKey{label: "Filter", icon: iconNearest, fn: func() { u.push(&nearestFilterPage{list: p}) }}
	}
	return fk
}

func (p *gtnFreqList) drag(u *Unit, x, y, dx, dy int) {
	p.top = clamp(p.top-p.scroll.add(dy, freqPitch), 0, max(0, len(p.rows(u))-p.shown()))
}

func (p *gtnFreqList) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	drawListTitle(c, r, p.title())
	rows := p.rows(u)
	y := r.Min.Y + 26
	if p.kind == listUser {
		ar := image.Rect(r.Min.X+40, y, r.Max.X-40, y+freqPitch-14)
		u.drawKey(c, ar, &softKey{label: "Add User Frequency", disabled: len(u.gtn.users) >= userFreqMax, fn: func() {
			u.push(newUserFreqPage(-1, userFreq{}))
		}})
		y += freqPitch - 8
	}
	if len(rows) == 0 {
		msg := "No frequencies"
		switch {
		case p.kind == listUser:
			msg = "No user frequencies"
		case p.kind == listNearest && !u.state.Valid:
			msg = "No GPS Position"
		}
		drawCaption(c, image.Rect(r.Min.X, y, r.Max.X, r.Max.Y-20), msg, white, gfx.Body)
		return
	}
	p.top = clamp(p.top, 0, max(0, len(rows)-p.shown()))
	for i := 0; i < p.shown() && p.top+i < len(rows); i++ {
		rr := image.Rect(r.Min.X+6, y+i*freqPitch, r.Max.X-10, y+(i+1)*freqPitch-4)
		idx := p.top + i
		switch p.kind {
		case listRecent:
			p.drawRecentRow(u, c, rr, rows[idx])
		case listUser:
			p.drawUserRow(u, c, rr, idx)
		default:
			p.drawFacilityRow(u, c, rr, rows[idx], idx)
		}
	}
	// scroll bar
	if n := len(rows); n > p.shown() {
		tr := image.Rect(r.Max.X-6, y, r.Max.X-4, y+p.shown()*freqPitch-4)
		c.Fill(tr, colorRGBA(60, 70, 80))
		h := tr.Dy() * p.shown() / n
		ty := tr.Min.Y + (tr.Dy()-h)*p.top/max(1, n-p.shown())
		c.Fill(image.Rect(tr.Min.X, ty, tr.Max.X, ty+h), label)
	}
	if p.pick >= 0 && p.pick < len(rows) {
		p.drawPick(u, c, r, rows[p.pick])
	}
}

// drawRecentRow is a frequency key centred in the row (PG figure 3-8).
func (p *gtnFreqList) drawRecentRow(u *Unit, c *gfx.Canvas, rr image.Rectangle, row freqRow) {
	k := row.freqs[0].KHz()
	cx := rr.Min.X + rr.Dx()/2
	kr := image.Rect(cx-70, rr.Min.Y+4, cx+70, rr.Max.Y-4)
	u.drawKey(c, kr, &softKey{label: navdb.FormatMHz(k), fn: func() { u.loadStby(k) }})
}

// drawUserRow is a user frequency: its name, the frequency key and Edit
// (PG figure 3-23).
func (p *gtnFreqList) drawUserRow(u *Unit, c *gfx.Canvas, rr image.Rectangle, i int) {
	f := u.gtn.users[i]
	c.FillRound(rr, 6, black)
	c.RoundRect(rr, 6, 1, keyRim)
	c.Text(rr.Min.X+10, rr.Min.Y+(rr.Dy()-gfx.LineH(gfx.Body))/2, f.name, white, gfx.Body)
	fr := image.Rect(rr.Max.X-200, rr.Min.Y+6, rr.Max.X-90, rr.Max.Y-6)
	k := f.khz
	u.drawKey(c, fr, &softKey{label: navdb.FormatMHz(k), fn: func() { u.loadStby(k) }})
	er := image.Rect(rr.Max.X-84, rr.Min.Y+6, rr.Max.X-6, rr.Max.Y-6)
	u.drawKey(c, er, &softKey{label: "Edit", fn: func() { u.push(newUserFreqPage(i, f)) }})
}

// drawFacilityRow is an airport (ident, name and symbol), its distance and
// bearing, and its frequency or a Multiple FREQ key (PG figures 3-9, 3-14);
// FSS and ARTCC rows show the facility's name.
func (p *gtnFreqList) drawFacilityRow(u *Unit, c *gfx.Canvas, rr image.Rectangle, row freqRow, idx int) {
	c.FillRound(rr, 6, black)
	c.RoundRect(rr, 6, 1, keyRim)
	nr := image.Rect(rr.Min.X, rr.Min.Y, rr.Min.X+170, rr.Max.Y)
	if row.apt != nil && p.filter == filterAirport {
		drawKeyFace(c, nr, false)
		c.Text(nr.Min.X+7, nr.Min.Y+5, row.apt.Ident, white, gfx.Ident)
		c.Text(nr.Min.X+7, nr.Min.Y+38, truncate(row.apt.Name, gfx.Label, nr.Dx()-12), white, gfx.Label)
		drawIcon(c, iconAirport, image.Rect(nr.Max.X-26, nr.Min.Y+8, nr.Max.X-8, nr.Min.Y+26), false)
		apt := row.apt
		u.hit(nr, func() { u.push(u.wptInfoPage(apt)) })
	} else {
		c.Text(nr.Min.X+7, nr.Min.Y+(nr.Dy()-gfx.LineH(gfx.Body))/2, truncate(row.name, gfx.Body, nr.Dx()-12), white, gfx.Body)
	}
	if u.state.Valid {
		mx := nr.Max.X + 62
		drawValueUnit(c, mx+8, rr.Min.Y+6, u.fmtDist(row.disNM), u.distU(), white, gfx.Body, 1)
		drawValueUnit(c, mx+14, rr.Min.Y+32, u.fmtAngle(row.brg, magVar(u, row.apt)), "°", white, gfx.Body, 1)
		drawBearingArrow(c, mx-30, rr.Min.Y+42, row.brg-u.state.TrackTrue, cyan)
	}
	fr := image.Rect(rr.Max.X-112, rr.Min.Y+5, rr.Max.X-5, rr.Max.Y-5)
	if len(row.freqs) > 1 {
		u.drawKey(c, fr, &softKey{label: "Multiple\nFREQ", fn: func() { p.pick = idx }})
		return
	}
	k := row.freqs[0].KHz()
	u.drawKey(c, fr, &softKey{label: navdb.FormatMHz(k), fn: func() { u.loadStby(k) }})
	if t := row.freqs[0].Type; t != "" {
		c.TextR(fr.Max.X-6, fr.Max.Y-gfx.LineH(gfx.Label)-2, strings.ToUpper(t), white, gfx.Label)
	}
}

// drawPick is the "<ident> Frequencies" window: each frequency's name and a
// key that loads it (PG figure 3-10).
func (p *gtnFreqList) drawPick(u *Unit, c *gfx.Canvas, r image.Rectangle, row freqRow) {
	wr := image.Rect(r.Min.X+40, r.Min.Y+4, r.Max.X-40, r.Max.Y-4)
	c.FillRound(wr, 6, slateDk)
	c.RoundRect(wr, 6, 1, keyRim)
	u.block(r)
	u.hit(image.Rect(r.Min.X, r.Min.Y, wr.Min.X, r.Max.Y), func() { p.pick = -1 })
	u.hit(image.Rect(wr.Max.X, r.Min.Y, r.Max.X, r.Max.Y), func() { p.pick = -1 })
	title := row.name + " Frequencies"
	if row.apt != nil {
		title = row.apt.Ident + " Frequencies"
	}
	c.TextC(wr.Min.X+wr.Dx()/2, wr.Min.Y+3, title, white, gfx.Body)
	for i, f := range row.freqs {
		if i == 3 {
			break // the GTN scrolls; three fit
		}
		rr := image.Rect(wr.Min.X+8, wr.Min.Y+26+i*70, wr.Max.X-8, wr.Min.Y+92+i*70)
		c.FillRound(rr, 6, black)
		c.RoundRect(rr, 6, 1, keyRim)
		c.Text(rr.Min.X+10, rr.Min.Y+(rr.Dy()-gfx.LineH(gfx.Ident))/2, freqName(f.Type), white, gfx.Ident)
		k := f.KHz()
		u.drawKey(c, image.Rect(rr.Max.X-110, rr.Min.Y+5, rr.Max.X-5, rr.Max.Y-5), &softKey{label: navdb.FormatMHz(k), fn: func() {
			p.pick = -1
			u.loadStby(k)
		}})
	}
}

// ---- Select Nearest List (PG figure 3-11) ----

type nearestFilterPage struct{ list *gtnFreqList }

func (p *nearestFilterPage) title() string        { return "Select Nearest List" }
func (p *nearestFilterPage) keys(*Unit) frameKeys { return frameKeys{} }

func (p *nearestFilterPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+4, "Select Nearest List", white, gfx.Body)
	for i, name := range filterNames {
		kr := image.Rect(r.Min.X+40, r.Min.Y+28+i*72, r.Max.X-40, r.Min.Y+92+i*72)
		sel := i == p.list.filter
		if sel {
			c.FillRoundGrad(kr, 5, colorRGBA(40, 150, 165), colorRGBA(20, 100, 115))
			c.RoundRect(kr, 5, 1, keyRim)
			drawCaption(c, kr, name, white, gfx.Body)
		} else {
			drawKeyFace(c, kr, false)
			drawCaption(c, kr, name, white, gfx.Body)
		}
		i := i
		u.hit(kr, func() {
			p.list.filter, p.list.top, p.list.pick = i, 0, -1
			u.back()
		})
	}
}

// ---- user frequencies (PG 3.3.3, figures 3-20 to 3-24) ----

// userFreqPage adds (index -1) or edits a user frequency.
type userFreqPage struct {
	index int
	f     userFreq
}

func newUserFreqPage(index int, f userFreq) *userFreqPage { return &userFreqPage{index: index, f: f} }

func (p *userFreqPage) title() string {
	if p.index < 0 {
		return "Add User Frequency"
	}
	return "Edit User FREQ: " + p.f.name
}

func (p *userFreqPage) keys(u *Unit) frameKeys {
	return frameKeys{
		back:  &softKey{label: "Cancel", icon: iconCancel, fn: u.back},
		right: []*softKey{{label: "Enter", disabled: p.f.name == "" || p.f.khz == 0, fn: func() { p.save(u) }}},
	}
}

func (p *userFreqPage) save(u *Unit) {
	if p.f.name == "" || p.f.khz == 0 {
		return
	}
	if p.index < 0 {
		if len(u.gtn.users) >= userFreqMax {
			return
		}
		u.gtn.users = append(u.gtn.users, p.f)
	} else if p.index < len(u.gtn.users) {
		u.gtn.users[p.index] = p.f
	}
	u.saveCatalog()
	u.back()
}

func (p *userFreqPage) draw(u *Unit, c *gfx.Canvas, r image.Rectangle) {
	c.Fill(r, black)
	c.TextC(r.Min.X+r.Dx()/2, r.Min.Y+6, p.title(), white, gfx.Body)
	name, freq := p.f.name, navdb.FormatMHz(p.f.khz)
	if name == "" {
		name = strings.Repeat("_", userNameMax)
	}
	if p.f.khz == 0 {
		freq = "___.___"
	}
	nr := image.Rect(r.Min.X+20, r.Min.Y+40, r.Min.X+200, r.Min.Y+100)
	fr := image.Rect(r.Max.X-200, r.Min.Y+40, r.Max.X-20, r.Min.Y+100)
	for _, k := range []struct {
		kr       image.Rectangle
		lbl, val string
		fn       func()
	}{
		{nr, "Name", name, func() {
			kp := newTextKeypad(p.f.name, userNameMax, func(s string) { p.f.name = strings.ToUpper(s) })
			kp.heading = "User Frequency Name"
			u.push(kp)
		}},
		{fr, "Frequency", freq, func() {
			cp := &comPage{base: p.f.khz, user: func(khz int) { p.f.khz = khz }}
			u.push(cp)
		}},
	} {
		drawKeyFace(c, k.kr, false)
		c.TextC(k.kr.Min.X+k.kr.Dx()/2, k.kr.Min.Y+5, k.lbl, white, gfx.Label)
		c.TextC(k.kr.Min.X+k.kr.Dx()/2, k.kr.Min.Y+24, k.val, cyan, gfx.Ident)
		u.hit(k.kr, k.fn)
	}
	if p.index >= 0 {
		dr := image.Rect(r.Min.X+r.Dx()/2-70, r.Min.Y+130, r.Min.X+r.Dx()/2+70, r.Min.Y+180)
		u.drawKey(c, dr, &softKey{label: "Delete", fn: func() {
			if p.index < len(u.gtn.users) {
				u.gtn.users = append(u.gtn.users[:p.index], u.gtn.users[p.index+1:]...)
				u.saveCatalog()
			}
			u.back()
		}})
	}
}

// UserFrequencies returns the user frequencies, name and kHz (for tests and
// the web UI).
func (u *Unit) UserFrequencies() map[string]int {
	u.mu.Lock()
	defer u.mu.Unlock()
	out := map[string]int{}
	for _, f := range u.gtn.users {
		out[f.name] = f.khz
	}
	return out
}
