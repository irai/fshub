package efis

import (
	"sort"
	"strconv"
	"sync"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/cockpit"
	"github.com/irai/fshub/panels/navbus"
)

// Nav is what a CDI or HSI shows for the selected CDI source: the coupled
// navigator's NAV_SOLUTION on GPS, the simulator's NAV_RECEIVER on VLOC.
type Nav struct {
	OK     bool // a source is selected
	VLOC   bool
	Name   string // "GPS1", "GPS2", "VOR1", "LOC1"
	Valid  bool   // the source has a usable deviation
	Crs    float64
	Dev    float64 // full scale = ±1 (two dots)
	ToFrom uint8   // labels.ToFrom*
	Ident  string
	DisNM  float64
	DisOK  bool
	Phase  string // GPS flight phase: ENR, TERM, LPV...
	OBS    string // "OBS", "SUSP" or ""
	GSOK   bool
	GSDev  float64 // glideslope diamond, ±1 full scale, positive = up (aircraft below the path)
	Src    bus.Addr
	Brg    float64 // bearing to the VOR, for CRS sync
	BrgOK  bool
	// the VOR1 course preset while GPS is the source: NAV 1's OBS, ready
	// for when the pilot switches to VLOC
	Preset   float64
	PresetOK bool
	// VNAV from the navigator (VERT_SOLUTION)
	VNAVOK       bool
	VSRFPM       float64 // vertical speed required
	VNAVTargetFt float64
}

// VNAVFullScaleFt is the VDI full scale for navigator VNAV.
const VNAVFullScaleFt = 500

// ReadNav reads the selected CDI source (CDI_SOURCE) from the bus.
func ReadNav(port bus.Port) Nav {
	fresh := func(l labels.Label, src bus.Addr) ([]byte, bool) {
		s, ok := Latest(port, l, src)
		return s.Rec, ok
	}
	rec, ok := fresh(labels.CDISource, 0)
	if !ok {
		return Nav{}
	}
	src := labels.DecodeCDISource(rec)
	return ReadNavSource(port, bus.Addr(src.Src), src.VLOC)
}

// ReadNavSource reads one CDI source whatever the selected one is: the
// navigator at src, or NAV 1 when vloc. A display that keeps its own CDI
// source (the GI 275's Standby SYNC off) reads its choice this way.
func ReadNavSource(port bus.Port, srcAddr bus.Addr, vloc bool) Nav {
	fresh := func(l labels.Label, src bus.Addr) ([]byte, bool) {
		s, ok := Latest(port, l, src)
		return s.Rec, ok
	}
	v := Nav{OK: true, VLOC: vloc, Src: srcAddr}
	if vloc {
		v.Name = "VOR1"
		if rec, ok := fresh(labels.NavReceiver, 0); ok {
			n := VLOCFrom(labels.DecodeNavReceiver(rec))
			v.Crs, v.Dev, v.Valid, v.ToFrom = n.Crs, n.Dev, n.Valid, n.ToFrom
			v.Ident, v.DisNM, v.DisOK = n.Ident, n.DisNM, n.DisOK
			v.Brg, v.BrgOK = n.Brg, n.BrgOK
			if n.LOC {
				v.Name = "LOC1"
				v.GSOK, v.GSDev = n.GSOK, n.GSDev
			}
		}
		return v
	}
	v.Name = "GPS" + strconv.Itoa(GPSNumber(port, srcAddr))
	if rec, ok := fresh(labels.NavReceiver, 0); ok {
		v.Preset, v.PresetOK = float64(labels.DecodeNavReceiver(rec).ObsCourseMag), true
	}
	if rec, ok := fresh(labels.NavSolution, v.Src); ok {
		n := labels.DecodeNavSolution(rec)
		v.Valid = n.Valid && n.Active
		v.Crs = float64(n.DTKMag)
		if n.CDIScaleNM > 0 {
			// right of course: XTK > 0, the needle goes left
			v.Dev = -float64(n.XTKNM / n.CDIScaleNM)
		}
		v.ToFrom, v.Ident, v.DisNM, v.DisOK = n.ToFrom, n.ToIdent, float64(n.DISNM), v.Valid
		v.Phase, v.OBS = n.Phase, n.OBSAnnun
		if n.GPValid && n.GPFullScaleFt > 0 {
			// the approach glidepath (magenta diamond): above the path the
			// diamond is below centre
			v.GSOK, v.GSDev = true, -float64(n.GPDevFt/n.GPFullScaleFt)
			return v
		}
	}
	if rec, ok := fresh(labels.VertSolution, v.Src); ok {
		vs := labels.DecodeVertSolution(rec)
		if vs.Valid {
			// VNAV from the navigator: the VDI with the V source, full
			// scale ±500 ft (above the path the diamond is below centre),
			// the required vertical speed and the target altitude
			v.GSOK, v.GSDev = true, -float64(vs.VDIFt)/VNAVFullScaleFt
			v.VNAVOK, v.VSRFPM, v.VNAVTargetFt = true, float64(vs.VSReqFPM), float64(vs.TargetAltFt)
		}
	}
	return v
}

// GPSNumber is the GPS system the navigator at addr is a unit of
// (panels/avsys): 1 unless the cockpit profile moves it.
func GPSNumber(port bus.Port, addr bus.Addr) int {
	if p, ok := port.Directory().Get(addr); ok {
		return avsys.Number(cockpit.Current(port), p, avsys.GPS)
	}
	return 1
}

