package g1000

import (
	"strings"
	"time"

	"github.com/irai/fshub/fs"
	"github.com/irai/fshub/gns/nav"
)

// softkey is one of the twelve keys under the display, as its label shows
// it (PG 1.6, Softkey Function).
type softkey struct {
	label string
	on    bool // an option that is on: the label is shown lit
	grey  bool // no function in fshub: the label is grey and the key does nothing
	act   func(u *Unit)
}

// sk builds a softkey that runs act.
func sk(label string, act func(u *Unit)) softkey { return softkey{label: label, act: act} }

// opt builds an option softkey, lit when on.
func opt(label string, on bool, act func(u *Unit)) softkey {
	return softkey{label: label, on: on, act: act}
}

// greyKey is a softkey whose function needs equipment or data fshub does
// not have (weather, stormscope, charts...). It is drawn so the softkey
// layout matches the guide.
func greyKey(label string) softkey { return softkey{label: label, grey: true} }

// level opens a softkey sublevel.
func level(name string) func(u *Unit) {
	return func(u *Unit) { u.sk = append(u.sk, name) }
}

// back returns to the softkey level above (BACK, PG 1.6).
func back(u *Unit) {
	if len(u.sk) > 0 {
		u.sk = u.sk[:len(u.sk)-1]
	}
	if u.xcode != "" {
		u.xcode = "" // leaving code entry restores the previous code (PG 4.4)
	}
}

// path is the current softkey level, "" at the top: "PFD/WIND".
func (u *Unit) path() string { return strings.Join(u.sk, "/") }

// softkeys returns the keys shown now. Called with the lock held.
func (u *Unit) softkeys() [12]softkey {
	if u.role == PFD {
		return u.pfdKeys()
	}
	return u.mfdKeys()
}

// alertsKey is the ALERTS softkey, on every PFD level (PG 1.6). It is lit
// while there are messages the pilot has not seen.
func (u *Unit) alertsKey() softkey {
	return opt("ALERTS", u.alertNew || u.win.is(winAlerts), func(u *Unit) { u.toggleWindow(winAlerts) })
}

