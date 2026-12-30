// Package cockpit is the cockpit profile: how the panels of this cockpit
// are wired together, the way a real aircraft's installation and
// configuration pages settle it (docs/network-architecture.md, "Cockpit
// profile: the installation").
//
// The profile says:
//
//   - which crossfill groups exist and whether their navigators share one
//     flight plan or run independently;
//   - which navigator (or VLOC) is the nav source for each HSI;
//   - which unit of each sensor (GPS, ADC, AHRS) a panel reads;
//   - which COM and NAV radio a navigator tunes;
//   - which numbered system of each function (GPS 1, AP 1) a panel is
//     (panels/avsys);
//   - which services (EFB output, FIX Gateway) are on. They run on the
//     gateway, whichever host that is;
//   - which data (airports, terrain...), and which of its sources, are off;
//   - the home airport, which the navigators look from while they have no
//     position;
//   - whether terrain is downloaded, and how much of it each host keeps.
//
// It is one object, replicated to every instance by the cockpit panel each
// instance runs (Panel). An empty profile means the defaults, which are
// fshub's behaviour without a profile, so nothing has to be set up. The
// gateway holds none of it: a new gateway reads it from the bus.
package cockpit

import (
	"encoding/json"
	"errors"
	"math"
	"slices"
	"sort"

	"github.com/irai/fshub/panels"
)

// Object name and schema of the profile on the bus.
const (
	ObjName = "cockpit"
	Schema  = 1
)

// Rev orders profile edits: a counter, then the editing cockpit panel's
// id, so two edits made at once settle the same way everywhere.
type Rev struct {
	N  uint64 `json:"n"`
	ID uint64 `json:"id"`
}

// Newer reports whether r is newer than o.
func (r Rev) Newer(o Rev) bool {
	if r.N != o.N {
		return r.N > o.N
	}
	return r.ID > o.ID
}

// Mode is how the navigators of a crossfill group work together.
type Mode string

// Crossfill modes.
const (
	// Shared: the navigators share the active flight plan; an edit on one
	// shows on the others (a dual installation with crossfill on).
	Shared Mode = "shared"
	// Independent: each navigator keeps its own plan and is used on its
	// own (crossfill off, or two separate installations).
	Independent Mode = "independent"
)

// Group is a crossfill group. Name is the family in the panels'
// crossfill role ("garmin" for "crossfill:garmin"). Members lists panel
// names; empty means every panel with the role.
type Group struct {
	Name    string   `json:"name"`
	Mode    Mode     `json:"mode"`
	Members []string `json:"members,omitempty"`
}

// NavSource is the nav source of one HSI: a navigator by panel name, and
// whether its VLOC (NAV radio) drives the HSI instead of its GPS.
type NavSource struct {
	HSI   int    `json:"hsi"`
	Panel string `json:"panel"`
	VLOC  bool   `json:"vloc,omitempty"`
}

// Sensor binds a panel to a unit of a sensor role: GDU#2 reads AHRS#2.
type Sensor struct {
	Panel string `json:"panel"`
	Role  string `json:"role"`
	Unit  int    `json:"unit"`
}

// Radio binds a navigator to the simulator radios it tunes.
type Radio struct {
	Panel string `json:"panel"`
	Com   int    `json:"com,omitempty"` // 0: 1
	Nav   int    `json:"nav,omitempty"` // 0: 1
}

// System puts a panel on a numbered system of a function (panels/avsys):
// GTN#2 as GPS 2, or GFC#2 as AP 2, like a unit's system ID in a real
// installation. With no entry a panel is on system 1, as in a GA aircraft.
// Which unit of a system drives the aircraft is not set here: the first
// one to send keeps it until it stops.
type System struct {
	Panel    string `json:"panel"`
	Function string `json:"function"`
	N        int    `json:"n"`
}

// Service is a service's switch, by panel type name. With no entry nobody
// has set it, and it is off.
type Service struct {
	Type string `json:"type"`
	On   bool   `json:"on"`
}

