package gi275

import (
	"image"
	"image/color"
	"strconv"
	"time"

	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/garmin/efis"
)

// The ADI's references and alerts (GI 275 PG pp. 40 to 45, 60, 61): the
// Vspeed bugs and the minimum altitude bug the crew sets in ADI Options,
// the trend vectors, selected altitude alerting and the standard rate turn
// bank pointers.

// vspeed is a Vspeed reference the crew can show and adjust (PG p. 42).
// Vle, Vmca and Vyse are not adjustable, and fshub's aircraft profiles
// have none of them.
type vspeed struct {
	name, bug string // the menu's name, the bug's letter
	of        func(efis.Profile) float64
}

// nVspeeds is how many Vspeeds there are.
const nVspeeds = 4

// vspeeds are the adjustable Vspeeds, in the guide's order.
var vspeeds = [nVspeeds]vspeed{
	{"Glide", "G", func(p efis.Profile) float64 { return p.Glide }},
	{"Vx", "X", func(p efis.Profile) float64 { return p.VX }},
	{"Vy", "Y", func(p efis.Profile) float64 { return p.VY }},
	{"Vr", "R", func(p efis.Profile) float64 { return p.VR }},
}

// adiOptionPages adds ADI Options > Airspeeds and Minimums to the menu.
func adiOptionPages() {
	titles["airspeeds"], parents["airspeeds"] = "Airspeeds", optPage(pageADI)
	titles["minimums"], parents["minimums"] = "Minimums", optPage(pageADI)
	all := func(on bool) func(p *Panel, _ state) {
		return func(p *Panel, _ state) {
			p.edit(func(s *settings) {
				for i := range s.vsOn {
					s.vsOn[i] = on
				}
			})
		}
	}
	items := []item{{label: "All On", act: all(true)}, {label: "All Off", act: all(false)}}
	for i, v := range vspeeds {
		// each Vspeed has its page: the bug shown or hidden, and its speed
		// set on the keypad, with the Small knob or with the arrows (PG
		// p. 42, 1.3 Data Entry)
		pg := "vspeed:" + v.name
		titles[pg], parents[pg] = v.name, "airspeeds"
		pages[pg] = []item{
			toggle(v.name+" Bug", func(s *settings) *bool { return &s.vsOn[i] }),
			{label: v.name + " Speed", value: func(st state) string { return strconv.Itoa(int(st.vs[i])) + "KT" },
				adj: func(p *Panel, st state, n int) {
					p.edit(func(s *settings) { s.vsKt[i] = max(20, min(400, st.vs[i]+float64(n))) })
				},
				entry: &entry{digits: 3, min: 20, max: 400, get: func(st state) float64 { return st.vs[i] },
					set: func(p *Panel, _ state, v float64) { p.edit(func(s *settings) { s.vsKt[i] = v }) }}},
		}
		items = append(items, item{label: v.name, open: pg,
			value: func(st state) string {
				return strconv.Itoa(int(st.vs[i])) + "KT " + onOff(st.vsOn[i])
			}})
	}
	items = append(items, item{label: "Restore Defaults", act: func(p *Panel, _ state) {
		p.edit(func(s *settings) { s.vsKt = [nVspeeds]float64{} })
	}})
	pages["airspeeds"] = items
	pages["minimums"] = []item{
		toggle("Alt Min Bug", func(s *settings) *bool { return &s.minOn }),
		// fshub has no radio altimeter: the source is barometric
		{label: "Alt Min Source", value: func(state) string { return "BARO" }, off: func(state) bool { return true }},
		{label: "Alt Min Value", value: func(st state) string { return strconv.Itoa(int(st.minFt)) + "FT" },
			adj: func(p *Panel, _ state, n int) {
				p.edit(func(s *settings) { s.minFt = max(-1000, min(30000, s.minFt+10*float64(n))) })
			},
			entry: &entry{digits: 5, signed: true, min: -1000, max: 30000, get: func(st state) float64 { return st.minFt },
				set: func(p *Panel, _ state, v float64) { p.edit(func(s *settings) { s.minFt = v }) }}},
	}
}

// flashOn is the phase of flashing text: on for half of each second.
func flashOn(now time.Time) bool { return now.UnixMilli()%1000 < 500 }

