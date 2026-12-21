// Package navbus is the glue between a navigator (gns/unit, gtn/unit) and
// the bus: aircraft state from the sim panel's labels, the navigator's
// solution and steering as labels, and the conversions the gateway's
// coupler uses to rebuild a link.Input from them.
package navbus

import (
	"math"
	"sync"
	"time"

	"github.com/irai/fshub/bus"
	"github.com/irai/fshub/bus/labels"
	"github.com/irai/fshub/gns/geo"
	"github.com/irai/fshub/gns/link"
	"github.com/irai/fshub/gns/nav"
	"github.com/irai/fshub/gns/navdb"
	"github.com/irai/fshub/panels/avsys"
	"github.com/irai/fshub/panels/sensor"
)

// Role names navigators use.
const (
	RoleNavigator = "navigator"
	RoleNavSource = avsys.RoleNavSource // can drive the autopilot/HSI; a unit of a GPS system
)

// MaxAge is how old position data may be before the navigator treats the
// fix as lost.
const MaxAge = 3 * time.Second

// State reads the aircraft state from the sim panel's labels.
type State struct {
	DB *navdb.DB

	mu     sync.Mutex
	magVar float64
	mvAt   time.Time
}

// Read returns the navigator state. ok is false when there is no data yet
// (no sim panel); a stale or invalid position returns an invalid state.
func (s *State) Read(port bus.Port) (nav.State, bool) {
	sig, ok := sensor.Latest(port, labels.GPSPosition)
	if !ok {
		return nav.State{}, false
	}
	pos := labels.DecodeGPSPosition(sig.Rec)
	if !pos.Fix || sig.Status != bus.Normal || time.Since(sig.At) > MaxAge {
		return nav.State{}, true
	}
	p := geo.LatLon{Lat: pos.Lat, Lon: pos.Lon}
	s.mu.Lock()
	defer s.mu.Unlock()
	if si, ok := port.Latest(labels.SimInfo, 0); ok && labels.DecodeSimInfo(si.Rec).MagVar != 0 {
		s.magVar = float64(labels.DecodeSimInfo(si.Rec).MagVar)
	} else if time.Since(s.mvAt) > 30*time.Second && s.DB != nil {
		s.magVar = MagVarAt(s.DB, p)
		s.mvAt = time.Now()
	}
	ind, indOK := 0.0, false
	if ad, ok := sensor.Latest(port, labels.AirData); ok && ad.Status == bus.Normal && time.Since(ad.At) <= MaxAge {
		ind, indOK = float64(labels.DecodeAirData(ad.Rec).AltIndFt), true
	}
	return nav.State{Valid: true, Pos: p, GSKt: float64(pos.GSKt), TrackTrue: float64(pos.TrackTrue),
		MagVar: s.magVar, AltFt: float64(pos.AltFt), IndValid: indOK, IndAltFt: ind, Time: time.Now().UTC(),
		// what the receiver says of its own position: the navigator
		// downgrades an approach it can no longer assure (gns/nav integrity.go)
		Integrity: nav.Integrity{Known: pos.Integrity&labels.GPSIntegrityKnown != 0, SBAS: pos.Integrity&labels.GPSIntegritySBAS != 0,
			HPLm: float64(pos.HPLm), VPLm: float64(pos.VPLm)}}, true
}

// HeadingMag returns the simulator's heading indicator.
func HeadingMag(port bus.Port) float64 {
	if s, ok := sensor.Latest(port, labels.Attitude); ok {
		return float64(labels.DecodeAttitude(s.Rec).HeadingMag)
	}
	return 0
}

// MagVarAt returns local magnetic variation from the nearest navaid that
// has it in the database (open data), or 0.
func MagVarAt(db *navdb.DB, p geo.LatLon) float64 {
	for _, k := range []navdb.Kind{navdb.VOR, navdb.Airport} {
		for _, n := range db.Nearest(p, k, 5, 300, nil) {
			if n.W.HasMagVar() {
				return n.W.MagVar
			}
		}
	}
	return 0
}

func toFrom(s string) uint8 {
	switch s {
	case "TO":
		return labels.ToFromTo
	case "FROM":
		return labels.ToFromFrom
	}
	return labels.ToFromNone
}

func toFromString(v uint8) string {
	switch v {
	case labels.ToFromTo:
		return "TO"
	case labels.ToFromFrom:
		return "FROM"
	}
	return ""
}

func f32(v float64) float32 {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return 0
	}
	return float32(v)
}