// DataSwitch is the switch of a kind of data ("airports") or of one of its
// sources ("airports/simulator", panels.DataSource). With no entry it is on.
type DataSwitch struct {
	ID string `json:"id"`
	On bool   `json:"on"`
}

// Home is the home airport. It has the position, so a host that does not
// have the airport in its data uses it too. An empty Ident means the user
// has cleared it.
type Home struct {
	Ident string  `json:"ident,omitempty"`
	Name  string  `json:"name,omitempty"`
	Lat   float64 `json:"lat,omitempty"`
	Lon   float64 `json:"lon,omitempty"`
}

// Terrain is how every host gets terrain. Each keeps its own tiles.
type Terrain struct {
	Download bool  `json:"download"` // fetch tiles a host does not have
	MaxMB    int64 `json:"maxMB"`    // the most each host keeps, in MB
}

// Profile is the cockpit profile. The zero value is the default cockpit.
type Profile struct {
	Rev        Rev          `json:"rev"`
	Groups     []Group      `json:"groups,omitempty"`
	NavSources []NavSource  `json:"navSources,omitempty"`
	Sensors    []Sensor     `json:"sensors,omitempty"`
	Radios     []Radio      `json:"radios,omitempty"`
	Systems    []System     `json:"systems,omitempty"`
	Services   []Service    `json:"services,omitempty"`
	Data       []DataSwitch `json:"data,omitempty"`
	Home       *Home        `json:"home,omitempty"`    // nil: never set (DefaultHome)
	Terrain    *Terrain     `json:"terrain,omitempty"` // nil: never set
}

// DefaultHome is the home airport until the user sets or clears it.
var DefaultHome = Home{Ident: "YSBK", Name: "Bankstown", Lat: -33.9244, Lon: 150.9883}

// HomeAirport returns the home airport, DefaultHome when it was never set,
// and false when the user has cleared it.
func (p Profile) HomeAirport() (Home, bool) {
	if p.Home == nil {
		return DefaultHome, true
	}
	if p.Home.Ident == "" {
		return Home{}, false
	}
	return *p.Home, true
}

// DataSwitch returns whether the switch of a kind of data or of a source is
// on, and whether the profile says.
func (p Profile) DataSwitch(id string) (on, set bool) {
	for _, d := range p.Data {
		if d.ID == id {
			return d.On, true
		}
	}
	return true, false
}

// DataOn reports whether a source of a kind of data is used: both are on.
func (p Profile) DataOn(kind, source string) bool {
	on, _ := p.DataSwitch(kind)
	src, _ := p.DataSwitch(panels.DataSource(kind, source))
	return on && src
}

// DataOff returns the kinds of data and the sources that are off.
func (p Profile) DataOff() panels.DataOff {
	off := panels.DataOff{}
	for _, d := range p.Data {
		if !d.On {
			off[d.ID] = true
		}
	}
	return off
}

// Service returns whether a service is on, and whether the profile says.
func (p Profile) Service(typ string) (on, set bool) {
	for _, s := range p.Services {
		if s.Type == typ {
			return s.On, true
		}
	}
	return false, false
}

// SystemOf returns the system number of a function a panel is set to, or 0
// when the profile leaves it on its unit number.
func (p Profile) SystemOf(panel, function string) int {
	for _, s := range p.Systems {
		if s.Panel == panel && s.Function == function {
			return s.N
		}
	}
	return 0
}

// Decode reads a profile.
func Decode(b []byte) (Profile, error) {
	var p Profile
	err := json.Unmarshal(b, &p)
	return p, err
}

// Encode writes a profile.
func (p Profile) Encode() []byte {
	b, _ := json.Marshal(p)
	return b
}

// Group returns the crossfill group of a family. With none set, the
// family is one group sharing its plan, which is fshub's behaviour
// without a profile.
func (p Profile) Group(family string) Group {
	for _, g := range p.Groups {
		if g.Name == family {
			if g.Mode == "" {
				g.Mode = Shared
			}
			return g
		}
	}
	return Group{Name: family, Mode: Shared}
}

