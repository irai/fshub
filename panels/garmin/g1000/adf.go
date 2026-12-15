package g1000

import (
	"context"
	"image"
	"math"
	"strconv"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/gfx"
	"github.com/irai/fshub/panels/garmin/efis"
)

// The ADF/DME tuning window (PG 4.5, DME Tuning; Figure 4-29). In this
// guide's G1000 the window tunes the DME only: NAV1, NAV2 or HOLD. G1000
// installations without a separate ADF control head put the ADF in the
// same window, with its active and standby frequencies and its mode; fshub
// shows both, as one ADF/DME window opened with the ADF/DME softkey.
//
// The ADF is an aircraft system on the bus (labels.SysNames ADF_*), which
// the gateway's aircraft profile maps to the simulator: the window sends
// SYS_SET to the sim panel and reads SYS_STATE back. There is no ADF
// system in panels/avsys yet, so every display that tunes it writes
// directly.

// ADF frequency limits, kHz.
const (
	adfMinKHz = 190.0
	adfMaxKHz = 1799.5
)

// The ADF/DME window's cursor stops: the standby frequency's digits, the
// ADF mode and the DME mode. The large FMS knob moves between them and
// the small knob changes the one under the cursor (PG 4.1, FMS Knob).
const (
	adfDig100 = iota // hundreds (and thousands) of kHz
	adfDig10
	adfDig1
	adfDig01 // the half kHz
	adfMode
	adfDME
	adfStops
)

// adfModes are the ADF receiver modes the window offers: ANT (no
// bearing), ADF (bearing), and each with the beat frequency oscillator.
// fshub keeps the mode on the display: it decides whether the bearing
// pointer shows.
var adfModes = []string{"ANT", "ADF", "ADF/BFO", "ANT/BFO"}

// dmeModes are the DME pairings (PG 4.5): NAV1, NAV2, or HOLD on the last
// frequency.
var dmeModes = []string{"NAV1", "NAV2", "HOLD"}

// adfState is the ADF as the simulator reports it.
type adfState struct {
	ok             bool // the sim panel reports the ADF
	activeKHz      float64
	standbyKHz     float64
	bearing        float64 // relative, degrees
	bearingOK      bool
	signal, sigSet bool
}

// readADF reads the ADF from SYS_STATE.
func readADF(port bus.Port) adfState {
	var a adfState
	s, ok := efis.Latest(port, labels.SysState, 0)
	if !ok {
		return a
	}
	num := func(name string) uint16 { n, _ := labels.SysByName(name); return n }
	act, stb, brg, sig := num("ADF_ACTIVE_KHZ"), num("ADF_STANDBY_KHZ"), num("ADF_BEARING"), num("ADF_SIGNAL")
	for _, it := range s.Items() {
		v := labels.DecodeSysItem(it)
		switch v.Num {
		case act:
			a.activeKHz, a.ok = float64(v.Value), true
		case stb:
			a.standbyKHz = float64(v.Value)
		case brg:
			a.bearing, a.bearingOK = float64(v.Value), true
		case sig:
			a.signal, a.sigSet = v.Value != 0, true
		}
	}
	return a
}

// received reports whether the ADF has a station: its signal when the
// aircraft profile reports one, else a bearing.
func (a adfState) received() bool {
	if a.sigSet {
		return a.signal && a.bearingOK
	}
	return a.bearingOK
}

// sysSet sends SYS_SET for an aircraft system to the sim panel.
func (u *Unit) sysSet(name string, v float64) {
	num, ok := labels.SysByName(name)
	port, ctx := u.port, u.ctx
	if !ok || port == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	go func() {
		c, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		_, _ = port.Command(c, bus.ToRole("sim"), labels.CmdSysSet, labels.SysSetCmd{Num: num, Value: float32(v)}.Append(nil))
	}()
}

// adfStandby is the standby frequency shown: the one just set, until the
// simulator reports it.
func (u *Unit) adfStandby() float64 {
	return u.pendingOr("ADFS", u.adf.standbyKHz)
}

// adfActive is the active frequency shown.
func (u *Unit) adfActive() float64 {
	return u.pendingOr("ADFA", u.adf.activeKHz)
}

// adfKnob turns the FMS knobs in the window.
func (u *Unit) adfKnob(w *window, inner bool, n int) {
	if !inner {
		w.row = max(0, min(adfStops-1, w.row+n))
		return
	}
	switch w.row {
	case adfDig100, adfDig10, adfDig1, adfDig01:
		step := []float64{100, 10, 1, 0.5}[w.row]
		f := u.adfStandby()
		if f < adfMinKHz {
			f = adfMinKHz
		}
		f = math.Max(adfMinKHz, math.Min(adfMaxKHz, f+float64(n)*step))
		u.setPending("ADFS", f)
		u.sysSet("ADF_STANDBY_KHZ", f)
	case adfMode:
		u.set.adfMode = (u.set.adfMode + n%len(adfModes) + len(adfModes)) % len(adfModes)
	case adfDME:
		m := (u.set.dmeMode + n%len(dmeModes) + len(dmeModes)) % len(dmeModes)
		if dmeModes[m] == "HOLD" && dmeModes[u.set.dmeMode] != "HOLD" {
			// HOLD keeps the frequency the DME was paired with (PG 4.5)
			u.set.dmeHoldKHz = u.dmePairedKHz()
		}
		u.set.dmeMode = m
	}
}