// pfdKeys are the PFD softkeys (PG 1.6, Figures 1-13 to 1-17 and 4-30).
// Positions are 1-based in the comments.
func (u *Unit) pfdKeys() [12]softkey {
	var k [12]softkey
	s := &u.set
	k[11] = u.alertsKey()
	switch u.path() {
	case "":
		k[1] = sk("INSET", func(u *Unit) { u.set.inset = true; level("INSET")(u) })
		k[3] = sk("PFD", level("PFD"))
		// OBS: GPS only, with an active leg (PG 5.11: OBS mode)
		obs, _ := u.Nav.OBS()
		if u.obsAllowed() {
			k[4] = opt("OBS", obs, (*Unit).pressOBS)
		} else {
			k[4] = greyKey("OBS")
		}
		k[5] = sk("CDI", (*Unit).cycleCDI)
		k[6] = opt("ADF/DME", u.win.is(winADF), func(u *Unit) { u.toggleWindow(winADF) })
		k[7] = sk("XPDR", level("XPDR"))
		k[8] = sk("IDENT", (*Unit).ident)
		k[9] = opt("TMR/REF", u.win.is(winTmrRef), func(u *Unit) { u.toggleWindow(winTmrRef) })
		k[10] = opt("NRST", u.win.is(winNrst), func(u *Unit) { u.toggleWindow(winNrst) })
	case "INSET":
		k[0] = sk("OFF", func(u *Unit) { u.set.inset = false; back(u) })
		dc := "DCLTR"
		if s.insetDcltr > 0 {
			dc = "DCLTR-" + string(rune('0'+s.insetDcltr))
		}
		k[1] = opt(dc, s.insetDcltr > 0, func(u *Unit) { u.set.insetDcltr = (u.set.insetDcltr + 1) % 4 })
		k[2] = greyKey("WX LGND")
		k[3] = opt("TRAFFIC", s.insetTrfc, func(u *Unit) { u.set.insetTrfc = !u.set.insetTrfc })
		k[4] = opt("TOPO", s.insetTopo, func(u *Unit) { u.set.insetTopo = !u.set.insetTopo })
		k[5] = opt("TERRAIN", s.insetTerr, func(u *Unit) { u.set.insetTerr = !u.set.insetTerr })
		k[6] = greyKey("STRMSCP")
		k[7] = greyKey("NEXRAD")
		k[8] = greyKey("XM LTNG")
		k[9] = greyKey("METAR")
		k[10] = sk("BACK", back)
	case "PFD":
		k[0] = sk("SYN VIS", level("SYN VIS"))
		k[1] = sk("DFLTS", func(u *Unit) { u.set.pfdDefaults() })
		k[2] = sk("WIND", level("WIND"))
		k[3] = opt("DME", s.dme, func(u *Unit) { u.set.dme = !u.set.dme })
		k[4] = opt(brgLabel(1, s.brg[0]), s.brg[0] != "", func(u *Unit) { u.set.brg[0] = nextBrg(1, u.set.brg[0]) })
		k[5] = sk("HSI FRMT", level("HSI FRMT"))
		k[6] = opt(brgLabel(2, s.brg[1]), s.brg[1] != "", func(u *Unit) { u.set.brg[1] = nextBrg(2, u.set.brg[1]) })
		k[8] = sk("ALT UNIT", level("ALT UNIT"))
		k[9] = sk("STD BARO", (*Unit).stdBaro)
		k[10] = sk("BACK", back)
	case "PFD/SYN VIS":
		svtOpt := func(label string, on bool, f func(u *Unit)) softkey {
			if !s.synTerr {
				return greyKey(label) // they need SYN TERR (PG 8)
			}
			return opt(label, on, f)
		}
		k[0] = svtOpt("PATHWAY", s.pathway, func(u *Unit) { u.set.pathway = !u.set.pathway })
		k[1] = opt("SYN TERR", s.synTerr, func(u *Unit) { u.set.synTerr = !u.set.synTerr })
		k[2] = svtOpt("HRZN HDG", s.hrznHdg, func(u *Unit) { u.set.hrznHdg = !u.set.hrznHdg })
		k[3] = svtOpt("APTSIGNS", s.aptSigns, func(u *Unit) { u.set.aptSigns = !u.set.aptSigns })
		k[10] = sk("BACK", back)
	case "PFD/WIND":
		for i := 1; i <= 3; i++ {
			i := i
			k[1+i] = opt("OPTN "+string(rune('0'+i)), s.wind == i, func(u *Unit) { u.set.wind = i })
		}
		k[5] = opt("OFF", s.wind == 0, func(u *Unit) { u.set.wind = 0 })
		k[10] = sk("BACK", back)
	case "PFD/HSI FRMT":
		k[5] = opt("360 HSI", !s.arcHSI, func(u *Unit) { u.set.arcHSI = false })
		k[6] = opt("ARC HSI", s.arcHSI, func(u *Unit) { u.set.arcHSI = true })
		k[10] = sk("BACK", back)
	case "PFD/ALT UNIT":
		k[5] = opt("METERS", s.meters, func(u *Unit) { u.set.meters = !u.set.meters })
		k[7] = opt("IN", !s.hpa, func(u *Unit) { u.set.hpa = false })
		k[8] = opt("HPA", s.hpa, func(u *Unit) { u.set.hpa = true })
		k[10] = sk("BACK", back)
	case "XPDR":
		mode := u.xpdrMode()
		k[2] = opt("STBY", mode == fs.TransponderStateStby, xpdrSet(fs.TransponderStateStby))
		k[3] = opt("ON", mode == fs.TransponderStateOn && !u.xgnd, xpdrSet(fs.TransponderStateOn))
		k[4] = opt("ALT", mode == fs.TransponderStateAlt, xpdrSet(fs.TransponderStateAlt))
		k[5] = opt("GND", u.xgnd, (*Unit).xpdrGnd)
		k[6] = opt("VFR", u.xvfr != "", (*Unit).xpdrVFR)
		k[7] = sk("CODE", func(u *Unit) { u.sk = append(u.sk, "CODE"); u.startCode() })
		k[8] = sk("IDENT", (*Unit).ident)
		k[10] = sk("BACK", back)
	case "XPDR/CODE":
		for d := 0; d < 8; d++ {
			d := d
			k[d] = sk(string(rune('0'+d)), func(u *Unit) { u.codeDigit(d) })
		}
		k[8] = sk("IDENT", (*Unit).ident)
		k[9] = sk("BKSP", (*Unit).codeBksp)
		k[10] = sk("BACK", back)
	}
	return k
}

