package msfs

// Airport procedures from the simulator's own navigation database (kept up
// to date by the simulator, AIRAC cycle), through the SimConnect Facilities
// API: one SimConnect_RequestFacilityData per airport returns the airport,
// its runways, approaches (transitions, final and missed approach legs),
// departures and arrivals (runway transitions, common legs, en route
// transitions) as a burst of RECV_FACILITY_DATA messages, each carrying the
// fields of one struct packed in definition order.
//
// Field names and types follow the SDK page for
// SimConnect_AddToFacilityDefinition. Units are converted here: metres to
// feet / nautical miles, so callers get aviation units.

import (
	"encoding/binary"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"sync"
	"sync/atomic"
	"time"

	"github.com/irai/fshub/simconnect"
)

// FacilityLeg is one procedure leg (ARINC 424 path and terminator).
type FacilityLeg struct {
	Type         string // "IF", "TF", "CF", "RF", "AF", "HM", ...; "" if unknown
	FixIdent     string
	FixRegion    string
	FixType      byte // 'A' airport, 'V' VOR, 'N' NDB, 'W' waypoint, 'R' runway; 0 none
	FixLat       float64
	FixLon       float64
	FlyOver      bool
	Turn         byte   // 'L', 'R' or 0
	Origin       string // recommended navaid ident
	OriginRegion string
	OriginType   byte
	OriginLat    float64
	OriginLon    float64
	Theta        float64 // degrees, from the navaid to the fix
	Rho          float64 // NM from the navaid
	Course       float64 // degrees
	CourseTrue   bool    // Course and Theta are true (else magnetic)
	DistNM       float64 // route distance, NM (0 when given in minutes)
	Minutes      float64 // route distance in minutes (holds)
	AltDesc      byte    // ' ' at, '+' at or above, '-' at or below, 'B' between; 0 none
	Alt1Ft       float64
	Alt2Ft       float64
	SpeedKt      float64
	VertAngle    float64 // degrees as given by the simulator; 0 none
	Center       string  // RF arc centre ident
	CenterLat    float64
	CenterLon    float64
	RadiusNM     float64
	IAF, IF      bool
	FAF, MAP     bool
}

// FacilityTransition is a named sequence of legs: an approach transition
// (Name is the IAF), a SID/STAR en route transition, or a runway
// transition (Runway set, e.g. "04", "22L").
type FacilityTransition struct {
	Name   string
	Runway string
	Legs   []FacilityLeg
}

// FacilityApproach is one approach procedure.
type FacilityApproach struct {
	Type        int    // simulator approach type: 1 GPS, 2 VOR, 3 NDB, 4 ILS, 5 LOC, 6 SDF, 7 LDA, 8 VORDME, 9 NDBDME, 10 RNAV, 11 LOC BC
	Suffix      byte   // multiple-approach letter (Y, Z, A...), 0 none
	Runway      string // "04", "22L"; "" for circling approaches
	HasLPV      bool
	HasLNAVVNAV bool
	HasLP       bool
	Transitions []*FacilityTransition
	Final       []FacilityLeg
	Missed      []FacilityLeg
}

// FacilityProcedure is a departure (SID) or arrival (STAR).
type FacilityProcedure struct {
	Name    string
	Runways []*FacilityTransition // runway transitions
	Enroute []*FacilityTransition // en route transitions
	Common  []FacilityLeg
}

// FacilityRunway is one physical runway; the primary end is the one at
// Heading+180 from the centre.
type FacilityRunway struct {
	Lat, Lon  float64 // centre
	HeadingT  float64 // degrees true
	LengthFt  float64
	Primary   string // "04", "16R"
	Secondary string
}

// FacilityFrequency is one airport radio frequency.
type FacilityFrequency struct {
	Type int     // simulator type: 1 ATIS, 2 MULTICOM, 3 UNICOM, 4 CTAF, 5 GROUND, 6 TOWER, 7 CLEARANCE, 8 APPROACH, 9 DEPARTURE, 10 CENTER, 11 FSS, 12 AWOS, 13 ASOS, 14 CPT, 15 GCO
	MHz  float64 // e.g. 135.5
	Name string  // channel name, e.g. "RICHMOND TOWER"
}