// Records returns NAV_SOLUTION and GPS_STEERING for a navigator's link
// input (unit.LinkInput).
func Records(in link.Input) (labels.NavSolutionRec, labels.GPSSteeringRec) {
	s := in.Sol
	ns := labels.NavSolutionRec{Valid: in.Valid, Active: s.Active, ToIdent: s.ToIdent, DTKMag: f32(s.DTKMag), BRGMag: f32(s.BRGMag),
		DISNM: f32(s.DISNM), XTKNM: f32(s.XTKNM), TKE: f32(s.TKE), CDIScaleNM: f32(s.CDIScaleNM), TRKMag: f32(s.TRKMag),
		GSKt: f32(s.GSKt), ToFrom: toFrom(s.ToFrom), OBSAnnun: s.OBSAnnun, Phase: string(s.Mode),
		GPValid: in.Valid && s.GPValid, GPDevFt: f32(s.GPDevFt), GPFullScaleFt: f32(s.GPFullScaleFt), GPAngleDeg: f32(s.GPAngleDeg)}
	gs := labels.GPSSteeringRec{Valid: in.Valid && s.Active, SteerMag: f32(s.SteerMag), SteerXTKNM: f32(s.SteerXTKNM),
		Mode: uint8(in.Mode), HSICourse: in.HSICourse, VLOC: in.VLOC, TurnRateOK: s.SteerRateOK, TurnRateDegS: f32(s.SteerRate)}
	return ns, gs
}

// latches remembers, per navigator port, whether it is its GPS system's
// primary (the primary flag in NAV_SOLUTION).
var latches sync.Map // bus.Port -> *avsys.PrimaryLatch

func gpsPrimary(port bus.Port) bool {
	l, ok := latches.Load(port)
	if !ok {
		avsys.Watch(port) // so this instance fetches the gateway's choice
		l, _ = latches.LoadOrStore(port, &avsys.PrimaryLatch{})
	}
	return l.(*avsys.PrimaryLatch).Update(port, avsys.GPS)
}

// Publish sends a navigator's solution and steering. The navigator never
// knows whether it drives the aircraft; it only says whether it was its GPS
// system's primary when the gateway last said, so a new gateway keeps it.
func Publish(port bus.Port, in link.Input) {
	ns, gs := Records(in)
	ns.Primary = gpsPrimary(port)
	st := bus.Normal
	if !in.Valid {
		st = bus.NoComputedData
	}
	port.Publish(labels.NavSolution, st, ns.Append(nil))
	port.Publish(labels.GPSSteering, st, gs.Append(nil))
}

// Verticaler is a navigator with a VNAV profile (gtn/unit.Unit).
type Verticaler interface {
	VertSolution() (ok bool, devFt, targetFt, vsrFpm float64)
}

// PublishVert sends a navigator's VNAV profile as VERT_SOLUTION, flagged
// no computed data when there is none (before the top of descent, no
// constraint).
func PublishVert(port bus.Port, v Verticaler) {
	ok, dev, target, vsr := v.VertSolution()
	st := bus.Normal
	if !ok {
		st = bus.NoComputedData
	}
	rec := labels.VertSolutionRec{Valid: ok, VDIFt: f32(dev), TargetAltFt: f32(target), VSReqFPM: f32(vsr)}
	port.Publish(labels.VertSolution, st, rec.Append(nil))
}

// Input rebuilds a link.Input from a navigator's labels and the
// simulator's heading (on the gateway).
func Input(ns labels.NavSolutionRec, gs labels.GPSSteeringRec, headingMag float64) link.Input {
	sol := nav.Solution{Active: ns.Active, ToIdent: ns.ToIdent, DTKMag: float64(ns.DTKMag), BRGMag: float64(ns.BRGMag),
		DISNM: float64(ns.DISNM), XTKNM: float64(ns.XTKNM), TKE: float64(ns.TKE), CDIScaleNM: float64(ns.CDIScaleNM),
		TRKMag: float64(ns.TRKMag), GSKt: float64(ns.GSKt), ToFrom: toFromString(ns.ToFrom), OBSAnnun: ns.OBSAnnun,
		SteerMag: float64(gs.SteerMag), SteerXTKNM: float64(gs.SteerXTKNM)}
	return link.Input{Sol: sol, Valid: ns.Valid, HeadingMag: headingMag, Mode: link.Mode(gs.Mode), HSICourse: gs.HSICourse, VLOC: gs.VLOC}
}

// NavSources lists the panels that can drive the autopilot, #1 first.
func NavSources(d bus.Directory) []bus.PanelInfo {
	list := d.ByRole(RoleNavSource)
	// by unit, then address (not by type name: GTN#1 and GNS#2 are #1, #2)
	for i := 1; i < len(list); i++ {
		for j := i; j > 0 && (list[j].Unit < list[j-1].Unit || list[j].Unit == list[j-1].Unit && list[j].Addr < list[j-1].Addr); j-- {
			list[j], list[j-1] = list[j-1], list[j]
		}
	}
	return list
}