// brgLabel is a bearing pointer softkey's label (PG 2.1, HSI: bearing
// pointers): BRG1 or BRG2 when off.
func brgLabel(n int, src string) string {
	if n == 1 {
		return "BRG1"
	}
	return "BRG2"
}

// nextBrg steps a bearing pointer's source (PG 1.6): BRG1 NAV1, GPS, ADF,
// off; BRG2 NAV2, GPS, ADF, off.
func nextBrg(n int, cur string) string {
	order := []string{"", "NAV1", "GPS1", "ADF", ""}
	if n == 2 {
		order = []string{"", "NAV2", "GPS1", "ADF", ""}
	}
	for i := 0; i < len(order)-1; i++ {
		if order[i] == cur {
			return order[i+1]
		}
	}
	return ""
}

// mfdKeys are the MFD softkeys for the page shown (PG 1.6, Figures 1-18
// to 1-22; PG 5.6 for the flight plan pages).
func (u *Unit) mfdKeys() [12]softkey {
	var k [12]softkey
	s := &u.set
	switch u.path() {
	case "ENGINE":
		u.engineKeys(&k)
		k[7] = sk("BACK", back)
		return k
	case "ENGINE/GAL REM":
		k[4] = sk("-10 GAL", func(u *Unit) { u.adjustFuel(-10) })
		k[5] = sk("-1 GAL", func(u *Unit) { u.adjustFuel(-1) })
		k[6] = sk("+1 GAL", func(u *Unit) { u.adjustFuel(1) })
		k[7] = sk("+10 GAL", func(u *Unit) { u.adjustFuel(10) })
		k[8] = sk("53 GAL", func(u *Unit) { u.set.fuelRem, u.set.fuelSet = 53, true }) // the full fuel of the guide's C172 example
		k[10] = sk("BACK", back)
		return k
	case "ENGINE/LEAN":
		u.engineKeys(&k)
		k[4] = greyKey("CYL SLCT")
		// one EGT and CHT on the bus: no cylinder to select (README)
		k[5] = opt("ASSIST", u.lean.assist, func(u *Unit) { u.lean = leanAssist{assist: !u.lean.assist} })
		k[7] = sk("BACK", back)
		return k
	case "MAP":
		k[0] = opt("TRAFFIC", s.mapTrfc, func(u *Unit) { u.set.mapTrfc = !u.set.mapTrfc })
		k[1] = opt("PROFILE", s.mapProf, func(u *Unit) { u.set.mapProf = !u.set.mapProf })
		k[2] = opt("TOPO", s.mapTopo, func(u *Unit) { u.set.mapTopo = !u.set.mapTopo })
		k[3] = opt("TERRAIN", s.mapTerr, func(u *Unit) { u.set.mapTerr = !u.set.mapTerr })
		aw := []string{"AIRWAYS", "AIRWY ON", "AIRWY LO", "AIRWY HI"}[s.mapAirwy]
		k[4] = opt(aw, s.mapAirwy > 0, func(u *Unit) { u.set.mapAirwy = (u.set.mapAirwy + 1) % 4 })
		k[5] = greyKey("STRMSCP")
		k[6] = greyKey("NEXRAD")
		k[7] = greyKey("XM LTNG")
		k[8] = greyKey("METAR")
		k[9] = opt("LEGEND", s.legend, func(u *Unit) { u.set.legend = !u.set.legend })
		k[10] = sk("BACK", back)
		return k
	}
	if u.path() != "" { // a level the page no longer has
		u.sk = nil
	}
	k[0] = sk("ENGINE", func(u *Unit) { u.sk = []string{"ENGINE"} })
	k[11] = greyKey("CHKLIST")
	switch u.page() {
	case pgNavMap:
		k[2] = sk("MAP", level("MAP"))
		dc := "DCLTR"
		if s.mapDcltr > 0 {
			dc = "DCLTR-" + string(rune('0'+s.mapDcltr))
		}
		k[7] = opt(dc, s.mapDcltr > 0, func(u *Unit) { u.set.mapDcltr = (u.set.mapDcltr + 1) % 4 })
		k[8] = greyKey("SHW CHRT")
	case pgTrafficMap:
		// the traffic altitude range (PG 6.9): ABOVE, NORMAL, BELOW, UNREST
		for i, l := range []string{"NORMAL", "ABOVE", "BELOW", "UNREST"} {
			i := i
			k[5+i] = opt(l, s.trfcMode == i, func(u *Unit) { u.set.trfcMode = i })
		}
	case pgActiveFPL:
		k[2] = greyKey("MAP")
		k[3] = greyKey("NEW WPT")
		k[4] = opt("VIEW", s.fplWide, func(u *Unit) { u.set.fplWide = !u.set.fplWide })
		k[5] = greyKey("VNV PROF")
		k[6] = greyKey("CNCL VNV")
		k[7] = greyKey("VNV ->")
		k[8] = greyKey("ATK OFST")
		k[9] = sk("ACT LEG", func(u *Unit) { u.fplActivateLeg() })
		k[10] = greyKey("SHW CHRT")
	case pgCatalog:
		k[3] = greyKey("NEW")
		k[4] = greyKey("EDIT")
		k[5] = sk("INVERT", func(u *Unit) { u.catalogAction("invert") })
		k[6] = sk("DELETE", func(u *Unit) { u.catalogAction("delete") })
		k[7] = sk("COPY", func(u *Unit) { u.catalogAction("copy") })
		k[9] = greyKey("IMPORT")
		k[10] = greyKey("EXPORT")
	case pgAirport:
		k[6] = opt("INFO-1", true, nil)
		k[7] = greyKey("INFO-2")
		k[8] = sk("DP", func(u *Unit) { u.procFromPage(procDep) })
		k[9] = sk("STAR", func(u *Unit) { u.procFromPage(procArr) })
		k[10] = sk("APR", func(u *Unit) { u.procFromPage(procApr) })
	case pgNrstAirports, pgNrstVOR, pgNrstFreq, pgNrstAirspace:
		u.nrstKeys(&k)
	}
	return k
}