// FacilityAirport is an airport with its procedures.
type FacilityAirport struct {
	Ident      string
	Region     string
	Name       string
	Lat, Lon   float64
	ElevFt     float64
	MagVar     float64 // as given by the simulator
	Runways    []FacilityRunway
	Approaches []*FacilityApproach
	Departures []*FacilityProcedure
	Arrivals   []*FacilityProcedure
	Freqs      []FacilityFrequency
}

var ErrFacilityNotFound = errors.New("facility not found")

// ---- field tables: one per struct, used both to define and to decode ----

type facKind int

const (
	fF64 facKind = iota
	fF32
	fI32
	fS8
	fS32
	fS64
)

type facField struct {
	name string
	kind facKind
}

func (k facKind) size() int {
	switch k {
	case fF64, fS8:
		return 8
	case fS32:
		return 32
	case fS64:
		return 64
	}
	return 4
}

var (
	facAirportFields = []facField{
		{"LATITUDE", fF64}, {"LONGITUDE", fF64}, {"ALTITUDE", fF64}, {"MAGVAR", fF32},
		{"NAME", fS32}, {"ICAO", fS8}, {"REGION", fS8},
	}
	facRunwayFields = []facField{
		{"LATITUDE", fF64}, {"LONGITUDE", fF64}, {"HEADING", fF32}, {"LENGTH", fF32},
		{"PRIMARY_NUMBER", fI32}, {"PRIMARY_DESIGNATOR", fI32},
		{"SECONDARY_NUMBER", fI32}, {"SECONDARY_DESIGNATOR", fI32},
	}
	facApproachFields = []facField{
		{"TYPE", fI32}, {"SUFFIX", fI32}, {"RUNWAY_NUMBER", fI32}, {"RUNWAY_DESIGNATOR", fI32},
		{"HAS_LPV", fI32}, {"HAS_LNAVVNAV", fI32}, {"HAS_LP", fI32},
	}
	facFreqFields     = []facField{{"TYPE", fI32}, {"FREQUENCY", fI32}, {"NAME", fS64}}
	facNameFields     = []facField{{"NAME", fS8}}
	facVORFields      = []facField{{"FREQUENCY", fI32}, {"NAME", fS64}, {"LOCALIZER", fF32}}
	facRwyTransFields = []facField{{"RUNWAY_NUMBER", fI32}, {"RUNWAY_DESIGNATOR", fI32}}
	facLegFields      = []facField{
		{"TYPE", fI32}, {"FIX_ICAO", fS8}, {"FIX_REGION", fS8}, {"FIX_TYPE", fI32},
		{"FIX_LATITUDE", fF64}, {"FIX_LONGITUDE", fF64},
		{"FLY_OVER", fI32}, {"DISTANCE_MINUTE", fI32}, {"TRUE_DEGREE", fI32}, {"TURN_DIRECTION", fI32},
		{"ORIGIN_ICAO", fS8}, {"ORIGIN_REGION", fS8}, {"ORIGIN_TYPE", fI32}, {"ORIGIN_LATITUDE", fF64}, {"ORIGIN_LONGITUDE", fF64},
		{"THETA", fF32}, {"RHO", fF32}, {"COURSE", fF32}, {"ROUTE_DISTANCE", fF32},
		{"APPROACH_ALT_DESC", fI32}, {"ALTITUDE1", fF32}, {"ALTITUDE2", fF32},
		{"SPEED_LIMIT", fF32}, {"VERTICAL_ANGLE", fF32},
		{"ARC_CENTER_FIX_ICAO", fS8}, {"ARC_CENTER_FIX_LATITUDE", fF64}, {"ARC_CENTER_FIX_LONGITUDE", fF64},
		{"RADIUS", fF32},
		{"IS_IAF", fI32}, {"IS_IF", fI32}, {"IS_FAF", fI32}, {"IS_MAP", fI32},
	}
)

