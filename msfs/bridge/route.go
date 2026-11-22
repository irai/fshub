package bridge

import (
	"encoding/binary"
	"math"
	"strings"
)

// ICAO is an MSFS facility identifier (FsRouteIcao).
type ICAO struct {
	Type    byte   // 'A' airport, 'V' VOR, 'N' NDB, 'W' waypoint, 'R' runway, 'U' user; 0 none
	Region  string // two letters, e.g. "YM"
	Airport string // owning airport for terminal fixes and runways
	Ident   string
}

// IsZero reports whether the identifier is empty.
func (i ICAO) IsZero() bool { return i.Type == 0 && i.Ident == "" }

// AltitudeKind says how Altitude.Value is expressed.
type AltitudeKind uint8

const (
	AltNone        AltitudeKind = 0
	AltFeet        AltitudeKind = 1
	AltFlightLevel AltitudeKind = 2
)

// Altitude is a route altitude: feet, or a flight level number (350).
type Altitude struct {
	Kind  AltitudeKind
	Value int32
}

// Feet returns the altitude in feet (flight levels × 100); 0 for none.
func (a Altitude) Feet() int32 {
	switch a.Kind {
	case AltFeet:
		return a.Value
	case AltFlightLevel:
		return a.Value * 100
	}
	return 0
}

// VisualPattern is a visual departure/approach pattern from the EFB
// (FsVisualPattern; pattern numbers in PROTOCOL.md). Pattern 0 means none.
type VisualPattern struct {
	Pattern     int32
	LeftTraffic bool
	Distance    float32
	Altitude    float32
}

// ApproachType is the approach procedure type (FsApproachProcedureType).
type ApproachType uint8

const (
	ApproachNone ApproachType = iota
	ApproachGPS
	ApproachVOR
	ApproachNDB
	ApproachILS
	ApproachLOC
	ApproachSDF
	ApproachLDA
	ApproachVORDME
	ApproachNDBDME
	ApproachRNAV
	ApproachLOCBackCourse
)

// Approach identifies the selected approach: type, runway ("27L") and
// suffix ("Z").
type Approach struct {
	Type   ApproachType
	Runway string
	Suffix string
}

// LegKind is the kind of an en route leg.
type LegKind uint8

const (
	LegFix                  LegKind = 0 // a facility (Fix)
	LegLatLon               LegKind = 1 // Lat/Lon
	LegPointBearingDistance LegKind = 2 // Ref + BearingTrue/DistanceNM
)

// Leg is one en route leg. Via is the airway the fix is reached by: the leg
// is the airway exit and the airway's intermediate fixes are not listed.
type Leg struct {
	Kind        LegKind
	Fix         ICAO
	Via         string
	Name        string // human-readable name (user waypoints, POIs)
	Altitude    Altitude
	Lat, Lon    float64  // LegLatLon
	Ref         ICAO     // LegPointBearingDistance
	BearingTrue float64  // degrees true from Ref
	DistanceNM  float64  // from Ref
	Ext         []Record // records this package does not know, kept as received
}

// Route is a planned route as shown on the EFB (FsPlannedRoute).
// Runways are "04", "27L", or compass names ("N", "NE"...) for water.
type Route struct {
	DepartureAirport    ICAO
	DepartureRunway     string
	Departure           string // SID
	DepartureTransition string
	DeparturePattern    VisualPattern
	DestinationAirport  ICAO
	DestinationRunway   string
	Arrival             string // STAR
	ArrivalTransition   string
	Approach            Approach
	ApproachTransition  string
	ApproachPattern     VisualPattern
	Cruise              Altitude
	VFR                 bool
	Legs                []Leg
	Ext                 []Record // records this package does not know, kept as received
}

func putPadded(dst []byte, s string) {
	copy(dst, s)
}

func trimNul(b []byte) string {
	if i := strings.IndexByte(string(b), 0); i >= 0 {
		b = b[:i]
	}
	return string(b)
}

func (w *Writer) icao(tag Tag, i ICAO) {
	if i.IsZero() {
		return
	}
	p := w.rec(tag, 19)
	p[0] = i.Type
	putPadded(p[1:3], i.Region)
	putPadded(p[3:11], i.Airport)
	putPadded(p[11:19], i.Ident)
}

func (r Record) icao() ICAO {
	if len(r.Value) < 19 {
		return ICAO{}
	}
	v := r.Value
	return ICAO{Type: v[0], Region: trimNul(v[1:3]), Airport: trimNul(v[3:11]), Ident: trimNul(v[11:19])}
}

func (w *Writer) alt(tag Tag, a Altitude) {
	if a.Kind == AltNone {
		return
	}
	p := w.rec(tag, 5)
	p[0] = uint8(a.Kind)
	binary.LittleEndian.PutUint32(p[1:], uint32(a.Value))
}

func (r Record) alt() Altitude {
	if len(r.Value) < 5 || r.Value[0] > uint8(AltFlightLevel) {
		return Altitude{}
	}
	a := Altitude{Kind: AltitudeKind(r.Value[0]), Value: int32(binary.LittleEndian.Uint32(r.Value[1:]))}
	if a.Kind == AltNone {
		a.Value = 0
	}
	return a
}

func (w *Writer) pattern(tag Tag, p VisualPattern) {
	if p.Pattern == 0 {
		return
	}
	b := w.rec(tag, 13)
	binary.LittleEndian.PutUint32(b, uint32(p.Pattern))
	if p.LeftTraffic {
		b[4] = 1
	}
	binary.LittleEndian.PutUint32(b[5:], math.Float32bits(p.Distance))
	binary.LittleEndian.PutUint32(b[9:], math.Float32bits(p.Altitude))
}