// SharesPlan reports whether two navigators of a family share their
// flight plan.
func (p Profile) SharesPlan(family, a, b string) bool {
	g := p.Group(family)
	if g.Mode != Shared {
		return false
	}
	if len(g.Members) == 0 {
		return true
	}
	return slices.Contains(g.Members, a) && slices.Contains(g.Members, b)
}

// NavSource returns the nav source of an HSI, if the profile sets one.
func (p Profile) NavSource(hsi int) (NavSource, bool) {
	for _, n := range p.NavSources {
		if n.HSI == hsi {
			return n, true
		}
	}
	return NavSource{}, false
}

// SensorUnit returns the unit of a sensor role a panel reads, 0 for the
// default (unit 1).
func (p Profile) SensorUnit(panel, role string) int {
	for _, s := range p.Sensors {
		if s.Panel == panel && s.Role == role {
			return s.Unit
		}
	}
	return 0
}

// ComIndex returns the simulator COM radio a navigator tunes (1 or 2).
func (p Profile) ComIndex(panel string) int {
	for _, r := range p.Radios {
		if r.Panel == panel && r.Com > 0 {
			return r.Com
		}
	}
	return 1
}

// NavIndex returns the simulator NAV radio a navigator tunes (1 or 2).
func (p Profile) NavIndex(panel string) int {
	for _, r := range p.Radios {
		if r.Panel == panel && r.Nav > 0 {
			return r.Nav
		}
	}
	return 1
}

// Edit is one change to the profile, sent as COCKPIT_EDIT.
type Edit struct {
	Op      string   `json:"op"` // "navsource", "sensor", "group", "radio", "system", "service", "data", "home", "terrain"
	HSI     int      `json:"hsi,omitempty"`
	Panel   string   `json:"panel,omitempty"`
	VLOC    bool     `json:"vloc,omitempty"`
	Role    string   `json:"role,omitempty"`
	Unit    int      `json:"unit,omitempty"`
	Group   string   `json:"group,omitempty"`
	Mode    Mode     `json:"mode,omitempty"`
	Members []string `json:"members,omitempty"`
	Com     int      `json:"com,omitempty"`
	Nav     int      `json:"nav,omitempty"`
	// system: Function and System (0 or 1 removes the entry, putting the
	// panel back on system 1)
	Function string `json:"function,omitempty"`
	System   int    `json:"system,omitempty"`
	// service: the panel type name, and its switch
	Service string `json:"service,omitempty"`
	// data: the kind of data or the source, and its switch (On)
	Data string `json:"data,omitempty"`
	On   bool   `json:"on,omitempty"`
	// home: the home airport, with an empty Ident to clear it
	Home *Home `json:"home,omitempty"`
	// terrain: both settings
	Terrain *Terrain `json:"terrain,omitempty"`
}

// Encode writes an edit.
func (e Edit) Encode() []byte {
	b, _ := json.Marshal(e)
	return b
}

// DecodeEdit reads an edit.
func DecodeEdit(b []byte) (Edit, error) {
	var e Edit
	err := json.Unmarshal(b, &e)
	return e, err
}

// MaxSystem is the highest system number of a function (ARINC 429's SDI
// tells three apart; fshub allows a few more).
const MaxSystem = 9

// maxSystems are the functions an aircraft has fewer systems of than
// MaxSystem, by panels/avsys function name. An aircraft squawks one code:
// it has one transponder system, and every transponder unit is on XPDR 1
// (a second transponder is a standby unit of the same system). It flies
// with one autopilot: every flight control system is on AP 1 and every
// panel with autopilot controls drives AP 1. The simulators have one audio
// panel.
var maxSystems = map[string]int{"xpdr": 1, "ap": 1, "apc": 1, "audio": 1}

// MaxSystemOf is the highest system number of a function.
func MaxSystemOf(fn string) int {
	if n, ok := maxSystems[fn]; ok {
		return n
	}
	return MaxSystem
}