// facRecord is one decoded struct.
type facRecord struct {
	num map[string]float64
	str map[string]string
}

func (r facRecord) i(name string) int     { return int(r.num[name]) }
func (r facRecord) b(name string) bool    { return r.num[name] != 0 }
func (r facRecord) f(name string) float64 { return r.num[name] }
func (r facRecord) s(name string) string  { return r.str[name] }
func (r facRecord) c(name string) byte    { return byte(r.num[name]) }

func decodeFac(fields []facField, b []byte) (facRecord, error) {
	r := facRecord{num: map[string]float64{}, str: map[string]string{}}
	off := 0
	for _, f := range fields {
		n := f.kind.size()
		if off+n > len(b) {
			return r, fmt.Errorf("facility data short: %d bytes, need %d at %s", len(b), off+n, f.name)
		}
		v := b[off : off+n]
		switch f.kind {
		case fF64:
			r.num[f.name] = math.Float64frombits(binary.LittleEndian.Uint64(v))
		case fF32:
			r.num[f.name] = float64(math.Float32frombits(binary.LittleEndian.Uint32(v)))
		case fI32:
			r.num[f.name] = float64(int32(binary.LittleEndian.Uint32(v)))
		case fS8, fS32, fS64:
			r.str[f.name] = simconnect.ToString(v)
		}
		off += n
	}
	return r, nil
}

// ---- request plumbing ----

type facilities struct {
	mu          sync.Mutex // one request at a time
	defineID    uint32     // airport definition
	navDefineID uint32     // VOR / localizer definition
	cur         atomic.Pointer[facRequest]

	fieldMu sync.Mutex
	fields  map[uint32]string // packet id -> definition entry, to name exceptions
}

type facRequest struct {
	id       uint32
	sendID   atomic.Uint32 // packet id of the RequestFacilityData
	b        *facBuild
	done     chan struct{}
	err      error
	notFound bool // the simulator rejected the ident
}

func (h *FS2020) addFacField(defineID uint32, name string) error {
	if err := h.simConnect.AddToFacilityDefinition(defineID, name); err != nil {
		return err
	}
	h.fac.fieldMu.Lock()
	if h.fac.fields == nil {
		h.fac.fields = map[uint32]string{}
	}
	h.fac.fields[h.simConnect.GetLastSentPacketID()] = name
	h.fac.fieldMu.Unlock()
	return nil
}

func (h *FS2020) defineFacStruct(defineID uint32, name string, fields []facField, children func() error) error {
	if err := h.addFacField(defineID, "OPEN "+name); err != nil {
		return err
	}
	for _, f := range fields {
		if err := h.addFacField(defineID, f.name); err != nil {
			return err
		}
	}
	if children != nil {
		if err := children(); err != nil {
			return err
		}
	}
	return h.addFacField(defineID, "CLOSE "+name)
}

// defineAirportFacility creates the facility definition used by
// AirportFacility (once per connection).
func (h *FS2020) defineAirportFacility() error {
	id := h.simConnect.NewDefineID()
	h.fac.defineID = id
	def := func(name string, fields []facField, children func() error) error {
		return h.defineFacStruct(id, name, fields, children)
	}
	legs := func(name string) func() error {
		return func() error { return def(name, facLegFields, nil) }
	}
	proc := func(name string) func() error {
		return func() error {
			return def(name, facNameFields, func() error {
				if err := def("RUNWAY_TRANSITION", facRwyTransFields, legs("APPROACH_LEG")); err != nil {
					return err
				}
				if err := def("ENROUTE_TRANSITION", facNameFields, legs("APPROACH_LEG")); err != nil {
					return err
				}
				return legs("APPROACH_LEG")()
			})
		}
	}
	return def("AIRPORT", facAirportFields, func() error {
		if err := def("RUNWAY", facRunwayFields, nil); err != nil {
			return err
		}
		if err := def("FREQUENCY", facFreqFields, nil); err != nil {
			return err
		}
		err := def("APPROACH", facApproachFields, func() error {
			if err := def("APPROACH_TRANSITION", facNameFields, legs("APPROACH_LEG")); err != nil {
				return err
			}
			if err := legs("FINAL_APPROACH_LEG")(); err != nil {
				return err
			}
			return legs("MISSED_APPROACH_LEG")()
		})
		if err != nil {
			return err
		}
		if err := proc("DEPARTURE")(); err != nil {
			return err
		}
		return proc("ARRIVAL")()
	})
}