// adfKey is ENT, CLR, FMS_PUSH and MENU in the window: ENT on the
// frequency swaps active and standby, CLR or the softkey closes it.
func (u *Unit) adfKey(w *window, name string) {
	switch name {
	case "ENT":
		if w.row <= adfDig01 {
			u.adfSwap()
		}
	case "CLR":
		u.win = nil
	case "FMS_PUSH":
		w.cursor = !w.cursor
	case "MENU":
		u.openMenu("", nil)
	}
}

// adfSwap exchanges the ADF's active and standby frequencies.
func (u *Unit) adfSwap() {
	a, s := u.adfActive(), u.adfStandby()
	if s < adfMinKHz {
		return
	}
	u.setPending("ADFA", s)
	u.setPending("ADFS", a)
	u.sysSet("ADF_ACTIVE_KHZ", s)
	if a >= adfMinKHz {
		u.sysSet("ADF_STANDBY_KHZ", a)
	}
}

// dmePairedKHz is the NAV frequency the DME is paired with now (PG 4.5).
// Called with the lock held.
func (u *Unit) dmePairedKHz() int {
	switch dmeModes[u.set.dmeMode] {
	case "NAV1":
		return u.navKHz[1]
	case "NAV2":
		return u.navKHz[2]
	}
	return u.set.dmeHoldKHz
}

// dmeInfo is the DME information window's source, frequency and distance
// (PG 2.2, DME Information Window). The bus has a distance only from
// NAV 1's receiver, so NAV2 and HOLD show one only while NAV 1 is on the
// same frequency.
func (u *Unit) dmeInfo(st *state) (src, freq, dist string) {
	src = dmeModes[u.set.dmeMode]
	khz := u.dmePairedKHz()
	freq = fmtKHz(khz, false)
	dist = "---.-NM"
	if khz != 0 && khz == st.nav[1][0] && st.cdi.VLOC && st.cdi.DisOK {
		dist = fmtNM(st.cdi.DisNM)
	}
	return src, freq, dist
}

// adfBearing is the ADF's bearing pointer (PG 2.1, Bearing pointers): the
// relative bearing turned magnetic with the heading, present in ADF mode
// while a station is received.
func (u *Unit) adfBearing(st *state) efis.Bearing {
	b := efis.Bearing{Src: "ADF"}
	if !st.adf.received() || !st.attOK || adfModes[u.set.adfMode] == "ANT" || adfModes[u.set.adfMode] == "ANT/BFO" {
		return b
	}
	b.OK = true
	b.Brg = geo.Norm360(float64(st.att.HeadingMag) + st.adf.bearing)
	b.Ident = fmtADF(st.adf.activeKHz)
	return b
}

// fmtADF formats an ADF frequency: "379.0", "----.-" when unknown.
func fmtADF(khz float64) string {
	if khz < adfMinKHz {
		return "----.-"
	}
	return strconv.FormatFloat(math.Round(khz*2)/2, 'f', 1, 64)
}

// drawADF draws the ADF/DME tuning window (PG 4.5, Figure 4-29): the ADF's
// active and standby frequencies and mode, and the DME pairing.
func (u *Unit) drawADF(c *gfx.Canvas, w *window, r image.Rectangle, st *state) {
	box(c, r, "ADF/DME TUNING")
	x, y := r.Min.X+10, r.Min.Y+28
	on := func(i int) bool { return w.cursor && w.row == i }
	c.Text(x, y, "ADF", efis.White, fBody)
	if !st.adf.ok {
		c.TextR(r.Max.X-10, y, "NO ADF DATA", efis.Yellow, fSmall)
	}
	y += lineH
	c.Text(x, y, fmtADF(u.adfActive()), efis.Green, fMid)
	c.Text(x+86, y+4, "↔", efis.White, fBody)
	// the standby, its digit under the cursor highlighted
	s := fmtADF(u.adfStandby())
	sx := x + 112
	parts := adfDigits(s)
	for i, p := range parts {
		field(c, sx, y, p, efis.Cyan, fMid, on(i))
		sx += gfx.TextW(p, fMid)
	}
	y += gfx.LineH(fMid) + 6
	c.Text(x, y, "MODE", efis.White, fSmall)
	field(c, x+112, y, adfModes[u.set.adfMode], efis.Cyan, fBody, on(adfMode))
	y += lineH + 8
	c.Text(x, y, "DME", efis.White, fBody)
	field(c, x+112, y, dmeModes[u.set.dmeMode], efis.Cyan, fBody, on(adfDME))
	c.TextR(r.Max.X-10, y, fmtKHz(u.dmePairedKHz(), false), efis.Green, fBody)
}

// adfDigits splits "1234.5" into the window's cursor stops: hundreds
// (with thousands), tens, units with the point, and the half kHz.
func adfDigits(s string) [4]string {
	dot := len(s) - 2
	if dot < 3 {
		return [4]string{s, "", "", ""}
	}
	return [4]string{s[:dot-2], s[dot-2 : dot-1], s[dot-1 : dot+1], s[dot+1:]}
}