// ErrEdit is returned for an edit the profile can't take.
var ErrEdit = errors.New("cockpit: invalid edit")

// Apply makes one edit. It leaves Rev alone; the cockpit panel sets it.
func (p *Profile) Apply(e Edit) error {
	switch e.Op {
	case "navsource":
		if e.HSI < 1 || e.Panel == "" {
			return ErrEdit
		}
		p.NavSources = replace(p.NavSources, func(n NavSource) bool { return n.HSI == e.HSI }, NavSource{HSI: e.HSI, Panel: e.Panel, VLOC: e.VLOC})
		sort.Slice(p.NavSources, func(i, j int) bool { return p.NavSources[i].HSI < p.NavSources[j].HSI })
	case "sensor":
		if e.Panel == "" || e.Role == "" || e.Unit < 0 {
			return ErrEdit
		}
		match := func(s Sensor) bool { return s.Panel == e.Panel && s.Role == e.Role }
		if e.Unit == 0 {
			p.Sensors = remove(p.Sensors, match)
		} else {
			p.Sensors = replace(p.Sensors, match, Sensor{Panel: e.Panel, Role: e.Role, Unit: e.Unit})
		}
	case "group":
		if e.Group == "" || (e.Mode != Shared && e.Mode != Independent) {
			return ErrEdit
		}
		p.Groups = replace(p.Groups, func(g Group) bool { return g.Name == e.Group }, Group{Name: e.Group, Mode: e.Mode, Members: e.Members})
	case "radio":
		if e.Panel == "" || e.Com < 0 || e.Com > 2 || e.Nav < 0 || e.Nav > 2 {
			return ErrEdit
		}
		p.Radios = replace(p.Radios, func(r Radio) bool { return r.Panel == e.Panel }, Radio{Panel: e.Panel, Com: e.Com, Nav: e.Nav})
	case "system":
		if e.Panel == "" || e.Function == "" || e.System < 0 || e.System > MaxSystemOf(e.Function) {
			return ErrEdit
		}
		match := func(s System) bool { return s.Panel == e.Panel && s.Function == e.Function }
		if e.System <= 1 {
			p.Systems = remove(p.Systems, match)
		} else {
			p.Systems = replace(p.Systems, match, System{Panel: e.Panel, Function: e.Function, N: e.System})
		}
		// a COM or NAV unit with no system set falls back to the older
		// radio binding (panels/avsys NumberOf): setting its system
		// replaces that binding
		for i := range p.Radios {
			if p.Radios[i].Panel != e.Panel {
				continue
			}
			switch e.Function {
			case "com":
				p.Radios[i].Com = 0
			case "nav":
				p.Radios[i].Nav = 0
			}
		}
	case "service":
		if e.Service == "" {
			return ErrEdit
		}
		p.Services = replace(p.Services, func(s Service) bool { return s.Type == e.Service }, Service{Type: e.Service, On: e.On})
	case "data":
		if e.Data == "" {
			return ErrEdit
		}
		p.Data = replace(p.Data, func(d DataSwitch) bool { return d.ID == e.Data }, DataSwitch{ID: e.Data, On: e.On})
	case "home":
		if e.Home == nil || !(math.Abs(e.Home.Lat) <= 90) || !(math.Abs(e.Home.Lon) <= 180) {
			return ErrEdit
		}
		h := *e.Home
		p.Home = &h
	case "terrain":
		if e.Terrain == nil || e.Terrain.MaxMB <= 0 {
			return ErrEdit
		}
		t := *e.Terrain
		p.Terrain = &t
	default:
		return ErrEdit
	}
	return nil
}

func replace[T any](list []T, match func(T) bool, v T) []T {
	for i := range list {
		if match(list[i]) {
			list[i] = v
			return list
		}
	}
	return append(list, v)
}

func remove[T any](list []T, match func(T) bool) []T {
	out := list[:0]
	for _, x := range list {
		if !match(x) {
			out = append(out, x)
		}
	}
	return out
}
