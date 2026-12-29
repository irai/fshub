// Package simnav turns airport procedures read from the simulator's own
// navigation database (MSFS SimConnect Facilities API) into navdb
// procedures, so the navigator flies the simulator's current AIRAC SIDs,
// STARs and approaches worldwide.
//
// The data is licensed with the simulator: it is read at run time from the
// user's own simulator and never redistributed. It is kept in memory, and on
// disk only in the gateway's copy of the simulator's database
// (panels/sim/navcache; AGENTS.md, "Simulator database cache").
package simnav

import (
	"errors"
	"fmt"
	"log/slog"
	"math"
	"time"

	"github.com/irai/fshub/fs/facility"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/navdb"
)

// Source is the simulator connection: any facility.Source (MSFS today).
type Source = facility.Source

// Fetcher returns a navdb.ProcFetcher that requests each airport from the
// simulator, and the frequency of each approach's localizer or VOR. Fixes
// are matched to db waypoints when built.
func Fetcher(src Source, db *navdb.DB, timeout time.Duration) navdb.ProcFetcher {
	return func(ident string) (func() *navdb.AirportProcs, error) {
		start := time.Now()
		fa, err := src.AirportFacility(ident, timeout)
		if errors.Is(err, facility.ErrNotFound) {
			return nil, nil
		}
		if err != nil {
			slog.Warn("gns: simulator procedures", "airport", ident, "error", err)
			return nil, err
		}
		freqs := map[string]int{}
		for _, a := range fa.Approaches {
			nav, region := ApproachNavaid(a)
			if nav == "" {
				continue
			}
			if _, done := freqs[nav]; done {
				continue
			}
			freqs[nav] = 0
			if n, err := src.NavaidFacility(nav, region, timeout); err == nil {
				freqs[nav] = n.FreqKHz
			}
		}
		slog.Info("gns: simulator procedures", "airport", ident, "approaches", len(fa.Approaches),
			"departures", len(fa.Departures), "arrivals", len(fa.Arrivals), "took", time.Since(start).Round(time.Millisecond))
		return func() *navdb.AirportProcs { return ConvertWith(fa, db, freqs) }, nil
	}
}

// ApproachNavaid is the localizer or VOR a non-GPS approach is flown on:
// the recommended navaid of its FAF leg, else of the first final approach
// leg that has one; "" for GPS/RNAV approaches. Fetcher asks the simulator
// for it, so the gateway's cache keeps it with the airport.
func ApproachNavaid(a *facility.Approach) (ident, region string) {
	if t, ok := approachTypes[a.Type]; !ok || t.rt == 'R' || t.rt == 'P' {
		return "", ""
	}
	for _, l := range a.Final {
		if l.FAF && l.Origin != "" && (l.OriginType == 'V' || l.OriginType == 0) {
			return l.Origin, l.OriginRegion
		}
	}
	for _, l := range a.Final {
		if l.Origin != "" && (l.OriginType == 'V' || l.OriginType == 0) {
			return l.Origin, l.OriginRegion
		}
	}
	return "", ""
}

// MagVarEast converts the simulator's facility magnetic variation (west
// positive, 0-360) to degrees east positive.
func MagVarEast(v float64) float64 {
	return -geo.Norm180(v)
}

// AirportWaypoint is the airport waypoint of a facility answer: ident, ICAO region, name, position, elevation,
// magnetic variation, runways and frequencies. Runway width and surface are
// not requested, so runways show as soft.
func AirportWaypoint(fa *facility.Airport) *navdb.Waypoint {
	w := &navdb.Waypoint{Ident: fa.Ident, Kind: navdb.Airport, Region: fa.Region, Name: fa.Name, FromSim: true, Source: navdb.SourceSimulator,
		Pos: geo.LatLon{Lat: fa.Lat, Lon: fa.Lon}, ElevFt: fa.ElevFt, MagVar: MagVarEast(fa.MagVar)}
	for _, r := range fa.Runways {
		name := r.Primary
		if r.Secondary != "" {
			name += "/" + r.Secondary
		}
		w.Runways = append(w.Runways, navdb.Runway{Name: name, LengthFt: int(math.Round(r.LengthFt))})
	}
	for _, f := range fa.Freqs {
		w.Freqs = append(w.Freqs, navdb.Frequency{Type: FreqType(f.Type), Desc: f.Name, MHz: f.MHz})
	}
	return w
}

