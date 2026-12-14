package g1000

import (
	"context"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/garmin/efis"
)

// Bezel controls (PG 1.3, PFD/MFD Controls). The PFD and the MFD have the
// same bezel.
//
// Keys: SK1..SK12 (the softkeys), NAV_FF, NAV_PUSH (the NAV knob's push:
// the tuning box between NAV1 and NAV2), NAV_ID (the NAV volume knob's
// push: ident audio), HDG_PUSH (heading sync), COM_FF (held 2 s: 121.500),
// COM_PUSH (the tuning box between COM1 and COM2), COM_SQ (the COM volume
// knob's push: squelch), CRS_PUSH (centre the CDI), RANGE_PUSH (the map
// pointer), DCT, FPL, PROC, MENU, CLR (held: the default navigation map on
// the MFD), ENT, FMS_PUSH (the cursor), and the GFC 700 keys AP_AP,
// AP_FD, AP_HDG, AP_ALT, AP_NAV, AP_VNV, AP_APR, AP_BC, AP_VS, AP_FLC,
// AP_NOSEUP, AP_NOSEDN.
//
// Knobs: NAV_OUTER (MHz), NAV_INNER (kHz), NAV_VOL, HDG, ALT_OUTER
// (1000 ft), ALT_INNER (100 ft), COM_OUTER, COM_INNER, COM_VOL, BARO (the
// large CRS/BARO knob), CRS (the small one), RANGE (the joystick),
// FMS_OUTER, FMS_INNER.

// Key presses a bezel key; hold is a long press.
func (u *Unit) Key(name string, hold bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if strings.HasPrefix(name, "SK") {
		if i, err := strconv.Atoi(name[2:]); err == nil {
			u.pressSoftkey(i)
		}
		return
	}
	if strings.HasPrefix(name, "AP_") {
		u.apKey(strings.TrimPrefix(name, "AP_"))
		return
	}
	switch name {
	case "NAV_FF":
		u.ctl.Set("NAV_RADIO_STANDBY_SWAP", u.navSel, 1)
		return
	case "NAV_PUSH":
		u.navSel = 3 - u.navSel
		return
	case "NAV_ID":
		u.set.navIdent[u.navSel] = !u.set.navIdent[u.navSel]
		return
	case "COM_FF":
		if hold { // the emergency frequency in the active field (PG 4.2)
			u.ctl.Set("COM_RADIO_STANDBY_SET", u.comSel, 121500)
		}
		u.ctl.Set("COM_RADIO_STANDBY_SWAP", u.comSel, 1)
		return
	case "COM_PUSH":
		u.comSel = 3 - u.comSel
		return
	case "COM_SQ":
		u.set.sqOff[u.comSel] = !u.set.sqOff[u.comSel]
		return
	case "HDG_PUSH": // the heading bug to the lubber line (PG 1.3)
		if u.hdgOK {
			u.ctl.Set("HEADING_BUG", 0, float32(geo.Norm360(round(u.hdg))))
		}
		return
	case "CRS_PUSH":
		u.centreCDI()
		return
	case "RANGE_PUSH":
		return // the map pointer is not done (README)
	}
	if u.menu != nil {
		u.menuKey(name)
		return
	}
	switch name {
	case "DCT":
		u.toggleWindow(winDirect)
	case "FPL":
		u.fplKeyPress()
	case "PROC":
		u.toggleWindow(winProc)
	case "MENU":
		u.menuPress()
	case "CLR":
		if hold && u.role == MFD { // the default navigation map (PG 1.3)
			u.win, u.sk = nil, nil
			u.setPage(grpMAP, 0)
			return
		}
		fallthrough
	case "ENT", "FMS_PUSH":
		if u.win != nil {
			u.winKey(u.win, name)
		} else if u.role == MFD {
			if w := u.pageWindow(); w != nil {
				u.winKey(w, name)
			}
		}
	}
}