// request sends one RequestFacilityData with the definition and waits for
// the assembled answer. Called with fac.mu held.
func (h *FS2020) request(defineID uint32, ident, region string, timeout time.Duration) (*facBuild, error) {
	req := &facRequest{id: h.simConnect.NewRequestID(), b: newFacBuild(), done: make(chan struct{})}
	h.fac.cur.Store(req)
	defer h.fac.cur.Store(nil)
	if err := h.simConnect.RequestFacilityData(defineID, req.id, ident, region); err != nil {
		return nil, err
	}
	// an ident the simulator does not know is answered with an exception
	// on this packet instead of RECV_FACILITY_DATA_END
	req.sendID.Store(h.simConnect.GetLastSentPacketID())
	select {
	case <-req.done:
	case <-time.After(timeout):
		return nil, fmt.Errorf("facility %s: no answer from the simulator in %v", ident, timeout)
	}
	if req.err != nil {
		return nil, req.err
	}
	if req.notFound {
		return nil, fmt.Errorf("%w: %s", ErrFacilityNotFound, ident)
	}
	return req.b, nil
}

// AirportFacility requests an airport and its procedures from the
// simulator's navigation database. It needs ListenAndServe running and
// waits up to timeout for the answer.
func (h *FS2020) AirportFacility(ident string, timeout time.Duration) (*FacilityAirport, error) {
	h.fac.mu.Lock()
	defer h.fac.mu.Unlock()
	if h.fac.defineID == 0 {
		if err := h.defineAirportFacility(); err != nil {
			h.fac.defineID = 0
			return nil, fmt.Errorf("facility definition: %w", err)
		}
	}
	b, err := h.request(h.fac.defineID, ident, "", timeout)
	if err != nil {
		return nil, err
	}
	if b.apt == nil {
		return nil, fmt.Errorf("%w: %s", ErrFacilityNotFound, ident)
	}
	return b.apt, nil
}

// FacilityNavaid is a VOR, VOR/DME or localizer from the simulator's
// navigation database.
type FacilityNavaid struct {
	Ident   string
	Name    string
	FreqKHz int     // e.g. 109100
	LocCrs  float64 // localizer course, degrees (0 for a VOR)
}

// NavaidFacility requests a VOR or localizer (ILS) by ident and region (the
// region may be empty).
func (h *FS2020) NavaidFacility(ident, region string, timeout time.Duration) (*FacilityNavaid, error) {
	h.fac.mu.Lock()
	defer h.fac.mu.Unlock()
	if h.fac.navDefineID == 0 {
		id := h.simConnect.NewDefineID()
		if err := h.defineFacStruct(id, "VOR", facVORFields, nil); err != nil {
			return nil, fmt.Errorf("facility definition: %w", err)
		}
		h.fac.navDefineID = id
	}
	b, err := h.request(h.fac.navDefineID, ident, region, timeout)
	if err != nil {
		return nil, err
	}
	if b.vor == nil {
		return nil, fmt.Errorf("%w: %s", ErrFacilityNotFound, ident)
	}
	b.vor.Ident = ident
	return b.vor, nil
}

// facilityData handles a RECV_FACILITY_DATA message (dispatch goroutine).
func (h *FS2020) facilityData(msg simconnect.Message) {
	req := h.fac.cur.Load()
	m, err := msg.ToRecvFacilityData()
	if req == nil || err != nil || m.UserRequestID != req.id || req.err != nil {
		return
	}
	if err := req.b.add(m); err != nil {
		req.err = err
	}
}