// FreqType is the open-data type code (as in OurAirports'
// airport-frequencies.csv, which the pages label) of a simulator frequency
// type; "" for none.
func FreqType(t int) string {
	if t > 0 && t < len(freqTypes) {
		return freqTypes[t]
	}
	return ""
}

// freqTypes by SIMCONNECT frequency TYPE (SDK: AddToFacilityDefinition,
// FREQUENCY).
var freqTypes = [...]string{"", "ATIS", "MULTICOM", "UNIC", "CTAF", "GND", "TWR", "CLD", "APP", "DEP", "CTR", "FSS", "AWOS", "ASOS", "CPT", "GCO"}

// Convert builds the airport's procedures. db may be nil.
func Convert(fa *facility.Airport, db *navdb.DB) *navdb.AirportProcs {
	return ConvertWith(fa, db, nil)
}

// ConvertWith is Convert with the approach navaid frequencies (kHz by
// ident) looked up from the simulator.
func ConvertWith(fa *facility.Airport, db *navdb.DB, freqs map[string]int) *navdb.AirportProcs {
	magVar := MagVarEast(fa.MagVar)
	pos := geo.LatLon{Lat: fa.Lat, Lon: fa.Lon}
	apt := db.Match(fa.Ident, navdb.Airport, "", pos, magVar)
	if apt.Name == "" {
		// an airport the open data lacks (navdb.FindOrFetch adds it): its
		// details come from the simulator
		w := AirportWaypoint(fa)
		apt.Name, apt.ElevFt, apt.FromSim, apt.Source = w.Name, w.ElevFt, true, w.Source
		if apt.Region == "" {
			apt.Region = w.Region
		}
		if len(apt.Runways) == 0 {
			apt.Runways = w.Runways
		}
		if len(apt.Freqs) == 0 {
			apt.Freqs = w.Freqs
		}
	}
	thr := runwayThresholds(fa)
	ap := navdb.NewAirportProcs(apt, magVar, thr)
	c := &conv{db: db, fa: fa, thr: thr, cache: map[string]*navdb.Waypoint{}}

	for _, a := range fa.Approaches {
		p := &navdb.Procedure{Kind: navdb.Approach, SBAS: a.HasLPV, LNAVVNAV: a.HasLNAVVNAV, LP: a.HasLP}
		p.RouteType, p.Name, p.Ident = approachNames(a)
		if nav, _ := ApproachNavaid(a); nav != "" {
			p.LocIdent, p.LocFreqKHz = nav, freqs[nav]
		}
		for _, t := range a.Transitions {
			p.Transitions = append(p.Transitions, &navdb.Transition{Name: t.Name, Legs: c.legs(t.Legs, false)})
		}
		p.Common = append(c.legs(a.Final, false), c.legs(a.Missed, true)...)
		ap.Add(p)
	}
	for _, list := range []struct {
		kind  navdb.ProcKind
		procs []*facility.Procedure
	}{{navdb.Departure, fa.Departures}, {navdb.Arrival, fa.Arrivals}} {
		for _, sp := range list.procs {
			p := &navdb.Procedure{Kind: list.kind, Ident: sp.Name, Name: sp.Name}
			for _, t := range sp.Runways {
				p.Runways = append(p.Runways, &navdb.Transition{Name: t.Name, Legs: c.legs(t.Legs, false)})
			}
			for _, t := range sp.Enroute {
				p.Transitions = append(p.Transitions, &navdb.Transition{Name: t.Name, Legs: c.legs(t.Legs, false)})
			}
			p.Common = c.legs(sp.Common, false)
			ap.Add(p)
		}
	}
	ap.Sort()
	return ap
}

const ftPerNM = 6076.12