// drawSelAlt draws the Selected Altitude field above the altimeter with
// its alerts (PG p. 60): within 1000 ft a white box with black numerals;
// beyond 200 ft after reaching it yellow text on black; each change of
// state flashes for five seconds.
func drawSelAlt(c *gfx.Canvas, st state, l layout) {
	r := l.selAlt
	var bg color.Color // the button's own shading
	fg := color.Color(cyan)
	switch st.altAlert {
	case efis.Alert1000:
		bg, fg = white, black
	case efis.AlertDeviate:
		bg, fg = black, yellow
	}
	x := drawButton(c, r, st.knobFn() == knobAlt, bg)
	if st.altFlash && !flashOn(st.now) {
		return
	}
	c.TextC(x, r.Min.Y+(r.Dy()-gfx.LineH(body))/2, altText(st), fg, body)
}

// trendBar draws a trend vector: a magenta line along the rim from the
// pointer's centre line to y, between off0 and off1 pixels in from the
// screen's edge (PG pp. 41, 45). It is absent while the value holds
// steady.
func trendBar(c *gfx.Canvas, side float64, cy, y int, off0, off1 float64) {
	if d := cy - y; d > -2 && d < 2 {
		return
	}
	rimBand(c, side, cy, y, off0, off1, magenta)
}

// drawVspeedBugs draws the Vspeed bugs shown right of the airspeed scale:
// each its letter, white on black, at its speed, while on the tape.
func drawVspeedBugs(c *gfx.Canvas, st state, r image.Rectangle, y func(kt float64) int) {
	h := gfx.LineH(small) + 2
	for i, v := range vspeeds {
		if !st.vsOn[i] || st.vs[i] <= 0 {
			continue
		}
		yy := y(st.vs[i])
		if yy < r.Min.Y+h/2 || yy > r.Max.Y-h/2 {
			continue
		}
		b := image.Rect(r.Max.X+13, yy-h/2, r.Max.X+27, yy+h/2) // clear of the pointer
		c.Fill(b, black)
		c.TextC(b.Min.X+b.Dx()/2, b.Min.Y+1, v.bug, white, small)
	}
}

// drawMinimums draws the minimum altitude bug on the altitude scale's inner
// edge, parked at the tape's end when off it (PG p. 61): cyan more than
// 100 ft above the minimum, white within 100 ft, yellow at or below it.
func drawMinimums(c *gfx.Canvas, st state, r image.Rectangle, altFt float64, y func(ft float64) int) {
	if !st.minOn {
		return
	}
	col := color.Color(cyan)
	switch d := altFt - st.minFt; {
	case d <= 0:
		col = yellow
	case d <= 100:
		col = white
	}
	u := feet
	if st.metres {
		u = metres
	}
	yy := max(r.Min.Y+4, min(r.Max.Y-14, y(st.minFt*u.k)))
	x := r.Min.X + 2
	c.ThickLine(x, yy, x+14, yy, 3, col)
	c.ThickLine(x, yy, x, yy+12, 3, col)
	c.ThickLine(x+14, yy, x+20, yy-6, 3, col)
}

// drawStandardRate draws the standard rate turn bank angle pointers on the
// roll scale: small airplane pointers inside the arc at the bank for a
// 3°/s turn at the true airspeed, which needs the OAT (PG p. 40). They go
// with the attitude when the AHRS fails (PG p. 64).
func drawStandardRate(c *gfx.Canvas, st state, a efis.ADI) {
	bank, ok := efis.StandardRateBank(st.airOK, st.tasKt, float64(st.air.IAS))
	if !ok {
		return
	}
	rot := -float64(st.att.Roll)
	if st.in.skyPointer {
		rot = 0
	}
	for _, s := range []float64{-1, 1} {
		ang := s*bank + rot
		tx, ty := efis.Polar(a.CX, a.CY, a.RollR-1, ang)
		lx, ly := efis.Polar(a.CX, a.CY, a.RollR-12, ang-3)
		rx, ry := efis.Polar(a.CX, a.CY, a.RollR-12, ang+3)
		efis.Tri(c, tx, ty, lx, ly, rx, ry, white)
		efis.Outline(c, [][2]float64{{tx, ty}, {lx, ly}, {rx, ry}}, 1, black)
	}
}

// iasColour is the indicated airspeed's colour: yellow while the trend
// vector crosses Vne (PG p. 41).
func iasColour(st state, ias float64) color.Color {
	if ias <= st.profile.VNE && ias+st.iasTrend > st.profile.VNE {
		return yellow
	}
	return white
}