// CDIOption is a CDI source a display's CDI button can select.
type CDIOption struct {
	Addr bus.Addr // the navigator; with VLOC, the one that stays coupled
	VLOC bool
	GPS  int // the GPS system's number; 0 for VLOC
}

// CDIOptions lists the CDI sources in the order the CDI button steps
// through them: each GPS system that has a navigator, then VLOC. Several
// navigators on one GPS system are units of that system and show the same
// state (panels/avsys), so they are one source, not one each: with every
// navigator on GPS 1 the button goes GPS1, VOR1, GPS1. A system's source
// is its active unit, else its first navigator.
func CDIOptions(port bus.Port) []CDIOption {
	prof := cockpit.Current(port)
	first := map[int]bus.Addr{}
	var nums []int
	for _, s := range navbus.NavSources(port.Directory()) {
		n := avsys.Number(prof, s, avsys.GPS)
		if _, ok := first[n]; !ok {
			first[n] = s.Addr
			nums = append(nums, n)
		}
		if a, ok := avsys.ActiveUnit(port, avsys.GPS, n); ok && a == s.Addr {
			first[n] = a
		}
	}
	if len(nums) == 0 {
		return nil
	}
	sort.Ints(nums)
	var out []CDIOption
	for _, n := range nums {
		out = append(out, CDIOption{Addr: first[n], GPS: n})
	}
	return append(out, CDIOption{Addr: first[nums[0]], VLOC: true})
}

// NextCDI is the option n steps on from the source cdi shows. A source on
// none of the options counts as VLOC, the last.
func NextCDI(port bus.Port, opts []CDIOption, cdi Nav, n int) CDIOption {
	cur := len(opts) - 1
	if cdi.OK && !cdi.VLOC {
		num := GPSNumber(port, cdi.Src)
		for i, o := range opts {
			if !o.VLOC && o.GPS == num {
				cur = i
			}
		}
	}
	return opts[((cur+n)%len(opts)+len(opts))%len(opts)]
}

// Bearing is what a bearing pointer shows.
type Bearing struct {
	Src   string // "NAV1", "GPS1", "GPS2"; "" when off
	OK    bool   // the source has a bearing (else the pointer is absent)
	Brg   float64
	Ident string
	DisNM float64
	DisOK bool
}

// ReadBearing reads a bearing pointer's source: NAV1 from the simulator's
// NAV_RECEIVER (absent on a localizer), GPS1 from the navigator coupled
// to the CDI, else the first one, GPS2 from the second navigator.
func ReadBearing(port bus.Port, src string, cdi Nav) Bearing {
	b := Bearing{Src: src}
	if port == nil {
		return b
	}
	fresh := func(l labels.Label, src bus.Addr) ([]byte, bool) {
		s, ok := Latest(port, l, src)
		return s.Rec, ok
	}
	solution := func(addr bus.Addr) {
		if rec, ok := fresh(labels.NavSolution, addr); ok && addr != 0 {
			n := labels.DecodeNavSolution(rec)
			b.OK = n.Valid && n.Active
			b.Brg, b.Ident, b.DisNM, b.DisOK = float64(n.BRGMag), n.ToIdent, float64(n.DISNM), true
		}
	}
	switch src {
	case "GPS2":
		if srcs := navbus.NavSources(port.Directory()); len(srcs) >= 2 {
			solution(srcs[1].Addr)
		}
	case "NAV1":
		if rec, ok := fresh(labels.NavReceiver, 0); ok {
			n := labels.DecodeNavReceiver(rec)
			b.OK = n.BearingValid && !n.GlideslopeValid && n.Source != "GPS"
			b.Brg, b.Ident, b.DisNM, b.DisOK = float64(n.BearingMag), n.StationIdent, float64(n.DistanceNM), n.DistanceNM > 0
		}
	case "GPS", "GPS1":
		addr := cdi.Src
		if !cdi.OK || cdi.VLOC || addr == 0 {
			if srcs := navbus.NavSources(port.Directory()); len(srcs) > 0 {
				addr = srcs[0].Addr
			}
		}
		solution(addr)
	}
	return b
}

// Plans keeps the flight plans the navigators share (navbus.WatchPlans).
// Its methods are safe for concurrent use.
type Plans struct {
	mu sync.Mutex
	m  map[bus.Addr]nav.SharedPlan
}

// Watch starts following the navigators' plans on port.
func (p *Plans) Watch(port bus.Port) {
	navbus.WatchPlans(port, func(owner bus.Addr, sp nav.SharedPlan) {
		p.mu.Lock()
		if p.m == nil {
			p.m = map[bus.Addr]nav.SharedPlan{}
		}
		p.m[owner] = sp
		p.mu.Unlock()
	})
}

// Set records owner's plan, as Watch does.
func (p *Plans) Set(owner bus.Addr, sp nav.SharedPlan) {
	p.mu.Lock()
	if p.m == nil {
		p.m = map[bus.Addr]nav.SharedPlan{}
	}
	p.m[owner] = sp
	p.mu.Unlock()
}

// Active is the flight plan of the navigator coupled to the CDI, else the
// newest plan any navigator shares.
func (p *Plans) Active(cdi Nav) (nav.SharedPlan, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if sp, ok := p.m[cdi.Src]; ok && cdi.OK {
		return sp, true
	}
	for _, sp := range p.m {
		return sp, true
	}
	return nav.SharedPlan{}, false
}