// engineKeys are ENGINE, LEAN and SYSTEM, which select the EIS display
// (PG 3.1 to 3.3), and SYSTEM's own keys.
func (u *Unit) engineKeys(k *[12]softkey) {
	s := &u.set
	k[0] = opt("ENGINE", s.engPage == 0, func(u *Unit) { u.set.engPage = 0; u.sk = []string{"ENGINE"} })
	k[1] = opt("LEAN", s.engPage == 1, func(u *Unit) { u.set.engPage = 1; u.sk = []string{"ENGINE", "LEAN"} })
	k[2] = opt("SYSTEM", s.engPage == 2, func(u *Unit) { u.set.engPage = 2; u.sk = []string{"ENGINE"} })
	if s.engPage == 2 {
		k[4] = sk("RST FUEL", func(u *Unit) { u.set.fuelUsed = 0 })
		k[5] = sk("GAL REM", level("GAL REM"))
	}
}

// adjustFuel changes the fuel totalizer's gallons remaining (PG 3.3).
func (u *Unit) adjustFuel(gal float64) {
	u.set.fuelRem = max(0, u.set.fuelRem+gal)
	u.set.fuelSet = true
}

// pressSoftkey runs softkey i (1..12).
func (u *Unit) pressSoftkey(i int) {
	if i < 1 || i > 12 {
		return
	}
	k := u.softkeys()[i-1]
	if k.grey || k.act == nil {
		return
	}
	k.act(u)
}

// obsAllowed reports whether the OBS softkey works: GPS is the CDI source
// and a leg is active (PG 5.11, OBS mode).
func (u *Unit) obsAllowed() bool {
	return u.sol.Active && !u.cdiVLOC
}

// pressOBS toggles OBS mode (PG 5.11).
func (u *Unit) pressOBS() {
	if obs, _ := u.Nav.OBS(); !obs {
		u.Nav.SetOBSCourse(u.sol.DTKMag)
	}
	u.Nav.PressOBS()
	u.recompute()
}

// identAt is when the transponder ident was last pressed: IDNT shows for
// 18 seconds (PG 4.4).
const identTime = 18 * time.Second