// facilityDataEnd handles RECV_FACILITY_DATA_END (dispatch goroutine).
func (h *FS2020) facilityDataEnd(msg simconnect.Message) {
	req := h.fac.cur.Load()
	if req == nil || msg.ToRecvFacilityDataEnd() != req.id {
		return
	}
	select {
	case <-req.done:
	default:
		close(req.done)
	}
}

// facilityException names the definition entry an exception refers to, if
// it was one of ours, and fails the pending request.
func (h *FS2020) facilityException(e simconnect.RecvException) bool {
	if req := h.fac.cur.Load(); req != nil && e.SendID != 0 && e.SendID == req.sendID.Load() {
		req.notFound = true
		select {
		case <-req.done:
		default:
			close(req.done)
		}
		return true
	}
	h.fac.fieldMu.Lock()
	name, ok := h.fac.fields[e.SendID]
	h.fac.fieldMu.Unlock()
	if !ok {
		return false
	}
	slog.Error("msfs: facility definition rejected", "entry", name, "exception", e.Exception)
	if req := h.fac.cur.Load(); req != nil {
		req.err = fmt.Errorf("facility definition entry %q rejected (exception %d)", name, e.Exception)
		select {
		case <-req.done:
		default:
			close(req.done)
		}
	}
	return true
}

// ---- assembling the struct tree ----

type facBuild struct {
	apt   *FacilityAirport
	vor   *FacilityNavaid
	nodes map[uint32]any

	lastApproach *FacilityApproach
	lastProc     *FacilityProcedure
	lastTrans    *FacilityTransition
}

func newFacBuild() *facBuild { return &facBuild{nodes: map[uint32]any{}} }

