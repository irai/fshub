package g1000

import "time"

// settings are the display options the softkeys and windows change. They
// are kept per display and are lost when fshub stops, as the G1000's
// softkey options return to their defaults at power-up (PG 1.6, DFLTS).
type settings struct {
	// PFD
	inset      bool    // the inset map (INSET, PG 1.6)
	insetDcltr int     // 0 all, 1 DCLTR-1 ... 3 DCLTR-3 (PG 1.6)
	insetTrfc  bool    // TRAFFIC on the inset
	insetTopo  bool    // TOPO on the inset
	insetTerr  bool    // TERRAIN on the inset
	insetNM    float64 // the inset's range
	wind       int     // 0 off, 1..3: OPTN 1..3 (PG 2.2, Wind Data)
	brg        [2]string
	arcHSI     bool // HSI FRMT: ARC HSI
	dme        bool // the DME information window (PG 1.6, DME softkey)
	meters     bool // ALT UNIT METERS: the metric altitude readouts
	hpa        bool // ALT UNIT HPA: the altimeter setting in hectopascals
	// synthetic vision (SYN VIS, PG 8): SYN TERR first; the others need it
	pathway  bool
	synTerr  bool
	hrznHdg  bool
	aptSigns bool

	// the ADF/DME window (adf.go)
	adfMode    int // adfModes
	dmeMode    int // dmeModes
	dmeHoldKHz int // the frequency HOLD keeps

	// timer and references (TMR/REF window, PG 2.1)
	timerUp   bool // count up (else down)
	timerOn   bool
	timerAt   time.Time     // when it was last started
	timerAcc  time.Duration // time counted before timerAt
	timerSet  time.Duration // the count-down's starting value
	vref      [4]bool       // Glide, Vr, Vx, Vy bugs on the tape
	minOn     bool          // baro minimums (PG 2.3, MDA/DH alerting)
	minFt     float64
	obsActive bool // the OBS softkey is lit

	// MFD
	mapNM     float64 // the navigation map's range
	mapTrfc   bool
	mapTopo   bool
	mapTerr   bool
	mapProf   bool // PROFILE: the vertical profile below the map
	mapAirwy  int  // 0 off, 1 AIRWY ON, 2 AIRWY LO, 3 AIRWY HI
	mapDcltr  int
	legend    bool
	engPage   int // 0 ENGINE, 1 LEAN, 2 SYSTEM (PG 3)
	fuelRem   float64
	fuelSet   bool    // the totalizer has been set (GAL REM)
	fuelUsed  float64 // gallons, since RST FUEL
	trfcMode  int     // traffic altitude range: 0 NORMAL, 1 ABOVE, 2 BELOW, 3 UNREST
	trfcNM    float64 // the traffic map's range
	fplWide   bool    // VIEW: the wide view of the active flight plan
	dataBar   [4]int  // MFD navigation status box fields (dataFields)
	hdgUp     bool    // map orientation: heading up (else north up)
	sqOff     [3]bool // COM squelch opened (COM VOL push)
	navIdent  [3]bool // NAV ident audio (NAV VOL push)
	comSpace  int     // COM channel spacing: 0 8.33 kHz, 1 25 kHz (AUX system setup)
	timeLocal bool    // the clock shows local time (else UTC)
}

// dataFields are the MFD navigation status box's choices (PG 5.1).
var dataFields = []string{"BRG", "DIS", "DTK", "END", "ESA", "ETA", "ETE", "FOB", "FOD", "GS", "MSA", "TAS", "TKE", "TRK", "VSR", "XTK"}

// fieldIdx returns a data field's index in dataFields.
func fieldIdx(name string) int {
	for i, f := range dataFields {
		if f == name {
			return i
		}
	}
	return 0
}

// defaultSettings are the power-up settings. The MFD data bar defaults
// are GS, DTK, TRK and ETE (PG 5.1).
func defaultSettings() settings {
	return settings{
		insetNM: 10, mapNM: 20, trfcNM: 12, timerUp: true, wind: 2, adfMode: 1,
		brg:     [2]string{"", ""},
		dataBar: [4]int{fieldIdx("GS"), fieldIdx("DTK"), fieldIdx("TRK"), fieldIdx("ETE")},
	}
}

// pfdDefaults are the settings DFLTS restores (PG 1.6: the PFD's default
// settings).
func (s *settings) pfdDefaults() {
	d := defaultSettings()
	s.wind, s.brg, s.arcHSI, s.dme, s.meters, s.hpa = d.wind, d.brg, d.arcHSI, d.dme, d.meters, d.hpa
	s.pathway, s.synTerr, s.hrznHdg, s.aptSigns = false, false, false, false
	s.inset = false
}

// timer returns the generic timer's value now.
func (s *settings) timer(now time.Time) time.Duration {
	t := s.timerAcc
	if s.timerOn {
		t += now.Sub(s.timerAt)
	}
	if s.timerUp {
		return t
	}
	return max(0, s.timerSet-t)
}