// ident sends the transponder ident (PG 4.4). It does nothing in
// standby, and from a transponder level it returns to the top level.
func (u *Unit) ident() {
	if u.xpdrMode() == fs.TransponderStateStby {
		return
	}
	u.ctl.Set("TRANSPONDER_IDENT", 0, 1)
	u.identAt = u.now()
	if strings.HasPrefix(u.path(), "XPDR") {
		u.sk, u.xcode = nil, ""
	}
}

// xpdrSet returns an action that sets the transponder mode.
func xpdrSet(mode string) func(u *Unit) {
	return func(u *Unit) {
		u.xgnd = false
		u.xmode, u.xmodeAt = mode, u.now()
		u.ctl.SetString("TRANSPONDER_STATE", 0, mode)
	}
}

// xpdrGnd selects ground mode (PG 4.4). The simulators have no ground
// mode: the transponder is switched on, and the display shows GND.
func (u *Unit) xpdrGnd() {
	xpdrSet(fs.TransponderStateOn)(u)
	u.xgnd = true
}

// xpdrVFR enters the VFR code, 1200; pressing it again restores the code
// before (PG 4.4).
func (u *Unit) xpdrVFR() {
	if u.xvfr != "" {
		u.sendCode(u.xvfr)
		u.xvfr = ""
		return
	}
	u.xvfr = u.xcodeNow()
	if u.xvfr == "" {
		u.xvfr = "1200"
	}
	u.sendCode("1200")
}

// startCode starts code entry with the softkeys (PG 4.4).
func (u *Unit) startCode() {
	u.xcode = ""
	u.xcodeAt = u.now()
}

// codeDigit enters a code digit. Five seconds after the fourth digit the
// code becomes active (PG 4.4; tick).
func (u *Unit) codeDigit(d int) {
	if len(u.xcode) >= 4 {
		u.xcode = ""
	}
	u.xcode += string(rune('0' + d))
	u.xcodeAt = u.now()
}

// codeBksp moves the code cursor back a digit (PG 4.4).
func (u *Unit) codeBksp() {
	if n := len(u.xcode); n > 0 {
		u.xcode = u.xcode[:n-1]
	}
	u.xcodeAt = u.now()
}

// codeTick finishes or cancels code entry (PG 4.4): a full code becomes
// active five seconds after its fourth digit; an entry not continued
// within ten seconds is cancelled. Called with the lock held.
func (u *Unit) codeTick() {
	if u.path() != "XPDR/CODE" || u.xcodeAt.IsZero() {
		return
	}
	idle := u.now().Sub(u.xcodeAt)
	switch {
	case len(u.xcode) == 4 && idle >= 5*time.Second:
		u.sendCode(u.xcode)
		u.xcode, u.xcodeAt = "", time.Time{}
		u.sk = []string{"XPDR"}
	case len(u.xcode) < 4 && idle >= 10*time.Second:
		u.xcode, u.xcodeAt = "", time.Time{}
	}
}

// sendCode sends a squawk code to the XPDR system.
func (u *Unit) sendCode(code string) {
	v := 0
	for _, c := range code {
		v = v*10 + int(c-'0')
	}
	u.xshown, u.xshownAt = code, u.now()
	u.ctl.Set("TRANSPONDER", 0, float32(v))
}

// xpdrMode is the transponder mode shown: the one just selected until the
// system reports it.
func (u *Unit) xpdrMode() string {
	if u.xmode != "" && u.now().Sub(u.xmodeAt) < pendTime {
		return u.xmode
	}
	return u.xbus.State
}

// xcodeNow is the code shown, without the one being entered.
func (u *Unit) xcodeNow() string {
	if u.xshown != "" && u.now().Sub(u.xshownAt) < pendTime {
		return u.xshown
	}
	return u.xbus.Code
}

// stdBaro sets the standard altimeter setting, 29.92 inHg (PG 1.6).
func (u *Unit) stdBaro() {
	u.setPending("BARO", 1013.25)
	u.ctl.Set("BARO_SETTING_MB", 0, 1013.25)
}

// planOf is a convenience for tests: the FMS plan.
func (u *Unit) planOf() *nav.FlightPlan { return u.Nav.Plan() }