// Knob turns a bezel knob n detents, clockwise positive.
func (u *Unit) Knob(name string, n int) {
	if n == 0 {
		return
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	switch name {
	case "NAV_OUTER":
		u.ctl.Inc("NAV_RADIO_FREQ_WHOLE", u.navSel, n)
	case "NAV_INNER":
		u.ctl.Inc("NAV_RADIO_FREQ_FRACT", u.navSel, n)
	case "COM_OUTER":
		u.ctl.Inc("COM_RADIO_FREQ_WHOLE", u.comSel, n)
	case "COM_INNER":
		u.ctl.Inc("COM_RADIO_FREQ_FRACT", u.comSel, n)
	case "HDG":
		u.ctl.Inc("HEADING_BUG", 0, n)
	case "ALT_OUTER":
		u.ctl.Inc("AP_ALTITUDE", 0, 10*n) // 1000 ft (PG 1.3)
	case "ALT_INNER":
		u.ctl.Inc("AP_ALTITUDE", 0, n) // 100 ft
	case "CRS":
		u.turnCRS(n)
	case "BARO":
		u.turnBaro(n)
	case "RANGE":
		u.turnRange(n)
	case "FMS_OUTER", "FMS_INNER":
		inner := name == "FMS_INNER"
		switch {
		case u.menu != nil:
			u.menu.move(n)
		case u.win != nil:
			u.winKnob(u.win, inner, n)
		case u.role == MFD:
			if w := u.pageWindow(); w != nil && w.cursor {
				u.winKnob(w, inner, n)
			} else {
				u.pageSelect(inner, n)
			}
		}
	}
}

// apKey is a GFC 700 key (PG 7.1). With fshub's own autopilot on the bus
// (garmin.gfc600) the keys go to it; else they work the simulator's
// autopilot through the APC system.
func (u *Unit) apKey(k string) {
	if u.afcsOK {
		name := map[string]string{"AP": "AP", "FD": "FD", "HDG": "HDG", "ALT": "ALT", "NAV": "NAV", "VNV": "VNV",
			"APR": "APR", "BC": "BC", "VS": "VS", "FLC": "IAS", "NOSEUP": "UP", "NOSEDN": "DN"}[k]
		if name != "" {
			u.sendAFCS(name)
		}
		return
	}
	switch k {
	case "AP":
		u.ctl.Toggle("AP_MASTER", 0)
	case "FD":
		if !u.apMaster { // the FD key does nothing while the autopilot is engaged (PG 1.3)
			u.ctl.Toggle("AP_FLIGHT_DIR_HOLD", 0)
		}
	case "HDG":
		u.ctl.Toggle("AP_HEADING_HOLD", 0)
	case "NAV":
		u.ctl.Toggle("AP_NAV_HOLD", 0)
	case "APR":
		u.ctl.Toggle("AP_APPROACH_HOLD", 0)
	case "ALT":
		u.ctl.Toggle("AP_ALTITUDE_HOLD", 0)
	case "VS":
		u.ctl.Toggle("AP_VERTICAL_SPEED_HOLD", 0)
	case "FLC":
		u.ctl.Toggle("AP_FLC_HOLD", 0)
	case "NOSEUP", "NOSEDN":
		// the pitch reference (PG 7.1): the vertical speed in VS, the
		// airspeed in FLC (nose up is slower)
		d := 1
		if k == "NOSEDN" {
			d = -1
		}
		switch {
		case u.apVS:
			u.ctl.Inc("AP_VERTICAL_SPEED", 0, d)
		case u.apFLC && u.apIAS > 0:
			u.ctl.Set("AP_AIRSPEED", 0, float32(math.Max(0, u.apIAS-float64(d))))
		}
	case "VNV", "BC":
		u.addAlert(k + " needs fshub's autopilot (garmin.gfc600)")
	}
}

// sendAFCS sends a key to fshub's flight control system.
func (u *Unit) sendAFCS(name string) {
	port, ctx := u.port, u.ctx
	if port == nil {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	go func() {
		c, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		_, _ = port.Command(c, bus.ToRole(avsys.RoleAFCS), labels.CmdKey, labels.TextCmd{Text: name}.Append(nil))
	}()
}

// cycleCDI is the CDI softkey (PG 1.6): it steps the HSI's source through
// GPS, VOR1 (LOC1 on a localizer) and back. NAV2 is not offered: the bus
// has no second NAV receiver (README).
func (u *Unit) cycleCDI() {
	port := u.port
	if port == nil {
		return
	}
	opts := efis.CDIOptions(port)
	if len(opts) == 0 {
		return
	}
	cur := efis.ReadNav(port)
	o := efis.NextCDI(port, opts, cur, 1)
	u.cdiVLOC = o.VLOC
	if o.VLOC {
		// the cyan tuning box moves to the NAV radio selected (PG 2.4,
		// Figure 2-21)
		u.navSel = 1
	}
	u.ctl.Send(labels.CmdNavSourceSelect, labels.NavSourceSelectCmd{HSI: 1, Src: uint8(o.Addr), VLOC: o.VLOC}.Append(nil))
}

// turnCRS sets the course (PG 1.3): adjustable on VOR, and on GPS in OBS
// mode.
func (u *Unit) turnCRS(n int) {
	switch {
	case u.cdiVLOC:
		v := geo.Norm360(round(u.pendingOr("CRS", u.cdiCrs)) + float64(n))
		u.setPending("CRS", v)
		u.ctl.Set("NAV_OBS", 1, float32(v))
	default:
		if obs, crs := u.Nav.OBS(); obs {
			u.Nav.SetOBSCourse(geo.Norm360(round(crs) + float64(n)))
			u.recompute()
		}
	}
}

// centreCDI is the CRS knob's push (PG 1.3): the course to the station on
// VOR; the bearing to the waypoint in GPS OBS mode.
func (u *Unit) centreCDI() {
	switch {
	case u.cdiVLOC && u.cdiBrgOK:
		v := geo.Norm360(round(u.cdiBrg))
		u.setPending("CRS", v)
		u.ctl.Set("NAV_OBS", 1, float32(v))
	default:
		if obs, _ := u.Nav.OBS(); obs && u.sol.Active {
			u.Nav.SetOBSCourse(round(u.sol.BRGMag))
			u.recompute()
		}
	}
}

// turnBaro sets the altimeter: 0.01 inHg a detent, 1 hPa with ALT UNIT
// HPA (PG 2.1).
func (u *Unit) turnBaro(n int) {
	cur := u.pendingOr("BARO", u.baroMB)
	if cur <= 0 {
		return
	}
	var v float64
	if u.set.hpa {
		v = math.Round(cur) + float64(n)
	} else {
		in := math.Round(cur*0.0295300*100) + float64(n)
		v = in / 100 / 0.0295300
	}
	v = math.Max(946, math.Min(1084, v))
	u.setPending("BARO", v)
	u.ctl.Set("BARO_SETTING_MB", 0, float32(v))
}

// mapRanges are the map ranges, nm (PG 5.2: 500 ft to 2000 nm).
var mapRanges = []float64{0.1, 0.2, 0.3, 0.5, 0.75, 1, 1.5, 2, 2.5, 3, 4, 5, 7.5, 10, 15, 20, 25, 30, 40, 50, 75, 100, 150, 200, 250, 300, 400, 500, 750, 1000, 2000}

// turnRange changes the range of the map shown (the joystick, PG 5.2).
func (u *Unit) turnRange(n int) {
	switch {
	case u.role == PFD:
		u.set.insetNM = efis.StepRange(mapRanges, u.set.insetNM, n)
	case u.page() == pgTrafficMap:
		u.set.trfcNM = efis.StepRange([]float64{2, 6, 12, 24, 40}, u.set.trfcNM, n)
	default:
		u.set.mapNM = efis.StepRange(mapRanges, u.set.mapNM, n)
	}
}

// fplKeyPress is the FPL key: the active flight plan window on the PFD,
// the active flight plan page on the MFD (and back to the page before,
// PG 1.3).
func (u *Unit) fplKeyPress() {
	if u.role == PFD {
		u.toggleWindow(winFPL)
		return
	}
	u.win = nil
	if u.grp == grpFPL && u.pg[grpFPL] == 0 {
		u.setPage(u.prevGrp, u.pg[u.prevGrp])
		return
	}
	u.setPage(grpFPL, 0)
}

// menuPress is the MENU key: the window's or page's menu (PG 1.7).
func (u *Unit) menuPress() {
	switch {
	case u.win != nil:
		u.winKey(u.win, "MENU")
	case u.role == MFD:
		u.pageMenu()
	default:
		u.openMenu("", nil)
	}
}

// tuneStandby loads a frequency into the selected COM's standby field.
func (u *Unit) tuneStandby(khz int) {
	if khz < 118000 || khz > 136990 {
		return
	}
	u.ctl.Set("COM_RADIO_STANDBY_SET", u.comSel, float32(khz))
}

// sense reads what the keys need from the bus before each update
// (navpanel Sense): the heading, the CDI source, the autopilot and the
// altimeter setting.
func (u *Unit) sense(port bus.Port) {
	n := efis.ReadNav(port)
	afcs, afcsOK := efis.AFCS(port)
	_ = afcs
	var ap labels.APStateRec
	apOK := false
	if rec, ok := efis.Fresh(port, labels.APState, 0); ok {
		ap, apOK = labels.DecodeAPState(rec), true
	}
	var att labels.AttitudeRec
	attOK := false
	if rec, ok := efis.Fresh(port, labels.Attitude, 0); ok {
		att, attOK = labels.DecodeAttitude(rec), true
	}
	var air labels.AirDataRec
	airOK := false
	if rec, ok := efis.Fresh(port, labels.AirData, 0); ok {
		air, airOK = labels.DecodeAirData(rec), true
	}
	var x labels.XpdrRec
	if rec, ok := efis.Fresh(port, labels.Xpdr, 0); ok {
		x = labels.DecodeXpdr(rec)
	}
	if s, ok := u.ctl.Xpdr(); ok && s != (avsys.Xpdr{}) {
		x.Code = strconv.Itoa(s.Code)
		for len(x.Code) < 4 {
			x.Code = "0" + x.Code
		}
		x.State = s.Mode
	}
	u.mu.Lock()
	defer u.mu.Unlock()
	u.cdiVLOC, u.cdiCrs, u.cdiBrg, u.cdiBrgOK = n.OK && n.VLOC, n.Crs, n.Brg, n.BrgOK
	u.afcsOK = afcsOK
	u.apMaster, u.apVS, u.apFLC = apOK && ap.Master, apOK && ap.VsHold, apOK && ap.FLC
	u.apIAS = efis.SelectedIAS(ap)
	u.hdg, u.hdgOK = float64(att.HeadingMag), attOK
	if airOK {
		u.baroMB = float64(air.BaroMB)
	}
	u.xbus = x
}

// tick runs after each update (navpanel Tick): code entry timing.
func (u *Unit) tick(port bus.Port) {
	u.mu.Lock()
	defer u.mu.Unlock()
	u.codeTick()
	if u.set.obsActive {
		if obs, _ := u.Nav.OBS(); !obs {
			u.set.obsActive = false
		}
	}
}
