// Package facility is fshub's simulator-neutral facility data: airports,
// their runways, frequencies and procedures, and navaids, as one
// simulator's navigation database gives them. A simulator connector (msfs
// today) fills these records from its own data; the sim panel puts them on
// the bus (object "fac/...", schema 1, JSON of these structs), and each
// navigator builds procedures from them with its own waypoints
// (gns/simnav). Nothing outside the connector depends on which simulator
// it came from.
//
// The data belongs to the user's simulator: it is read at run time, and
// kept in memory and in the gateway's cache (AGENTS.md, "Data licensing").
package facility

import (
	"errors"
	"time"
)

// ErrNotFound: the simulator has no such facility.
var ErrNotFound = errors.New("facility not found")

// Leg is one procedure leg (ARINC 424 path and terminator).
type Leg struct {
	Type      string // "IF", "TF", "CF", "RF", "AF", "HM", ...; "" if unknown
	FixIdent  string
	FixRegion string
	FixType   byte // 'A' airport, 'V' VOR, 'N' NDB, 'W' waypoint, 'R' runway; 0 none
	// The fix's position; for a runway fix ("RW04"), the landing threshold. A
	// connector that has the threshold must give it. gns/simnav moves a runway
	// fix given at the runway's centre, as MSFS does, to the runway's end.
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

// Transition is a named sequence of legs: an approach transition (Name is
// the IAF), a SID/STAR en route transition, or a runway transition (Runway
// set, e.g. "04", "22L").
type Transition struct {
	Name   string
	Runway string
	Legs   []Leg
}

// Approach types (Approach.Type). The numbers are the ones MSFS uses; other
// connectors map their own to them.
const (
	ApproachGPS    = 1
	ApproachVOR    = 2
	ApproachNDB    = 3
	ApproachILS    = 4
	ApproachLOC    = 5
	ApproachSDF    = 6
	ApproachLDA    = 7
	ApproachVORDME = 8
	ApproachNDBDME = 9
	ApproachRNAV   = 10
	ApproachLOCBC  = 11
)

// Approach is one approach procedure.
type Approach struct {
	Type        int    // Approach* constants
	Suffix      byte   // multiple-approach letter (Y, Z, A...), 0 none
	Runway      string // "04", "22L"; "" for circling approaches
	HasLPV      bool
	HasLNAVVNAV bool
	HasLP       bool
	Transitions []*Transition
	Final       []Leg
	Missed      []Leg
}

// Procedure is a departure (SID) or arrival (STAR).
type Procedure struct {
	Name    string
	Runways []*Transition // runway transitions
	Enroute []*Transition // en route transitions
	Common  []Leg
}

// Runway is one physical runway; the primary end is the one at
// Heading+180 from the centre.
type Runway struct {
	Lat, Lon  float64 // centre
	HeadingT  float64 // degrees true
	LengthFt  float64
	Primary   string // "04", "16R"
	Secondary string
}

// Frequency types (Frequency.Type), numbered as MSFS numbers them.
const (
	FreqATIS      = 1
	FreqMulticom  = 2
	FreqUnicom    = 3
	FreqCTAF      = 4
	FreqGround    = 5
	FreqTower     = 6
	FreqClearance = 7
	FreqApproach  = 8
	FreqDeparture = 9
	FreqCenter    = 10
	FreqFSS       = 11
	FreqAWOS      = 12
	FreqASOS      = 13
	FreqCPT       = 14
	FreqGCO       = 15
)

// Frequency is one airport radio frequency.
type Frequency struct {
	Type int     // Freq* constants
	MHz  float64 // e.g. 135.5
	Name string  // channel name, e.g. "RICHMOND TOWER"
}

// Airport is an airport with its procedures.
type Airport struct {
	Ident      string
	Region     string
	Name       string
	Lat, Lon   float64
	ElevFt     float64
	MagVar     float64 // as given by the simulator
	Runways    []Runway
	Approaches []*Approach
	Departures []*Procedure
	Arrivals   []*Procedure
	Freqs      []Frequency
}

// Navaid is a VOR or localizer.
type Navaid struct {
	Ident   string
	Name    string
	FreqKHz int     // e.g. 109100
	LocCrs  float64 // localizer course, degrees (0 for a VOR)
}

// ListAirport is one airport of a simulator's whole airport list, small
// enough to send every airport over the bus.
type ListAirport struct {
	Ident  string  `json:"i"`
	Region string  `json:"r,omitempty"`
	Lat    float64 `json:"a"`
	Lon    float64 `json:"o"`
	ElevFt float64 `json:"e"`
}

// ListWaypoint is one waypoint (intersection) of a simulator's whole
// waypoint list: ident, ICAO region and position, which is all a navigator
// needs to show and fly to it.
type ListWaypoint struct {
	Ident  string  `json:"i"`
	Region string  `json:"r,omitempty"`
	Lat    float64 `json:"a"`
	Lon    float64 `json:"o"`
}

// ListNavaid is one VOR, NDB or stand-alone DME of a simulator's whole
// navaid list. ILS localizers are not in it.
type ListNavaid struct {
	Ident   string  `json:"i"`
	Region  string  `json:"r,omitempty"`
	Type    string  `json:"t"` // NavaidVOR...
	Lat     float64 `json:"a"`
	Lon     float64 `json:"o"`
	ElevFt  float64 `json:"e,omitempty"`
	FreqKHz float64 `json:"f"` // VOR and DME e.g. 112300, NDB e.g. 362
}

// Types of ListNavaid. A reader skips one it does not know.
const (
	NavaidVOR    = "VOR"
	NavaidVORDME = "VOR-DME"
	NavaidDME    = "DME"
	NavaidNDB    = "NDB"
)

// Source is a simulator connector that answers facility requests.
// Simulator handlers implement it when they can; the sim panel finds it by
// type assertion and advertises capability CapProcs.
type Source interface {
	AirportFacility(ident string, timeout time.Duration) (*Airport, error)
	NavaidFacility(ident, region string, timeout time.Duration) (*Navaid, error)
}

// Lister is a simulator connector that lists every airport it has
// (capability CapAirportList).
type Lister interface {
	AllAirports(timeout time.Duration) ([]ListAirport, error)
}

// WaypointLister is a simulator connector that lists every waypoint it has
// (capability CapWaypointList). The simulator's facility records give
// airports and navaids by ident but no enroute fixes, so without this list
// a navigator knows only the fixes of the open or X-Plane data.
type WaypointLister interface {
	AllWaypoints(timeout time.Duration) ([]ListWaypoint, error)
}

// NavaidLister is a simulator connector that lists every navaid it has
// (capability CapNavaidList).
type NavaidLister interface {
	AllNavaids(timeout time.Duration) ([]ListNavaid, error)
}