// midRunway reports whether p, given for the runway fix ident ("RW04"), is
// near the centre of that runway instead of at its threshold. MSFS 2024 gives
// every runway fix there (seen on 2026-12-30, at each of 2705 airports with
// approaches), though the distances of its own legs run to the threshold. The
// test is the geometry alone, so it holds for data from any simulator.
func midRunway(fa *facility.Airport, ident string, p geo.LatLon) bool {
	for _, r := range fa.Runways {
		if ident == "RW"+r.Primary || ident == "RW"+r.Secondary {
			return geo.Distance(geo.LatLon{Lat: r.Lat, Lon: r.Lon}, p) < r.LengthFt/4/ftPerNM
		}
	}
	return false
}

// runwayThresholds returns "RW04" -> threshold: the position of the runway
// fix in the airport's procedure legs (the published threshold, displaced
// or not) where one exists, else the pavement end from the runway's centre,
// heading and length (which includes displaced thresholds). A runway fix at
// the runway's centre is no threshold (midRunway).
func runwayThresholds(fa *facility.Airport) map[string]geo.LatLon {
	out := map[string]geo.LatLon{}
	for _, r := range fa.Runways {
		c := geo.LatLon{Lat: r.Lat, Lon: r.Lon}
		half := r.LengthFt / 2 / ftPerNM
		if r.Primary != "" {
			out["RW"+r.Primary] = geo.Destination(c, geo.Norm360(r.HeadingT+180), half)
		}
		if r.Secondary != "" {
			out["RW"+r.Secondary] = geo.Destination(c, r.HeadingT, half)
		}
	}
	runwayFix := func(legs []facility.Leg) {
		for _, l := range legs {
			if l.FixType == 'R' && (l.FixLat != 0 || l.FixLon != 0) && len(l.FixIdent) > 2 {
				if p := (geo.LatLon{Lat: l.FixLat, Lon: l.FixLon}); !midRunway(fa, l.FixIdent, p) {
					out[l.FixIdent] = p
				}
			}
		}
	}
	for _, a := range fa.Approaches {
		runwayFix(a.Final)
		for _, t := range a.Transitions {
			runwayFix(t.Legs)
		}
	}
	for _, p := range append(append([]*facility.Procedure(nil), fa.Departures...), fa.Arrivals...) {
		runwayFix(p.Common)
		for _, t := range append(append([]*facility.Transition(nil), p.Runways...), p.Enroute...) {
			runwayFix(t.Legs)
		}
	}
	return out
}

var approachTypes = map[int]struct {
	rt   byte
	name string
}{
	1: {'P', "GPS"}, 2: {'V', "VOR"}, 3: {'N', "NDB"}, 4: {'I', "ILS"}, 5: {'L', "LOC"},
	6: {'U', "SDF"}, 7: {'X', "LDA"}, 8: {'D', "VOR/DME"}, 9: {'Q', "NDB/DME"}, 10: {'R', "RNAV"},
	11: {'B', "LOC BC"},
}

// approachNames returns the ARINC route type, the name listed on the unit
// ("RNAV 16R Y", "ILS 22L", "VOR-A") and an ARINC-style ident ("R16RY").
func approachNames(a *facility.Approach) (rt byte, name, ident string) {
	t, ok := approachTypes[a.Type]
	if !ok {
		t.rt, t.name = 'R', "APPR"
	}
	suffix := ""
	if a.Suffix != 0 {
		suffix = string(a.Suffix)
	}
	switch {
	case a.Runway == "":
		name, ident = t.name+"-"+suffix, string(t.rt)+"-"+suffix
	case suffix != "":
		name, ident = t.name+" "+a.Runway+" "+suffix, string(t.rt)+a.Runway+suffix
	default:
		name, ident = t.name+" "+a.Runway, string(t.rt)+a.Runway
	}
	return t.rt, name, ident
}

type conv struct {
	db    *navdb.DB
	fa    *facility.Airport
	thr   map[string]geo.LatLon // runwayThresholds(fa)
	cache map[string]*navdb.Waypoint
}