func (b *facBuild) add(m simconnect.RecvFacilityData) error {
	parent := b.nodes[m.ParentRequestID]
	switch m.Type {
	case simconnect.FACILITY_DATA_VOR:
		r, err := decodeFac(facVORFields, m.Data)
		if err != nil {
			return err
		}
		b.vor = &FacilityNavaid{Name: r.s("NAME"), FreqKHz: int(math.Round(r.f("FREQUENCY") / 1000)), LocCrs: r.f("LOCALIZER")}

	case simconnect.FACILITY_DATA_AIRPORT:
		r, err := decodeFac(facAirportFields, m.Data)
		if err != nil {
			return err
		}
		b.apt = &FacilityAirport{
			Ident: r.s("ICAO"), Region: r.s("REGION"), Name: r.s("NAME"),
			Lat: r.f("LATITUDE"), Lon: r.f("LONGITUDE"), ElevFt: r.f("ALTITUDE") / ftToM, MagVar: r.f("MAGVAR"),
		}
		b.nodes[m.UniqueRequestID] = b.apt

	case simconnect.FACILITY_DATA_RUNWAY:
		r, err := decodeFac(facRunwayFields, m.Data)
		if err != nil || b.apt == nil {
			return err
		}
		b.apt.Runways = append(b.apt.Runways, FacilityRunway{
			Lat: r.f("LATITUDE"), Lon: r.f("LONGITUDE"), HeadingT: r.f("HEADING"), LengthFt: r.f("LENGTH") / ftToM,
			Primary:   RunwayName(r.i("PRIMARY_NUMBER"), r.i("PRIMARY_DESIGNATOR")),
			Secondary: RunwayName(r.i("SECONDARY_NUMBER"), r.i("SECONDARY_DESIGNATOR")),
		})

	case simconnect.FACILITY_DATA_FREQUENCY:
		r, err := decodeFac(facFreqFields, m.Data)
		if err != nil || b.apt == nil {
			return err
		}
		if hz := r.f("FREQUENCY"); hz > 0 {
			b.apt.Freqs = append(b.apt.Freqs, FacilityFrequency{Type: r.i("TYPE"), MHz: math.Round(hz/1000) / 1000, Name: r.s("NAME")})
		}

	case simconnect.FACILITY_DATA_APPROACH:
		r, err := decodeFac(facApproachFields, m.Data)
		if err != nil || b.apt == nil {
			return err
		}
		a := &FacilityApproach{Type: r.i("TYPE"), Runway: RunwayName(r.i("RUNWAY_NUMBER"), r.i("RUNWAY_DESIGNATOR")),
			HasLPV: r.b("HAS_LPV"), HasLNAVVNAV: r.b("HAS_LNAVVNAV"), HasLP: r.b("HAS_LP")}
		if s := r.i("SUFFIX"); s > ' ' && s < 127 && s != '0' { // '0': no suffix
			a.Suffix = byte(s)
		}
		b.apt.Approaches = append(b.apt.Approaches, a)
		b.nodes[m.UniqueRequestID], b.lastApproach = a, a

	case simconnect.FACILITY_DATA_APPROACH_TRANSITION:
		r, err := decodeFac(facNameFields, m.Data)
		if err != nil {
			return err
		}
		a, ok := parent.(*FacilityApproach)
		if !ok {
			a = b.lastApproach
		}
		if a == nil {
			return nil
		}
		t := &FacilityTransition{Name: r.s("NAME")}
		a.Transitions = append(a.Transitions, t)
		b.nodes[m.UniqueRequestID], b.lastTrans = t, t

	case simconnect.FACILITY_DATA_DEPARTURE, simconnect.FACILITY_DATA_ARRIVAL:
		r, err := decodeFac(facNameFields, m.Data)
		if err != nil || b.apt == nil {
			return err
		}
		p := &FacilityProcedure{Name: r.s("NAME")}
		if m.Type == simconnect.FACILITY_DATA_DEPARTURE {
			b.apt.Departures = append(b.apt.Departures, p)
		} else {
			b.apt.Arrivals = append(b.apt.Arrivals, p)
		}
		b.nodes[m.UniqueRequestID], b.lastProc, b.lastTrans = p, p, nil

	case simconnect.FACILITY_DATA_RUNWAY_TRANSITION, simconnect.FACILITY_DATA_ENROUTE_TRANSITION:
		p, ok := parent.(*FacilityProcedure)
		if !ok {
			p = b.lastProc
		}
		if p == nil {
			return nil
		}
		t := &FacilityTransition{}
		if m.Type == simconnect.FACILITY_DATA_RUNWAY_TRANSITION {
			r, err := decodeFac(facRwyTransFields, m.Data)
			if err != nil {
				return err
			}
			t.Runway = RunwayName(r.i("RUNWAY_NUMBER"), r.i("RUNWAY_DESIGNATOR"))
			t.Name = "RW" + t.Runway
			p.Runways = append(p.Runways, t)
		} else {
			r, err := decodeFac(facNameFields, m.Data)
			if err != nil {
				return err
			}
			t.Name = r.s("NAME")
			p.Enroute = append(p.Enroute, t)
		}
		b.nodes[m.UniqueRequestID], b.lastTrans = t, t

	case simconnect.FACILITY_DATA_APPROACH_LEG, simconnect.FACILITY_DATA_FINAL_APPROACH_LEG, simconnect.FACILITY_DATA_MISSED_APPROACH_LEG:
		r, err := decodeFac(facLegFields, m.Data)
		if err != nil {
			return err
		}
		l := legFromRecord(r)
		switch m.Type {
		case simconnect.FACILITY_DATA_FINAL_APPROACH_LEG, simconnect.FACILITY_DATA_MISSED_APPROACH_LEG:
			a, ok := parent.(*FacilityApproach)
			if !ok {
				a = b.lastApproach
			}
			if a == nil {
				return nil
			}
			if m.Type == simconnect.FACILITY_DATA_FINAL_APPROACH_LEG {
				a.Final = append(a.Final, l)
			} else {
				a.Missed = append(a.Missed, l)
			}
		default:
			switch p := parent.(type) {
			case *FacilityTransition:
				p.Legs = append(p.Legs, l)
			case *FacilityProcedure:
				p.Common = append(p.Common, l)
			default:
				if b.lastTrans != nil {
					b.lastTrans.Legs = append(b.lastTrans.Legs, l)
				}
			}
		}
	}
	return nil
}