func (r Record) pattern() VisualPattern {
	if len(r.Value) < 13 {
		return VisualPattern{}
	}
	v := r.Value
	return VisualPattern{
		Pattern:     int32(binary.LittleEndian.Uint32(v)),
		LeftTraffic: v[4] != 0,
		Distance:    math.Float32frombits(binary.LittleEndian.Uint32(v[5:])),
		Altitude:    math.Float32frombits(binary.LittleEndian.Uint32(v[9:])),
	}
}

// Route writes a ROUTE container record.
func (w *Writer) Route(r Route) {
	m := w.Open(TagRoute)
	w.icao(TagDepAirport, r.DepartureAirport)
	w.Str(TagDepRunway, r.DepartureRunway)
	w.Str(TagDepProc, r.Departure)
	w.Str(TagDepTrans, r.DepartureTransition)
	w.pattern(TagDepPattern, r.DeparturePattern)
	w.icao(TagDstAirport, r.DestinationAirport)
	w.Str(TagDstRunway, r.DestinationRunway)
	w.Str(TagArrProc, r.Arrival)
	w.Str(TagArrTrans, r.ArrivalTransition)
	if r.Approach.Type != ApproachNone {
		a := w.Open(TagApproach)
		w.U8(TagAppType, uint8(r.Approach.Type))
		w.Str(TagAppRunway, r.Approach.Runway)
		w.Str(TagAppSuffix, r.Approach.Suffix)
		w.Close(a)
	}
	w.Str(TagAppTrans, r.ApproachTransition)
	w.pattern(TagAppPattern, r.ApproachPattern)
	w.alt(TagCruiseAlt, r.Cruise)
	var vfr uint8
	if r.VFR {
		vfr = 1
	}
	w.U8(TagRules, vfr)
	for _, g := range r.Legs {
		l := w.Open(TagLeg)
		w.U8(TagLegKind, uint8(g.Kind))
		switch g.Kind {
		case LegLatLon:
			w.F64x2(TagLatLon, g.Lat, g.Lon)
		case LegPointBearingDistance:
			w.icao(TagPBDRef, g.Ref)
			w.F64x2(TagPBD, g.BearingTrue, g.DistanceNM)
		default:
			w.icao(TagFix, g.Fix)
		}
		w.Str(TagVia, g.Via)
		w.Str(TagName, g.Name)
		w.alt(TagAlt, g.Altitude)
		for _, e := range g.Ext {
			w.Raw(e.Tag, e.Value)
		}
		w.Close(l)
	}
	for _, e := range r.Ext {
		w.Raw(e.Tag, e.Value)
	}
	w.Close(m)
}

// DecodeRoute reads a ROUTE container record.
func DecodeRoute(rec Record) (Route, error) {
	recs, err := DecodeRecords(rec.Value)
	if err != nil {
		return Route{}, err
	}
	var r Route
	for _, f := range recs {
		switch f.Tag {
		case TagDepAirport:
			r.DepartureAirport = f.icao()
		case TagDepRunway:
			r.DepartureRunway = f.Str()
		case TagDepProc:
			r.Departure = f.Str()
		case TagDepTrans:
			r.DepartureTransition = f.Str()
		case TagDepPattern:
			r.DeparturePattern = f.pattern()
		case TagDstAirport:
			r.DestinationAirport = f.icao()
		case TagDstRunway:
			r.DestinationRunway = f.Str()
		case TagArrProc:
			r.Arrival = f.Str()
		case TagArrTrans:
			r.ArrivalTransition = f.Str()
		case TagApproach:
			if r.Approach, err = decodeApproach(f); err != nil {
				return Route{}, err
			}
		case TagAppTrans:
			r.ApproachTransition = f.Str()
		case TagAppPattern:
			r.ApproachPattern = f.pattern()
		case TagCruiseAlt:
			r.Cruise = f.alt()
		case TagRules:
			r.VFR = f.U8() == 1
		case TagLeg:
			g, err := decodeLeg(f)
			if err != nil {
				return Route{}, err
			}
			r.Legs = append(r.Legs, g)
		default:
			r.Ext = append(r.Ext, f)
		}
	}
	return r, nil
}

func decodeApproach(rec Record) (Approach, error) {
	recs, err := DecodeRecords(rec.Value)
	var a Approach
	for _, f := range recs {
		switch f.Tag {
		case TagAppType:
			if t := ApproachType(f.U8()); t <= ApproachLOCBackCourse {
				a.Type = t
			}
		case TagAppRunway:
			a.Runway = f.Str()
		case TagAppSuffix:
			a.Suffix = f.Str()
		}
	}
	return a, err
}

func decodeLeg(rec Record) (Leg, error) {
	recs, err := DecodeRecords(rec.Value)
	if err != nil {
		return Leg{}, err
	}
	var g Leg
	for _, f := range recs {
		switch f.Tag {
		case TagLegKind:
			if k := LegKind(f.U8()); k <= LegPointBearingDistance {
				g.Kind = k
			}
		case TagFix:
			g.Fix = f.icao()
		case TagVia:
			g.Via = f.Str()
		case TagName:
			g.Name = f.Str()
		case TagAlt:
			g.Altitude = f.alt()
		case TagLatLon:
			g.Lat, g.Lon = f.F64x2()
		case TagPBDRef:
			g.Ref = f.icao()
		case TagPBD:
			g.BearingTrue, g.DistanceNM = f.F64x2()
		default:
			g.Ext = append(g.Ext, f)
		}
	}
	return g, nil
}