// wpt returns the waypoint for a fix reference, or nil when the simulator
// gave no position. A runway fix is always at the threshold, as
// navdb.Leg.Fix promises: one given at the runway's centre is moved there.
// Left at the centre, the glidepath is half a runway too long, and too high.
func (c *conv) wpt(ident string, typ byte, lat, lon float64) *navdb.Waypoint {
	if ident == "" || (lat == 0 && lon == 0) {
		return nil
	}
	key := fmt.Sprintf("%s|%c|%.5f|%.5f", ident, typ, lat, lon)
	if w := c.cache[key]; w != nil {
		return w
	}
	pos := geo.LatLon{Lat: lat, Lon: lon}
	k, sub := navdb.Intersection, ""
	switch typ {
	case 'A':
		k = navdb.Airport
	case 'V':
		k = navdb.VOR
	case 'N':
		k = navdb.NDB
	case 'R':
		sub = "runway"
		if t, ok := c.thr[ident]; ok && midRunway(c.fa, ident, pos) {
			pos = t
		}
	}
	w := c.db.Match(ident, k, sub, pos, math.NaN())
	c.cache[key] = w
	return w
}

// leg types that carry a course
var courseLegs = map[string]bool{
	"AF": true, "CA": true, "CD": true, "CF": true, "CI": true, "CR": true, "FA": true, "FC": true,
	"FD": true, "FM": true, "HA": true, "HF": true, "HM": true, "PI": true,
	"VA": true, "VD": true, "VI": true, "VM": true, "VR": true,
}

// leg types that can be flown without a terminating fix
var fixlessLegs = map[string]bool{
	"CA": true, "VA": true, "VM": true, "VI": true, "CI": true, "VR": true, "CR": true, "VD": true, "CD": true,
}

// legs converts a leg list; missed marks the first leg as the start of the
// missed approach.
func (c *conv) legs(in []facility.Leg, missed bool) []navdb.Leg {
	var out []navdb.Leg
	for i, sl := range in {
		if sl.Type == "" {
			continue
		}
		l := navdb.Leg{
			Type:        sl.Type,
			FixIdent:    sl.FixIdent,
			Fix:         c.wpt(sl.FixIdent, sl.FixType, sl.FixLat, sl.FixLon),
			Turn:        sl.Turn,
			Course:      geo.Norm360(sl.Course),
			CourseTrue:  sl.CourseTrue,
			HasCourse:   courseLegs[sl.Type],
			DistNM:      sl.DistNM,
			HoldMin:     sl.Minutes,
			Navaid:      c.wpt(sl.Origin, sl.OriginType, sl.OriginLat, sl.OriginLon),
			NavaidIdent: sl.Origin,
			Theta:       sl.Theta,
			Rho:         sl.Rho,
			Center:      c.wpt(sl.Center, 'W', sl.CenterLat, sl.CenterLon),
			ArcRadius:   sl.RadiusNM,
			AltDesc:     sl.AltDesc,
			Alt1:        sl.Alt1Ft,
			Alt2:        sl.Alt2Ft,
			VertAngle:   vertAngle(sl.VertAngle),
		}
		if l.Fix == nil && l.FixIdent != "" && !fixlessLegs[l.Type] {
			continue // a leg that needs its fix: drop it rather than fly it wrong
		}
		desc := []byte("    ")
		if sl.FlyOver {
			desc[1] = 'Y'
		}
		if missed && i == 0 {
			desc[2] = 'M'
		}
		switch {
		case sl.MAP:
			desc[3] = 'M'
		case sl.FAF:
			desc[3] = 'F'
		case sl.IAF:
			desc[3] = 'A'
		}
		l.Desc = string(desc)
		out = append(out, l)
	}
	if missed && len(out) > 0 && out[0].Desc[2] != 'M' {
		// the first missed leg was dropped: mark the next one
		d := []byte(out[0].Desc)
		d[2] = 'M'
		out[0].Desc = string(d)
	}
	return out
}

// vertAngle normalises the simulator's vertical path angle (which may be
// given as 357.0 for -3.0) to degrees, negative descending.
func vertAngle(v float64) float64 {
	if v == 0 {
		return 0
	}
	v = geo.Norm180(v)
	if v > 0 {
		v = -v
	}
	return v
}