const ftToM = 0.3048 // nmToM is in gpsout.go

var facLegTypes = [...]string{"", "AF", "CA", "CD", "CF", "CI", "CR", "DF", "FA", "FC", "FD", "FM",
	"HA", "HF", "HM", "IF", "PI", "RF", "TF", "VA", "VD", "VI", "VM", "VR"}

func legFromRecord(r facRecord) FacilityLeg {
	l := FacilityLeg{
		FixIdent: r.s("FIX_ICAO"), FixRegion: r.s("FIX_REGION"), FixType: r.c("FIX_TYPE"),
		FixLat: r.f("FIX_LATITUDE"), FixLon: r.f("FIX_LONGITUDE"),
		FlyOver: r.b("FLY_OVER"),
		Origin:  r.s("ORIGIN_ICAO"), OriginRegion: r.s("ORIGIN_REGION"), OriginType: r.c("ORIGIN_TYPE"),
		OriginLat: r.f("ORIGIN_LATITUDE"), OriginLon: r.f("ORIGIN_LONGITUDE"),
		Theta: r.f("THETA"), Rho: r.f("RHO") / nmToM, Course: r.f("COURSE"), CourseTrue: r.b("TRUE_DEGREE"),
		SpeedKt: r.f("SPEED_LIMIT"), VertAngle: r.f("VERTICAL_ANGLE"),
		Center: r.s("ARC_CENTER_FIX_ICAO"), CenterLat: r.f("ARC_CENTER_FIX_LATITUDE"), CenterLon: r.f("ARC_CENTER_FIX_LONGITUDE"),
		RadiusNM: r.f("RADIUS") / nmToM,
		IAF:      r.b("IS_IAF"), IF: r.b("IS_IF"), FAF: r.b("IS_FAF"), MAP: r.b("IS_MAP"),
	}
	if t := r.i("TYPE"); t > 0 && t < len(facLegTypes) {
		l.Type = facLegTypes[t]
	}
	switch r.i("TURN_DIRECTION") {
	case 1:
		l.Turn = 'L'
	case 2:
		l.Turn = 'R'
	}
	if r.b("DISTANCE_MINUTE") {
		l.Minutes = r.f("ROUTE_DISTANCE")
	} else {
		l.DistNM = r.f("ROUTE_DISTANCE") / nmToM
	}
	switch r.i("APPROACH_ALT_DESC") {
	case 1:
		l.AltDesc = ' '
	case 2:
		l.AltDesc = '+'
	case 3:
		l.AltDesc = '-'
	case 4:
		l.AltDesc = 'B'
	}
	if l.AltDesc != 0 {
		l.Alt1Ft = math.Round(r.f("ALTITUDE1") / ftToM)
		l.Alt2Ft = math.Round(r.f("ALTITUDE2") / ftToM)
	}
	return l
}

// RunwayName returns "04", "22L" ... from the simulator's runway number and
// designator enums; "" for none. 37-44 are the compass-direction "runways"
// (water / helipads) and are named N, NE, E ...
func RunwayName(number, designator int) string {
	var s string
	switch {
	case number >= 1 && number <= 36:
		s = fmt.Sprintf("%02d", number)
	case number >= 37 && number <= 44:
		s = [...]string{"N", "NE", "E", "SE", "S", "SW", "W", "NW"}[number-37]
	default:
		return ""
	}
	switch designator {
	case 1:
		s += "L"
	case 2:
		s += "R"
	case 3:
		s += "C"
	case 4:
		s += "W"
	case 5:
		s += "A"
	case 6:
		s += "B"
	}
	return s
}
